/** Favourites and recently used connections — per PC (localStorage). */

const FAV_KEY = 'termix-explorer.favorites'
const RECENT_KEY = 'termix-explorer.recent'
const MAX_RECENT = 15

export interface Recent {
    hostId: number
    endpointId?: string // web interface instead of the host connection
    at: number
}

function read<T>(key: string, fallback: T): T {
    try {
        const v = localStorage.getItem(key)
        return v ? (JSON.parse(v) as T) : fallback
    } catch {
        return fallback
    }
}

function write(key: string, value: unknown) {
    try {
        localStorage.setItem(key, JSON.stringify(value))
    } catch { /* storage unavailable — favourites just aren't remembered */
    }
    window.dispatchEvent(new Event('termix-explorer-recents'))
}

export const getFavorites = (): number[] => read<number[]>(FAV_KEY, [])

export function toggleFavorite(hostId: number): boolean {
    const favs = getFavorites()
    const on = !favs.includes(hostId)
    write(FAV_KEY, on ? [...favs, hostId] : favs.filter(id => id !== hostId))
    return on
}

export function addFavorites(ids: number[]) {
    const favs = getFavorites()
    write(FAV_KEY, [...favs, ...ids.filter(id => !favs.includes(id))])
}

export const getRecent = (): Recent[] => read<Recent[]>(RECENT_KEY, [])

export function addRecent(hostId: number, endpointId?: string) {
    const list = getRecent().filter(r => !(r.hostId === hostId && r.endpointId === endpointId))
    write(RECENT_KEY, [{hostId, endpointId, at: Date.now()}, ...list].slice(0, MAX_RECENT))
}

/** Subscribe to changes (also from other components). */
export function onRecentsChange(fn: () => void): () => void {
    window.addEventListener('termix-explorer-recents', fn)
    return () => window.removeEventListener('termix-explorer-recents', fn)
}
