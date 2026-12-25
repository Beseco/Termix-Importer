import {lazy, Suspense, MouseEvent, useCallback, useEffect, useMemo, useRef, useState} from 'react'
import {
    Badge,
    Body1,
    Button,
    Caption1,
    createTableColumn,
    DataGrid,
    DataGridBody,
    DataGridCell,
    DataGridHeader,
    DataGridHeaderCell,
    DataGridRow,
    Dropdown,
    makeStyles,
    Menu,
    MenuDivider,
    MenuItem,
    MenuItemRadio,
    MenuTrigger,
    MenuList,
    MenuPopover,
    mergeClasses,
    MessageBar,
    MessageBarBody,
    MessageBarActions,
    MessageBarTitle,
    Option,
    PositioningVirtualElement,
    SearchBox,
    Spinner,
    Switch,
    TableCellLayout,
    TableColumnDefinition,
    TableRowId,
    Toolbar,
    ToolbarButton,
    tokens,
    Tooltip,
} from '@fluentui/react-components'
import {
    Add20Regular,
    ArrowClockwise20Regular,
    ArrowExportUp20Regular,
    Delete20Regular,
    Desktop16Regular,
    Desktop20Regular,
    Dismiss12Regular,
    Edit20Regular,
    FolderAdd20Regular,
    FolderArrowRight20Regular,
    FolderProhibited20Regular,
    Globe20Regular,
    Grid20Regular,
    Key20Regular,
    Layer20Regular,
    PeopleTeam20Regular,
    Open20Regular,
    PlugConnected20Regular,
    Filter20Filled,
    Filter20Regular,
    FolderOpen16Regular,
    FolderOpen20Regular,
    Search20Regular,
    DocumentArrowDown20Regular,
    PlugDisconnected20Regular,
    Star20Filled,
    Star20Regular,
    WindowConsole20Regular,
    WindowNew20Regular,
    Add16Regular,
    Laptop16Regular,
    Shield16Filled,
} from '@fluentui/react-icons'
import {localshell} from '../../wailsjs/go/models'
import {App, CONNECTION_LABEL, errMsg, FOLDER_SEP, folderSegments, Host, HostState, hostsource, joinFolder, parentFolder, Settings, STATUS_COLOR, STATUS_LABEL, termix} from '../api'
import NavTree from '../components/NavTree'
import HostView from '../components/HostView'
import {newHost} from '../lib/newHost'
import {views, preloadWhenIdle} from '../lib/preload'
import ErrorBoundary from '../components/ErrorBoundary'
import {addFavorites, addRecent, getFavorites, onRecentsChange, toggleFavorite} from '../components/recents'
import {ConfirmDialog, PromptDialog} from '../components/dialogs'
import {useNotify} from '../components/notify'
import {CentralLoginBar} from '../components/CentralLoginBar'
import type {GrantTarget} from '../components/CentralGrantsDialog'
import {CENTRAL_CHANGED, CENTRAL_LOADED, CMe, call, useCentralAdmin} from '../lib/central'
import {CAUSE_TEXT, ConnectionStatus} from '../components/ConnectionStatus'
import {hasTier, tierKey, tierList} from '../lib/tiers'

const SshTerminal = lazy(views.terminal)
const FileBrowser = lazy(views.files)
const WebView = lazy(views.web)
const RdpView = lazy(views.rdp)
const VncView = lazy(views.vnc)
const HostEditor = lazy(() => import('../components/HostEditor'))
const QuickOpen = lazy(() => import('../components/QuickOpen'))
const OldFoldersDialog = lazy(() => import('../components/OldFoldersDialog'))
const ShareDialog = lazy(() => import('../components/ShareDialog'))
const CentralGrantsDialog = lazy(() => import('../components/CentralGrantsDialog'))

/** The tree shows folders of both notations ("A\B", "A / B") under one path. */
const inFolder = (folder: string, path: string) => {
    const f = joinFolder(folder)
    return f === path || f.startsWith(path + FOLDER_SEP)
}

const useStyles = makeStyles({
    page: {display: 'flex', height: '100%', minHeight: 0},
    nav: {
        flexShrink: 0, display: 'flex', flexDirection: 'column', minHeight: 0,
        borderRight: `1px solid ${tokens.colorNeutralStroke2}`, backgroundColor: tokens.colorNeutralBackground1,
    },
    navHead: {display: 'flex', alignItems: 'center', gap: '4px', padding: '8px 8px 6px 8px'},
    navScroll: {flexGrow: 1, overflow: 'auto', minHeight: 0},
    navFoot: {padding: '4px 12px 6px 12px', color: tokens.colorNeutralForeground3, borderTop: `1px solid ${tokens.colorNeutralStroke2}`},
    splitter: {
        width: '5px', marginLeft: '-3px', cursor: 'col-resize', flexShrink: 0, zIndex: 1,
        ':hover': {backgroundColor: tokens.colorBrandStroke2},
    },
    work: {flexGrow: 1, minWidth: 0, display: 'flex', flexDirection: 'column', minHeight: 0},
    tabs: {
        display: 'flex', alignItems: 'stretch', gap: '2px', padding: '6px 8px 0 8px', overflowX: 'auto', flexShrink: 0,
        borderBottom: `1px solid ${tokens.colorNeutralStroke2}`, backgroundColor: tokens.colorNeutralBackground2,
    },
    tab: {
        display: 'flex', alignItems: 'center', gap: '6px', padding: '0 6px 0 10px', height: '32px', maxWidth: '220px',
        borderRadius: `${tokens.borderRadiusMedium} ${tokens.borderRadiusMedium} 0 0`, cursor: 'default',
        color: tokens.colorNeutralForeground2, whiteSpace: 'nowrap', flexShrink: 0,
        ':hover': {backgroundColor: tokens.colorSubtleBackgroundHover},
    },
    tabActive: {
        backgroundColor: tokens.colorNeutralBackground1, color: tokens.colorNeutralForeground1,
        boxShadow: `0 -2px 0 ${tokens.colorCompoundBrandStroke} inset`,
        ':hover': {backgroundColor: tokens.colorNeutralBackground1},
    },
    tabLabel: {overflow: 'hidden', textOverflow: 'ellipsis'},
    tabClose: {
        display: 'grid', placeItems: 'center', width: '20px', height: '20px', borderRadius: tokens.borderRadiusSmall,
        ':hover': {backgroundColor: tokens.colorSubtleBackgroundPressed},
    },
    admin: {color: tokens.colorPaletteDarkOrangeForeground1, flexShrink: 0},
    dot: {width: '7px', height: '7px', borderRadius: '50%', flexShrink: 0},
    pane: {flexGrow: 1, minHeight: 0, display: 'flex', flexDirection: 'column'},
    hidden: {display: 'none'},
    // Zeile 1: Hauptaktionen (immer zuerst), Zeile 2: Filter. Beide brechen um, statt etwas abzuschneiden.
    bar: {display: 'flex', alignItems: 'center', gap: '8px', padding: '8px 12px 0 12px', flexWrap: 'wrap', flexShrink: 0},
    actions: {display: 'flex', gap: '8px', flexWrap: 'wrap', '& button': {whiteSpace: 'nowrap'}},
    icons: {flexWrap: 'wrap', padding: 0},
    filters: {display: 'flex', alignItems: 'center', gap: '8px', padding: '8px 12px', flexWrap: 'wrap', flexShrink: 0},
    search: {width: '240px'},
    split: {flexGrow: 1, minHeight: 0, display: 'flex', position: 'relative', containerType: 'inline-size'},
    grid: {flexGrow: 1, minWidth: 0, overflow: 'auto', backgroundColor: tokens.colorNeutralBackground1},
    dim: {color: tokens.colorNeutralForeground3},
    empty: {padding: '48px', textAlign: 'center', color: tokens.colorNeutralForeground3},
    tagList: {display: 'flex', gap: '4px', flexWrap: 'wrap', padding: '4px 0', '& > *': {flexShrink: 0}},
    status: {padding: '5px 12px', borderTop: `1px solid ${tokens.colorNeutralStroke2}`, color: tokens.colorNeutralForeground3},
    error: {margin: '8px 12px 0 12px'},
})

const typeIcon = (t: string) =>
    t === 'rdp' || t === 'vnc' ? <Desktop20Regular/> : <WindowConsole20Regular/>

const STATE_COLOR: Record<string, string> = {
    connecting: tokens.colorPaletteYellowForeground2,
    waiting: tokens.colorPaletteYellowForeground2,
    connected: tokens.colorPaletteGreenForeground1,
    closed: tokens.colorNeutralForeground4,
    error: tokens.colorPaletteRedForeground1,
}

interface Session {
    sid: string
    host: Host
    kind: 'ssh' | 'rdp' | 'vnc' | 'web' | 'files' | 'local'
    shellId?: string
    admin?: boolean // local console with administrator rights
    state: string
    selfTest?: boolean
    url?: string
    title?: string
}

