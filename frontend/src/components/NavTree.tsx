import {KeyboardEvent, MouseEvent, useEffect, useMemo, useRef, useState} from 'react'
import {Caption1, makeStyles, mergeClasses, tokens} from '@fluentui/react-components'
import {
    ChevronDown12Regular,
    ChevronRight12Regular,
    Desktop16Regular,
    Folder16Filled,
    FolderOpen16Filled,
    Globe16Regular,
    PlugConnected20Regular,
    Star16Filled,
    Star16Regular,
    WindowConsole20Regular,
} from '@fluentui/react-icons'
import {FOLDER_SEP, folderSegments, Host, HostState, STATUS_COLOR, STATUS_LABEL, termix} from '../api'

/** Tree node: folder or host. */
interface FolderNode {
    kind: 'folder'
    path: string
    name: string
    folders: FolderNode[]
    hosts: Host[]
    total: number
}

type Row =
    | { kind: 'folder'; node: FolderNode; depth: number; open: boolean }
    | { kind: 'host'; host: Host; depth: number; open: boolean; fav?: boolean }
    | { kind: 'web'; host: Host; ep: termix.WebEndpoint; depth: number }

const natural = (a: string, b: string) => a.localeCompare(b, 'de', {numeric: true, sensitivity: 'base'})

function buildTree(hosts: Host[], folders: string[]): FolderNode {
    const root: FolderNode = {kind: 'folder', path: '', name: '', folders: [], hosts: [], total: 0}
    const index = new Map<string, FolderNode>([['', root]])
    const ensure = (path: string): FolderNode => {
        const hit = index.get(path)
        if (hit) return hit
        const segs = folderSegments(path)
        const parent = ensure(segs.slice(0, -1).join(FOLDER_SEP))
        const node: FolderNode = {kind: 'folder', path, name: segs[segs.length - 1], folders: [], hosts: [], total: 0}
        parent.folders.push(node)
        index.set(path, node)
        return node
    }
    for (const f of folders) ensure(folderSegments(f).join(FOLDER_SEP))
    for (const h of hosts) ensure(folderSegments(h.folder ?? '').join(FOLDER_SEP)).hosts.push(h)
    const finish = (n: FolderNode): number => {
        n.folders.sort((a, b) => natural(a.name, b.name))
        n.hosts.sort((a, b) => natural(a.name, b.name))
        return (n.total = n.hosts.length + n.folders.reduce((s, c) => s + finish(c), 0))
    }
    finish(root)
    return root
}

function matches(h: Host, words: string[]): boolean {
    const web = (h.webEndpoints ?? []).map(e => e.label).join(' ')
    const hay = `${h.name} ${h.ip} ${h.folder} ${h.notes} ${(h.tags ?? []).join(' ')} ${web}`.toLowerCase()
    return words.every(w => hay.includes(w))
}

const STORAGE_KEY = 'termix-explorer.tree.collapsed'
const FAV = '\u0000favorites'

function loadCollapsed(): Set<string> {
    try {
        return new Set(JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '[]'))
    } catch {
        return new Set()
    }
}

