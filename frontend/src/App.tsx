import {lazy, Suspense, useCallback, useEffect, useState} from 'react'
import {
    Button,
    Caption1,
    FluentProvider,
    makeStyles,
    mergeClasses,
    Tab,
    TabList,
    tokens,
    webDarkTheme,
    webLightTheme,
} from '@fluentui/react-components'
import {
    ArrowSync24Filled,
    ArrowSync24Regular,
    bundleIcon,
    History24Filled,
    History24Regular,
    LockClosed24Regular,
    Navigation20Regular,
    Person24Filled,
    Person24Regular,
    PeopleSettings24Filled,
    PeopleSettings24Regular,
    Server24Filled,
    Server24Regular,
    Settings24Filled,
    Settings24Regular,
} from '@fluentui/react-icons'
import {App as Api, Settings} from './api'
import {NotifyProvider} from './components/notify'
import logo from './assets/logo.png'
import ErrorBoundary from './components/ErrorBoundary'
import LockScreen from './components/LockScreen'
import {UpdateBanner} from './components/UpdatePanel'
import {EventsOn} from '../wailsjs/runtime/runtime'
import {applock} from '../wailsjs/go/models'
import HostsPage from './pages/HostsPage'
import {useCentralAdmin} from './lib/central'
import {useLockLayer} from './lib/lockLayer'
import {views} from './lib/preload'

const SyncPage = lazy(views.sync)
const HistoryPage = lazy(views.history)
const SettingsPage = lazy(views.settings)
const AdminPage = lazy(views.admin)
const AccountPage = lazy(views.account)

const HostsIcon = bundleIcon(Server24Filled, Server24Regular)
const SyncIcon = bundleIcon(ArrowSync24Filled, ArrowSync24Regular)
const HistoryIcon = bundleIcon(History24Filled, History24Regular)
const AccountIcon = bundleIcon(Person24Filled, Person24Regular)
const SettingsIcon = bundleIcon(Settings24Filled, Settings24Regular)
const AdminIcon = bundleIcon(PeopleSettings24Filled, PeopleSettings24Regular)

type Page = 'hosts' | 'sync' | 'history' | 'settings' | 'admin' | 'account'

const useStyles = makeStyles({
    shell: {
        display: 'flex',
        height: '100vh',
        color: tokens.colorNeutralForeground1,
    },
    nav: {
        width: '220px',
        flexShrink: 0,
        display: 'flex',
        flexDirection: 'column',
        padding: '14px 8px 12px 8px',
        gap: '4px',
    },
    brand: {
        display: 'flex',
        alignItems: 'center',
        gap: '10px',
        padding: '4px 4px 18px 4px',
        fontWeight: tokens.fontWeightSemibold,
        fontSize: tokens.fontSizeBase400,
    },
    logo: {width: '28px', height: '28px'},
    tabs: {flexGrow: 1},
    navCompact: {width: '60px', padding: '14px 6px 12px 6px'},
    page: {height: '100%', minHeight: 0, display: 'flex', flexDirection: 'column'},
    footer: {padding: '0 12px', color: tokens.colorNeutralForeground3},
    content: {
        flexGrow: 1,
        minWidth: 0,
        display: 'flex',
        flexDirection: 'column',
        backgroundColor: tokens.colorNeutralBackground2,
        borderTopLeftRadius: '8px',
        borderLeft: `1px solid ${tokens.colorNeutralStroke2}`,
        borderTop: `1px solid ${tokens.colorNeutralStroke2}`,
        marginTop: '8px',
        overflow: 'hidden',
    },
})

function useSystemDark(): boolean {
    const q = '(prefers-color-scheme: dark)'
    const [dark, setDark] = useState(() => window.matchMedia(q).matches)
    useEffect(() => {
        const m = window.matchMedia(q)
        const on = (e: MediaQueryListEvent) => setDark(e.matches)
        m.addEventListener('change', on)
        return () => m.removeEventListener('change', on)
    }, [])
    return dark
}

