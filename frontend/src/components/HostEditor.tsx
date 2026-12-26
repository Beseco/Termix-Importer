import {DEFAULT_PORT, folderAllowed} from '../lib/newHost'
import {useEffect, useState} from 'react'
import {
    Badge,
    Button,
    Combobox,
    Caption1,
    Divider,
    DrawerBody,
    DrawerFooter,
    DrawerHeader,
    DrawerHeaderTitle,
    Dropdown,
    Field,
    Input,
    makeStyles,
    MessageBar,
    MessageBarBody,
    Option,
    OverlayDrawer,
    Spinner,
    Subtitle2,
    Switch,
    Textarea,
    tokens,
} from '@fluentui/react-components'
import {Add20Regular, Delete20Regular, Dismiss24Regular, Globe20Regular, Open20Regular, PlugConnected20Regular} from '@fluentui/react-icons'
import {
    App, CONNECTION_LABEL, errMsg, Host, hostsource, isLoginTag, loginProfileOf, logins, profileCanSave, sameProfileName, splitTags, termix,
} from '../api'
import {FolderCombobox} from './dialogs'
import {useNotify} from './notify'
import {call, CCredential, CCredentials} from '../lib/central'

const useStyles = makeStyles({
    // Grid cells and Fluent inputs must be allowed to shrink (Dropdown has a
    // min-width of its own), otherwise port and user are cut off on the right.
    body: {
        display: 'flex', flexDirection: 'column', gap: '14px', paddingBottom: '16px', minWidth: 0,
        '& .fui-Dropdown, & .fui-Input, & .fui-Combobox': {minWidth: 0, maxWidth: '100%'},
    },
    two: {display: 'grid', gridTemplateColumns: 'minmax(0, 1fr) 110px', gap: '12px', '& > *': {minWidth: 0}},
    half: {display: 'grid', gridTemplateColumns: 'minmax(0, 1fr) minmax(0, 1fr)', gap: '12px', '& > *': {minWidth: 0}},
    pwRow: {display: 'grid', gridTemplateColumns: 'minmax(0, 1fr) auto', gap: '8px', alignItems: 'end', '& > *': {minWidth: 0}},
    meta: {display: 'flex', gap: '6px', flexWrap: 'wrap', alignItems: 'center'},
    dim: {color: tokens.colorNeutralForeground3},
    webRow: {
        display: 'grid', gridTemplateColumns: 'minmax(0, 1fr) 86px 76px minmax(0, 1fr) 32px', gap: '6px', alignItems: 'end',
        '& > *': {minWidth: 0},
    },
    webHead: {display: 'flex', alignItems: 'center', gap: '8px', justifyContent: 'space-between'},
})

const newEndpoint = (label: string): termix.WebEndpoint => termix.WebEndpoint.createFrom({
    id: (crypto as Crypto).randomUUID?.() ?? `te-${Date.now()}`, label, scheme: 'https', port: 443, path: '/',
    access: 'direct', render: 'embedded',
})

const AUTH_LABEL: Record<string, string> = {
    none: 'Keine',
    password: 'Passwort am Host (in Termix gespeichert)',
    credential: 'Termix-Anmeldung (Credential)',
    profile: 'Anmeldeprofil',
}

function authModeOf(h: Host): string {
    if (loginProfileOf(h.tags)) return 'profile'
    return h.authType === 'password' || h.authType === 'credential' || h.authType === 'key' ? h.authType : 'none'
}

