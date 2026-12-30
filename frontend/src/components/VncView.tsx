import {useCallback, useEffect, useRef, useState} from 'react'
import RFB from '@novnc/novnc'
import {
    Body1, Button, Caption1, Field, Input, makeStyles, MessageBar, MessageBarBody, MessageBarTitle, Spinner, Subtitle2, tokens,
} from '@fluentui/react-components'
import {useTabsterAttributes} from '@fluentui/react-tabster'
import {ArrowSync20Regular, ClipboardPaste20Regular, Keyboard20Regular, LockClosed20Regular, LockOpen16Regular, ShieldKeyhole20Regular} from '@fluentui/react-icons'
import {App, errMsg, EventsOn, Host, isTeamProblem, main, OWN_LOGIN, TEAM_TITLE} from '../api'
import {useAttempt} from '../lib/attempt'
import {VncChannel} from '../lib/vncChannel'
import {ClipboardGetText, ClipboardSetText} from '../../wailsjs/runtime/runtime'
import {useNotify} from './notify'
import {RememberBox, useLoginPrompt} from './LoginPrompt'
import SessionCard from './SessionCard'

const useStyles = makeStyles({
    wrap: {position: 'relative', flexGrow: 1, minHeight: 0, display: 'flex', flexDirection: 'column', backgroundColor: '#0c0c0c'},
    bar: {
        display: 'flex', alignItems: 'center', gap: '8px', padding: '4px 12px', flexWrap: 'wrap', flexShrink: 0,
        backgroundColor: tokens.colorNeutralBackground1, color: tokens.colorNeutralForeground1,
        borderBottom: `1px solid ${tokens.colorNeutralStroke2}`,
    },
    plain: {display: 'flex', alignItems: 'center', gap: '4px', color: tokens.colorPaletteDarkOrangeForeground1, marginRight: 'auto'},
    screen: {flexGrow: 1, minHeight: 0, minWidth: 0, overflow: 'hidden'},
    overlay: {
        position: 'absolute', inset: 0, display: 'grid', placeItems: 'center',
        backgroundColor: 'rgba(12,12,12,.82)', zIndex: 2,
    },
    card: {
        width: '440px', maxWidth: '100%', boxSizing: 'border-box', padding: '20px 24px', borderRadius: tokens.borderRadiusXLarge,
        backgroundColor: tokens.colorNeutralBackground1, boxShadow: tokens.shadow28,
        display: 'flex', flexDirection: 'column', gap: '12px', color: tokens.colorNeutralForeground1,
    },
    waiting: {display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '16px', maxWidth: '420px', textAlign: 'center'},
    head: {display: 'flex', gap: '10px', alignItems: 'center'},
    mono: {fontFamily: tokens.fontFamilyMonospace, wordBreak: 'break-all', fontSize: tokens.fontSizeBase200},
    actions: {display: 'flex', gap: '8px', justifyContent: 'flex-end'},
})

type Phase =
    | { k: 'connecting' }
    | { k: 'auth'; message: string }
    | { k: 'hostkey'; fingerprint: string; message: string }
    | { k: 'error'; message: string; ended?: boolean; team?: number }
    | { k: 'connected' }

// More than this is not a text someone wants to paste.
const MAX_CLIPBOARD = 1_000_000

const isPaste = (e: KeyboardEvent) => e.ctrlKey && !e.altKey && e.code === 'KeyV' || e.shiftKey && !e.ctrlKey && e.code === 'Insert'

