import {MouseEvent, useCallback, useEffect, useMemo, useState} from 'react'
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
    MenuList,
    MenuPopover,
    MessageBar,
    MessageBarBody,
    MessageBarTitle,
    Option,
    PositioningVirtualElement,
    SearchBox,
    Spinner,
    TableCellLayout,
    TableColumnDefinition,
    TableRowId,
    Toolbar,
    ToolbarButton,
    ToolbarDivider,
    tokens,
    Tooltip,
} from '@fluentui/react-components'
import {
    ArrowClockwise20Regular,
    ArrowExportUp20Regular,
    Delete20Regular,
    Desktop20Regular,
    Edit20Regular,
    FolderArrowRight20Regular,
    Globe20Regular,
    Key20Regular,
    Open20Regular,
    PlugConnected20Regular,
    WindowConsole20Regular,
} from '@fluentui/react-icons'
import {App, CONNECTION_LABEL, errMsg, Host, parentFolder} from '../api'
import {Card, Page} from '../components/layout'
import FolderTree, {ALL, NONE} from '../components/FolderTree'
import HostEditor from '../components/HostEditor'
import {ConfirmDialog, PromptDialog} from '../components/dialogs'
import {useNotify} from '../components/notify'

const useStyles = makeStyles({
    split: {display: 'flex', gap: '12px', flexGrow: 1, minHeight: 0},
    side: {width: '270px', flexShrink: 0, overflowY: 'auto', paddingTop: '4px'},
    main: {flexGrow: 1, minWidth: 0, display: 'flex', flexDirection: 'column'},
    bar: {
        display: 'flex',
        alignItems: 'center',
        gap: '8px',
        padding: '8px 8px 8px 12px',
        borderBottom: `1px solid ${tokens.colorNeutralStroke2}`,
        flexWrap: 'wrap',
    },
    search: {width: '260px'},
    grid: {flexGrow: 1, overflow: 'auto'},
    dim: {color: tokens.colorNeutralForeground3},
    empty: {padding: '48px', textAlign: 'center', color: tokens.colorNeutralForeground3},
    tags: {display: 'flex', gap: '4px', flexWrap: 'nowrap', overflow: 'hidden', '& > *': {flexShrink: 0}},
    status: {padding: '6px 12px', borderTop: `1px solid ${tokens.colorNeutralStroke2}`, color: tokens.colorNeutralForeground3},
})

const typeIcon = (t: string) =>
    t === 'rdp' ? <Desktop20Regular/> : t === 'vnc' ? <Globe20Regular/> : <WindowConsole20Regular/>

function matches(h: Host, q: string): boolean {
    if (!q) return true
    const hay = `${h.name} ${h.ip} ${h.folder} ${h.username} ${h.notes} ${(h.tags ?? []).join(' ')}`.toLowerCase()
    return q.toLowerCase().split(/\s+/).every(w => hay.includes(w))
}

