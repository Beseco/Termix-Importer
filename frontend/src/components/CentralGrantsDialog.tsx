import {useCallback, useEffect, useState} from 'react'
import {
    Button, Caption1, Dialog, DialogActions, DialogBody, DialogContent, DialogSurface, DialogTitle, Dropdown, Field,
    Option, Radio, RadioGroup, Spinner, Text, tokens,
} from '@fluentui/react-components'
import {Delete20Regular} from '@fluentui/react-icons'
import {errMsg} from '../api'
import {call, centralChanged, CGrant, CGroup, CTargets, PERM_LABEL} from '../lib/central'
import {ConfirmDialog} from './dialogs'

/** What is being shared: a folder (with everything below it) or single servers. */
export type GrantTarget = { kind: 'folder'; path: string } | { kind: 'host'; ids: number[] }

export const folderCovers = (grant: string, path: string) =>
    grant === '' || path === grant || path.startsWith(grant + ' / ')

export function targetLabel(t: GrantTarget, targets: CTargets | null): string {
    if (t.kind === 'folder') return t.path === '' ? 'Alle Ordner (ganze Zentrale)' : `Ordner „${t.path}“`
    if (t.ids.length === 1) {
        const h = targets?.hosts.find(x => x.id === t.ids[0])
        return `Server „${h?.name || h?.ip || t.ids[0]}“`
    }
    return `${t.ids.length} Server`
}

