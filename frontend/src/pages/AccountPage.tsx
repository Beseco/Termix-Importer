import {useCallback, useEffect, useState} from 'react'
import {Badge, Button, Field, Input, MessageBar, MessageBarBody, Spinner, Text} from '@fluentui/react-components'
import {Key20Regular} from '@fluentui/react-icons'
import {App, errMsg} from '../api'
import {Page, Section} from '../components/layout'
import {useNotify} from '../components/notify'
import LoginProfiles from '../components/LoginProfiles'
import {call, CMe} from '../lib/central'

/** Same minimum as the Zentrale (internal/zentrale minPasswordLen). */
export const MIN_PASSWORD_LEN = 10

/** Pure: what is wrong with the entered passwords ('' = fine). Tested via the build's type check and the Go side. */
export function passwordProblem(old: string, pw: string, again: string): string {
    if (!old) return ''
    if (pw && [...pw].length < MIN_PASSWORD_LEN) return `Das neue Passwort braucht mindestens ${MIN_PASSWORD_LEN} Zeichen.`
    if (pw && pw === old) return 'Das neue Passwort muss sich vom bisherigen unterscheiden.'
    if (again && pw !== again) return 'Die beiden neuen Passwörter sind nicht gleich.'
    return ''
}

const Row = (p: { label: string; children: React.ReactNode }) => (
    <div style={{display: 'flex', gap: 12, flexWrap: 'wrap'}}>
        <Text style={{width: 160, opacity: 0.7}}>{p.label}</Text>
        <Text>{p.children}</Text>
    </div>
)

function PasswordForm() {
    const notify = useNotify()
    const [old, setOld] = useState('')
    const [pw, setPw] = useState('')
    const [again, setAgain] = useState('')
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const problem = passwordProblem(old, pw, again)
    const ready = !!old && [...pw].length >= MIN_PASSWORD_LEN && pw === again && !problem
    const submit = async () => {
        setBusy(true)
        setError('')
        try {
            await App.CentralChangePassword(old, pw)
            setOld('')
            setPw('')
            setAgain('')
            notify('success', 'Passwort geändert', 'Ab sofort gilt das neue Passwort. Du bleibst angemeldet.')
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy(false)
        }
    }
    return (
        <form style={{display: 'flex', flexDirection: 'column', gap: 10, maxWidth: 360}} onSubmit={e => {
            e.preventDefault()
            if (ready) submit()
        }}>
            <Field label="Bisheriges Passwort" required>
                <Input type="password" value={old} onChange={(_, d) => setOld(d.value)} autoComplete="current-password"/>
            </Field>
            <Field label="Neues Passwort" required hint={`Mindestens ${MIN_PASSWORD_LEN} Zeichen`}>
                <Input type="password" value={pw} onChange={(_, d) => setPw(d.value)} autoComplete="new-password"/>
            </Field>
            <Field label="Neues Passwort wiederholen" required validationState={problem ? 'error' : 'none'} validationMessage={problem || undefined}>
                <Input type="password" value={again} onChange={(_, d) => setAgain(d.value)} autoComplete="new-password"/>
            </Field>
            {error && <MessageBar intent="error"><MessageBarBody>{error}</MessageBarBody></MessageBar>}
            <div><Button type="submit" appearance="primary" icon={busy ? <Spinner size="tiny"/> : <Key20Regular/>} disabled={busy || !ready}>Passwort ändern</Button></div>
        </form>
    )
}

/** „Mein Konto“: personal things of the signed-in user (account, password, login profiles). */
export default function AccountPage(p: { onSignedOut: () => void }) {
    const [me, setMe] = useState<CMe | null>(null)
    const [state, setState] = useState<'loading' | 'ok' | 'none'>('loading')
    const load = useCallback(() => {
        setState('loading')
        call<CMe>('GET', 'me').then(m => {
            setMe(m)
            setState('ok')
        }).catch(() => setState('none'))
    }, [])
    useEffect(load, [load])
    const signOut = async () => {
        await App.CentralLogout()
        p.onSignedOut()
    }
    const ad = me?.login === 'ldap'
    const own = me?.login === 'passwort'
    return (
        <Page title="Mein Konto" scroll
              subtitle="Gilt für dein Konto – und für deinen Windows-Benutzer auf diesem PC (Anmeldeprofile). Einstellungen dieses Programms stehen unter „Einstellungen“.">
            <Section title="Angemeldet als" description="Dein Konto an der Zentrale. Gruppen und Rolle legt ein Admin der Zentrale fest (nur lesen).">
                {state === 'loading' && <Spinner size="tiny"/>}
                {state === 'none' && <MessageBar intent="info"><MessageBarBody>
                    Du bist an keiner Zentrale angemeldet. Konto und Passwort gibt es nur mit der Zentrale (Einstellungen → Speicherort). Deine Anmeldeprofile findest du weiter unten.
                </MessageBarBody></MessageBar>}
                {me && state === 'ok' && <>
                    <Row label="Konto">{me.account}</Row>
                    <Row label="Rolle">{me.admin ? <Badge appearance="tint" color="brand">Admin der Zentrale</Badge> : 'Benutzer'}</Row>
                    <Row label="Anmeldeweg">{ad ? 'Windows-/AD-Konto' : own ? 'Eigenes Passwort der Zentrale' : 'Geräteschlüssel dieses PCs'}</Row>
                    <Row label="Meine Gruppen">{me.groups?.length ? me.groups.join(', ') : 'keine'}</Row>
                    <div style={{display: 'flex', gap: 8}}>
                        <Button onClick={signOut}>Abmelden</Button>
                        <Button appearance="subtle" onClick={async () => { await App.CentralLogout(); p.onSignedOut() }}>Als anderer Benutzer anmelden</Button>
                    </div>
                </>}
            </Section>
            {state === 'ok' && (ad || own) && (
                <Section title="Passwort ändern" description="Gilt für dein Konto an der Zentrale.">
                    {ad
                        ? <MessageBar intent="info"><MessageBarBody>
                            Dein Passwort ist dein Windows-/AD-Passwort und wird dort geändert (Strg+Alt+Entf → Kennwort ändern).
                        </MessageBarBody></MessageBar>
                        : <PasswordForm/>}
                </Section>
            )}
            <Section title="Anmeldeprofile"
                     description="Gilt für deinen Windows-Benutzer auf diesem PC. Deine persönlichen Standard-Anmeldungen, z. B. „Tier 3“ oder „Tier 0“. Am Host wird in Termix nur der Profilname gewählt – jeder Kollege verbindet dann mit seinem eigenen Profil gleichen Namens. Profile liegen nur auf diesem PC, Passwörter nur in der Windows-Anmeldeinformationsverwaltung, SSH-Schlüssel nur verschlüsselt in Raxoon, nie in Termix.">
                <LoginProfiles/>
            </Section>
        </Page>
    )
}
