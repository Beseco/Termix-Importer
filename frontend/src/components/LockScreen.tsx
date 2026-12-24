import {useCallback, useEffect, useRef, useState} from 'react'
import {createPortal} from 'react-dom'
import {Body1, Button, Caption1, FluentProvider, makeStyles, MessageBar, MessageBarBody, Spinner, Title2, tokens} from '@fluentui/react-components'
import {Fingerprint24Regular, LockClosed48Regular, Person24Regular} from '@fluentui/react-icons'
import {App, errMsg} from '../api'
import {lockLayer} from '../lib/lockLayer'
import {applock} from '../../wailsjs/go/models'
import logo from '../assets/logo.png'

const useStyles = makeStyles({
    screen: {
        position: 'fixed', inset: 0,
        display: 'grid', placeItems: 'center',
        backgroundColor: tokens.colorNeutralBackground2,
    },
    card: {
        width: '400px', padding: '36px 32px 28px', borderRadius: tokens.borderRadiusXLarge,
        backgroundColor: tokens.colorNeutralBackground1, boxShadow: tokens.shadow28,
        display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '14px', textAlign: 'center',
    },
    brand: {display: 'flex', alignItems: 'center', gap: '10px', fontWeight: tokens.fontWeightSemibold},
    lock: {color: tokens.colorBrandForeground1},
    dim: {color: tokens.colorNeutralForeground3},
    full: {width: '100%'},
})

const REASON: Record<string, string> = {
    start: 'Bitte bestätigen Sie Ihre Identität.',
    session: 'Gesperrt, weil Windows gesperrt wurde',
    idle: 'Gesperrt nach längerer Inaktivität',
    manual: 'Manuell gesperrt',
}

export default function LockScreen(p: { state: applock.State }) {
    const s = useStyles()
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const [wait, setWait] = useState(p.state.waitSecs)
    const autoTried = useRef(false)

    useEffect(() => setWait(p.state.waitSecs), [p.state.waitSecs])
    useEffect(() => {
        if (wait <= 0) return
        const t = window.setTimeout(() => setWait(w => w - 1), 1000)
        return () => window.clearTimeout(t)
    }, [wait])

    const unlock = useCallback(async (password = false) => {
        setBusy(true)
        setError('')
        try {
            await (password ? App.UnlockWithPassword() : App.Unlock())
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy(false)
        }
    }, [])

    // At program start ask right away; after an automatic lock only on request,
    // so no dialog pops up while nobody is at the PC.
    useEffect(() => {
        if (p.state.reason === 'start' && !autoTried.current) {
            autoTried.current = true
            unlock()
        }
    }, [p.state.reason, unlock])

    useEffect(() => {
        const onKey = (e: KeyboardEvent) => {
            // A focused button handles Enter itself (otherwise both unlock ways would start).
            if ((e.target as HTMLElement).closest?.('button')) return
            if (e.key === 'Enter' && !busy && wait <= 0) unlock()
        }
        window.addEventListener('keydown', onKey)
        return () => window.removeEventListener('keydown', onKey)
    }, [busy, wait, unlock])

    const hello = p.state.method === 'hello'
    const since = p.state.since ? new Date(p.state.since).toLocaleTimeString('de-DE', {hour: '2-digit', minute: '2-digit'}) : ''

    return createPortal(
        <FluentProvider><div className={s.screen} role="dialog" aria-modal="true" aria-label="Raxoon gesperrt">
            <div className={s.card}>
                <div className={s.brand}><img src={logo} alt="" width={24} height={24}/>Raxoon</div>
                <LockClosed48Regular className={s.lock}/>
                <Title2>Gesperrt</Title2>
                <Body1 className={s.dim}>
                    {REASON[p.state.reason] ?? ''}{since && p.state.reason !== 'start' ? ` (seit ${since} Uhr)` : ''}{p.state.reason !== 'start' ? '.' : ''}
                </Body1>
                {error && (
                    <MessageBar intent="error" className={s.full}><MessageBarBody>{error}</MessageBarBody></MessageBar>
                )}
                <Button appearance="primary" size="large" className={s.full} disabled={busy || wait > 0}
                        icon={busy ? <Spinner size="tiny"/> : hello ? <Fingerprint24Regular/> : <Person24Regular/>}
                        onClick={() => unlock()}>
                    {wait > 0 ? `Bitte ${wait} s warten`
                        : hello ? 'Mit Windows Hello entsperren' : 'Mit Windows-Anmeldung entsperren'}
                </Button>
                {hello && (
                    <Button appearance="subtle" size="small" disabled={busy || wait > 0}
                            onClick={() => unlock(true)}>
                        Stattdessen mit Windows-Kennwort entsperren
                    </Button>
                )}
                <Caption1 className={s.dim}>
                    {hello ? 'PIN, Fingerabdruck oder Gesichtserkennung wie bei der Windows-Anmeldung. In einer Remotedesktop-Sitzung wird das Windows-Kennwort abgefragt.'
                        : 'Ihr Windows-Kennwort wird von Windows geprüft und nicht gespeichert.'}
                    {' '}Offene Sitzungen laufen im Hintergrund weiter.
                </Caption1>
            </div>
        </div></FluentProvider>,
        lockLayer,
    )
}
