import {ReactNode} from 'react'
import {Body1, makeStyles, mergeClasses, Subtitle2, Title3, tokens} from '@fluentui/react-components'

const useStyles = makeStyles({
    page: {
        display: 'flex',
        flexDirection: 'column',
        height: '100%',
        minHeight: 0,
    },
    header: {
        display: 'flex',
        alignItems: 'center',
        gap: '12px',
        padding: '20px 28px 12px 28px',
    },
    titles: {display: 'flex', flexDirection: 'column', flexGrow: 1, minWidth: 0},
    sub: {color: tokens.colorNeutralForeground3},
    actions: {display: 'flex', gap: '8px', flexShrink: 0, '& button': {whiteSpace: 'nowrap'}},
    body: {
        flexGrow: 1,
        minHeight: 0,
        padding: '0 28px 20px 28px',
        display: 'flex',
        flexDirection: 'column',
        gap: '12px',
    },
    scroll: {overflowY: 'auto'},
    card: {
        backgroundColor: tokens.colorNeutralBackground1,
        border: `1px solid ${tokens.colorNeutralStroke2}`,
        borderRadius: tokens.borderRadiusLarge,
        boxShadow: tokens.shadow2,
    },
    section: {
        backgroundColor: tokens.colorNeutralBackground1,
        border: `1px solid ${tokens.colorNeutralStroke2}`,
        borderRadius: tokens.borderRadiusLarge,
        padding: '16px 20px',
        display: 'flex',
        flexDirection: 'column',
        gap: '12px',
    },
    sectionHead: {display: 'flex', flexDirection: 'column', gap: '2px', marginBottom: '4px'},
})

export function Page(props: {
    title: string
    subtitle?: ReactNode
    actions?: ReactNode
    children: ReactNode
    scroll?: boolean
}) {
    const s = useStyles()
    return (
        <div className={s.page}>
            <div className={s.header}>
                <div className={s.titles}>
                    <Title3>{props.title}</Title3>
                    {props.subtitle && <Body1 className={s.sub}>{props.subtitle}</Body1>}
                </div>
                {props.actions && <div className={s.actions}>{props.actions}</div>}
            </div>
            <div className={mergeClasses(s.body, props.scroll && s.scroll)}>{props.children}</div>
        </div>
    )
}

export function Card(props: { children: ReactNode; className?: string; style?: React.CSSProperties }) {
    const s = useStyles()
    return <div className={mergeClasses(s.card, props.className)} style={props.style}>{props.children}</div>
}

export function Section(props: { title: string; description?: string; children: ReactNode }) {
    const s = useStyles()
    return (
        <section className={s.section}>
            <div className={s.sectionHead}>
                <Subtitle2>{props.title}</Subtitle2>
                {props.description && <Body1 className={s.sub}>{props.description}</Body1>}
            </div>
            {props.children}
        </section>
    )
}

/** Two-column responsive form grid. */
export const useFormStyles = makeStyles({
    grid: {
        display: 'grid',
        gridTemplateColumns: 'repeat(auto-fill, minmax(260px, 1fr))',
        gap: '12px 16px',
        alignItems: 'start',
    },
    row: {display: 'flex', gap: '8px', alignItems: 'end', flexWrap: 'wrap'},
    grow: {flexGrow: 1},
})
