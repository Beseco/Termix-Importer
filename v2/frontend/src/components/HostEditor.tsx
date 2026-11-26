import {useEffect, useState} from 'react'
import {
    Badge,
    Button,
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
    Option,
    OverlayDrawer,
    Spinner,
    Subtitle2,
    Switch,
    Textarea,
    tokens,
} from '@fluentui/react-components'
import {Add20Regular, Delete20Regular, Dismiss24Regular, Globe20Regular, Open20Regular, PlugConnected20Regular} from '@fluentui/react-icons'
import {App, CONNECTION_LABEL, errMsg, Host, splitTags, termix} from '../api'
import {FolderCombobox} from './dialogs'
import {useNotify} from './notify'

const useStyles = makeStyles({
    body: {display: 'flex', flexDirection: 'column', gap: '14px', paddingBottom: '16px'},
    two: {display: 'grid', gridTemplateColumns: '1fr 120px', gap: '12px'},
    meta: {display: 'flex', gap: '6px', flexWrap: 'wrap', alignItems: 'center'},
    dim: {color: tokens.colorNeutralForeground3},
    webRow: {display: 'grid', gridTemplateColumns: '1fr 86px 76px 1fr 32px', gap: '6px', alignItems: 'end'},
    webHead: {display: 'flex', alignItems: 'center', gap: '8px', justifyContent: 'space-between'},
})

const newEndpoint = (label: string): termix.WebEndpoint => termix.WebEndpoint.createFrom({
    id: (crypto as Crypto).randomUUID?.() ?? `te-${Date.now()}`, label, scheme: 'https', port: 443, path: '/',
    access: 'direct', render: 'embedded',
})

const DEFAULT_PORT: Record<string, number> = {ssh: 22, rdp: 3389, vnc: 5900, telnet: 23}

export default function HostEditor(p: {
    host: Host | null
    folders: string[]
    onClose: () => void
    onSaved: () => void
}) {
    const s = useStyles()
    const notify = useNotify()
    const [h, setH] = useState<Host | null>(p.host)
    const [tags, setTags] = useState('')
    const [busy, setBusy] = useState(false)
    const [eps, setEps] = useState<termix.WebEndpoint[]>([])

    useEffect(() => {
        setH(p.host ? termix.Host.createFrom(p.host) : null)
        setTags(p.host?.tags?.join(', ') ?? '')
        setEps((p.host?.webEndpoints ?? []).map(e => termix.WebEndpoint.createFrom(e)))
    }, [p.host])

    if (!h) return null
    const set = (patch: Partial<Host>) => setH(termix.Host.createFrom({...h, ...patch}))

    const save = async () => {
        setBusy(true)
        try {
            await App.SaveHost(termix.Host.createFrom({...h, tags: splitTags(tags)}))
            if (JSON.stringify(eps) !== JSON.stringify(p.host?.webEndpoints ?? [])) {
                await App.SaveWebEndpoints(h.id, eps)
            }
            notify('success', 'Gespeichert', h.name)
            p.onSaved()
            p.onClose()
        } catch (e) {
            notify('error', 'Speichern fehlgeschlagen', errMsg(e))
        } finally {
            setBusy(false)
        }
    }

    const authLabel = h.authType === 'credential' ? 'Credential' : h.authType === 'password' ? 'Passwort'
        : h.authType === 'key' ? 'SSH-Schlüssel' : 'Keine'

    return (
        <OverlayDrawer open={!!p.host} position="end" size="medium" onOpenChange={(_, d) => !d.open && p.onClose()}>
            <DrawerHeader>
                <DrawerHeaderTitle action={
                    <Button appearance="subtle" icon={<Dismiss24Regular/>} onClick={p.onClose} aria-label="Schließen"/>
                }>
                    Host bearbeiten
                </DrawerHeaderTitle>
                <div className={s.meta}>
                    <Badge appearance="tint">ID {h.id}</Badge>
                    <Badge appearance="tint" color="informative">Anmeldung: {authLabel}</Badge>
                    <Button size="small" appearance="transparent" icon={<PlugConnected20Regular/>}
                            onClick={() => App.ConnectHost(h.id).catch(e => notify('error', 'Verbindung nicht möglich', errMsg(e)))}>
                        Verbinden
                    </Button>
                    <Button size="small" appearance="transparent" icon={<Open20Regular/>}
                            onClick={() => App.OpenInTermix(h.id)}>Webterminal</Button>
                </div>
            </DrawerHeader>
            <DrawerBody>
                <div className={s.body}>
                    <Field label="Name" required>
                        <Input value={h.name} onChange={(_, d) => set({name: d.value})}/>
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
                    <div className={s.two}>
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
                    <Field label="Ordner" hint="Unterordner mit \ trennen, z. B. Server\Linux">
                        <FolderCombobox value={h.folder} folders={p.folders} onChange={v => set({folder: v})}/>
                    </Field>
                    <Field label="Tags" hint="Kommagetrennt">
                        <Input value={tags} onChange={(_, d) => setTags(d.value)}/>
                    </Field>
                    <Field label="Notizen">
                        <Textarea value={h.notes} resize="vertical" onChange={(_, d) => set({notes: d.value})}/>
                    </Field>

                    {h.connectionType === 'rdp' && <>
                        <Divider/>
                        <Subtitle2>Remote Desktop</Subtitle2>
                        <div className={s.two}>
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
                    <Divider/>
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
                    <Caption1 className={s.dim}>
                        Passwörter, Schlüssel und weitere Termix-Einstellungen (Jump-Hosts, Proxy …) bleiben
                        beim Speichern unverändert.
                    </Caption1>
                </div>
            </DrawerBody>
            <DrawerFooter>
                <Button appearance="primary" onClick={save} disabled={busy}
                        icon={busy ? <Spinner size="tiny"/> : undefined}>Speichern</Button>
                <Button onClick={p.onClose} disabled={busy}>Abbrechen</Button>
            </DrawerFooter>
        </OverlayDrawer>
    )
}