/** A VNC server in a tab. active is false while another tab is in front or Raxoon is locked. */
export default function VncView(p: { sid: string; host: Host; active: boolean; panelOpen?: boolean; onState: (s: string) => void }) {
    const s = useStyles()
    const notify = useNotify()
    // Tab belongs to the server, not to Fluent's focus navigation.
    const keepTab = useTabsterAttributes({focusable: {ignoreKeydown: {Tab: true}}})
    const el = useRef<HTMLDivElement>(null)
    const rfb = useRef<RFB | null>(null)
    const channel = useRef<VncChannel | null>(null)
    const [phase, setPhase] = useState<Phase>({k: 'connecting'})
    const [password, setPassword] = useState('')
    const login = useLoginPrompt(p.host.id)
    const attempt = useAttempt(p.sid)
    const active = useRef(p.active)
    active.current = p.active
    // Typed password, only until the question about a jump host's fingerprint is answered.
    const typed = useRef({password: '', asked: false})
    const trusted = useRef('')
    const clip = useRef('') // text on this PC, read when the tab comes to the front
    const sent = useRef('') // text the server has already

    const drop = useCallback(() => {
        const r = rfb.current
        rfb.current = null
        channel.current?.close()
        channel.current = null
        try {
            r?.disconnect()
        } catch { /* already ended */
        }
        el.current?.replaceChildren()
    }, [])

    const connect = useCallback(async (cred: { password: string; asked: boolean }, remember = false) => {
        drop()
        setPhase({k: 'connecting'})
        p.onState('connecting')
        const ch = new VncChannel(p.sid)
        channel.current = ch
        let r: main.SSHResult
        try {
            r = await attempt.run(() => App.VNCOpen(p.sid, p.host.id, cred.password, trusted.current, cred.asked, remember))
            if (channel.current !== ch) return // the tab was closed meanwhile
            if (r.ok) {
                const view = new RFB(el.current!, ch, {shared: true})
                view.scaleViewport = true
                view.background = '#0c0c0c'
                view.viewOnly = !active.current
                view.addEventListener('clipboard', e => {
                    const text = String((e as CustomEvent).detail?.text ?? '')
                    if (!active.current || !text || text.length > MAX_CLIPBOARD) return
                    clip.current = sent.current = text
                    ClipboardSetText(text)
                })
                // noVNC gave up by itself: data it does not understand.
                view.addEventListener('disconnect', () => {
                    if (rfb.current !== view) return
                    App.VNCClose(p.sid)
                    drop()
                    setPhase({k: 'error', ended: true, message: 'Das Bild des Servers konnte nicht gelesen werden.'})
                    p.onState('error')
                })
                rfb.current = view
                sent.current = ''
                ch.start()
            }
        } catch (e) {
            App.VNCClose(p.sid)
            typed.current = {password: '', asked: false}
            drop()
            setPhase({k: 'error', message: errMsg(e)})
            p.onState('error')
            return
        }
        typed.current = r.code === 'hostkey-unknown' ? cred : {password: '', asked: false}
        if (r.ok) {
            setPhase({k: 'connected'})
            p.onState('connected')
            return
        }
        if (r.code === 'auth-required') {
            login.refresh()
            setPhase({k: 'auth', message: r.message})
            p.onState('waiting')
        } else if (r.code === 'hostkey-unknown') {
            setPhase({k: 'hostkey', fingerprint: r.fingerprint, message: r.message})
            p.onState('waiting')
        } else {
            setPhase({k: 'error', message: r.message, team: isTeamProblem(r.code) ? r.teamHost : undefined})
            p.onState('error')
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [p.sid, p.host.id, drop])

    useEffect(() => {
        const offData = EventsOn('vnc:data', (sid: string, b64: string) => {
            if (sid === p.sid) channel.current?.receive(b64)
        })
        const offClosed = EventsOn('vnc:closed', (sid: string, msg: string) => {
            if (sid !== p.sid) return
            drop()
            setPhase({k: 'error', ended: true, message: msg})
            p.onState('closed')
        })
        connect({password: '', asked: false})
        return () => {
            offData()
            offClosed()
            drop()
            App.VNCClose(p.sid)
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])

    // Keyboard and clipboard only work for the tab in front.
    useEffect(() => {
        const view = rfb.current
        if (phase.k !== 'connected' || !view) return
        view.viewOnly = !p.active
        if (!p.active) return
        view.focus({preventScroll: true})
        const read = () => ClipboardGetText().then(t => { clip.current = t ?? '' }).catch(() => undefined)
        read()
        window.addEventListener('focus', read)
        return () => window.removeEventListener('focus', read)
    }, [p.active, phase.k])

    // The text of this PC only goes to the server when the user pastes it there.
    const offer = (force: boolean) => {
        const text = clip.current
        if (!text || !force && text === sent.current) return
        if (text.length > MAX_CLIPBOARD) {
            notify('error', 'Text zu groß', 'Die Zwischenablage ist zu groß für VNC.')
            return
        }
        sent.current = text
        rfb.current?.clipboardPasteFrom(text)
    }
    const sendClipboard = async () => {
        clip.current = await ClipboardGetText().catch(() => '') ?? ''
        if (clip.current) {
            offer(true)
            notify('success', 'Zwischenablage übertragen', 'Auf dem Server jetzt wie gewohnt einfügen.')
        } else notify('info', 'Die Zwischenablage enthält keinen Text')
        rfb.current?.focus()
    }

    const submit = () => {
        const cred = {password, asked: true}
        setPassword('') // not kept after the attempt
        connect(cred, login.remember)
    }
    const viaJump = (p.host.jumpHostIds ?? []).some(id => id !== p.host.id)

    return (
        <div className={s.wrap}>
            {phase.k === 'connected' && (
                <div className={s.bar}>
                    <span className={s.plain} title="VNC überträgt Bild und Eingaben ohne Verschlüsselung. Für Server außerhalb des eigenen Netzes einen Sprung-Host verwenden.">
                        <LockOpen16Regular/>
                        <Caption1>{viaJump ? 'Ab dem Sprung-Host nicht verschlüsselt' : 'Nicht verschlüsselt: im Netz mitlesbar'}</Caption1>
                    </span>
                    <Button size="small" appearance="subtle" icon={<ClipboardPaste20Regular/>} onClick={sendClipboard}
                            title="Text dieses PCs auf den Server übertragen (Strg+V macht das von selbst)">Zwischenablage senden</Button>
                    <Button size="small" appearance="subtle" icon={<Keyboard20Regular/>} onClick={() => {
                        rfb.current?.sendCtrlAltDel()
                        rfb.current?.focus()
                    }}>Strg+Alt+Entf</Button>
                </div>
            )}
            <div ref={el} className={s.screen} data-vnc="" {...keepTab}
                 onKeyDownCapture={e => { if (isPaste(e.nativeEvent)) offer(false) }}/>
            {phase.k === 'connecting' && (
                <div className={s.overlay}><div className={s.waiting}>
                    <Spinner appearance="inverted" label={attempt.text || `Verbinde mit ${p.host.ip} …`} labelPosition="below"/>
                    <Button size="small" onClick={() => App.VNCClose(p.sid)}>Abbrechen</Button>
                </div></div>
            )}
            {phase.k === 'auth' && (
                <SessionCard key="auth" active={p.active} panelOpen={p.panelOpen} overlay={s.overlay}>
                    <form className={s.card} onSubmit={e => {
                        e.preventDefault()
                        submit()
                    }}>
                        <div className={s.head}><LockClosed20Regular/><Subtitle2>Anmeldung an {p.host.name}</Subtitle2></div>
                        {phase.message && <MessageBar layout="multiline" intent={phase.message.includes('falsch') ? 'warning' : 'info'}><MessageBarBody>{phase.message}</MessageBarBody></MessageBar>}
                        <Field label="VNC-Passwort" hint="Leer lassen, wenn der Server keins verlangt. VNC nutzt nur die ersten 8 Zeichen.">
                            <Input type="password" value={password} autoFocus onChange={(_, d) => setPassword(d.value)}/>
                        </Field>
                        <RememberBox info={login.info} checked={login.remember} onChange={login.setRemember}/>
                        <div className={s.actions}><Button appearance="primary" type="submit">Verbinden</Button></div>
                    </form>
                </SessionCard>
            )}
            {phase.k === 'hostkey' && (
                <SessionCard key="hostkey" active={p.active} panelOpen={p.panelOpen} overlay={s.overlay}>
                    <div className={s.card}>
                        <div className={s.head}><ShieldKeyhole20Regular/><Subtitle2>Unbekannter Server</Subtitle2></div>
                        <Body1>Mit dem {phase.message.split(':')[0]} wurde noch nie verbunden. Stimmt der Fingerabdruck des Servers?</Body1>
                        <div className={s.mono}>{phase.fingerprint}</div>
                        <div className={s.actions}>
                            <Button onClick={() => {
                                typed.current = {password: '', asked: false}
                                setPhase({k: 'error', message: 'Verbindung abgebrochen'})
                                p.onState('error')
                            }}>Abbrechen</Button>
                            <Button appearance="primary" onClick={() => {
                                trusted.current = phase.fingerprint
                                connect(typed.current, login.remember)
                            }}>Vertrauen und verbinden</Button>
                        </div>
                    </div>
                </SessionCard>
            )}
            {phase.k === 'error' && (
                <SessionCard key="error" active={p.active} panelOpen={p.panelOpen} overlay={s.overlay}>
                    <div className={s.card}>
                        <MessageBar intent={phase.ended ? 'warning' : 'error'} layout="multiline">
                            <MessageBarBody><MessageBarTitle>{phase.team ? TEAM_TITLE : phase.ended ? 'Verbindung beendet' : 'Keine Verbindung'}</MessageBarTitle>{phase.message}</MessageBarBody>
                        </MessageBar>
                        <div className={s.actions}>
                            <Button appearance="primary" icon={<ArrowSync20Regular/>}
                                    onClick={() => connect({password: '', asked: false})}>{phase.ended ? 'Neu verbinden' : 'Erneut versuchen'}</Button>
                            {!!phase.team && <Button onClick={async () => {
                                await App.UseOwnLogin(p.sid, phase.team!)
                                connect({password: '', asked: false})
                            }}>{OWN_LOGIN}</Button>}
                        </div>
                    </div>
                </SessionCard>
            )}
        </div>
    )
}
