import {useState} from 'react'
import {
    Button,
    Dialog,
    DialogActions,
    DialogBody,
    DialogContent,
    DialogSurface,
    DialogTitle,
    Spinner,
} from '@fluentui/react-components'
import {App, errMsg, termix} from '../api'
import {useNotify} from './notify'

/** Asks once whether folders in the old notation ("A\B") may be renamed in Termix, then shows what was done. */
export default function OldFoldersDialog(p: {
    folders: termix.FolderRename[]
    onClose: () => void
    onRenamed: () => Promise<void>
}) {
    const notify = useNotify()
    const [busy, setBusy] = useState(false)
    const [problems, setProblems] = useState<termix.FolderRename[] | null>(null)
    const rename = p.folders.filter(f => !f.reason)
    const skip = p.folders.filter(f => f.reason)

    const keep = async () => {
        try {
            await App.KeepOldFolders(p.folders.map(f => f.old))
        } catch (e) {
            notify('error', 'Entscheidung nicht gespeichert', errMsg(e))
        }
        p.onClose()
    }
    const run = async () => {
        setBusy(true)
        try {
            const res = (await App.RenameOldFolders(p.folders.map(f => f.old))) ?? []
            const bad = res.filter(f => f.reason)
            const ok = res.length - bad.length
            if (ok) notify('success', `${ok} Ordner umbenannt`)
            p.onClose()
            if (bad.length) setProblems(bad)
            await p.onRenamed()
        } catch (e) {
            notify('error', 'Umbenennen fehlgeschlagen', errMsg(e))
            p.onClose()
        } finally {
            setBusy(false)
        }
    }
    const list = (fs: termix.FolderRename[], reason: boolean) => (
        <ul style={{margin: '4px 0 12px 0', paddingLeft: 20, maxHeight: 220, overflowY: 'auto'}}>
            {fs.map(f => (
                <li key={f.old}>
                    {f.old} → {f.new}
                    {reason ? <><br/>{f.reason}</> : f.parent ? ` (liegt dann im Ordner „${f.parent}“)` : ''}
                </li>
            ))}
        </ul>
    )

    if (problems) {
        return (
            <Dialog open onOpenChange={(_, d) => !d.open && setProblems(null)}>
                <DialogSurface>
                    <DialogBody>
                        <DialogTitle>Diese Ordner wurden nicht umbenannt</DialogTitle>
                        <DialogContent>{list(problems, true)}</DialogContent>
                        <DialogActions>
                            <Button appearance="primary" onClick={() => setProblems(null)}>Schließen</Button>
                        </DialogActions>
                    </DialogBody>
                </DialogSurface>
            </Dialog>
        )
    }
    return (
        <Dialog open={p.folders.length > 0} onOpenChange={(_, d) => !d.open && !busy && p.onClose()}>
            <DialogSurface>
                <DialogBody>
                    <DialogTitle>{rename.length ? 'Ordner auf die neue Schreibweise umstellen?' : 'Ordner in alter Schreibweise'}</DialogTitle>
                    <DialogContent>
                        {rename.length > 0 && <>
                            Termix trennt Unterordner inzwischen mit „ / “. Diese Ordner haben noch die alte Schreibweise
                            und werden in Termix umbenannt – auch für alle anderen, die sie sehen:
                            {list(rename, false)}
                            {rename.some(f => f.parent) && <p style={{marginTop: 0}}>
                                Liegt ein Ordner danach in einem vorhandenen Ordner, können Hosts ohne eigene Anmeldung
                                dessen Zugangsdaten übernehmen.
                            </p>}
                        </>}
                        {skip.length > 0 && <>Diese Ordner bleiben unverändert:{list(skip, true)}</>}
                    </DialogContent>
                    <DialogActions>
                        <Button appearance={rename.length ? 'secondary' : 'primary'} onClick={keep} disabled={busy}>
                            {rename.length ? 'So lassen' : 'Verstanden'}
                        </Button>
                        {rename.length > 0 && (
                            <Button appearance="primary" onClick={run} disabled={busy} icon={busy ? <Spinner size="tiny"/> : undefined}>
                                Umbenennen
                            </Button>
                        )}
                    </DialogActions>
                </DialogBody>
            </DialogSurface>
        </Dialog>
    )
}
