import {useEffect, useState} from 'react'
import {
    Badge,
    Button,
    Caption1,
    Dropdown,
    Field,
    Input,
    makeStyles,
    MessageBar,
    MessageBarBody,
    Option,
    Spinner,
    Switch,
    tokens,
} from '@fluentui/react-components'
import {Add20Regular, Delete20Regular, Key20Regular, Save20Regular} from '@fluentui/react-icons'
import {App, errMsg, LOGIN_METHOD_LABEL, logins, profileCanSave, sameProfileName} from '../api'
import LoginKey from './LoginKey'
import {useNotify} from './notify'

const useStyles = makeStyles({
    list: {display: 'flex', flexDirection: 'column', gap: '12px'},
    card: {
        display: 'flex', flexDirection: 'column', gap: '10px', padding: '12px 14px',
        border: `1px solid ${tokens.colorNeutralStroke2}`, borderRadius: tokens.borderRadiusLarge,
    },
    row: {
        display: 'grid', gap: '10px', alignItems: 'end',
        gridTemplateColumns: 'repeat(auto-fill, minmax(min(200px, 100%), 1fr))',
    },
    pw: {display: 'grid', gap: '8px', alignItems: 'end', gridTemplateColumns: 'minmax(0, 1fr) auto auto'},
    head: {display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap'},
    grow: {flexGrow: 1},
    dim: {color: tokens.colorNeutralForeground3},
    actions: {display: 'flex', gap: '8px'},
    field: {minWidth: 0},
})

const empty = (name: string) => logins.Profile.createFrom({name, user: '', domain: '', method: 'password', allowSave: true, hasSecret: false})

/** Settings section "Anmeldeprofile": personal logins per Windows user. */
export default function LoginProfiles() {
    const s = useStyles()
    const notify = useNotify()
    const [list, setList] = useState<logins.Profile[] | null>(null)
    const [saved, setSaved] = useState('')
    const [busy, setBusy] = useState(false)
    const [pw, setPw] = useState<Record<string, string>>({})
    const [transfer, setTransfer] = useState<{exporting: boolean, rows: {
        profile: logins.Profile, conflict: boolean, action: string, name: string
    }[]} | null>(null)
    const [hostPw, setHostPw] = useState(0)
    useEffect(() => { App.CountRememberedHostPasswords().then(setHostPw).catch(() => setHostPw(0)) }, [])
    const forgetHostPw = async () => {
        try {
            const n = await App.ForgetRememberedHostPasswords()
            setHostPw(await App.CountRememberedHostPasswords())
            notify('success', 'Gemerkte Host-Passwörter entfernt', `${n} Passwort(e)`)
        } catch (e) {
            notify('error', 'Nicht alle gemerkten Passwörter entfernt', errMsg(e))
            setHostPw(await App.CountRememberedHostPasswords().catch(() => 0))
        }
    }

    const apply = (l: logins.Profile[]) => {
        setList(l)
        setSaved(JSON.stringify(l))
    }
    useEffect(() => {
        App.GetLoginProfiles().then(l => apply(l ?? [])).catch(e => notify('error', 'Anmeldeprofile nicht lesbar', errMsg(e)))
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])
    if (!list) return <Spinner size="tiny"/>

    const dirty = JSON.stringify(list) !== saved
    const savedList: logins.Profile[] = saved ? JSON.parse(saved) : []
    const upd = (i: number, patch: Partial<logins.Profile>) =>
        setList(l => (l ?? []).map((x, j) => (j === i ? logins.Profile.createFrom({...x, ...patch}) : x)))

    const save = async () => {
        setBusy(true)
        try {
            apply(await App.SaveLoginProfiles(list) ?? [])
            notify('success', 'Anmeldeprofile gespeichert')
        } catch (e) {
            notify('error', 'Anmeldeprofile nicht gespeichert', errMsg(e))
        } finally {
            setBusy(false)
        }
    }

    // Only profile name changed on the PC: unsaved changes to the others stay.
    const refresh = async (name: string) => {
        const fresh = await App.GetLoginProfiles() ?? []
        const one = fresh.find(x => sameProfileName(x.name, name))
        setSaved(JSON.stringify(fresh))
        if (one) setList(l => (l ?? []).map(x => sameProfileName(x.name, name) ? one : x))
    }

    const setPassword = async (name: string, value: string) => {
        try {
            await App.SetLoginPassword(name, value)
            setPw(m => ({...m, [name]: ''}))
            await refresh(name)
            notify('success', value ? 'Passwort im Windows-Speicher abgelegt' : 'Gespeichertes Passwort entfernt', name)
        } catch (e) {
            notify('error', 'Passwort nicht gespeichert', errMsg(e))
        }
    }

    const startTransfer = async (exporting: boolean) => {
        setBusy(true)
        try {
            const profiles = exporting ? list : await App.PreviewLoginProfiles()
            if (!profiles?.length) return
            setTransfer({exporting, rows: profiles.map(profile => {
                const conflict = !exporting && list.some(p => sameProfileName(p.name, profile.name))
                return {profile, conflict, name: '', action: conflict ? 'skip' : 'include'}
            })})
        } catch (e) {
            notify('error', 'Profile nicht lesbar', errMsg(e))
        } finally {
            setBusy(false)
        }
    }

    if (transfer) {
        const {exporting, rows} = transfer
        const update = (index: number, patch: {action?: string, name?: string}) =>
            setTransfer({exporting, rows: rows.map((r, i) => i === index ? {...r, ...patch} : r)})
        const selected = rows.filter(r => r.action !== 'skip').map(r =>
            r.action === 'rename' ? logins.Profile.createFrom({...r.profile, name: r.name}) : r.profile)
        const replace = rows.filter(r => r.action === 'replace').map(r => r.profile.name)
        const submit = async () => {
            setBusy(true)
            try {
                if (exporting) {
                    if (await App.ExportLoginProfiles(selected)) notify('success', 'Profildatei gespeichert')
                    else return
                } else {
                    apply(await App.ImportLoginProfiles(selected, replace))
                    setPw({})
                    notify('success', 'Profile übernommen, ohne Passwörter und Schlüssel')
                }
                setTransfer(null)
            } catch (e) {
                notify('error', exporting ? 'Datei nicht gespeichert' : 'Profile nicht übernommen', errMsg(e))
            } finally {
                setBusy(false)
            }
        }
        return <div className={s.list}>
            <strong>{exporting ? 'Profile zur Weitergabe auswählen' : 'Vorschau der Anmeldeprofile'}</strong>
            <Caption1>Die Datei enthält Benutzernamen und Domänen. Passwörter und SSH-Schlüssel werden nie übertragen.</Caption1>
            {rows.map(({profile: p, conflict, action, name}, i) => <div key={i} className={s.card}>
                <label>{!conflict && <input type="checkbox" checked={action === 'include'} disabled={busy}
                    onChange={e => update(i, {action: e.target.checked ? 'include' : 'skip'})}/>} <strong>{p.name}</strong></label>
                <Caption1>Benutzer: {p.user || '–'} · Domäne: {p.domain || '–'} · {LOGIN_METHOD_LABEL[p.method]} ·
                    {profileCanSave(p) || (p.method === 'key' && p.allowSave) ? ' Speichern erlaubt' : ' Speichern verboten'}</Caption1>
                {conflict && <Field label="Name bereits vorhanden">
                    <select disabled={busy} value={action} onChange={e => update(i, {action: e.target.value})}>
                        <option value="skip">Überspringen</option>
                        <option value="replace">Ersetzen, lokales Passwort und lokalen Schlüssel entfernen</option>
                        <option value="rename">Umbenennen</option>
                    </select>
                </Field>}
                {action === 'rename' && <Field label="Neuer Profilname" required>
                    <Input value={name} disabled={busy} onChange={(_, d) => update(i, {name: d.value})}/>
                </Field>}
            </div>)}
            <div className={s.actions}>
                <Button appearance="primary" disabled={busy || !selected.length} onClick={submit}>
                    {exporting ? 'Datei speichern…' : 'Profile übernehmen'}</Button>
                <Button disabled={busy} onClick={() => setTransfer(null)}>Abbrechen</Button>
            </div>
        </div>
    }

    const suggest = ['Standard', 'Tier 3', 'Tier 2', 'Tier 1', 'Tier 0'].find(n => !list.some(p => sameProfileName(p.name, n))) ?? ''

    return (
        <div className={s.list}>
            <div className={s.head}>
                <Button disabled={busy || dirty || !list.length} onClick={() => startTransfer(true)}>Profile weitergeben…</Button>
                <Button disabled={busy || dirty} onClick={() => startTransfer(false)}>Profile einlesen…</Button>
                {dirty && <Caption1>Bitte zuerst die Profile speichern.</Caption1>}
            </div>
            {list.length === 0 && <Caption1 className={s.dim}>Noch keine Anmeldeprofile angelegt.</Caption1>}
            {list.map((p, i) => {
                const stored = savedList.find(x => sameProfileName(x.name, p.name))
                const storedSame = !!stored && JSON.stringify(stored) === JSON.stringify(p)
                return (
                    <div key={i} className={s.card}>
                        <div className={s.head}>
                            <Key20Regular/>
                            <strong className={s.grow}>{p.name || 'Neues Profil'}</strong>
                            {profileCanSave(p)
                                ? (p.hasSecret ? <Badge color="success" appearance="tint">Passwort gespeichert</Badge>
                                    : <Badge appearance="tint">Kein Passwort gespeichert</Badge>)
                                : p.method === 'key' ? <Badge appearance="tint" color={!p.hasSecret ? undefined : p.keyType ? 'success' : 'danger'}>
                                    {!p.hasSecret ? 'Kein Schlüssel gespeichert' : p.keyType ? 'Schlüssel gespeichert' : 'Schlüssel nicht lesbar'}</Badge>
                                : p.method === 'password' && <Badge color="warning" appearance="tint">Passwort wird nie gespeichert</Badge>}
                            <Button size="small" appearance="subtle" icon={<Delete20Regular/>} aria-label="Profil löschen"
                                    onClick={() => setList(l => (l ?? []).filter((_, j) => j !== i))}/>
                        </div>
                        <div className={s.row}>
                            <Field label="Name" required className={s.field}>
                                <Input value={p.name} placeholder="z. B. Tier 3" onChange={(_, d) => upd(i, {name: d.value})}/>
                            </Field>
                            <Field label="Benutzername" className={s.field}>
                                <Input value={p.user} placeholder="z. B. adm-t3-mustermann" onChange={(_, d) => upd(i, {user: d.value})}/>
                            </Field>
                            <Field label="Domäne (für RDP, optional)" className={s.field}>
                                <Input value={p.domain} placeholder="z. B. CORP" onChange={(_, d) => upd(i, {domain: d.value})}/>
                            </Field>
                            <Field label="Anmeldeart" className={s.field}>
                                <Dropdown style={{minWidth: 0}} value={LOGIN_METHOD_LABEL[p.method] ?? p.method}
                                          selectedOptions={[p.method]}
                                          onOptionSelect={(_, d) => upd(i, {
                                              method: d.optionValue ?? 'password',
                                              // Diese Arten kennen kein „Speichern verboten“, die Angabe sagt dort nichts.
                                              ...(d.optionValue === 'key' && (p.method === 'agent' || p.method === 'ask') ? {allowSave: true} : {}),
                                          })}>
                                    {Object.entries(LOGIN_METHOD_LABEL).map(([k, v]) => <Option key={k} value={k}>{v}</Option>)}
                                </Dropdown>
                            </Field>
                        </div>
                        {p.method === 'password' &&
                            <Switch label="Passwort darf gespeichert werden (Windows-Anmeldeinformationsverwaltung)"
                                    checked={p.allowSave} onChange={(_, d) => upd(i, {allowSave: d.checked})}/>}
                        {p.method === 'password' && !p.allowSave &&
                            <Caption1 className={s.dim}>
                                Das Passwort wird bei jeder Verbindung abgefragt, nach der Anmeldung sofort verworfen und nirgends
                                gespeichert – auch nicht in Termix.
                            </Caption1>}
                        {p.method === 'agent' &&
                            <Caption1 className={s.dim}>
                                Für SSH. Bei Remote Desktop wird das Passwort abgefragt (Schlüssel gehen dort nicht).
                            </Caption1>}
                        {p.method === 'key' && <>
                            <Caption1 className={s.dim}>
                                Für SSH. Bitwarden wird dabei nicht gefragt. Bei Remote Desktop und VNC wird das Passwort abgefragt (Schlüssel gehen dort nicht).
                            </Caption1>
                            <Switch label="SSH-Schlüssel darf auf diesem PC gespeichert werden (verschlüsselt)"
                                    checked={p.allowSave} onChange={(_, d) => upd(i, {allowSave: d.checked})}/>
                            {!p.allowSave
                                ? <Caption1 className={s.dim}>Ohne diese Erlaubnis kann Raxoon keinen Schlüssel hinterlegen. Für Schlüssel aus Bitwarden die Anmeldeart „über den SSH-Agenten“ wählen.</Caption1>
                                : storedSame ? <LoginKey profile={p} onChanged={() => refresh(p.name)}/>
                                : <Caption1 className={s.dim}>Profil erst speichern, dann kann der Schlüssel hinterlegt werden.</Caption1>}
                        </>}
                        {stored?.method === 'key' && stored.hasSecret && !(p.method === 'key' && p.allowSave) &&
                            <MessageBar intent="warning" layout="multiline"><MessageBarBody>Beim Speichern der Profile wird der hinterlegte SSH-Schlüssel gelöscht.</MessageBarBody></MessageBar>}
                        {profileCanSave(p) && (storedSame ? (
                            <div className={s.pw}>
                                <Field label="Passwort im Windows-Speicher ablegen" className={s.field}>
                                    <Input type="password" value={pw[p.name] ?? ''} placeholder={p.hasSecret ? '••••••• (neu eingeben zum Ändern)' : ''}
                                           onChange={(_, d) => setPw(m => ({...m, [p.name]: d.value}))}/>
                                </Field>
                                <Button disabled={!pw[p.name]} onClick={() => setPassword(p.name, pw[p.name] ?? '')}>Speichern</Button>
                                <Button disabled={!p.hasSecret} onClick={() => setPassword(p.name, '')}>Entfernen</Button>
                            </div>
                        ) : <Caption1 className={s.dim}>Profil erst speichern, dann kann das Passwort hinterlegt werden.</Caption1>)}
                    </div>
                )
            })}
            {dirty && <MessageBar intent="info"><MessageBarBody>Änderungen an den Anmeldeprofilen sind noch nicht gespeichert.</MessageBarBody></MessageBar>}
            <div className={s.actions}>
                <Button icon={<Add20Regular/>} onClick={() => setList(l => [...(l ?? []), empty(suggest)])}>Profil hinzufügen</Button>
                <Button appearance="primary" icon={busy ? <Spinner size="tiny"/> : <Save20Regular/>} disabled={!dirty || busy}
                        onClick={save}>Profile speichern</Button>
            </div>
            <div className={s.card}>
                <div className={s.head}><strong className={s.grow}>Gemerkte Host-Passwörter (ohne Profil)</strong>
                    <Badge appearance="tint">{hostPw} gemerkt</Badge></div>
                <Caption1 className={s.dim}>
                    „Passwort merken“ bei einem Host ohne Anmeldeprofil gilt nur für genau diesen Termix-Server mit dieser Adresse und diesem Port.
                    Ändert sich eine davon, wird das Passwort nicht mehr verwendet.
                </Caption1>
                <div><Button disabled={hostPw === 0} icon={<Delete20Regular/>} onClick={forgetHostPw}>Gemerkte Host-Passwörter entfernen</Button></div>
            </div>
        </div>
    )
}
