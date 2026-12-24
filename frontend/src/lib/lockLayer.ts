import {useEffect, useLayoutEffect, useRef} from 'react'

const FOCUSABLE = 'input:not([disabled]), textarea:not([disabled]), button:not([disabled])'

// The lock screen has its own element directly in <body>. Everything else in
// <body> (app, dialogs, menus, toasts) is hidden and inert while locked, see style.css.
export const lockLayer = document.createElement('div')
lockLayer.id = 'lock-layer'
lockLayer.tabIndex = -1
document.body.append(lockLayer)

/**
 * Must be called in App: its effects run after those of all children, so the
 * focus from before the lock wins over the terminal, which focuses itself.
 */
export function useLockLayer(locked: boolean) {
    const before = useRef<HTMLElement | null>(null)

    useLayoutEffect(() => {
        if (!locked) return
        before.current = document.activeElement as HTMLElement | null
        const blocked = new Set<HTMLElement>()
        const block = () => {
            for (const el of document.body.children) {
                if (el === lockLayer || !(el instanceof HTMLElement) || el.inert) continue
                el.inert = true
                blocked.add(el)
            }
        }
        block()
        // Dialogs can still be added while locked (their script was loading).
        const added = new MutationObserver(block)
        added.observe(document.body, {childList: true})
        document.body.classList.add('locked')
        lockLayer.focus()
        return () => {
            added.disconnect()
            blocked.forEach(el => { el.inert = false })
            document.body.classList.remove('locked')
        }
    }, [locked])

    useEffect(() => {
        if (locked) return
        const el = before.current
        before.current = null
        if (!el) return
        // A dialog that appeared while locked could not take the focus itself.
        const dialog = [...document.querySelectorAll<HTMLElement>('[role="dialog"][aria-modal="true"], [role="alertdialog"]')].pop()
        if (dialog && !dialog.contains(el)) dialog.querySelector<HTMLElement>(FOCUSABLE)?.focus()
        else if (el.isConnected && el !== document.body) el.focus()
    }, [locked])
}
