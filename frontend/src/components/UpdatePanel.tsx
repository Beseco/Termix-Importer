import {useEffect, useState} from 'react'
import {
    Button,
    Caption1,
    Link,
    MessageBar,
    MessageBarActions,
    MessageBarBody,
    MessageBarTitle,
    ProgressBar,
    Spinner,
} from '@fluentui/react-components'
import {ArrowDownload20Regular, Dismiss20Regular} from '@fluentui/react-icons'
import {App, errMsg, EventsOn} from '../api'
import {update} from '../../wailsjs/go/models'
import {BrowserOpenURL} from '../../wailsjs/runtime/runtime'

/** Download + restart with a progress bar. */
export function useApplyUpdate() {
    const [busy, setBusy] = useState(false)
    const [progress, setProgress] = useState<number | undefined>(undefined)
    const [error, setError] = useState('')
    useEffect(() => EventsOn('update:progress', (done: number, total: number) =>
        setProgress(total > 0 ? done / total : undefined)), [])
    const apply = async () => {
        setBusy(true)
        setError('')
        try {
            await App.ApplyUpdate() // the app restarts on success
        } catch (e) {
            setError(errMsg(e))
            setBusy(false)
        }
    }
    return {busy, progress, error, apply}
}

/** Banner shown when the start-up check found a newer version. */
export function UpdateBanner() {
    const [rel, setRel] = useState<update.Release | null>(null)
    const [hidden, setHidden] = useState(false)
    const u = useApplyUpdate()
    useEffect(() => EventsOn('update:available', (r: update.Release) => setRel(r)), [])
    if (!rel || hidden) return null
    return (
        <MessageBar intent="info" style={{margin: '8px 12px 0 12px'}}>
            <MessageBarBody>
                <MessageBarTitle>Raxoon {rel.version} ist verfügbar</MessageBarTitle>
                {u.error || (u.busy ? 'Wird heruntergeladen … Der Explorer startet danach neu.' : 'Offene Sitzungen werden beim Aktualisieren beendet.')}
                {u.busy && <ProgressBar value={u.progress} style={{marginTop: 6}}/>}
            </MessageBarBody>
            <MessageBarActions containerAction={
                <Button appearance="transparent" icon={<Dismiss20Regular/>} aria-label="Ausblenden" onClick={() => setHidden(true)}/>
            }>
                <Button appearance="primary" size="small" disabled={u.busy}
                        icon={u.busy ? <Spinner size="extra-tiny"/> : <ArrowDownload20Regular/>} onClick={u.apply}>
                    Jetzt aktualisieren
                </Button>
            </MessageBarActions>
        </MessageBar>
    )
}

/** Version, update check and installation — for the settings page. */
export function UpdateSettings() {
    const [info, setInfo] = useState<import('../../wailsjs/go/models').main.UpdateInfo | null>(null)
    const [checking, setChecking] = useState(false)
    const [installing, setInstalling] = useState(false)
    const [installError, setInstallError] = useState('')
    const u = useApplyUpdate()

    const check = async () => {
        setChecking(true)
        try {
            setInfo(await App.CheckUpdate())
        } finally {
            setChecking(false)
        }
    }
    useEffect(() => {
        check()
    }, [])

    const install = async () => {
        setInstalling(true)
        setInstallError('')
        try {
            await App.Install() // restarts from the install location
        } catch (e) {
            setInstallError(errMsg(e))
            setInstalling(false)
        }
    }

    return (
        <div style={{display: 'flex', flexDirection: 'column', gap: 10}}>
            <Caption1>
                Installierte Version: <b>{info?.current ?? '…'}</b>
                {info && (info.installed ? ` · installiert in ${info.installDir}` : ' · nicht installiert (läuft aus dem Download-Ordner)')}
            </Caption1>
            {info?.error && <MessageBar intent="warning"><MessageBarBody>{info.error}</MessageBarBody></MessageBar>}
            {info?.available ? (
                <MessageBar intent="info">
                    <MessageBarBody>
                        <MessageBarTitle>Version {info.available.version} verfügbar</MessageBarTitle>
                        {u.error || info.available.notes?.split('\n')[0] || ''}
                        {u.busy && <ProgressBar value={u.progress} style={{marginTop: 6}}/>}
                    </MessageBarBody>
                    <MessageBarActions>
                        <Button appearance="primary" size="small" disabled={u.busy} onClick={u.apply}
                                icon={u.busy ? <Spinner size="extra-tiny"/> : <ArrowDownload20Regular/>}>Aktualisieren</Button>
                    </MessageBarActions>
                </MessageBar>
            ) : info && !info.error && <Caption1>Sie verwenden die aktuelle Version.</Caption1>}
            <div style={{display: 'flex', gap: 8, flexWrap: 'wrap'}}>
                <Button disabled={checking} icon={checking ? <Spinner size="extra-tiny"/> : undefined} onClick={check}>
                    Nach Updates suchen
                </Button>
                {info && !info.installed && (
                    <Button disabled={installing} onClick={install}
                            icon={installing ? <Spinner size="extra-tiny"/> : undefined}>
                        Installieren (Startmenü, ohne Adminrechte)
                    </Button>
                )}
            </div>
            <Caption1>
                Die VNC-Anzeige nutzt noVNC (Mozilla Public License 2.0),{' '}
                <Link inline onClick={() => BrowserOpenURL('https://github.com/novnc/noVNC/tree/v1.7.0')}>Quelltext und Lizenz</Link>.
            </Caption1>
            {installError && <MessageBar intent="error"><MessageBarBody>{installError}</MessageBarBody></MessageBar>}
        </div>
    )
}
