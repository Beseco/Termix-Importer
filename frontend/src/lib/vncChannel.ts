import {App} from '../api'

function decode(b64: string): ArrayBuffer {
    const bin = atob(b64)
    const out = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
    return out.buffer
}

function encode(parts: Uint8Array[]): string {
    let bin = ''
    for (const p of parts) for (let i = 0; i < p.length; i += 4096) bin += String.fromCharCode(...p.subarray(i, i + 4096))
    return btoa(bin)
}

/**
 * The connection of tab sid as noVNC expects it (like a WebSocket). The bytes
 * travel through the app itself: there is no local port another program could use.
 */
export class VncChannel {
    // noVNC asks for these properties.
    binaryType = 'arraybuffer'
    protocol = ''
    readyState = 'open'
    onopen: unknown = null
    onerror: unknown = null
    onclose: ((e: { code: number; reason: string }) => void) | null = null
    onmessage: ((e: { data: ArrayBuffer }) => void) | null = null

    private early: ArrayBuffer[] = []
    private out: Uint8Array[] = []
    private sending = false

    constructor(private sid: string) {
    }

    /** Data of the server; what arrives before noVNC is ready is kept. */
    receive(b64: string) {
        if (this.readyState !== 'open') return
        const data = decode(b64)
        if (this.onmessage) this.onmessage({data})
        else this.early.push(data)
    }

    /** noVNC is ready. */
    start() {
        const early = this.early
        this.early = []
        for (const data of early) this.onmessage?.({data})
    }

    send(data: Uint8Array) {
        this.out.push(data.slice()) // noVNC reuses its buffer
        this.pump()
    }

    // One call at a time: parallel calls could overtake each other.
    private async pump() {
        if (this.sending) return
        this.sending = true
        try {
            while (this.out.length && this.readyState === 'open') {
                const parts = this.out
                this.out = []
                await App.VNCWrite(this.sid, encode(parts))
            }
        } catch { /* the end arrives as "vnc:closed" */
        } finally {
            this.sending = false
        }
    }

    close() {
        if (this.readyState === 'closed') return
        this.readyState = 'closed'
        this.onclose?.({code: 1000, reason: ''})
    }
}
