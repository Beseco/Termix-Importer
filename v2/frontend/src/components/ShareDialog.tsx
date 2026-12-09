import {useEffect, useState} from 'react'
import {
    Button, Checkbox, Dialog, DialogActions, DialogBody, DialogContent, DialogSurface, DialogTitle, Spinner, Text,
} from '@fluentui/react-components'
import {App, errMsg, termix} from '../api'

/** Shares hosts with Termix roles (the same share the import uses). */
export default function ShareDialog(p: {
    ids: number[] | null
    onDone: (done: number, failed: number, firstError: string) => void
    onClose: () => void
}) {
    const [roles, setRoles] = useState<termix.Role[] | null>(null)
    const [error, setError] = useState('')
    const [chosen, setChosen] = useState<Set<number>>(new Set())
    const [busy, setBusy] = useState(false)
    useEffect(() => {
        if (!p.ids) return
        setRoles(null)
        setError('')
        setChosen(new Set())
        App.ListRoles().then(r => setRoles(r ?? [])).catch(e => setError(errMsg(e)))
    }, [p.ids])
    const run = async () => {
        setBusy(true)
        try {
            const r = await App.ShareHosts(p.ids ?? [], [...chosen])
            p.onDone(r.done, r.failed, r.firstError)
            p.onClose()
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy(false)
        }
    }
    return (
        <Dialog open={!!p.ids} onOpenChange={(_, d) => !d.open && !busy && p.onClose()}>
            <DialogSurface style={{maxWidth: 480}}>
                <DialogBody>
                    <DialogTitle>{p.ids?.length ?? 0} Host(s) freigeben</DialogTitle>
                    <DialogContent style={{display: 'flex', flexDirection: 'column', gap: 4}}>
                        <Text>Alle Mitglieder der gewählten Termix-Rollen sehen diese Hosts danach in ihrem Explorer.
                            Freigaben entfernst du in der Termix-Weboberfläche.</Text>
                        {error && <Text style={{color: '#c42b1c'}}>{error}</Text>}
                        {!roles && !error && <Spinner size="tiny" label="Rollen werden geladen …"/>}
                        {roles?.length === 0 && <Text>In Termix sind keine Rollen angelegt.</Text>}
                        {roles?.map(r => (
                            <Checkbox key={r.id} label={r.displayName || r.name} checked={chosen.has(r.id)}
                                      onChange={(_, d) => setChosen(c => {
                                          const n = new Set(c)
                                          if (d.checked) n.add(r.id)
                                          else n.delete(r.id)
                                          return n
                                      })}/>
                        ))}
                    </DialogContent>
                    <DialogActions>
                        <Button appearance="secondary" onClick={p.onClose} disabled={busy}>Abbrechen</Button>
                        <Button appearance="primary" onClick={run} disabled={busy || !chosen.size}
                                icon={busy ? <Spinner size="tiny"/> : undefined}>Freigeben</Button>
                    </DialogActions>
                </DialogBody>
            </DialogSurface>
        </Dialog>
    )
}
