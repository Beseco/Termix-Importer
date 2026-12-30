import {ReactElement, useCallback, useEffect, useMemo, useState} from 'react'
import {
    Badge,
    Body1,
    Button,
    Caption1,
    Checkbox,
    Combobox,
    Dialog,
    DialogActions,
    DialogBody,
    DialogContent,
    DialogSurface,
    DialogTitle,
    Dropdown,
    Field,
    Input,
    makeStyles,
    MessageBar,
    MessageBarActions,
    MessageBarBody,
    MessageBarTitle,
    mergeClasses,
    Option,
    ProgressBar,
    Radio,
    RadioGroup,
    Spinner,
    Subtitle2,
    Switch,
    Textarea,
    Tab,
    Table,
    TableBody,
    TableCell,
    TableCellLayout,
    TableHeader,
    TableHeaderCell,
    TableRow,
    TabList,
    tokens,
    Tooltip,
} from '@fluentui/react-components'
import {
    Add20Regular,
    ArrowRight16Regular,
    Copy20Regular,
    Delete20Regular,
    Desktop20Regular,
    DocumentTable20Regular,
    FolderOpen20Regular,
    Play20Filled,
    Save20Regular,
    Search20Regular,
    ServerMultiple20Regular,
    WifiSettings20Regular,
} from '@fluentui/react-icons'
import {App, engine, errMsg, EventsOn, FOLDER_SEP, formatDate, hostsource, joinFolder, main, Profile, loginProfileOf, relativeTime, splitTags, store, termix} from '../api'
import {Card, Page, Section, useFormStyles} from '../components/layout'
import {ConfirmDialog, FolderCombobox} from '../components/dialogs'
import {useNotify} from '../components/notify'

