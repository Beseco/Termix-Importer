import {useEffect, useMemo, useState} from 'react'
import {
    Badge, Button, Caption1, Dropdown, Field, Input, MessageBar, MessageBarActions, MessageBarBody, Option, Radio, RadioGroup,
    Spinner, Text, tokens,
} from '@fluentui/react-components'
import {ArrowSync20Regular, Delete20Regular} from '@fluentui/react-icons'
import {App, errMsg} from '../api'
import {Section} from '../components/layout'
import {ConfirmDialog} from '../components/dialogs'
import {centralChanged, CGroup, PERM_LABEL} from '../lib/central'

/** „Aus Termix übernehmen“: Quelle wählen → Vorschau → Freigaben je Ordner → Übernehmen. */

interface PlanHost { termixId: number; name: string; folder: string; action: string; reason?: string }
interface Plan { hosts: PlanHost[]; newFolders: string[]; oldFolders: string[]; warnings: string[] }
interface Result { created: number; known: number; linked: number; skipped: number; foldersCreated: number; grantsCreated: number; warnings: string[] }
interface Grant { folder: string; group_id: number; right: 'connect' | 'manage' }

const SEP = ' / '
const count = (p: Plan, ...a: string[]) => p.hosts.filter(h => a.includes(h.action)).length
const ACTION_TEXT: Record<string, string> = {
    'neu': 'wird neu angelegt', 'vorhanden': 'schon übernommen', 'verknüpft': 'gibt es schon (wird verknüpft)', 'übersprungen': 'wird nicht übernommen',
}

/** Termix-Fehler und Zentrale-Fehler in verständliche Meldungen. */
function friendly(e: unknown): string {
    const m = errMsg(e)
    if (/401|API-Key ungültig/i.test(m)) return 'Termix hat den API-Key abgelehnt. Bitte prüfen, ob er stimmt und noch gültig ist.'
    if (/403|Verwalter/i.test(m)) return 'Dafür fehlen die Admin-Rechte in der Zentrale.'
    if (/nicht erreichbar|refused|timeout|Zeitüberschreitung|no such host/i.test(m)) return `Der Termix-Server ist nicht erreichbar. ${m}`
    return m
}