export default function HostsPage() {
    const s = useStyles()
    const notify = useNotify()
    const [hosts, setHosts] = useState<Host[]>([])
    const [folders, setFolders] = useState<string[]>([])
    const [server, setServer] = useState('')
    const [loading, setLoading] = useState(true)
    const [error, setError] = useState('')
    const [folder, setFolder] = useState(ALL)
    const [query, setQuery] = useState('')
    const [typeFilter, setTypeFilter] = useState('all')
    const [selected, setSelected] = useState<Set<TableRowId>>(new Set())
    const [editing, setEditing] = useState<Host | null>(null)
    const [moving, setMoving] = useState<number[] | null>(null)
    const [deleting, setDeleting] = useState<number[] | null>(null)
    const [renaming, setRenaming] = useState<string | null>(null)
    const [dissolving, setDissolving] = useState<string | null>(null)
    const [menu, setMenu] = useState<PositioningVirtualElement | null>(null)

    const load = useCallback(async () => {
        setLoading(true)
        setError('')
        try {
            const r = await App.LoadHosts()
            setHosts(r.hosts ?? [])
            setFolders(r.folders ?? [])
            setServer(r.server)
            setSelected(sel => new Set([...sel].filter(id => r.hosts?.some(h => h.id === id))))
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setLoading(false)
        }
    }, [])

    useEffect(() => {
        load()
    }, [load])

    const counts = useMemo(() => {
        const m = new Map<string, number>()
        for (const h of hosts) if (h.folder) m.set(h.folder, (m.get(h.folder) ?? 0) + 1)
        return m
    }, [hosts])

    const visible = useMemo(() => hosts.filter(h => {
        if (folder === NONE && h.folder) return false
        if (folder !== ALL && folder !== NONE && h.folder !== folder && !h.folder.startsWith(folder + '\\')) return false
        if (typeFilter !== 'all' && h.connectionType !== typeFilter) return false
        return matches(h, query)
    }), [hosts, folder, query, typeFilter])

    const byId = useMemo(() => new Map(hosts.map(h => [h.id, h])), [hosts])
    const selectedIds = [...selected].map(Number).filter(id => byId.has(id))
    const allFolders = useMemo(() => [...new Set([...folders, ...counts.keys()])].sort(), [folders, counts])

    const move = async (ids: number[], target: string) => {
        try {
            await App.MoveHosts(ids, target)
            notify('success', `${ids.length} Host(s) verschoben`, target ? `nach ${target}` : 'aus dem Ordner entfernt')
            await load()
        } catch (e) {
            notify('error', 'Verschieben fehlgeschlagen', errMsg(e))
        }
    }

    const connect = async (h: Host | null) => {
        if (!h) return
        try {
            const how = await App.ConnectHost(h.id)
            const label = how === 'rdp' ? 'Remote Desktop' : how === 'web' ? 'Termix-Webterminal' : 'SSH'
            notify('info', `Verbinde mit ${h.name}`, `${label} · ${h.ip}`)
        } catch (e) {
            notify('error', `Verbindung zu ${h.name} nicht möglich`, errMsg(e))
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

    const columns: TableColumnDefinition<Host>[] = useMemo(() => [
        createTableColumn<Host>({
            columnId: 'name',
            compare: (a, b) => a.name.localeCompare(b.name, 'de'),
            renderHeaderCell: () => 'Name',
            renderCell: h => (
                <TableCellLayout media={typeIcon(h.connectionType)} truncate>{h.name}</TableCellLayout>
            ),
        }),
        createTableColumn<Host>({
            columnId: 'ip',
            compare: (a, b) => a.ip.localeCompare(b.ip, 'de', {numeric: true}),
            renderHeaderCell: () => 'Adresse',
            renderCell: h => <TableCellLayout truncate>{h.ip}<span className={s.dim}>:{h.port}</span></TableCellLayout>,
        }),
        createTableColumn<Host>({
            columnId: 'type',
            compare: (a, b) => a.connectionType.localeCompare(b.connectionType),
            renderHeaderCell: () => 'Typ',
            renderCell: h => (
                <Badge appearance="tint" color={h.connectionType === 'rdp' ? 'brand' : 'informative'}>
                    {CONNECTION_LABEL[h.connectionType] ?? h.connectionType}
                </Badge>
            ),
        }),
        createTableColumn<Host>({
            columnId: 'user',
            compare: (a, b) => a.username.localeCompare(b.username),
            renderHeaderCell: () => 'Anmeldung',
            renderCell: h => (
                <TableCellLayout truncate media={h.authType === 'credential' ? <Key20Regular/> : undefined}>
                    {h.username || <span className={s.dim}>—</span>}
                </TableCellLayout>
            ),
        }),
        createTableColumn<Host>({
            columnId: 'folder',
            compare: (a, b) => a.folder.localeCompare(b.folder, 'de'),
            renderHeaderCell: () => 'Ordner',
            renderCell: h => <TableCellLayout truncate>{h.folder || <span className={s.dim}>—</span>}</TableCellLayout>,
        }),
        createTableColumn<Host>({
            columnId: 'tags',
            renderHeaderCell: () => 'Tags',
            renderCell: h => (
                <div className={s.tags}>
                    {(h.tags ?? []).slice(0, 4).map(t => <Badge key={t} appearance="outline" size="small">{t}</Badge>)}
                </div>
            ),
        }),
    ], [s])

    const columnSizing = {
        name: {idealWidth: 260, minWidth: 140},
        ip: {idealWidth: 170, minWidth: 110},
        type: {idealWidth: 80, minWidth: 70},
        user: {idealWidth: 150, minWidth: 90},
        folder: {idealWidth: 240, minWidth: 100},
        tags: {idealWidth: 220, minWidth: 80},
    }

    const onRowContext = (e: MouseEvent, h: Host) => {
        e.preventDefault()
        if (!selected.has(h.id)) setSelected(new Set([h.id]))
        const {clientX: x, clientY: y} = e
        setMenu({getBoundingClientRect: () => DOMRect.fromRect({x, y, width: 0, height: 0})})
    }

    const onDragStart = (e: React.DragEvent, h: Host) => {
        const ids = selected.has(h.id) ? selectedIds : [h.id]
        e.dataTransfer.setData('application/x-termix-hosts', JSON.stringify(ids))
        e.dataTransfer.effectAllowed = 'move'
    }

    const one = selectedIds.length === 1 ? byId.get(selectedIds[0]) ?? null : null

    return (
        <Page
            title="Hosts"
            subtitle={server ? <>Verbunden mit {server}</> : 'Termix-Hosts verwalten'}
            actions={<>
                <Button icon={<Open20Regular/>} onClick={() => App.OpenTermix()}>Termix öffnen</Button>
                <Button appearance="primary" icon={loading ? <Spinner size="tiny"/> : <ArrowClockwise20Regular/>}
                        onClick={load} disabled={loading}>Aktualisieren</Button>
            </>}
        >
            {error && (
                <MessageBar intent="error">
                    <MessageBarBody>
                        <MessageBarTitle>Hosts konnten nicht geladen werden</MessageBarTitle>
                        {error}
                    </MessageBarBody>
                </MessageBar>
            )}
            <div className={s.split}>
                <Card className={s.side}>
                    <FolderTree
                        folders={folders}
                        counts={counts}
                        total={hosts.length}
                        unfiled={hosts.filter(h => !h.folder).length}
                        selected={folder}
                        onSelect={setFolder}
                        onDropHosts={(f, ids) => move(ids, f)}
                        onRename={setRenaming}
                        onDissolve={setDissolving}
                    />
                </Card>
                <Card className={s.main}>
                    <div className={s.bar}>
                        <SearchBox className={s.search} placeholder="Suchen (Name, IP, Tag …)" value={query}
                                   onChange={(_, d) => setQuery(d.value)}/>
                        <Dropdown style={{minWidth: 120}} value={typeFilter === 'all' ? 'Alle Typen' : CONNECTION_LABEL[typeFilter]}
                                  selectedOptions={[typeFilter]} onOptionSelect={(_, d) => setTypeFilter(d.optionValue ?? 'all')}>
                            <Option value="all">Alle Typen</Option>
                            {Object.entries(CONNECTION_LABEL).map(([k, v]) => <Option key={k} value={k}>{v}</Option>)}
                        </Dropdown>
                        <ToolbarDivider/>
                        <Button appearance="primary" icon={<PlugConnected20Regular/>} disabled={!one}
                                onClick={() => connect(one)}>Verbinden</Button>
                        <Toolbar size="small">
                            <Tooltip content="Bearbeiten (F2)" relationship="label">
                                <ToolbarButton icon={<Edit20Regular/>} disabled={!one} onClick={() => setEditing(one)}/>
                            </Tooltip>
                            <Tooltip content="In Ordner verschieben (oder auf einen Ordner ziehen)" relationship="label">
                                <ToolbarButton icon={<FolderArrowRight20Regular/>} disabled={!selectedIds.length}
                                               onClick={() => setMoving(selectedIds)}/>
                            </Tooltip>
                            <Tooltip content="Im Termix-Webterminal öffnen" relationship="label">
                                <ToolbarButton icon={<Open20Regular/>} disabled={!one}
                                               onClick={() => one && App.OpenInTermix(one.id)}/>
                            </Tooltip>
                            <Tooltip content="Exportieren (Auswahl oder alle sichtbaren)" relationship="label">
                                <ToolbarButton icon={<ArrowExportUp20Regular/>} onClick={exportHosts}/>
                            </Tooltip>
                            <Tooltip content="Löschen" relationship="label">
                                <ToolbarButton icon={<Delete20Regular/>} disabled={!selectedIds.length}
                                               onClick={() => setDeleting(selectedIds)}/>
                            </Tooltip>
                        </Toolbar>
                    </div>
                    <div className={s.grid}>
                        {visible.length === 0 && !loading ? (
                            <div className={s.empty}>
                                <Body1>{hosts.length ? 'Keine Hosts für diesen Filter.' : 'Noch keine Hosts geladen.'}</Body1>
                            </div>
                        ) : (
                            <DataGrid
                                items={visible}
                                columns={columns}
                                sortable
                                resizableColumns
                                columnSizingOptions={columnSizing}
                                selectionMode="multiselect"
                                selectedItems={selected}
                                onSelectionChange={(_, d) => setSelected(d.selectedItems)}
                                getRowId={(h: Host) => h.id}
                                size="small"
                            >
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
                                            onDragStart={(e: React.DragEvent) => onDragStart(e, item)}
                                            onDoubleClick={() => connect(item)}
                                            onKeyDown={(e: React.KeyboardEvent) => {
                                                if (e.key === 'Enter') connect(item)
                                                if (e.key === 'F2') setEditing(item)
                                            }}
                                            onContextMenu={(e: MouseEvent) => onRowContext(e, item)}
                                        >
                                            {({renderCell}) => <DataGridCell>{renderCell(item)}</DataGridCell>}
                                        </DataGridRow>
                                    )}
                                </DataGridBody>
                            </DataGrid>
                        )}
                    </div>
                    <Caption1 className={s.status}>
                        {visible.length} von {hosts.length} Hosts
                        {selectedIds.length > 0 && ` · ${selectedIds.length} ausgewählt`}
                    </Caption1>
                </Card>
            </div>

            <Menu open={!!menu} onOpenChange={(_, d) => !d.open && setMenu(null)} positioning={{target: menu ?? undefined}}>
                <MenuPopover>
                    <MenuList>
                        <MenuItem icon={<PlugConnected20Regular/>} disabled={!one} onClick={() => connect(one)}>
                            <b>Verbinden</b> ({one ? (one.connectionType === 'rdp' ? 'Remote Desktop' : one.connectionType === 'ssh' ? 'SSH' : 'Web') : ''})
                        </MenuItem>
                        <MenuItem icon={<Open20Regular/>} disabled={!one} onClick={() => one && App.OpenInTermix(one.id)}>
                            Im Termix-Webterminal öffnen
                        </MenuItem>
                        <MenuDivider/>
                        <MenuItem icon={<Edit20Regular/>} disabled={!one} onClick={() => setEditing(one)}>Bearbeiten…</MenuItem>
                        <MenuItem icon={<FolderArrowRight20Regular/>} onClick={() => setMoving(selectedIds)}>
                            Verschieben…
                        </MenuItem>
                        <MenuDivider/>
                        <MenuItem icon={<Delete20Regular/>} onClick={() => setDeleting(selectedIds)}>
                            Löschen…
                        </MenuItem>
                    </MenuList>
                </MenuPopover>
            </Menu>

            <HostEditor host={editing} folders={allFolders} onClose={() => setEditing(null)} onSaved={load}/>

            <PromptDialog
                open={!!moving}
                title={`${moving?.length ?? 0} Host(s) verschieben`}
                label="Zielordner"
                hint="Leer lassen, um die Hosts aus ihrem Ordner zu nehmen. Neue Ordner werden automatisch angelegt."
                initial={folder !== ALL && folder !== NONE ? folder : ''}
                folders={allFolders}
                confirmLabel="Verschieben"
                onConfirm={v => move(moving ?? [], v)}
                onClose={() => setMoving(null)}
            />

            <ConfirmDialog
                open={!!deleting}
                title="Hosts löschen?"
                confirmLabel="Endgültig löschen"
                danger
                onConfirm={() => remove(deleting ?? [])}
                onClose={() => setDeleting(null)}
            >
                {deleting?.length === 1
                    ? <>„{byId.get(deleting[0])?.name}“ wird aus Termix gelöscht.</>
                    : <>{deleting?.length} Hosts werden aus Termix gelöscht.</>}
                {' '}Das lässt sich nicht rückgängig machen.
            </ConfirmDialog>

            <PromptDialog
                open={!!renaming}
                title="Ordner umbenennen"
                label="Neuer Name"
                hint="Unterordner werden mit umbenannt."
                initial={renaming ?? ''}
                confirmLabel="Umbenennen"
                onConfirm={async v => {
                    try {
                        await App.RenameFolder(renaming ?? '', v)
                        notify('success', 'Ordner umbenannt', `${renaming} → ${v}`)
                        if (folder === renaming) setFolder(v)
                        await load()
                    } catch (e) {
                        notify('error', 'Umbenennen fehlgeschlagen', errMsg(e))
                    }
                }}
                onClose={() => setRenaming(null)}
            />

            <ConfirmDialog
                open={!!dissolving}
                title="Ordner auflösen?"
                confirmLabel="Auflösen"
                onConfirm={() => {
                    const ids = hosts.filter(h => h.folder === dissolving).map(h => h.id)
                    return ids.length ? move(ids, parentFolder(dissolving ?? '')) : load()
                }}
                onClose={() => setDissolving(null)}
            >
                Die {hosts.filter(h => h.folder === dissolving).length} Host(s) direkt in „{dissolving}“ werden
                {parentFolder(dissolving ?? '') ? ` nach „${parentFolder(dissolving ?? '')}“` : ' aus dem Ordner'} verschoben.
                Unterordner bleiben erhalten.
            </ConfirmDialog>
        </Page>
    )
}
