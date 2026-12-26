import {ReactNode, useCallback, useEffect, useMemo, useState} from 'react'
import {
    Badge, Button, Caption1, Checkbox, Combobox, Dialog, DialogActions, DialogBody, DialogContent, DialogSurface,
    DialogTitle, Dropdown, Field, Input, MessageBar, MessageBarBody, Option, Radio, RadioGroup, Spinner, Switch, Tab,
    Textarea,    Table, TableBody, TableCell, TableHeader, TableHeaderCell, TableRow, TabList, Text, tokens,
} from '@fluentui/react-components'
import {
    Add20Regular, ArrowClockwise20Regular, ArrowDownload20Regular, Checkmark20Regular, Delete20Regular, Edit20Regular,
    Key20Regular,
    SignOut20Regular,
} from '@fluentui/react-icons'
import {App, errMsg, formatDate} from '../api'
import {Page, Section} from '../components/layout'
import {ConfirmDialog} from '../components/dialogs'
import ImportTermixTab from './ImportTermixTab'
import CentralUpdateTab from './CentralUpdateTab'
import {useNotify} from '../components/notify'
import {folderCovers, GrantEditor, GrantTarget, targetLabel} from '../components/CentralGrantsDialog'
import {
    AUTH_LABEL, call, centralChanged, CAudit, CCredential, CCredentials, CDevice, CGrant, CGroup, CMe, CPolicy, CSettings, CTargets, CUser, PERM_LABEL, useCentralVersion} from '../lib/central'

type Tab = 'users' | 'groups' | 'grants' | 'team' | 'devices' | 'import' | 'settings' | 'policy' | 'backup' | 'audit' | 'server' | 'update'

interface Data {
    me: CMe | null
    users: CUser[]
    groups: CGroup[]
    grants: CGrant[]
    targets: CTargets
    settings: CSettings | null
}

const EMPTY: Data = {me: null, users: [], groups: [], grants: [], targets: {folders: [], hosts: []}, settings: null}

/** Readable start password (no 0/O, 1/l/I). */
function randomPassword(): string {
    const a = 'abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'
    let out = ''
    let n = 0
    while (n < 16) {
        const b = new Uint8Array(32)
        crypto.getRandomValues(b)
        for (const x of b) {
            if (n >= 16) break
            if (x >= 4 * a.length) continue // rejection sampling: no bias
            out += (n > 0 && n % 4 === 0 ? '-' : '') + a[x % a.length]
            n++
        }
    }
    return out
}

const red = {color: tokens.colorPaletteRedForeground1}

/** „Zentrale verwalten“: users, groups, AD links, grants, devices, tier scheme and export file. */
export default function AdminPage(p: {onLogin: () => void}) {
    const notify = useNotify()
    const [tab, setTab] = useState<Tab>(() => {
        try {
            const w = localStorage.getItem('termix-explorer.admin.tab')
            localStorage.removeItem('termix-explorer.admin.tab')
            if (w === 'grants') return 'grants'
        } catch { /* ignore */ }
        return 'users'
    })
    const [d, setD] = useState<Data>(EMPTY)
    const [loading, setLoading] = useState(true)
    const [error, setError] = useState('')

    const [rev, setRev] = useState(0)
    const version = useCentralVersion(true, rev)

    const load = useCallback(async () => {
        setRev(r => r + 1)
        setLoading(true)
        setError('')
        try {
            const [me, users, groups, grants, targets, settings] = await Promise.all([
                call<CMe>('GET', 'me'), call<CUser[]>('GET', 'users'), call<CGroup[]>('GET', 'groups'),
                call<CGrant[]>('GET', 'grants'), call<CTargets>('GET', 'admin/targets'), call<CSettings>('GET', 'admin/settings'),
            ])
            setD({me, users: users ?? [], groups: groups ?? [], grants: grants ?? [], targets: targets ?? EMPTY.targets, settings})
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setLoading(false)
        }
    }, [])
    useEffect(() => {
        load()
    }, [load])

    /** Runs a change, reports errors and reloads everything. */
    const run = useCallback(async (what: string, f: () => Promise<unknown>, ok?: string) => {
        try {
            await f()
            if (ok) notify('success', ok)
            centralChanged()
            return true
        } catch (e) {
            notify('error', what, errMsg(e))
            return false
        } finally {
            load()
        }
    }, [load, notify])

    return (
        <Page title={version ? `Zentrale verwalten · ${version.text}` : 'Zentrale verwalten'}
              subtitle="Gilt für alle Benutzer der Zentrale – nur für Admins der Zentrale: Benutzer, Gruppen, AD-Gruppen und Freigaben. Die Zentrale prüft jede Änderung selbst."
              scroll
              actions={<Button icon={loading ? <Spinner size="tiny"/> : <ArrowClockwise20Regular/>} onClick={load}
                               disabled={loading}>Neu laden</Button>}>
            {version?.hint && <MessageBar intent="warning"><MessageBarBody>{version.hint}</MessageBarBody></MessageBar>}
            <TabList selectedValue={tab} onTabSelect={(_, x) => setTab(x.value as Tab)} style={{flexWrap: 'wrap'}}>
                <Tab value="users">Benutzer ({d.users.length})</Tab>
                <Tab value="groups">Gruppen ({d.groups.length})</Tab>
                <Tab value="grants">Freigaben ({d.grants.length})</Tab>
                <Tab value="team">Team-Zugänge</Tab>
                {d.settings?.deviceLogin && <Tab value="devices">Geräte</Tab>}
                <Tab value="import">Aus Termix übernehmen</Tab>
                <Tab value="settings">Tier-Konten &amp; Export</Tab>
                <Tab value="audit">Protokoll</Tab>
                {d.me?.admin && <Tab value="policy">Vorgaben</Tab>}
                {d.me?.admin && <Tab value="backup">Sicherung</Tab>}
                <Tab value="server">Server</Tab>
                {d.me?.admin && <Tab value="update">Aktualisieren</Tab>}
            </TabList>
            {error && (
                <MessageBar intent="error"><MessageBarBody>
                    {error} – Verwalten geht nur mit Verbindung zur Zentrale und als Mitglied einer Admin-Gruppe.
                </MessageBarBody></MessageBar>
            )}
            {!error && loading && !d.me && <Spinner label="Zentrale wird gelesen …"/>}
            {d.me && <>
                {tab === 'users' && <UsersTab d={d} run={run}/>}
                {tab === 'groups' && <GroupsTab d={d} run={run}/>}
                {tab === 'grants' && <GrantsTab d={d} run={run} reload={load}/>}
                {tab === 'team' && <TeamTab d={d} run={run}/>}
                {tab === 'devices' && <DevicesTab run={run}/>}
                {tab === 'policy' && d.me.admin && <PolicyTab policy={d.me.policy} run={run}/>}
                {tab === 'backup' && d.me.admin && <BackupTab reload={() => {
                    setD(EMPTY)
                    centralChanged()
                    void load()
                }}/>}
                {tab === 'import' && <ImportTermixTab groups={d.groups} reload={load}/>}
                {tab === 'settings' && <SettingsTab d={d}/>}
                {tab === 'audit' && <AuditTab/>}
                {tab === 'server' && <ServerTab d={d}/>}
                {tab === 'update' && d.me.admin && <CentralUpdateTab onLogin={p.onLogin} onDone={load} onVersion={() => setRev(r => r + 1)}/>}
            </>}
        </Page>
    )
}

type Run = (what: string, f: () => Promise<unknown>, ok?: string) => Promise<boolean>

function Actions(p: { children: ReactNode }) {
    return <div style={{display: 'flex', gap: 4, justifyContent: 'flex-end'}}>{p.children}</div>
}

