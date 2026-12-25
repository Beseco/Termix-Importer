import {useCallback, useEffect, useMemo, useRef, useState} from 'react'
import {
    Body1,
    Breadcrumb,
    BreadcrumbButton,
    BreadcrumbDivider,
    BreadcrumbItem,
    Button,
    Caption1,
    Field,
    Input,
    makeStyles,
    Menu,
    MenuItem,
    MenuList,
    MenuPopover,
    MenuTrigger,
    MessageBar,
    MessageBarBody,
    MessageBarTitle,
    mergeClasses,
    PositioningVirtualElement,
    ProgressBar,
    Spinner,
    Subtitle2,
    Table,
    TableBody,
    TableCell,
    TableCellLayout,
    TableHeader,
    TableHeaderCell,
    TableRow,
    Toolbar,
    ToolbarButton,
    tokens,
    Tooltip,
} from '@fluentui/react-components'
import {
    ArrowClockwise20Regular,
    ArrowDownload20Regular,
    ArrowSync20Regular,
    ArrowUp20Regular,
    ArrowUpload20Regular,
    Delete20Regular,
    Document20Regular,
    Edit20Regular,
    Folder20Filled,
    FolderAdd20Regular,
    FolderArrowUp20Regular,
    Home20Regular,
    LockClosed20Regular,
    ShieldKeyhole20Regular,
} from '@fluentui/react-icons'
import {App, errMsg, EventsOn, Host, isKeyProblem, isTeamProblem, keyProblemTitle, main, OWN_LOGIN, TEAM_TITLE} from '../api'
import {filexfer} from '../../wailsjs/go/models'
import {OnFileDrop, OnFileDropOff} from '../../wailsjs/runtime/runtime'
import {ConfirmDialog, PromptDialog} from './dialogs'
import {useAttempt} from '../lib/attempt'
import {RememberBox, useLoginPrompt} from './LoginPrompt'
import SessionCard from './SessionCard'
import {useNotify} from './notify'

type Entry = filexfer.Entry

const useStyles = makeStyles({
    wrap: {position: 'relative', flexGrow: 1, minHeight: 0, display: 'flex', flexDirection: 'column', backgroundColor: tokens.colorNeutralBackground1},
    bar: {display: 'flex', alignItems: 'center', gap: '6px', padding: '4px 8px', borderBottom: `1px solid ${tokens.colorNeutralStroke2}`, flexWrap: 'wrap'},
    crumbs: {flexGrow: 1, minWidth: 0, overflow: 'hidden'},
    list: {flexGrow: 1, overflow: 'auto'},
    row: {cursor: 'default', userSelect: 'none'},
    sel: {backgroundColor: tokens.colorSubtleBackgroundSelected, ':hover': {backgroundColor: tokens.colorSubtleBackgroundSelected}},
    folder: {color: '#d9a630'},
    dim: {color: tokens.colorNeutralForeground3},
    status: {padding: '5px 12px', borderTop: `1px solid ${tokens.colorNeutralStroke2}`, color: tokens.colorNeutralForeground3, display: 'flex', gap: '12px', alignItems: 'center'},
    drop: {position: 'absolute', inset: 0, zIndex: 3, display: 'grid', placeItems: 'center', pointerEvents: 'none',
        backgroundColor: 'rgba(15,108,189,.12)', outline: `3px dashed ${tokens.colorBrandStroke1}`, outlineOffset: '-8px'},
    overlay: {position: 'absolute', inset: 0, display: 'grid', placeItems: 'center', backgroundColor: tokens.colorNeutralBackground3, zIndex: 2},
    card: {width: '440px', padding: '20px 24px', borderRadius: tokens.borderRadiusXLarge, backgroundColor: tokens.colorNeutralBackground1,
        boxShadow: tokens.shadow16, display: 'flex', flexDirection: 'column', gap: '12px'},
    plain: {display: 'contents'},
    waiting: {display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '16px', maxWidth: '420px', textAlign: 'center'},
    head: {display: 'flex', gap: '10px', alignItems: 'center'},
    mono: {fontFamily: tokens.fontFamilyMonospace, wordBreak: 'break-all', fontSize: tokens.fontSizeBase200},
    actions: {display: 'flex', gap: '8px', justifyContent: 'flex-end'},
})

function size(n: number): string {
    if (n < 1024) return `${n} B`
    const u = ['KB', 'MB', 'GB', 'TB']
    let v = n / 1024, i = 0
    while (v >= 1024 && i < u.length - 1) {
        v /= 1024
        i++
    }
    return `${v.toFixed(v < 10 ? 1 : 0)} ${u[i]}`
}