function matches(h: Host, q: string): boolean {
    if (!q) return true
    const hay = `${h.name} ${h.ip} ${h.folder} ${h.username} ${h.notes} ${(h.tags ?? []).join(' ')}`.toLowerCase()
    return q.toLowerCase().split(/\s+/).every(w => hay.includes(w))
}

let sidCounter = 0
const LOCAL_HOST_ID = -2

export default function HostsPage(p: { active: boolean; reloadToken: number; settings: Settings | null; onOpenSettings?: () => void; onOpenAccount?: () => void; onOpenAdmin?: () => void }) {
    const s = useStyles()
    const notify = useNotify()
    const [hosts, setHosts] = useState<Host[]>([])
    const [folders, setFolders] = useState<string[]>([])
    const [server, setServer] = useState('')
    const [source, setSource] = useState<{ mode: string; savedAt: string; notice: string; cause?: string; fingerprint: string; loginMethod?: string; account?: string; rememberDays?: number; export?: hostsource.ExportInfo }>({mode: 'termix', savedAt: '', notice: '', fingerprint: ''})
    // Termix-only functions need Termix; writing needs a live store (not the offline copy or a host file).
    const offline = source.mode !== 'termix'
    const readOnly = source.mode === 'cache' || source.mode === 'central-denied' || source.mode === 'file' || source.mode === 'export'
    // With the Zentrale: what it allows per host. Greyed out = visible but not connectable / not manageable.
    const [access, setAccess] = useState<Record<number, hostsource.HostAccess>>({})
    const blockedWhy = (h: Host | null | undefined) => {
        const a = h ? access[h.id] : undefined
        return a && !a.connect ? (a.reason || 'Nur zum Verwalten freigegeben') : ''
    }
    const blockedMap = useMemo(() => Object.fromEntries(Object.entries(access).filter(([, a]) => !a.connect)
        .map(([id, a]) => [id, a.reason || 'Nur zum Verwalten freigegeben'])), [access])
    const manageOff = (ids: number[]) => readOnly || ids.some(id => access[id] && !access[id].manage)
    const NO_MANAGE = 'Dafür fehlt dir die Berechtigung „Verwalten“'
    const [loading, setLoading] = useState(true)
    useEffect(() => {
        if (p.active && !loading) return preloadWhenIdle()
    }, [p.active, loading])
    const [error, setError] = useState('')

    const [navWidth, setNavWidth] = useState(() => {
        try {
            return Number(localStorage.getItem('termix-explorer.nav.width')) || 320
        } catch {
            return 320
        }
    })
    const [treeFilter, setTreeFilter] = useState('')
    const [selHost, setSelHost] = useState<number | null>(null)
    const [selFolder, setSelFolder] = useState<string | null>(null)
    // Server whose view is open beside the list (single click); not while several are selected.
    const [viewed, setViewed] = useState<number | null>(null)

    const [sessions, setSessions] = useState<Session[]>([])
    const [status, setStatus] = useState<Map<number, HostState>>(new Map())
    const [quick, setQuick] = useState(false)
    const [favorites, setFavorites] = useState<number[]>(getFavorites)
    useEffect(() => onRecentsChange(() => setFavorites(getFavorites())), [])

    // Ctrl+K (outside the terminal) and Ctrl+Shift+K (everywhere) open the quick search.
    useEffect(() => {
        if (!p.active) return
        const onKey = (e: KeyboardEvent) => {
            if (!e.ctrlKey || (e.key !== 'k' && e.key !== 'K')) return
            const inTerminal = (document.activeElement as HTMLElement | null)?.closest?.('.xterm, [data-vnc]')
            if (inTerminal && !e.shiftKey) return
            e.preventDefault()
            e.stopPropagation() // the terminal must not see it (Ctrl+K = kill line)
            setQuick(true)
        }
        window.addEventListener('keydown', onKey, true)
        return () => window.removeEventListener('keydown', onKey, true)
    }, [p.active])
    const [activeTab, setActiveTab] = useState('overview')

    const [query, setQuery] = useState('')
    const [typeFilter, setTypeFilter] = useState('all')
    const [selected, setSelected] = useState<Set<TableRowId>>(new Set())
    const [editing, setEditing] = useState<Host | null>(null)
    const [moving, setMoving] = useState<number[] | null>(null)
    const [deleting, setDeleting] = useState<number[] | null>(null)
    const [renaming, setRenaming] = useState<string | null>(null)
    // "Neuer Ordner": start value of the dialog (parent folder with \ or "").
    const [newFolder, setNewFolder] = useState<string | null>(null)
    // Folders created on a Termix without folder records: shown until a reload.
    const [localFolders, setLocalFolders] = useState<string[]>([])
    const [managedFolders, setManagedFolders] = useState<string[]>([])
    const [deleteFolder, setDeleteFolder] = useState<string | null>(null)
    const [dissolving, setDissolving] = useState<string | null>(null)
    // Folders in the old notation ("A\B"): renamed only after asking once.
    const [oldFolders, setOldFolders] = useState<termix.FolderRename[]>([])
    const [sharing, setSharing] = useState<number[] | null>(null)
    const [granting, setGranting] = useState<GrantTarget | null>(null)
    const [tiering, setTiering] = useState<number[] | null>(null)
    // View of this PC: tier ("" = all) and "only reachable from this PC" (stored in the settings).
    const [tier, setTierState] = useState(p.settings?.tier ?? '')
    const [onlyReachable, setOnlyReachableState] = useState(!!p.settings?.onlyReachable)
    useEffect(() => {
        setTierState(p.settings?.tier ?? '')
        setOnlyReachableState(!!p.settings?.onlyReachable)
    }, [p.settings])
    const [hostMenu, setHostMenu] = useState<{ target: PositioningVirtualElement; ids: number[] } | null>(null)
    const [folderMenu, setFolderMenu] = useState<{ target: PositioningVirtualElement; path: string } | null>(null)

    // Only the newest load may set the list (the background retry can overlap a click).
    const loadSeq = useRef(0)
    // quiet: the background retry of the offline copy leaves spinner and messages alone.
    const load = useCallback(async (quiet?: unknown) => {
        const seq = ++loadSeq.current
        if (quiet !== true) {
            setLoading(true)
            setError('')
        }
        try {
            const r = await App.LoadHosts()
            if (seq !== loadSeq.current) return
            setHosts(r.hosts ?? [])
            setManagedFolders(r.managedFolders ?? [])
            setFolders(r.folders ?? [])
            setOldFolders(r.oldFolders ?? [])
            setServer(r.server)
            setSource({mode: r.mode, savedAt: r.savedAt, notice: r.notice, cause: r.cause, fingerprint: r.fingerprint, loginMethod: r.loginMethod, account: r.account, rememberDays: r.rememberDays, export: r.export})
            setAccess(r.access ?? {})
            setSelected(sel => new Set([...sel].filter(id => r.hosts?.some(h => h.id === id))))
        } catch (e) {
            if (seq === loadSeq.current) setError(errMsg(e))
        } finally {
            if (seq === loadSeq.current) setLoading(false)
        }
    }, [])
    const retry = useCallback(() => load(true), [load])

    useEffect(() => {
        load()
    }, [load, p.reloadToken])

    // Zentrale: after signing in the navigation checks for „Zentrale verwalten“; changes made
    // there (grants, groups) show up in the list right away.
    useEffect(() => {
        if (source.mode === 'central') window.dispatchEvent(new Event(CENTRAL_LOADED))
    }, [source.mode])
    useEffect(() => {
        window.addEventListener(CENTRAL_CHANGED, load)
        return () => window.removeEventListener(CENTRAL_CHANGED, load)
    }, [load])
    const centralAdmin = useCentralAdmin(source.mode === 'central', p.reloadToken)
    // Who am I at the Zentrale (read-only): only fetched when the list is empty, to explain why.
    const [me, setMe] = useState<CMe | null>(null)
    const centralEmpty = source.mode === 'central' && !loading && hosts.length === 0
    useEffect(() => {
        if (!centralEmpty) return
        let live = true
        call<CMe>('GET', 'me').then(m => live && setMe(m)).catch(() => live && setMe(null))
        return () => {
            live = false
        }
    }, [centralEmpty, p.reloadToken])

    // Termix knows folders only by their stored name. A path that exists only in
    // the old notation ("A\B") is renamed folder by folder; if both notations
    // exist, the old ones stay (Termix would merge them without asking).
    const renameFolder = async (path: string, to: string) => {
        const stored = [...new Set([...folders, ...hosts.map(h => h.folder)])].filter(f => inFolder(f, path))
        const old = stored.filter(f => f.includes('\\')).sort()
        if (!old.length || old.length < stored.length) return App.RenameFolder(path, to)
        for (const f of old) await App.RenameFolder(f, to + joinFolder(f).slice(path.length))
    }

    // Reachability: right after loading and every 30 s while the page is visible.
    // Only the newest request may set the status: after a view change an older,
    // slower check (other tier, Termix vs. local) must not overwrite the new one.
    const statusSeq = useRef(0)
    const refreshStatus = useCallback(() => {
        const seq = ++statusSeq.current
        App.HostStatus().then(r => {
            if (seq === statusSeq.current) setStatus(new Map(Object.entries(r ?? {}).map(([k, v]) => [Number(k), v])))
        }).catch(() => undefined)
    }, [])
    useEffect(() => {
        if (!p.active || !hosts.length) return
        refreshStatus()
        const t = window.setInterval(refreshStatus, 30000)
        return () => window.clearInterval(t)
    }, [p.active, hosts, refreshStatus])

    // Self-test of the window embedding (TERMIX_EXPLORER_PAGE=hosts/embedtest).
    useEffect(() => {
        App.StartPage().then(sp => {
            if (sp !== 'hosts/embedtest') return
            const fake = {id: -1, name: 'Einbettungstest', ip: 'localhost', port: 0, connectionType: 'rdp'} as Host
            setSessions([{sid: 'selftest', host: fake, kind: 'rdp', state: 'connecting', selfTest: true}])
            setActiveTab('selftest')
        })
    }, [])

    // TERMIX_EXPLORER_PAGE=hosts/open:<id> opens a session right after loading (for tests/shortcuts).
    const autoOpened = useRef(false)
    useEffect(() => {
        if (autoOpened.current || !hosts.length) return
        App.StartPage().then(sp => {
            if (sp === 'hosts/quick' && !autoOpened.current) {
                autoOpened.current = true
                setQuick(true)
                return
            }
            const m = /^hosts\/(open|web|files):(\d+)$/.exec(sp)
            const h = m && hosts.find(x => x.id === Number(m[2]))
            if (h && !autoOpened.current) {
                autoOpened.current = true
                if (m[1] === 'files') openFiles(h)
                else if (m[1] === 'web' && h.webEndpoints?.length) openWeb(h, h.webEndpoints[0])
                else openSession(h)
            }
        })
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [hosts])

    const byId = useMemo(() => new Map(hosts.map(h => [h.id, h])), [hosts])
    const counts = useMemo(() => {
        const m = new Map<string, number>()
        for (const h of hosts) if (h.folder) m.set(h.folder, (m.get(h.folder) ?? 0) + 1)
        return m
    }, [hosts])
    const allFolders = useMemo(() => [...new Set([...folders, ...localFolders, ...counts.keys()])].sort(), [folders, localFolders, counts])
    const openHosts = useMemo(() => new Set(sessions.filter(x => x.state !== 'closed').map(x => x.host.id)), [sessions])

    // Reachability filter for tree and overview (remembered per PC).
    const [statusFilter, setStatusFilterState] = useState<string>(() => {
        try {
            return localStorage.getItem('termix-explorer.statusFilter') || 'all'
        } catch {
            return 'all'
        }
    })
    const setStatusFilter = (v: string) => {
        setStatusFilterState(v)
        try {
            localStorage.setItem('termix-explorer.statusFilter', v)
        } catch { /* not remembered */
        }
    }
    const tierHosts = useMemo(() => hosts.filter(h => hasTier(h.tags, tier)), [hosts, tier])
    const tiers = useMemo(() => {
        const l = tierList(hosts.map(h => h.tags))
        return tier && !l.some(t => tierKey(t) === tierKey(tier)) ? [...l, tier] : l
    }, [hosts, tier])
    const reachHosts = useMemo(() => onlyReachable
        ? tierHosts.filter(h => status.get(h.id)?.state !== 'offline') : tierHosts, [tierHosts, status, onlyReachable])
    const shownHosts = useMemo(() => statusFilter === 'all' ? reachHosts
        : reachHosts.filter(h => (status.get(h.id)?.state ?? 'unknown') === statusFilter), [reachHosts, status, statusFilter])
    const reachableCount = useMemo(() => tierHosts.filter(h => status.get(h.id)?.state === 'online').length, [tierHosts, status])

    const saveView = async (t: string, only: boolean) => {
        setTierState(t)
        setOnlyReachableState(only)
        statusSeq.current++ // drop checks still running for the old view
        setStatus(new Map()) // old results came from another view
        try {
            await App.SetHostView(t, only)
            refreshStatus()
        } catch (e) {
            notify('error', 'Ansicht nicht gespeichert', errMsg(e))
        }
    }

    const setHostsTier = async (ids: number[], t: string) => {
        try {
            const r = await App.SetHostsTier(ids, t)
            if (r.failed) notify('error', `${r.done} geändert, ${r.failed} fehlgeschlagen`, r.firstError)
            else notify('success', t ? `${r.done} Host(s) in ${t}` : `${r.done} Host(s) ohne Tier`)
        } catch (e) {
            notify('error', 'Tier nicht geändert', errMsg(e))
        }
        await load()
    }

    const visible = useMemo(() => shownHosts.filter(h => {
        if (selFolder && !inFolder(h.folder, selFolder)) return false
        if (typeFilter !== 'all' && h.connectionType !== typeFilter) return false
        return matches(h, query)
    }), [shownHosts, selFolder, query, typeFilter])
    const selectedIds = [...selected].map(Number).filter(id => byId.has(id))
    const one = selectedIds.length === 1 ? byId.get(selectedIds[0]) ?? null : null

    const view = viewed !== null && (!selectedIds.length || one?.id === viewed) ? byId.get(viewed) ?? null : null

    // ── Sessions ────────────────────────────────────────────────────

    const external = !!p.settings?.externalSessions

    const openSession = async (h: Host | null, forceExternal = false) => {
        if (!h) return
        const why = blockedWhy(h)
        if (why) {
            notify('info', `${h.name} ist nicht verbindbar`, why)
            return
        }
        addRecent(h.id)
        const kind = h.connectionType === 'rdp' ? 'rdp' : h.connectionType === 'ssh' || !h.connectionType ? 'ssh' : h.connectionType === 'vnc' ? 'vnc' : 'web'
        // VNC only exists as a tab; a team login is never handed to another program.
        const tabOnly = kind === 'vnc' || kind === 'ssh' && !!access[h.id]?.credential
        if (!tabOnly && (kind === 'web' || external || forceExternal)) {
            try {
                const how = await App.ConnectHost(h.id)
                notify('info', `Verbinde mit ${h.name}`, how === 'web' ? 'Termix-Webterminal' : 'in eigenem Fenster')
            } catch (e) {
                notify('error', `Verbindung zu ${h.name} nicht möglich`, errMsg(e))
            }
            return
        }
        const sid = `s${Date.now()}-${++sidCounter}`
        setSessions(list => [...list, {sid, host: h, kind, state: 'connecting'}])
        setActiveTab(sid)
    }

    // Local console (PowerShell, PowerShell 7, Command Prompt) as its own tab; Windows only.
    const [localShells, setLocalShells] = useState<localshell.Shell[]>([])
    useEffect(() => {
        App.LocalShells().then(l => setLocalShells(l ?? [])).catch(() => setLocalShells([]))
    }, [])
    const openLocal = (sh: localshell.Shell, admin = false) => {
        if (!sh) return
        const sid = `l${Date.now()}-${++sidCounter}`
        const title = admin ? `Administrator: ${sh.name}` : `${sh.name} (lokal)`
        const host = {id: LOCAL_HOST_ID, name: title, ip: 'dieser PC', port: 0, connectionType: 'ssh'} as Host
        setSessions(list => [...list, {sid, host, kind: 'local', shellId: sh.id, admin, state: 'connecting', title}])
        setActiveTab(sid)
    }

    const openFiles = (h: Host | null) => {
        if (!h) return
        const sid = `f${Date.now()}-${++sidCounter}`
        setSessions(list => [...list, {sid, host: h, kind: 'files', state: 'connecting', title: `${h.name} · Dateien`}])
        setActiveTab(sid)
    }

    const openWeb = async (h: Host, ep: termix.WebEndpoint) => {
        addRecent(h.id, ep.id)
        try {
            const r = await App.OpenWeb(h.id, ep.id)
            if (r.mode === 'tab') {
                const sid = `w${Date.now()}-${++sidCounter}`
                setSessions(list => [...list, {sid, host: h, kind: 'web', state: 'connected', url: r.url, title: r.title}])
                setActiveTab(sid)
            } else {
                notify('info', `${r.title} im eigenen Fenster`, r.reason ? `Kein Tab möglich: ${r.reason}` : undefined)
            }
        } catch (e) {
            notify('error', 'Web-Oberfläche nicht geöffnet', errMsg(e))
        }
    }

    const closeSession = (sid: string) => {
        setSessions(list => {
            const i = list.findIndex(x => x.sid === sid)
            const next = list.filter(x => x.sid !== sid)
            setActiveTab(cur => cur === sid ? next[Math.max(0, i - 1)]?.sid ?? 'overview' : cur)
            return next
        })
    }

    const setSessionState = useCallback((sid: string, state: string) =>
        setSessions(list => list.map(x => (x.sid === sid ? {...x, state} : x))), [])

    // Native RDP windows sit above the web page — hide them while an overlay needs the space.
    const overlayOpen = !!(editing || moving || deleting || renaming || newFolder !== null || deleteFolder || dissolving || hostMenu || folderMenu || quick)

    // ── Host actions ────────────────────────────────────────────────

    const move = async (ids: number[], target: string) => {
        try {
            await App.MoveHosts(ids, target)
            notify('success', `${ids.length} Host(s) verschoben`, target ? `nach ${target}` : 'aus dem Ordner entfernt')
            await load()
        } catch (e) {
            notify('error', 'Verschieben fehlgeschlagen', errMsg(e))
        }
    }

    const hostSaved = async (created?: Host) => {
        await load()
        if (created) { // show and select the new host
            setSelFolder(null)
            setSelHost(created.id)
            setViewed(created.id)
            setSelected(new Set([created.id]))
            setActiveTab('overview')
        }
    }

    const createFolder = async (value: string) => {
        const name = joinFolder(value)
        if (!name) {
            notify('error', 'Ordner nicht angelegt', 'Bitte einen Namen eingeben.')
            return
        }
        if (allFolders.some(f => f.toLowerCase() === name.toLowerCase())) {
            notify('info', 'Ordner gibt es schon', name)
            setSelFolder(allFolders.find(f => f.toLowerCase() === name.toLowerCase()) ?? name)
            return
        }
        try {
            const stored = await App.CreateFolder(name)
            if (stored) {
                notify('success', 'Ordner angelegt', name)
            } else {
                setLocalFolders(l => [...l, name])
                notify('warning', 'Ordner nur vorläufig angelegt',
                    'Dieser Termix-Server kann keine leeren Ordner speichern. Der Ordner bleibt, sobald ein Host darin liegt (hineinziehen, verschieben oder „Neuer Host hier…“).')
            }
            await load()
            setSelFolder(name)
            setSelHost(null)
            setActiveTab('overview')
        } catch (e) {
            notify('error', 'Ordner nicht angelegt', errMsg(e))
        }
    }

    const remove = async (ids: number[]) => {
        try {
            const n = await App.DeleteHosts(ids)
            notify('success', `${n} Host(s) gelöscht`)
        } catch (e) {
            notify('error', 'Löschen teilweise fehlgeschlagen', errMsg(e))
        }
        setSelected(new Set())
        await load()
    }

    const exportHosts = async () => {
        const ids = selectedIds.length ? selectedIds : visible.map(h => h.id)
        try {
            const path = await App.ExportHosts(ids)
            if (path) notify('success', `${ids.length} Hosts exportiert`, path)
        } catch (e) {
            notify('error', 'Export fehlgeschlagen', errMsg(e))
        }
    }

    const exportOffline = async () => {
        const ids = selectedIds.length ? selectedIds : []
        try {
            const path = await App.ExportOffline(ids)
            if (path) notify('success', `Offline-Hostliste gespeichert (${ids.length || hosts.length} Hosts)`, path)
        } catch (e) {
            notify('error', 'Export fehlgeschlagen', errMsg(e))
        }
    }
    const NEEDS_TERMIX = 'Nur mit Termix-Verbindung'
    const fmtDate = (d: string) => new Date(d).toLocaleDateString('de-DE', {day: '2-digit', month: '2-digit', year: 'numeric'})
    const offlineSince = source.savedAt
        ? new Date(source.savedAt).toLocaleString('de-DE', {day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit'})
        : ''

    const virtual = (e: MouseEvent): PositioningVirtualElement => {
        e.preventDefault()
        const {clientX: x, clientY: y} = e
        return {getBoundingClientRect: () => DOMRect.fromRect({x, y, width: 0, height: 0})}
    }

    const menuHost = hostMenu?.ids.length === 1 ? byId.get(hostMenu.ids[0]) ?? null : null

    // ── Splitter ────────────────────────────────────────────────────

    const dragging = useRef(false)
    const startDrag = (e: React.MouseEvent) => {
        dragging.current = true
        const x0 = e.clientX, w0 = navWidth
        const onMove = (ev: globalThis.MouseEvent) => {
            if (dragging.current) setNavWidth(Math.min(640, Math.max(200, w0 + ev.clientX - x0)))
        }
        const onUp = () => {
            dragging.current = false
            window.removeEventListener('mousemove', onMove)
            window.removeEventListener('mouseup', onUp)
        }
        window.addEventListener('mousemove', onMove)
        window.addEventListener('mouseup', onUp)
    }
    useEffect(() => {
        try {
            localStorage.setItem('termix-explorer.nav.width', String(navWidth))
        } catch { /* storage unavailable */
        }
    }, [navWidth])

    // ── Overview table ──────────────────────────────────────────────

    const columns: TableColumnDefinition<Host>[] = useMemo(() => [
        createTableColumn<Host>({
            columnId: 'status',
            compare: (a, b) => (status.get(a.id)?.state ?? 'unknown').localeCompare(status.get(b.id)?.state ?? 'unknown'),
            renderHeaderCell: () => 'Status',
            renderCell: h => {
                const st = status.get(h.id)
                const state = st?.state ?? 'unknown'
                return (
                    <TableCellLayout truncate title={st?.detail}>
                        <span style={{display: 'inline-flex', alignItems: 'center', gap: 6}}>
                            <span style={{width: 8, height: 8, borderRadius: '50%', backgroundColor: STATUS_COLOR[state]}}/>
                            {STATUS_LABEL[state]}
                        </span>
                    </TableCellLayout>
                )
            },
        }),
        createTableColumn<Host>({
            columnId: 'name', compare: (a, b) => a.name.localeCompare(b.name, 'de', {numeric: true}),
            renderHeaderCell: () => 'Name',
            renderCell: h => <TableCellLayout media={typeIcon(h.connectionType)} truncate>{h.name}</TableCellLayout>,
        }),
        createTableColumn<Host>({
            columnId: 'ip', compare: (a, b) => a.ip.localeCompare(b.ip, 'de', {numeric: true}),
            renderHeaderCell: () => 'Adresse',
            renderCell: h => <TableCellLayout truncate>{h.ip}<span className={s.dim}>:{h.port}</span></TableCellLayout>,
        }),
        createTableColumn<Host>({
            columnId: 'type', compare: (a, b) => a.connectionType.localeCompare(b.connectionType),
            renderHeaderCell: () => 'Typ',
            renderCell: h => (
                <Badge appearance="tint" color={h.connectionType === 'rdp' ? 'brand' : 'informative'}>
                    {CONNECTION_LABEL[h.connectionType] ?? h.connectionType}
                </Badge>
            ),
        }),
        createTableColumn<Host>({
            columnId: 'user', compare: (a, b) => a.username.localeCompare(b.username),
            renderHeaderCell: () => 'Anmeldung',
            renderCell: h => (
                <TableCellLayout truncate media={h.authType === 'credential' ? <Key20Regular/> : undefined}>
                    {h.username || <span className={s.dim}>—</span>}
                </TableCellLayout>
            ),
        }),
        createTableColumn<Host>({
            columnId: 'folder', compare: (a, b) => a.folder.localeCompare(b.folder, 'de', {numeric: true}),
            renderHeaderCell: () => 'Ordner',
            renderCell: h => <TableCellLayout truncate>{h.folder || <span className={s.dim}>—</span>}</TableCellLayout>,
        }),
        createTableColumn<Host>({
            columnId: 'tags', renderHeaderCell: () => 'Tags',
            renderCell: h => (
                <div className={s.tagList}>
                    {(h.tags ?? []).slice(0, 4).map(t => <Badge key={t} appearance="outline" size="small">{t}</Badge>)}
                </div>
            ),
        }),
    ], [s, status])

    const columnSizing = {
        status: {idealWidth: 130, minWidth: 100},
        name: {idealWidth: 240, minWidth: 140}, ip: {idealWidth: 160, minWidth: 110}, type: {idealWidth: 70, minWidth: 64},
        user: {idealWidth: 140, minWidth: 90}, folder: {idealWidth: 240, minWidth: 100}, tags: {idealWidth: 200, minWidth: 80},
    }

    return (
        <div className={s.page}>
            {/* ── Navigation ─────────────────────────────────────── */}
            <aside className={s.nav} style={{width: navWidth}}>
                <div className={s.navHead}>
                    <SearchBox size="small" style={{flexGrow: 1, minWidth: 0}} placeholder="Hosts suchen"
                               value={treeFilter} onChange={(_, d) => setTreeFilter(d.value)}/>
                    <Menu checkedValues={{st: [statusFilter]}} onCheckedValueChange={(_, d) => setStatusFilter(d.checkedItems[0] ?? 'all')}>
                        <MenuTrigger disableButtonEnhancement>
                            <Tooltip content={statusFilter === 'all' ? 'Nach Erreichbarkeit filtern' : `Filter: ${STATUS_LABEL[statusFilter]}`}
                                     relationship="label">
                                <Button size="small" appearance={statusFilter === 'all' ? 'subtle' : 'primary'}
                                        icon={statusFilter === 'all' ? <Filter20Regular/> : <Filter20Filled/>}/>
                            </Tooltip>
                        </MenuTrigger>
                        <MenuPopover>
                            <MenuList>
                                <MenuItemRadio name="st" value="all">Alle Hosts</MenuItemRadio>
                                {(['online', 'offline', 'unknown'] as const).map(v => (
                                    <MenuItemRadio key={v} name="st" value={v} icon={
                                        <span style={{display: 'inline-block', width: 10, height: 10, borderRadius: '50%', backgroundColor: STATUS_COLOR[v]}}/>
                                    }>Nur {STATUS_LABEL[v].toLowerCase()}</MenuItemRadio>
                                ))}
                            </MenuList>
                        </MenuPopover>
                    </Menu>
                    <Tooltip content="Schnellsuche (Strg+K)" relationship="label">
                        <Button size="small" appearance="subtle" icon={<Search20Regular/>} onClick={() => setQuick(true)}/>
                    </Tooltip>
                    <Tooltip content="Aktualisieren" relationship="label">
                        <Button size="small" appearance="subtle" onClick={load} disabled={loading}
                                icon={loading ? <Spinner size="extra-tiny"/> : <ArrowClockwise20Regular/>}/>
                    </Tooltip>
                    <Tooltip content="Termix im Browser öffnen" relationship="label">
                        <Button size="small" appearance="subtle" icon={<Open20Regular/>} disabled={offline} onClick={() => App.OpenTermix()}/>
                    </Tooltip>
                </div>
                <div className={s.navScroll}>
                    <NavTree
                        hosts={shownHosts}
                        folders={statusFilter === 'all' ? allFolders : []}
                        filter={treeFilter}
                        selectedHost={selHost}
                        selectedFolder={selFolder}
                        openHosts={openHosts}
                        blocked={blockedMap}
                        status={status}
                        favorites={favorites}
                        onToggleFavorite={id => toggleFavorite(id)}
                        onAddFavorites={ids => {
                            addFavorites(ids)
                            notify('success', ids.length === 1 ? `${byId.get(ids[0])?.name ?? 'Host'} ist jetzt Favorit` : `${ids.length} Hosts zu Favoriten hinzugefügt`)
                        }}
                        onSelectHost={h => {
                            setSelHost(h.id)
                            setSelFolder(null)
                            setSelected(new Set([h.id]))
                        }}
                        onShowHost={h => {
                            setViewed(h.id)
                            setActiveTab('overview')
                        }}
                        onSelectFolder={f => {
                            setViewed(null)
                            setSelFolder(f)
                            setSelHost(null)
                            setActiveTab('overview')
                        }}
                        onOpenHost={h => openSession(h)}
                        onOpenWeb={openWeb}
                        onHostMenu={(e, h) => setHostMenu({target: virtual(e), ids: [h.id]})}
                        onFolderMenu={(e, f) => setFolderMenu({target: virtual(e), path: f})}
                        onDropHosts={(f, ids) => readOnly ? notify('info', NEEDS_TERMIX, 'Verschieben ist offline nicht möglich.') : manageOff(ids) ? notify('info', NO_MANAGE) : move(ids, f)}
                    />
                </div>
                <Caption1 className={s.navFoot}>
                    {tier ? `${tierHosts.length} in ${tier}` : `${hosts.length} Hosts`}{source.mode === 'local' ? ' · Einzelplatz' : server ? ` · ${server.replace(/^https?:\/\//, '')}` : ''}{source.mode === 'cache' ? ' · offline' : ''}
                </Caption1>
                <ConnectionStatus source={source} server={server} loading={loading} onReload={load} onRetry={retry} onSettings={() => p.onOpenSettings?.()} onAccount={() => p.onOpenAccount?.()}/>
            </aside>
            <div className={s.splitter} onMouseDown={startDrag}/>

            {/* ── Workspace ──────────────────────────────────────── */}
            <section className={s.work}>
                <div className={s.tabs} role="tablist">
                    <div role="tab" aria-selected={activeTab === 'overview'}
                         className={mergeClasses(s.tab, activeTab === 'overview' && s.tabActive)}
                         onClick={() => setActiveTab('overview')}>
                        <Grid20Regular/>
                        <span className={s.tabLabel}>{selFolder ? folderSegments(selFolder).pop() : 'Übersicht'}</span>
                    </div>
                    {sessions.map(x => (
                        <div key={x.sid} role="tab" aria-selected={activeTab === x.sid} title={x.kind === 'local' ? `${x.host.name} — Konsole auf diesem PC${x.admin ? ' mit Administratorrechten' : ''}` : `${x.host.name} — ${x.host.ip}`}
                             className={mergeClasses(s.tab, activeTab === x.sid && s.tabActive)}
                             onClick={() => setActiveTab(x.sid)}
                             onMouseDown={e => {
                                 if (e.button === 1) {
                                     e.preventDefault()
                                     closeSession(x.sid)
                                 }
                             }}>
                            <span className={s.dot} style={{backgroundColor: STATE_COLOR[x.state] ?? STATE_COLOR.closed}}/>
                            {x.admin ? <Shield16Filled className={s.admin}/> : x.kind === 'local' ? <Laptop16Regular/> : x.kind === 'rdp' || x.kind === 'vnc' ? <Desktop16Regular/> : x.kind === 'files' ? <FolderOpen16Regular/> : x.kind === 'web' ? <Globe20Regular style={{fontSize: 16}}/>
                                : <WindowConsole20Regular style={{fontSize: 16}}/>}
                            <span className={s.tabLabel}>{x.title ?? x.host.name}</span>
                            <span className={s.tabClose} role="button" aria-label="Schließen" onClick={e => {
                                e.stopPropagation()
                                closeSession(x.sid)
                            }}><Dismiss12Regular/></span>
                        </div>
                    ))}
                    {localShells.length > 0 && (
                        <Menu>
                            <MenuTrigger disableButtonEnhancement>
                                <Button appearance="subtle" size="small" icon={<Add16Regular/>} style={{alignSelf: 'center', flexShrink: 0}}
                                        title="Lokale Konsole auf diesem PC öffnen" aria-label="Lokale Konsole öffnen"/>
                            </MenuTrigger>
                            <MenuPopover>
                                <MenuList>
                                    {localShells.map(sh => (
                                        <MenuItem key={sh.id} icon={<Laptop16Regular/>} onClick={() => openLocal(sh)}>Lokale Konsole: {sh.name}</MenuItem>
                                    ))}
                                    {localShells.some(sh => sh.admin) && <MenuDivider/>}
                                    {localShells.filter(sh => sh.admin).map(sh => (
                                        <MenuItem key={`a${sh.id}`} icon={<Shield16Filled className={s.admin}/>} onClick={() => openLocal(sh, true)}>Als Administrator: {sh.name}</MenuItem>
                                    ))}
                                </MenuList>
                            </MenuPopover>
                        </Menu>
                    )}
                </div>

                {/* Overview */}
                <div className={mergeClasses(s.pane, activeTab !== 'overview' && s.hidden)}>
                    {source.mode === 'central-trust' && (
                        <MessageBar intent="warning" className={s.error} icon={<PlugDisconnected20Regular/>}>
                            <MessageBarBody>
                                <MessageBarTitle>Zentrale noch nicht bestätigt</MessageBarTitle>
                                Fingerabdruck des Zertifikats: <b>{source.fingerprint}</b>. Bitte mit dem Fingerabdruck vergleichen, den die Zentrale beim Start im Protokoll ausgibt, und nur bei Übereinstimmung bestätigen.
                            </MessageBarBody>
                            <MessageBarActions>
                                <Button size="small" appearance="primary" onClick={async () => {
                                    try {
                                        await App.TrustCentral(server, source.fingerprint)
                                        await load()
                                    } catch (e) {
                                        notify('error', 'Bestätigung fehlgeschlagen', errMsg(e))
                                    }
                                }}>Stimmt, vertrauen</Button>
                            </MessageBarActions>
                        </MessageBar>
                    )}
                    {(source.mode === 'central-login' || source.mode === 'central-password') && (
                        <CentralLoginBar changeRequired={source.mode === 'central-password'} className={s.error} method={source.loginMethod ?? ''} account={source.account ?? ''} rememberDays={source.rememberDays ?? 0} onDone={load}/>
                    )}
                    {source.mode === 'cache' && (
                        <MessageBar intent="warning" className={s.error} icon={<PlugDisconnected20Regular/>}>
                            <MessageBarBody>
                                <MessageBarTitle>{source.cause === 'certificate' ? CAUSE_TEXT.certificate : 'Offline'}{offlineSince ? ` – Stand von ${offlineSince}` : ''}</MessageBarTitle>
                                {source.notice} Kennwörter werden beim Verbinden abgefragt; Bearbeiten ist erst wieder mit Verbindung zum Server möglich.
                            </MessageBarBody>
                            <MessageBarActions>
                                <Button size="small" onClick={load} disabled={loading}>Erneut verbinden</Button>
                            </MessageBarActions>
                        </MessageBar>
                    )}
                    {source.mode === 'central-denied' && (
                        <MessageBar intent="error" className={s.error} icon={<PlugDisconnected20Regular/>}>
                            <MessageBarBody>
                                <MessageBarTitle>Zugriff abgelehnt</MessageBarTitle>
                                {source.notice}. Bitte an einen Admin der Zentrale wenden.
                            </MessageBarBody>
                            <MessageBarActions>
                                <Button size="small" onClick={load} disabled={loading}>Erneut verbinden</Button>
                            </MessageBarActions>
                        </MessageBar>
                    )}
                    {source.mode === 'export' && source.export && (
                        <MessageBar intent={source.export.expired ? 'warning' : 'info'} className={s.error}>
                            <MessageBarBody>
                                <MessageBarTitle>Unterschriebene Exportdatei – nur lesen</MessageBarTitle>
                                Unterschrift geprüft (Schlüssel {source.export.keyId}). Erstellt am {fmtDate(source.export.createdAt)}
                                {source.export.expiresAt ? `, gültig bis ${fmtDate(source.export.expiresAt)}` : ''}.
                                {source.export.expired ? ' Die Datei ist abgelaufen – die Liste kann veraltet sein. Bitte bei der Zentrale eine neue Exportdatei holen.' : ''}
                                {' '}Bearbeiten ist hier nicht möglich; Kennwörter werden beim Verbinden abgefragt.
                            </MessageBarBody>
                        </MessageBar>
                    )}
                    {error && (
                        <MessageBar intent="error" className={s.error}>
                            <MessageBarBody><MessageBarTitle>Hosts konnten nicht geladen werden</MessageBarTitle>{error}</MessageBarBody>
                        </MessageBar>
                    )}
                    <div className={s.bar}>
                        <div className={s.actions}>
                            <Button appearance="primary" icon={<PlugConnected20Regular/>} disabled={!one}
                                    onClick={() => openSession(one)}>Verbinden</Button>
                            <Tooltip content={readOnly ? NEEDS_TERMIX : selFolder ? `Neuen Host in „${selFolder}“ anlegen` : 'Neuen Host anlegen'}
                                     relationship="description">
                                <Button icon={<Add20Regular/>} disabled={readOnly}
                                        onClick={() => setEditing(newHost(selFolder ?? ''))}>Neuer Host</Button>
                            </Tooltip>
                            <Tooltip content={readOnly ? NEEDS_TERMIX : selFolder ? `Neuen Ordner anlegen (Vorschlag: in „${selFolder}“)` : 'Neuen Ordner anlegen'}
                                     relationship="description">
                                <Button icon={<FolderAdd20Regular/>} disabled={readOnly}
                                        onClick={() => setNewFolder(selFolder ? `${selFolder}${FOLDER_SEP}` : '')}>Neuer Ordner</Button>
                            </Tooltip>
                        </div>
                        <Toolbar size="small" className={s.icons}>
                            <Tooltip content={selectedIds.length && selectedIds.every(id => favorites.includes(id))
                                ? 'Aus Favoriten entfernen' : 'Zu Favoriten hinzufügen'} relationship="label">
                                <ToolbarButton disabled={!selectedIds.length}
                                               icon={selectedIds.length && selectedIds.every(id => favorites.includes(id))
                                                   ? <Star20Filled style={{color: tokens.colorPaletteMarigoldForeground1}}/> : <Star20Regular/>}
                                               onClick={() => {
                                                   const allFav = selectedIds.every(id => favorites.includes(id))
                                                   if (allFav) selectedIds.forEach(id => toggleFavorite(id))
                                                   else addFavorites(selectedIds)
                                               }}/>
                            </Tooltip>
                            <Tooltip content="In eigenem Fenster verbinden" relationship="label">
                                <ToolbarButton icon={<WindowNew20Regular/>} disabled={!one || !!blockedWhy(one)} onClick={() => openSession(one, true)}/>
                            </Tooltip>
                            <Tooltip content="Bearbeiten (F2)" relationship="label">
                                <ToolbarButton icon={<Edit20Regular/>} disabled={!one || manageOff(selectedIds)} onClick={() => setEditing(one)}/>
                            </Tooltip>
                            <Tooltip content="In Ordner verschieben (oder im Baum auf einen Ordner ziehen)" relationship="label">
                                <ToolbarButton icon={<FolderArrowRight20Regular/>} disabled={!selectedIds.length || manageOff(selectedIds)}
                                               onClick={() => setMoving(selectedIds)}/>
                            </Tooltip>
                            <Tooltip content="Tier zuweisen" relationship="label">
                                <ToolbarButton icon={<Layer20Regular/>} disabled={!selectedIds.length || manageOff(selectedIds)}
                                               onClick={() => setTiering(selectedIds)}/>
                            </Tooltip>
                            {source.mode === 'central'
                                ? centralAdmin && <Tooltip content="Freigaben an Gruppen der Zentrale" relationship="label">
                                    <ToolbarButton icon={<PeopleTeam20Regular/>} disabled={!selectedIds.length}
                                                   onClick={() => setGranting({kind: 'host', ids: selectedIds})}/>
                                </Tooltip>
                                : <Tooltip content="An Termix-Rollen freigeben (z. B. für das Team)" relationship="label">
                                    <ToolbarButton icon={<PeopleTeam20Regular/>} disabled={!selectedIds.length || offline}
                                                   onClick={() => setSharing(selectedIds)}/>
                                </Tooltip>}
                            <Tooltip content="Exportieren (Auswahl oder alle sichtbaren)" relationship="label">
                                <ToolbarButton icon={<ArrowExportUp20Regular/>} onClick={exportHosts}/>
                            </Tooltip>
                            <Tooltip content="Als Offline-Hostliste exportieren (Auswahl oder alle) — für Jump-Hosts ohne Termix" relationship="label">
                                <ToolbarButton icon={<DocumentArrowDown20Regular/>} disabled={!hosts.length} onClick={exportOffline}/>
                            </Tooltip>
                            <Tooltip content="Löschen" relationship="label">
                                <ToolbarButton icon={<Delete20Regular/>} disabled={!selectedIds.length || manageOff(selectedIds)}
                                               onClick={() => setDeleting(selectedIds)}/>
                            </Tooltip>
                        </Toolbar>
                    </div>
                    <div className={s.filters}>
                        <SearchBox className={s.search} placeholder="Filtern (Name, IP, Tag …)" value={query}
                                   onChange={(_, d) => setQuery(d.value)}/>
                        <Dropdown style={{minWidth: 150}} value={statusFilter === 'all' ? 'Alle Zustände' : STATUS_LABEL[statusFilter]}
                                  selectedOptions={[statusFilter]} onOptionSelect={(_, d) => setStatusFilter(d.optionValue ?? 'all')}>
                            <Option value="all">Alle Zustände</Option>
                            {(['online', 'offline', 'unknown'] as const).map(v => <Option key={v} value={v}>{STATUS_LABEL[v]}</Option>)}
                        </Dropdown>
                        <Dropdown style={{minWidth: 120}} value={typeFilter === 'all' ? 'Alle Typen' : CONNECTION_LABEL[typeFilter]}
                                  selectedOptions={[typeFilter]} onOptionSelect={(_, d) => setTypeFilter(d.optionValue ?? 'all')}>
                            <Option value="all">Alle Typen</Option>
                            {Object.entries(CONNECTION_LABEL).map(([k, v]) => <Option key={k} value={k}>{v}</Option>)}
                        </Dropdown>
                        <Tooltip content="Nur Hosts dieses Tiers anzeigen und prüfen (Tag wie tier0, tier1 …)" relationship="label">
                            <Dropdown style={{minWidth: 120}} value={tier ? `Tier: ${tier}` : 'Alle Tiers'}
                                      selectedOptions={[tier]} onOptionSelect={(_, d) => saveView(d.optionValue ?? '', onlyReachable)}>
                                <Option value="">Alle Tiers</Option>
                                {tiers.map(t => <Option key={t} value={t}>{t}</Option>)}
                            </Dropdown>
                        </Tooltip>
                        <Tooltip content="Jeden Host von diesem PC aus prüfen und nicht erreichbare ausblenden" relationship="label">
                            <Switch label="Nur erreichbare" checked={onlyReachable}
                                    onChange={(_, d) => saveView(tier, d.checked)}/>
                        </Tooltip>
                    </div>
                    <div className={s.split}>
                    <div className={s.grid}>
                        {visible.length === 0 && !loading ? (
                            <div className={s.empty}>
                                {!hosts.length && source.mode === 'central' && centralAdmin ? <>
                                    <Body1 block>In der Zentrale gibt es noch keine Server. Als Admin der Zentrale kannst du sie direkt anlegen.</Body1>
                                    <Body1 block>Damit Kollegen sie sehen und verbinden können, gib danach unter „Zentrale verwalten → Freigaben“ einen Ordner frei.</Body1>
                                    <div style={{display: 'flex', gap: 8, justifyContent: 'center', marginTop: 12}}>
                                        <Button appearance="primary" icon={<Add20Regular/>} onClick={() => setEditing(newHost(''))}>Ersten Server anlegen</Button>
                                        {p.onOpenAdmin && <Button onClick={p.onOpenAdmin}>Zentrale verwalten</Button>}
                                    </div>
                                </> : !hosts.length && source.mode === 'central' ? <>
                                    <Body1 block>Für dein Konto{me?.account || source.account ? ` „${me?.account || source.account}“` : ''} ist noch nichts freigegeben.
                                        {me?.groups?.length ? ` Deine Gruppen: ${me.groups.join(', ')}.` : ' Du bist in keiner Gruppe.'}</Body1>
                                    <Body1 block>Bitte einen Admin der Zentrale, dir Server freizugeben.</Body1>
                                </> : <>
                                    <Body1 block>{!hosts.length ? 'Noch keine Hosts geladen.'
                                        : `${hosts.length} Server sind durch Filter ausgeblendet.`}</Body1>
                                    {hosts.length > 0 && <Button appearance="primary" style={{marginTop: 12}} onClick={() => {
                                        setQuery(''); setTypeFilter('all'); setStatusFilter('all'); setSelFolder(null); setTreeFilter('')
                                        if (tier || onlyReachable) void saveView('', false)
                                    }}>Filter zurücksetzen</Button>}
                                </>}
                            </div>
                        ) : (
                            <DataGrid items={visible} columns={columns} sortable resizableColumns columnSizingOptions={columnSizing}
                                      selectionMode="multiselect" selectedItems={selected}
                                      onSelectionChange={(_, d) => setSelected(d.selectedItems)}
                                      getRowId={(h: Host) => h.id} size="small">
                                <DataGridHeader style={{position: 'sticky', top: 0, zIndex: 1, background: tokens.colorNeutralBackground1}}>
                                    <DataGridRow selectionCell={{checkboxIndicator: {'aria-label': 'Alle auswählen'}}}>
                                        {({renderHeaderCell}) => <DataGridHeaderCell>{renderHeaderCell()}</DataGridHeaderCell>}
                                    </DataGridRow>
                                </DataGridHeader>
                                <DataGridBody<Host>>
                                    {({item, rowId}) => (
                                        <DataGridRow<Host>
                                            key={rowId}
                                            selectionCell={{checkboxIndicator: {'aria-label': 'Auswählen'}}}
                                            draggable
                                            style={blockedWhy(item) ? {opacity: 0.5} : undefined}
                                            title={blockedWhy(item) || undefined}
                                            onDragStart={(e: React.DragEvent) => {
                                                const ids = selected.has(item.id) ? selectedIds : [item.id]
                                                e.dataTransfer.setData('application/x-termix-hosts', JSON.stringify(ids))
                                                e.dataTransfer.effectAllowed = 'move'
                                            }}
                                            onClick={(e: MouseEvent) => {
                                                // The checkbox and Ctrl collect several; a plain click means this server.
                                                if (e.ctrlKey || (e.target as HTMLElement).closest('.fui-DataGridSelectionCell')) return
                                                setSelected(new Set([item.id]))
                                                setViewed(item.id)
                                            }}
                                            onDoubleClick={() => openSession(item)}
                                            onKeyDown={(e: React.KeyboardEvent) => {
                                                if (e.key === 'Enter') openSession(item)
                                                if (e.key === 'F2' && !manageOff([item.id])) setEditing(item)
                                            }}
                                            onContextMenu={(e: MouseEvent) => {
                                                const ids = selected.has(item.id) ? selectedIds : [item.id]
                                                if (!selected.has(item.id)) setSelected(new Set([item.id]))
                                                setHostMenu({target: virtual(e), ids})
                                            }}
                                        >
                                            {({renderCell}) => <DataGridCell>{renderCell(item)}</DataGridCell>}
                                        </DataGridRow>
                                    )}
                                </DataGridBody>
                            </DataGrid>
                        )}
                    </div>
                    {view && <HostView key={view.id} host={view} active={p.active && activeTab === 'overview'} status={status.get(view.id)} access={access[view.id]} central={source.mode === 'central'}
                                       blocked={blockedWhy(view)} canEdit={!manageOff([view.id])} editHint={readOnly ? NEEDS_TERMIX : NO_MANAGE} canCreate={!readOnly}
                                       onConnect={() => openSession(view)} onEdit={() => setEditing(view)}
                                       onShare={source.mode === 'central' ? centralAdmin ? () => setGranting({kind: 'host', ids: [view.id]}) : undefined
                                           : offline ? undefined : () => setSharing([view.id])}
                                       onNew={() => setEditing(newHost(joinFolder(view.folder)))} onClose={() => setViewed(null)}/>}
                    </div>
                    <Caption1 className={s.status}>
                        {visible.length} von {tier ? `${tierHosts.length} Hosts in ${tier}` : `${hosts.length} Hosts`}{selFolder ? ` in ${selFolder}` : ''}
                        {onlyReachable && ` · ${reachableCount} von ${tierHosts.length} erreichbar von diesem PC`}
                        {selectedIds.length > 0 && ` · ${selectedIds.length} ausgewählt`}
                    </Caption1>
                </div>

                {/* Sessions stay mounted while hidden so connections survive tab and page switches. */}
                {sessions.map(x => (
                    <div key={x.sid} className={mergeClasses(s.pane, activeTab !== x.sid && s.hidden)}>
                        <ErrorBoundary>
                            <Suspense fallback={<Spinner label="Lädt …"/>}>
                                {x.kind === 'web' ? <WebView url={x.url ?? ''}/>
                                    : x.kind === 'files'
                                    ? <FileBrowser sid={x.sid} host={x.host} active={p.active && activeTab === x.sid} panelOpen={!!editing}
                                                   onClose={() => closeSession(x.sid)}
                                                   onState={st => setSessionState(x.sid, st)}/>
                                    : x.kind === 'ssh' || x.kind === 'local'
                                    ? <SshTerminal sid={x.sid} host={x.host} local={x.kind === 'local' ? {shellId: x.shellId ?? '', name: x.title ?? '', admin: x.admin} : undefined} active={p.active && activeTab === x.sid} panelOpen={!!editing}
                                                   onClose={() => closeSession(x.sid)}
                                                   onDeclined={() => notify('info', 'Administrator-Konsole nicht geöffnet', 'Die Nachfrage von Windows wurde abgelehnt.')}
                                                   onState={st => setSessionState(x.sid, st)}/>
                                    : x.kind === 'vnc'
                                    ? <VncView sid={x.sid} host={x.host} active={p.active && activeTab === x.sid} panelOpen={!!editing}
                                               onState={st => setSessionState(x.sid, st)}/>
                                    : <RdpView sid={x.sid} host={x.host} selfTest={x.selfTest} offline={offline}
                                               visible={p.active && activeTab === x.sid && !overlayOpen}
                                               active={p.active && activeTab === x.sid} panelOpen={!!editing}
                                               onState={st => setSessionState(x.sid, st)}/>}
                            </Suspense>
                        </ErrorBoundary>
                    </div>
                ))}
            </section>

            {/* ── Menus & dialogs ────────────────────────────────── */}
            <Menu open={!!hostMenu} onOpenChange={(_, d) => !d.open && setHostMenu(null)}
                  positioning={{target: hostMenu?.target}}>
                <MenuPopover>
                    <MenuList>
                        <MenuItem icon={<PlugConnected20Regular/>} disabled={!menuHost || !!blockedWhy(menuHost)} onClick={() => openSession(menuHost)}>
                            <b>Verbinden</b>
                        </MenuItem>
                        <MenuItem icon={<WindowNew20Regular/>} disabled={!menuHost || menuHost.connectionType === 'vnc' || !!blockedWhy(menuHost)}
                                  onClick={() => openSession(menuHost, true)}>In eigenem Fenster verbinden</MenuItem>
                        {menuHost && (menuHost.connectionType === 'ssh' || menuHost.enableSsh) && (
                            <MenuItem icon={<FolderOpen20Regular/>} onClick={() => openFiles(menuHost)}>Dateien (SFTP)</MenuItem>
                        )}
                        <MenuItem icon={<Open20Regular/>} disabled={!menuHost || offline} onClick={() => menuHost && App.OpenInTermix(menuHost.id)}>
                            Im Termix-Webterminal öffnen
                        </MenuItem>
                        {(menuHost?.webEndpoints ?? []).map(ep => (
                            <MenuItem key={ep.id} icon={<Globe20Regular/>} onClick={() => menuHost && openWeb(menuHost, ep)}>
                                Web: {ep.label}
                            </MenuItem>
                        ))}
                        <MenuDivider/>
                        <MenuItem icon={menuHost && favorites.includes(menuHost.id) ? <Star20Filled/> : <Star20Regular/>}
                                  disabled={!menuHost} onClick={() => menuHost && toggleFavorite(menuHost.id)}>
                            {menuHost && favorites.includes(menuHost.id) ? 'Aus Favoriten entfernen' : 'Zu Favoriten'}
                        </MenuItem>
                        <MenuItem icon={<Edit20Regular/>} disabled={!menuHost || manageOff(hostMenu?.ids ?? [])} onClick={() => setEditing(menuHost)}>Bearbeiten…</MenuItem>
                        <MenuItem icon={<FolderArrowRight20Regular/>} disabled={manageOff(hostMenu?.ids ?? [])} onClick={() => setMoving(hostMenu?.ids ?? [])}>Verschieben…</MenuItem>
                        <MenuItem icon={<Layer20Regular/>} disabled={manageOff(hostMenu?.ids ?? [])} onClick={() => setTiering(hostMenu?.ids ?? [])}>Tier zuweisen…</MenuItem>
                        {source.mode === 'central'
                            ? centralAdmin && <MenuItem icon={<PeopleTeam20Regular/>} onClick={() => setGranting({kind: 'host', ids: hostMenu?.ids ?? []})}>Freigaben…</MenuItem>
                            : <MenuItem icon={<PeopleTeam20Regular/>} disabled={offline} onClick={() => setSharing(hostMenu?.ids ?? [])}>Freigeben…</MenuItem>}
                        <MenuDivider/>
                        <MenuItem icon={<Delete20Regular/>} disabled={manageOff(hostMenu?.ids ?? [])} onClick={() => setDeleting(hostMenu?.ids ?? [])}>Löschen…</MenuItem>
                    </MenuList>
                </MenuPopover>
            </Menu>

            <Menu open={!!folderMenu} onOpenChange={(_, d) => !d.open && setFolderMenu(null)}
                  positioning={{target: folderMenu?.target}}>
                <MenuPopover>
                    <MenuList>
                        <MenuItem icon={<Add20Regular/>} disabled={readOnly}
                                  onClick={() => setEditing(newHost(folderMenu?.path ?? ''))}>Neuer Host hier…</MenuItem>
                        <MenuItem icon={<FolderAdd20Regular/>} disabled={readOnly}
                                  onClick={() => setNewFolder(folderMenu?.path ? `${folderMenu.path}${FOLDER_SEP}` : '')}>Unterordner anlegen…</MenuItem>
                        <MenuDivider/>
                        <MenuItem icon={<Edit20Regular/>} disabled={readOnly} onClick={() => setRenaming(folderMenu?.path ?? null)}>Umbenennen…</MenuItem>
                        <MenuItem icon={<Delete20Regular/>}
                                  disabled={!folderMenu || readOnly || (source.mode !== 'local' &&
                                      !(source.mode === 'central' && managedFolders.includes(folderMenu.path))) ||
                                      hosts.some(h => inFolder(h.folder, folderMenu.path))}
                                  onClick={() => setDeleteFolder(folderMenu?.path ?? null)}>Ordner löschen…</MenuItem>
                        <MenuItem icon={<FolderProhibited20Regular/>} disabled={readOnly} onClick={() => setDissolving(folderMenu?.path ?? null)}>
                            Ordner auflösen…
                        </MenuItem>
                        {source.mode === 'central' && centralAdmin && folderMenu?.path && <>
                            <MenuDivider/>
                            <MenuItem icon={<PeopleTeam20Regular/>} onClick={() => setGranting({kind: 'folder', path: folderMenu.path})}>Freigaben…</MenuItem>
                        </>}
                    </MenuList>
                </MenuPopover>
            </Menu>

            {quick && (
                <Suspense fallback={<Spinner label="Lädt …"/>}>
                    <QuickOpen hosts={hosts} status={status} localShells={localShells} onOpenLocal={openLocal} onClose={() => setQuick(false)}
                           onOpen={(h, ep, external) => (ep ? openWeb(h, ep) : openSession(h, external))}/>
                </Suspense>
            )}

            {editing && (
                <Suspense fallback={<Spinner label="Lädt …"/>}>
                    <HostEditor host={editing} onConnect={openSession} access={editing.id ? access[editing.id] : undefined} live={source.mode === 'central'} folders={allFolders} central={source.mode === 'local' || source.mode === 'central' || source.mode === 'cache' && Object.keys(access).length > 0}
                                managedFolders={source.mode === 'central' && !centralAdmin ? managedFolders : undefined} onClose={() => setEditing(null)} onSaved={hostSaved}/>
                </Suspense>
            )}

            <PromptDialog open={newFolder !== null} title="Neuer Ordner" label="Name des Ordners"
                          hint="Unterordner mit / trennen, z. B. Server / Linux. Der Ordner wird angelegt und bleibt auch leer erhalten."
                          initial={newFolder ?? ''} confirmLabel="Anlegen"
                          onConfirm={createFolder} onClose={() => setNewFolder(null)}/>

            <PromptDialog open={!!moving} title={`${moving?.length ?? 0} Host(s) verschieben`} label="Zielordner"
                          hint="Leer lassen, um die Hosts aus ihrem Ordner zu nehmen. Neue Ordner werden automatisch angelegt."
                          initial={selFolder ?? ''} folders={allFolders} confirmLabel="Verschieben"
                          onConfirm={v => move(moving ?? [], v)} onClose={() => setMoving(null)}/>

            <PromptDialog open={!!tiering} title={`Tier für ${tiering?.length ?? 0} Host(s)`} label="Tier"
                          hint="Ersetzt einen vorhandenen Tier-Tag, andere Tags bleiben. Leer lassen für „kein Tier“. Beispiel: tier0"
                          initial={tier} folders={tiers} placeholder="Kein Tier" confirmLabel="Zuweisen"
                          onConfirm={v => setHostsTier(tiering ?? [], v)} onClose={() => setTiering(null)}/>

            {sharing && (
                <Suspense fallback={<Spinner label="Lädt …"/>}>
                    <ShareDialog ids={sharing} onClose={() => setSharing(null)}
                                 onDone={(done, failed, firstError) => failed
                                     ? notify('error', `${done} freigegeben, ${failed} fehlgeschlagen`, firstError)
                                     : notify('success', `${done} Host(s) freigegeben`)}/>
                </Suspense>
            )}

            {granting && (
                <Suspense fallback={<Spinner label="Lädt …"/>}>
                    <CentralGrantsDialog target={granting} onClose={() => setGranting(null)}/>
                </Suspense>
            )}

            <ConfirmDialog open={!!deleting} title="Hosts löschen?" confirmLabel="Endgültig löschen" danger
                           onConfirm={() => remove(deleting ?? [])} onClose={() => setDeleting(null)}>
                {deleting?.length === 1
                    ? <>„{byId.get(deleting[0])?.name}“ wird gelöscht.</>
                    : <>{deleting?.length} Hosts werden gelöscht.</>}
                {' '}Das lässt sich nicht rückgängig machen.
            </ConfirmDialog>

            <PromptDialog open={!!renaming} title="Ordner umbenennen" label="Neuer Name" hint="Unterordner werden mit umbenannt."
                          initial={renaming ?? ''} confirmLabel="Umbenennen"
                          onConfirm={async v => {
                              try {
                                  await renameFolder(renaming ?? '', v)
                                  notify('success', 'Ordner umbenannt', `${renaming} → ${v}`)
                                  if (selFolder === renaming) setSelFolder(v)
                                  await load()
                              } catch (e) {
                                  notify('error', 'Umbenennen fehlgeschlagen', errMsg(e))
                              }
                          }}
                          onClose={() => setRenaming(null)}/>

            {oldFolders.length > 0 && (
                <Suspense fallback={<Spinner label="Lädt …"/>}>
                    <OldFoldersDialog folders={oldFolders} onClose={() => setOldFolders([])} onRenamed={load}/>
                </Suspense>
            )}

            <ConfirmDialog open={!!deleteFolder} title="Ordner löschen?" confirmLabel="Endgültig löschen" danger
                           onConfirm={async () => {
                               if (!deleteFolder) return
                               try {
                                   await App.DeleteFolder(deleteFolder)
                                   if (selFolder && inFolder(selFolder, deleteFolder)) setSelFolder(null)
                               } catch (e) {
                                   notify('error', 'Ordner konnte nicht gelöscht werden', errMsg(e))
                               }
                               await load()
                           }}
                           onClose={() => setDeleteFolder(null)}>
                „{deleteFolder}“ mit allen leeren Unterordnern endgültig löschen?
            </ConfirmDialog>

            <ConfirmDialog open={!!dissolving} title="Ordner auflösen?" confirmLabel="Auflösen"
                           onConfirm={() => {
                               const ids = hosts.filter(h => joinFolder(h.folder) === dissolving).map(h => h.id)
                               return ids.length ? move(ids, parentFolder(dissolving ?? '')) : load()
                           }}
                           onClose={() => setDissolving(null)}>
                Die {hosts.filter(h => joinFolder(h.folder) === dissolving).length} Host(s) direkt in „{dissolving}“ werden
                {parentFolder(dissolving ?? '') ? ` nach „${parentFolder(dissolving ?? '')}“` : ' aus dem Ordner'} verschoben.
                Unterordner bleiben erhalten.
            </ConfirmDialog>
        </div>
    )
}