export default function HostEditor(p: {
    host: Host | null
    folders: string[]
    onClose: () => void
    /** Opens a VNC server, which only exists as a tab. */
    onConnect: (h: Host) => void
    /** created: the new host when one was added ("Neuer Host"). */
    onSaved: (created?: Host) => void
    /** With the Zentrale: no passwords or Termix credentials are stored, only login profiles. */
    central?: boolean
    /** With the Zentrale, without admin rights: only here may servers be added or moved to. */
    managedFolders?: string[]
    /** What the Zentrale allows here, with the team login of the host. */
    access?: hostsource.HostAccess
    /** The list comes live from the Zentrale: only then there are team logins. */
    live?: boolean
}) {
    const s = useStyles()
    const notify = useNotify()
    const [h, setH] = useState<Host | null>(p.host)
    const [tags, setTags] = useState('')
    const [busy, setBusy] = useState(false)
    const [eps, setEps] = useState<termix.WebEndpoint[]>([])
    const [auth, setAuth] = useState<termix.AuthEdit>(termix.AuthEdit.createFrom({mode: 'none'}))
    const [creds, setCreds] = useState<termix.Credential[]>([])
    const [profiles, setProfiles] = useState<logins.Profile[]>([])
    const [authStart, setAuthStart] = useState('')
    const isNew = !!p.host && !p.host.id
    // Team login: a separate choice, it goes before the login below.
    const assigned = p.access?.credential
    const [team, setTeam] = useState(0)
    const [teams, setTeams] = useState<CCredential[]>([])
    useEffect(() => {
        setTeam(assigned?.id ?? 0)
        setTeams([])
        if (!p.host || !p.live) return
        let on = true
        // An older Zentrale does not know team logins: then the field stays away.
        call<CCredentials>('GET', 'credentials').then(r => on && setTeams(r?.status?.state === 'an' ? r.credentials ?? [] : [])).catch(() => undefined)
        return () => {
            on = false
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [p.host, p.live])

    useEffect(() => {
        setH(p.host ? termix.Host.createFrom(p.host) : null)
        setTags((p.host?.tags ?? []).filter(t => !isLoginTag(t)).join(', '))
        setEps((p.host?.webEndpoints ?? []).map(e => termix.WebEndpoint.createFrom(e)))
        if (p.host) {
            const a = termix.AuthEdit.createFrom({
                mode: authModeOf(p.host), password: '', clearPassword: false,
                credentialId: p.host.credentialId || 0, profile: loginProfileOf(p.host.tags),
            })
            setAuth(a)
            setAuthStart(p.host.id ? JSON.stringify(a) : '') // a new host always sends its login
            App.ListCredentials().then(c => setCreds(c ?? [])).catch(() => setCreds([]))
            App.GetLoginProfiles().then(l => setProfiles(l ?? [])).catch(() => setProfiles([]))
        }
    }, [p.host])

    if (!h) return null
    const set = (patch: Partial<Host>) => setH(termix.Host.createFrom({...h, ...patch}))
    // Say it before "Anlegen", not as an error afterwards. An untouched folder of an existing host stays allowed.
    const noFolder = !!p.managedFolders && isNew && !p.managedFolders.length
    const folderDenied = !!p.managedFolders && !noFolder && (isNew || h.folder !== p.host?.folder)
        && !folderAllowed(h.folder, p.managedFolders)

    /** The host itself is saved already; its team login follows. */
    const saveTeam = async (id: number) => {
        const before = isNew ? 0 : assigned?.id ?? 0
        if (!p.live || team === before && !before) return
        try {
            if (team !== before) await App.SetHostTeamLogin(id, team)
            else if (!await App.HostHasTeamLogin(id)) notify('warning', 'Team-Zugang gelöst',
                `Das Verbindungsziel hat sich geändert, und du darfst den Team-Zugang „${assigned?.name}“ nicht benutzen. Jemand mit Berechtigung muss ihn neu zuordnen.`)
        } catch (e) {
            notify('warning', 'Server gespeichert, Team-Zugang nicht', errMsg(e))
        }
    }

    const save = async () => {
        setBusy(true)
        try {
            if (isNew) {
                const created = await App.CreateHost(termix.Host.createFrom({...h, tags: splitTags(tags)}),
                    auth.mode === 'key' ? termix.AuthEdit.createFrom({...auth, mode: 'none'}) : auth)
                if (eps.length) {
                    try {
                        await App.SaveWebEndpoints(created.id, eps)
                    } catch (e) {
                        notify('warning', 'Host angelegt, Web-Oberflächen nicht gespeichert', errMsg(e))
                    }
                }
                await saveTeam(created.id)
                notify('success', 'Host angelegt', `${created.name}${created.folder ? ` in ${created.folder}` : ''}`)
                p.onSaved(created)
                p.onClose()
                return
            }
            // Untouched login (or a key stored in Termix): mode "" keeps it exactly as it is.
            const keep = JSON.stringify(auth) === authStart || auth.mode === 'key'
            const tagList = splitTags(tags)
            await App.SaveHost(termix.Host.createFrom({...h, tags: keep ? [...tagList, ...(p.host?.tags ?? []).filter(isLoginTag)] : tagList}),
                keep ? termix.AuthEdit.createFrom({...auth, mode: ''}) : auth)
            if (JSON.stringify(eps) !== JSON.stringify(p.host?.webEndpoints ?? [])) {
                await App.SaveWebEndpoints(h.id, eps)
            }
            await saveTeam(h.id)
            notify('success', 'Gespeichert', h.name)
            p.onSaved()
            p.onClose()
        } catch (e) {
            notify('error', 'Speichern fehlgeschlagen', errMsg(e))
        } finally {
            setBusy(false)
        }
    }

    const ssh = h.connectionType === 'ssh' || !h.connectionType
    const withLogin = ssh || h.connectionType === 'rdp' || h.connectionType === 'vnc'
    const usable = teams.filter(c => c.usable)
    const chosenTeam = teams.find(c => c.id === team) ?? (assigned?.id === team ? assigned : undefined)
    const showTeam = !!p.live && (!!assigned || withLogin && teams.length > 0)
    const teamName = (c: { name: string; kind: string }) => `${c.name} (${c.kind === 'key' ? 'SSH-Schlüssel' : 'Passwort'})`
    const teamKeyWrong = chosenTeam?.kind === 'key' && !ssh

    const savedProfile = loginProfileOf(p.host?.tags)
    const authLabel = savedProfile ? `Profil ${savedProfile}` : h.authType === 'credential' ? 'Credential'
        : h.authType === 'password' ? 'Passwort' : h.authType === 'key' ? 'SSH-Schlüssel' : 'Keine'
    const setA = (patch: Partial<termix.AuthEdit>) => setAuth(a => termix.AuthEdit.createFrom({...a, ...patch}))
    // A profile that forbids saved passwords locks "Passwort am Host" (Tier 0).
    const lockingProfile = profiles.find(x => savedProfile && sameProfileName(x.name, savedProfile) && !profileCanSave(x))
    const chosenProfile = profiles.find(x => sameProfileName(x.name, auth.profile))
    const credLabel = (id: number) => id ? (creds.find(c => c.id === id)?.name ?? `Credential ${id}`) : 'Vom Ordner bzw. Standard geerbt'

    return (
        <OverlayDrawer open={!!p.host} position="end" size="medium" onOpenChange={(_, d) => !d.open && p.onClose()}>
            <DrawerHeader>
                <DrawerHeaderTitle action={
                    <Button appearance="subtle" icon={<Dismiss24Regular/>} onClick={p.onClose} aria-label="Schließen"/>
                }>
                    {isNew ? 'Neuer Host' : 'Host bearbeiten'}
                </DrawerHeaderTitle>
                {isNew ? <Caption1 className={s.dim}>
                    {p.central ? "Der Server wird am gewählten Speicherort angelegt." : "Der Server wird in Termix angelegt."}
                </Caption1> : <div className={s.meta}>
                    <Badge appearance="tint">ID {h.id}</Badge>
                    <Badge appearance="tint" color="informative">Anmeldung: {authLabel}</Badge>
                    <Button size="small" appearance="transparent" icon={<PlugConnected20Regular/>}
                            onClick={() => (h.connectionType === 'vnc' || assigned) && p.host ? p.onConnect(p.host) : App.ConnectHost(h.id).catch(e => notify('error', 'Verbindung nicht möglich', errMsg(e)))}>
                        Verbinden
                    </Button>
                    {!p.central && <Button size="small" appearance="transparent" icon={<Open20Regular/>}
                            onClick={() => App.OpenInTermix(h.id)}>Webterminal</Button>}
                </div>}
            </DrawerHeader>
            <DrawerBody>
                <div className={s.body}>
                    <Field label="Name" required>
                        <Input value={h.name} autoFocus={isNew} onChange={(_, d) => set({name: d.value})}/>
                    </Field>
                    <div className={s.two}>
                        <Field label="Adresse (IP oder DNS)" required>
                            <Input value={h.ip} onChange={(_, d) => set({ip: d.value})}/>
                        </Field>
                        <Field label="Port" required>
                            <Input type="number" value={String(h.port || '')}
                                   onChange={(_, d) => set({port: parseInt(d.value) || 0})}/>
                        </Field>
                    </div>
                    <div className={s.half}>
                        <Field label="Verbindungstyp">
                            <Dropdown value={CONNECTION_LABEL[h.connectionType] ?? h.connectionType}
                                      selectedOptions={[h.connectionType]}
                                      onOptionSelect={(_, d) => {
                                          const t = d.optionValue ?? 'ssh'
                                          const port = h.port === DEFAULT_PORT[h.connectionType] ? DEFAULT_PORT[t] : h.port
                                          set({connectionType: t, port})
                                      }}>
                                {Object.entries(CONNECTION_LABEL).map(([k, v]) => <Option key={k} value={k}>{v}</Option>)}
                            </Dropdown>
                        </Field>
                        <Field label="Benutzer">
                            <Input value={h.username} onChange={(_, d) => set({username: d.value})}/>
                        </Field>
                    </div>
                    {noFolder && <MessageBar intent="warning" layout="multiline"><MessageBarBody>
                        Du darfst noch in keinem Ordner Server anlegen. Bitte einen Admin der Zentrale, dir oder deiner
                        Gruppe unter „Freigaben“ für einen Ordner „Verwalten“ zu geben.
                    </MessageBarBody></MessageBar>}
                    <Field label="Ordner" required={!!p.managedFolders}
                           validationState={folderDenied ? 'warning' : 'none'}
                           validationMessage={folderDenied ? 'Bitte einen Ordner wählen, in dem du verwalten darfst.' : undefined}
                           hint={p.managedFolders ? 'Zur Auswahl stehen die Ordner, in denen du verwalten darfst.'
                               : `${isNew ? 'Leer lassen = ohne Ordner. ' : ''}Unterordner mit \\ oder / trennen, z. B. Server / Linux`}>
                        <FolderCombobox value={h.folder} folders={p.managedFolders ?? p.folders} onChange={v => set({folder: v})}
                                        placeholder={p.managedFolders ? 'Ordner wählen' : undefined}/>
                    </Field>
                    <Field label="Tags" hint="Kommagetrennt">
                        <Input value={tags} onChange={(_, d) => setTags(d.value)}/>
                    </Field>
                    <Field label="Notizen">
                        <Textarea value={h.notes} resize="vertical" onChange={(_, d) => set({notes: d.value})}/>
                    </Field>

                    <Divider/>
                    <Subtitle2>Anmeldung</Subtitle2>
                    {showTeam && <Field label="Team-Zugang"
                                        validationState={teamKeyWrong ? 'warning' : 'none'}
                                        validationMessage={teamKeyWrong ? 'Ein SSH-Schlüssel gilt nicht für Remote Desktop und VNC.' : undefined}
                                        hint={!usable.length ? 'Dein Konto darf keinen Team-Zugang benutzen (keine berechtigte Gruppe oder anderer Tier). Deshalb kannst du hier keinen auswählen.'
                                            : team ? 'Gilt beim Verbinden für alle berechtigten Kollegen und geht der Anmeldung darunter vor.'
                                                : 'Gemeinsames Passwort oder gemeinsamer Schlüssel aus der Zentrale. Ohne Auswahl gilt die Anmeldung darunter.'}>
                        <Dropdown value={chosenTeam ? teamName(chosenTeam) : 'Keiner'} selectedOptions={[String(team)]} disabled={!usable.length && !assigned}
                                  onOptionSelect={(_, d) => setTeam(Number(d.optionValue ?? 0))}>
                            <Option value="0">Keiner</Option>
                            {assigned && !usable.some(c => c.id === assigned.id) &&
                                <Option value={String(assigned.id)} text={teamName(assigned)}>{`${teamName(assigned)} – für dich nicht nutzbar`}</Option>}
                            {usable.filter(c => ssh || c.kind === 'password' || c.id === team).map(c =>
                                <Option key={c.id} value={String(c.id)} text={teamName(c)}>{c.username ? `${teamName(c)} · ${c.username}` : teamName(c)}</Option>)}
                        </Dropdown>
                    </Field>}
                    <Field label="Art der Anmeldung"
                           hint={lockingProfile ? `„Passwort am Host“ ist gesperrt: Das Anmeldeprofil „${lockingProfile.name}“ erlaubt keine gespeicherten Passwörter.` : undefined}>
                        <Dropdown value={auth.mode === 'key' ? 'SSH-Schlüssel (in Termix gespeichert)' : AUTH_LABEL[auth.mode] ?? auth.mode}
                                  selectedOptions={[auth.mode]}
                                  onOptionSelect={(_, d) => setA({mode: d.optionValue ?? 'none', clearPassword: false})}>
                            {p.host?.authType === 'key' && !savedProfile &&
                                <Option value="key">SSH-Schlüssel (in Termix gespeichert)</Option>}
                            {Object.entries(AUTH_LABEL).filter(([k]) => !p.central || k === 'none' || k === 'profile').map(([k, v]) =>
                                <Option key={k} value={k} disabled={k === 'password' && !!lockingProfile}>{v}</Option>)}
                        </Dropdown>
                    </Field>
                    {auth.mode === 'password' && <div className={s.pwRow}>
                        <Field label={isNew ? 'Passwort' : 'Neues Passwort'}
                               hint={isNew ? 'Wird in Termix am Host gespeichert. Leer lassen = beim Verbinden fragen.'
                                   : auth.clearPassword ? 'Das gespeicherte Passwort wird beim Speichern entfernt.'
                                   : 'Leer lassen = gespeichertes Passwort bleibt unverändert.'}>
                            <Input type="password" value={auth.password} disabled={auth.clearPassword} autoComplete="new-password"
                                   onChange={(_, d) => setA({password: d.value})}/>
                        </Field>
                        {!isNew && <Button onClick={() => setA({clearPassword: !auth.clearPassword, password: ''})}>
                            {auth.clearPassword ? 'Doch behalten' : 'Passwort entfernen'}
                        </Button>}
                    </div>}
                    {auth.mode === 'credential' &&
                        <Field label="Termix-Anmeldung">
                            <Dropdown value={credLabel(auth.credentialId)} selectedOptions={[String(auth.credentialId || 0)]}
                                      onOptionSelect={(_, d) => setA({credentialId: Number(d.optionValue ?? 0)})}>
                                <Option value="0">Vom Ordner bzw. Standard geerbt</Option>
                                {creds.map(c => <Option key={c.id} value={String(c.id)}
                                                        text={c.name}>{c.username ? `${c.name} (${c.username})` : c.name}</Option>)}
                            </Dropdown>
                        </Field>}
                    {auth.mode === 'profile' &&
                        <Field label="Anmeldeprofil"
                               validationState={auth.profile && !chosenProfile ? 'warning' : 'none'}
                               validationMessage={auth.profile && !chosenProfile
                                   ? `Sie selbst haben kein Profil „${auth.profile}“ – beim Verbinden wird nachgefragt.` : undefined}
                               hint={p.central ? "Nur der Profilname wird am Server gespeichert." : "Gespeichert wird nur der Name (in Termix am Host, für alle Kollegen). Jeder verbindet mit seinem eigenen Profil dieses Namens; ein am Host gespeichertes Passwort wird entfernt."}>
                            <Combobox freeform value={auth.profile} placeholder="z. B. Tier 3"
                                      onChange={e => setA({profile: e.target.value})}
                                      onOptionSelect={(_, d) => setA({profile: d.optionValue ?? ''})}>
                                {profiles.map(x => <Option key={x.name} value={x.name}>{x.name}</Option>)}
                            </Combobox>
                        </Field>}

                    {h.connectionType === 'rdp' && <>
                        <Divider/>
                        <Subtitle2>Remote Desktop</Subtitle2>
                        <div className={s.half}>
                            <Field label="RDP-Benutzer">
                                <Input value={h.rdpUser} onChange={(_, d) => set({rdpUser: d.value})}/>
                            </Field>
                            <Field label="Domäne">
                                <Input value={h.rdpDomain} onChange={(_, d) => set({rdpDomain: d.value})}/>
                            </Field>
                        </div>
                        <Switch label="Zertifikatsfehler ignorieren" checked={h.rdpIgnoreCert}
                                onChange={(_, d) => set({rdpIgnoreCert: d.checked})}/>
                    </>}
                    {!p.central && <><Divider/>
                    <div className={s.webHead}>
                        <Subtitle2>Web-Oberflächen</Subtitle2>
                        <Button size="small" appearance="subtle" icon={<Add20Regular/>}
                                onClick={() => setEps(list => [...list, newEndpoint(list.length ? `Web ${list.length + 1}` : 'Web-Oberfläche')])}>
                            Hinzufügen
                        </Button>
                    </div>
                    <Caption1 className={s.dim}>
                        Z. B. Switch-, iLO- oder Firewall-Oberfläche. Gespeichert im Termix-Plugin „Web Endpoint“ — für alle sichtbar.
                    </Caption1>
                    {eps.map((e, i) => {
                        const upd = (patch: Partial<termix.WebEndpoint>) =>
                            setEps(list => list.map((x, j) => (j === i ? termix.WebEndpoint.createFrom({...x, ...patch}) : x)))
                        return (
                            <div key={e.id} className={s.webRow}>
                                <Field label={i === 0 ? 'Bezeichnung' : undefined}>
                                    <Input value={e.label} contentBefore={<Globe20Regular/>} onChange={(_, d) => upd({label: d.value})}/>
                                </Field>
                                <Field label={i === 0 ? 'Protokoll' : undefined}>
                                    <Dropdown value={e.scheme} selectedOptions={[e.scheme]} style={{minWidth: 0}}
                                              onOptionSelect={(_, d) => {
                                                  const scheme = d.optionValue ?? 'https'
                                                  const port = e.port === 443 && scheme === 'http' ? 80 : e.port === 80 && scheme === 'https' ? 443 : e.port
                                                  upd({scheme, port})
                                              }}>
                                        <Option value="https">https</Option>
                                        <Option value="http">http</Option>
                                    </Dropdown>
                                </Field>
                                <Field label={i === 0 ? 'Port' : undefined}>
                                    <Input type="number" value={String(e.port || '')} onChange={(_, d) => upd({port: parseInt(d.value) || 0})}/>
                                </Field>
                                <Field label={i === 0 ? 'Pfad' : undefined}
                                       hint={e.access === 'tunnel' ? 'über den Termix-Tunnel' : undefined}>
                                    <Input value={e.path} placeholder="/" onChange={(_, d) => upd({path: d.value})}/>
                                </Field>
                                <Button appearance="subtle" icon={<Delete20Regular/>} aria-label="Entfernen"
                                        onClick={() => setEps(list => list.filter((_, j) => j !== i))}/>
                            </div>
                        )
                    })}
                    {!isNew && <Caption1 className={s.dim}>
                        Gespeicherte Passwörter und Schlüssel werden nie angezeigt und bleiben beim Speichern unverändert,
                        solange oben nichts Neues eingegeben wird. Weitere Termix-Einstellungen (Jump-Hosts, Proxy …) bleiben erhalten.
                    </Caption1>}</>}
                </div>
            </DrawerBody>
            <DrawerFooter>
                <Button appearance="primary" onClick={save} disabled={busy || noFolder || folderDenied}
                        icon={busy ? <Spinner size="tiny"/> : undefined}>{isNew ? 'Anlegen' : 'Speichern'}</Button>
                <Button onClick={p.onClose} disabled={busy}>Abbrechen</Button>
            </DrawerFooter>
        </OverlayDrawer>
    )
}
