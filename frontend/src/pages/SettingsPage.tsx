import {ReactNode, useEffect, useRef, useState} from 'react'
import {
    Badge, Caption1,
    Button,
    Combobox,
    Dropdown,
    Field,
    Input,
    MessageBar,
    MessageBarActions,
    MessageBarBody,
    Option,
    Radio,
    RadioGroup,
    Spinner,
    Switch,
    Tab,
    TabList,
    Textarea,
    tokens,
} from '@fluentui/react-components'
import {Open20Regular, PlugConnected20Regular, Save20Regular} from '@fluentui/react-icons'
import {App, errMsg, main, Settings, store, termix} from '../api'
import {Page, Section, useFormStyles} from '../components/layout'
import {useNotify} from '../components/notify'
import {UpdateSettings} from '../components/UpdatePanel'
import {useCentralVersion} from '../lib/central'

const AUTOLOCK: Record<number, string> = {
    5: '5 Minuten Inaktivität',
    10: '10 Minuten Inaktivität',
    15: '15 Minuten Inaktivität',
    30: '30 Minuten Inaktivität',
    60: '60 Minuten Inaktivität',
    0: 'Nie (nur bei Start und Windows-Sperre)',
}

const TERMINALS: Record<string, string> = {
    auto: 'Automatisch (Windows Terminal, sonst PowerShell)',
    wt: 'Windows Terminal',
    powershell: 'PowerShell-Fenster',
    cmd: 'Eingabeaufforderung (cmd)',
}

type TabId = 'speicher' | 'verbinden' | 'hosts' | 'sicherheit' | 'programm'
const TABS: { id: TabId; label: string }[] = [
    {id: 'speicher', label: 'Speicherort'},
    {id: 'verbinden', label: 'Verbinden'},
    {id: 'hosts', label: 'Neue Hosts'},
    {id: 'sicherheit', label: 'Sicherheit'},
    {id: 'programm', label: 'Programm'},
]
const TAB_KEY = 'termix-explorer.settings.tab'

/** All panes stay mounted (hidden) so every change is saved when leaving the page. */
function Pane(p: { id: TabId; tab: TabId; children: ReactNode }) {
    return <div hidden={p.id !== p.tab} style={p.id === p.tab ? {display: 'flex', flexDirection: 'column', gap: 12} : undefined}>{p.children}</div>
}

