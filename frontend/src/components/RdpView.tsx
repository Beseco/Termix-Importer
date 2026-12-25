import {useCallback, useEffect, useRef, useState} from 'react'
import {Body1, Button, Caption1, Field, Input, makeStyles, Spinner, tokens} from '@fluentui/react-components'
import {ArrowSync20Regular, Desktop24Regular} from '@fluentui/react-icons'
import {App, errMsg, EventsOn, Host, OWN_LOGIN} from '../api'
import {useAttempt} from '../lib/attempt'
import {RememberBox, useLoginPrompt} from './LoginPrompt'
import SessionCard from './SessionCard'

const useStyles = makeStyles({
    area: {
        position: 'relative', flexGrow: 1, minHeight: 0, display: 'grid', placeItems: 'center',
        backgroundColor: tokens.colorNeutralBackground3,
    },
    box: {display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '12px', textAlign: 'center', maxWidth: '420px'},
    dim: {color: tokens.colorNeutralForeground3},
    plain: {display: 'contents'},
    form: {display: 'flex', flexDirection: 'column', gap: '10px', width: '300px', textAlign: 'left'},
})

/**
 * Placeholder for an embedded Remote Desktop session. The native mstsc window
 * is laid over exactly this element (it can't be part of the web page), so
 * its position is synced on every layout change and it's hidden whenever
 * the tab is not visible or an overlay needs the space.
 */
export default function RdpView(p: {
    sid: string
    host: Host
    visible: boolean
    active: boolean // this tab is in front (visible is also false behind a panel)
    panelOpen?: boolean
    selfTest?: boolean
    offline?: boolean // hosts from the offline copy or a host file: the password is asked here
    onState: (s: string) => void
}) {
    const s = useStyles()
    const el = useRef<HTMLDivElement>(null)
    const [state, setState] = useState<'starting' | 'attached' | 'closed' | 'error' | 'auth'>('starting')
    const [message, setMessage] = useState('')
    const [team, setTeam] = useState(0) // server whose team login failed
    const [user, setUser] = useState('')
    const [password, setPassword] = useState('')
    const login = useLoginPrompt(p.host.id)
    const attempt = useAttempt(p.sid)
    const visibleRef = useRef(p.visible)
    visibleRef.current = p.visible

    const sync = useCallback(() => {
        const node = el.current
        if (!node) return
        const r = node.getBoundingClientRect()
        const dpr = window.devicePixelRatio || 1
        App.RDPBounds(p.sid, Math.round(r.left * dpr), Math.round(r.top * dpr),
            Math.round(r.width * dpr), Math.round(r.height * dpr), visibleRef.current && r.width > 0)
    }, [p.sid])

    const start = useCallback(async (cred?: { user: string; password: string; remember: boolean }) => {
        setState('starting')
        setMessage('')
        setTeam(0)
        p.onState('connecting')
        const r = el.current?.getBoundingClientRect()
        const dpr = window.devicePixelRatio || 1
        try {
            if (p.selfTest) await App.EmbedSelfTest(p.sid)
            else await attempt.run(() => App.RDPOpen(p.sid, p.host.id, Math.round((r?.width ?? 1280) * dpr), Math.round((r?.height ?? 800) * dpr),
                Math.round(dpr * 100), cred?.user ?? '', cred?.password ?? '', !!cred?.remember))
            sync()
        } catch (e) {
            const m = errMsg(e)
            if (m.startsWith('auth-required:')) { // no Termix password or a login profile without one: ask here
                setUser(u => u || m.slice('auth-required:'.length))
                login.refresh()
                setState('auth')
                p.onState('waiting')
                return
            }
            setState('error')
            const t = /^team-login:(\d+):([^]*)$/.exec(m)
            setTeam(t ? Number(t[1]) : 0)
            setMessage(t ? t[2] : m)
            p.onState('error')
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [p.sid, p.host.id, sync])

    useEffect(() => {
        const offA = EventsOn('rdp:attached', (sid: string) => {
            if (sid !== p.sid) return
            setState('attached')
            p.onState('connected')
            sync()
        })
        const offC = EventsOn('rdp:closed', (sid: string, msg: string, teamHost?: number) => {
            if (sid !== p.sid) return
            setState('closed')
            setTeam(teamHost ?? 0)
            setMessage(msg)
            p.onState('closed')
        })
        const ro = new ResizeObserver(sync)
        ro.observe(el.current!)
        window.addEventListener('resize', sync)
        start()
        return () => {
            offA()
            offC()
            ro.disconnect()
            window.removeEventListener('resize', sync)
            App.RDPClose(p.sid)
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])

    useEffect(() => {
        sync()
        if (p.visible && state === 'attached') App.RDPFocus(p.sid)
    }, [p.visible, state, sync, p.sid])

    return (
        <div ref={el} className={s.area}>
            <div className={s.box}>
                {state === 'starting' && <>
                    <Spinner/>
                    <Body1>{attempt.text || `Remote Desktop zu ${p.host.name} wird gestartet …`}</Body1>
                    <Caption1 className={s.dim}>
                        {p.offline ? 'Offline — das Kennwort wird beim Verbinden abgefragt.' : 'Die Anmeldung kommt aus dem Team-Zugang des Servers, Ihrem Anmeldeprofil oder Termix.'}
                        {' '}Eine Zertifikatswarnung des Servers erscheint als eigenes Fenster.
                    </Caption1>
                </>}
                {state === 'attached' && <Desktop24Regular/>}
                {state === 'auth' && <SessionCard active={p.active} panelOpen={p.panelOpen} overlay={s.plain}><form className={s.form} onSubmit={e => {
                    e.preventDefault()
                    const cred = {user, password, remember: login.remember}
                    setPassword('') // not kept after the attempt
                    start(cred)
                }}>
                    <Body1>Anmeldung an {p.host.name}</Body1>
                    <Caption1 className={s.dim}>{login.info?.hint || (p.offline ? 'Offline — Termix liefert keine Zugangsdaten.' : 'Termix liefert kein Kennwort für diesen Host.')}</Caption1>
                    <Field label="Benutzer"><Input value={user} onChange={(_, d) => setUser(d.value)}/></Field>
                    <Field label="Kennwort"><Input type="password" value={password} autoFocus
                                                   onChange={(_, d) => setPassword(d.value)}/></Field>
                    <RememberBox info={login.info} checked={login.remember} onChange={login.setRemember}/>
                    <Button appearance="primary" type="submit" disabled={!password}>Verbinden</Button>
                </form></SessionCard>}
                {(state === 'closed' || state === 'error') && <>
                    <Desktop24Regular/>
                    <Body1>{state === 'closed' ? 'Die Remote-Desktop-Sitzung wurde beendet.' : 'Remote Desktop konnte nicht gestartet werden.'}</Body1>
                    {message && <Caption1 className={s.dim}>{message}</Caption1>}
                    {state === 'closed' && team > 0 && <Caption1 className={s.dim}>Angemeldet wurde mit dem Team-Zugang des Servers.</Caption1>}
                    <Button appearance="primary" icon={<ArrowSync20Regular/>} onClick={() => start()}>Neu verbinden</Button>
                    {team > 0 && <Button onClick={async () => {
                        await App.UseOwnLogin(p.sid, team)
                        start()
                    }}>{OWN_LOGIN}</Button>}
                </>}
            </div>
        </div>
    )
}