/** Grants of groups at a folder or at servers of the Zentrale (Verbinden / Verwalten). */
export function GrantEditor(p: { target: GrantTarget; onChanged?: () => void }) {
    const [groups, setGroups] = useState<CGroup[] | null>(null)
    const [grants, setGrants] = useState<CGrant[]>([])
    const [targets, setTargets] = useState<CTargets | null>(null)
    const [error, setError] = useState('')
    const [groupId, setGroupId] = useState<number | null>(null)
    const [perm, setPerm] = useState<'connect' | 'manage'>('connect')
    const [busy, setBusy] = useState(false)
    const [removing, setRemoving] = useState<CGrant | null>(null)

    const load = useCallback(() => {
        setError('')
        Promise.all([call<CGroup[]>('GET', 'groups'), call<CGrant[]>('GET', 'grants'), call<CTargets>('GET', 'admin/targets')])
            .then(([g, gr, t]) => {
                setGroups(g ?? [])
                setGrants(gr ?? [])
                setTargets(t)
            })
            .catch(e => setError(errMsg(e)))
    }, [])
    useEffect(load, [load, p.target])

    const t = p.target
    const groupName = (id: number) => groups?.find(g => g.id === id)?.name ?? `Gruppe ${id}`
    const own = grants.filter(g => t.kind === 'folder' ? g.folder === t.path : g.hostId !== undefined && t.ids.includes(g.hostId))
    // Grants that reach the target from above (parent folders); they are changed there.
    const folderOf = (id: number) => targets?.hosts.find(h => h.id === id)?.folder ?? ''
    const inherited = grants.filter(g => g.folder !== undefined && !own.includes(g) && (t.kind === 'folder'
        ? folderCovers(g.folder, t.path)
        : t.ids.some(id => folderCovers(g.folder as string, folderOf(id)))))
    const hostName = (id?: number) => {
        const h = targets?.hosts.find(x => x.id === id)
        return h ? (h.name || h.ip) : `Server ${id}`
    }

    const add = async () => {
        if (groupId === null) return
        setBusy(true)
        setError('')
        try {
            const ids = t.kind === 'folder' ? [null] : t.ids
            for (const id of ids) {
                const exists = grants.some(g => g.groupId === groupId && g.perm === perm &&
                    (t.kind === 'folder' ? g.folder === t.path : g.hostId === id))
                if (exists) continue
                await call('POST', 'grants', t.kind === 'folder'
                    ? {groupId, folder: t.path, perm}
                    : {groupId, hostId: id, perm})
            }
            centralChanged()
            p.onChanged?.()
            load()
        } catch (e) {
            setError(errMsg(e))
        } finally {
            setBusy(false)
        }
    }

    const remove = async (g: CGrant) => {
        try {
            await call('DELETE', `grants/${g.id}`)
            centralChanged()
            p.onChanged?.()
        } catch (e) {
            setError(errMsg(e))
        }
        load()
    }

    if (!groups && !error) return <Spinner size="tiny" label="Freigaben werden geladen …"/>
    return (
        <div style={{display: 'flex', flexDirection: 'column', gap: 10}}>
            {error && <Text style={{color: tokens.colorPaletteRedForeground1}}>{error}</Text>}
            <Text weight="semibold">Freigaben hier</Text>
            {own.length === 0 && <Caption1>Noch keine Gruppe ist hier direkt freigegeben.</Caption1>}
            {own.map(g => (
                <div key={g.id} style={{display: 'flex', alignItems: 'center', gap: 8}}>
                    <Text style={{flexGrow: 1}}>
                        <b>{groupName(g.groupId)}</b> – {PERM_LABEL[g.perm]}
                        {t.kind === 'host' && t.ids.length > 1 && <> · {hostName(g.hostId)}</>}
                    </Text>
                    <Button size="small" appearance="subtle" icon={<Delete20Regular/>} title="Freigabe entfernen"
                            onClick={() => setRemoving(g)}/>
                </div>
            ))}
            {inherited.length > 0 && <>
                <Text weight="semibold">Kommt vom übergeordneten Ordner</Text>
                {inherited.map(g => (
                    <Caption1 key={g.id}>{groupName(g.groupId)} – {PERM_LABEL[g.perm]} (über {g.folder === '' ? 'alle Ordner' : `„${g.folder}“`})</Caption1>
                ))}
            </>}
            <Text weight="semibold" style={{marginTop: 6}}>Gruppe freigeben</Text>
            {groups?.length === 0
                ? <Caption1>Es gibt noch keine Gruppen. Lege sie unter „Zentrale verwalten“ → Gruppen an.</Caption1>
                : <div style={{display: 'flex', gap: 12, alignItems: 'end', flexWrap: 'wrap'}}>
                    <Field label="Gruppe" style={{minWidth: 200}}>
                        <Dropdown placeholder="Gruppe wählen" value={groupId === null ? '' : groupName(groupId)}
                                  selectedOptions={groupId === null ? [] : [String(groupId)]}
                                  onOptionSelect={(_, d) => setGroupId(d.optionValue ? Number(d.optionValue) : null)}>
                            {groups?.map(g => <Option key={g.id} value={String(g.id)}>{g.name}</Option>)}
                        </Dropdown>
                    </Field>
                    <RadioGroup layout="horizontal" value={perm} onChange={(_, d) => setPerm(d.value as 'connect' | 'manage')}>
                        <Radio value="connect" label="Verbinden"/>
                        <Radio value="manage" label="Verwalten"/>
                    </RadioGroup>
                    <Button appearance="primary" disabled={groupId === null || busy} onClick={add}
                            icon={busy ? <Spinner size="tiny"/> : undefined}>Freigeben</Button>
                </div>}
            <Caption1>
                „Verbinden“: Mitglieder sehen den Eintrag und verbinden sich mit ihrem Tier-Konto. „Verwalten“: Mitglieder
                dürfen ihn bearbeiten, verschieben und löschen (für Verbinden zusätzlich „Verbinden“ freigeben).
                {t.kind === 'folder' && ' Eine Ordnerfreigabe gilt auch für alle Unterordner.'}
            </Caption1>
            <ConfirmDialog open={!!removing} title="Freigabe entfernen?" confirmLabel="Entfernen" danger
                           onConfirm={() => removing ? remove(removing) : undefined} onClose={() => setRemoving(null)}>
                Die Gruppe „{removing ? groupName(removing.groupId) : ''}“ verliert hier das Recht „{removing ? PERM_LABEL[removing.perm] : ''}“.
                Ihre Mitglieder sehen die Änderung beim nächsten Laden der Hostliste.
            </ConfirmDialog>
        </div>
    )
}

/** Dialog from the context menu of a folder or server („Freigaben…“). */
export default function CentralGrantsDialog(p: { target: GrantTarget | null; onClose: () => void }) {
    const [targets, setTargets] = useState<CTargets | null>(null)
    useEffect(() => {
        if (p.target) call<CTargets>('GET', 'admin/targets').then(setTargets).catch(() => undefined)
    }, [p.target])
    return (
        <Dialog open={!!p.target} onOpenChange={(_, d) => !d.open && p.onClose()}>
            <DialogSurface style={{maxWidth: 600}}>
                <DialogBody>
                    <DialogTitle>Freigaben: {p.target ? targetLabel(p.target, targets) : ''}</DialogTitle>
                    <DialogContent>{p.target && <GrantEditor target={p.target}/>}</DialogContent>
                    <DialogActions>
                        <Button appearance="primary" onClick={p.onClose}>Fertig</Button>
                    </DialogActions>
                </DialogBody>
            </DialogSurface>
        </Dialog>
    )
}