export default function SettingsPage(p: { onSaved: () => void }) {
    const f = useFormStyles()
    const notify = useNotify()
    const [reporting, setReporting] = useState(false)
    const [s, setS] = useState<Settings | null>(null)
    const [policy, setPolicy] = useState<{ appLockRequired: boolean; appLockMaxIdleMinutes: number }>({appLockRequired: false, appLockMaxIdleMinutes: 0})
    const [saved, setSaved] = useState('')
    const [test, setTest] = useState<{ ok: boolean; msg: string } | null>(null)
    const [testing, setTesting] = useState(false)
    const [saving, setSaving] = useState(false)
    const [creds, setCreds] = useState<termix.Credential[]>([])
    const [roles, setRoles] = useState<termix.Role[]>([])
    const [keyInfo, setKeyInfo] = useState<main.ExportKeyStatus | null>(null)
    const [probe, setProbe] = useState<{ fp: string; error: string; busy: boolean } | null>(null)
    // The backend asks the saved Zentrale: show it only while the fields still name that one.
    const stored = saved ? JSON.parse(saved) as Settings : null
    const version = useCentralVersion(!!stored && !!s && s.hostSource === 'central' && stored.hostSource === 'central'
        && s.centralUrl === stored.centralUrl && !!stored.centralPin, `${stored?.centralUrl}|${stored?.centralPin}`)

    const [tab, setTab] = useState<TabId>(() => {
        const t = localStorage.getItem(TAB_KEY)
        return TABS.some(x => x.id === t) ? t as TabId : 'speicher'
    })
    const chooseTab = (t: TabId) => {
        setTab(t)
        localStorage.setItem(TAB_KEY, t)
    }

    const dirty = !!s && JSON.stringify(s) !== saved
    // Latest state for the save-on-leave cleanup below.
    const latest = useRef<{ s: Settings | null; dirty: boolean }>({s: null, dirty: false})
    latest.current = {s, dirty}

    const loadLists = () => {
        App.ListCredentials().then(c => setCreds(c ?? [])).catch(() => undefined)
        App.ListRoles().then(r => setRoles(r ?? [])).catch(() => undefined)
    }

    const exportKey = s?.hostSource === 'export' ? s.exportKey : null
    useEffect(() => {
        if (exportKey === null) return
        const t = setTimeout(() => App.ExportKeyInfo(exportKey).then(setKeyInfo).catch(() => setKeyInfo(null)), 300)
        return () => clearTimeout(t)
    }, [exportKey])
    useEffect(() => {
        App.GetPolicy().then(setPolicy).catch(() => undefined)
        App.GetSettings().then(st => {
            setSaved(JSON.stringify(st))
            if (st.hostSource === 'termix' && !st.termixUrl && !st.apiKey) st.hostSource = 'local'
            setS(st)
        }).catch(e => notify('error', 'Einstellungen nicht lesbar', errMsg(e)))
        loadLists()
        // Leaving the page never loses changes: save what was entered.
        return () => {
            const {s: cur, dirty: isDirty} = latest.current
            if (cur && isDirty) {
                App.SaveSettings(cur).then(() => {
                    notify('success', 'Einstellungen gespeichert')
                    p.onSaved()
                }).catch(e => notify('error', 'Einstellungen nicht gespeichert', errMsg(e)))
            }
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])

    if (!s) return <Page title="Einstellungen"><Spinner/></Page>
    const set = (patch: Partial<Settings>) => setS(store.Settings.createFrom({...s, ...patch}))

    const save = async (quiet = false) => {
        setSaving(true)
        try {
            await App.SaveSettings(s)
            const stored = store.Settings.createFrom({...s, importLocal: false})
            setS(stored)
            setSaved(JSON.stringify(stored))
            if (!quiet) notify('success', 'Einstellungen gespeichert')
            p.onSaved()
            loadLists()
            return true
        } catch (e) {
            notify('error', 'Speichern fehlgeschlagen', errMsg(e))
            return false
        } finally {
            setSaving(false)
        }
    }

    // A successful test saves right away — that's what you want after it.
    const testAndSave = async () => {
        setTesting(true)
        setTest(null)
        try {
            const msg = await App.TestConnection(s)
            const ok = await save(true)
            setTest({ok: true, msg: ok ? `${msg} — Einstellungen gespeichert` : msg})
        } catch (e) {
            setTest({ok: false, msg: errMsg(e)})
        } finally {
            setTesting(false)
        }
    }

    const tabAlert: Partial<Record<TabId, boolean>> = {
        speicher: (test !== null && !test.ok) || !!probe?.error || !!keyInfo?.error,
    }

    const roleLabel = (r: termix.Role) => r.displayName || r.name

    return (
        <Page
            title="Einstellungen"
            subtitle="Gilt nur auf diesem PC: Speicherort, Verbindungen, Sicherheit und Darstellung. Persönliches (Passwort, Anmeldeprofile) steht unter „Mein Konto“. Änderungen werden beim Verlassen der Seite gespeichert."
            scroll
            actions={<>
                {dirty && <Badge appearance="tint" color="warning">Nicht gespeichert</Badge>}
                <Button appearance="primary" icon={saving ? <Spinner size="tiny"/> : <Save20Regular/>}
                        onClick={() => save()} disabled={saving || !dirty}>Speichern</Button>
            </>}
        >
            <TabList selectedValue={tab} onTabSelect={(_, d) => chooseTab(d.value as TabId)} style={{marginBottom: 4, flexWrap: 'wrap'}}>
                {TABS.map(t => <Tab key={t.id} value={t.id}>{t.label}{tabAlert[t.id] && <span title="Hinweis oder Fehler in diesem Register" style={{display: 'inline-block', width: 8, height: 8, borderRadius: 4, marginLeft: 6, backgroundColor: tokens.colorPaletteRedBackground3}}/>}</Tab>)}
            </TabList>
            <Pane id="speicher" tab={tab}>
            <Section title="Speicherort"
                     description="Für Jump-Hosts ohne Verbindung zum Termix-Server: Hosts aus einer Datei laden. Die Datei erzeugst du in der Hostübersicht mit „Als Offline-Hostliste exportieren“. Kennwörter werden beim Verbinden abgefragt.">
                <RadioGroup value={s.hostSource || 'termix'} onChange={(_, d) => set({hostSource: d.value, importLocal: false})}>
                    <Radio value="local" label="Einzelplatz – Server nur für mich auf diesem PC speichern"/>
                    <Radio value="termix" label="Termix-Server (bei Ausfall die zuletzt geladene Liste offline)"/>
                    <Radio value="central" label="Zentrale (Raxoon) – nur die für dich freigegebenen Server"/>
                    <Radio value="file" label="Lokale Hostdatei (ohne Termix)"/>
                    <Radio value="export" label="Unterschriebene Exportdatei der Zentrale (nur lesen, z. B. für Tier 0)"/>
                </RadioGroup>
                {s.hostSource === 'local' && saved && JSON.parse(saved).hostSource === 'termix' && s.termixUrl && s.apiKey &&
                    <Switch label="Termix-Liste in leeren Einzelplatz übernehmen (ohne Passwörter und Notizen)" checked={!!s.importLocal} onChange={(_, d) => set({importLocal: d.checked})}/>}
                {s.hostSource === 'central' && (
                    <>
                        <Field label="Adresse der Zentrale" required
                               hint="Dein Windows-Benutzername und ein Schlüssel dieses PCs werden an die Zentrale gesendet. Ein Admin der Zentrale muss diesen PC einmal freigeben. Die Zentrale speichert keine Passwörter – Zugangsdaten bleiben in deinen Anmeldeprofilen.">
                            <Input value={s.centralUrl} placeholder="https://zentrale.example.lan:8443"
                                   onChange={(_, d) => {
                                       setProbe(null)
                                       set({centralUrl: d.value})
                                   }}/>
                        </Field>
                        <div className={f.row}>
                            <Button icon={probe?.busy ? <Spinner size="tiny"/> : <PlugConnected20Regular/>} disabled={!s.centralUrl || probe?.busy}
                                    onClick={async () => {
                                        setProbe({fp: '', error: '', busy: true})
                                        try {
                                            setProbe({fp: await App.CentralProbe(s.centralUrl), error: '', busy: false})
                                        } catch (e) {
                                            setProbe({fp: '', error: errMsg(e), busy: false})
                                        }
                                    }}>Fingerabdruck der Zentrale prüfen</Button>
                            {s.centralPin && !probe && <Badge appearance="tint" color="success">Zertifikat bestätigt</Badge>}
                        </div>
                        {version && <Caption1 data-testid="central-version">Angebundene Zentrale: {version.text}</Caption1>}
                        {version?.hint && <MessageBar intent="warning"><MessageBarBody>{version.hint}</MessageBarBody></MessageBar>}
                        {probe?.error && <MessageBar intent="error"><MessageBarBody>{probe.error}</MessageBarBody></MessageBar>}
                        {probe?.fp && (
                            <MessageBar intent="warning">
                                <MessageBarBody>
                                    Fingerabdruck des Zertifikats: <b>{probe.fp}</b><br/>
                                    Nur bestätigen, wenn er mit dem Fingerabdruck im Protokoll der Zentrale übereinstimmt. Danach wird jedes andere Zertifikat abgelehnt.
                                </MessageBarBody>
                                <MessageBarActions>
                                    <Button size="small" appearance="primary" onClick={async () => {
                                        try {
                                            await App.TrustCentral(s.centralUrl, probe.fp)
                                            const fresh = await App.GetSettings()
                                            set({centralUrl: fresh.centralUrl, centralPin: fresh.centralPin})
                                            setProbe(null)
                                            notify('success', 'Zentrale bestätigt', 'Speichere die Einstellungen, damit die Zentrale benutzt wird.')
                                        } catch (e) {
                                            setProbe({fp: '', error: errMsg(e), busy: false})
                                        }
                                    }}>Stimmt, vertrauen</Button>
                                </MessageBarActions>
                            </MessageBar>
                        )}
                    </>
                )}
                {s.hostSource === 'file' && (
                    <div className={f.row}>
                        <Field label="Hostdatei" required style={{flexGrow: 1}}>
                            <Input value={s.hostFile} placeholder="D:\Admin\termix-hostliste.json"
                                   onChange={(_, d) => set({hostFile: d.value})}/>
                        </Field>
                        <Button style={{alignSelf: 'flex-end'}} onClick={async () => {
                            const path = await App.PickFile('Hostdatei wählen', '*.json')
                            if (path) set({hostFile: path})
                        }}>Durchsuchen …</Button>
                    </div>
                )}
            </Section>
            {s.hostSource === 'export' && (
                <Section title="Exportdatei der Zentrale"
                         description="Für PCs ohne Zugang zur Zentrale (z. B. Tier 0): Die Zentrale unterschreibt eine Datei mit den Servern dieses Tiers. Raxoon zeigt sie nur an und lehnt Dateien ab, die verändert wurden oder von einem anderen Schlüssel stammen. Die Datei enthält keine Kennwörter.">
                    <div className={f.row}>
                        <Field label="Exportdatei" required style={{flexGrow: 1}}>
                            <Input value={s.hostFile} placeholder="D:\Admin\raxoon-export.json"
                                   onChange={(_, d) => set({hostFile: d.value})}/>
                        </Field>
                        <Button style={{alignSelf: 'flex-end'}} onClick={async () => {
                            const path = await App.PickFile('Exportdatei wählen', '*.json')
                            if (path) set({hostFile: path})
                        }}>Durchsuchen …</Button>
                    </div>
                    {keyInfo?.admin ? (
                        <MessageBar intent="info">
                            <MessageBarBody>
                                Der Schlüssel ist von einem Administrator festgelegt (Datei {keyInfo.adminFile}) und kann hier nicht geändert werden.
                                <br/>Fingerabdruck: <b>{keyInfo.adminFingerprint}</b>
                            </MessageBarBody>
                        </MessageBar>
                    ) : (
                        <>
                            <Field label="Öffentlicher Schlüssel der Zentrale" required
                                   hint="Den Schlüssel („raxoon-ed25519:…“) zeigt die Zentrale in ihrem Protokoll und unter /api/v1/export/key. Einmal eintragen, danach zählen nur noch Dateien mit dieser Unterschrift.">
                                <Textarea rows={2} value={s.exportKey} placeholder="raxoon-ed25519:…" resize="vertical"
                                          style={{fontFamily: tokens.fontFamilyMonospace}}
                                          onChange={(_, d) => set({exportKey: d.value})}/>
                            </Field>
                            {keyInfo?.error && <MessageBar intent="error"><MessageBarBody>{keyInfo.error}</MessageBarBody></MessageBar>}
                            {keyInfo?.fingerprint && (
                                <MessageBar intent="warning">
                                    <MessageBarBody>
                                        Fingerabdruck des Schlüssels: <b>{keyInfo.fingerprint}</b><br/>
                                        Nur speichern, wenn er mit dem Fingerabdruck übereinstimmt, den die Zentrale anzeigt.
                                    </MessageBarBody>
                                </MessageBar>
                            )}
                        </>
                    )}
                </Section>
            )}
            {s.hostSource !== 'local' && s.hostSource !== 'central' && <Section title="Termix-Server"
                     description="Den API-Key erzeugst du in Termix unter Profil → API-Keys. Er wird im Windows-Anmeldeinformationsspeicher abgelegt.">
                <div className={f.grid}>
                    <Field label="Server-URL" required={s.hostSource !== 'file' && s.hostSource !== 'export'}>
                        <Input value={s.termixUrl} placeholder="http://termix.example.lan:8080"
                               onChange={(_, d) => set({termixUrl: d.value})}/>
                    </Field>
                    <Field label="API-Key" required={s.hostSource !== 'file' && s.hostSource !== 'export'}>
                        <Input type="password" value={s.apiKey} placeholder="tmx_…"
                               onChange={(_, d) => set({apiKey: d.value})}/>
                    </Field>
                </div>
                <div className={f.row}>
                    <Switch label="SSL-Zertifikat prüfen" checked={s.verifySsl}
                            onChange={(_, d) => set({verifySsl: d.checked})}/>
                    <Button appearance="primary" icon={testing ? <Spinner size="tiny"/> : <PlugConnected20Regular/>}
                            onClick={testAndSave} disabled={testing || !s.termixUrl || !s.apiKey}>
                        Verbindung testen &amp; speichern
                    </Button>
                </div>
                {test && (
                    <MessageBar intent={test.ok ? 'success' : 'error'}>
                        <MessageBarBody>{test.msg}</MessageBarBody>
                    </MessageBar>
                )}
            </Section>}

            {s.hostSource !== 'local' && s.hostSource !== 'central' && <Section title="Termix"
                     description="Die Termix-Weboberfläche (Einstellungen, Benutzer, Credentials, Plugins). Termix erlaubt kein Einbetten in andere Programme — sie öffnet sich daher als eigenes App-Fenster.">
                <div className={f.row}>
                    <Button icon={<Open20Regular/>} disabled={!s.termixUrl}
                            onClick={() => App.OpenTermix().catch(e => notify('error', 'Termix nicht geöffnet', errMsg(e)))}>
                        Termix öffnen
                    </Button>
                </div>
            </Section>}

            </Pane>
            <Pane id="verbinden" tab={tab}>
            <Section title="Verbinden"
                     description="Doppelklick auf einen Host öffnet die Sitzung als Tab im Explorer. Die Anmeldung nutzt das Termix-Credential des Hosts, sonst SSH-Schlüssel aus %USERPROFILE%\.ssh bzw. den ssh-agent — oder fragt nach dem Passwort.">
                <Switch label="Erreichbarkeit von diesem PC prüfen (für Hosts ohne Termix-Statusprüfung)"
                        checked={s.localStatusCheck} onChange={(_, d) => set({localStatusCheck: d.checked})}/>
                <Switch label="Sitzungen in eigenen Fenstern öffnen (Windows Terminal / Remote Desktop) statt als Tab"
                        checked={s.externalSessions} onChange={(_, d) => set({externalSessions: d.checked})}/>
                <div className={f.grid}>
                    <Field label="Terminal für SSH in eigenem Fenster">
                        <Dropdown value={TERMINALS[s.sshTerminal || 'auto']} selectedOptions={[s.sshTerminal || 'auto']}
                                  onOptionSelect={(_, d) => set({sshTerminal: d.optionValue ?? 'auto'})}>
                            {Object.entries(TERMINALS).map(([k, v]) => <Option key={k} value={k}>{v}</Option>)}
                        </Dropdown>
                    </Field>
                </div>
                <Switch label="Remote Desktop in eigenem Fenster im Vollbild öffnen" checked={s.rdpFullscreen}
                        onChange={(_, d) => set({rdpFullscreen: d.checked})}/>
            </Section>

            </Pane>
            <Pane id="hosts" tab={tab}>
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

            </Pane>
            <Pane id="sicherheit" tab={tab}>
            <Section title="Sicherheit"
                     description="Die App-Sperre schützt vor Zugriff am unbeaufsichtigten PC. Entsperrt wird mit Windows Hello (falls eingerichtet) oder der Windows-Anmeldung.">
                {policy.appLockRequired && (
                    <MessageBar intent="info"><MessageBarBody>
                        Von der Zentrale vorgeschrieben: Die App-Sperre ist immer eingeschaltet
                        {policy.appLockMaxIdleMinutes > 0 ? ` und sperrt spätestens nach ${policy.appLockMaxIdleMinutes} Minuten Inaktivität (kürzere Zeiten dürfen Sie wählen)` : ''}.
                        Das gilt auch, wenn die Zentrale gerade nicht erreichbar ist. Entsperrt wird mit Windows Hello oder Ihrem Windows-Passwort.
                    </MessageBarBody></MessageBar>
                )}
                <Switch label="App-Sperre beim Start, bei Windows-Sperre und nach Inaktivität" checked={s.appLock}
                        disabled={policy.appLockRequired}
                        onChange={(_, d) => set({appLock: d.checked})}/>
                <div className={f.grid}>
                    <Field label="Automatisch sperren nach">
                        <Dropdown disabled={!s.appLock} value={AUTOLOCK[s.autoLockMinutes] ?? `${s.autoLockMinutes} Minuten`}
                                  selectedOptions={[String(s.autoLockMinutes)]}
                                  onOptionSelect={(_, d) => set({autoLockMinutes: Number(d.optionValue ?? 15)})}>
                            {Object.entries(AUTOLOCK)
                                .filter(([k]) => !policy.appLockRequired || policy.appLockMaxIdleMinutes <= 0
                                    || (Number(k) > 0 && Number(k) <= policy.appLockMaxIdleMinutes))
                                .map(([k, v]) => <Option key={k} value={k}>{v}</Option>)}
                        </Dropdown>
                    </Field>
                </div>
            </Section>

            </Pane>
            <Pane id="programm" tab={tab}>
            <Section title="Fehlerbericht"
                     description="Die ZIP-Datei enthält gekürzte und bereinigte Programm- und RDP-Protokolle, Versionen von Raxoon, Windows und WebView2, Speicherort-Art, Sperr- und Update-Einstellungen sowie den Stand der Zentrale. Servernamen, Adressen und Benutzernamen können im Protokoll stehen. Es wird nichts automatisch verschickt.">
                <Button disabled={reporting} onClick={async () => {
                    setReporting(true)
                    try {
                        if (await App.SaveErrorReport()) notify('success', 'Fehlerbericht gespeichert')
                    } catch (e) {
                        notify('error', 'Fehlerbericht nicht gespeichert', errMsg(e))
                    } finally {
                        setReporting(false)
                    }
                }}>{reporting ? 'Bericht wird erstellt …' : 'Fehlerbericht speichern'}</Button>
            </Section>
            <Section title="Updates und Installation"
                     description="Neue Versionen kommen von git.lrafs.net (sonst GitHub). Der Explorer prüft beim Start und aktualisiert sich auf Knopfdruck selbst.">
                <Switch label="Beim Start nach neuen Versionen suchen" checked={s.updateCheck}
                        onChange={(_, d) => set({updateCheck: d.checked})}/>
                <UpdateSettings/>
            </Section>

            <Section title="Darstellung">
                <RadioGroup layout="horizontal" value={s.theme || 'system'} onChange={(_, d) => set({theme: d.value})}>
                    <Radio value="system" label="Wie Windows"/>
                    <Radio value="light" label="Hell"/>
                    <Radio value="dark" label="Dunkel"/>
                </RadioGroup>
            </Section>
            </Pane>
        </Page>
    )
}