/** Small dialog frame with Abbrechen / confirm. */
function FormDialog(p: {
    open: boolean; title: string; confirm: string; disabled?: boolean; children: ReactNode
    onConfirm: () => Promise<boolean | void>; onClose: () => void
}) {
    const [busy, setBusy] = useState(false)
    const go = async () => {
        setBusy(true)
        try {
            if ((await p.onConfirm()) !== false) p.onClose()
        } finally {
            setBusy(false)
        }
    }
    return (
        <Dialog open={p.open} onOpenChange={(_, x) => !x.open && !busy && p.onClose()}>
            <DialogSurface style={{maxWidth: 560}}>
                <DialogBody>
                    <DialogTitle>{p.title}</DialogTitle>
                    <DialogContent style={{display: 'flex', flexDirection: 'column', gap: 12}}>{p.children}</DialogContent>
                    <DialogActions>
                        <Button appearance="secondary" onClick={p.onClose} disabled={busy}>Abbrechen</Button>
                        <Button appearance="primary" onClick={go} disabled={busy || p.disabled}
                                icon={busy ? <Spinner size="tiny"/> : undefined}>{p.confirm}</Button>
                    </DialogActions>
                </DialogBody>
            </DialogSurface>
        </Dialog>
    )
}

function PasswordField(p: { value: string; onChange: (v: string) => void; label: string; hint?: string; required?: boolean }) {
    return (
        <Field label={p.label} required={p.required}
               hint={p.hint ?? 'Mindestens 10 Zeichen. Gib es dem Kollegen persönlich weiter; er kann es danach selbst ändern.'}
               validationState={p.value && p.value.length < 10 ? 'error' : 'none'}
               validationMessage={p.value && p.value.length < 10 ? 'Zu kurz (mindestens 10 Zeichen)' : undefined}>
            <div style={{display: 'flex', gap: 8}}>
                <Input value={p.value} onChange={(_, x) => p.onChange(x.value)} style={{flexGrow: 1}}
                       autoComplete="new-password" spellCheck={false}/>
                <Button onClick={() => p.onChange(randomPassword())}>Erzeugen</Button>
            </div>
        </Field>
    )
}

/**
 * Heading for a list of checkboxes. Never use Field for that: it hands the same id to
 * every checkbox inside, and a click on any label then ticks the first one.
 */
function Choices(p: { label: string; hint?: string; children: ReactNode }) {
    return (
        <div role="group" aria-label={p.label}>
            <Text block>{p.label}</Text>
            {p.children}
            {p.hint && <Caption1 block style={{color: tokens.colorNeutralForeground3}}>{p.hint}</Caption1>}
        </div>
    )
}

function GroupChecks(p: { groups: CGroup[]; value: Set<number>; onChange: (v: Set<number>) => void }) {
    if (!p.groups.length) return <Caption1>Es gibt noch keine Gruppen.</Caption1>
    return (
        <div style={{display: 'flex', flexDirection: 'column', maxHeight: 220, overflowY: 'auto'}}>
            {p.groups.map(g => (
                <Checkbox key={g.id} checked={g.builtin || p.value.has(g.id)} disabled={g.builtin}
                          label={<>{g.name}{g.builtin && ' (automatisch – alle Benutzer)'}{g.admin && <Badge size="small" appearance="tint" color="important" style={{marginLeft: 6}}>Admin der Zentrale</Badge>}</>}
                          onChange={(_, x) => {
                              const n = new Set(p.value)
                              if (x.checked) n.add(g.id)
                              else n.delete(g.id)
                              p.onChange(n)
                          }}/>
            ))}
        </div>
    )
}

/** Adds and removes memberships so that user uid is in exactly the groups `want`. */
async function syncMemberships(groups: CGroup[], uid: number, want: Set<number>) {
    for (const g of groups) {
        if (g.builtin) continue
        const has = g.members.includes(uid)
        if (want.has(g.id) && !has) await call('POST', `groups/${g.id}/members`, {userId: uid})
        if (!want.has(g.id) && has) await call('DELETE', `groups/${g.id}/members/${uid}`)
    }
}

// ── Benutzer ──────────────────────────────────────────────

function UsersTab(p: { d: Data; run: Run }) {
    const {users, groups, settings, me} = p.d
    const pwMode = settings?.auth === 'passwort'
    const [edit, setEdit] = useState<CUser | 'new' | null>(null)
    const [pw, setPw] = useState<CUser | null>(null)
    const [del, setDel] = useState<CUser | null>(null)
    const [end, setEnd] = useState<CUser | null>(null)
    const groupsOf = (u: CUser) => groups.filter(g => g.members.includes(u.id))
    return (
        <Section title="Benutzer"
                 description={pwMode
                     ? 'Kollegen melden sich mit Konto und Passwort der Zentrale an. Konto ohne Domäne eintragen (z. B. mustermann bzw. T0-mustermann).'
                     : settings?.auth === 'ldap'
                         ? 'Kollegen melden sich mit ihrem Windows-Konto (AD) an und werden dabei automatisch angelegt. Hier trägst du nur Konten ein, die du einzeln in Gruppen nehmen willst.'
                         : 'Konto ohne Domäne eintragen.'}>
            <div><Button appearance="primary" icon={<Add20Regular/>} onClick={() => setEdit('new')}>Benutzer anlegen</Button></div>
            <Table size="small">
                <TableHeader><TableRow>
                    <TableHeaderCell>Konto</TableHeaderCell>
                    <TableHeaderCell>Name</TableHeaderCell>
                    <TableHeaderCell>Gruppen</TableHeaderCell>
                    <TableHeaderCell>Anmeldung</TableHeaderCell>
                    <TableHeaderCell style={{width: 165}}/>
                </TableRow></TableHeader>
                <TableBody>
                    {users.map(u => (
                        <TableRow key={u.id}>
                            <TableCell><b>{u.account}</b>{me?.account.toLowerCase() === u.account.toLowerCase() && <Caption1> (du)</Caption1>}</TableCell>
                            <TableCell>{u.display}</TableCell>
                            <TableCell>
                                <div style={{display: 'flex', gap: 4, flexWrap: 'wrap'}}>
                                    {groupsOf(u).map(g => <Badge key={g.id} appearance="tint" color={g.admin ? 'important' : 'brand'}>{g.name}</Badge>)}
                                </div>
                            </TableCell>
                            <TableCell>
                                {u.source === 'ad' ? 'AD (automatisch angelegt)' : pwMode ? (u.hasPassword ? 'Passwort gesetzt' :
                                    <span style={red}>Noch kein Passwort</span>) : u.source === 'lokal' ? 'lokal' : u.source}
                            </TableCell>
                            <TableCell>
                                <Actions>
                                    <Button size="small" appearance="subtle" icon={<Edit20Regular/>} title="Bearbeiten" onClick={() => setEdit(u)}/>
                                    {pwMode && <Button size="small" appearance="subtle" icon={<Key20Regular/>} title="Passwort setzen" onClick={() => setPw(u)}/>}
                                    <Button size="small" appearance="subtle" icon={<SignOut20Regular/>} title="Anmeldungen beenden" onClick={() => setEnd(u)}/>
                                    <Button size="small" appearance="subtle" icon={<Delete20Regular/>} title="Löschen" onClick={() => setDel(u)}/>
                                </Actions>
                            </TableCell>
                        </TableRow>
                    ))}
                </TableBody>
            </Table>
            {users.length === 0 && <Caption1>Noch keine Benutzer.</Caption1>}
            <UserDialog user={edit} groups={groups} pwMode={pwMode} run={p.run} onClose={() => setEdit(null)}/>
            <PasswordDialog user={pw} run={p.run} onClose={() => setPw(null)}/>
            <ConfirmDialog open={!!end} title="Anmeldungen beenden?" confirmLabel="Anmeldungen beenden"
                           onConfirm={async () => {
                               if (end) await p.run('Anmeldungen nicht beendet', () => call('DELETE', `users/${end.id}/sessions`), `Anmeldungen von „${end.account}“ beendet`)
                           }} onClose={() => setEnd(null)}>
                „{end?.account}“ wird auf allen PCs abgemeldet, auch mit „Angemeldet bleiben“, und braucht für die nächste Anmeldung wieder das Passwort. Konto, Passwort und Gruppen bleiben.
            </ConfirmDialog>
            <ConfirmDialog open={!!del} title="Benutzer löschen?" confirmLabel="Endgültig löschen" danger
                           onConfirm={async () => {
                               if (del) await p.run('Benutzer nicht gelöscht', () => call('DELETE', `users/${del.id}`), `Benutzer „${del.account}“ gelöscht`)
                           }} onClose={() => setDel(null)}>
                „{del?.account}“ wird gelöscht und aus allen Gruppen genommen; seine Anmeldungen enden sofort.
                {del && me?.account.toLowerCase() === del.account.toLowerCase() && <><br/><b style={red}>Das bist du selbst – danach kannst du nicht weiter verwalten.</b></>}
            </ConfirmDialog>
        </Section>
    )
}

