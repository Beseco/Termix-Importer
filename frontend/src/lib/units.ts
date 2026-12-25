// Numbers of the live state in German notation.
const num = (n: number, digits: number) => n.toLocaleString('de-DE', {maximumFractionDigits: digits})

/** Bytes as Windows shows them (1 GB = 1024 MB). */
export function size(bytes: number): string {
    const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
    let i = 0
    while (bytes >= 1000 && i < units.length - 1) {
        bytes /= 1024
        i++
    }
    return `${num(bytes, i > 0 && bytes < 10 ? 1 : 0)} ${units[i]}`
}

export const rate = (bytesPerSecond: number) => `${size(bytesPerSecond)}/s`

export const percent = (p: number) => `${num(p, 0)} %`

/** "12 Tage 3 Std.", "3 Std. 5 Min.", "5 Min." */
export function duration(seconds: number): string {
    const d = Math.floor(seconds / 86400), h = Math.floor(seconds / 3600) % 24, m = Math.floor(seconds / 60) % 60
    if (d) return `${d} ${d === 1 ? 'Tag' : 'Tage'} ${h} Std.`
    return h ? `${h} Std. ${m} Min.` : `${m} Min.`
}