const useStyles = makeStyles({
    split: {display: 'flex', gap: '12px', flexGrow: 1, minHeight: 0},
    list: {width: '270px', flexShrink: 0, display: 'flex', flexDirection: 'column', overflow: 'hidden'},
    listItems: {flexGrow: 1, overflowY: 'auto', padding: '6px', display: 'flex', flexDirection: 'column', gap: '2px'},
    listHead: {padding: '10px 10px 6px 14px', display: 'flex', alignItems: 'center', justifyContent: 'space-between'},
    item: {
        display: 'flex',
        gap: '10px',
        alignItems: 'center',
        padding: '8px 10px',
        borderRadius: tokens.borderRadiusMedium,
        cursor: 'pointer',
        ':hover': {backgroundColor: tokens.colorSubtleBackgroundHover},
    },
    itemSel: {backgroundColor: tokens.colorSubtleBackgroundSelected},
    itemIcon: {
        width: '32px', height: '32px', borderRadius: '6px', display: 'grid', placeItems: 'center', flexShrink: 0,
        backgroundColor: tokens.colorBrandBackground2, color: tokens.colorBrandForeground2,
    },
    itemText: {display: 'flex', flexDirection: 'column', minWidth: 0},
    ellipsis: {overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap'},
    dim: {color: tokens.colorNeutralForeground3},
    editor: {flexGrow: 1, minWidth: 0, display: 'flex', flexDirection: 'column', minHeight: 0},
    editorHead: {display: 'flex', alignItems: 'center', gap: '12px', padding: '0 4px 8px 4px'},
    tabBody: {flexGrow: 1, overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: '12px', paddingTop: '12px'},
    empty: {flexGrow: 1, display: 'grid', placeItems: 'center', color: tokens.colorNeutralForeground3, textAlign: 'center'},
    counts: {display: 'flex', gap: '8px', flexWrap: 'wrap', alignItems: 'center'},
    planTable: {overflow: 'auto', maxHeight: '100%'},
    change: {display: 'inline-flex', alignItems: 'center', gap: '4px'},
    old: {color: tokens.colorNeutralForeground3, textDecorationLine: 'line-through'},
    mapTable: {
        maxWidth: '1100px',
        // boxes fill their column instead of overlapping the next one
        '& .fui-Combobox': {minWidth: 0, width: '100%'},
        '& .fui-Combobox__input': {minWidth: 0, width: '100%'},
    },
    runBar: {display: 'flex', gap: '12px', alignItems: 'center', flexWrap: 'wrap'},
    grow: {flexGrow: 1},
})

const TYPE_ICON: Record<string, ReactElement> = {
    vmware: <ServerMultiple20Regular/>,
    proxmox: <ServerMultiple20Regular/>,
    rdm: <Desktop20Regular/>,
    csv: <DocumentTable20Regular/>,
    netscan: <WifiSettings20Regular/>,
}

const ACTION: Record<string, { label: string; color: 'success' | 'brand' | 'warning' | 'subtle' }> = {
    create: {label: 'Neu', color: 'success'},
    update: {label: 'Ändern', color: 'brand'},
    orphan: {label: 'Nicht mehr in Quelle', color: 'warning'},
    unchanged: {label: 'Unverändert', color: 'subtle'},
}

const FIELD_LABEL: Record<string, string> = {
    name: 'Name', ip: 'Adresse', folder: 'Ordner', connectionType: 'Typ', port: 'Port', tags: 'Tags',
}

function emptyProfile(name: string, sourceType: string): Profile {
    return store.Profile.createFrom({
        id: '', name, sourceType,
        source: {
            host: '', port: sourceType === 'proxmox' ? 8006 : sourceType === 'vmware' ? 443 : 0,
            user: '', password: '', tokenName: '', tokenValue: '', verifySsl: false, includeOff: false,
            folderFilter: '', nodeFilter: '', filePath: '', delimiter: ',', includeRdp: true, includeSsh: true,
            includeVnc: false, resolveDns: true, subnet: '', scanPorts: '22,3389,5900,23', nmapPath: '',
        },
        folderMapping: {}, defaultFolder: '', credLinux: '', credWindows: '', credByFolder: {},
        tags: [], shareRoles: [], orphanPolicy: 'keep', folderOnCreate: false, loginProfile: '', profileByFolder: {}, lastRun: '',
    })
}

// ── Source form ─────────────────────────────────────────────────────

function SourceForm(p: { profile: Profile; onChange: (src: store.SourceConfig) => void }) {
    const f = useFormStyles()
    const src = p.profile.source
    const set = (patch: Partial<store.SourceConfig>) => p.onChange(store.SourceConfig.createFrom({...src, ...patch}))
    const txt = (label: string, key: keyof store.SourceConfig, opts: { placeholder?: string; type?: 'password' | 'number'; hint?: string; required?: boolean } = {}) => (
        <Field label={label} hint={opts.hint} required={opts.required}>
            <Input type={opts.type ?? 'text'} placeholder={opts.placeholder} value={String(src[key] ?? '')}
                   onChange={(_, d) => set({[key]: opts.type === 'number' ? parseInt(d.value) || 0 : d.value})}/>
        </Field>
    )
    const pick = async (title: string, pattern: string) => {
        const path = await App.PickFile(title, pattern)
        if (path) set({filePath: path})
    }
    const fileField = (label: string, pattern: string, hint?: string) => (
        <Field label={label} hint={hint} required>
            <div className={f.row}>
                <Input className={f.grow} value={src.filePath} onChange={(_, d) => set({filePath: d.value})}/>
                <Button icon={<FolderOpen20Regular/>} onClick={() => pick(label, pattern)}>Durchsuchen…</Button>
            </div>
        </Field>
    )

    switch (p.profile.sourceType) {
        case 'vmware':
            return (
                <Section title="vCenter / ESXi" description="Das Passwort wird im Windows-Anmeldeinformationsspeicher abgelegt.">
                    <div className={f.grid}>
                        {txt('Server', 'host', {placeholder: 'vcenter01.example.lan', required: true})}
                        {txt('Port', 'port', {type: 'number'})}
                        {txt('Benutzer', 'user', {placeholder: 'administrator@vsphere.local', required: true})}
                        {txt('Passwort', 'password', {type: 'password', required: true})}
                        {txt('Ordnerfilter', 'folderFilter', {hint: 'Nur VMs, deren Ordnerpfad diesen Text enthält'})}
                    </div>
                    <div className={f.row}>
                        <Switch label="Ausgeschaltete VMs einbeziehen" checked={src.includeOff} onChange={(_, d) => set({includeOff: d.checked})}/>
                        <Switch label="SSL-Zertifikat prüfen" checked={src.verifySsl} onChange={(_, d) => set({verifySsl: d.checked})}/>
                    </div>
                </Section>
            )
        case 'proxmox':
            return (
                <Section title="Proxmox VE" description="Empfohlen: API-Token (Datacenter → Berechtigungen → API-Token) mit Leserechten. Token und Passwort liegen im Windows-Anmeldeinformationsspeicher.">
                    <div className={f.grid}>
                        {txt('Server', 'host', {placeholder: 'pve01.example.lan', required: true})}
                        {txt('Port', 'port', {type: 'number'})}
                        {txt('Benutzer', 'user', {placeholder: 'root@pam', required: true})}
                        {txt('Token-Name', 'tokenName', {placeholder: 'termix'})}
                        {txt('Token-Wert', 'tokenValue', {type: 'password', placeholder: 'xxxxxxxx-xxxx-…'})}
                        {txt('… oder Passwort', 'password', {type: 'password'})}
                        {txt('Nur Node', 'nodeFilter', {hint: 'Leer = alle Nodes'})}
                    </div>
                    <div className={f.row}>
                        <Switch label="Gestoppte VMs/Container einbeziehen" checked={src.includeOff} onChange={(_, d) => set({includeOff: d.checked})}/>
                        <Switch label="SSL-Zertifikat prüfen" checked={src.verifySsl} onChange={(_, d) => set({verifySsl: d.checked})}/>
                    </div>
                    <Caption1>VMs benötigen den QEMU Guest Agent, damit Proxmox ihre IP-Adresse kennt.</Caption1>
                </Section>
            )
        case 'rdm':
            return (
                <Section title="Remote Desktop Manager" description="Export aus RDM: Datei → Exportieren → JSON (empfohlen) oder CSV.">
                    {fileField('Exportdatei', '*.json;*.csv')}
                    <div className={f.row}>
                        <Switch label="RDP" checked={src.includeRdp} onChange={(_, d) => set({includeRdp: d.checked})}/>
                        <Switch label="SSH" checked={src.includeSsh} onChange={(_, d) => set({includeSsh: d.checked})}/>
                        <Switch label="VNC" checked={src.includeVnc} onChange={(_, d) => set({includeVnc: d.checked})}/>
                        <Switch label="DNS-Namen in IP auflösen" checked={src.resolveDns} onChange={(_, d) => set({resolveDns: d.checked})}/>
                    </div>
                </Section>
            )
        case 'csv':
            return (
                <Section title="CSV-Datei" description="Pflichtspalten: name, ip — optional: os, port (mehrere mit ;), folder.">
                    {fileField('Datei', '*.csv;*.txt')}
                    <div className={f.grid}>{txt('Trennzeichen', 'delimiter', {placeholder: ','})}</div>
                </Section>
            )
        case 'netscan':
            return (
                <Section title="Netzwerk-Scan" description="Benötigt nmap (https://nmap.org). Gefunden werden Geräte mit offenen Ports.">
                    <div className={f.grid}>
                        {txt('Subnetz', 'subnet', {placeholder: '10.0.0.0/24', required: true})}
                        {txt('Ports', 'scanPorts', {placeholder: '22,3389,5900,23'})}
                        {txt('Pfad zu nmap.exe', 'nmapPath', {hint: 'Leer = automatisch suchen'})}
                    </div>
                </Section>
            )
    }
    return null
}

// ── Rules form ──────────────────────────────────────────────────────

function RulesForm(p: {
    profile: Profile
    central: boolean
    sourceFolders: string[]
    folders: string[]
    creds: termix.Credential[]
    roles: termix.Role[]
    onChange: (patch: Partial<Profile>) => void
}) {
    const s = useStyles()
    const f = useFormStyles()
    const pr = p.profile
    const [loginNames, setLoginNames] = useState<string[]>([])
    useEffect(() => {
        App.GetLoginProfiles().then(l => setLoginNames((l ?? []).map(x => x.name))).catch(() => undefined)
    }, [])
    const rows = useMemo(
        () => [...new Set([...Object.keys(pr.folderMapping ?? {}), ...p.sourceFolders])].sort((a, b) => a.localeCompare(b, 'de')),
        [pr.folderMapping, p.sourceFolders],
    )
    const setMap = (src: string, target: string) => p.onChange({folderMapping: {...pr.folderMapping, [src]: target}})
    // Same rule as the engine: mapped folder, else default folder, else source folder.
    const target = (src: string) =>
        (pr.folderMapping?.[src] || pr.defaultFolder || src).split(/[\\/]/).map(x => x.trim()).filter(Boolean).join(FOLDER_SEP)
    const setCred = (folder: string, cred: string) => {
        // Also drops older spellings of the same folder ("A\B").
        const next = Object.fromEntries(Object.entries(pr.credByFolder ?? {}).filter(([f]) => joinFolder(f) !== folder))
        if (cred) next[folder] = cred
        p.onChange({credByFolder: next})
    }
    const setLogin = (folder: string, name: string) => {
        const next = Object.fromEntries(Object.entries(pr.profileByFolder ?? {}).filter(([f]) => joinFolder(f) !== folder))
        if (name) next[folder] = name
        p.onChange({profileByFolder: next})
    }
    // Contradicting rules of an older version: the sync refuses to run until one is chosen.
    const conflicts = useMemo(() => {
        const by = new Map<string, Set<string>>()
        for (const [f, c] of Object.entries(pr.credByFolder ?? {})) {
            if (c) by.set(joinFolder(f), (by.get(joinFolder(f)) ?? new Set()).add(c))
        }
        return [...by].filter(([, c]) => c.size > 1).map(([folder, c]) => ({folder, creds: [...c].sort()}))
    }, [pr.credByFolder])
    const credBox = (value: string, onChange: (v: string) => void, placeholder: string) => (
        <Combobox freeform value={value} placeholder={placeholder}
                  onChange={e => onChange(e.target.value)} onOptionSelect={(_, d) => onChange(d.optionValue ?? '')}>
            {p.creds.map(c => <Option key={c.id} value={c.name}>{c.name}</Option>)}
        </Combobox>
    )
    const loginBox = (label: string, value: string, onChange: (v: string) => void, placeholder: string) => (
        <Combobox freeform aria-label={label} value={value} placeholder={placeholder}
                  onChange={e => onChange(e.target.value)} onOptionSelect={(_, d) => onChange(d.optionValue ?? '')}>
            {loginNames.map(n => <Option key={n} value={n}>{n}</Option>)}
        </Combobox>
    )
    const roleLabel = (r: termix.Role) => r.displayName || r.name

    return (<>
        <Section title="Ordner-Zuordnung"
                 description={`Wohin sollen Hosts aus den Ordnern der Quelle in ${p.central ? 'der Zentrale' : 'Termix'}? Leer = Quellordner übernehmen. Das Anmeldeprofil gilt für neue Hosts in diesem Ordner.`}>
            {!p.central && conflicts.map(c => (
                <MessageBar key={c.folder} intent="warning" layout="multiline">
                    <MessageBarBody>
                        <MessageBarTitle>Zugangsdaten für „{c.folder}“ sind nicht eindeutig</MessageBarTitle>
                        Für diesen Ordner sind verschiedene Zugangsdaten hinterlegt. Bitte eine auswählen und das Profil
                        speichern – vorher läuft der Sync dieses Profils nicht.
                    </MessageBarBody>
                    <MessageBarActions>
                        {c.creds.map(x => <Button key={x} size="small" onClick={() => setCred(c.folder, x)}>{x}</Button>)}
                    </MessageBarActions>
                </MessageBar>
            ))}
            {rows.length === 0 ? (
                <Body1 className={s.dim}>Noch keine Quellordner bekannt — einmal „Vorschau“ ausführen.</Body1>
            ) : (
                <Table size="small" className={s.mapTable}>
                    <TableHeader>
                        <TableRow>
                            <TableHeaderCell>Ordner in der Quelle</TableHeaderCell>
                            <TableHeaderCell style={{width: 28}}/>
                            <TableHeaderCell>{p.central ? 'Ordner in der Zentrale' : 'Ordner in Termix'}</TableHeaderCell>
                            <TableHeaderCell style={{width: 220}}>Anmeldeprofil</TableHeaderCell>
                            {!p.central && <TableHeaderCell style={{width: 220}}>Credential (SSH, optional)</TableHeaderCell>}
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {rows.map(r => (
                            <TableRow key={r}>
                                <TableCell><TableCellLayout truncate>{r}</TableCellLayout></TableCell>
                                <TableCell><ArrowRight16Regular/></TableCell>
                                <TableCell>
                                    <FolderCombobox value={pr.folderMapping?.[r] ?? ''} folders={p.folders}
                                                    placeholder={joinFolder(r)} onChange={v => setMap(r, v)}/>
                                </TableCell>
                                <TableCell>
                                    {loginBox(`Anmeldeprofil für ${target(r)}`, pr.profileByFolder?.[target(r)] ?? '',
                                        v => setLogin(target(r), v), pr.loginProfile ? `Standard (${pr.loginProfile})` : '(keins)')}
                                </TableCell>
                                {!p.central && <TableCell>
                                    {credBox(pr.credByFolder?.[target(r)] ?? '', v => setCred(target(r), v), 'Standard')}
                                </TableCell>}
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            )}
            <div className={f.grid}>
                <Field label="Ordner für Geräte ohne Zuordnung" hint="Leer = Quellordner übernehmen">
                    <FolderCombobox value={pr.defaultFolder} folders={p.folders} placeholder="(Quellordner)"
                                    onChange={v => p.onChange({defaultFolder: v})}/>
                </Field>
            </div>
            <Checkbox checked={pr.folderOnCreate} onChange={(_, d) => p.onChange({folderOnCreate: !!d.checked})}
                      label="Ordner nur beim Anlegen setzen (von Hand verschobene Hosts bleiben, wo sie sind)"/>
        </Section>

        <Section title="Anmeldung"
                 description={(p.central ? '' : 'Credential: Name eines Termix-Credentials für SSH (pro Zielordner abweichend in der Tabelle oben). ')
                     + 'Anmeldeprofil: gilt für alle Ordner, für die oben keins gewählt ist. Nur der Name wird am Host vermerkt – jeder Kollege verbindet mit seinem eigenen Profil dieses Namens (SSH und RDP). Ein am Host schon gewähltes Profil bleibt.'}>
            <div className={f.grid}>
                {!p.central && <Field label="Credential für SSH-Hosts">{credBox(pr.credLinux, v => p.onChange({credLinux: v}), 'Standard aus Einstellungen')}</Field>}
                <Field label="Anmeldeprofil für neue Hosts" hint="Leer = keins, z. B. „Tier 3“">
                    {loginBox('Anmeldeprofil für neue Hosts', pr.loginProfile ?? '', v => p.onChange({loginProfile: v}), '(keins)')}
                </Field>
            </div>
        </Section>

        <Section title={p.central ? 'Tags' : 'Tags und Freigabe'}
                 description={p.central ? 'Wer die Hosts sieht, regeln die Gruppen und Freigaben der Zentrale.' : undefined}>
            <div className={f.grid}>
                <Field label="Zusätzliche Tags" hint="Kommagetrennt; Quelle und Betriebssystem werden automatisch getaggt">
                    <Input value={pr.tags.join(', ')} onChange={(_, d) => p.onChange({tags: splitTags(d.value)})}/>
                </Field>
                {!p.central && <Field label="Neue Hosts teilen mit" hint="Leer = Einstellung aus den globalen Einstellungen">
                    <Dropdown multiselect placeholder="Globale Einstellung" value={pr.shareRoles.join(', ')}
                              selectedOptions={pr.shareRoles}
                              onOptionSelect={(_, d) => p.onChange({shareRoles: d.selectedOptions})}>
                        {p.roles.map(r => <Option key={r.id} value={r.name} text={roleLabel(r)}>{roleLabel(r)}</Option>)}
                    </Dropdown>
                </Field>}
            </div>
        </Section>

        <Section title="Hosts, die in der Quelle verschwinden"
                 description="Erkannt werden nur Hosts, die dieses Profil selbst angelegt oder abgeglichen hat.">
            <RadioGroup value={pr.orphanPolicy} onChange={(_, d) => p.onChange({orphanPolicy: d.value})}>
                <Radio value="keep" label="Behalten und in der Vorschau anzeigen"/>
                <Radio value="mark" label="Markieren (Tag „nicht-in-quelle“), nie löschen"/>
                <Radio value="delete" label={`In ${p.central ? 'der Zentrale' : 'Termix'} löschen (wird vor jedem Sync einzeln bestätigt)`}/>
            </RadioGroup>
        </Section>
    </>)
}

// ── Preview & run ───────────────────────────────────────────────────

function PreviewPanel(p: {
    profile: Profile
    central: boolean
    dirty: boolean
    save: () => Promise<Profile | null>
    onFolders: (f: string[]) => void
    onGotoRules: () => void
    onRan: () => void
}) {
    const s = useStyles()
    const f = useFormStyles()
    const notify = useNotify()
    const into = p.central ? 'in die Zentrale' : 'nach Termix'
    const inside = p.central ? 'in der Zentrale' : 'in Termix'
    const [plan, setPlan] = useState<engine.Plan | null>(null)
    const [busy, setBusy] = useState<'' | 'preview' | 'run'>('')
    const [progress, setProgress] = useState<{ message: string; done: number; total: number } | null>(null)
    const [skip, setSkip] = useState<Set<string>>(new Set())
    const [showUnchanged, setShowUnchanged] = useState(false)
    const [deleteOrphans, setDeleteOrphans] = useState(false)
    const [confirmRun, setConfirmRun] = useState(false)
    const [result, setResult] = useState<store.RunRecord | null>(null)
    const [error, setError] = useState('')
    const [cli, setCli] = useState('')
    const [exported, setExported] = useState<main.ServerExport | null>(null)

    const exportServer = async () => {
        try {
            if (p.dirty && !(await p.save())) return
            const r = await App.ExportServerProfiles()
            if (r.path) setExported(r)
        } catch (e) {
            notify('error', 'Export fehlgeschlagen', errMsg(e))
        }
    }

    useEffect(() => EventsOn('progress', (d: { message: string; done: number; total: number }) => setProgress(d)), [])
    useEffect(() => {
        App.CLICommand(p.profile.name).then(setCli)
    }, [p.profile.name])
    useEffect(() => {
        App.StartPage().then(sp => {
            if (sp === 'sync/preview') preview()
        })
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])
    useEffect(() => {
        setPlan(null)
        setResult(null)
        setError('')
    }, [p.profile.id])

    const preview = async () => {
        let prof: Profile | null = p.profile
        if (p.dirty) prof = await p.save()
        if (!prof) return
        setBusy('preview')
        setError('')
        setResult(null)
        setProgress(null)
        try {
            const pl = await App.PreviewSync(prof.id)
            setPlan(pl)
            setSkip(new Set())
            setDeleteOrphans(false)
            p.onFolders(pl.folders ?? [])
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy('')
            setProgress(null)
        }
    }

    const run = async () => {
        setBusy('run')
        setProgress(null)
        try {
            const r = await App.RunSync(p.profile.id, deleteOrphans, [...skip])
            setResult(r)
            setPlan(null)
            p.onRan()
            notify(r.failed ? 'warning' : 'success', 'Sync abgeschlossen',
                `${r.created} angelegt, ${r.updated} aktualisiert, ${r.deleted} gelöscht`)
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy('')
            setProgress(null)
        }
    }

    const items = plan?.items ?? []
    const shown = items.filter(i => showUnchanged || i.action !== 'unchanged')
    const counts = plan?.counts ?? {}
    const marking = p.profile.orphanPolicy === 'mark'
    const toMark = marking ? items.filter(i => i.action === 'orphan'
        && !(i.existing?.tags ?? []).some(t => t.toLowerCase() === 'nicht-in-quelle')).length : 0
    const pending = items.filter(i => (i.action === 'create' || i.action === 'update') && !skip.has(i.key)).length
        + (deleteOrphans ? (counts.orphan ?? 0) : 0) + toMark
    const unmapped = (plan?.folders ?? []).filter(f => !p.profile.folderMapping?.[f])
    const toggle = (key: string, on: boolean) => setSkip(sk => {
        const n = new Set(sk)
        on ? n.delete(key) : n.add(key)
        return n
    })

    const folderCell = (it: engine.Item) => {
        const ch = it.changes?.find(c => c.field === 'folder')
        if (ch) return <span className={s.change}><span className={s.old}>{ch.old || '—'}</span><ArrowRight16Regular/>{ch.new || '—'}</span>
        return (it.desired ?? it.existing)?.folder || <span className={s.dim}>—</span>
    }
    // A profile chosen at an existing host stays, so that one is shown first.
    const loginOf = (it: engine.Item) => loginProfileOf(it.existing?.tags) || loginProfileOf(it.desired?.tags)
    const details = (it: engine.Item) => (it.changes ?? []).filter(c => c.field !== 'folder')
        .map(c => `${FIELD_LABEL[c.field] ?? c.field}: ${c.old} → ${c.new}`).join(' · ')

    return (<>
        <div className={s.runBar}>
            <Button appearance={plan ? 'secondary' : 'primary'} icon={busy === 'preview' ? <Spinner size="tiny"/> : <Search20Regular/>}
                    onClick={preview} disabled={!!busy}>
                {plan ? 'Neu abfragen' : 'Quelle abfragen (Vorschau)'}
            </Button>
            {busy === 'preview' && <Button onClick={() => App.CancelPreview()}>Abbrechen</Button>}
            {plan && (
                <Button appearance="primary" icon={busy === 'run' ? <Spinner size="tiny"/> : <Play20Filled/>}
                        disabled={!!busy || pending === 0} onClick={() => setConfirmRun(true)}>
                    {pending ? `${pending} Änderung(en) übernehmen` : 'Keine Änderungen'}
                </Button>
            )}
            <div className={s.grow}/>
            {plan && <Switch label="Unveränderte anzeigen" checked={showUnchanged} onChange={(_, d) => setShowUnchanged(d.checked)}/>}
        </div>

        {busy && (
            <div>
                <Caption1>{progress?.message ?? (busy === 'preview' ? 'Frage Quelle ab…' : `Übertrage ${into}…`)}</Caption1>
                <ProgressBar value={progress && progress.total ? progress.done / progress.total : undefined}/>
            </div>
        )}
        {error && <MessageBar intent="error"><MessageBarBody><MessageBarTitle>Fehler</MessageBarTitle>{error}</MessageBarBody></MessageBar>}
        {result && (
            <MessageBar intent={result.failed ? 'warning' : 'success'}>
                <MessageBarBody>
                    <MessageBarTitle>Sync abgeschlossen in {result.duration}</MessageBarTitle>
                    {result.created} angelegt, {result.updated} aktualisiert, {result.deleted} gelöscht,
                    {result.marked > 0 && <> {result.marked} markiert,</>}
                    {' '}{result.shared} geteilt, {result.failed} Fehler.
                    {result.errors?.length > 0 && <ul style={{margin: '4px 0 0 0'}}>{result.errors.slice(0, 8).map((e, i) => <li key={i}>{e}</li>)}</ul>}
                </MessageBarBody>
            </MessageBar>
        )}

        {plan && <>
            <div className={s.counts}>
                <Badge size="large" appearance="tint" color="success">{counts.create ?? 0} neu</Badge>
                <Badge size="large" appearance="tint" color="brand">{counts.update ?? 0} ändern</Badge>
                <Badge size="large" appearance="tint" color="warning">
                    {counts.orphan ?? 0} nicht mehr in Quelle{marking && toMark > 0 ? ` (${toMark} werden markiert)` : ''}
                </Badge>
                <Badge size="large" appearance="tint" color="subtle">{counts.unchanged ?? 0} unverändert</Badge>
                {(counts.orphan ?? 0) > 0 && p.profile.orphanPolicy === 'delete' && (
                    <Checkbox label={`${counts.orphan} verschwundene Host(s) ${inside} löschen`} checked={deleteOrphans}
                              onChange={(_, d) => setDeleteOrphans(!!d.checked)}/>
                )}
            </div>
            {unmapped.length > 0 && (
                <MessageBar intent="info">
                    <MessageBarBody>{unmapped.length} Quellordner ohne Zuordnung — Hosts landen im
                        {p.profile.defaultFolder ? ` Standardordner „${p.profile.defaultFolder}“` : ' gleichnamigen Ordner'}.</MessageBarBody>
                    <MessageBarActions><Button size="small" onClick={p.onGotoRules}>Zuordnen</Button></MessageBarActions>
                </MessageBar>
            )}
            <Card className={s.planTable}>
                {shown.length === 0 ? (
                    <div style={{padding: 32, textAlign: 'center'}}><Body1 className={s.dim}>Alles aktuell — keine Änderungen nötig.</Body1></div>
                ) : (
                    <Table size="small">
                        <TableHeader>
                            <TableRow>
                                <TableHeaderCell style={{width: 40}}/>
                                <TableHeaderCell style={{width: 150}}>Aktion</TableHeaderCell>
                                <TableHeaderCell>Host</TableHeaderCell>
                                <TableHeaderCell>Ordner</TableHeaderCell>
                                <TableHeaderCell style={{width: 60}}>Typ</TableHeaderCell>
                                <TableHeaderCell style={{width: 130}}>Anmeldeprofil</TableHeaderCell>
                                {!p.central && <TableHeaderCell style={{width: 130}}>Credential</TableHeaderCell>}
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {shown.map(it => {
                                const h = it.desired ?? it.existing
                                const selectable = it.action === 'create' || it.action === 'update'
                                const more = details(it)
                                return (
                                    <TableRow key={it.key}>
                                        <TableCell>
                                            {selectable && <Checkbox checked={!skip.has(it.key)} onChange={(_, d) => toggle(it.key, !!d.checked)}/>}
                                        </TableCell>
                                        <TableCell><Badge appearance="tint" color={ACTION[it.action].color}>{ACTION[it.action].label}</Badge></TableCell>
                                        <TableCell>
                                            <TableCellLayout truncate description={more ? `${h?.ip} · ${more}` : h?.ip}>
                                                {h?.name}
                                            </TableCellLayout>
                                        </TableCell>
                                        <TableCell><TableCellLayout truncate>{folderCell(it)}</TableCellLayout></TableCell>
                                        <TableCell>{h?.connectionType?.toUpperCase()}</TableCell>
                                        <TableCell><TableCellLayout truncate>{loginOf(it) || <span className={s.dim}>—</span>}</TableCellLayout></TableCell>
                                        {!p.central && <TableCell><TableCellLayout truncate>{it.credential || <span className={s.dim}>—</span>}</TableCellLayout></TableCell>}
                                    </TableRow>
                                )
                            })}
                        </TableBody>
                    </Table>
                )}
            </Card>
        </>}

        {!plan && !busy && !result && !error && (
            <Body1 className={s.dim}>
                Die Vorschau fragt die Quelle ab und vergleicht sie mit {p.central ? 'der Zentrale' : 'Termix'}. Erst „Änderungen übernehmen“ schreibt {into}.
                {p.central && ' Verglichen werden nur Hosts, die du in der Zentrale sehen darfst.'}
            </Body1>
        )}

        <Section title="Zentral auf dem Server synchronisieren"
                 description={(p.central ? 'Der Server-Sync der Zentrale' : 'Der Container „termix-sync“')
                     + ' gleicht alle Profile regelmäßig ab – unabhängig von diesem PC. Der Export enthält keine Passwörter oder Tokens.'}>
            <div className={f.row}>
                <Button icon={<ServerMultiple20Regular/>} onClick={exportServer}>Alle Profile für den Server exportieren…</Button>
            </div>
        </Section>

        <Section title="Auf diesem PC automatisch synchronisieren"
                 description={'Diesen Befehl in der Windows-Aufgabenplanung hinterlegen. Mit -dry-run wird nur angezeigt, was sich ändern würde.'
                     + (p.central ? ' Das geht nur, wenn die Zentrale dich ohne Passwort über deinen PC erkennt. Verlangt sie ein Passwort, nutze den Server-Sync.' : '')}>
            <div className={f.row}>
                <Input readOnly value={cli} style={{flexGrow: 1, fontFamily: tokens.fontFamilyMonospace}}/>
                <Tooltip content="Kopieren" relationship="label">
                    <Button icon={<Copy20Regular/>} onClick={() => {
                        navigator.clipboard.writeText(cli)
                        notify('success', 'Befehl kopiert')
                    }}/>
                </Tooltip>
            </div>
        </Section>

        <ServerExportDialog central={p.central} result={exported} onClose={() => setExported(null)}/>

        <ConfirmDialog open={confirmRun} title={`Änderungen ${into} übernehmen?`} confirmLabel="Übernehmen"
                       danger={deleteOrphans} onConfirm={run} onClose={() => setConfirmRun(false)}>
            {pending} Änderung(en) werden {into} geschrieben.
            {deleteOrphans && <> <b>{counts.orphan} Host(s) werden gelöscht.</b></>}
            {toMark > 0 && <> {toMark} Host(s) bekommen den Tag „nicht-in-quelle“.</>}
        </ConfirmDialog>
    </>)
}

function ServerExportDialog(p: { central: boolean; result: main.ServerExport | null; onClose: () => void }) {
    const notify = useNotify()
    const r = p.result
    const copy = (text: string, what: string) => navigator.clipboard.writeText(text)
        .then(() => notify('success', `${what} kopiert`))
        .catch(e => notify('error', 'Kopieren fehlgeschlagen', errMsg(e)))
    return (
        <Dialog open={!!r} onOpenChange={(_, d) => !d.open && p.onClose()}>
            <DialogSurface style={{maxWidth: 760}}>
                <DialogBody>
                    <DialogTitle>Profile für den Server exportiert</DialogTitle>
                    {r && <DialogContent style={{display: 'flex', flexDirection: 'column', gap: 12}}>
                        {p.central
                            ? <Body1>Gespeichert unter <b>{r.path}</b>. Auf dem Server der Zentrale
                                als <code>raxoon-zentrale/sync/profiles.json</code> ablegen.</Body1>
                            : <Body1>Gespeichert unter <b>{r.path}</b>. Auf dem Server als <code>termix-sync/profiles.json</code> neben
                                die docker-compose.yml von Termix kopieren.</Body1>}
                        {r.warnings.map((w, i) => (
                            <MessageBar key={i} intent="warning"><MessageBarBody>{w}</MessageBarBody></MessageBar>
                        ))}
                        <Body1>Im Container nötig (Werte z. B. in die <code>.env</code> neben der Compose-Datei):</Body1>
                        <ul style={{margin: 0}}>
                            {p.central
                                ? <li><code>RAXOON_SYNC_CONFIG=/config/profiles.json</code> – schaltet den Server-Sync ein (braucht auch <code>RAXOON_ADMIN_TOKEN</code>)</li>
                                : <li><code>TERMIX_SYNC_API_KEY</code> – API-Key eines eigenen Termix-Benutzers, z. B. „sync“</li>}
                            {r.envVars.map(e => <li key={e}><code>{e}</code></li>)}
                        </ul>
                        {r.compose && <Field label={p.central ? 'Ergänzung für die compose.yaml der Zentrale, unter „environment:“' : 'Ergänzung für die docker-compose.yml'}>
                            <Textarea readOnly value={r.compose} rows={p.central ? 4 : 14}
                                      style={{fontFamily: tokens.fontFamilyMonospace}}/>
                        </Field>}
                    </DialogContent>}
                    <DialogActions>
                        <Button icon={<Copy20Regular/>} disabled={!r?.compose} onClick={() => r && copy(r.compose, 'Compose-Ausschnitt')}>Kopieren</Button>
                        <Button appearance="primary" onClick={p.onClose}>Schließen</Button>
                    </DialogActions>
                </DialogBody>
            </DialogSurface>
        </Dialog>
    )
}

// ── Server-Sync status ──────────────────────────────────────────────

/** Shows when the Server-Sync (Docker container) last ran, from its status host in Termix. */
function ServerSyncCard(p: { info: hostsource.SyncStatusInfo | null }) {
    const [open, setOpen] = useState(false)
    const i = p.info
    if (!i) return null
    const stand = i.savedAt ? ` (Stand: ${formatDate(i.savedAt)}, Offline-Kopie)` : ''
    if (i.state === 'none') {
        return <MessageBar intent="info"><MessageBarBody>
            <MessageBarTitle>Server-Sync</MessageBarTitle>Kein Server-Sync eingerichtet{stand}
        </MessageBarBody></MessageBar>
    }
    if (i.state === 'broken') {
        return <MessageBar intent="info"><MessageBarBody>
            <MessageBarTitle>Server-Sync</MessageBarTitle>
            Der Statuseintrag des Server-Syncs ist nicht lesbar{stand}. Der nächste Lauf schreibt ihn neu.
        </MessageBarBody></MessageBar>
    }
    const errors = (i.results ?? []).filter(r => r.error)
    const stale = i.state === 'stale'
    return (
        <MessageBar intent={stale ? 'warning' : i.failed > 0 ? 'error' : 'success'}>
            <MessageBarBody>
                <MessageBarTitle>Server-Sync</MessageBarTitle>
                {stale && <>Server-Sync läuft anscheinend nicht mehr. </>}
                Letzter Server-Sync: {relativeTime(i.time)} ({formatDate(i.time)}), {i.profiles} {i.profiles === 1 ? 'Profil' : 'Profile'}
                {i.failed > 0 ? `, ${i.failed} mit Fehler` : ', ohne Fehler'}{stand}
                {open && errors.length > 0 && (
                    <ul style={{margin: '6px 0 0'}}>
                        {errors.map(r => <li key={r.name}><b>{r.name}</b>: {r.error}</li>)}
                    </ul>
                )}
            </MessageBarBody>
            {errors.length > 0 && (
                <MessageBarActions>
                    <Button size="small" onClick={() => setOpen(!open)}>{open ? 'Fehler ausblenden' : 'Fehler anzeigen'}</Button>
                </MessageBarActions>
            )}
        </MessageBar>
    )
}

// ── Page ────────────────────────────────────────────────────────────

export default function SyncPage() {
    const s = useStyles()
    const notify = useNotify()
    const [profiles, setProfiles] = useState<Profile[]>([])
    const [syncInfo, setSyncInfo] = useState<hostsource.SyncStatusInfo | null>(null)
    const [types, setTypes] = useState<main.SourceType[]>([])
    const [selId, setSelId] = useState('')
    const [draft, setDraft] = useState<Profile | null>(null)
    const [dirty, setDirty] = useState(false)
    const [tab, setTab] = useState<'source' | 'rules' | 'preview'>('source')
    const [sourceFolders, setSourceFolders] = useState<Record<string, string[]>>({})
    const [folders, setFolders] = useState<string[]>([])
    const [creds, setCreds] = useState<termix.Credential[]>([])
    const [roles, setRoles] = useState<termix.Role[]>([])
    const [central, setCentral] = useState<boolean | null>(null) // null = not known yet
    const [creating, setCreating] = useState(false)
    const [newName, setNewName] = useState('')
    const [newType, setNewType] = useState('vmware')
    const [deleting, setDeleting] = useState(false)

    const loadProfiles = useCallback(async (select?: string) => {
        const ps = (await App.ListProfiles()) ?? []
        setProfiles(ps)
        const id = select ?? selId
        const cur = ps.find(p => p.id === id) ?? ps[0]
        if (cur && (select !== undefined || !dirty)) {
            setSelId(cur.id)
            setDraft(store.Profile.createFrom(cur))
            setDirty(false)
        }
        if (!cur) setDraft(null)
    }, [selId, dirty])

    useEffect(() => {
        loadProfiles().catch(e => notify('error', 'Profile nicht lesbar', errMsg(e)))
        App.SourceTypes().then(setTypes)
        App.LoadHosts().then(r => setFolders(r.folders ?? [])).catch(() => undefined)
            .then(() => App.ServerSyncStatus()).then(setSyncInfo).catch(() => undefined)
        App.GetSettings().then(st => {
            const c = st.hostSource === 'central'
            setCentral(c)
            if (c) return // credentials and roles exist only in Termix
            App.ListCredentials().then(x => setCreds(x ?? [])).catch(() => undefined)
            App.ListRoles().then(x => setRoles(x ?? [])).catch(() => undefined)
        }).catch(e => notify('error', 'Einstellungen nicht lesbar', errMsg(e)))
        App.StartPage().then(sp => sp === 'sync/preview' && setTab('preview'))
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])

    const select = (p: Profile) => {
        if (dirty && !confirm('Ungespeicherte Änderungen verwerfen?')) return
        setSelId(p.id)
        setDraft(store.Profile.createFrom(p))
        setDirty(false)
    }

    const patch = (pt: Partial<Profile>) => {
        if (!draft) return
        setDraft(store.Profile.createFrom({...draft, ...pt}))
        setDirty(true)
    }

    const save = async (): Promise<Profile | null> => {
        if (!draft) return null
        try {
            const saved = await App.SaveProfile(draft)
            setDraft(store.Profile.createFrom(saved))
            setDirty(false)
            const ps = (await App.ListProfiles()) ?? []
            setProfiles(ps)
            notify('success', 'Profil gespeichert', saved.name)
            return saved
        } catch (e) {
            notify('error', 'Speichern fehlgeschlagen', errMsg(e))
            return null
        }
    }

    const create = async () => {
        try {
            const p = await App.SaveProfile(emptyProfile(newName.trim(), newType))
            setCreating(false)
            setNewName('')
            setTab('source')
            await loadProfiles(p.id)
        } catch (e) {
            notify('error', 'Profil nicht angelegt', errMsg(e))
        }
    }

    if (central === null) return <Page title="Sync"><Spinner/></Page>

    const typeLabel = (t: string) => types.find(x => x.id === t)?.label ?? t

    return (
        <Page title="Sync" subtitle={`Quellen mit ${central ? 'der Zentrale' : 'Termix'} abgleichen — Vorschau zuerst, dann gezielt übernehmen`}>
            <ServerSyncCard info={syncInfo}/>
            <div className={s.split}>
                <Card className={s.list}>
                    <div className={s.listHead}>
                        <Subtitle2>Profile</Subtitle2>
                        <Tooltip content="Neues Profil" relationship="label">
                            <Button appearance="subtle" icon={<Add20Regular/>} onClick={() => setCreating(true)}/>
                        </Tooltip>
                    </div>
                    <div className={s.listItems}>
                        {profiles.length === 0 && (
                            <div style={{padding: 12}}>
                                <Body1 className={s.dim}>Noch kein Profil. Lege eins für vCenter, Proxmox, RDM, CSV oder einen Netzwerk-Scan an.</Body1>
                                <Button style={{marginTop: 12}} appearance="primary" icon={<Add20Regular/>}
                                        onClick={() => setCreating(true)}>Neues Profil</Button>
                            </div>
                        )}
                        {profiles.map(p => (
                            <div key={p.id} className={mergeClasses(s.item, p.id === selId && s.itemSel)} onClick={() => select(p)}>
                                <div className={s.itemIcon}>{TYPE_ICON[p.sourceType]}</div>
                                <div className={s.itemText}>
                                    <Body1 className={s.ellipsis}><b>{p.name}</b></Body1>
                                    <Caption1 className={mergeClasses(s.dim, s.ellipsis)}>
                                        {typeLabel(p.sourceType)} · {p.lastRun ? formatDate(p.lastRun) : 'nie synchronisiert'}
                                    </Caption1>
                                </div>
                            </div>
                        ))}
                    </div>
                </Card>

                <div className={s.editor}>
                    {!draft ? (
                        <div className={s.empty}><Body1>Profil auswählen oder neu anlegen.</Body1></div>
                    ) : (<>
                        <div className={s.editorHead}>
                            <Input value={draft.name} onChange={(_, d) => patch({name: d.value})}
                                   style={{fontWeight: 600, minWidth: 260}} appearance="underline"/>
                            <Badge appearance="tint">{typeLabel(draft.sourceType)}</Badge>
                            {dirty && <Badge appearance="filled" color="warning">nicht gespeichert</Badge>}
                            <div className={s.grow}/>
                            <Button icon={<Delete20Regular/>} appearance="subtle" onClick={() => setDeleting(true)}>Löschen</Button>
                            <Button icon={<Save20Regular/>} appearance={dirty ? 'primary' : 'secondary'} disabled={!dirty}
                                    onClick={save}>Speichern</Button>
                        </div>
                        <TabList selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as typeof tab)} style={{flexWrap: 'wrap'}}>
                            <Tab value="source">Quelle</Tab>
                            <Tab value="rules">Regeln</Tab>
                            <Tab value="preview">Vorschau &amp; Sync</Tab>
                        </TabList>
                        <div className={s.tabBody}>
                            {tab === 'source' && <SourceForm profile={draft} onChange={src => patch({source: src})}/>}
                            {tab === 'rules' && (
                                <RulesForm profile={draft} sourceFolders={sourceFolders[draft.id] ?? []}
                                           central={central} folders={folders} creds={creds} roles={roles} onChange={patch}/>
                            )}
                            {tab === 'preview' && (
                                <PreviewPanel profile={draft} central={central} dirty={dirty} save={save}
                                              onFolders={f => setSourceFolders(m => ({...m, [draft.id]: f}))}
                                              onGotoRules={() => setTab('rules')}
                                              onRan={() => loadProfiles(draft.id)}/>
                            )}
                        </div>
                    </>)}
                </div>
            </div>

            <Dialog open={creating} onOpenChange={(_, d) => setCreating(d.open)}>
                <DialogSurface style={{maxWidth: 480}}>
                    <DialogBody>
                        <DialogTitle>Neues Sync-Profil</DialogTitle>
                        <DialogContent style={{display: 'flex', flexDirection: 'column', gap: 12}}>
                            <Field label="Name" required>
                                <Input value={newName} autoFocus placeholder="z. B. vCenter Produktion"
                                       onChange={(_, d) => setNewName(d.value)}/>
                            </Field>
                            <Field label="Quelle">
                                <Dropdown value={typeLabel(newType)} selectedOptions={[newType]}
                                          onOptionSelect={(_, d) => setNewType(d.optionValue ?? 'vmware')}>
                                    {types.map(t => <Option key={t.id} value={t.id}>{t.label}</Option>)}
                                </Dropdown>
                            </Field>
                        </DialogContent>
                        <DialogActions>
                            <Button onClick={() => setCreating(false)}>Abbrechen</Button>
                            <Button appearance="primary" disabled={!newName.trim()} onClick={create}>Anlegen</Button>
                        </DialogActions>
                    </DialogBody>
                </DialogSurface>
            </Dialog>

            <ConfirmDialog open={deleting} title="Profil löschen?" confirmLabel="Löschen" danger
                           onConfirm={async () => {
                               if (!draft) return
                               await App.DeleteProfile(draft.id)
                               setDirty(false)
                               setSelId('')
                               await loadProfiles('')
                           }}
                           onClose={() => setDeleting(false)}>
                „{draft?.name}“ wird gelöscht, inklusive gespeicherter Passwörter. Hosts {central ? 'in der Zentrale' : 'in Termix'} bleiben unverändert.
            </ConfirmDialog>
        </Page>
    )
}
