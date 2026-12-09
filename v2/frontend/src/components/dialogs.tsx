import {ReactNode, useEffect, useState} from 'react'
import {
    Button,
    Combobox,
    Dialog,
    DialogActions,
    DialogBody,
    DialogContent,
    DialogSurface,
    DialogTitle,
    Field,
    Input,
    Option,
    Spinner,
} from '@fluentui/react-components'

/** Yes/no confirmation. */
export function ConfirmDialog(p: {
    open: boolean
    title: string
    children: ReactNode
    confirmLabel: string
    danger?: boolean
    onConfirm: () => Promise<void> | void
    onClose: () => void
}) {
    const [busy, setBusy] = useState(false)
    const run = async () => {
        setBusy(true)
        try {
            await p.onConfirm()
            p.onClose()
        } finally {
            setBusy(false)
        }
    }
    return (
        <Dialog open={p.open} onOpenChange={(_, d) => !d.open && !busy && p.onClose()}>
            <DialogSurface>
                <DialogBody>
                    <DialogTitle>{p.title}</DialogTitle>
                    <DialogContent>{p.children}</DialogContent>
                    <DialogActions>
                        <Button appearance="secondary" onClick={p.onClose} disabled={busy}>Abbrechen</Button>
                        <Button appearance="primary" onClick={run} disabled={busy}
                                icon={busy ? <Spinner size="tiny"/> : undefined}
                                style={p.danger ? {backgroundColor: '#c42b1c'} : undefined}>
                            {p.confirmLabel}
                        </Button>
                    </DialogActions>
                </DialogBody>
            </DialogSurface>
        </Dialog>
    )
}

/** Free-text folder picker with suggestions. */
export function FolderCombobox(p: {
    value: string
    folders: string[]
    onChange: (v: string) => void
    placeholder?: string
}) {
    const matches = p.folders.filter(f => f.toLowerCase().includes(p.value.toLowerCase())).slice(0, 200)
    return (
        <Combobox
            freeform
            value={p.value}
            placeholder={p.placeholder ?? 'Kein Ordner'}
            onChange={e => p.onChange(e.target.value)}
            onOptionSelect={(_, d) => p.onChange(d.optionValue ?? '')}
        >
            {matches.map(f => <Option key={f} value={f}>{f}</Option>)}
        </Combobox>
    )
}

/** Dialog asking for one text value (rename, move target, new profile…). */
export function PromptDialog(p: {
    open: boolean
    title: string
    label: string
    initial: string
    confirmLabel: string
    folders?: string[]
    placeholder?: string
    hint?: string
    onConfirm: (value: string) => Promise<void> | void
    onClose: () => void
}) {
    const [value, setValue] = useState(p.initial)
    const [busy, setBusy] = useState(false)
    useEffect(() => {
        if (p.open) setValue(p.initial)
    }, [p.open, p.initial])
    const run = async () => {
        setBusy(true)
        try {
            await p.onConfirm(value.trim())
            p.onClose()
        } finally {
            setBusy(false)
        }
    }
    return (
        <Dialog open={p.open} onOpenChange={(_, d) => !d.open && !busy && p.onClose()}>
            <DialogSurface style={{maxWidth: 520}}>
                <DialogBody>
                    <DialogTitle>{p.title}</DialogTitle>
                    <DialogContent style={{display: 'flex', flexDirection: 'column', gap: 12}}>
                        <Field label={p.label} hint={p.hint}>
                            {p.folders
                                ? <FolderCombobox value={value} folders={p.folders} onChange={setValue} placeholder={p.placeholder}/>
                                : <Input value={value} onChange={(_, d) => setValue(d.value)} autoFocus
                                         onKeyDown={e => e.key === 'Enter' && run()}/>}
                        </Field>
                    </DialogContent>
                    <DialogActions>
                        <Button appearance="secondary" onClick={p.onClose} disabled={busy}>Abbrechen</Button>
                        <Button appearance="primary" onClick={run} disabled={busy}
                                icon={busy ? <Spinner size="tiny"/> : undefined}>
                            {p.confirmLabel}
                        </Button>
                    </DialogActions>
                </DialogBody>
            </DialogSurface>
        </Dialog>
    )
}