const useStyles = makeStyles({
    tree: {outline: 'none', padding: '4px 4px 12px 4px', fontSize: tokens.fontSizeBase300},
    row: {
        '& .fav-star': {visibility: 'hidden'},
        ':hover .fav-star': {visibility: 'visible'},
        display: 'flex',
        alignItems: 'center',
        gap: '6px',
        height: '26px',
        paddingRight: '8px',
        borderRadius: tokens.borderRadiusMedium,
        cursor: 'default',
        whiteSpace: 'nowrap',
        color: tokens.colorNeutralForeground1,
        ':hover': {backgroundColor: tokens.colorSubtleBackgroundHover},
    },
    selected: {
        backgroundColor: tokens.colorSubtleBackgroundSelected,
        ':hover': {backgroundColor: tokens.colorSubtleBackgroundSelected},
    },
    focusRing: {boxShadow: `inset 0 0 0 1px ${tokens.colorStrokeFocus2}`},
    drop: {outline: `2px dashed ${tokens.colorBrandStroke1}`, backgroundColor: tokens.colorBrandBackground2},
    chevron: {width: '14px', display: 'grid', placeItems: 'center', flexShrink: 0, color: tokens.colorNeutralForeground3},
    folderIcon: {color: '#d9a630', flexShrink: 0, display: 'grid'},
    sshIcon: {color: tokens.colorPaletteBlueForeground2, flexShrink: 0, display: 'grid'},
    rdpIcon: {color: tokens.colorPaletteTealForeground2, flexShrink: 0, display: 'grid'},
    webIcon: {color: tokens.colorPaletteBerryForeground2, flexShrink: 0, display: 'grid'},
    favIcon: {color: tokens.colorPaletteMarigoldForeground1, flexShrink: 0, display: 'grid'},
    star: {
        flexShrink: 0, display: 'grid', placeItems: 'center', width: '20px', height: '20px', borderRadius: tokens.borderRadiusSmall,
        color: tokens.colorNeutralForeground3, cursor: 'pointer',
        ':hover': {backgroundColor: tokens.colorSubtleBackgroundPressed, color: tokens.colorPaletteMarigoldForeground1},
    },
    starOn: {color: tokens.colorPaletteMarigoldForeground1, visibility: 'visible !important' as 'visible'},
    favHint: {padding: '0 8px 6px 46px', color: tokens.colorNeutralForeground3, display: 'block'},
    label: {overflow: 'hidden', textOverflow: 'ellipsis', flexGrow: 1},
    folderLabel: {fontWeight: tokens.fontWeightSemibold},
    count: {color: tokens.colorNeutralForeground3},
    open: {color: tokens.colorBrandForeground1, flexShrink: 0, display: 'grid'},
    status: {
        width: '8px', height: '8px', borderRadius: '50%', flexShrink: 0,
        boxShadow: `0 0 0 1.5px ${tokens.colorNeutralBackground1}`,
    },
    empty: {padding: '16px', color: tokens.colorNeutralForeground3},
})

export interface NavTreeProps {
    hosts: Host[]
    folders: string[]
    filter: string
    selectedHost: number | null
    selectedFolder: string | null
    openHosts: Set<number>
    status: Map<number, HostState>
    favorites: number[]
    onToggleFavorite: (id: number) => void
    onAddFavorites: (ids: number[]) => void
    onSelectHost: (h: Host) => void
    // Single click: also bring the view of the server to the front.
    onShowHost: (h: Host) => void
    onSelectFolder: (path: string) => void
    onOpenHost: (h: Host) => void
    onOpenWeb: (h: Host, ep: termix.WebEndpoint) => void
    onHostMenu: (e: MouseEvent, h: Host) => void
    onFolderMenu: (e: MouseEvent, path: string) => void
    onDropHosts: (folder: string, ids: number[]) => void
    // Hosts the user may not connect to (Zentrale): shown greyed out, with the reason.
    blocked?: Record<number, string>
}

