import {useCallback, useState} from 'react'
import {Checkbox} from '@fluentui/react-components'
import {App, main} from '../api'

/**
 * What a password prompt may offer for a host: "Passwort merken" only when
 * the host's login profile allows saved passwords (without profile: allowed).
 * forget=true: the typed password must not stay in the tab after the attempt.
 */
export function useLoginPrompt(hostId: number) {
    const [info, setInfo] = useState<main.LoginPrompt | null>(null)
    const [remember, setRemember] = useState(false)
    const refresh = useCallback(() => {
        App.LoginInfo(hostId).then(i => {
            setInfo(i)
            if (!i.canRemember) setRemember(false)
        }).catch(() => setInfo(null))
    }, [hostId])
    const forget = !!info?.profile && !info.canRemember
    return {info, remember: remember && !!info?.canRemember, setRemember, refresh, forget}
}

export function RememberBox(p: { info: main.LoginPrompt | null; checked: boolean; onChange: (v: boolean) => void }) {
    if (!p.info?.canRemember) return null
    const label = p.info.profile
        ? `Passwort für Profil „${p.info.profile}“ merken (Windows-Anmeldeinformationsverwaltung)`
        : 'Passwort merken (Windows-Anmeldeinformationsverwaltung)'
    return <Checkbox label={label} checked={p.checked} onChange={(_, d) => p.onChange(!!d.checked)}/>
}
