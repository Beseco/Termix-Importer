// Same rules as internal/tiers (Go): a tag starting with "tier" names a tier,
// compared in lower case without spaces, "-" and "_".
export const tierKey = (t: string) => t.trim().toLowerCase().replace(/[\s_-]/g, '')

export const isTier = (t: string) => {
    const k = tierKey(t)
    return k.length > 4 && k.startsWith('tier')
}

export const hasTier = (tags: string[] | null | undefined, tier: string) =>
    !tier.trim() || (tags ?? []).some(t => isTier(t) && tierKey(t) === tierKey(tier))

export function tierList(tagSets: (string[] | null | undefined)[]): string[] {
    const seen = new Map<string, string>()
    for (const tags of tagSets) for (const t of tags ?? []) if (isTier(t) && !seen.has(tierKey(t))) seen.set(tierKey(t), t.trim())
    return [...seen.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([, v]) => v)
}
