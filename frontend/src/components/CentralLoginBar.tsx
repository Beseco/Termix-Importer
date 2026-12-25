import {useEffect, useState} from 'react'
import {Button, Checkbox, Field, Input, makeStyles, MessageBar, MessageBarBody, MessageBarTitle, tokens} from '@fluentui/react-components'
import {LockClosed20Regular} from '@fluentui/react-icons'
import {App, errMsg} from '../api'

const useStyles = makeStyles({
    form: {display: 'flex', gap: tokens.spacingHorizontalM, alignItems: 'flex-end', flexWrap: 'wrap', marginTop: tokens.spacingVerticalS},
})

// Anmeldung an der Zentrale mit Konto und Passwort (eigenes Passwort oder AD).
// Das Passwort wird nie gespeichert; nach Ablauf der Sitzung fragt die Seite erneut. „Angemeldet bleiben“
// gibt es nur mit App-Sperre und wenn die Zentrale es erlaubt (rememberDays > 0).
export function CentralLoginBar(p: { changeRequired: boolean; method: string; account: string; rememberDays: number; className?: string; onDone: () => Promise<void> }) {
    const s = useStyles()
    const [account, setAccount] = useState(p.account)
    const [password, setPassword] = useState('')
    const [remember, setRemember] = useState(false)
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const [start, setStart] = useState('')
    // Auch beim Abmelden über die Verbindungsanzeige das Startpasswort verwerfen.
    useEffect(() => {
        if (!p.changeRequired) setStart('')
    }, [p.changeRequired])
    const ad = p.method === 'ldap'
    const submit = async () => {
        setBusy(true)
        setError('')
        try {
            await App.CentralLogin(account, password, remember && p.rememberDays > 0)
            setStart(ad ? '' : password)
            setPassword('')
            await p.onDone()
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy(false)
        }
    }
    if (p.changeRequired) {
        return <FirstPassword className={p.className} start={start} onDone={async () => {
            setStart('')
            await p.onDone()
        }}/>
    }
    return (
        <MessageBar intent="info" className={p.className} icon={<LockClosed20Regular/>} layout="multiline">
            <MessageBarBody>
                <MessageBarTitle>Anmeldung an der Zentrale</MessageBarTitle>
                {ad ? 'Bitte mit dem Windows-Konto (AD) anmelden. Freigaben kommen aus den AD-Gruppen.'
                    : 'Bitte mit dem Konto und dem Passwort anmelden, das ein Admin der Zentrale vergeben hat.'}
                <form className={s.form} onSubmit={e => {
                    e.preventDefault()
                    submit()
                }}>
                    <Field label="Konto">
                        <Input value={account} onChange={(_, d) => setAccount(d.value)} autoComplete="username"/>
                    </Field>
                    <Field label="Passwort" validationMessage={error || undefined}>
                        <Input type="password" value={password} onChange={(_, d) => setPassword(d.value)} autoComplete="off" autoFocus/>
                    </Field>
                    <Button type="submit" appearance="primary" disabled={busy || !account || !password}>Anmelden</Button>
                </form>
                {p.rememberDays > 0 && (
                    <Checkbox checked={remember} onChange={(_, d) => setRemember(!!d.checked)}
                              label={`Angemeldet bleiben (${p.rememberDays === 1 ? '1 Tag' : `${p.rememberDays} Tage`}): Nach einem Neustart genügt das Entsperren von Raxoon.`}/>
                )}
            </MessageBarBody>
        </MessageBar>
    )
}

function FirstPassword(p: {start: string; className?: string; onDone: () => Promise<void>}) {
    const s = useStyles()
    const [old, setOld] = useState(p.start)
    const [next, setNext] = useState('')
    const [repeat, setRepeat] = useState('')
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const invalid = Array.from(next).length < 10 ? 'Bitte mindestens 10 Zeichen eingeben.'
        : next === old ? 'Bitte ein anderes Passwort als das Startpasswort wählen.' : ''
    const mismatch = next !== repeat
    const finish = async (logout: boolean) => {
        if (busy) return
        setBusy(true)
        setError('')
        try {
            if (logout) await App.CentralLogout()
            else await App.CentralChangePassword(old, next)
            setOld('')
            setNext('')
            setRepeat('')
            await p.onDone()
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy(false)
        }
    }
    return (
        <MessageBar intent="info" className={p.className} icon={<LockClosed20Regular/>} layout="multiline">
            <MessageBarBody>
                <MessageBarTitle>Eigenes Passwort festlegen</MessageBarTitle>
                Wähle mindestens 10 Zeichen. Danach erscheint die Serverliste.
                <form className={s.form} onChange={() => setError('')} onSubmit={e => {
                    e.preventDefault()
                    if (old && !invalid && !mismatch) finish(false)
                }}>
                    {!p.start && <Field label="Startpasswort">
                        <Input type="password" autoComplete="off" autoFocus value={old} onChange={(_, d) => setOld(d.value)}/>
                    </Field>}
                    <Field label="Neues Passwort" validationMessage={(next && invalid) || error || undefined}>
                        <Input type="password" autoComplete="new-password" autoFocus={!!p.start} value={next} onChange={(_, d) => setNext(d.value)}/>
                    </Field>
                    <Field label="Neues Passwort wiederholen" validationMessage={repeat && mismatch ? 'Die Passwörter stimmen nicht überein.' : undefined}>
                        <Input type="password" autoComplete="new-password" value={repeat} onChange={(_, d) => setRepeat(d.value)}/>
                    </Field>
                    <Button type="submit" appearance="primary" disabled={busy || !old || !!invalid || mismatch}>Passwort speichern</Button>
                    <Button type="button" disabled={busy} onClick={() => finish(true)}>Abmelden</Button>
                </form>
            </MessageBarBody>
        </MessageBar>
    )
}
