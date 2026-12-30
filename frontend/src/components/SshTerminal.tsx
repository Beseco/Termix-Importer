import {useCallback, useEffect, useRef, useState} from 'react'
import {pasteText} from '../lib/paste'
import {Terminal} from '@xterm/xterm'
import {FitAddon} from '@xterm/addon-fit'
import {WebLinksAddon} from '@xterm/addon-web-links'
import '@xterm/xterm/css/xterm.css'
import {
    Body1,
    Button,
    Caption1,
    Field,
    Input,
    makeStyles,
    MessageBar,
    MessageBarBody,
    MessageBarTitle,
    Spinner,
    Subtitle2,
    tokens,
} from '@fluentui/react-components'
import {useTabsterAttributes} from '@fluentui/react-tabster'
import {ArrowSync20Regular, LockClosed20Regular, ShieldKeyhole20Regular} from '@fluentui/react-icons'
import {App, errMsg, EventsOn, Host, isKeyProblem, isTeamProblem, keyProblemTitle, main, OWN_LOGIN, TEAM_TITLE} from '../api'
import {useAttempt} from '../lib/attempt'
import {BrowserOpenURL, ClipboardGetText, ClipboardSetText} from '../../wailsjs/runtime/runtime'
import {RememberBox, useLoginPrompt} from './LoginPrompt'
import SessionCard from './SessionCard'

const useStyles = makeStyles({
    wrap: {position: 'relative', flexGrow: 1, minHeight: 0, backgroundColor: '#0c0c0c', display: 'flex', flexDirection: 'column'},
    term: {flexGrow: 1, minHeight: 0, padding: '6px 0 0 8px'},
    overlay: {
        position: 'absolute', inset: 0, display: 'grid', placeItems: 'center',
        backgroundColor: 'rgba(12,12,12,.82)', zIndex: 2,
    },
    card: {
        width: '440px', padding: '20px 24px', borderRadius: tokens.borderRadiusXLarge,
        backgroundColor: tokens.colorNeutralBackground1, boxShadow: tokens.shadow28,
        display: 'flex', flexDirection: 'column', gap: '12px', color: tokens.colorNeutralForeground1,
    },
    waiting: {display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '16px', maxWidth: '420px', textAlign: 'center'},
    head: {display: 'flex', gap: '10px', alignItems: 'center'},
    mono: {fontFamily: tokens.fontFamilyMonospace, wordBreak: 'break-all', fontSize: tokens.fontSizeBase200},
    actions: {display: 'flex', gap: '8px', justifyContent: 'flex-end'},
    bar: {
        display: 'flex', alignItems: 'center', gap: '10px', padding: '6px 12px',
        backgroundColor: '#2b2b2b', color: '#e0e0e0', borderTop: '1px solid #3a3a3a',
    },
})

type Phase =
    | { k: 'connecting' }
    | { k: 'auth'; message: string; user: string }
    | { k: 'hostkey'; fingerprint: string; message: string }
    | { k: 'error'; message: string; agent?: string; team?: number }
    | { k: 'connected' }
    | { k: 'closed'; message: string }

function decode(b64: string): Uint8Array {
    const bin = atob(b64)
    const out = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
    return out
}