export default function App() {
    const styles = useStyles()
    const [page, setPage] = useState<Page>('hosts')
    const [themeSetting, setThemeSetting] = useState('system')
    const [version, setVersion] = useState('')
    const [settingsRev, setSettingsRev] = useState(0)
    const [settings, setSettings] = useState<Settings | null>(null)
    const [lock, setLock] = useState<applock.State | null>(null)
    useLockLayer(!!lock?.locked)
    const [compact, setCompact] = useState(() => {
        try {
            return localStorage.getItem('termix-explorer.nav.compact') !== '0'
        } catch {
            return true
        }
    })
    useEffect(() => {
        try {
            localStorage.setItem('termix-explorer.nav.compact', compact ? '1' : '0')
        } catch { /* storage unavailable */
        }
    }, [compact])
    const systemDark = useSystemDark()
    const dark = themeSetting === 'dark' || (themeSetting === 'system' && systemDark)
    // „Zentrale verwalten“ only for Verwalter (the Zentrale checks every call itself).
    const isAdmin = useCentralAdmin(settings?.hostSource === 'central' && !!settings?.centralPin && !lock?.locked, `${settingsRev}|${page}`)
    useEffect(() => {
        if (page === 'admin' && !isAdmin) setPage('hosts')
    }, [page, isAdmin])

    const reloadSettings = useCallback(() => {
        Api.GetSettings().then(s => {
            setThemeSetting(s.theme || 'system')
            setSettings(s)
        }).catch(() => undefined)
        setSettingsRev(r => r + 1)
    }, [])

    // App lock: initial state + changes from the backend. After unlocking the
    // data is loaded again (it is refused while locked).
    useEffect(() => {
        Api.LockState().then(setLock).catch(() => undefined)
        return EventsOn('lock:changed', (st: applock.State) => {
            setLock(prev => {
                if (prev?.locked && !st.locked) reloadSettings()
                return st
            })
        })
    }, [reloadSettings])

    useEffect(() => {
        reloadSettings()
        Api.Version().then(setVersion)
        // First start without server → open the settings.
        Promise.all([Api.GetSettings(), Api.StartPage()]).then(([s, start]) => {
            if (start) setPage(start.split('/')[0] as Page)
            else if (s.hostSource === 'termix' && (!s.termixUrl || !s.apiKey)) setPage('settings')
        }).catch(() => undefined)
    }, [reloadSettings])

    return (
        <FluentProvider theme={dark ? webDarkTheme : webLightTheme} style={{background: dark ? '#202020' : '#f3f3f3'}}>
            <NotifyProvider>
                <div className={styles.shell}>
                    <nav className={mergeClasses(styles.nav, compact && styles.navCompact)}>
                        <div className={styles.brand}>
                            <Button appearance="subtle" icon={<Navigation20Regular/>} aria-label="Navigation ein-/ausklappen"
                                    onClick={() => setCompact(c => !c)}/>
                            {!compact && <><img className={styles.logo} src={logo} alt=""/>Raxoon</>}
                        </div>
                        <TabList
                            className={styles.tabs}
                            vertical
                            size="large"
                            selectedValue={page}
                            onTabSelect={(_, d) => setPage(d.value as Page)}
                        >
                            <Tab value="hosts" icon={<HostsIcon/>} title="Hosts">{!compact && 'Hosts'}</Tab>
                            <Tab value="sync" icon={<SyncIcon/>} title="Sync">{!compact && 'Sync'}</Tab>
                            <Tab value="history" icon={<HistoryIcon/>} title="Verlauf">{!compact && 'Verlauf'}</Tab>
                            {isAdmin && <Tab value="admin" icon={<AdminIcon/>} title="Zentrale verwalten">{!compact && 'Zentrale verwalten'}</Tab>}
                        </TabList>
                        {settings?.appLock && (
                            <Button appearance="subtle" icon={<LockClosed24Regular/>} title="Jetzt sperren"
                                    style={{justifyContent: compact ? 'center' : 'flex-start', padding: compact ? undefined : '6px 10px'}}
                                    onClick={() => Api.LockNow()}>{!compact && 'Sperren'}</Button>
                        )}
                        <TabList vertical size="large" selectedValue={page}
                                 onTabSelect={(_, d) => setPage(d.value as Page)}>
                            <Tab value="account" icon={<AccountIcon/>} title="Mein Konto">{!compact && 'Mein Konto'}</Tab>
                            <Tab value="settings" icon={<SettingsIcon/>} title="Einstellungen">{!compact && 'Einstellungen'}</Tab>
                        </TabList>
                        <Caption1 className={styles.footer}>{compact ? `v${version}` : `Version ${version}`}</Caption1>
                    </nav>
                    <main className={styles.content}>
                        <UpdateBanner/>
                        {/* The hosts page stays mounted: open SSH/RDP sessions must survive page switches. */}
                        <div className={styles.page} style={{display: page === 'hosts' ? undefined : 'none'}}>
                            <ErrorBoundary>
                                <HostsPage active={page === 'hosts' && !lock?.locked} reloadToken={settingsRev} settings={settings} onOpenSettings={() => { try { localStorage.setItem('termix-explorer.settings.tab', 'speicher') } catch { /* ignore */ } setPage('settings') }} onOpenAccount={() => setPage('account')} onOpenAdmin={() => setPage('admin')}/>
                            </ErrorBoundary>
                        </div>
                        {page !== 'hosts' && (
                            <div className={styles.page}>
                                <ErrorBoundary key={page}>
                                    <Suspense fallback={<span role="status">Lädt …</span>}>
                                        {page === 'sync' && <SyncPage/>}
                                        {page === 'history' && <HistoryPage/>}
                                        {page === 'settings' && <SettingsPage onSaved={reloadSettings}/>}
                                        {page === 'admin' && <AdminPage onLogin={() => setPage('hosts')}/>}
                                        {page === 'account' && <AccountPage onSignedOut={() => { reloadSettings(); setPage('hosts') }}/>}
                                    </Suspense>
                                </ErrorBoundary>
                            </div>
                        )}
                    </main>
                </div>
                {lock?.locked && <LockScreen state={lock}/>}
            </NotifyProvider>
        </FluentProvider>
    )
}