export default function ImportTermixTab(p: { groups: CGroup[]; reload: () => void }) {
    const [src, setSrc] = useState<{ configured: boolean; url: string } | null>(null)
    const [mode, setMode] = useState<'saved' | 'manual'>('manual')
    const [url, setUrl] = useState('')
    const [key, setKey] = useState('')
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const [plan, setPlan] = useState<Plan | null>(null)
    const [grants, setGrants] = useState<Grant[]>([])
    const [confirm, setConfirm] = useState(false)
    const [result, setResult] = useState<Result | null>(null)

    useEffect(() => {
        App.CentralImportSource().then(s => {
            setSrc(s)
            if (s.configured) setMode('saved')
        }).catch(() => setSrc({configured: false, url: ''}))
    }, [])

    const creds = () => mode === 'saved' ? ['', ''] : [url, key]
    const canLoad = mode === 'saved' || (url.trim() !== '' && key.trim() !== '')

    const loadPlan = async () => {
        setBusy(true)
        setError('')
        try {
            const [u, k] = creds()
            setPlan(JSON.parse(await App.CentralImportPlan(u, k)) as Plan)
            setResult(null)
        } catch (e) {
            setPlan(null)
            setError(friendly(e))
        } finally {
            setBusy(false)
        }
    }

    const apply = async () => {
        const [u, k] = creds()
        try {
            const out = JSON.parse(await App.CentralImportApply(u, k, JSON.stringify(grants))) as { result: Result }
            setResult(out.result)
            setPlan(null)
            setGrants([])
            setKey('')
            centralChanged()
            p.reload()
        } catch (e) {
            setConfirm(false)
            setError(friendly(e))
            throw e
        }
    }

    // Alle Ordner, die es nach der Übernahme gibt (ohne übersprungene Einträge) – mit Zwischenstufen.
    const folders = useMemo(() => {
        const set = new Set<string>()
        const add = (f: string) => {
            if (!f) return
            const parts = f.split(SEP)
            parts.forEach((_, i) => set.add(parts.slice(0, i + 1).join(SEP)))
        }
        plan?.hosts.filter(h => h.action !== 'übersprungen').forEach(h => add(h.folder))
        plan?.newFolders.forEach(add)
        return [...set].sort((a, b) => a.localeCompare(b))
    }, [plan])
    const tops = folders.filter(f => !f.includes(SEP))

    if (result) return (
        <Section title="Übernahme abgeschlossen">
            <MessageBar intent="success"><MessageBarBody>
                {result.created} Server angelegt, {result.known + result.linked} waren schon da, {result.skipped} übersprungen,
                {' '}{result.foldersCreated} neue Ordner, {result.grantsCreated} Freigaben angelegt. Die Serverliste ist neu geladen.
            </MessageBarBody></MessageBar>
            {result.warnings?.map((w, i) => <Caption1 key={i} block>{w}</Caption1>)}
            <div><Button onClick={() => setResult(null)}>Weitere Übernahme</Button></div>
        </Section>
    )

    return (<>
        <Section title="1. Termix-Zugang"
                 description="Raxoon liest die Server und Ordner aus Termix und schickt sie an die Zentrale. Passwörter und Schlüssel werden nie mitgeschickt – die Anmeldung läuft über die Anmeldeprofile am PC.">
            <RadioGroup value={mode} onChange={(_, d) => setMode(d.value as 'saved' | 'manual')}>
                {src?.configured && <Radio value="saved" label={`Gespeicherte Termix-Verbindung nutzen (${src.url})`}/>}
                <Radio value="manual" label="Adresse und API-Key jetzt eingeben (wird nicht gespeichert)"/>
            </RadioGroup>
            {mode === 'manual' && <>
                <Field label="Termix-Adresse"><Input value={url} placeholder="https://termix.firma.de" onChange={(_, d) => setUrl(d.value)}/></Field>
                <Field label="API-Key" hint="In Termix unter Profil → API-Keys erzeugen."><Input type="password" value={key} placeholder="tmx_…" onChange={(_, d) => setKey(d.value)}/></Field>
            </>}
            <div><Button appearance="primary" icon={busy && !plan ? <Spinner size="tiny"/> : <ArrowSync20Regular/>}
                         disabled={busy || !canLoad} onClick={loadPlan}>{plan ? 'Vorschau neu laden' : 'Vorschau laden'}</Button></div>
            {error && <MessageBar intent="error"><MessageBarBody>{error}</MessageBarBody>
                <MessageBarActions><Button size="small" disabled={busy || !canLoad} onClick={loadPlan}>Nochmal versuchen</Button></MessageBarActions></MessageBar>}
        </Section>

        {plan && <>
            <Section title="2. Vorschau" description="Es wurde noch nichts verändert.">
                <div style={{display: 'flex', gap: 8, flexWrap: 'wrap'}}>
                    <Badge size="large" color="success">{count(plan, 'neu')} neu</Badge>
                    <Badge size="large" color="informative">{count(plan, 'vorhanden', 'verknüpft')} schon vorhanden</Badge>
                    <Badge size="large" color="warning">{count(plan, 'übersprungen')} gemeldet</Badge>
                </div>
                {plan.oldFolders.length > 0 && <MessageBar intent="warning"><MessageBarBody>
                    {plan.oldFolders.length} Ordner haben noch den alten Namen mit „\“ ({plan.oldFolders.join(', ')}). Sie werden so übernommen, wie sie sind – umbenannt wird nur nach Rückfrage.
                </MessageBarBody></MessageBar>}
                {plan.warnings.filter(w => !w.includes('alter Schreibweise')).map((w, i) => <MessageBar key={i} intent="info"><MessageBarBody>{w}</MessageBarBody></MessageBar>)}
                <PreviewList plan={plan}/>
            </Section>

            <Section title="3. Freigaben (freiwillig)"
                     description="Welche Gruppe soll einen Ordner sehen („Verbinden“) oder verwalten? Gilt auch für alle Unterordner. Leer lassen ist erlaubt – dann sehen nur Admins der Zentrale die neuen Server (pflegen ja, verbinden nein). Verbinden kann nur, wer in einer Gruppe mit „Verbinden“ ist, auch du selbst.">
                {p.groups.length === 0
                    ? <Caption1>Es gibt noch keine Gruppen. Lege zuerst unter „Gruppen“ eine an, wenn du Freigaben setzen möchtest.</Caption1>
                    : tops.length === 0 ? <Caption1>Es gibt keine Ordner – die Server liegen ohne Ordner.</Caption1>
                        : tops.map(f => <FolderGrants key={f} folder={f} all={folders} groups={p.groups} grants={grants} setGrants={setGrants}/>)}
            </Section>

            <Section title="4. Übernehmen">
                <div><Button appearance="primary" disabled={busy || count(plan, 'neu') + plan.newFolders.length === 0 && grants.length === 0}
                             onClick={() => setConfirm(true)}>Übernehmen …</Button></div>
                {count(plan, 'neu') + plan.newFolders.length === 0 && grants.length === 0 && <Caption1>Es gibt nichts Neues zu übernehmen.</Caption1>}
            </Section>
        </>}

        <ConfirmDialog open={confirm} title="Aus Termix übernehmen?" confirmLabel="Jetzt übernehmen"
                       onConfirm={apply} onClose={() => setConfirm(false)}>
            {plan && <Text>
                {count(plan, 'neu')} neue Server und {plan.newFolders.length} neue Ordner werden in der Zentrale angelegt, dazu {grants.length} Freigaben.
                Termix bleibt unverändert; bereits übernommene Server werden nicht doppelt angelegt. Alles oder nichts: bei einem Fehler wird nichts übernommen.
            </Text>}
        </ConfirmDialog>
    </>)
}

