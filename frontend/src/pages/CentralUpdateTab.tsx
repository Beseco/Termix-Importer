import {useCallback, useEffect, useState, useSyncExternalStore} from 'react'
import {Button, Caption1, MessageBar, MessageBarActions, MessageBarBody, MessageBarTitle, ProgressBar, Spinner, Text} from '@fluentui/react-components'
import {ArrowUpload20Regular} from '@fluentui/react-icons'
import {App, errMsg, EventsOn, formatDate, main} from '../api'
import {Section} from '../components/layout'
import {ConfirmDialog} from '../components/dialogs'
import {useNotify} from '../components/notify'
import {centralChanged} from '../lib/central'

/** The running or last update. Kept outside the component: it goes on when the user leaves the tab or Raxoon locks. */
interface Progress {
    from: string
    to: string
    percent: number // 100 = uploaded, the Zentrale is switching
    result?: main.CentralUpdateResult
    error?: string
}
let progress: Progress | null = null
const listeners = new Set<() => void>()
const setProgress = (p: Progress | null) => {
    progress = p
    listeners.forEach(f => f())
}
const subscribe = (f: () => void) => {
    listeners.add(f)
    return () => {
        listeners.delete(f)
    }
}

/** Pure: how the end of an update is told. */
export function outcomeText(p: { from: string; to: string }, r: { ok: boolean; version: string; message: string }): { title: string; text: string } {
    if (r.ok) return {title: `Die Zentrale läuft jetzt mit Version ${r.version}`, text: 'Alle Daten sind übernommen.'}
    return {
        title: `Das Update auf ${p.to} hat nicht geklappt`,
        text: r.message || `Die Zentrale läuft mit Version ${r.version} weiter, die Daten sind unverändert. Den Grund zeigt diese Seite nach dem Anmelden.`,
    }
}

