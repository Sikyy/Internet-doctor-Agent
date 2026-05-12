import React, { useMemo } from 'react'
import type { TopologyData, TopoNode } from '../types'

const NODE_W = 120
const NODE_H = 56
const GAP_Y = 80
const GAP_X = 140

const icons: Record<string, (color: string) => React.ReactNode> = {
  isp: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-6 h-6">
      <circle cx="12" cy="12" r="10" />
      <path d="M2 12h20M12 2a15.3 15.3 0 014 10 15.3 15.3 0 01-4 10 15.3 15.3 0 01-4-10A15.3 15.3 0 0112 2z" />
    </svg>
  ),
  router: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-6 h-6">
      <rect x="2" y="14" width="20" height="7" rx="2" />
      <path d="M6 18h.01M10 18h.01" />
      <path d="M12 3v5M7 8h10" strokeLinecap="round" />
    </svg>
  ),
  device: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-6 h-6">
      <rect x="2" y="3" width="20" height="14" rx="2" />
      <line x1="8" y1="21" x2="16" y2="21" />
      <line x1="12" y1="17" x2="12" y2="21" />
    </svg>
  ),
}

function NodeBox({ node, x, y }: { node: TopoNode; x: number; y: number }) {
  const color = node.online ? (node.type === 'isp' ? '#3b82f6' : node.type === 'router' ? '#f97316' : '#10b981') : '#6b7280'
  const icon = icons[node.type]

  return (
    <g transform={`translate(${x - NODE_W / 2}, ${y - NODE_H / 2})`}>
      <rect width={NODE_W} height={NODE_H} rx={12} fill={color + '15'} stroke={color + '40'} strokeWidth={1} />
      <foreignObject x={10} y={10} width={24} height={24}>
        {icon?.(color)}
      </foreignObject>
      <text x={42} y={22} fontSize={11} fill="#e5e7eb" fontWeight={500}>
        {node.label.length > 10 ? node.label.slice(0, 10) + '…' : node.label}
      </text>
      {node.ip && (
        <text x={42} y={38} fontSize={9} fill="#6b7280">{node.ip}</text>
      )}
      {!node.online && (
        <circle cx={NODE_W - 10} cy={10} r={4} fill="#ef4444" />
      )}
    </g>
  )
}

export default function TopologyMap({ data }: { data: TopologyData }) {
  const layout = useMemo(() => {
    const byType: Record<string, TopoNode[]> = { isp: [], router: [], device: [] }
    for (const n of data.nodes) {
      (byType[n.type] ??= []).push(n)
    }

    const positions: Record<string, { x: number; y: number }> = {}
    const layers = ['isp', 'router', 'device']

    layers.forEach((type, layerIdx) => {
      const nodes = byType[type] || []
      nodes.forEach((n, i) => {
        positions[n.id] = {
          x: (i - (nodes.length - 1) / 2) * GAP_X,
          y: layerIdx * GAP_Y,
        }
      })
    })

    const devices = byType.device || []
    const svgW = Math.max(400, devices.length * GAP_X + NODE_W)
    const svgH = layers.length * GAP_Y + NODE_H

    return { positions, svgW, svgH }
  }, [data])

  const cx = layout.svgW / 2

  return (
    <svg
      viewBox={`0 0 ${layout.svgW} ${layout.svgH}`}
      className="w-full"
      style={{ maxHeight: 320 }}
      preserveAspectRatio="xMidYMid meet"
    >
      {data.edges.map((e, i) => {
        const from = layout.positions[e.from]
        const to = layout.positions[e.to]
        if (!from || !to) return null
        const x1 = cx + from.x, y1 = from.y + NODE_H / 2
        const x2 = cx + to.x, y2 = to.y - NODE_H / 2 + GAP_Y
        return (
          <line
            key={i}
            x1={x1} y1={y1 + NODE_H / 2}
            x2={x2} y2={y2 - NODE_H / 2 + GAP_Y}
            stroke={e.type === 'wifi' ? '#a855f7' : '#374151'}
            strokeWidth={1.5}
            strokeDasharray={e.type === 'wifi' ? '4 2' : undefined}
          />
        )
      })}
      {data.nodes.map(n => {
        const pos = layout.positions[n.id]
        if (!pos) return null
        return <NodeBox key={n.id} node={n} x={cx + pos.x} y={pos.y + NODE_H / 2} />
      })}
    </svg>
  )
}
