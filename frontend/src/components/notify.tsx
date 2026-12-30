import {createContext, ReactNode, useCallback, useContext, useEffect} from 'react'
import {Button, Toast, ToastBody, Toaster, ToastIntent, ToastTitle, ToastTrigger, useId, useToastController} from '@fluentui/react-components'
import {Dismiss16Regular} from '@fluentui/react-icons'

type Notify = (intent: ToastIntent, title: string, body?: string) => void

const Ctx = createContext<Notify>(() => undefined)

export function NotifyProvider({children}: { children: ReactNode }) {
    const toasterId = useId('toaster')
    const {dispatchToast, dismissAllToasts} = useToastController(toasterId)
    const notify = useCallback<Notify>((intent, title, body) => {
        dispatchToast(
            <Toast>
                <ToastTitle action={
                    <ToastTrigger>
                        <Button appearance="transparent" size="small" icon={<Dismiss16Regular/>} aria-label="Meldung schließen"/>
                    </ToastTrigger>
                }>{title}</ToastTitle>
                {body && <ToastBody>{body}</ToastBody>}
            </Toast>,
            {intent, pauseOnHover: true, timeout: intent === 'error' || intent === 'warning' ? 8000 : 4000},
        )
    }, [dispatchToast])

    // Ein Klick irgendwo sonst in Raxoon räumt die Meldungen weg. Er wirkt trotzdem an seinem Ziel.
    useEffect(() => {
        const close = (e: PointerEvent) => {
            if (!(e.target as Element).closest('.fui-Toaster')) dismissAllToasts()
        }
        window.addEventListener('pointerdown', close, true)
        return () => window.removeEventListener('pointerdown', close, true)
    }, [dismissAllToasts])
    return (
        <Ctx.Provider value={notify}>
            {children}
            <Toaster toasterId={toasterId} position="bottom-end"/>
        </Ctx.Provider>
    )
}

export const useNotify = () => useContext(Ctx)
