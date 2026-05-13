import React, { useMemo } from 'react'
import type { TopologyData, TopoNode } from '../types'

const NODE_W = 140
const NODE_H = 50
const GAP_Y = 72
const MIN_GAP_X = NODE_W + 24

const icons: Record<string, (color: string) => React.ReactNode> = {
  isp: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-5 h-5">
      <circle cx="12" cy="12" r="10" />
      <path d="M2 12h20M12 2a15.3 15.3 0 014 10 15.3 15.3 0 01-4 10 15.3 15.3 0 01-4-10A15.3 15.3 0 0112 2z" />
    </svg>
  ),
  ont: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-5 h-5">
      <rect x="3" y="4" width="18" height="16" rx="2" />
      <circle cx="7" cy="16" r="1.5" fill={c} />
      <circle cx="11" cy="16" r="1.5" fill={c} />
      <path d="M7 9h10M7 12h6" strokeLinecap="round" />
    </svg>
  ),
  router: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-5 h-5">
      <rect x="2" y="14" width="20" height="7" rx="2" />
      <path d="M6 18h.01M10 18h.01" />
      <path d="M12 3v5M7 8h10" strokeLinecap="round" />
    </svg>
  ),
  device: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-5 h-5">
      <rect x="2" y="3" width="20" height="14" rx="2" />
      <line x1="8" y1="21" x2="16" y2="21" />
      <line x1="12" y1="17" x2="12" y2="21" />
    </svg>
  ),
  nas: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-5 h-5">
      <rect x="4" y="2" width="16" height="20" rx="2" />
      <line x1="8" y1="6" x2="16" y2="6" />
      <line x1="8" y1="10" x2="16" y2="10" />
      <circle cx="12" cy="17" r="2" />
    </svg>
  ),
  media: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-5 h-5">
      <rect x="2" y="3" width="20" height="14" rx="2" />
      <polygon points="10,7 16,10 10,13" fill={c} />
      <line x1="8" y1="21" x2="16" y2="21" />
      <line x1="12" y1="17" x2="12" y2="21" />
    </svg>
  ),
  printer: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-5 h-5">
      <rect x="6" y="2" width="12" height="6" rx="1" />
      <rect x="3" y="8" width="18" height="10" rx="2" />
      <rect x="7" y="15" width="10" height="6" rx="1" />
    </svg>
  ),
  camera: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-5 h-5">
      <rect x="2" y="6" width="20" height="14" rx="2" />
      <circle cx="12" cy="13" r="4" />
      <path d="M8 2h8l2 4H6z" />
    </svg>
  ),
}

const devTypeIcon = (devType: string | undefined) => {
  if (!devType) return undefined
  return icons[devType]
}

const typeColor: Record<string, string> = {
  isp: '#3b82f6',
  ont: '#eab308',
  router: '#f97316',
  device: '#10b981',
}

function NodeBox({ node, x, y, selected, onSelect }: {
  node: TopoNode; x: number; y: number
  selected: boolean; onSelect: () => void
}) {
  const color = node.online ? (typeColor[node.type] || '#6b7280') : '#6b7280'
  const icon = devTypeIcon(node.dev_type) || icons[node.type]

  return (
    <g
      transform={`translate(${x - NODE_W / 2}, ${y - NODE_H / 2})`}
      onClick={onSelect}
      style={{ cursor: 'pointer' }}
    >
      <rect
        width={NODE_W} height={NODE_H} rx={10}
        fill={selected ? color + '25' : color + '12'}
        stroke={selected ? color : color + '40'}
        strokeWidth={selected ? 1.5 : 1}
      />
      <foreignObject x={8} y={9} width={20} height={20}>
        {icon?.(color)}
      </foreignObject>
      <text x={34} y={20} fontSize={10} fill="#e5e7eb" fontWeight={500}>
        {node.label.length > 14 ? node.label.slice(0, 13) + '…' : node.label}
      </text>
      {node.ip && (
        <text x={34} y={34} fontSize={8} fill="#6b7280">{node.ip}</text>
      )}
      {!node.online && (
        <circle cx={NODE_W - 10} cy={10} r={3.5} fill="#ef4444" />
      )}
    </g>
  )
}

interface TopologyMapProps {
  data: TopologyData
  selectedId?: string | null
  onSelectNode?: (id: string | null) => void
}

export default function TopologyMap({ data, selectedId, onSelectNode }: TopologyMapProps) {
  const layout = useMemo(() => {
    const children = new Map<string, string[]>()
    for (const e of data.edges) {
      const list = children.get(e.from) || []
      list.push(e.to)
      children.set(e.from, list)
    }

    const layers: string[][] = []
    const visited = new Set<string>()
    let current = data.nodes.filter(n => n.type === 'isp').map(n => n.id)
    if (current.length === 0 && data.nodes.length > 0) current = [data.nodes[0].id]

    while (current.length > 0) {
      layers.push(current)
      for (const id of current) visited.add(id)
      const next: string[] = []
      for (const id of current) {
        for (const childId of children.get(id) || []) {
          if (!visited.has(childId)) next.push(childId)
        }
      }
      current = next
    }

    for (const n of data.nodes) {
      if (!visited.has(n.id)) {
        layers[layers.length - 1]?.push(n.id) || layers.push([n.id])
      }
    }

    const maxWidth = Math.max(...layers.map(l => l.length))
    const gapX = Math.max(MIN_GAP_X, Math.min(200, 600 / Math.max(maxWidth, 1)))

    const positions: Record<string, { x: number; y: number }> = {}
    for (let li = 0; li < layers.length; li++) {
      const nodes = layers[li]
      for (let ni = 0; ni < nodes.length; ni++) {
        positions[nodes[ni]] = {
          x: (ni - (nodes.length - 1) / 2) * gapX,
          y: li * GAP_Y,
        }
      }
    }

    const svgW = Math.max(320, maxWidth * gapX + NODE_W)
    const svgH = layers.length * GAP_Y + NODE_H

    return { positions, svgW, svgH }
  }, [data])

  const cx = layout.svgW / 2

  return (
    <svg
      viewBox={`0 0 ${layout.svgW} ${layout.svgH}`}
      className="w-full"
      style={{ maxHeight: 420 }}
      preserveAspectRatio="xMidYMid meet"
    >
      {data.edges.map((e, i) => {
        const from = layout.positions[e.from]
        const to = layout.positions[e.to]
        if (!from || !to) return null
        const x1 = cx + from.x
        const y1 = from.y + NODE_H
        const x2 = cx + to.x
        const y2 = to.y
        const my = (y1 + y2) / 2
        return (
          <g key={i}>
            <path
              d={`M${x1},${y1} C${x1},${my} ${x2},${my} ${x2},${y2}`}
              fill="none"
              stroke={e.type === 'wifi' ? '#a855f7' : '#374151'}
              strokeWidth={1.5}
              strokeDasharray={e.type === 'wifi' ? '4 2' : undefined}
            />
            {e.label && (
              <text x={(x1 + x2) / 2} y={my - 4} fontSize={8} fill="#6b7280" textAnchor="middle">
                {e.label}
              </text>
            )}
          </g>
        )
      })}
      {data.nodes.map(n => {
        const pos = layout.positions[n.id]
        if (!pos) return null
        return (
          <NodeBox
            key={n.id} node={n}
            x={cx + pos.x} y={pos.y + NODE_H / 2}
            selected={selectedId === n.id}
            onSelect={() => onSelectNode?.(selectedId === n.id ? null : n.id)}
          />
        )
      })}
    </svg>
  )
}
