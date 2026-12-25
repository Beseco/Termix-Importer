import {useState} from 'react'
import {Button, Caption1, Field, Input, makeStyles, MessageBar, MessageBarBody, Spinner, Textarea, tokens} from '@fluentui/react-components'
import {Delete20Regular, FolderOpen20Regular} from '@fluentui/react-icons'
import {App, errMsg, logins} from '../api'
import {useNotify} from './notify'

const useStyles = makeStyles({
    root: {display: 'flex', flexDirection: 'column', gap: '10px', minWidth: 0},
    row: {display: 'flex', flexWrap: 'wrap', gap: '8px', alignItems: 'center'},
    print: {fontFamily: tokens.fontFamilyMonospace, overflowWrap: 'anywhere', minWidth: 0},
    text: {'& textarea': {fontFamily: tokens.fontFamilyMonospace, fontSize: tokens.fontSizeBase200}},
})

/**
 * The SSH key of a saved login profile. A stored key is never shown again, only
 * its type and fingerprint; what was pasted is dropped as soon as it is stored.
 */
export default function LoginKey({profile: p, onChanged}: {profile: logins.Profile; onChanged: () => Promise<void>}) {
    const s = useStyles()
    const notify = useNotify()
    const [editing, setEditing] = useState(false)
    const [asking, setAsking] = useState(false)
    const [busy, setBusy] = useState(false)
    const [text, setText] = useState('')
    const [file, setFile] = useState('')
    const [pass, setPass] = useState('')
    const [error, setError] = useState('')

    const reset = () => {
        setEditing(false)
        setAsking(false)
        setText('')
        setFile('')
        setPass('')
        setError('')
    }
    const run = async (f: () => Promise<void>) => {
        setBusy(true)
        setError('')
        try {
            await f()
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy(false)
        }
    }
    const pick = () => run(async () => {
        const path = await App.PickLoginKeyFile()
        if (!path) return
        setFile(path)
        setText('')
    })
    const save = () => run(async () => {
        await App.SetLoginKey(p.name, file ? '' : text, file, pass)
        reset()
        notify('success', 'SSH-Schlüssel verschlüsselt gespeichert', p.name)
        await onChanged()
    })
    const remove = () => run(async () => {
        await App.DeleteLoginKey(p.name)
        reset()
        notify('success', 'SSH-Schlüssel entfernt', p.name)
        await onChanged()
    })

    const problem = error && <MessageBar intent="error" layout="multiline"><MessageBarBody>{error}</MessageBarBody></MessageBar>

    if (p.hasSecret && !editing) return (
        <div className={s.root}>
            {p.keyType
                ? <div className={s.row}><strong>{p.keyType}</strong><span className={s.print}>{p.keyFingerprint}</span></div>
                : <MessageBar intent="warning" layout="multiline"><MessageBarBody>
                    Der gespeicherte SSH-Schlüssel ist auf diesem PC nicht lesbar. Bitte ersetzen.
                </MessageBarBody></MessageBar>}
            {problem}
            {asking
                ? <div className={s.row}>
                    <span>Schlüssel wirklich aus Raxoon entfernen?</span>
                    <Button disabled={busy} onClick={remove}>Ja, entfernen</Button>
                    <Button disabled={busy} onClick={reset}>Abbrechen</Button>
                </div>
                : <div className={s.row}>
                    <Button onClick={() => setEditing(true)}>Ersetzen</Button>
                    <Button icon={<Delete20Regular/>} onClick={() => setAsking(true)}>Entfernen</Button>
                </div>}
        </div>
    )
    return (
        <div className={s.root}>
            {file
                ? <div className={s.row}>
                    <span className={s.print}>{file}</span>
                    <Button size="small" disabled={busy} onClick={() => setFile('')}>Doch einfügen</Button>
                </div>
                : <Field label="Privater SSH-Schlüssel" hint="Hier einfügen oder die Schlüsseldatei wählen (OpenSSH- oder PEM-Format).">
                    <Textarea className={s.text} rows={5} value={text} disabled={busy} spellCheck={false} autoComplete="off"
                              placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" onChange={(_, d) => setText(d.value)}/>
                </Field>}
            <Field label="Passphrase des Schlüssels (falls vorhanden)" hint="Wird zusammen mit dem Schlüssel verschlüsselt gespeichert.">
                <Input type="password" value={pass} disabled={busy} autoComplete="new-password" onChange={(_, d) => setPass(d.value)}/>
            </Field>
            {problem}
            <div className={s.row}>
                <Button icon={<FolderOpen20Regular/>} disabled={busy} onClick={pick}>Datei wählen…</Button>
                <Button appearance="primary" icon={busy ? <Spinner size="tiny"/> : undefined} disabled={busy || !(file || text.trim())} onClick={save}>Schlüssel speichern</Button>
                {(editing || text || file || pass) && <Button disabled={busy} onClick={reset}>Abbrechen</Button>}
            </div>
            <Caption1>Der Schlüssel bleibt verschlüsselt auf diesem PC. Raxoon zeigt ihn nach dem Speichern nicht mehr an, die ursprüngliche Datei bleibt unverändert.</Caption1>
        </div>
    )
}
