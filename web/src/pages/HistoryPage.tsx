import { useEffect, useState, useMemo } from 'react'
import { fetchMetricHistory } from '../api'
import type { MetricPoint } from '../types'

function fmt(v: number | undefined, d = 1): string {
  if (v === undefined) return '—'
  const factor = 10 ** d
  return (Math.round(v * factor) / factor).toString()
}

function smoothPath(pts: { x: number; y: number }[]): string {
  if (pts.length < 2) return ''
  if (pts.length === 2) return `M${pts[0].x},${pts[0].y} L${pts[1].x},${pts[1].y}`
  let d = `M${pts[0].x},${pts[0].y}`
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i - 1] ?? pts[i]
    const p1 = pts[i]
    const p2 = pts[i + 1]
    const p3 = pts[i + 2] ?? p2
    const cp1x = p1.x + (p2.x - p0.x) / 6
    const cp1y = p1.y + (p2.y - p0.y) / 6
    const cp2x = p2.x - (p3.x - p1.x) / 6
    const cp2y = p2.y - (p3.y - p1.y) / 6
    d += ` C${cp1x},${cp1y} ${cp2x},${cp2y} ${p2.x},${p2.y}`
  }
  return d
}

function TrendChart({ title, unit, points, color }: { title: string; unit: string; points: MetricPoint[]; color: string }) {
  const chartData = useMemo(() => {
    if (points.length < 2) return null
    const values = points.map(p => p.value)
    const max = Math.max(...values) * 1.1 || 1
    const min = Math.min(...values) * 0.9
    const range = max - min || 1
    const w = 500
    const h = 120
    const coords = values.map((v, i) => ({
      x: (i / (values.length - 1)) * w,
      y: h - 4 - ((v - min) / range) * (h - 8),
    }))
    const line = smoothPath(coords)
    const last = coords[coords.length - 1]
    const area = `${line} L${last.x},${h} L${coords[0].x},${h} Z`
    const avg = values.reduce((a, b) => a + b, 0) / values.length
    return { line, area, w, h, latest: values[values.length - 1], avg }
  }, [points])

  return (
    <div className="bg-gray-800/40 rounded-xl border border-gray-700/50 p-4">
      <div className="flex items-baseline justify-between mb-3">
        <span className="text-sm text-gray-400">{title}</span>
        {chartData && (
          <div className="flex items-baseline gap-1">
            <span className="text-lg font-bold text-white">{fmt(chartData.latest)}</span>
            <span className="text-xs text-gray-500">{unit}</span>
          </div>
        )}
      </div>
      {chartData ? (
        <>
          <svg viewBox={`0 0 ${chartData.w} ${chartData.h}`} className="w-full" style={{ height: chartData.h }} preserveAspectRatio="none">
            <defs>
              <linearGradient id={`trend-${title}`} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={color} stopOpacity="0.2" />
                <stop offset="100%" stopColor={color} stopOpacity="0.02" />
              </linearGradient>
            </defs>
            <path d={chartData.area} fill={`url(#trend-${title})`} />
            <path d={chartData.line} fill="none" stroke={color} strokeWidth="2" strokeLinecap="round" />
          </svg>
          <div className="flex justify-between items-center mt-1">
            <span className="text-xs text-gray-600">
              {new Date(points[0].timestamp).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}
            </span>
            <span className="text-xs text-gray-600">
              avg {fmt(chartData.avg)} {unit}
            </span>
            <span className="text-xs text-gray-600">
              {new Date(points[points.length - 1].timestamp).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}
            </span>
          </div>
        </>
      ) : (
        <div className="h-[120px] flex items-center justify-center text-gray-600 text-sm">No data</div>
      )}
    </div>
  )
}

const ranges = [
  { label: '24h', value: 24 },
  { label: '7d', value: 168 },
  { label: '30d', value: 720 },
]

const metricConfigs = [
  { key: 'download_speed', title: 'Download Speed', unit: 'Mbps', color: '#f97316' },
  { key: 'upload_speed', title: 'Upload Speed', unit: 'Mbps', color: '#a855f7' },
  { key: 'ping_latency', title: 'Latency', unit: 'ms', color: '#3b82f6' },
  { key: 'dns_latency', title: 'DNS Response', unit: 'ms', color: '#10b981' },
]

export default function HistoryPage() {
  const [hours, setHours] = useState(24)
  const [metrics, setMetrics] = useState<Record<string, MetricPoint[]>>({})
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    setLoading(true)
    Promise.all(
      metricConfigs.map(m => fetchMetricHistory(m.key, hours))
    ).then(results => {
      const map: Record<string, MetricPoint[]> = {}
      metricConfigs.forEach((m, i) => { map[m.key] = results[i] })
      setMetrics(map)
      setLoading(false)
    })
  }, [hours])

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-lg font-semibold text-gray-200">History</h1>
        <div className="flex gap-1 bg-gray-800/50 rounded-lg p-0.5">
          {ranges.map(r => (
            <button
              key={r.value}
              onClick={() => setHours(r.value)}
              className={`px-3 py-1.5 text-xs rounded-md transition-colors ${
                hours === r.value ? 'bg-gray-700 text-white' : 'text-gray-400 hover:text-white'
              }`}
            >
              {r.label}
            </button>
          ))}
        </div>
      </div>

      {loading ? (
        <div className="text-center text-gray-600 py-20 text-sm">Loading...</div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {metricConfigs.map(m => (
            <TrendChart key={m.key} title={m.title} unit={m.unit} points={metrics[m.key] || []} color={m.color} />
          ))}
        </div>
      )}
    </div>
  )
}