function UserDialog(p: { user: CUser | 'new' | null; groups: CGroup[]; pwMode: boolean; run: Run; onClose: () => void }) {
    const isNew = p.user === 'new'
    const [account, setAccount] = useState('')
    const [display, setDisplay] = useState('')
    const [password, setPassword] = useState('')
    const [member, setMember] = useState<Set<number>>(new Set())
    useEffect(() => {
        if (!p.user) return
        const u = p.user === 'new' ? null : p.user
        setAccount(u?.account ?? '')
        setDisplay(u?.display ?? '')
        setPassword(p.user === 'new' && p.pwMode ? randomPassword() : '')
        setMember(new Set(u ? p.groups.filter(g => g.members.includes(u.id)).map(g => g.id) : []))
    }, [p.user, p.groups, p.pwMode])
    const bad = /[\\@\s]/.test(account.trim())
    const save = () => p.run(isNew ? 'Benutzer nicht angelegt' : 'Benutzer nicht gespeichert', async () => {
        const body = {account: account.trim(), display: display.trim()}
        const u = isNew
            ? await call<CUser>('POST', 'users', body)
            : await call<CUser>('PUT', `users/${(p.user as CUser).id}`, body)
        await syncMemberships(p.groups, u.id, member)
        if (isNew && password) await call('PUT', `users/${u.id}/password`, {password})
    }, isNew ? `Benutzer „${account.trim()}“ angelegt` : 'Benutzer gespeichert')
    return (
        <FormDialog open={!!p.user} title={isNew ? 'Benutzer anlegen' : 'Benutzer bearbeiten'} confirm={isNew ? 'Anlegen' : 'Speichern'}
                    disabled={!account.trim() || bad || (isNew && p.pwMode && password.length > 0 && password.length < 10)}
                    onConfirm={save} onClose={p.onClose}>
            <Field label="Konto" required hint="Ohne Domäne, z. B. mustermann oder T0-mustermann. Umbenennen beendet laufende Anmeldungen."
                   validationState={bad ? 'error' : 'none'} validationMessage={bad ? 'Ohne Domäne, Leerzeichen, \\ und @' : undefined}>
                <Input value={account} onChange={(_, x) => setAccount(x.value)} autoFocus/>
            </Field>
            <Field label="Anzeigename">
                <Input value={display} onChange={(_, x) => setDisplay(x.value)} placeholder="z. B. Max Mustermann"/>
            </Field>
            {isNew && p.pwMode && <PasswordField label="Startpasswort" value={password} onChange={setPassword}
                                                 hint="Leer lassen, um es später zu setzen. Mindestens 10 Zeichen. Persönlich weitergeben. Bei der ersten Anmeldung verlangt Raxoon ein eigenes Passwort."/>}
            <Choices label="Gruppen"><GroupChecks groups={p.groups} value={member} onChange={setMember}/></Choices>
        </FormDialog>
    )
}

function PasswordDialog(p: { user: CUser | null; run: Run; onClose: () => void }) {
    const [password, setPassword] = useState('')
    useEffect(() => {
        if (p.user) setPassword(randomPassword())
    }, [p.user])
    return (
        <FormDialog open={!!p.user} title={`Passwort für „${p.user?.account ?? ''}“ setzen`} confirm="Passwort setzen"
                    disabled={password.length < 10}
                    onConfirm={() => p.run('Passwort nicht gesetzt', () => call('PUT', `users/${p.user?.id}/password`, {password}), 'Passwort gesetzt')}
                    onClose={p.onClose}>
            <Text>Das neue Passwort gilt sofort; laufende Anmeldungen dieses Kontos enden.</Text>
            <PasswordField label="Neues Passwort" value={password} onChange={setPassword} required/>
        </FormDialog>
    )
}

// ── Gruppen ───────────────────────────────────────────────

function GroupsTab(p: { d: Data; run: Run }) {
    const {users, groups, grants, settings} = p.d
    const [edit, setEdit] = useState<CGroup | 'new' | null>(null)
    const [del, setDel] = useState<CGroup | null>(null)
    const name = (id: number) => users.find(u => u.id === id)?.account ?? `#${id}`
    return (
        <Section title="Gruppen"
                 description="Gruppen bekommen Freigaben an Ordnern und Servern. Mitglieder trägst du hier ein oder verknüpfst eine AD-Gruppe – dann zählen alle ihre Mitglieder automatisch dazu. „Alle Kollegen“ ist eingebaut und enthält jeden Benutzer; welche Server ein Konto davon sieht, richtet sich weiter nach seinem Tier.">
            <div><Button appearance="primary" icon={<Add20Regular/>} onClick={() => setEdit('new')}>Gruppe anlegen</Button></div>
            <Table size="small">
                <TableHeader><TableRow>
                    <TableHeaderCell>Gruppe</TableHeaderCell>
                    <TableHeaderCell>Mitglieder</TableHeaderCell>
                    <TableHeaderCell>AD-Gruppe</TableHeaderCell>
                    <TableHeaderCell>Freigaben</TableHeaderCell>
                    <TableHeaderCell style={{width: 90}}/>
                </TableRow></TableHeader>
                <TableBody>
                    {groups.map(g => (
                        <TableRow key={g.id}>
                            <TableCell>
                                <b>{g.name}</b>
                                {g.admin && <Badge size="small" appearance="tint" color="important" style={{marginLeft: 6}}>Admin der Zentrale</Badge>}
                            </TableCell>
                            <TableCell>{g.builtin ? <Caption1>automatisch – alle Benutzer</Caption1> : g.members.length ? g.members.map(name).join(', ') : <Caption1>keine eingetragen</Caption1>}</TableCell>
                            <TableCell style={{wordBreak: 'break-all'}}>{g.adGroup || <Caption1>–</Caption1>}</TableCell>
                            <TableCell>{grants.filter(x => x.groupId === g.id).length}</TableCell>
                            <TableCell>
                                <Actions>
                                    <Button size="small" appearance="subtle" icon={<Edit20Regular/>} title={g.builtin ? 'Eingebaute Gruppe – nicht änderbar' : 'Bearbeiten'} disabled={g.builtin} onClick={() => setEdit(g)}/>
                                    <Button size="small" appearance="subtle" icon={<Delete20Regular/>} title={g.builtin ? 'Eingebaute Gruppe – nicht löschbar' : 'Löschen'} disabled={g.builtin} onClick={() => setDel(g)}/>
                                </Actions>
                            </TableCell>
                        </TableRow>
                    ))}
                </TableBody>
            </Table>
            {groups.length === 0 && <Caption1>Noch keine Gruppen.</Caption1>}
            <GroupDialog group={edit} users={users} ldap={settings?.auth === 'ldap'} baseDn={settings?.ldapBaseDn ?? ''}
                         run={p.run} onClose={() => setEdit(null)}/>
            <ConfirmDialog open={!!del} title="Gruppe löschen?" confirmLabel="Endgültig löschen" danger
                           onConfirm={async () => {
                               if (del) await p.run('Gruppe nicht gelöscht', () => call('DELETE', `groups/${del.id}`), `Gruppe „${del.name}“ gelöscht`)
                           }} onClose={() => setDel(null)}>
                „{del?.name}“ wird gelöscht – mit allen {del ? grants.filter(x => x.groupId === del.id).length : 0} Freigaben der Gruppe.
                Die Benutzer bleiben erhalten. Mitglieder verlieren sofort, was sie nur über diese Gruppe sehen durften.
                {del?.admin && <><br/><b style={red}>Das ist eine Admin-Gruppe. Gibt es keine andere, kann danach niemand mehr die Zentrale verwalten.</b></>}
            </ConfirmDialog>
        </Section>
    )
}