export default function NavTree(p: NavTreeProps) {
    const s = useStyles()
    const [collapsed, setCollapsed] = useState<Set<string>>(loadCollapsed)
    const [dropTarget, setDropTarget] = useState<string | null>(null)
    const favSet = useMemo(() => new Set(p.favorites), [p.favorites])
    const [expanded, setExpanded] = useState<Set<number>>(new Set())
    const toggleHost = (id: number, force?: boolean) => setExpanded(e => {
        const n = new Set(e)
        const open = force ?? !n.has(id)
        open ? n.add(id) : n.delete(id)
        return n
    })
    const ref = useRef<HTMLDivElement>(null)

    useEffect(() => {
        try {
            localStorage.setItem(STORAGE_KEY, JSON.stringify([...collapsed]))
        } catch { /* storage unavailable */
        }
    }, [collapsed])

    const root = useMemo(() => buildTree(p.hosts, p.folders), [p.hosts, p.folders])
    const words = p.filter.toLowerCase().split(/\s+/).filter(Boolean)

    // Flatten to visible rows; while searching, everything that matches is expanded.
    const rows = useMemo(() => {
        const searching = words.length > 0
        const flatten = (n: FolderNode, depth: number, out: Row[]): boolean => {
            let any = false
            for (const f of n.folders) {
                const open = searching || !collapsed.has(f.path)
                const children: Row[] = []
                const hit = flatten(f, depth + 1, children)
                const selfHit = searching && words.every(w => f.name.toLowerCase().includes(w))
                if (!searching || hit || selfHit) {
                    out.push({kind: 'folder', node: f, depth, open})
                    if (open) out.push(...children)
                    any = any || hit || selfHit
                }
            }
            for (const h of n.hosts) {
                if (!searching || matches(h, words)) {
                    const eps = h.webEndpoints ?? []
                    // Hosts with web interfaces expand like folders (collapsed by default).
                    const open = eps.length > 0 && (searching || expanded.has(h.id))
                    out.push({kind: 'host', host: h, depth, open})
                    if (open) for (const ep of eps) out.push({kind: 'web', host: h, ep, depth: depth + 1})
                    any = true
                }
            }
            return any
        }
        const out: Row[] = []
        // Favourites as a virtual folder on top (not while searching).
        const favHosts = searching ? [] : p.favorites
            .map(id => p.hosts.find(h => h.id === id)).filter((h): h is Host => !!h)
            .sort((a, b) => natural(a.name, b.name))
        if (!searching) {
            const open = !collapsed.has(FAV)
            out.push({kind: 'folder', node: {kind: 'folder', path: FAV, name: 'Favoriten', folders: [], hosts: favHosts, total: favHosts.length}, depth: 0, open})
            if (open) for (const h of favHosts) out.push({kind: 'host', host: h, depth: 1, open: false, fav: true})
        }
        flatten(root, 0, out)
        return out
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [root, collapsed, expanded, p.filter, p.favorites, p.hosts])

    const toggle = (path: string, force?: boolean) => setCollapsed(c => {
        const n = new Set(c)
        const isCollapsed = n.has(path)
        const collapse = force === undefined ? !isCollapsed : !force
        collapse ? n.add(path) : n.delete(path)
        return n
    })

    const [selWeb, setSelWeb] = useState<string | null>(null)
    const index = rows.findIndex(r =>
        r.kind === 'web' ? selWeb === `${r.host.id}/${r.ep.id}`
            : r.kind === 'host' ? !selWeb && r.host.id === p.selectedHost : r.node.path === p.selectedFolder)

    const select = (r: Row) => {
        if (r.kind === 'web') {
            setSelWeb(`${r.host.id}/${r.ep.id}`)
            p.onSelectHost(r.host)
            return
        }
        setSelWeb(null)
        r.kind === 'host' ? p.onSelectHost(r.host) : p.onSelectFolder(r.node.path)
    }

    const onKey = (e: KeyboardEvent) => {
        const cur = rows[index]
        switch (e.key) {
            case 'ArrowDown':
                if (index < rows.length - 1) select(rows[index + 1])
                break
            case 'ArrowUp':
                if (index > 0) select(rows[index - 1])
                break
            case 'ArrowRight':
                if (cur?.kind === 'folder') toggle(cur.node.path, true)
                if (cur?.kind === 'host' && cur.host.webEndpoints?.length) toggleHost(cur.host.id, true)
                break
            case 'ArrowLeft':
                if (cur?.kind === 'folder' && cur.open) toggle(cur.node.path, false)
                else if (cur?.kind === 'host' && cur.open) toggleHost(cur.host.id, false)
                else if (cur?.kind === 'web') select({kind: 'host', host: cur.host, depth: 0, open: true})
                else if (cur) {
                    const parent = cur.kind === 'host' ? folderSegments(cur.host.folder).join(FOLDER_SEP) :
                        folderSegments(cur.node.path).slice(0, -1).join(FOLDER_SEP)
                    if (parent) p.onSelectFolder(parent)
                }
                break
            case 'Enter':
                if (cur?.kind === 'host') p.onOpenHost(cur.host)
                else if (cur?.kind === 'web') p.onOpenWeb(cur.host, cur.ep)
                else if (cur?.kind === 'folder') toggle(cur.node.path)
                break
            default:
                return
        }
        e.preventDefault()
    }

    // Keep the selected row in view when moving with the keyboard.
    useEffect(() => {
        ref.current?.querySelector('[data-selected="true"]')?.scrollIntoView({block: 'nearest'})
    }, [index])

    const dropProps = (folder: string) => ({
        onDragOver: (e: React.DragEvent) => {
            if (e.dataTransfer.types.includes('application/x-termix-hosts')) {
                e.preventDefault()
                setDropTarget(folder)
            }
        },
        onDragLeave: () => setDropTarget(t => (t === folder ? null : t)),
        onDrop: (e: React.DragEvent) => {
            e.preventDefault()
            setDropTarget(null)
            const ids = JSON.parse(e.dataTransfer.getData('application/x-termix-hosts') || '[]') as number[]
            if (ids.length) p.onDropHosts(folder, ids)
        },
    })

    if (!rows.length) {
        return <div className={s.empty}>{p.filter ? 'Keine Treffer.' : 'Keine Hosts.'}</div>
    }

    return (
        <div ref={ref} className={s.tree} tabIndex={0} onKeyDown={onKey} role="tree">
            {rows.map(r => {
                const pad = {paddingLeft: 4 + r.depth * 16}
                if (r.kind === 'folder' && r.node.path === FAV) {
                    return (
                        <div key="fav">
                            <div role="treeitem" aria-expanded={r.open}
                                 className={mergeClasses(s.row, dropTarget === FAV && s.drop)} style={pad}
                                 title="Hosts hierher ziehen oder per Stern hinzufügen"
                                 onClick={() => toggle(FAV)}
                                 onDragOver={e => {
                                     if (e.dataTransfer.types.includes('application/x-termix-hosts')) {
                                         e.preventDefault()
                                         e.dataTransfer.dropEffect = 'copy'
                                         setDropTarget(FAV)
                                     }
                                 }}
                                 onDragLeave={() => setDropTarget(t => (t === FAV ? null : t))}
                                 onDrop={e => {
                                     e.preventDefault()
                                     setDropTarget(null)
                                     const ids = JSON.parse(e.dataTransfer.getData('application/x-termix-hosts') || '[]') as number[]
                                     if (ids.length) p.onAddFavorites(ids)
                                 }}>
                                <span className={s.chevron}>{r.open ? <ChevronDown12Regular/> : <ChevronRight12Regular/>}</span>
                                <span className={s.favIcon}><Star16Filled/></span>
                                <span className={mergeClasses(s.label, s.folderLabel)}>Favoriten</span>
                                <Caption1 className={s.count}>{r.node.total}</Caption1>
                            </div>
                            {r.open && r.node.total === 0 && (
                                <Caption1 className={s.favHint}>Stern neben einem Host anklicken oder Hosts hierher ziehen</Caption1>
                            )}
                        </div>
                    )
                }
                if (r.kind === 'folder') {
                    const sel = p.selectedFolder === r.node.path
                    return (
                        <div key={'f:' + r.node.path} role="treeitem" aria-expanded={r.open} data-selected={sel}
                             className={mergeClasses(s.row, sel && s.selected, dropTarget === r.node.path && s.drop)}
                             style={pad} title={r.node.path}
                             onClick={() => p.onSelectFolder(r.node.path)}
                             onDoubleClick={() => toggle(r.node.path)}
                             onContextMenu={e => {
                                 p.onSelectFolder(r.node.path)
                                 p.onFolderMenu(e, r.node.path)
                             }}
                             {...dropProps(r.node.path)}>
                            <span className={s.chevron} onClick={e => {
                                e.stopPropagation()
                                toggle(r.node.path)
                            }}>{r.open ? <ChevronDown12Regular/> : <ChevronRight12Regular/>}</span>
                            <span className={s.folderIcon}>{r.open ? <FolderOpen16Filled/> : <Folder16Filled/>}</span>
                            <span className={mergeClasses(s.label, s.folderLabel)}>{r.node.name}</span>
                            <Caption1 className={s.count}>{r.node.total}</Caption1>
                        </div>
                    )
                }
                if (r.kind === 'web') {
                    const key = `${r.host.id}/${r.ep.id}`
                    return (
                        <div key={'w:' + key} role="treeitem" data-selected={selWeb === key}
                             className={mergeClasses(s.row, selWeb === key && s.selected)} style={pad}
                             title={`${r.ep.label} — ${r.ep.scheme}://${r.host.ip}${r.ep.port ? ':' + r.ep.port : ''}${r.ep.path}`}
                             onClick={() => select(r)}
                             onDoubleClick={() => p.onOpenWeb(r.host, r.ep)}>
                            <span className={s.chevron}/>
                            <span className={s.webIcon}><Globe16Regular/></span>
                            <span className={s.label}>{r.ep.label}</span>
                        </div>
                    )
                }
                const h = r.host
                const sel = !selWeb && p.selectedHost === h.id
                const st = p.status.get(h.id)
                const icon = h.connectionType === 'rdp' || h.connectionType === 'vnc' ? <span className={s.rdpIcon}><Desktop16Regular/></span>
                    : h.connectionType === 'ssh' ? <span className={s.sshIcon}><WindowConsole20Regular style={{fontSize: 16}}/></span>
                        : <span className={s.sshIcon}><Globe16Regular/></span>
                return (
                    <div key={(r.fav ? 'fh:' : 'h:') + h.id} role="treeitem" data-selected={sel}
                         className={mergeClasses(s.row, sel && s.selected)} style={p.blocked?.[h.id] ? {...pad, opacity: 0.5} : pad}
                         title={p.blocked?.[h.id] ? `${h.name} — nicht verbindbar: ${p.blocked[h.id]}` : `${h.name} — ${h.ip}:${h.port}\n${STATUS_LABEL[st?.state ?? 'unknown']}${st?.detail ? ` (${st.detail})` : ''}`}
                         draggable
                         onDragStart={e => {
                             e.dataTransfer.setData('application/x-termix-hosts', JSON.stringify([h.id]))
                             e.dataTransfer.effectAllowed = 'move'
                         }}
                         onClick={() => {
                             select(r)
                             p.onShowHost(h)
                         }}
                         onDoubleClick={() => p.onOpenHost(h)}
                         onContextMenu={e => {
                             p.onSelectHost(h)
                             p.onHostMenu(e, h)
                         }}>
                        {(h.webEndpoints?.length ?? 0) > 0 ? (
                            <span className={s.chevron} title="Web-Oberflächen" onClick={e => {
                                e.stopPropagation()
                                toggleHost(h.id)
                            }}>{r.open ? <ChevronDown12Regular/> : <ChevronRight12Regular/>}</span>
                        ) : <span className={s.chevron}/>}
                        <span className={s.status} style={{backgroundColor: STATUS_COLOR[st?.state ?? 'unknown']}}/>
                        {icon}
                        <span className={s.label}>{h.name}</span>
                        {p.openHosts.has(h.id) &&
                            <span className={s.open} title="Sitzung offen"><PlugConnected20Regular style={{fontSize: 14}}/></span>}
                        <span className={mergeClasses('fav-star', s.star, favSet.has(h.id) && s.starOn)}
                              title={favSet.has(h.id) ? 'Aus Favoriten entfernen' : 'Zu Favoriten hinzufügen'}
                              role="button"
                              onClick={e => {
                                  e.stopPropagation()
                                  p.onToggleFavorite(h.id)
                              }}
                              onDoubleClick={e => e.stopPropagation()}>
                            {favSet.has(h.id) ? <Star16Filled/> : <Star16Regular/>}
                        </span>
                    </div>
                )
            })}
        </div>
    )
}
