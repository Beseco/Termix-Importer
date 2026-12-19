import {createContext, ReactNode, useCallback, useContext} from 'react'
import {Toast, ToastBody, Toaster, ToastIntent, ToastTitle, useId, useToastController} from '@fluentui/react-components'

type Notify = (intent: ToastIntent, title: string, body?: string) => void

const Ctx = createContext<Notify>(() => undefined)

export function NotifyProvider({children}: { children: ReactNode }) {
    const toasterId = useId('toaster')
    const {dispatchToast} = useToastController(toasterId)
    const notify = useCallback<Notify>((intent, title, body) => {
        dispatchToast(
            <Toast>
                <ToastTitle>{title}</ToastTitle>
                {body && <ToastBody>{body}</ToastBody>}
            </Toast>,
            {intent, timeout: intent === 'error' ? 8000 : 4000},
        )
    }, [dispatchToast])
    return (
        <Ctx.Provider value={notify}>
            {children}
            <Toaster toasterId={toasterId} position="bottom-start"/>
        </Ctx.Provider>
    )
}

export const useNotify = () => useContext(Ctx)
