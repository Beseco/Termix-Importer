import {useState} from 'react'
import {Button, Field, Input, makeStyles, MessageBar, MessageBarBody, MessageBarTitle, tokens} from '@fluentui/react-components'
import {LockClosed20Regular} from '@fluentui/react-icons'
import {App, errMsg} from '../api'

const useStyles = makeStyles({
    form: {display: 'flex', gap: tokens.spacingHorizontalM, alignItems: 'flex-end', flexWrap: 'wrap', marginTop: tokens.spacingVerticalS},
})

// Anmeldung an der Zentrale mit Konto und Passwort (eigenes Passwort oder AD).
// Das Passwort wird nicht gespeichert; nach Ablauf der Sitzung fragt die Seite erneut.
export function CentralLoginBar(p: { method: string; account: string; className?: string; onDone: () => void }) {
    const s = useStyles()
    const [account, setAccount] = useState(p.account)
    const [password, setPassword] = useState('')
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const ad = p.method === 'ldap'
    const submit = async () => {
        setBusy(true)
        setError('')
        try {
            await App.CentralLogin(account, password)
            setPassword('')
            p.onDone()
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy(false)
        }
    }
    return (
        <MessageBar intent="info" className={p.className} icon={<LockClosed20Regular/>} layout="multiline">
            <MessageBarBody>
                <MessageBarTitle>Anmeldung an der Zentrale</MessageBarTitle>
                {ad ? 'Bitte mit dem Windows-Konto (AD) anmelden. Freigaben kommen aus den AD-Gruppen.'
                    : 'Bitte mit dem Konto und dem Passwort anmelden, das der Verwalter der Zentrale vergeben hat.'}
                <form className={s.form} onSubmit={e => {
                    e.preventDefault()
                    submit()
                }}>
                    <Field label="Konto">
                        <Input value={account} onChange={(_, d) => setAccount(d.value)} autoComplete="username"/>
                    </Field>
                    <Field label="Passwort" validationMessage={error || undefined}>
                        <Input type="password" value={password} onChange={(_, d) => setPassword(d.value)} autoComplete="current-password" autoFocus/>
                    </Field>
                    <Button type="submit" appearance="primary" disabled={busy || !account || !password}>Anmelden</Button>
                </form>
            </MessageBarBody>
        </MessageBar>
    )
}
