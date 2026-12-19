import {useEffect, useMemo, useState} from 'react'
import {
    Badge,
    Body1,
    Button,
    createTableColumn,
    DataGrid,
    DataGridBody,
    DataGridCell,
    DataGridHeader,
    DataGridHeaderCell,
    DataGridRow,
    Dialog,
    DialogActions,
    DialogBody,
    DialogContent,
    DialogSurface,
    DialogTitle,
    makeStyles,
    TableColumnDefinition,
    tokens,
} from '@fluentui/react-components'
import {ArrowClockwise20Regular} from '@fluentui/react-icons'
import {App, errMsg, formatDate, store} from '../api'
import {Card, Page} from '../components/layout'
import {useNotify} from '../components/notify'

type Run = store.RunRecord

const useStyles = makeStyles({
    card: {flexGrow: 1, overflow: 'auto'},
    empty: {padding: '48px', textAlign: 'center', color: tokens.colorNeutralForeground3},
    errors: {margin: 0, paddingLeft: '18px', display: 'flex', flexDirection: 'column', gap: '4px', fontFamily: tokens.fontFamilyMonospace, fontSize: tokens.fontSizeBase200},
})

const num = (n: number, color: 'success' | 'informative' | 'danger' | 'warning') =>
    n > 0 ? <Badge appearance="tint" color={color}>{n}</Badge> : <span style={{color: tokens.colorNeutralForeground4}}>0</span>

export default function HistoryPage() {
    const s = useStyles()
    const notify = useNotify()
    const [runs, setRuns] = useState<Run[]>([])
    const [detail, setDetail] = useState<Run | null>(null)

    const load = () => App.GetHistory().then(r => setRuns(r ?? [])).catch(e => notify('error', 'Verlauf nicht lesbar', errMsg(e)))
    useEffect(() => {
        load()
    }, [])

    const columns: TableColumnDefinition<Run>[] = useMemo(() => [
        createTableColumn<Run>({columnId: 'time', renderHeaderCell: () => 'Zeitpunkt', renderCell: r => formatDate(r.time)}),
        createTableColumn<Run>({columnId: 'profile', renderHeaderCell: () => 'Profil', renderCell: r => r.profile}),
        createTableColumn<Run>({
            columnId: 'trigger', renderHeaderCell: () => 'Ausgelöst',
            renderCell: r => r.trigger === 'cli' ? 'Aufgabenplanung / CLI' : 'Oberfläche',
        }),
        createTableColumn<Run>({columnId: 'created', renderHeaderCell: () => 'Angelegt', renderCell: r => num(r.created, 'success')}),
        createTableColumn<Run>({columnId: 'updated', renderHeaderCell: () => 'Aktualisiert', renderCell: r => num(r.updated, 'informative')}),
        createTableColumn<Run>({columnId: 'deleted', renderHeaderCell: () => 'Gelöscht', renderCell: r => num(r.deleted, 'warning')}),
        createTableColumn<Run>({columnId: 'marked', renderHeaderCell: () => 'Markiert', renderCell: r => num(r.marked, 'warning')}),
        createTableColumn<Run>({columnId: 'shared', renderHeaderCell: () => 'Geteilt', renderCell: r => num(r.shared, 'informative')}),
        createTableColumn<Run>({columnId: 'failed', renderHeaderCell: () => 'Fehler', renderCell: r => num(r.failed, 'danger')}),
        createTableColumn<Run>({columnId: 'duration', renderHeaderCell: () => 'Dauer', renderCell: r => r.duration || '—'}),
    ], [])

    return (
        <Page title="Verlauf" subtitle="Alle Sync-Läufe — aus der Oberfläche und aus der Aufgabenplanung"
              actions={<Button icon={<ArrowClockwise20Regular/>} onClick={load}>Aktualisieren</Button>}>
            <Card className={s.card}>
                {runs.length === 0 ? (
                    <div className={s.empty}><Body1>Noch keine Sync-Läufe.</Body1></div>
                ) : (
                    <DataGrid items={runs} columns={columns} size="small" getRowId={(r: Run) => r.time + r.profile}>
                        <DataGridHeader>
                            <DataGridRow>{({renderHeaderCell}) => <DataGridHeaderCell>{renderHeaderCell()}</DataGridHeaderCell>}</DataGridRow>
                        </DataGridHeader>
                        <DataGridBody<Run>>
                            {({item, rowId}) => (
                                <DataGridRow<Run> key={rowId} onClick={() => item.errors?.length && setDetail(item)}
                                                  style={{cursor: item.errors?.length ? 'pointer' : undefined}}>
                                    {({renderCell}) => <DataGridCell>{renderCell(item)}</DataGridCell>}
                                </DataGridRow>
                            )}
                        </DataGridBody>
                    </DataGrid>
                )}
            </Card>
            <Dialog open={!!detail} onOpenChange={(_, d) => !d.open && setDetail(null)}>
                <DialogSurface style={{maxWidth: 760}}>
                    <DialogBody>
                        <DialogTitle>Fehler — {detail?.profile}, {formatDate(detail?.time ?? '')}</DialogTitle>
                        <DialogContent>
                            <ul className={s.errors}>{detail?.errors?.map((e, i) => <li key={i}>{e}</li>)}</ul>
                        </DialogContent>
                        <DialogActions>
                            <Button appearance="primary" onClick={() => setDetail(null)}>Schließen</Button>
                        </DialogActions>
                    </DialogBody>
                </DialogSurface>
            </Dialog>
        </Page>
    )
}
