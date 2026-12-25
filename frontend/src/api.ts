import * as App from '../wailsjs/go/main/App'
import {engine, hostsource, livestate, logins, main, sources, store, termix} from '../wailsjs/go/models'
import {EventsOn} from '../wailsjs/runtime/runtime'

export {App, engine, hostsource, livestate, logins, main, sources, store, termix, EventsOn}

export type Host = termix.Host
export type Profile = store.Profile
export type Settings = store.Settings
export interface HostState {
    state: string
    detail: string
}

/** Colours of the reachability dot. */
export const STATUS_COLOR: Record<string, string> = {
    online: '#16a34a',
    offline: '#dc2626',
    unknown: '#9ca3af',
}

export const STATUS_LABEL: Record<string, string> = {
    online: 'Erreichbar',
    offline: 'Nicht erreichbar',
    unknown: 'Unbekannt',
}

/** Wails rejects with the Go error string. */
export function errMsg(e: unknown): string {
    if (typeof e === 'string') return e
    if (e && typeof e === 'object' && 'message' in e) return String((e as Error).message)
    return String(e)
}

export const CONNECTION_LABEL: Record<string, string> = {
    ssh: 'SSH',
    rdp: 'RDP',
    vnc: 'VNC',
    telnet: 'Telnet',
}

/** Sub-folders are separated like in Termix: "A / B / C". */
export const FOLDER_SEP = ' / '

/** Split a Termix folder path ("A / B / C") into segments. */
export function folderSegments(f: string): string[] {
    return f.split(/[\\/]/).map(s => s.trim()).filter(Boolean)
}

/** Typed path ("A\B", "A/B") in Termix notation ("A / B"). */
export function joinFolder(f: string): string {
    return folderSegments(f).join(FOLDER_SEP)
}

export function parentFolder(f: string): string {
    const s = folderSegments(f)
    s.pop()
    return s.join(FOLDER_SEP)
}

export function formatDate(iso: string): string {
    if (!iso) return '—'
    const d = new Date(iso)
    if (isNaN(d.getTime())) return iso
    return d.toLocaleString('de-DE', {dateStyle: 'short', timeStyle: 'short'})
}

/** "vor 12 Minuten" – relative time for the Server-Sync status. */
export function relativeTime(iso: string, now: number = Date.now()): string {
    const t = new Date(iso).getTime()
    if (isNaN(t)) return iso
    const min = Math.round((now - t) / 60000)
    if (min < 1) return 'gerade eben'
    if (min === 1) return 'vor 1 Minute'
    if (min < 60) return `vor ${min} Minuten`
    const h = Math.round(min / 60)
    if (h === 1) return 'vor 1 Stunde'
    if (h < 48) return `vor ${h} Stunden`
    return `vor ${Math.round(h / 24)} Tagen`
}

export function splitTags(s: string): string[] {
    return s.split(',').map(t => t.trim()).filter(Boolean)
}

/** Login profiles: a host names one with the Termix tag "anmeldung:<Name>". */
export const LOGIN_TAG = 'anmeldung:'
export const isLoginTag = (t: string) => t.trim().toLowerCase().startsWith(LOGIN_TAG)
export function loginProfileOf(tags: string[] | null | undefined): string {
    const t = (tags ?? []).find(x => isLoginTag(x) && x.trim().length > LOGIN_TAG.length)
    return t ? t.trim().slice(LOGIN_TAG.length).trim() : ''
}
export const sameProfileName = (a: string, b: string) =>
    a.trim().replace(/\s+/g, ' ').toLowerCase() === b.trim().replace(/\s+/g, ' ').toLowerCase()

export const LOGIN_METHOD_LABEL: Record<string, string> = {
    password: 'Passwort',
    agent: 'SSH-Schlüssel über den SSH-Agenten (auch Bitwarden)',
    key: 'SSH-Schlüssel (in Raxoon gespeichert)',
    ask: 'Jedes Mal fragen',
}

/** A profile may keep a password in the Windows Credential Manager. */
export const profileCanSave = (p: logins.Profile) => p.allowSave && p.method === 'password'

/** The team login of the server (or of a jump host) cannot be used; teamHost says which one. */
export const isTeamProblem = (code: string) => code === 'team-login'
export const TEAM_TITLE = 'Team-Zugang nicht nutzbar'
export const OWN_LOGIN = 'Mit eigener Anmeldung'

/** Problems with an SSH key (agent or stored in Raxoon): try again or use a password. */
export const isKeyProblem = (code: string) => code.startsWith('agent-') || code.startsWith('key-')
export const keyProblemTitle = (code: string) =>
    code.endsWith('-rejected') ? 'SSH-Schlüssel abgelehnt' : 'SSH-Schlüssel nicht verfügbar'