function GroupDialog(p: { group: CGroup | 'new' | null; users: CUser[]; ldap: boolean; baseDn: string; run: Run; onClose: () => void }) {
    const isNew = p.group === 'new'
    const [name, setName] = useState('')
    const [admin, setAdmin] = useState(false)
    const [ad, setAd] = useState('')
    const [members, setMembers] = useState<Set<number>>(new Set())
    useEffect(() => {
        if (!p.group) return
        const g = p.group === 'new' ? null : p.group
        setName(g?.name ?? '')
        setAdmin(g?.admin ?? false)
        setAd(g?.adGroup ?? '')
        setMembers(new Set(g?.members ?? []))
    }, [p.group])
    const adBad = ad.trim() !== '' && !/^cn=.+,.*dc=/i.test(ad.trim())
    const save = () => p.run(isNew ? 'Gruppe nicht angelegt' : 'Gruppe nicht gespeichert', async () => {
        const body = {name: name.trim(), admin, adGroup: ad.trim()}
        const g = isNew ? await call<CGroup>('POST', 'groups', body) : await call<CGroup>('PUT', `groups/${(p.group as CGroup).id}`, body)
        const had = isNew ? [] : (p.group as CGroup).members
        for (const u of members) if (!had.includes(u)) await call('POST', `groups/${g.id}/members`, {userId: u})
        for (const u of had) if (!members.has(u)) await call('DELETE', `groups/${g.id}/members/${u}`)
    }, isNew ? `Gruppe „${name.trim()}“ angelegt` : 'Gruppe gespeichert')
    return (
        <FormDialog open={!!p.group} title={isNew ? 'Gruppe anlegen' : 'Gruppe bearbeiten'} confirm={isNew ? 'Anlegen' : 'Speichern'}
                    disabled={!name.trim() || adBad} onConfirm={save} onClose={p.onClose}>
            <Field label="Name" required><Input value={name} onChange={(_, x) => setName(x.value)} autoFocus placeholder="z. B. Server-Team"/></Field>
            <Switch checked={admin} onChange={(_, x) => setAdmin(x.checked)}
                    label="Admin-Gruppe: Mitglieder verwalten die Zentrale (Benutzer, Gruppen, Freigaben) und pflegen alle Server. Verbinden braucht eine Freigabe."/>
            <Field label="Verknüpfte AD-Gruppe (vollständiger DN)"
                   validationState={adBad ? 'error' : 'none'}
                   validationMessage={adBad ? 'Bitte den vollständigen DN eintragen, z. B. CN=Raxoon-Admins,OU=Gruppen,DC=firma,DC=local' : undefined}
                   hint={<>
                       {!p.ldap && 'Wirkt nur, wenn die Zentrale mit AD-Anmeldung läuft. '}
                       So findest du den DN: In PowerShell <code>Get-ADGroup "Gruppenname" | Select DistinguishedName</code> –
                       oder in „Active Directory-Benutzer und -Computer“: Ansicht → Erweiterte Features, Gruppe öffnen →
                       Attribut-Editor → distinguishedName.{p.baseDn && <> Die Zentrale sucht unter {p.baseDn}.</>}
                   </>}>
                <Input value={ad} onChange={(_, x) => setAd(x.value)} placeholder="CN=Raxoon-Nutzer,OU=Gruppen,DC=firma,DC=local"/>
            </Field>
            <Choices label="Mitglieder (zusätzlich zur AD-Gruppe)">
                {p.users.length === 0 ? <Caption1>Es gibt noch keine Benutzer.</Caption1> : (
                    <div style={{display: 'flex', flexDirection: 'column', maxHeight: 220, overflowY: 'auto'}}>
                        {p.users.map(u => (
                            <Checkbox key={u.id} checked={members.has(u.id)} label={u.display ? `${u.account} (${u.display})` : u.account}
                                      onChange={(_, x) => setMembers(m => {
                                          const n = new Set(m)
                                          if (x.checked) n.add(u.id)
                                          else n.delete(u.id)
                                          return n
                                      })}/>
                        ))}
                    </div>
                )}
            </Choices>
        </FormDialog>
    )
}

// ── Freigaben ─────────────────────────────────────────────

function GrantsTab(p: { d: Data; run: Run; reload: () => void }) {
    const {grants, groups, targets} = p.d
    const [target, setTarget] = useState<GrantTarget | null>(null)
    const [query, setQuery] = useState('')
    const [del, setDel] = useState<CGrant | null>(null)
    const options = useMemo(() => {
        const o: { key: string; label: string; target: GrantTarget }[] = [{key: 'f:', label: 'Alle Ordner (ganze Zentrale)', target: {kind: 'folder', path: ''}}]
        for (const f of [...targets.folders].sort((a, b) => a.path.localeCompare(b.path))) {
            o.push({key: 'f:' + f.path, label: `📁 ${f.path}`, target: {kind: 'folder', path: f.path}})
        }
        for (const h of [...targets.hosts].sort((a, b) => (a.name || a.ip).localeCompare(b.name || b.ip))) {
            o.push({key: 'h:' + h.id, label: `🖥 ${h.name || h.ip}${h.folder ? ` (${h.folder})` : ''}`, target: {kind: 'host', ids: [h.id]}})
        }
        return o
    }, [targets])
    const shown = options.filter(o => o.label.toLowerCase().includes(query.toLowerCase())).slice(0, 300)
    const groupName = (id: number) => groups.find(g => g.id === id)?.name ?? `Gruppe ${id}`
    const where = (g: CGrant) => g.hostId !== undefined ? targetLabel({kind: 'host', ids: [g.hostId]}, targets) : targetLabel({kind: 'folder', path: g.folder ?? ''}, targets)
    const hostsBelow = (g: CGrant) => g.folder !== undefined ? targets.hosts.filter(h => folderCovers(g.folder as string, h.folder)).length : 1
    return (<>
        <Section title="Freigabe vergeben"
                 description="Ordner oder Server wählen und einer Gruppe „Verbinden“ oder „Verwalten“ geben. Schneller geht es mit Rechtsklick auf Ordner oder Server in der Hostliste → „Freigaben…“.">
            <Field label="Ordner oder Server">
                <Combobox placeholder="Suchen …" value={query} freeform
                          onChange={e => setQuery(e.target.value)}
                          onOptionSelect={(_, x) => {
                              const o = options.find(y => y.key === x.optionValue)
                              if (o) {
                                  setTarget(o.target)
                                  setQuery(o.label)
                              }
                          }}>
                    {shown.map(o => <Option key={o.key} value={o.key} text={o.label}>{o.label}</Option>)}
                </Combobox>
            </Field>
            {target && <GrantEditor key={JSON.stringify(target)} target={target} onChanged={p.reload}/>}
        </Section>
        <Section title="Alle Freigaben">
            <Table size="small">
                <TableHeader><TableRow>
                    <TableHeaderCell>Gruppe</TableHeaderCell>
                    <TableHeaderCell>Ordner / Server</TableHeaderCell>
                    <TableHeaderCell>Recht</TableHeaderCell>
                    <TableHeaderCell>Server</TableHeaderCell>
                    <TableHeaderCell style={{width: 50}}/>
                </TableRow></TableHeader>
                <TableBody>
                    {[...grants].sort((a, b) => groupName(a.groupId).localeCompare(groupName(b.groupId))).map(g => (
                        <TableRow key={g.id}>
                            <TableCell>{groupName(g.groupId)}</TableCell>
                            <TableCell>{where(g)}</TableCell>
                            <TableCell>{PERM_LABEL[g.perm]}</TableCell>
                            <TableCell>{hostsBelow(g)}</TableCell>
                            <TableCell><Actions>
                                <Button size="small" appearance="subtle" icon={<Delete20Regular/>} title="Freigabe entfernen" onClick={() => setDel(g)}/>
                            </Actions></TableCell>
                        </TableRow>
                    ))}
                </TableBody>
            </Table>
            {grants.length === 0 && <Caption1>Noch keine Freigaben – ohne Freigabe sehen Kollegen keine Server.</Caption1>}
        </Section>
        <ConfirmDialog open={!!del} title="Freigabe entfernen?" confirmLabel="Entfernen" danger
                       onConfirm={async () => {
                           if (del) await p.run('Freigabe nicht entfernt', () => call('DELETE', `grants/${del.id}`), 'Freigabe entfernt')
                       }} onClose={() => setDel(null)}>
            „{del ? groupName(del.groupId) : ''}“ verliert „{del ? PERM_LABEL[del.perm] : ''}“ an {del ? where(del) : ''}.
        </ConfirmDialog>
    </>)
}