function PreviewList(p: { plan: Plan }) {
    const byFolder = new Map<string, PlanHost[]>()
    for (const h of p.plan.hosts) {
        const f = h.folder || '(ohne Ordner)'
        byFolder.set(f, [...(byFolder.get(f) ?? []), h])
    }
    return (
        <div style={{maxHeight: 360, overflow: 'auto'}}>
            {[...byFolder.entries()].sort((a, b) => a[0].localeCompare(b[0])).map(([f, hs]) => (
                <details key={f} style={{marginBottom: 4}}>
                    <summary>📁 {f} <Caption1>({hs.length} Server{hs.some(h => h.action === 'übersprungen') ? ', davon einzelne gemeldet' : ''})</Caption1></summary>
                    <div style={{paddingLeft: 24}}>
                        {hs.map(h => <div key={h.termixId}>
                            {h.name} <Caption1 style={h.action === 'übersprungen' ? {color: tokens.colorPaletteDarkOrangeForeground1} : undefined}>
                            – {ACTION_TEXT[h.action] ?? h.action}{h.reason ? `: ${h.reason}` : ''}</Caption1>
                        </div>)}
                    </div>
                </details>
            ))}
        </div>
    )
}

function FolderGrants(p: { folder: string; all: string[]; groups: CGroup[]; grants: Grant[]; setGrants: (g: Grant[]) => void }) {
    const subs = p.all.filter(f => f.startsWith(p.folder + SEP) && f.split(SEP).length === p.folder.split(SEP).length + 1)
    const mine = p.grants.filter(g => g.folder === p.folder)
    const [gid, setGid] = useState(0)
    const [right, setRight] = useState<'connect' | 'manage'>('connect')
    const [open, setOpen] = useState(false)
    const name = (id: number) => p.groups.find(g => g.id === id)?.name ?? `Gruppe ${id}`
    const add = () => {
        if (!gid || p.grants.some(g => g.folder === p.folder && g.group_id === gid)) return
        p.setGrants([...p.grants, {folder: p.folder, group_id: gid, right}])
        setGid(0)
    }
    const nSub = (f: string) => p.grants.filter(g => g.folder === f).length
    return (
        <div style={{borderBottom: `1px solid ${tokens.colorNeutralStroke2}`, paddingBottom: 8}}>
            <div style={{display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap'}}>
                <Text weight="semibold" style={{minWidth: 200}}>📁 {p.folder}</Text>
                {mine.map(g => <Badge key={g.group_id} appearance="tint" size="large">{name(g.group_id)}: {PERM_LABEL[g.right]}
                    <Button size="small" appearance="transparent" icon={<Delete20Regular/>} title="Entfernen"
                            onClick={() => p.setGrants(p.grants.filter(x => x !== g))}/></Badge>)}
                <Dropdown size="small" placeholder="Gruppe wählen" style={{minWidth: 160}} value={gid ? name(gid) : ''} selectedOptions={gid ? [String(gid)] : []}
                          onOptionSelect={(_, d) => setGid(Number(d.optionValue))}>
                    {p.groups.map(g => <Option key={g.id} value={String(g.id)} text={g.name}>{g.name}</Option>)}
                </Dropdown>
                <Dropdown size="small" style={{minWidth: 110}} value={PERM_LABEL[right]} selectedOptions={[right]}
                          onOptionSelect={(_, d) => setRight(d.optionValue as 'connect' | 'manage')}>
                    <Option value="connect">Verbinden</Option>
                    <Option value="manage">Verwalten</Option>
                </Dropdown>
                <Button size="small" disabled={!gid} onClick={add}>Hinzufügen</Button>
                {subs.length > 0 && <Button size="small" appearance="subtle" onClick={() => setOpen(!open)}>
                    {open ? 'Unterordner ausblenden' : `Unterordner (${subs.length})`}</Button>}
            </div>
            {open && <div style={{paddingLeft: 24, marginTop: 6}}>
                {subs.map(f => <FolderGrants key={f} folder={f} all={p.all} groups={p.groups} grants={p.grants} setGrants={p.setGrants}/>)}
            </div>}
            {!open && subs.some(f => nSub(f) > 0) && <Caption1> Unterordner mit eigenen Freigaben vorhanden</Caption1>}
        </div>
    )
}
