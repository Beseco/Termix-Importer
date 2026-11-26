import {MouseEvent, useMemo, useState} from 'react'
import {
    Caption1,
    makeStyles,
    Menu,
    MenuItem,
    MenuList,
    MenuPopover,
    mergeClasses,
    PositioningVirtualElement,
    tokens,
} from '@fluentui/react-components'
import {
    ChevronDown16Regular,
    ChevronRight16Regular,
    Edit20Regular,
    Folder20Regular,
    FolderOpen20Regular,
    FolderProhibited20Regular,
    Server20Regular,
} from '@fluentui/react-icons'
import {folderSegments} from '../api'

/** Special selection values. */
export const ALL = '\u0000all'
export const NONE = '\u0000none'

interface Node {
    path: string
    name: string
    children: Node[]
    own: number
    total: number
}

function buildTree(folders: string[], counts: Map<string, number>): Node[] {
    const root: Node = {path: '', name: '', children: [], own: 0, total: 0}
    const index = new Map<string, Node>([['', root]])
    const all = new Set<string>()
    for (const f of [...folders, ...counts.keys()]) {
        const segs = folderSegments(f)
        for (let i = 1; i <= segs.length; i++) all.add(segs.slice(0, i).join('\\'))
    }
    for (const path of [...all].sort((a, b) => a.localeCompare(b, 'de', {sensitivity: 'base'}))) {
        const segs = folderSegments(path)
        const parent = index.get(segs.slice(0, -1).join('\\'))!
        const node: Node = {path, name: segs[segs.length - 1], children: [], own: counts.get(path) ?? 0, total: 0}
        parent.children.push(node)
        index.set(path, node)
    }
    const sum = (n: Node): number => (n.total = n.own + n.children.reduce((a, c) => a + sum(c), 0))
    sum(root)
    return root.children
}

