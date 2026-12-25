import {ReactNode, useState} from 'react'
import {Button, Dialog, DialogSurface} from '@fluentui/react-components'

/**
 * A question or an error of a session. Normally it lies over the tab. If the
 * side panel is open when it comes up, it would be hidden behind the panel:
 * then it is shown as a dialog in front until it is answered or put back.
 * Give it a key per question, so each one decides anew.
 */
export default function SessionCard(p: { active: boolean; panelOpen?: boolean; overlay: string; children: ReactNode }) {
    const [front, setFront] = useState(!!p.panelOpen)
    if (front && p.active) {
        return (
            <Dialog open modalType="modal" onOpenChange={(_, d) => !d.open && setFront(false)}>
                <DialogSurface style={{width: 'fit-content', padding: 0}}>
                    {p.children}
                    <div style={{padding: '0 24px 16px'}}>
                        <Button size="small" appearance="transparent" onClick={() => setFront(false)}>Zurück zum Seitenpanel</Button>
                    </div>
                </DialogSurface>
            </Dialog>
        )
    }
    return <div className={p.overlay}>{p.children}</div>
}
