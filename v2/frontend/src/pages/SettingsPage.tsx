import {useEffect, useState} from 'react'
import {
    Button,
    Combobox,
    Dropdown,
    Field,
    Input,
    MessageBar,
    MessageBarBody,
    Option,
    Radio,
    RadioGroup,
    Spinner,
    Switch,
} from '@fluentui/react-components'
import {PlugConnected20Regular, Save20Regular} from '@fluentui/react-icons'
import {App, errMsg, Settings, store, termix} from '../api'
import {Page, Section, useFormStyles} from '../components/layout'
import {useNotify} from '../components/notify'

export default function SettingsPage(p: { onSaved: () => void }) {
    const f = useFormStyles()
    const notify = useNotify()
    const [s, setS] = useState<Settings | null>(null)
    const [test, setTest] = useState<{ ok: boolean; msg: string } | null>(null)
    const [testing, setTesting] = useState(false)
    const [saving, setSaving] = useState(false)
    const [creds, setCreds] = useState<termix.Credential[]>([])
    const [roles, setRoles] = useState<termix.Role[]>([])

    useEffect(() => {
        App.GetSettings().then(setS).catch(e => notify('error', 'Einstellungen nicht lesbar', errMsg(e)))
        App.ListCredentials().then(c => setCreds(c ?? [])).catch(() => undefined)
        App.ListRoles().then(r => setRoles(r ?? [])).catch(() => undefined)
    }, [notify])

    if (!s) return <Page title="Einstellungen"><Spinner/></Page>
    const set = (patch: Partial<Settings>) => setS(store.Settings.createFrom({...s, ...patch}))

    const runTest = async () => {
        setTesting(true)
        setTest(null)
        try {
            setTest({ok: true, msg: await App.TestConnection(s)})
        } catch (e) {
            setTest({ok: false, msg: errMsg(e)})
        } finally {
            setTesting(false)
        }
    }

    const save = async () => {
        setSaving(true)
        try {
            await App.SaveSettings(s)
            notify('success', 'Einstellungen gespeichert')
            p.onSaved()
            App.ListCredentials().then(c => setCreds(c ?? [])).catch(() => undefined)
            App.ListRoles().then(r => setRoles(r ?? [])).catch(() => undefined)
        } catch (e) {
            notify('error', 'Speichern fehlgeschlagen', errMsg(e))
        } finally {
            setSaving(false)
        }
    }

    const roleLabel = (r: termix.Role) => r.displayName || r.name

    return (
        <Page
            title="Einstellungen"
            subtitle="Verbindung zu Termix und Standardwerte für neue Hosts"
            scroll
            actions={<Button appearance="primary" icon={saving ? <Spinner size="tiny"/> : <Save20Regular/>}
                             onClick={save} disabled={saving}>Speichern</Button>}
        >
            <Section title="Termix-Server"
                     description="Den API-Key erzeugst du in Termix unter Profil → API-Keys. Er wird im Windows-Anmeldeinformationsspeicher abgelegt.">
                <div className={f.grid}>
                    <Field label="Server-URL" required>
                        <Input value={s.termixUrl} placeholder="http://termix.example.lan:8080"
                               onChange={(_, d) => set({termixUrl: d.value})}/>
                    </Field>
                    <Field label="API-Key" required>
                        <Input type="password" value={s.apiKey} placeholder="tmx_…"
                               onChange={(_, d) => set({apiKey: d.value})}/>
                    </Field>
                </div>
                <div className={f.row}>
                    <Switch label="SSL-Zertifikat prüfen" checked={s.verifySsl}
                            onChange={(_, d) => set({verifySsl: d.checked})}/>
                    <Button icon={testing ? <Spinner size="tiny"/> : <PlugConnected20Regular/>} onClick={runTest}
                            disabled={testing || !s.termixUrl || !s.apiKey}>Verbindung testen</Button>
                </div>
                {test && (
                    <MessageBar intent={test.ok ? 'success' : 'error'}>
                        <MessageBarBody>{test.msg}</MessageBarBody>
                    </MessageBar>
                )}
            </Section>

            <Section title="Standardwerte für importierte Hosts"
                     description="Gelten für alle Sync-Profile, sofern das Profil nichts anderes festlegt.">
                <div className={f.grid}>
                    <Field label="SSH-Benutzer">
                        <Input value={s.sshUser} placeholder="root" onChange={(_, d) => set({sshUser: d.value})}/>
                    </Field>
                    <Field label="RDP-Benutzer">
                        <Input value={s.rdpUser} placeholder="Administrator" onChange={(_, d) => set({rdpUser: d.value})}/>
                    </Field>
                    <Field label="RDP-Domäne">
                        <Input value={s.rdpDomain} onChange={(_, d) => set({rdpDomain: d.value})}/>
                    </Field>
                    <Field label="Standard-Credential (SSH)"
                           hint="Jeder Admin legt in Termix ein Credential mit diesem Namen an — so nutzt jeder seine eigenen Zugangsdaten.">
                        <Combobox freeform value={s.credentialName} placeholder="z. B. Mein_Admin"
                                  onChange={e => set({credentialName: e.target.value})}
                                  onOptionSelect={(_, d) => set({credentialName: d.optionValue ?? ''})}>
                            {creds.map(c => <Option key={c.id} value={c.name}>{c.name}</Option>)}
                        </Combobox>
                    </Field>
                    <Field label="Neue Hosts teilen mit Rollen">
                        <Dropdown multiselect placeholder="Keine Freigabe"
                                  value={s.shareRoles.join(', ')}
                                  selectedOptions={s.shareRoles}
                                  onOptionSelect={(_, d) => set({shareRoles: d.selectedOptions})}>
                            {roles.map(r => <Option key={r.id} value={r.name} text={roleLabel(r)}>{roleLabel(r)}</Option>)}
                        </Dropdown>
                    </Field>
                </div>
            </Section>

            <Section title="Darstellung">
                <RadioGroup layout="horizontal" value={s.theme || 'system'} onChange={(_, d) => set({theme: d.value})}>
                    <Radio value="system" label="Wie Windows"/>
                    <Radio value="light" label="Hell"/>
                    <Radio value="dark" label="Dunkel"/>
                </RadioGroup>
            </Section>
        </Page>
    )
}
