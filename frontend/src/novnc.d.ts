// noVNC ships no types: only what VncView uses (docs/API.md of noVNC 1.7).
declare module '@novnc/novnc' {
    export default class RFB extends EventTarget {
        constructor(target: HTMLElement, channel: unknown, options?: { shared?: boolean })
        viewOnly: boolean
        scaleViewport: boolean
        background: string
        focus(options?: FocusOptions): void
        blur(): void
        disconnect(): void
        sendCtrlAltDel(): void
        clipboardPasteFrom(text: string): void
    }
}
