import * as App from '../wailsjs/go/main/App'
import {engine, main, sources, store, termix} from '../wailsjs/go/models'
import {EventsOn} from '../wailsjs/runtime/runtime'

export {App, engine, main, sources, store, termix, EventsOn}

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

/** Split a Termix folder path ("A\B\C") into segments. */
export function folderSegments(f: string): string[] {
    return f.split(/[\\/]/).map(s => s.trim()).filter(Boolean)
}

export function parentFolder(f: string): string {
    const s = folderSegments(f)
    s.pop()
    return s.join('\\')
}

export function formatDate(iso: string): string {
    if (!iso) return '—'
    const d = new Date(iso)
    if (isNaN(d.getTime())) return iso
    return d.toLocaleString('de-DE', {dateStyle: 'short', timeStyle: 'short'})
}

export function splitTags(s: string): string[] {
    return s.split(',').map(t => t.trim()).filter(Boolean)
}
