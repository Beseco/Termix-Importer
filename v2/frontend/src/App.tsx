import {useCallback, useEffect, useState} from 'react'
import {
    Caption1,
    FluentProvider,
    makeStyles,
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
    Server24Filled,
    Server24Regular,
    Settings24Filled,
    Settings24Regular,
} from '@fluentui/react-icons'
import {App as Api} from './api'
import {NotifyProvider} from './components/notify'
import logo from './assets/logo.png'
import ErrorBoundary from './components/ErrorBoundary'
import HostsPage from './pages/HostsPage'
import SyncPage from './pages/SyncPage'
import HistoryPage from './pages/HistoryPage'
import SettingsPage from './pages/SettingsPage'

const HostsIcon = bundleIcon(Server24Filled, Server24Regular)
const SyncIcon = bundleIcon(ArrowSync24Filled, ArrowSync24Regular)
const HistoryIcon = bundleIcon(History24Filled, History24Regular)
const SettingsIcon = bundleIcon(Settings24Filled, Settings24Regular)

type Page = 'hosts' | 'sync' | 'history' | 'settings'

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
        padding: '4px 10px 18px 10px',
        fontWeight: tokens.fontWeightSemibold,
        fontSize: tokens.fontSizeBase400,
    },
    logo: {width: '28px', height: '28px'},
    tabs: {flexGrow: 1},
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
    const systemDark = useSystemDark()
    const dark = themeSetting === 'dark' || (themeSetting === 'system' && systemDark)

    const reloadSettings = useCallback(() => {
        Api.GetSettings().then(s => setThemeSetting(s.theme || 'system')).catch(() => undefined)
        setSettingsRev(r => r + 1)
    }, [])

    useEffect(() => {
        reloadSettings()
        Api.Version().then(setVersion)
        // First start without server → open the settings.
        Promise.all([Api.GetSettings(), Api.StartPage()]).then(([s, start]) => {
            if (start) setPage(start.split('/')[0] as Page)
            else if (!s.termixUrl || !s.apiKey) setPage('settings')
        }).catch(() => undefined)
    }, [reloadSettings])

    return (
        <FluentProvider theme={dark ? webDarkTheme : webLightTheme} style={{background: 'transparent'}}>
            <NotifyProvider>
                <div className={styles.shell}>
                    <nav className={styles.nav}>
                        <div className={styles.brand}>
                            <img className={styles.logo} src={logo} alt=""/>
                            Termix Explorer
                        </div>
                        <TabList
                            className={styles.tabs}
                            vertical
                            size="large"
                            selectedValue={page}
                            onTabSelect={(_, d) => setPage(d.value as Page)}
                        >
                            <Tab value="hosts" icon={<HostsIcon/>}>Hosts</Tab>
                            <Tab value="sync" icon={<SyncIcon/>}>Sync</Tab>
                            <Tab value="history" icon={<HistoryIcon/>}>Verlauf</Tab>
                        </TabList>
                        <TabList vertical size="large" selectedValue={page}
                                 onTabSelect={(_, d) => setPage(d.value as Page)}>
                            <Tab value="settings" icon={<SettingsIcon/>}>Einstellungen</Tab>
                        </TabList>
                        <Caption1 className={styles.footer}>Version {version}</Caption1>
                    </nav>
                    <main className={styles.content}>
                        <ErrorBoundary key={page}>
                        {page === 'hosts' && <HostsPage key={settingsRev}/>}
                        {page === 'sync' && <SyncPage/>}
                        {page === 'history' && <HistoryPage/>}
                        {page === 'settings' && <SettingsPage onSaved={reloadSettings}/>}
                        </ErrorBoundary>
                    </main>
                </div>
            </NotifyProvider>
        </FluentProvider>
    )
}
