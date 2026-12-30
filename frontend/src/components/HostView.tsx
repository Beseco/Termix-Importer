import {ReactNode, useEffect, useState} from 'react'
import {
    Badge,
    Button,
    Caption1,
    makeStyles,
    mergeClasses,
    MessageBar,
    MessageBarBody,
    Subtitle2,
    tokens,
    Tooltip,
} from '@fluentui/react-components'
import {Add20Regular, Desktop20Regular, Dismiss20Regular, Edit20Regular, PeopleTeam20Regular, PlugConnected20Regular, WindowConsole20Regular} from '@fluentui/react-icons'
import {App, CONNECTION_LABEL, formatDate, Host, hostsource, HostState, isLoginTag, loginProfileOf, main, relativeTime, STATUS_COLOR, STATUS_LABEL} from '../api'
import {isTier} from '../lib/tiers'
import LiveState from './LiveState'

const NARROW = '@container (max-width: 780px)'

const useStyles = makeStyles({
    panel: {
        width: '380px', flexShrink: 0, boxSizing: 'border-box', overflowY: 'auto', minHeight: 0,
        display: 'flex', flexDirection: 'column', gap: '16px', padding: '14px 16px',
        borderLeft: `1px solid ${tokens.colorNeutralStroke2}`, backgroundColor: tokens.colorNeutralBackground1,
        [NARROW]: {position: 'absolute', inset: 0, width: 'auto', zIndex: 2, borderLeftWidth: 0},
    },
    // Just opened: lies over the list and lets clicks through, so the second click of a
    // double click still reaches the row and nothing moves under the pointer.
    fresh: {position: 'absolute', top: 0, right: 0, bottom: 0, zIndex: 2, pointerEvents: 'none'},
    head: {display: 'flex', alignItems: 'flex-start', gap: '10px'},
    title: {flexGrow: 1, minWidth: 0, overflowWrap: 'anywhere'},
    status: {display: 'flex', alignItems: 'center', gap: '6px', color: tokens.colorNeutralForeground3},
    dot: {width: '8px', height: '8px', borderRadius: '50%', flexShrink: 0},
    actions: {display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))', gap: '8px', '& button': {whiteSpace: 'nowrap'}},
    main: {gridColumn: '1 / -1'},
    facts: {display: 'grid', gridTemplateColumns: '104px minmax(0, 1fr)', gap: '8px 12px', margin: 0},
    label: {color: tokens.colorNeutralForeground3},
    value: {margin: 0, overflowWrap: 'anywhere', userSelect: 'text'},
    notes: {whiteSpace: 'pre-wrap'},
    tags: {display: 'flex', gap: '4px', flexWrap: 'wrap'},
    history: {display: 'flex', flexDirection: 'column', gap: '2px', color: tokens.colorNeutralForeground3},
})

/** Who created and last changed the entry (only the Zentrale knows). */
function History(p: { host: Host }) {
    const s = useStyles()
    const [h, setH] = useState<main.HostHistory | null>(null)
    useEffect(() => { // p.host is a new object after every reload of the list
        let live = true
        App.HostHistory(p.host.id).then(r => live && setH(r)).catch(() => live && setH(null))
        return () => {
            live = false
        }
    }, [p.host])
    if (!h?.created && !h?.changed && !h?.imported) return null
    const line = (what: string, c: main.HostChange) =>
        <Caption1 title={formatDate(c.at)}>{what} von {c.by} {relativeTime(c.at)}</Caption1>
    return (
        <div className={s.history} data-testid="verlauf">
            {h.created ? line('Erstellt', h.created) : h.imported && <Caption1>Aus Termix übernommen</Caption1>}
            {h.changed && line('Geändert', h.changed)}
        </div>
    )
}