export default function SshTerminal(p: { sid: string; host: Host; local?: { shellId: string; name: string; admin?: boolean }; active: boolean; panelOpen?: boolean; onClose?: () => void; onDeclined?: () => void; onState: (s: string) => void }) {
    // Tab / Shift+Tab belong to the shell (completion), not to Fluent's focus navigation.
    const keepTab = useTabsterAttributes({focusable: {ignoreKeydown: {Tab: true}}})
    const s = useStyles()
    const el = useRef<HTMLDivElement>(null)
    const term = useRef<Terminal | null>(null)
    const fit = useRef<FitAddon | null>(null)
    const [phase, setPhase] = useState<Phase>({k: 'connecting'})
    const [user, setUser] = useState('')
    const [password, setPassword] = useState('')
    const login = useLoginPrompt(p.host.id)
    const attempt = useAttempt(p.sid)
    // The typed password, only until the question about the server's fingerprint is answered.
    const typed = useRef('')
    const opened = useRef(false) // an administrator console ran in this tab

    const connect = useCallback(async (opts: { user?: string; password?: string; trust?: string; remember?: boolean } = {}) => {
        const t = term.current
        if (!t) return
        setPhase({k: 'connecting'})
        p.onState('connecting')
        fit.current?.fit()
        if (p.local) {
            // Local console: no login, no host key; the same terminal events as SSH.
            try {
                const shell = p.local.shellId
                if (p.local.admin) {
                    const r = await attempt.run(() => App.LocalShellOpenAdmin(p.sid, shell, t.cols, t.rows))
                    if (r.code === 'declined' || r.code === 'cancelled') {
                        // Nothing was opened: no empty tab. A tab with earlier output stays.
                        if (opened.current) {
                            setPhase({k: 'closed', message: r.message})
                            p.onState('closed')
                        } else {
                            if (r.code === 'declined') p.onDeclined?.()
                            p.onClose?.()
                        }
                        return
                    }
                    if (!r.ok) throw new Error(r.message)
                    opened.current = true
                } else await attempt.run(() => App.LocalShellOpen(p.sid, shell, t.cols, t.rows))
            } catch (e) {
                if (p.local.admin) App.SSHClose(p.sid) // a late start must not stay open unseen
                setPhase({k: 'error', message: errMsg(e)})
                p.onState('error')
                return
            }
            setPhase({k: 'connected'})
            p.onState('connected')
            return
        }
        let r: main.SSHResult
        try {
            r = await attempt.run(() => App.SSHOpen(p.sid, p.host.id, opts.user ?? '', opts.password ?? '', opts.trust ?? '', t.cols, t.rows, !!opts.remember))
        } catch (e) {
            App.SSHClose(p.sid)
            typed.current = ''
            setPhase({k: 'error', message: errMsg(e)})
            p.onState('error')
            return
        }
        if (r.code !== 'hostkey-unknown') typed.current = ''
        if (r.ok) {
            setPhase({k: 'connected'})
            p.onState('connected')
            return
        }
        p.onState('waiting')
        if (!user && r.user) setUser(r.user)
        switch (r.code) {
            case 'auth-required':
                login.refresh()
                setPhase({k: 'auth', message: r.message, user: r.user})
                break
            case 'hostkey-unknown':
                setPhase({k: 'hostkey', fingerprint: r.fingerprint, message: r.message})
                break
            default:
                setPhase({k: 'error', message: r.message, agent: isKeyProblem(r.code) ? r.code : undefined, team: isTeamProblem(r.code) ? r.teamHost : undefined})
                p.onState('error')
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [p.sid, p.host.id])

    // Remember a trusted fingerprint for the retry after a password prompt.
    const trusted = useRef('')

    useEffect(() => {
        const t = new Terminal({
            fontFamily: '"Cascadia Mono", "Cascadia Code", Consolas, monospace',
            fontSize: 14,
            cursorBlink: true,
            scrollback: 10000,
            allowProposedApi: true,
            theme: {
                background: '#0c0c0c', foreground: '#cccccc', cursor: '#ffffff', selectionBackground: '#264f78',
                black: '#0c0c0c', red: '#c50f1f', green: '#13a10e', yellow: '#c19c00', blue: '#0037da',
                magenta: '#881798', cyan: '#3a96dd', white: '#cccccc', brightBlack: '#767676', brightRed: '#e74856',
                brightGreen: '#16c60c', brightYellow: '#f9f1a5', brightBlue: '#3b78ff', brightMagenta: '#b4009e',
                brightCyan: '#61d6d6', brightWhite: '#f2f2f2',
            },
        })
        const f = new FitAddon()
        t.loadAddon(f)
        t.loadAddon(new WebLinksAddon((_, uri) => BrowserOpenURL(uri)))
        t.open(el.current!)
        term.current = t
        fit.current = f
        f.fit()

        // Ctrl+Shift+C / Ctrl+Shift+V like Windows Terminal; Ctrl+C copies if text is selected.
        t.attachCustomKeyEventHandler(e => {
            if (e.type !== 'keydown') return true
            if (e.ctrlKey && (e.key === 'C' || (e.key === 'c' && t.hasSelection()))) {
                ClipboardSetText(t.getSelection())
                t.clearSelection()
                return false
            }
            if (e.ctrlKey && e.shiftKey && (e.key === 'V' || e.key === 'v')) {
                e.preventDefault()
                ClipboardGetText().then(txt => pasteText(t, txt))
                return false
            }
            return true
        })
        // Right click pastes (PuTTY habit).
        const ctx = (e: MouseEvent) => {
            e.preventDefault()
            if (t.hasSelection()) {
                ClipboardSetText(t.getSelection())
                t.clearSelection()
            } else ClipboardGetText().then(txt => pasteText(t, txt))
        }
        el.current!.addEventListener('contextmenu', ctx)

        const dIn = t.onData(d => App.SSHWrite(p.sid, d))
        const dRes = t.onResize(({cols, rows}) => App.SSHResize(p.sid, cols, rows))
        const offData = EventsOn('ssh:data', (sid: string, b64: string) => {
            if (sid === p.sid) t.write(decode(b64))
        })
        const offClosed = EventsOn('ssh:closed', (sid: string, msg: string) => {
            if (sid !== p.sid) return
            setPhase({k: 'closed', message: msg})
            p.onState('closed')
            t.write(`\r\n\x1b[90m— ${p.local ? 'Sitzung' : 'Verbindung'} beendet —\x1b[0m\r\n`)
        })
        const ro = new ResizeObserver(() => {
            if (el.current && el.current.offsetWidth > 0) f.fit()
        })
        ro.observe(el.current!)

        connect()

        return () => {
            ro.disconnect()
            offData()
            offClosed()
            dIn.dispose()
            dRes.dispose()
            el.current?.removeEventListener('contextmenu', ctx)
            App.SSHClose(p.sid)
            t.dispose()
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])

    useEffect(() => {
        if (p.active) {
            fit.current?.fit()
            if (phase.k === 'connected') term.current?.focus()
        }
    }, [p.active, phase.k])

    const submitAuth = () => {
        typed.current = password
        connect({user, password, trust: trusted.current, remember: login.remember})
        // Profiles without saved passwords: the password is not kept in the tab.
        if (login.forget) setPassword('')
    }

    return (
        <div className={s.wrap}>
            <div ref={el} className={s.term} {...keepTab}/>
            {phase.k === 'closed' && (
                <div className={s.bar}>
                    <Caption1>{p.local ? 'Konsole beendet' : 'Verbindung beendet'}{phase.message ? `: ${phase.message}` : ''}</Caption1>
                    <Button size="small" icon={<ArrowSync20Regular/>} onClick={() => {
                        term.current?.clear()
                        connect({user, password, trust: trusted.current})
                    }}>{p.local ? 'Neu starten' : 'Neu verbinden'}</Button>
                </div>
            )}
            {phase.k === 'connecting' && (
                <div className={s.overlay}><div className={s.waiting}>
                    <Spinner appearance="inverted" label={p.local && !(p.local.admin && attempt.text) ? `Starte ${p.local.name} …` : attempt.text || `Verbinde mit ${p.host.ip} …`} labelPosition="below"/>
                    {(!p.local || p.local.admin) && <Button size="small" onClick={() => App.SSHClose(p.sid)}>Abbrechen</Button>}
                </div></div>
            )}
            {phase.k === 'auth' && (
                <SessionCard key="auth" active={p.active} panelOpen={p.panelOpen} overlay={s.overlay}>
                    <form className={s.card} onSubmit={e => {
                        e.preventDefault()
                        submitAuth()
                    }}>
                        <div className={s.head}><LockClosed20Regular/><Subtitle2>Anmeldung an {p.host.name}</Subtitle2></div>
                        {phase.message && phase.message !== 'Anmeldung fehlgeschlagen' &&
                            <MessageBar intent={phase.message === login.info?.hint ? 'info' : 'warning'}><MessageBarBody>{phase.message}</MessageBarBody></MessageBar>}
                        <Field label="Benutzer"><Input value={user} onChange={(_, d) => setUser(d.value)}/></Field>
                        <Field label="Passwort">
                            <Input type="password" value={password} autoFocus onChange={(_, d) => setPassword(d.value)}/>
                        </Field>
                        <RememberBox info={login.info} checked={login.remember} onChange={login.setRemember}/>
                        {!login.info?.profile &&
                            <Caption1>Tipp: Mit einem Anmeldeprofil oder einem SSH-Schlüssel entfällt diese Abfrage.</Caption1>}
                        <div className={s.actions}><Button appearance="primary" type="submit">Verbinden</Button></div>
                    </form>
                </SessionCard>
            )}
            {phase.k === 'hostkey' && (
                <SessionCard key="hostkey" active={p.active} panelOpen={p.panelOpen} overlay={s.overlay}>
                    <div className={s.card}>
                        <div className={s.head}><ShieldKeyhole20Regular/><Subtitle2>Unbekannter Server</Subtitle2></div>
                        <Body1>Mit {phase.message.startsWith('Sprunghost') ? `dem ${phase.message.split(':')[0]}` : p.host.ip}{' '}wurde noch nie verbunden. Stimmt der Fingerabdruck des Servers?</Body1>
                        <div className={s.mono}>{phase.fingerprint}</div>
                        <div className={s.actions}>
                            <Button onClick={() => {
                                typed.current = ''
                                setPhase({k: 'error', message: 'Verbindung abgebrochen'})
                            }}>Abbrechen</Button>
                            <Button appearance="primary" onClick={() => {
                                trusted.current = phase.fingerprint
                                connect({user, password: typed.current || password, trust: phase.fingerprint, remember: login.remember})
                            }}>Vertrauen und verbinden</Button>
                        </div>
                    </div>
                </SessionCard>
            )}
            {phase.k === 'error' && (
                <SessionCard key="error" active={p.active} panelOpen={p.panelOpen} overlay={s.overlay}>
                    <div className={s.card}>
                        <MessageBar intent="error" layout="multiline">
                            <MessageBarBody><MessageBarTitle>{phase.team ? TEAM_TITLE : phase.agent ? keyProblemTitle(phase.agent) : (p.local ? 'Konsole nicht gestartet' : 'Keine Verbindung')}</MessageBarTitle>{phase.message}</MessageBarBody>
                        </MessageBar>
                        <div className={s.actions}>
                            <Button appearance="primary" icon={<ArrowSync20Regular/>}
                                    onClick={() => connect({user, password, trust: trusted.current})}>{phase.agent ? 'Nochmal versuchen' : 'Erneut versuchen'}</Button>
                            {!!phase.team && <Button onClick={async () => {
                                await App.UseOwnLogin(p.sid, phase.team!)
                                connect({user, password, trust: trusted.current})
                            }}>{OWN_LOGIN}</Button>}
                            {phase.agent && <Button onClick={() => {
                                login.refresh()
                                setPhase({k: 'auth', message: '', user})
                                p.onState('waiting')
                            }}>Mit Passwort anmelden</Button>}
                            {phase.agent && p.onClose && <Button onClick={p.onClose}>Abbrechen</Button>}
                        </div>
                    </div>
                </SessionCard>
            )}
        </div>
    )
}
