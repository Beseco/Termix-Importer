import {useEffect, useState} from 'react'
import {App} from '../api'

/** Administration of the Zentrale. The Zentrale checks the rights on every call. */

export interface CUser { id: number; account: string; display: string; source: string; hasPassword: boolean }
export interface CGroup { id: number; name: string; admin: boolean; adGroup: string; members: number[]; builtin?: boolean }
export interface CGrant { id: number; groupId: number; hostId?: number; folder?: string; perm: 'connect' | 'manage' }
export interface CDevice { id: number; account: string; computer: string; approved: boolean; fingerprint: string; created: string; lastSeen: string }
export interface CAudit { id: number; ts: string; actor: string; action: string; detail: string }
export interface CTargets {
    folders: { id: number; path: string }[]
    hosts: { id: number; name: string; ip: string; folder: string; tier: number }[]
}
export interface CTierRule { tier: number; pattern: string; sees: number[] | null }
/** A team login (shared password or SSH key); its secret never comes back from the Zentrale. */
export interface CCredential {
    id: number; name: string; kind: 'password' | 'key'; username: string; usable: boolean
    tier?: number | null // only accounts that may connect to this tier can use it
    keyType?: string; fingerprint?: string; groups?: number[]; hosts?: number[] // groups, hosts: only for admins
}
export interface CCredentials { status: { state: string; message: string }; credentials: CCredential[] }
export interface CSettings {
    auth: string; tiers: CTierRule[]; defaultTier: number; domain: string; connectDomain: string
    trustTest: boolean; deviceLogin: boolean; ldapBaseDn: string
}
export interface CMe { account: string; admin: boolean; groups: string[]; login: string; tier?: number | null; baseName?: string; policy?: CPolicy }
export interface CPolicy { appLockRequired: boolean; appLockMaxIdleMinutes: number; rememberDays?: number }

export async function call<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
    const out = await App.CentralAdmin(method, path, body === undefined ? '' : JSON.stringify(body))
    return (out ? JSON.parse(out) : null) as T
}

export const PERM_LABEL: Record<string, string> = {connect: 'Verbinden', manage: 'Verwalten'}
export const AUTH_LABEL: Record<string, string> = {
    passwort: 'Eigenes Passwort der Zentrale',
    ldap: 'Windows-Konto im AD (LDAP)',
    geraet: 'Geräteschlüssel (nur Testbetrieb)',
}

/** Something at the Zentrale changed (grants, groups …): the host list reloads. */
export const CENTRAL_CHANGED = 'raxoon:central-changed'
/** The host list was loaded live from the Zentrale (e.g. after signing in). */
export const CENTRAL_LOADED = 'raxoon:central-loaded'

export function centralChanged() {
    window.dispatchEvent(new Event(CENTRAL_CHANGED))
}

export interface CentralVersion { text: string; short: string; hint: string }

/** Pure: how the version of the Zentrale is written, the same in all places. */
export function describeVersion(v: { version: string; outdated: boolean }): CentralVersion {
    return {
        text: v.version ? `Version ${v.version}` : 'Version unbekannt (ältere Zentrale)',
        short: v.version ? `Version ${v.version}` : 'Version unbekannt',
        hint: v.outdated ? 'Zentrale ist älter als Raxoon – bitte aktualisieren' : '',
    }
}

/** Version of the configured Zentrale (null = not asked or not reachable). */
export function useCentralVersion(enabled: boolean, rev?: unknown): CentralVersion | null {
    const [v, setV] = useState<CentralVersion | null>(null)
    useEffect(() => {
        setV(null)
        if (!enabled) return
        let live = true
        App.CentralVersion().then(x => live && setV(describeVersion(x))).catch(() => undefined)
        return () => {
            live = false
        }
    }, [enabled, rev])
    return v
}

/** Whether the signed-in user may administer the Zentrale (null = unknown/not connected). */
export function useCentralAdmin(enabled: boolean, rev: unknown): boolean {
    const [admin, setAdmin] = useState(false)
    const [tick, setTick] = useState(0)
    useEffect(() => {
        const on = () => setTick(t => t + 1)
        window.addEventListener(CENTRAL_LOADED, on)
        return () => window.removeEventListener(CENTRAL_LOADED, on)
    }, [])
    useEffect(() => {
        if (!enabled) {
            setAdmin(false)
            return
        }
        let live = true
        call<CMe>('GET', 'me').then(m => live && setAdmin(!!m?.admin)).catch(() => live && setAdmin(false))
        return () => {
            live = false
        }
    }, [enabled, rev, tick])
    return admin
}
