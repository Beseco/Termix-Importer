import {useEffect, useState} from 'react'
import {Caption1, makeStyles, Menu, MenuDivider, MenuItem, MenuList, MenuPopover, MenuTrigger, mergeClasses, tokens} from '@fluentui/react-components'
import {App} from '../api'
import {call, CMe, useCentralVersion} from '../lib/central'

const useStyles = makeStyles({
    btn: {
        display: 'flex', alignItems: 'center', gap: '8px', width: '100%', textAlign: 'left', cursor: 'pointer',
        padding: '6px 12px', border: 'none', borderTop: `1px solid ${tokens.colorNeutralStroke2}`,
        backgroundColor: 'transparent', color: tokens.colorNeutralForeground1, fontFamily: 'inherit',
        ':hover': {backgroundColor: tokens.colorNeutralBackground1Hover},
    },
    dot: {width: '10px', height: '10px', borderRadius: '5px', flexShrink: 0},
    text: {display: 'flex', flexDirection: 'column', minWidth: 0},
    line: {overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap'},
    info: {display: 'flex', flexDirection: 'column', maxWidth: '320px', padding: '4px 8px', overflowWrap: 'anywhere'},
    hint: {color: tokens.colorPaletteDarkOrangeForeground1},
})

export type ConnSource = { mode: string; savedAt: string; cause?: string; account?: string; export?: { createdAt?: string; expired?: boolean } }

type Tone = 'green' | 'yellow' | 'blue' | 'grey' | 'red'
const COLOR: Record<Tone, string> = {
    green: tokens.colorPaletteGreenBackground3,
    yellow: tokens.colorPaletteYellowBackground3,
    blue: tokens.colorPaletteBlueBorderActive,
    grey: tokens.colorNeutralForeground3,
    red: tokens.colorPaletteRedBackground3,
}

const fmtTime = (d: string) => {
    const t = new Date(d)
    return isNaN(t.getTime()) ? '' : t.toLocaleString('de-DE', {day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit'})
}

/** Why the offline copy of the Zentrale is shown (empty for Termix). */
export const CAUSE_TEXT: Record<string, string> = {
    unreachable: 'Zentrale nicht erreichbar',
    server: 'Zentrale meldet eine Störung',
    certificate: 'Zertifikat der Zentrale geändert',
    error: 'Zentrale meldet einen Fehler',
}

/** Pure: what the status line says for a mode (tested). */
export function describeConnection(src: ConnSource, server: string, me: CMe | null): { tone: Tone; title: string; detail: string } {
    const host = server.replace(/^https?:\/\//, '')
    const stand = src.savedAt ? fmtTime(src.savedAt) : ''
    switch (src.mode) {
        case 'central': {
            const who = me?.account ? `angemeldet als ${me.account}` : 'angemeldet'
            return {tone: 'green', title: `Zentrale · ${host}`, detail: `${who}${me?.admin ? ' · Admin der Zentrale' : ''}`}
        }
        case 'central-password':
            return {tone: 'yellow', title: 'Passwort ändern erforderlich', detail: host}
        case 'central-login':
            return {tone: 'red', title: 'Zentrale · nicht angemeldet', detail: host}
        case 'central-trust':
            return {tone: 'red', title: 'Zentrale · noch nicht bestätigt', detail: host}
        case 'cache':
            return {tone: 'yellow', title: `Offline-Kopie${stand ? ` vom ${stand}` : ''}`, detail: CAUSE_TEXT[src.cause ?? ''] ?? 'Server nicht erreichbar'}
        case 'central-denied':
            return {tone: 'red', title: 'Zentrale · Zugriff abgelehnt', detail: host}
        case 'local':
            return {tone: 'grey', title: 'Einzelplatz', detail: 'nur dieser PC'}
        case 'export':
            return {tone: src.export?.expired ? 'yellow' : 'blue', title: 'Exportdatei · nur lesen', detail: src.export?.createdAt ? `Stand ${fmtTime(src.export.createdAt)}` : host}
        case 'file':
            return {tone: 'blue', title: 'Hostdatei', detail: 'nur lesen'}
        default:
            return {tone: 'blue', title: `Termix${host ? ` · ${host}` : ''}`, detail: ''}
    }
}

/** Always-visible connection status with a small menu (sign out, other account, reconnect, storage location). */
export function ConnectionStatus(p: {
    source: ConnSource; server: string; loading: boolean
    onReload: () => void; onRetry: () => void; onSettings: () => void; onAccount?: () => void
}) {
    const s = useStyles()
    const [me, setMe] = useState<CMe | null>(null)
    const mode = p.source.mode
    // Who is signed in (only with the Zentrale). A failing check reloads the list so the change is visible.
    useEffect(() => {
        if (mode !== 'central') {
            setMe(null)
            return
        }
        let live = true
        const check = (final: boolean) => call<CMe>('GET', 'me').then(m => live && setMe(m)).catch(() => {
            if (live && final) p.onReload()
        })
        check(false)
        const t = setInterval(() => check(true), 60_000)
        return () => {
            live = false
            clearInterval(t)
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [mode, p.server])
    // The offline copy tries again by itself once a minute; the display changes when the Zentrale is back.
    useEffect(() => {
        if (mode !== 'cache') return
        const t = setInterval(() => p.onRetry(), 60_000)
        return () => clearInterval(t)
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [mode])

    const d = describeConnection(p.source, p.server, me)
    const central = mode === 'central' || mode === 'central-login' || mode === 'central-password' || mode === 'central-denied' || mode === 'cache' && !!p.server
    // Asked again after every change of the connection (the Zentrale may have been updated).
    const version = useCentralVersion(central && mode !== 'cache', `${p.server}|${mode}|${p.loading}`)
    const signOut = async () => {
        await App.CentralLogout()
        p.onReload()
    }
    return (
        <Menu>
            <MenuTrigger disableButtonEnhancement>
                <button type="button" className={s.btn} aria-label={`Verbindung: ${d.title}${d.detail ? ', ' + d.detail : ''}`} title="Verbindung – Klick für Abmelden, Konto wechseln, Neu verbinden">
                    <span className={s.dot} style={{backgroundColor: COLOR[d.tone]}}/>
                    <span className={s.text}>
                        <Caption1 className={s.line} data-testid="conn-title"><b>{d.title}</b></Caption1>
                        {d.detail && <Caption1 className={s.line} style={{color: tokens.colorNeutralForeground3}} data-testid="conn-detail">{d.detail}</Caption1>}
                        {version && <Caption1 className={mergeClasses(s.line, version.hint && s.hint)} style={version.hint ? undefined : {color: tokens.colorNeutralForeground3}} title={version.hint || undefined} data-testid="conn-version">{version.hint ? `${version.short} – veraltet` : version.text}</Caption1>}
                    </span>
                </button>
            </MenuTrigger>
            <MenuPopover>
                {version && <div className={s.info}>
                    <Caption1>Zentrale {p.server.replace(/^https?:\/\//, '')} · {version.text}</Caption1>
                    {version.hint && <Caption1 className={s.hint}>{version.hint}</Caption1>}
                </div>}
                <MenuList>
                    {p.onAccount && <MenuItem onClick={p.onAccount}>Mein Konto</MenuItem>}
                    {mode === 'central' && <MenuItem onClick={signOut}>Abmelden</MenuItem>}
                    {central && <MenuItem onClick={signOut}>Als anderer Benutzer anmelden</MenuItem>}
                    <MenuItem onClick={p.onReload} disabled={p.loading}>Neu verbinden</MenuItem>
                    <MenuDivider/>
                    <MenuItem onClick={p.onSettings}>Speicherort ändern</MenuItem>
                </MenuList>
            </MenuPopover>
        </Menu>
    )
}