const useStyles = makeStyles({
    tree: {display: 'flex', flexDirection: 'column', gap: '1px', padding: '4px'},
    item: {
        display: 'flex',
        alignItems: 'center',
        gap: '6px',
        height: '32px',
        paddingRight: '10px',
        borderRadius: tokens.borderRadiusMedium,
        cursor: 'pointer',
        color: tokens.colorNeutralForeground2,
        position: 'relative',
        ':hover': {backgroundColor: tokens.colorSubtleBackgroundHover, color: tokens.colorNeutralForeground1},
    },
    selected: {
        backgroundColor: tokens.colorSubtleBackgroundSelected,
        color: tokens.colorNeutralForeground1,
        fontWeight: tokens.fontWeightSemibold,
        '::before': {
            content: '""',
            position: 'absolute',
            left: '0',
            top: '8px',
            bottom: '8px',
            width: '3px',
            borderRadius: '2px',
            backgroundColor: tokens.colorCompoundBrandStroke,
        },
    },
    drop: {
        outline: `2px dashed ${tokens.colorBrandStroke1}`,
        backgroundColor: tokens.colorBrandBackground2,
    },
    chevron: {width: '16px', display: 'grid', placeItems: 'center', flexShrink: 0},
    label: {flexGrow: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap'},
    count: {color: tokens.colorNeutralForeground3},
    sep: {height: '1px', margin: '6px 8px', backgroundColor: tokens.colorNeutralStroke2},
})

export interface FolderTreeProps {
    folders: string[]
    counts: Map<string, number>
    total: number
    unfiled: number
    selected: string
    onSelect: (f: string) => void
    onDropHosts: (folder: string, hostIds: number[]) => void
    onRename: (folder: string) => void
    onDissolve: (folder: string) => void
}

export default function FolderTree(p: FolderTreeProps) {
    const s = useStyles()
    const tree = useMemo(() => buildTree(p.folders, p.counts), [p.folders, p.counts])
    const [collapsed, setCollapsed] = useState<Set<string>>(new Set())
    const [dropTarget, setDropTarget] = useState<string | null>(null)
    const [menu, setMenu] = useState<{ folder: string; target: PositioningVirtualElement } | null>(null)

    const toggle = (path: string) => setCollapsed(c => {
        const n = new Set(c)
        n.has(path) ? n.delete(path) : n.add(path)
        return n
    })

    const dropProps = (folder: string) => ({
        onDragOver: (e: React.DragEvent) => {
            if (e.dataTransfer.types.includes('application/x-termix-hosts')) {
                e.preventDefault()
                e.dataTransfer.dropEffect = 'move'
                setDropTarget(folder)
            }
        },
        onDragLeave: () => setDropTarget(t => (t === folder ? null : t)),
        onDrop: (e: React.DragEvent) => {
            e.preventDefault()
            setDropTarget(null)
            const ids = JSON.parse(e.dataTransfer.getData('application/x-termix-hosts') || '[]') as number[]
            if (ids.length) p.onDropHosts(folder, ids)
        },
    })

    const openMenu = (e: MouseEvent, folder: string) => {
        e.preventDefault()
        const {clientX: x, clientY: y} = e
        setMenu({folder, target: {getBoundingClientRect: () => DOMRect.fromRect({x, y, width: 0, height: 0})}})
    }

    const renderNode = (n: Node, depth: number) => {
        const open = !collapsed.has(n.path)
        return (
            <div key={n.path}>
                <div
                    className={mergeClasses(s.item, p.selected === n.path && s.selected, dropTarget === n.path && s.drop)}
                    style={{paddingLeft: 6 + depth * 16}}
                    onClick={() => p.onSelect(n.path)}
                    onDoubleClick={() => n.children.length && toggle(n.path)}
                    onContextMenu={e => openMenu(e, n.path)}
                    title={n.path}
                    {...dropProps(n.path)}
                >
                    <span className={s.chevron} onClick={e => {
                        e.stopPropagation()
                        toggle(n.path)
                    }}>
                        {n.children.length > 0 && (open ? <ChevronDown16Regular/> : <ChevronRight16Regular/>)}
                    </span>
                    {p.selected === n.path ? <FolderOpen20Regular/> : <Folder20Regular/>}
                    <span className={s.label}>{n.name}</span>
                    <Caption1 className={s.count}>{n.total}</Caption1>
                </div>
                {open && n.children.map(c => renderNode(c, depth + 1))}
            </div>
        )
    }

    return (
        <div className={s.tree}>
            <div className={mergeClasses(s.item, p.selected === ALL && s.selected)} style={{paddingLeft: 6}}
                 onClick={() => p.onSelect(ALL)}>
                <span className={s.chevron}/>
                <Server20Regular/>
                <span className={s.label}>Alle Hosts</span>
                <Caption1 className={s.count}>{p.total}</Caption1>
            </div>
            <div className={mergeClasses(s.item, p.selected === NONE && s.selected, dropTarget === '' && s.drop)}
                 style={{paddingLeft: 6}} onClick={() => p.onSelect(NONE)} {...dropProps('')}>
                <span className={s.chevron}/>
                <FolderProhibited20Regular/>
                <span className={s.label}>Ohne Ordner</span>
                <Caption1 className={s.count}>{p.unfiled}</Caption1>
            </div>
            <div className={s.sep}/>
            {tree.map(n => renderNode(n, 0))}

            <Menu open={!!menu} onOpenChange={(_, d) => !d.open && setMenu(null)}
                  positioning={{target: menu?.target}}>
                <MenuPopover>
                    <MenuList>
                        <MenuItem icon={<Edit20Regular/>} onClick={() => menu && p.onRename(menu.folder)}>
                            Umbenennen…
                        </MenuItem>
                        <MenuItem icon={<FolderProhibited20Regular/>} onClick={() => menu && p.onDissolve(menu.folder)}>
                            Ordner auflösen…
                        </MenuItem>
                    </MenuList>
                </MenuPopover>
            </Menu>
        </div>
    )
}