// ── Team-Zugänge ──────────────────────────────────────────

const KIND_LABEL: Record<string, string> = {password: 'Passwort', key: 'SSH-Schlüssel'}

/** Shared passwords and SSH keys. What is stored is never shown again, only replaced. */
function TeamTab(p: { d: Data; run: Run }) {
    const {groups, targets, settings} = p.d
    const [data, setData] = useState<CCredentials | null>(null)
    const [error, setError] = useState('')
    const [edit, setEdit] = useState<CCredential | 'new' | null>(null)
    const [del, setDel] = useState<CCredential | null>(null)
    const load = useCallback(async () => {
        try {
            setData(await call<CCredentials>('GET', 'credentials'))
            setError('')
        } catch (e) {
            setError(errMsg(e))
        }
    }, [])
    useEffect(() => {
        void load()
    }, [load, p.d]) // also after „Neu laden“
    const run: Run = async (what, f, ok) => {
        const done = await p.run(what, f, ok)
        await load()
        return done
    }
    const on = data?.status.state === 'an'
    const list = data?.credentials ?? []
    const hostNames = (c: CCredential) => (c.hosts ?? []).map(id => targets.hosts.find(h => h.id === id)?.name ?? `#${id}`)
    return (
        <Section title="Team-Zugänge"
                 description="Gemeinsame Passwörter und SSH-Schlüssel, z. B. für Switche. Berechtigte Kollegen verbinden sich damit, ohne das Passwort zu kennen. Einem Server ordnest du den Zugang beim Bearbeiten des Servers zu. Jede Verwendung steht im Protokoll.">
            {error && <MessageBar intent="error" layout="multiline"><MessageBarBody>{error} – Team-Zugänge gibt es ab Zentrale 3.3.</MessageBarBody></MessageBar>}
            {!data && !error && <Spinner size="tiny" label="Wird gelesen …"/>}
            {data && !on && <MessageBar intent="warning" layout="multiline"><MessageBarBody>
                {data.status.message} Wie das geht, steht in der Anleitung „Zentrale einrichten“.
            </MessageBarBody></MessageBar>}
            {data && <>
                <div><Button appearance="primary" icon={<Add20Regular/>} disabled={!on} onClick={() => setEdit('new')}>Team-Zugang anlegen</Button></div>
                {list.length > 0 && <div style={{overflowX: 'auto'}}><Table size="small" style={{minWidth: 640}}>
                    <TableHeader><TableRow>
                        <TableHeaderCell>Name</TableHeaderCell>
                        <TableHeaderCell>Art</TableHeaderCell>
                        <TableHeaderCell>Benutzer</TableHeaderCell>
                        <TableHeaderCell style={{width: 70}}>Tier</TableHeaderCell>
                        <TableHeaderCell>Berechtigte Gruppen</TableHeaderCell>
                        <TableHeaderCell>Server</TableHeaderCell>
                        <TableHeaderCell style={{width: 90}}/>
                    </TableRow></TableHeader>
                    <TableBody>
                        {list.map(c => (
                            <TableRow key={c.id}>
                                <TableCell><b>{c.name}</b></TableCell>
                                <TableCell style={{wordBreak: 'break-all'}}>{KIND_LABEL[c.kind]}{c.keyType && <Caption1 block>{c.keyType} · {c.fingerprint}</Caption1>}</TableCell>
                                <TableCell style={{wordBreak: 'break-all'}}>{c.username || <Caption1>wie am Server</Caption1>}</TableCell>
                                <TableCell>{c.tier == null ? '–' : `Tier ${c.tier}`}</TableCell>
                                <TableCell>
                                    <div style={{display: 'flex', gap: 4, flexWrap: 'wrap'}}>
                                        {groups.filter(g => c.groups?.includes(g.id)).map(g => <Badge key={g.id} appearance="tint">{g.name}</Badge>)}
                                        {!c.groups?.length && <span style={red}>Niemand – bitte Gruppe wählen</span>}
                                    </div>
                                </TableCell>
                                <TableCell title={hostNames(c).join(', ')}>{hostNames(c).length > 3 ? `${hostNames(c).slice(0, 3).join(', ')} und ${hostNames(c).length - 3} weitere`
                                    : hostNames(c).join(', ') || <Caption1>noch keinem zugeordnet</Caption1>}</TableCell>
                                <TableCell>
                                    <Actions>
                                        <Button size="small" appearance="subtle" icon={<Edit20Regular/>} title="Bearbeiten oder ersetzen" disabled={!on} onClick={() => setEdit(c)}/>
                                        <Button size="small" appearance="subtle" icon={<Delete20Regular/>} title="Löschen" onClick={() => setDel(c)}/>
                                    </Actions>
                                </TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table></div>}
                {!list.length && <Caption1>Noch keine Team-Zugänge.</Caption1>}
            </>}
            {edit && <TeamDialog cred={edit === 'new' ? null : edit} groups={groups} settings={settings} run={run} onClose={() => setEdit(null)}/>}
            <ConfirmDialog open={!!del} title="Team-Zugang löschen?" confirmLabel="Endgültig löschen" danger
                           onConfirm={async () => {
                               if (del) await run('Team-Zugang nicht gelöscht', () => call('DELETE', `credentials/${del.id}`), `Team-Zugang „${del.name}“ gelöscht`)
                           }} onClose={() => setDel(null)}>
                „{del?.name}“ wird gelöscht. {del?.hosts?.length ? `${del.hosts.length === 1 ? 'Ein Server verliert' : `${del.hosts.length} Server verlieren`} damit den Team-Zugang: ${hostNames(del).slice(0, 10).join(', ')}${del.hosts.length > 10 ? ' …' : ''}. Dort gilt dann wieder die eigene Anmeldung.` : 'Er ist keinem Server zugeordnet.'}
                {' '}Am Gerät selbst ändert sich nichts: Das Passwort bzw. der Schlüssel gilt dort weiter.
            </ConfirmDialog>
        </Section>
    )
}

/** Mounted only while open, so nothing typed outlives the dialog. */
function TeamDialog(p: { cred: CCredential | null; groups: CGroup[]; settings: CSettings | null; run: Run; onClose: () => void }) {
    const c = p.cred
    const [name, setName] = useState(c?.name ?? '')
    const [kind, setKind] = useState<string>(c?.kind ?? 'password')
    const [username, setUsername] = useState(c?.username ?? '')
    const [secret, setSecret] = useState('')
    const [passphrase, setPassphrase] = useState('')
    const [member, setMember] = useState<Set<number>>(new Set(c?.groups ?? []))
    const [tier, setTier] = useState(c?.tier ?? p.settings?.defaultTier ?? 3)
    const tiers = [...p.settings?.tiers ?? []].sort((a, b) => a.tier - b.tier)
    // Who may use it: the accounts whose tier may connect to the chosen one.
    const accounts = tiers.filter(t => t.sees?.includes(tier)).map(t => t.pattern.replace('{name}', 'name'))
    const keep = !!c && c.kind === kind // empty = what is stored stays
    const secretHint = keep ? 'Gespeichert. Der Inhalt wird nie angezeigt. Leer lassen = bleibt, ausfüllen = ersetzen.' : undefined
    const save = () => p.run(c ? 'Team-Zugang nicht gespeichert' : 'Team-Zugang nicht angelegt',
        () => call(c ? 'PUT' : 'POST', c ? `credentials/${c.id}` : 'credentials',
            {name: name.trim(), kind, username: username.trim(), secret, passphrase: kind === 'key' ? passphrase : '', groups: [...member], tier}),
        c ? 'Team-Zugang gespeichert' : `Team-Zugang „${name.trim()}“ angelegt`)
    return (
        <FormDialog open title={c ? 'Team-Zugang bearbeiten' : 'Team-Zugang anlegen'} confirm={c ? 'Speichern' : 'Anlegen'}
                    disabled={!name.trim() || !keep && !secret.trim() || kind === 'key' && !!passphrase && !secret.trim()} onConfirm={save} onClose={p.onClose}>
            <Field label="Name" required>
                <Input value={name} onChange={(_, x) => setName(x.value)} autoFocus placeholder="z. B. Switche Rathaus"/>
            </Field>
            <Field label="Art">
                <RadioGroup layout="horizontal" value={kind} onChange={(_, x) => {
                    setKind(x.value)
                    setSecret('')
                    setPassphrase('')
                }}>
                    <Radio value="password" label="Passwort"/>
                    <Radio value="key" label="SSH-Schlüssel"/>
                </RadioGroup>
            </Field>
            <Field label="Benutzername am Gerät" hint="Leer lassen = Benutzer, der am Server eingetragen ist. Für Remote Desktop auch DOMÄNE\benutzer.">
                <Input value={username} onChange={(_, x) => setUsername(x.value)} autoComplete="off" spellCheck={false}/>
            </Field>
            {kind === 'password' ? <Field label={keep ? 'Neues Passwort' : 'Passwort'} required={!keep} hint={secretHint}>
                <Input type="password" value={secret} onChange={(_, x) => setSecret(x.value)} autoComplete="new-password"/>
            </Field> : <>
                <Field label={keep ? 'Neuer privater SSH-Schlüssel' : 'Privater SSH-Schlüssel'} required={!keep}
                       hint={secretHint ?? 'Inhalt der Schlüsseldatei einfügen (OpenSSH oder PEM). Bitte einen eigenen Schlüssel für das Team, nie einen persönlichen.'}>
                    <Textarea value={secret} onChange={(_, x) => setSecret(x.value)} rows={5} spellCheck={false}
                              placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" style={{fontFamily: tokens.fontFamilyMonospace}}/>
                </Field>
                <Field label="Passphrase des Schlüssels" hint="Nur, wenn der Schlüssel eine hat.">
                    <Input type="password" value={passphrase} onChange={(_, x) => setPassphrase(x.value)} autoComplete="new-password"/>
                </Field>
            </>}
            <Field label="Tier (Schutzstufe)" hint={`${accounts.length ? `Nur Konten wie ${accounts.join(', ')} können ihn benutzen` : 'Kein Konto kann ihn benutzen'}, egal an welchem Server er hängt. Wähle den Tier der Geräte, für die er gilt.`}>
                <Dropdown value={`Tier ${tier}`} selectedOptions={[String(tier)]} onOptionSelect={(_, x) => setTier(Number(x.optionValue))}>
                    {tiers.map(t => <Option key={t.tier} value={String(t.tier)}>{`Tier ${t.tier}`}</Option>)}
                </Dropdown>
            </Field>
            <Choices label="Diese Gruppen dürfen den Zugang benutzen"
                   hint="Zusätzlich brauchen sie am Server die Freigabe „Verbinden“ und ein Konto, das zum Tier passt. Auch Admins der Zentrale brauchen dafür eine dieser Gruppen.">
                <div style={{display: 'flex', flexDirection: 'column', maxHeight: 220, overflowY: 'auto'}}>
                    {p.groups.map(g => <Checkbox key={g.id} label={g.name} checked={member.has(g.id)} onChange={(_, x) => {
                        const n = new Set(member)
                        if (x.checked) n.add(g.id)
                        else n.delete(g.id)
                        setMember(n)
                    }}/>)}
                </div>
            </Choices>
            {!member.size && <MessageBar intent="info"><MessageBarBody>Ohne Gruppe kann sich niemand damit verbinden.</MessageBarBody></MessageBar>}
        </FormDialog>
    )
}

// ── Geräte ────────────────────────────────────────────────

function DevicesTab(p: { run: Run }) {
    const [devices, setDevices] = useState<CDevice[] | null>(null)
    const [error, setError] = useState('')
    const [del, setDel] = useState<CDevice | null>(null)
    const load = useCallback(() => {
        call<CDevice[]>('GET', 'devices').then(x => setDevices(x ?? [])).catch(e => setError(errMsg(e)))
    }, [])
    useEffect(load, [load])
    const act = async (what: string, f: () => Promise<unknown>, ok: string) => {
        await p.run(what, f, ok)
        load()
    }
    return (
        <Section title="Geräte"
                 description="Nur bei Anmeldung über den Geräteschlüssel (Testbetrieb): Ein neuer PC meldet sich mit seinem Schlüssel und wartet auf Freigabe. Vergleiche den Fingerabdruck mit dem, den der Kollege in Raxoon sieht.">
            {error && <Text style={red}>{error}</Text>}
            {!devices && !error && <Spinner size="tiny"/>}
            {devices && (
                <Table size="small">
                    <TableHeader><TableRow>
                        <TableHeaderCell>Konto</TableHeaderCell>
                        <TableHeaderCell>Computer</TableHeaderCell>
                        <TableHeaderCell>Fingerabdruck</TableHeaderCell>
                        <TableHeaderCell>Zuletzt</TableHeaderCell>
                        <TableHeaderCell>Status</TableHeaderCell>
                        <TableHeaderCell style={{width: 140}}/>
                    </TableRow></TableHeader>
                    <TableBody>
                        {devices.map(x => (
                            <TableRow key={x.id}>
                                <TableCell>{x.account}</TableCell>
                                <TableCell>{x.computer}</TableCell>
                                <TableCell><code>{x.fingerprint}</code></TableCell>
                                <TableCell>{formatDate(x.lastSeen)}</TableCell>
                                <TableCell>{x.approved ? 'freigegeben' : <span style={red}>wartet</span>}</TableCell>
                                <TableCell><Actions>
                                    {!x.approved && <Button size="small" icon={<Checkmark20Regular/>}
                                                            onClick={() => act('Gerät nicht freigegeben', () => call('POST', `devices/${x.id}/approve`), 'Gerät freigegeben')}>Freigeben</Button>}
                                    <Button size="small" appearance="subtle" icon={<Delete20Regular/>} title="Entfernen" onClick={() => setDel(x)}/>
                                </Actions></TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            )}
            {devices?.length === 0 && <Caption1>Keine Geräte.</Caption1>}
            <ConfirmDialog open={!!del} title="Gerät entfernen?" confirmLabel="Entfernen" danger
                           onConfirm={async () => {
                               if (del) await act('Gerät nicht entfernt', () => call('DELETE', `devices/${del.id}`), 'Gerät entfernt')
                           }} onClose={() => setDel(null)}>
                Der PC „{del?.computer}“ von {del?.account} muss danach neu freigegeben werden.
            </ConfirmDialog>
        </Section>
    )
}

// ── Tier-Konten & Export ──────────────────────────────────

function SettingsTab(p: { d: Data }) {
    const notify = useNotify()
    const s = p.d.settings
    const [key, setKey] = useState<{ publicKey: string; fingerprint: string } | null>(null)
    const [kind, setKind] = useState<'tier' | 'group'>('tier')
    const [tier, setTier] = useState(0)
    const [group, setGroup] = useState('')
    const [days, setDays] = useState('90')
    const [busy, setBusy] = useState(false)
    useEffect(() => {
        call<{ publicKey: string; fingerprint: string }>('GET', 'export/key').then(setKey).catch(() => setKey(null))
    }, [])
    const exportFile = async () => {
        setBusy(true)
        try {
            const path = await App.CentralExport(kind === 'tier' ? tier : -1, kind === 'group' ? group : '', Number(days) || 0)
            if (path) notify('success', 'Exportdatei gespeichert', path)
        } catch (e) {
            notify('error', 'Export fehlgeschlagen', errMsg(e))
        } finally {
            setBusy(false)
        }
    }
    const daysBad = !/^\d+$/.test(days) || Number(days) < 1 || Number(days) > 365
    return (<>
        <Section title="Anmeldung und Tier-Konten"
                 description="So ordnet die Zentrale Konten den Tiers zu. Geändert wird das in der Konfigurationsdatei der Zentrale (RAXOON_CONFIG_FILE) und mit einem Neustart des Containers.">
            {s && <>
                <Table size="small" style={{maxWidth: 640}}>
                    <TableHeader><TableRow>
                        <TableHeaderCell>Tier</TableHeaderCell>
                        <TableHeaderCell>Kontomuster</TableHeaderCell>
                        <TableHeaderCell>Mit diesem Konto angemeldet sieht man</TableHeaderCell>
                    </TableRow></TableHeader>
                    <TableBody>
                        {[...s.tiers].sort((a, b) => a.tier - b.tier).map(t => (
                            <TableRow key={t.tier}>
                                <TableCell>Tier {t.tier}</TableCell>
                                <TableCell><code>{t.pattern.replace('{name}', 'Nachname')}</code></TableCell>
                                <TableCell>{t.sees?.length ? t.sees.map(x => `Tier ${x}`).join(', ') : 'nichts (nur Verbindungskonto)'}</TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
                <Caption1>
                    Server ohne Tier-Tag zählen als Tier {s.defaultTier}.
                    {s.domain && ` Erwartete Windows-Domäne: ${s.domain}.`}
                    {s.connectDomain && ` Verbindungskonten in der Domäne ${s.connectDomain}.`}
                </Caption1>
            </>}
        </Section>
        <Section title="Exportdatei für Tier 0"
                 description="Für PCs ohne Zugang zur Zentrale (z. B. Sprung-Host im Tier 0): unterschriebene Serverliste ohne Notizen und Zugangsdaten, dort nur lesbar.">
            <RadioGroup layout="horizontal" value={kind} onChange={(_, x) => setKind(x.value as 'tier' | 'group')}>
                <Radio value="tier" label="Alle Server eines Tiers"/>
                <Radio value="group" label="Freigaben einer Gruppe"/>
            </RadioGroup>
            <div style={{display: 'flex', gap: 12, alignItems: 'end', flexWrap: 'wrap'}}>
                {kind === 'tier'
                    ? <Field label="Tier"><Dropdown value={`Tier ${tier}`} selectedOptions={[String(tier)]}
                                                    onOptionSelect={(_, x) => setTier(Number(x.optionValue))}>
                        {[0, 1, 2, 3].map(t => <Option key={t} value={String(t)}>{`Tier ${t}`}</Option>)}
                    </Dropdown></Field>
                    : <Field label="Gruppe"><Dropdown placeholder="Gruppe wählen" value={group} selectedOptions={group ? [group] : []}
                                                      onOptionSelect={(_, x) => setGroup(x.optionValue ?? '')}>
                        {p.d.groups.map(g => <Option key={g.id} value={g.name}>{g.name}</Option>)}
                    </Dropdown></Field>}
                <Field label="Gültig (Tage)" validationState={daysBad ? 'error' : 'none'}>
                    <Input value={days} onChange={(_, x) => setDays(x.value)} style={{width: 90}}/>
                </Field>
                <Button appearance="primary" icon={busy ? <Spinner size="tiny"/> : <ArrowDownload20Regular/>}
                        disabled={busy || daysBad || (kind === 'group' && !group)} onClick={exportFile}>Exportdatei speichern …</Button>
            </div>
            {key && <Caption1>Den öffentlichen Schlüssel für den Ziel-PC zeigt das Register „Server“.</Caption1>}
        </Section>
    </>)
}

// ── Server (nur lesen) ────────────────────────────────────

function ServerTab(p: { d: Data }) {
    const s = p.d.settings
    const version = useCentralVersion(true)
    const [key, setKey] = useState<{ publicKey: string; fingerprint: string } | null>(null)
    const [conn, setConn] = useState<{ url: string; pin: string } | null>(null)
    useEffect(() => {
        call<{ publicKey: string; fingerprint: string }>('GET', 'export/key').then(setKey).catch(() => setKey(null))
        App.GetSettings().then(x => setConn({url: x.centralUrl, pin: x.centralPin})).catch(() => setConn(null))
    }, [])
    const Row = (r: { label: string; children: ReactNode }) => (
        <div style={{display: 'flex', gap: 12, flexWrap: 'wrap'}}>
            <Text style={{width: 220, color: tokens.colorNeutralForeground3}}>{r.label}</Text>
            <Text style={{wordBreak: 'break-all'}}>{r.children}</Text>
        </div>
    )
    return (<>
        <MessageBar intent="info"><MessageBarBody>
            Hier steht nur, wie die Zentrale eingerichtet ist (nur lesen). Geändert wird das nicht in Raxoon,
            sondern in der Konfigurationsdatei der Zentrale (RAXOON_CONFIG_FILE) bzw. im Container, danach Container neu starten.
        </MessageBarBody></MessageBar>
        <Section title="Anmeldung und Verbindung" description="Gilt für alle Benutzer der Zentrale.">
            {s ? <>
                <Row label="Anmeldeweg"><b>{AUTH_LABEL[s.auth] ?? s.auth}</b>{s.trustTest && <Badge color="danger" style={{marginLeft: 8}}>Testmodus</Badge>}</Row>
                <Row label="AD-Verbindung">{s.auth === 'ldap' ? <>ja – Suchbasis <code>{s.ldapBaseDn || '(nicht gesetzt)'}</code></> : 'nein (kein AD angebunden)'}</Row>
                {s.domain && <Row label="Erwartete Windows-Domäne">{s.domain}</Row>}
                <Row label="Geräteschlüssel zusätzlich">{s.deviceLogin ? 'erlaubt' : 'nicht erlaubt'}</Row>
            </> : <Spinner size="tiny"/>}
            {conn && <Row label="Adresse der Zentrale">{conn.url}</Row>}
            {conn?.pin && <Row label="Fingerabdruck des Zertifikats"><code>{conn.pin}</code></Row>}
            <Row label="Version der Zentrale">{version ? version.text : 'gerade nicht abrufbar'}</Row>
        </Section>
        <Section title="Exportschlüssel" description="Mit diesem Schlüssel prüfen PCs ohne Zugang zur Zentrale die Exportdateien (Einstellungen → Speicherort → „Exportdatei“).">
            {key ? <Caption1>
                <code style={{userSelect: 'all', wordBreak: 'break-all'}}>{key.publicKey}</code>
                <br/>Fingerabdruck: <code>{key.fingerprint}</code>
            </Caption1> : <Spinner size="tiny"/>}
        </Section>
    </>)
}

// ── Protokoll ─────────────────────────────────────────────

function AuditTab() {
    const [rows, setRows] = useState<CAudit[] | null>(null)
    const [error, setError] = useState('')
    const [filters, setFilters] = useState({von: '', bis: '', wer: '', aktion: '', q: ''})
    const [busy, setBusy] = useState(false)
    const [more, setMore] = useState(false)
    const query = new URLSearchParams(filters).toString()
    async function load(append = false) {
        setBusy(true)
        setError('')
        try {
            const cursor = append && rows?.length ? '&vor=' + rows[rows.length - 1].id : ''
            const page = await call<CAudit[]>('GET', 'audit?' + query + '&limit=51' + cursor)
            setMore(page.length > 50)
            setRows([...(append && rows || []), ...page.slice(0, 50)])
        } catch (e) { setError(errMsg(e)) }
        finally { setBusy(false) }
    }
    useEffect(() => { void load() }, [])
    async function save() {
        setBusy(true)
        setError('')
        try { await App.CentralAuditExport(query) }
        catch (e) { setError(errMsg(e)) }
        finally { setBusy(false) }
    }
    return (
        <Section title="Protokoll" description="Zeitraum in UTC einschließlich beider Tage. Person und Art vollständig eingeben. Die Datei enthält alle Treffer.">
            <form style={{display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'end'}}
                  onSubmit={e => { e.preventDefault(); void load() }}>
                {(['von', 'bis', 'wer', 'aktion', 'q'] as const).map(key => (
                    <Field key={key} label={({von: 'Von', bis: 'Bis', wer: 'Person', aktion: 'Art', q: 'Suche in Details'})[key]}>
                        <Input type={key === 'von' || key === 'bis' ? 'date' : 'text'}
                               min={key === 'bis' ? filters.von : undefined}
                               disabled={busy} value={filters[key]} onChange={(_, d) => {
                            setFilters({...filters, [key]: d.value})
                            setRows(null)
                            setError('')
                        }}/>
                    </Field>
                ))}
                <Button type="submit" appearance="primary" disabled={busy}>Suchen</Button>
                <Button type="button" disabled={busy || !rows?.length} onClick={save}>Als Datei speichern…</Button>
            </form>
            {rows?.length === 0 && <Text>Keine Treffer</Text>}
            {error && <Text style={red}>{error}</Text>}
            {busy && <Spinner size="tiny"/>}
            {rows && (
                <Table size="small">
                    <TableHeader><TableRow>
                        <TableHeaderCell style={{width: 150}}>Zeit (UTC)</TableHeaderCell>
                        <TableHeaderCell style={{width: 160}}>Wer</TableHeaderCell>
                        <TableHeaderCell style={{width: 170}}>Was</TableHeaderCell>
                        <TableHeaderCell>Details</TableHeaderCell>
                    </TableRow></TableHeader>
                    <TableBody>
                        {rows.map((r) => (
                            <TableRow key={r.id}>
                                <TableCell>{r.ts.replace('T', ' ').replace('Z', '')}</TableCell>
                                <TableCell>{r.actor}</TableCell>
                                <TableCell>{r.action}</TableCell>
                                <TableCell style={{wordBreak: 'break-all'}}>{r.detail}</TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            )}
            {rows && more && <Button disabled={busy} onClick={() => load(true)}>Weitere laden</Button>}
        </Section>
    )
}

function PolicyTab({policy, run}: { policy?: CPolicy, run: (what: string, f: () => Promise<unknown>, ok?: string) => Promise<boolean> }) {
    const [on, setOn] = useState(!!policy?.appLockRequired)
    const [mins, setMins] = useState(String(policy?.appLockMaxIdleMinutes ?? 0))
    const known = policy?.rememberDays !== undefined // eine ältere Zentrale kennt die Vorgabe nicht
    const [days, setDays] = useState(String(policy?.rememberDays ?? 0))
    useEffect(() => {
        setOn(!!policy?.appLockRequired)
        setMins(String(policy?.appLockMaxIdleMinutes ?? 0))
        setDays(String(policy?.rememberDays ?? 0))
    }, [policy?.appLockRequired, policy?.appLockMaxIdleMinutes, policy?.rememberDays])
    const badDays = known && (!/^\d+$/.test(days) || Number(days) > 90)
    const bad = !/^\d+$/.test(mins) || Number(mins) > 1440
    return <Section title="App-Sperre und Anmeldung"
                    description="Gilt für alle Raxoon-Programme dieser Zentrale. Die Einstellung ist am PC ausgegraut und gilt auch, wenn die Zentrale nicht erreichbar ist. Kürzere Zeiten dürfen Benutzer selbst wählen. Neue Vorgaben kommen bei der nächsten Serverliste am PC an.">
        <Switch label="App-Sperre ist Pflicht (beim Start, bei Windows-Sperre und nach Inaktivität)" checked={on}
                onChange={(_, x) => setOn(x.checked)}/>
        <Field label="Spätestens sperren nach (Minuten, 0 = keine Grenze)" style={{maxWidth: 360}}
               validationMessage={bad ? 'Zahl von 0 bis 1440' : undefined}>
            <Input value={mins} disabled={!on} onChange={(_, x) => setMins(x.value)} inputMode="numeric"/>
        </Field>
        {known && <Field label="„Angemeldet bleiben“ höchstens (Tage, 0 = nicht erlaubt)" style={{maxWidth: 360}}
                         hint="Nur auf PCs mit App-Sperre. Das Passwort wird nie gespeichert. Kürzen wirkt sofort auch auf bestehende Anmeldungen; 0 beendet alle gemerkten."
                         validationMessage={badDays ? 'Zahl von 0 bis 90' : undefined}>
            <Input value={days} onChange={(_, x) => setDays(x.value)} inputMode="numeric"/>
        </Field>}
        <div><Button appearance="primary" disabled={bad || badDays}
                     onClick={() => run('Vorgaben speichern', () => call('PUT', 'admin/policy',
                         {appLockRequired: on, appLockMaxIdleMinutes: on ? Number(mins) : 0, ...(known ? {rememberDays: Number(days)} : {})}), 'Vorgaben gespeichert')}>
            Speichern</Button></div>
    </Section>
}

function BackupTab({reload}: {reload: () => void}) {
    const notify = useNotify()
    const [busy, setBusy] = useState(false)
    async function transfer(restore: boolean) {
        setBusy(true)
        try {
            const done = await (restore ? App.CentralRestore() : App.CentralBackup())
            if (!done) return
            notify('success', restore ? 'Zentrale wiederhergestellt' : 'Sicherung gespeichert')
            if (restore) reload()
        } catch (e) {
            notify('error', restore ? 'Wiederherstellung fehlgeschlagen' : 'Sicherung fehlgeschlagen', errMsg(e))
        } finally {
            setBusy(false)
        }
    }
    return <Section title="Sicherung der Zentrale">
        <MessageBar intent="warning"><MessageBarBody>
            Die Datei ist unverschlüsselt und enthält Passwort-Hashes, aber keine Klartextpasswörter.
            Bewahren Sie sie wie einen Passwort-Tresor auf. Legen Sie sie nicht unverschlüsselt auf Freigaben ab und versenden Sie sie nicht unverschlüsselt per E-Mail.
            Zertifikat und Exportschlüssel müssen separat gesichert werden.
        </MessageBarBody></MessageBar>
        <div style={{display: 'flex', gap: 12, flexWrap: 'wrap'}}>
            <Button disabled={busy} onClick={() => transfer(false)}>Sicherung speichern…</Button>
            <Button disabled={busy} onClick={() => transfer(true)}>Aus Sicherung wiederherstellen…</Button>
            {busy && <Spinner size="tiny"/>}
        </div>
    </Section>
}