export default function HostView(p: {
    host: Host
    status?: HostState
    access?: hostsource.HostAccess
    central: boolean
    active: boolean // visible: only then the live state is asked again
    blocked: string
    canEdit: boolean
    editHint?: string
    canCreate: boolean
    onConnect: () => void
    onEdit: () => void
    onShare?: () => void
    onNew: () => void
    onClose: () => void
}) {
    const s = useStyles()
    const h = p.host
    const [fresh, setFresh] = useState(true)
    useEffect(() => {
        const t = window.setTimeout(() => setFresh(false), 600)
        return () => window.clearTimeout(t)
    }, [])

    const profile = loginProfileOf(h.tags)
    const [login, setLogin] = useState<main.LoginPrompt | null>(null)
    useEffect(() => {
        setLogin(null)
        if (!profile) return
        let live = true
        App.LoginInfo(h.id).then(i => live && setLogin(i)).catch(() => undefined)
        return () => {
            live = false
        }
    }, [h, profile])

    const state = p.status?.state ?? 'unknown'
    const tierTag = (h.tags ?? []).find(isTier)
    const tags = (h.tags ?? []).filter(t => !isTier(t) && !isLoginTag(t))
    const user = h.connectionType === 'rdp' ? h.rdpUser || h.username : h.username
    const team = p.access?.credential
    const teamText = team && <>
        <b>{team.name}</b> ({team.kind === 'key' ? 'SSH-Schlüssel' : 'Passwort'})
        <Caption1 block className={s.label}>{!p.central ? 'Nur mit Verbindung zur Zentrale nutzbar.'
            : team.usable ? 'Gilt beim Verbinden, vor Anmeldeprofil und eigenem Konto.' : `Für dich nicht nutzbar: ${team.reason}`}</Caption1>
    </>
    const facts: [string, ReactNode][] = [
        ['Typ', CONNECTION_LABEL[h.connectionType] ?? (h.connectionType || 'SSH')],
        ['Adresse', `${h.ip}${h.port ? `:${h.port}` : ''}`],
        ['Ordner', h.folder],
        ['Team-Zugang', teamText],
        ['Benutzer', team?.usable && team.username || user || p.access?.account],
        ['Anmeldeprofil', profile && `${profile}${team?.usable ? ' (nur bei eigener Anmeldung)' : ''}${login?.profile && !login.found ? ' (bei dir nicht angelegt)' : ''}`],
        ['Tier', tierTag ?? (p.access && p.central ? `Tier ${p.access.tier}` : '')],
        ['Tags', tags.length > 0 && <span className={s.tags}>{tags.map(t => <Badge key={t} appearance="outline">{t}</Badge>)}</span>],
        ['Notizen', h.notes?.trim() && <span className={s.notes}>{h.notes.trim()}</span>],
    ]

    return (
        <aside className={mergeClasses(s.panel, fresh && s.fresh)} aria-label={`Ansicht ${h.name}`}>
            <div className={s.head}>
                {h.connectionType === 'rdp' || h.connectionType === 'vnc' ? <Desktop20Regular/> : <WindowConsole20Regular/>}
                <div className={s.title}>
                    <Subtitle2 block>{h.name || h.ip}</Subtitle2>
                    <Caption1 className={s.status} title={p.status?.detail}>
                        <span className={s.dot} style={{backgroundColor: STATUS_COLOR[state]}}/>{STATUS_LABEL[state]}
                    </Caption1>
                </div>
                <Button appearance="subtle" size="small" icon={<Dismiss20Regular/>} aria-label="Ansicht schließen" onClick={p.onClose}/>
            </div>
            {p.blocked && <MessageBar intent="warning" layout="multiline"><MessageBarBody>{p.blocked}</MessageBarBody></MessageBar>}
            <div className={s.actions}>
                <Button className={s.main} appearance="primary" size="large" icon={<PlugConnected20Regular/>} disabled={!!p.blocked}
                        onClick={p.onConnect}>Sitzung öffnen</Button>
                {p.canEdit ? <Button icon={<Edit20Regular/>} onClick={p.onEdit}>Bearbeiten</Button>
                    : <Tooltip content={p.editHint ?? ''} relationship="description">
                        <Button icon={<Edit20Regular/>} disabledFocusable>Bearbeiten</Button>
                    </Tooltip>}
                {p.onShare && <Button icon={<PeopleTeam20Regular/>} onClick={p.onShare}>Freigaben</Button>}
                <Button className={s.main} icon={<Add20Regular/>} disabled={!p.canCreate} onClick={p.onNew}>Neuer Eintrag hier</Button>
            </div>
            <dl className={s.facts}>
                {facts.filter(([, v]) => v).map(([k, v]) => [
                    <dt key={k} className={s.label}>{k}</dt>,
                    <dd key={k + ':'} className={s.value}>{v}</dd>,
                ])}
            </dl>
            {p.central && <History host={h}/>}
            {!p.blocked && (h.connectionType === 'ssh' || !h.connectionType || h.enableSsh) && <LiveState host={h} active={p.active}/>}
        </aside>
    )
}
