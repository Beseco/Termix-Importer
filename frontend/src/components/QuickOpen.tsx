import {useEffect, useMemo, useRef, useState} from 'react'
import {Caption1, Input, makeStyles, mergeClasses, tokens} from '@fluentui/react-components'
import {
    Desktop20Regular,
    Globe20Regular,
    Laptop20Regular,
    History16Regular,
    Search20Regular,
    Shield20Filled,
    Star16Filled,
    Star20Filled,
    Star20Regular,
    WindowConsole20Regular,
} from '@fluentui/react-icons'
import {Host, HostState, STATUS_COLOR, termix} from '../api'
import {localshell} from '../../wailsjs/go/models'
import {getFavorites, getRecent, onRecentsChange, toggleFavorite} from './recents'

const useStyles = makeStyles({
    backdrop: {position: 'fixed', inset: 0, zIndex: 900000, backgroundColor: 'rgba(0,0,0,.25)'},
    box: {
        position: 'fixed', top: '12vh', left: '50%', transform: 'translateX(-50%)', zIndex: 900001,
        width: 'min(640px, 90vw)', backgroundColor: tokens.colorNeutralBackground1, borderRadius: tokens.borderRadiusXLarge,
        boxShadow: tokens.shadow64, overflow: 'hidden', display: 'flex', flexDirection: 'column',
    },
    input: {margin: '10px', width: 'calc(100% - 20px)'},
    list: {maxHeight: '55vh', overflowY: 'auto', padding: '0 6px 8px 6px'},
    group: {padding: '8px 10px 4px', color: tokens.colorNeutralForeground3, display: 'flex', gap: '6px', alignItems: 'center'},
    item: {
        display: 'flex', alignItems: 'center', gap: '10px', padding: '7px 10px', borderRadius: tokens.borderRadiusMedium,
        cursor: 'pointer',
    },
    active: {backgroundColor: tokens.colorSubtleBackgroundSelected},
    admin: {color: tokens.colorPaletteDarkOrangeForeground1, flexShrink: 0},
    dot: {width: '8px', height: '8px', borderRadius: '50%', flexShrink: 0},
    name: {fontWeight: tokens.fontWeightSemibold, whiteSpace: 'nowrap'},
    meta: {color: tokens.colorNeutralForeground3, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', flexGrow: 1},
    star: {color: tokens.colorPaletteMarigoldForeground1, display: 'grid', padding: '2px', borderRadius: tokens.borderRadiusSmall,
        ':hover': {backgroundColor: tokens.colorSubtleBackgroundHover}},
    foot: {padding: '6px 14px', borderTop: `1px solid ${tokens.colorNeutralStroke2}`, color: tokens.colorNeutralForeground3},
    empty: {padding: '18px', textAlign: 'center', color: tokens.colorNeutralForeground3},
})

interface Entry {
    key: string
    host: Host
    ep?: termix.WebEndpoint
    group: 'fav' | 'recent' | 'hit' | 'local'
    shell?: localshell.Shell
    admin?: boolean
}

function score(e: Entry, words: string[]): number {
    const name = (e.ep ? `${e.host.name} ${e.ep.label}` : e.host.name).toLowerCase()
    const hay = `${name} ${e.host.ip} ${e.host.folder} ${(e.host.tags ?? []).join(' ')}`.toLowerCase()
    if (!words.every(w => hay.includes(w))) return -1
    let s = 0
    if (name.startsWith(words[0])) s += 10
    if (name.includes(words.join(' '))) s += 5
    if (!e.ep) s += 1 // hosts before their web interfaces
    return s
}

export default function QuickOpen(p: {
    hosts: Host[]
    status: Map<number, HostState>
    localShells?: localshell.Shell[]
    onOpenLocal?: (sh: localshell.Shell, admin?: boolean) => void
    onOpen: (h: Host, ep: termix.WebEndpoint | undefined, external: boolean) => void
    onClose: () => void
}) {
    const s = useStyles()
    const [q, setQ] = useState('')
    const [sel, setSel] = useState(0)
    const [rev, setRev] = useState(0)
    const listRef = useRef<HTMLDivElement>(null)
    useEffect(() => onRecentsChange(() => setRev(r => r + 1)), [])

    const byId = useMemo(() => new Map(p.hosts.map(h => [h.id, h])), [p.hosts])
    const favs = useMemo(() => new Set(getFavorites()), [rev])

    // Local consoles of this PC (only offered when LocalShells is not empty = Windows).
    const localEntries = useMemo<Entry[]>(() => {
        const entry = (sh: localshell.Shell, admin: boolean): Entry => ({
            key: `l${admin ? 'a' : ''}${sh.id}`, group: 'local', shell: sh, admin,
            host: {id: -2, name: admin ? `Administrator: ${sh.name}` : `${sh.name} (lokal)`, ip: 'dieser PC', folder: 'Lokale Konsole', tags: []} as unknown as Host,
        })
        const all = p.localShells ?? []
        return [...all.map(sh => entry(sh, false)), ...all.filter(sh => sh.admin).map(sh => entry(sh, true))]
    }, [p.localShells])

    const entries = useMemo<Entry[]>(() => {
        const words = q.toLowerCase().split(/\s+/).filter(Boolean)
        if (!words.length) {
            const out: Entry[] = []
            for (const id of favs) {
                const h = byId.get(id)
                if (h) out.push({key: `f${id}`, host: h, group: 'fav'})
            }
            for (const r of getRecent()) {
                const h = byId.get(r.hostId)
                const ep = r.endpointId ? h?.webEndpoints?.find(e => e.id === r.endpointId) : undefined
                if (h && (!r.endpointId || ep)) out.push({key: `r${r.hostId}-${r.endpointId ?? ''}`, host: h, ep, group: 'recent'})
            }
            return [...out, ...localEntries]
        }
        const all: Entry[] = [...localEntries]
        for (const h of p.hosts) {
            all.push({key: `h${h.id}`, host: h, group: 'hit'})
            for (const ep of h.webEndpoints ?? []) all.push({key: `w${h.id}-${ep.id}`, host: h, ep, group: 'hit'})
        }
        return all.map(e => ({e, sc: score(e, words) + (favs.has(e.host.id) ? 3 : 0)}))
            .filter(x => x.sc >= 0)
            .sort((a, b) => b.sc - a.sc || a.e.host.name.localeCompare(b.e.host.name, 'de', {numeric: true}))
            .slice(0, 50)
            .map(x => x.e)
    }, [q, p.hosts, byId, favs, rev, localEntries])

    useEffect(() => setSel(0), [q])
    useEffect(() => {
        listRef.current?.querySelector('[data-active="true"]')?.scrollIntoView({block: 'nearest'})
    }, [sel])

    const open = (e: Entry | undefined, external: boolean) => {
        if (!e) return
        p.onClose()
        if (e.shell) {
            p.onOpenLocal?.(e.shell, e.admin)
            return
        }
        p.onOpen(e.host, e.ep, external)
    }

    const onKey = (ev: React.KeyboardEvent) => {
        if (ev.key === 'ArrowDown') setSel(i => Math.min(entries.length - 1, i + 1))
        else if (ev.key === 'ArrowUp') setSel(i => Math.max(0, i - 1))
        else if (ev.key === 'Enter') open(entries[sel], ev.altKey)
        else if (ev.key === 'Escape') p.onClose()
        else return
        ev.preventDefault()
    }

    let lastGroup = ''
    return (
        <>
            <div className={s.backdrop} onClick={p.onClose}/>
            <div className={s.box} role="dialog" aria-label="Schnellsuche">
                <Input className={s.input} size="large" autoFocus value={q} placeholder="Host oder Web-Oberfläche suchen …"
                       contentBefore={<Search20Regular/>} onChange={(_, d) => setQ(d.value)} onKeyDown={onKey}/>
                <div className={s.list} ref={listRef}>
                    {entries.length === 0 && (
                        <div className={s.empty}>
                            {q ? 'Nichts gefunden.' : 'Tippen zum Suchen. Favoriten (★) und zuletzt verwendete Verbindungen erscheinen hier.'}
                        </div>
                    )}
                    {entries.map((e, i) => {
                        const header = e.group !== lastGroup && e.group !== 'hit' && !(e.group === 'local' && q)
                        lastGroup = e.group
                        const st = e.shell ? 'online' : p.status.get(e.host.id)?.state ?? 'unknown'
                        const icon = e.admin ? <Shield20Filled className={s.admin}/> : e.shell ? <Laptop20Regular/> : e.ep ? <Globe20Regular/> : e.host.connectionType === 'rdp' || e.host.connectionType === 'vnc' ? <Desktop20Regular/> : <WindowConsole20Regular/>
                        const fav = favs.has(e.host.id)
                        return (
                            <div key={e.key}>
                                {header && (
                                    <Caption1 className={s.group}>
                                        {e.group === 'fav' ? <><Star16Filled/>Favoriten</> : e.group === 'local' ? <><Laptop20Regular/>Lokale Konsole</> : <><History16Regular/>Zuletzt verwendet</>}
                                    </Caption1>
                                )}
                                <div className={mergeClasses(s.item, i === sel && s.active)} data-active={i === sel}
                                     onMouseMove={() => setSel(i)} onClick={ev => open(e, ev.altKey)}>
                                    <span className={s.dot} style={{backgroundColor: STATUS_COLOR[st]}}/>
                                    {icon}
                                    <span className={s.name}>{e.ep ? `${e.host.name} · ${e.ep.label}` : e.host.name}</span>
                                    <span className={s.meta}>{e.shell ? e.admin ? 'Konsole mit Administratorrechten, Windows fragt nach' : 'Konsole auf diesem PC' : <>{e.host.ip}{e.host.folder ? ` — ${e.host.folder}` : ''}</>}</span>
                                    {!e.ep && !e.shell && (
                                        <span className={s.star} title={fav ? 'Aus Favoriten entfernen' : 'Zu Favoriten'}
                                              onClick={ev => {
                                                  ev.stopPropagation()
                                                  toggleFavorite(e.host.id)
                                              }}>
                                            {fav ? <Star20Filled/> : <Star20Regular/>}
                                        </span>
                                    )}
                                </div>
                            </div>
                        )
                    })}
                </div>
                <Caption1 className={s.foot}>↑↓ auswählen · Enter verbinden · Alt+Enter eigenes Fenster · Esc schließen</Caption1>
            </div>
        </>
    )
}
