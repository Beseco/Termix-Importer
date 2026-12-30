// Pro Leerlauf nur einen Import starten. Seltene Dialoge bleiben bis zum Öffnen ungeladen.
export const views = {
    terminal: () => import('../components/SshTerminal'),
    files: () => import('../components/FileBrowser'),
    rdp: () => import('../components/RdpView'),
    vnc: () => import('../components/VncView'),
    web: () => import('../components/WebView'),
    settings: () => import('../pages/SettingsPage'),
    account: () => import('../pages/AccountPage'),
    sync: () => import('../pages/SyncPage'),
    history: () => import('../pages/HistoryPage'),
    admin: () => import('../pages/AdminPage'),
}

const pending = Object.values(views)

export function preloadWhenIdle() {
    if (!window.requestIdleCallback || !pending.length) return
    let cancelled = false
    let idle = 0
    const next = () => {
        if (cancelled || !pending.length) return
        idle = requestIdleCallback(async () => {
            // Fehler erst beim tatsächlichen Öffnen über die ErrorBoundary anzeigen.
            await pending.shift()?.().catch(() => {})
            next()
        })
    }
    const frame = requestAnimationFrame(next)
    return () => {
        cancelled = true
        cancelAnimationFrame(frame)
        cancelIdleCallback(idle)
    }
}
