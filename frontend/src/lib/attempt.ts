import {useCallback, useEffect, useRef, useState} from 'react'
import {EventsOn} from '../api'

// Raxoon ends every step itself after its time limit. This is only the last
// resort, should an answer never arrive: a tab must not show a spinner forever.
const SPARE = 15

/**
 * Runs one connection attempt of tab sid. text says what it is waiting for
 * (event "session:status"); run always settles, at the latest a little after
 * the time limit of the current step (0 = waiting for the user).
 */
export function useAttempt(sid: string) {
    const [text, setText] = useState('')
    const extend = useRef<((seconds: number) => void) | null>(null)

    useEffect(() => EventsOn('session:status', (id: string, t: string, seconds: number) => {
        if (id && id !== sid || !extend.current) return
        setText(t)
        extend.current(seconds)
    }), [sid])

    const run = useCallback(<T, >(call: () => Promise<T>): Promise<T> => new Promise<T>((resolve, reject) => {
        let timer = 0
        const arm = (seconds: number) => {
            clearTimeout(timer)
            if (seconds > 0) timer = window.setTimeout(() => end(() => reject(new Error(
                'Raxoon hat keine Antwort auf den Verbindungsaufbau bekommen. Einzelheiten stehen im Protokoll raxoon.log.'))), (seconds + SPARE) * 1000)
        }
        const end = (then: () => void) => {
            clearTimeout(timer)
            if (extend.current === arm) extend.current = null
            then()
        }
        setText('')
        extend.current = arm
        arm(20)
        call().then(v => end(() => resolve(v)), e => end(() => reject(e)))
    }), [])

    return {text, run}
}
