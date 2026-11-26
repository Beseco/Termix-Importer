import {useState} from 'react'
import {Button, Caption1, makeStyles, tokens, Tooltip} from '@fluentui/react-components'
import {ArrowClockwise20Regular, Globe16Regular, WindowNew20Regular} from '@fluentui/react-icons'
import {App, errMsg} from '../api'
import {useNotify} from './notify'

const useStyles = makeStyles({
    wrap: {flexGrow: 1, minHeight: 0, display: 'flex', flexDirection: 'column'},
    bar: {
        display: 'flex', alignItems: 'center', gap: '6px', padding: '4px 8px',
        borderBottom: `1px solid ${tokens.colorNeutralStroke2}`, backgroundColor: tokens.colorNeutralBackground1,
    },
    url: {
        flexGrow: 1, minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap',
        color: tokens.colorNeutralForeground2, display: 'flex', alignItems: 'center', gap: '6px',
    },
    frame: {flexGrow: 1, border: 'none', width: '100%', backgroundColor: 'white'},
})

/** A web interface shown inside the explorer (only used for pages that allow embedding). */
export default function WebView(p: { url: string }) {
    const s = useStyles()
    const notify = useNotify()
    const [rev, setRev] = useState(0)
    return (
        <div className={s.wrap}>
            <div className={s.bar}>
                <Caption1 className={s.url} title={p.url}><Globe16Regular/>{p.url}</Caption1>
                <Tooltip content="Neu laden" relationship="label">
                    <Button size="small" appearance="subtle" icon={<ArrowClockwise20Regular/>} onClick={() => setRev(r => r + 1)}/>
                </Tooltip>
                <Tooltip content="In eigenem Fenster öffnen" relationship="label">
                    <Button size="small" appearance="subtle" icon={<WindowNew20Regular/>}
                            onClick={() => App.OpenURLWindow(p.url).catch(e => notify('error', 'Nicht geöffnet', errMsg(e)))}/>
                </Tooltip>
            </div>
            <iframe key={rev} className={s.frame} src={p.url} title={p.url}
                    sandbox="allow-forms allow-scripts allow-same-origin allow-popups allow-downloads allow-modals"/>
        </div>
    )
}