type Phase =
    | { k: 'connecting' }
    | { k: 'auth'; message: string }
    | { k: 'hostkey'; fingerprint: string; message: string }
    | { k: 'error'; message: string; agent?: string; team?: number }
    | { k: 'ready' }

export default function FileBrowser(p: { sid: string; host: Host; active: boolean; panelOpen?: boolean; onClose?: () => void; onState: (s: string) => void }) {
    const s = useStyles()
    const notify = useNotify()
    const [phase, setPhase] = useState<Phase>({k: 'connecting'})
    const [user, setUser] = useState('')
    const [password, setPassword] = useState('')
    const login = useLoginPrompt(p.host.id)
    const attempt = useAttempt(p.sid)
    // The typed password, only until the question about the server's fingerprint is answered.
    const typed = useRef('')
    const trusted = useRef('')
    const [cwd, setCwd] = useState('/')
    const [home, setHome] = useState('/')
    const [entries, setEntries] = useState<Entry[]>([])
    const [loading, setLoading] = useState(false)
    const [selected, setSelected] = useState<Set<string>>(new Set())
    const [anchor, setAnchor] = useState<string | null>(null)
    const [transfer, setTransfer] = useState<{ name: string; done: number; total: number } | null>(null)
    const [busy, setBusy] = useState('')
    const [dragOver, setDragOver] = useState(false)
    const [menu, setMenu] = useState<PositioningVirtualElement | null>(null)
    const [renaming, setRenaming] = useState<Entry | null>(null)
    const [mkdir, setMkdir] = useState(false)
    const [deleting, setDeleting] = useState<string[] | null>(null)

    const list = useCallback(async (dir: string) => {
        setLoading(true)
        try {
            const r = await App.FilesList(p.sid, dir)
            setCwd(r.path)
            setEntries(r.entries ?? [])
            setSelected(new Set())
        } catch (e) {
            notify('error', 'Ordner nicht lesbar', errMsg(e))
        } finally {
            setLoading(false)
        }
    }, [p.sid, notify])

    const connect = useCallback(async (o: { user?: string; password?: string; trust?: string; remember?: boolean } = {}) => {
        setPhase({k: 'connecting'})
        p.onState('connecting')
        let r: main.SSHResult
        try {
            r = await attempt.run(() => App.FilesOpen(p.sid, p.host.id, o.user ?? '', o.password ?? '', o.trust ?? '', !!o.remember))
        } catch (e) {
            App.FilesClose(p.sid)
            typed.current = ''
            setPhase({k: 'error', message: errMsg(e)})
            p.onState('error')
            return
        }
        if (r.code !== 'hostkey-unknown') typed.current = ''
        if (r.ok) {
            setPhase({k: 'ready'})
            p.onState('connected')
            setHome(r.message || '/')
            list(r.message || '/')
            return
        }
        p.onState('waiting')
        if (r.user) setUser(u => u || r.user)
        if (r.code === 'auth-required') {
            login.refresh()
            setPhase({k: 'auth', message: r.message})
        }
        else if (r.code === 'hostkey-unknown') setPhase({k: 'hostkey', fingerprint: r.fingerprint, message: r.message})
        else {
            setPhase({k: 'error', message: r.message, agent: isKeyProblem(r.code) ? r.code : undefined, team: isTeamProblem(r.code) ? r.teamHost : undefined})
            p.onState('error')
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [p.sid, p.host.id, list])

    useEffect(() => {
        connect()
        const off = EventsOn('files:progress', (sid: string, name: string, done: number, total: number) => {
            if (sid === p.sid) setTransfer({name, done, total})
        })
        return () => {
            off()
            App.FilesClose(p.sid)
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])

    const run = async (label: string, fn: () => Promise<unknown>, done?: string) => {
        setBusy(label)
        setTransfer(null)
        try {
            const r = await fn()
            if (done && r !== '' && r !== 0) notify('success', done, typeof r === 'string' ? r : undefined)
            await list(cwd)
        } catch (e) {
            notify('error', `${label} fehlgeschlagen`, errMsg(e))
            await list(cwd)
        } finally {
            setBusy('')
            setTransfer(null)
        }
    }

    const upload = (folder: boolean) => run('Hochladen', () => App.FilesUpload(p.sid, cwd, folder), 'Hochgeladen')
    const download = (paths: string[]) => run('Herunterladen', () => App.FilesDownload(p.sid, paths), 'Heruntergeladen')

    // Files dropped from Windows Explorer (only the visible tab receives them).
    useEffect(() => {
        if (!p.active || phase.k !== 'ready') return
        OnFileDrop((_x, _y, paths) => {
            setDragOver(false)
            if (paths?.length) run('Hochladen', () => App.FilesUploadPaths(p.sid, cwd, paths), `${paths.length} Element(e) hochgeladen`)
        }, false)
        return () => OnFileDropOff()
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [p.active, phase.k, cwd])

    const byPath = useMemo(() => new Map(entries.map(e => [e.path, e])), [entries])
    const selList = [...selected].filter(x => byPath.has(x))
    const selFiles = selList.filter(x => !byPath.get(x)?.dir)
    const one = selList.length === 1 ? byPath.get(selList[0]) ?? null : null

    const click = (e: React.MouseEvent, en: Entry) => {
        if (e.ctrlKey) {
            setSelected(sel => {
                const n = new Set(sel)
                n.has(en.path) ? n.delete(en.path) : n.add(en.path)
                return n
            })
            setAnchor(en.path)
        } else if (e.shiftKey && anchor) {
            const a = entries.findIndex(x => x.path === anchor), b = entries.findIndex(x => x.path === en.path)
            setSelected(new Set(entries.slice(Math.min(a, b), Math.max(a, b) + 1).map(x => x.path)))
        } else {
            setSelected(new Set([en.path]))
            setAnchor(en.path)
        }
    }
    const open = (en: Entry) => (en.dir ? list(en.path) : download([en.path]))
    const parent = cwd === '/' ? null : cwd.replace(/\/[^/]+\/?$/, '') || '/'

    const onKey = (e: React.KeyboardEvent) => {
        if (e.key === 'Delete' && selList.length) setDeleting(selList)
        else if (e.key === 'F2' && one) setRenaming(one)
        else if (e.key === 'Backspace' && parent) list(parent)
        else if (e.key === 'Enter' && one) open(one)
        else if (e.key === 'a' && e.ctrlKey) setSelected(new Set(entries.map(x => x.path)))
        else if (e.key === 'F5') list(cwd)
        else return
        e.preventDefault()
    }

    const segs = cwd.split('/').filter(Boolean)

    if (phase.k !== 'ready') {
        return (
            <div className={s.wrap}>
                <div className={s.overlay}>
                    {phase.k === 'connecting' && <div className={s.waiting}>
                        <Spinner label={attempt.text || `Verbinde Dateiübertragung mit ${p.host.ip} …`} labelPosition="below"/>
                        <Button size="small" onClick={() => App.FilesClose(p.sid)}>Abbrechen</Button>
                    </div>}
                    {phase.k === 'auth' && (<SessionCard key="auth" active={p.active} panelOpen={p.panelOpen} overlay={s.plain}>
                        <form className={s.card} onSubmit={e => {
                            e.preventDefault()
                            typed.current = password
                            connect({user, password, trust: trusted.current, remember: login.remember})
                            if (login.forget) setPassword('') // not kept in the tab
                        }}>
                            <div className={s.head}><LockClosed20Regular/><Subtitle2>Anmeldung an {p.host.name}</Subtitle2></div>
                            {phase.message && phase.message !== 'Anmeldung fehlgeschlagen' &&
                                <MessageBar intent={phase.message === login.info?.hint ? 'info' : 'warning'}><MessageBarBody>{phase.message}</MessageBarBody></MessageBar>}
                            <Field label="Benutzer"><Input value={user} onChange={(_, d) => setUser(d.value)}/></Field>
                            <Field label="Passwort"><Input type="password" autoFocus value={password} onChange={(_, d) => setPassword(d.value)}/></Field>
                            <RememberBox info={login.info} checked={login.remember} onChange={login.setRemember}/>
                            <div className={s.actions}><Button appearance="primary" type="submit">Verbinden</Button></div>
                        </form>
                    </SessionCard>)}
                    {phase.k === 'hostkey' && (<SessionCard key="hostkey" active={p.active} panelOpen={p.panelOpen} overlay={s.plain}>
                        <div className={s.card}>
                            <div className={s.head}><ShieldKeyhole20Regular/><Subtitle2>Unbekannter Server</Subtitle2></div>
                            <Body1>{phase.message.startsWith('Sprunghost') ? phase.message.split(':')[0] : p.host.ip}: Stimmt der Fingerabdruck?</Body1>
                            <div className={s.mono}>{phase.fingerprint}</div>
                            <div className={s.actions}>
                                <Button appearance="primary" onClick={() => {
                                    trusted.current = phase.fingerprint
                                    connect({user, password: typed.current || password, trust: phase.fingerprint, remember: login.remember})
                                }}>Vertrauen und verbinden</Button>
                            </div>
                        </div>
                    </SessionCard>)}
                    {phase.k === 'error' && (<SessionCard key="error" active={p.active} panelOpen={p.panelOpen} overlay={s.plain}>
                        <div className={s.card}>
                            <MessageBar intent="error" layout="multiline">
                                <MessageBarBody><MessageBarTitle>{phase.team ? TEAM_TITLE : phase.agent ? keyProblemTitle(phase.agent) : 'Keine Dateiübertragung'}</MessageBarTitle>{phase.message}</MessageBarBody>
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
                                    setPhase({k: 'auth', message: ''})
                                    p.onState('waiting')
                                }}>Mit Passwort anmelden</Button>}
                                {phase.agent && p.onClose && <Button onClick={p.onClose}>Abbrechen</Button>}
                            </div>
                        </div>
                    </SessionCard>)}
                </div>
            </div>
        )
    }

    return (
        <div className={s.wrap} tabIndex={0} onKeyDown={onKey}
             onDragEnter={e => e.dataTransfer.types.includes('Files') && setDragOver(true)}
             onDragLeave={e => e.currentTarget === e.target && setDragOver(false)}>
            <div className={s.bar}>
                <Toolbar size="small">
                    <Tooltip content="Übergeordneter Ordner (Rücktaste)" relationship="label">
                        <ToolbarButton icon={<ArrowUp20Regular/>} disabled={!parent} onClick={() => parent && list(parent)}/>
                    </Tooltip>
                    <Tooltip content="Home-Verzeichnis" relationship="label">
                        <ToolbarButton icon={<Home20Regular/>} onClick={() => list(home)}/>
                    </Tooltip>
                    <Tooltip content="Aktualisieren (F5)" relationship="label">
                        <ToolbarButton icon={loading ? <Spinner size="extra-tiny"/> : <ArrowClockwise20Regular/>} onClick={() => list(cwd)}/>
                    </Tooltip>
                </Toolbar>
                <Breadcrumb size="small" className={s.crumbs}>
                    <BreadcrumbItem><BreadcrumbButton onClick={() => list('/')}>/</BreadcrumbButton></BreadcrumbItem>
                    {segs.map((seg, i) => (
                        <span key={i} style={{display: 'contents'}}>
                            {i > 0 && <BreadcrumbDivider/>}
                            <BreadcrumbItem>
                                <BreadcrumbButton current={i === segs.length - 1}
                                                  onClick={() => list('/' + segs.slice(0, i + 1).join('/'))}>{seg}</BreadcrumbButton>
                            </BreadcrumbItem>
                        </span>
                    ))}
                </Breadcrumb>
                <Menu>
                    <MenuTrigger disableButtonEnhancement>
                        <Button appearance="primary" size="small" icon={<ArrowUpload20Regular/>} disabled={!!busy}>Hochladen</Button>
                    </MenuTrigger>
                    <MenuPopover>
                        <MenuList>
                            <MenuItem icon={<Document20Regular/>} onClick={() => upload(false)}>Dateien …</MenuItem>
                            <MenuItem icon={<FolderArrowUp20Regular/>} onClick={() => upload(true)}>Ordner …</MenuItem>
                        </MenuList>
                    </MenuPopover>
                </Menu>
                <Toolbar size="small">
                    <Tooltip content="Herunterladen" relationship="label">
                        <ToolbarButton icon={<ArrowDownload20Regular/>} disabled={!selFiles.length || !!busy} onClick={() => download(selFiles)}/>
                    </Tooltip>
                    <Tooltip content="Neuer Ordner" relationship="label">
                        <ToolbarButton icon={<FolderAdd20Regular/>} onClick={() => setMkdir(true)}/>
                    </Tooltip>
                    <Tooltip content="Umbenennen (F2)" relationship="label">
                        <ToolbarButton icon={<Edit20Regular/>} disabled={!one} onClick={() => setRenaming(one)}/>
                    </Tooltip>
                    <Tooltip content="Löschen (Entf)" relationship="label">
                        <ToolbarButton icon={<Delete20Regular/>} disabled={!selList.length} onClick={() => setDeleting(selList)}/>
                    </Tooltip>
                </Toolbar>
            </div>

            <div className={s.list}>
                {entries.length === 0 && !loading ? (
                    <div style={{padding: 32, textAlign: 'center'}}><Body1 className={s.dim}>Leerer Ordner — Dateien hierher ziehen zum Hochladen.</Body1></div>
                ) : (
                    <Table size="small" aria-label="Dateien">
                        <TableHeader>
                            <TableRow>
                                <TableHeaderCell>Name</TableHeaderCell>
                                <TableHeaderCell style={{width: 100}}>Größe</TableHeaderCell>
                                <TableHeaderCell style={{width: 150}}>Geändert</TableHeaderCell>
                                <TableHeaderCell style={{width: 110}}>Rechte</TableHeaderCell>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {entries.map(en => (
                                <TableRow key={en.path} className={mergeClasses(s.row, selected.has(en.path) && s.sel)}
                                          onClick={e => click(e, en)} onDoubleClick={() => open(en)}
                                          onContextMenu={e => {
                                              e.preventDefault()
                                              if (!selected.has(en.path)) setSelected(new Set([en.path]))
                                              const {clientX: x, clientY: y} = e
                                              setMenu({getBoundingClientRect: () => DOMRect.fromRect({x, y, width: 0, height: 0})})
                                          }}>
                                    <TableCell>
                                        <TableCellLayout truncate media={en.dir ? <Folder20Filled className={s.folder}/> : <Document20Regular/>}>
                                            {en.name}{en.link && <span className={s.dim}> →</span>}
                                        </TableCellLayout>
                                    </TableCell>
                                    <TableCell className={s.dim}>{en.dir ? '' : size(en.size)}</TableCell>
                                    <TableCell className={s.dim}>{new Date(en.modified).toLocaleString('de-DE', {dateStyle: 'short', timeStyle: 'short'})}</TableCell>
                                    <TableCell className={s.dim} style={{fontFamily: tokens.fontFamilyMonospace}}>{en.mode}</TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                )}
            </div>

            <div className={s.status}>
                <Caption1>{entries.length} Einträge{selList.length ? ` · ${selList.length} ausgewählt` : ''}</Caption1>
                {busy && (
                    <div style={{flexGrow: 1, display: 'flex', alignItems: 'center', gap: 8}}>
                        <Caption1>{busy}{transfer ? `: ${transfer.name} (${size(transfer.done)}${transfer.total ? ` von ${size(transfer.total)}` : ''})` : ' …'}</Caption1>
                        <ProgressBar style={{flexGrow: 1}} value={transfer?.total ? transfer.done / transfer.total : undefined}/>
                    </div>
                )}
            </div>

            {dragOver && <div className={s.drop}><Subtitle2>Loslassen zum Hochladen nach {cwd}</Subtitle2></div>}

            <Menu open={!!menu} onOpenChange={(_, d) => !d.open && setMenu(null)} positioning={{target: menu ?? undefined}}>
                <MenuPopover>
                    <MenuList>
                        {one?.dir && <MenuItem icon={<Folder20Filled/>} onClick={() => open(one)}>Öffnen</MenuItem>}
                        <MenuItem icon={<ArrowDownload20Regular/>} disabled={!selFiles.length} onClick={() => download(selFiles)}>Herunterladen</MenuItem>
                        <MenuItem icon={<Edit20Regular/>} disabled={!one} onClick={() => setRenaming(one)}>Umbenennen</MenuItem>
                        <MenuItem icon={<Delete20Regular/>} onClick={() => setDeleting(selList)}>Löschen</MenuItem>
                    </MenuList>
                </MenuPopover>
            </Menu>

            <PromptDialog open={mkdir} title="Neuer Ordner" label="Name" initial="" confirmLabel="Anlegen"
                          onConfirm={name => run('Ordner anlegen', () => App.FilesMkdir(p.sid, cwd, name))}
                          onClose={() => setMkdir(false)}/>
            <PromptDialog open={!!renaming} title="Umbenennen" label="Neuer Name" initial={renaming?.name ?? ''} confirmLabel="Umbenennen"
                          onConfirm={name => run('Umbenennen', () => App.FilesRename(p.sid, renaming!.path, name))}
                          onClose={() => setRenaming(null)}/>
            <ConfirmDialog open={!!deleting} title="Löschen?" confirmLabel="Endgültig löschen" danger
                           onConfirm={() => run('Löschen', () => App.FilesRemove(p.sid, deleting ?? []))}
                           onClose={() => setDeleting(null)}>
                {deleting?.length === 1 ? <>„{byPath.get(deleting[0])?.name}“</> : <>{deleting?.length} Elemente</>} auf {p.host.name} löschen?
                {deleting?.some(x => byPath.get(x)?.dir) && ' Ordner werden mit ihrem gesamten Inhalt gelöscht.'}
            </ConfirmDialog>
        </div>
    )
}