export default function CentralUpdateTab(p: { onLogin: () => void; onDone: () => void; onVersion: () => void }) {
    const notify = useNotify()
    const run = useSyncExternalStore(subscribe, () => progress)
    const [state, setState] = useState<main.CentralUpdateState | null>(null)
    const [error, setError] = useState('')
    const [offer, setOffer] = useState<main.CentralUpdateOffer | null>(null)
    const [asking, setAsking] = useState(false) // offer stays while the dialog fades out
    const [checking, setChecking] = useState(false)
    const running = !!run && !run.result && !run.error

    const load = useCallback(() => {
        setError('')
        App.CentralUpdateStatus().then(setState).catch(e => setError(errMsg(e)))
    }, [])
    useEffect(() => {
        if (!running && !run?.result?.loginNeeded) load()
    }, [load, running, run])

    const choose = async () => {
        setChecking(true)
        setProgress(null)
        try {
            const o = await App.CentralUpdateChoose()
            if (o.version) {
                setOffer(o)
                setAsking(true)
            }
        } catch (e) {
            setProgress({from: '', to: '', percent: 0, error: errMsg(e)})
        } finally {
            setChecking(false)
        }
    }

    const start = async (o: main.CentralUpdateOffer) => {
        const base = {from: o.current, to: o.version}
        setProgress({...base, percent: 0})
        const off = EventsOn('central:update', (percent: number) => setProgress({...base, percent}))
        try {
            const result = await App.CentralUpdateStart(o.version)
            setProgress({...base, percent: 100, result})
            notify(result.ok ? 'success' : 'error', outcomeText(base, result).title)
            if (result.loginNeeded) p.onVersion()
            else {
                centralChanged()
                p.onDone()
            }
        } catch (e) {
            setProgress({...base, percent: 0, error: errMsg(e)})
            notify('error', 'Update der Zentrale', errMsg(e))
        } finally {
            off()
        }
    }

    const done = run?.result && outcomeText(run, run.result)
    const last = state?.lastTo && !run?.result ? state : null
    const canChoose = !!state?.supported && state.ready && !state.busy && !running && !checking && !run?.result?.loginNeeded
    return (<>
        <Section title="Zentrale aktualisieren"
                 description="Mit dem Update-Paket einer neuen Version, ohne Internet und ohne Befehle am Server.">
            {state?.version && <Text>Die Zentrale läuft mit Version <b>{run?.result?.version || state.version}</b>.</Text>}
            {!state && !error && !running && !run?.result?.loginNeeded && <Spinner size="tiny" label="Stand wird gelesen …" labelPosition="after"/>}
            {error && <MessageBar intent="error" layout="multiline">
                <MessageBarBody>{error}</MessageBarBody>
                <MessageBarActions><Button size="small" onClick={load}>Erneut versuchen</Button></MessageBarActions>
            </MessageBar>}
            {state && !state.supported && <MessageBar intent="warning" layout="multiline"><MessageBarBody>
                Diese Zentrale ist älter als 3.3 und kann sich noch nicht selbst aktualisieren. Der Schritt auf 3.3 geht noch einmal
                über die Konsole des Servers (Anleitung „Zentrale einrichten“, Abschnitt „Aktualisieren“). Danach genügt diese Seite.
            </MessageBarBody></MessageBar>}
            {state?.supported && !state.ready && <MessageBar intent="warning" layout="multiline"><MessageBarBody>
                Diese Zentrale kann keine Update-Pakete prüfen (kein Release-Schlüssel eingebaut) und nimmt deshalb keine an.
                Bitte über die Konsole des Servers aktualisieren.
            </MessageBarBody></MessageBar>}
            {state?.busy && !running && <MessageBar intent="info" layout="multiline">
                <MessageBarBody>Es läuft gerade ein Update der Zentrale.</MessageBarBody>
                <MessageBarActions><Button size="small" onClick={load}>Aktualisieren</Button></MessageBarActions>
            </MessageBar>}

            {running && <div role="status" style={{display: 'flex', flexDirection: 'column', gap: 8}}>
                <Text weight="semibold">{run.percent < 100 ? `Paket wird hochgeladen … ${run.percent} %` : `Die Zentrale wechselt von ${run.from} auf ${run.to} …`}</Text>
                <ProgressBar aria-label="Fortschritt des Updates" value={run.percent < 100 ? run.percent / 100 : undefined}/>
                <Caption1>{run.percent < 100 ? 'Bis hierhin ist noch nichts verändert.'
                    : 'Sie sichert ihre Daten und startet neu. Das dauert meist unter einer Minute; so lange ist sie für alle nicht erreichbar. Raxoon meldet sich, sobald sie wieder da ist.'}</Caption1>
            </div>}
            {run?.error && <MessageBar intent="error" layout="multiline"><MessageBarBody>{run.error}</MessageBarBody></MessageBar>}
            {run?.result && done && <MessageBar intent={run.result.ok ? 'success' : 'error'} layout="multiline">
                <MessageBarBody>
                    <MessageBarTitle>{done.title}</MessageBarTitle>
                    {done.text}{run.result.backup && ` Sicherung von vorher auf dem Server: ${run.result.backup}`}
                    {run.result.loginNeeded && ' Durch den Neustart ist deine Anmeldung beendet.'}
                </MessageBarBody>
                {run.result.loginNeeded && <MessageBarActions><Button size="small" appearance="primary" onClick={() => {
                    setProgress(null)
                    centralChanged()
                    p.onLogin()
                }}>Neu anmelden</Button></MessageBarActions>}
            </MessageBar>}
            {last && !running && <Caption1 style={{overflowWrap: 'anywhere'}}>
                Letztes Update am {formatDate(last.lastTime)}, {last.lastFrom} → {last.lastTo}: {last.lastOk ? 'erfolgreich.' : last.lastMessage}
            </Caption1>}

            <div>
                <Button appearance="primary" icon={checking ? <Spinner size="tiny"/> : <ArrowUpload20Regular/>} disabled={!canChoose} onClick={choose}>
                    Update-Paket wählen…
                </Button>
            </div>
            <Caption1>
                Das Paket heißt raxoon-zentrale-update-&lt;Version&gt;.rxu und steht bei jeder Version auf der Download-Seite. Die Zentrale nimmt nur echte
                Pakete mit einer neueren Version an und sichert vorher ihre Daten. Startet die neue Version nicht richtig, kehrt sie von selbst zur bisherigen zurück.
            </Caption1>
        </Section>
        <ConfirmDialog open={asking} title={`Zentrale auf Version ${offer?.version} aktualisieren?`} confirmLabel="Jetzt aktualisieren"
                       onConfirm={() => {
                           if (offer) void start(offer)
                       }} onClose={() => setAsking(false)}>
            <Text block>Unterschrift und Version sind geprüft: <b>{offer?.current} → {offer?.version}</b></Text>
            <Caption1 block style={{overflowWrap: 'anywhere'}}>{offer?.file}</Caption1>
            <Text block style={{marginTop: 8}}>
                Die Zentrale ist währenddessen kurz für alle nicht erreichbar, meist unter einer Minute. Offene Verbindungen zu Servern laufen weiter.
                Danach melden sich alle neu an, außer mit „Angemeldet bleiben“.
            </Text>
        </ConfirmDialog>
    </>)
}
