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
import {Dismiss24Regular, Open20Regular, PlugConnected20Regular} from '@fluentui/react-icons'
import {App, CONNECTION_LABEL, errMsg, Host, splitTags, termix} from '../api'
import {FolderCombobox} from './dialogs'
import {useNotify} from './notify'

const useStyles = makeStyles({
    body: {display: 'flex', flexDirection: 'column', gap: '14px', paddingBottom: '16px'},
    two: {display: 'grid', gridTemplateColumns: '1fr 120px', gap: '12px'},
    meta: {display: 'flex', gap: '6px', flexWrap: 'wrap', alignItems: 'center'},
    dim: {color: tokens.colorNeutralForeground3},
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

    useEffect(() => {
        setH(p.host ? termix.Host.createFrom(p.host) : null)
        setTags(p.host?.tags?.join(', ') ?? '')
    }, [p.host])

    if (!h) return null
    const set = (patch: Partial<Host>) => setH(termix.Host.createFrom({...h, ...patch}))

    const save = async () => {
        setBusy(true)
        try {
            await App.SaveHost(termix.Host.createFrom({...h, tags: splitTags(tags)}))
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
