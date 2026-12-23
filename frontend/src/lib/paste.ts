// Einfügen ins Terminal wie in Windows Terminal: der Text geht über xterm.js
// (term.paste). Das vereinheitlicht Zeilenenden (\r\n, \n -> \r) und setzt
// Bracketed Paste (ESC[200~ … ESC[201~), wenn die Gegenseite es angefordert hat.
export interface Pasteable {
    paste(data: string): void
}

// Entfernt das Ende-Signal von Bracketed Paste aus dem Text, damit eingefügter Text
// den Schutz nicht vorzeitig beenden und danach Befehle einschleusen kann.
export function sanitizePaste(txt: string): string {
    return txt.replace(/\x1b\[20[01]~/g, '')
}

export function pasteText(term: Pasteable, txt: string | null | undefined): boolean {
    if (!txt) return false
    const clean = sanitizePaste(txt)
    if (!clean) return false
    term.paste(clean)
    return true
}
