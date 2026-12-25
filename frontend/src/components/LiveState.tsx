import {FormEvent, ReactNode, useCallback, useEffect, useRef, useState} from 'react'
import {
    Button,
    Caption1,
    Caption1Strong,
    Field,
    Input,
    makeStyles,
    MessageBar,
    MessageBarBody,
    MessageBarTitle,
    ProgressBar,
    Spinner,
    Subtitle2,
    tokens,
} from '@fluentui/react-components'
import {ArrowSync20Regular, Pulse20Regular, ShieldKeyhole20Regular, Stop20Regular} from '@fluentui/react-icons'
import {App, errMsg, Host, isKeyProblem, isTeamProblem, livestate, main, OWN_LOGIN, TEAM_TITLE} from '../api'
import {useAttempt} from '../lib/attempt'
import {duration, percent, rate, size} from '../lib/units'
import {RememberBox, useLoginPrompt} from './LoginPrompt'

const EVERY = 5000 // ms between two queries
const KEEP = 60 // CPU values of the small curve; gone when the view is closed
const FULL = 90 // percent from which a disk is called nearly full

const useStyles = makeStyles({
    box: {display: 'flex', flexDirection: 'column', gap: '12px', borderTop: `1px solid ${tokens.colorNeutralStroke2}`, paddingTop: '14px'},
    head: {display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap'},
    grow: {flexGrow: 1},
    dim: {color: tokens.colorNeutralForeground3},
    actions: {display: 'flex', gap: '8px', flexWrap: 'wrap'},
    form: {display: 'flex', flexDirection: 'column', gap: '10px'},
    mono: {fontFamily: tokens.fontFamilyMonospace, overflowWrap: 'anywhere'},
    group: {display: 'flex', flexDirection: 'column', gap: '8px'},
    item: {display: 'flex', flexDirection: 'column', gap: '4px'},
    line: {display: 'flex', justifyContent: 'space-between', gap: '12px', flexWrap: 'wrap'},
    name: {overflowWrap: 'anywhere', minWidth: 0},
    curve: {display: 'block', width: '100%', height: '36px'},
    facts: {display: 'grid', gridTemplateColumns: '104px minmax(0, 1fr)', gap: '6px 12px', margin: 0},
    value: {margin: 0, overflowWrap: 'anywhere'},
})

type Phase =
    | { k: 'idle' }
    | { k: 'connecting' }
    | { k: 'auth'; message: string }
    | { k: 'hostkey'; fingerprint: string }
    | { k: 'error'; message: string; agent?: boolean; team?: number }
    | { k: 'live'; state: livestate.State }

let counter = 0

/** Live state of a Linux server over SSH: starts with a button, then asks again while the view is visible. */
export default function LiveState(p: { host: Host; active: boolean }) {
    const s = useStyles()
    const [sid] = useState(() => `v${Date.now()}-${++counter}`)
    const [phase, setPhase] = useState<Phase>({k: 'idle'})
    const [cpu, setCpu] = useState<number[]>([])
    const [user, setUser] = useState('')
    const [password, setPassword] = useState('')
    const login = useLoginPrompt(p.host.id)
    const attempt = useAttempt(sid)
    // The typed password is needed again after the question for the fingerprint, then forgotten.
    const typed = useRef({user: '', password: '', remember: false})
    const trusted = useRef('')
    const round = useRef(0) // answers of an ended query are dropped

    const show = useCallback((r: main.LiveResult) => {
        const l = r.login
        if (l.code !== 'hostkey-unknown') typed.current = {user: '', password: '', remember: false}
        if (l.ok && r.state) {
            const v = r.state.cpu
            if (typeof v === 'number') setCpu(c => [...c, v].slice(-KEEP))
            setPhase({k: 'live', state: r.state})
            return
        }
        if (l.user) setUser(u => u || l.user)
        if (l.code === 'auth-required') {
            login.refresh()
            setPhase({k: 'auth', message: l.message})
        } else if (l.code === 'hostkey-unknown') setPhase({k: 'hostkey', fingerprint: l.fingerprint})
        else setPhase({k: 'error', message: l.message || 'Keine Antwort vom Server.', agent: isKeyProblem(l.code), team: isTeamProblem(l.code) ? l.teamHost : undefined})
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [login.refresh])

    const open = async () => {
        const n = ++round.current
        const t = typed.current
        setPhase({k: 'connecting'})
        setCpu([])
        try {
            const r = await attempt.run(() => App.LiveOpen(sid, p.host.id, t.user, t.password, trusted.current, t.remember))
            if (n === round.current) show(r)
        } catch (e) {
            if (n !== round.current) return
            App.LiveClose(sid)
            setPhase({k: 'error', message: errMsg(e)})
        }
    }

    const stop = () => {
        round.current++
        typed.current = {user: '', password: '', remember: false}
        setPassword('')
        App.LiveClose(sid)
        setPhase({k: 'idle'})
    }

    useEffect(() => () => {
        round.current++
        App.LiveClose(sid)
    }, [sid])

    // Next query a while after the last answer – never two at once, none while hidden or locked.
    const live = phase.k === 'live'
    const [tick, setTick] = useState(0)
    const last = useRef(0)
    useEffect(() => {
        if (!live || !p.active) return
        const n = round.current
        const t = window.setTimeout(async () => {
            last.current = Date.now()
            try {
                const r = await attempt.run(() => App.LiveRefresh(sid))
                if (n !== round.current) return
                if (r.login.code !== 'locked') show(r)
            } catch (e) {
                if (n !== round.current) return
                App.LiveClose(sid)
                setPhase({k: 'error', message: errMsg(e)})
            }
            setTick(x => x + 1)
        }, last.current && Date.now() - last.current > 2 * EVERY ? 0 : EVERY)
        return () => window.clearTimeout(t)
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [live, p.active, tick, sid])

    const submit = (e: FormEvent) => {
        e.preventDefault()
        typed.current = {user, password, remember: login.remember}
        setPassword('')
        open()
    }

    return (
        <section className={s.box} aria-label="Live-Zustand">
            <div className={s.head}>
                <Subtitle2 className={s.grow}>Live-Zustand</Subtitle2>
                {live && <Button size="small" icon={<Stop20Regular/>} onClick={stop}>Beenden</Button>}
            </div>
            {phase.k === 'idle' && <>
                <Caption1 className={s.dim}>Auslastung, Speicher, Laufwerke und Netz eines Linux-Servers. Raxoon meldet sich dafür per SSH an und liest nur; nichts wird gespeichert.</Caption1>
                <div><Button icon={<Pulse20Regular/>} onClick={open}>Live-Zustand abfragen</Button></div>
            </>}
            {phase.k === 'connecting' && (
                <div className={s.form}>
                    <Spinner size="tiny" labelPosition="after" label={attempt.text || 'Verbinde …'}/>
                    <div className={s.actions}><Button size="small" onClick={stop}>Abbrechen</Button></div>
                </div>
            )}
            {phase.k === 'auth' && (
                <form className={s.form} onSubmit={submit}>
                    {phase.message && <Caption1>{phase.message}</Caption1>}
                    <Field label="Benutzer"><Input value={user} autoComplete="off" onChange={(_, d) => setUser(d.value)}/></Field>
                    <Field label="Passwort"><Input type="password" value={password} autoComplete="off" autoFocus onChange={(_, d) => setPassword(d.value)}/></Field>
                    <RememberBox info={login.info} checked={login.remember} onChange={login.setRemember}/>
                    <div className={s.actions}>
                        <Button type="submit" appearance="primary" disabled={!user || !password}>Anmelden</Button>
                        <Button onClick={stop}>Abbrechen</Button>
                    </div>
                </form>
            )}
            {phase.k === 'hostkey' && (
                <div className={s.form}>
                    <div className={s.head}><ShieldKeyhole20Regular/><Caption1Strong>Unbekannter Server</Caption1Strong></div>
                    <Caption1>Raxoon verbindet sich zum ersten Mal mit diesem Server. Bitte den Fingerabdruck vergleichen:</Caption1>
                    <Caption1 className={s.mono}>{phase.fingerprint}</Caption1>
                    <div className={s.actions}>
                        <Button appearance="primary" onClick={() => {
                            trusted.current = phase.fingerprint
                            open()
                        }}>Vertrauen und abfragen</Button>
                        <Button onClick={stop}>Abbrechen</Button>
                    </div>
                </div>
            )}
            {phase.k === 'error' && <>
                <MessageBar intent="error" layout="multiline">
                    <MessageBarBody><MessageBarTitle>{phase.team ? TEAM_TITLE : 'Live-Zustand nicht verfügbar'}</MessageBarTitle>{phase.message}</MessageBarBody>
                </MessageBar>
                <div className={s.actions}>
                    <Button icon={<ArrowSync20Regular/>} onClick={open}>Erneut versuchen</Button>
                            {!!phase.team && <Button onClick={async () => {
                                await App.UseOwnLogin(sid, phase.team!)
                                open()
                            }}>{OWN_LOGIN}</Button>}
                    {phase.agent && <Button onClick={() => {
                        login.refresh()
                        setPhase({k: 'auth', message: ''})
                    }}>Mit Passwort anmelden</Button>}
                </div>
            </>}
            {phase.k === 'live' && <Values state={phase.state} cpu={cpu}/>}
        </section>
    )
}

/** Values as text with a bar; what the server does not report is left out. */
function Values(p: { state: livestate.State; cpu: number[] }) {
    const s = useStyles()
    const st = p.state
    const bar = (key: string, name: string, value: number, text: string, warn = '') => (
        <div key={key} className={s.item}>
            <div className={s.line}>
                <Caption1Strong className={s.name}>{name}</Caption1Strong>
                <Caption1>{warn && <b>{warn} · </b>}{text}</Caption1>
            </div>
            <ProgressBar value={Math.min(1, value / 100)} thickness="large" color={warn ? 'warning' : 'brand'} aria-label={name}/>
        </div>
    )
    const usage = (u: livestate.Usage) => `${percent(100 * u.used / u.total)} · ${size(u.used)} von ${size(u.total)}`
    const facts: [string, ReactNode][] = [
        ['System', st.os],
        ['Kernel', [st.kernel, st.arch].filter(Boolean).join(' · ')],
        ['Name', st.hostname],
        ['Laufzeit', st.uptime > 0 && duration(st.uptime)],
        ['Last', st.load?.length === 3 && `${st.load.map(l => l.toLocaleString('de-DE', {maximumFractionDigits: 2})).join(' / ')} (1, 5, 15 Min.)`],
    ]
    return <>
        <div className={s.group}>
            {typeof st.cpu === 'number' && <>
                {bar('cpu', 'CPU', st.cpu, `${percent(st.cpu)}${st.cores ? ` · ${st.cores} ${st.cores === 1 ? 'Kern' : 'Kerne'}` : ''}`)}
                {p.cpu.length > 1 && <Curve values={p.cpu}/>}
            </>}
            {st.memory && bar('mem', 'Arbeitsspeicher', 100 * st.memory.used / st.memory.total, usage(st.memory))}
            {st.swap && bar('swap', 'Auslagerung', 100 * st.swap.used / st.swap.total, usage(st.swap))}
        </div>
        {st.disks?.length > 0 && (
            <div className={s.group}>
                <Caption1 className={s.dim}>Laufwerke</Caption1>
                {st.disks.map(d => bar(d.mount, d.mount, d.percent, `${percent(d.percent)} · ${size(d.used)} von ${size(d.total)}`, d.percent >= FULL ? 'fast voll' : ''))}
            </div>
        )}
        {st.networks?.length > 0 && (
            <div className={s.group}>
                <Caption1 className={s.dim}>Netzwerk</Caption1>
                {st.networks.map(n => (
                    <div key={n.name} className={s.item}>
                        <div className={s.line}>
                            <Caption1Strong className={s.name}>{n.name}</Caption1Strong>
                            {typeof n.rx === 'number' && typeof n.tx === 'number' &&
                                <Caption1>Empfang {rate(n.rx)} · Senden {rate(n.tx)}</Caption1>}
                        </div>
                        {n.addresses?.length > 0 && <Caption1 className={s.name}>{n.addresses.join(', ')}</Caption1>}
                    </div>
                ))}
            </div>
        )}
        {st.temperatures?.length > 0 && (
            <div className={s.group}>
                <Caption1 className={s.dim}>Temperaturen</Caption1>
                <div>{st.temperatures.map(t => (
                    <div key={t.name} className={s.line}>
                        <Caption1 className={s.name}>{t.name}</Caption1>
                        <Caption1>{Math.round(t.celsius)} °C</Caption1>
                    </div>
                ))}</div>
            </div>
        )}
        <dl className={s.facts}>
            {facts.filter(([, v]) => v).map(([k, v]) => [
                <dt key={k}><Caption1 className={s.dim}>{k}</Caption1></dt>,
                <dd key={k + ':'} className={s.value}><Caption1>{v}</Caption1></dd>,
            ])}
        </dl>
    </>
}

/** CPU load since the view was opened, always from 0 to 100 percent. */
function Curve(p: { values: number[] }) {
    const s = useStyles()
    const W = 300, H = 36, step = W / (KEEP - 1)
    const x0 = W - (p.values.length - 1) * step
    const y = (v: number) => H - 2 - v / 100 * (H - 4)
    return (
        <svg className={s.curve} viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img"
             aria-label={`CPU-Verlauf seit dem Öffnen, zuletzt ${percent(p.values[p.values.length - 1])}`}>
            <line x1={0} x2={W} y1={H - 1} y2={H - 1} stroke={tokens.colorNeutralStroke2} vectorEffect="non-scaling-stroke"/>
            <polyline points={p.values.map((v, i) => `${x0 + i * step},${y(v)}`).join(' ')} fill="none" stroke={tokens.colorBrandStroke1}
                      strokeWidth={2} strokeLinejoin="round" vectorEffect="non-scaling-stroke"/>
            {p.values.map((v, i) => (
                <rect key={i} x={x0 + (i - .5) * step} width={step} y={0} height={H} fill="transparent"><title>{percent(v)}</title></rect>
            ))}
        </svg>
    )
}
