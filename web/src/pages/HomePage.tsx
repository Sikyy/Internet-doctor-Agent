import { useEffect, useState, useCallback, useRef, useMemo } from 'react'
import NumberFlow from '@number-flow/react'
import SpeedTestEngine from '@cloudflare/speedtest'
import EventCard from '../components/EventCard'
import TopologyMap from '../components/TopologyMap'
import { fetchEvents, fetchDashboard, runCollect, submitSpeedTest, fetchNetworkInfo, fetchMetricHistory, fetchTopology, detectRouter } from '../api'
import { useWebSocket } from '../ws'
import type { Event, DashboardData, NetworkInfo, MetricPoint, TopologyData, RouterDetectResult } from '../types'

function fmt(v: number | undefined, d = 1): string {
  if (v === undefined) return '—'
  const factor = 10 ** d
  return (Math.round(v * factor) / factor).toString()
}

type TestPhase = 'idle' | 'download' | 'upload' | 'other' | 'done'

const speedFormat = { minimumFractionDigits: 1, maximumFractionDigits: 1 } as const
const speedTiming = { duration: 600, easing: 'ease-out' } as const

function SpeedNumber({ value, className }: { value: number | undefined; className?: string }) {
  if (value === undefined) return <span className={className}>—</span>
  return (
    <NumberFlow
      value={value}
      format={speedFormat}
      transformTiming={speedTiming}
      spinTiming={speedTiming}
      className={className}
      willChange
    />
  )
}

type LivePoint = { value: number; time: number }

// Catmull-Rom for historical sparklines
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

// Monotone cubic: S-curve between points, no overshoot (Cloudflare style)
function monotonePath(pts: { x: number; y: number }[]): string {
  if (pts.length < 2) return ''
  if (pts.length === 2) return `M${pts[0].x},${pts[0].y} L${pts[1].x},${pts[1].y}`
  let d = `M${pts[0].x},${pts[0].y}`
  for (let i = 0; i < pts.length - 1; i++) {
    const p1 = pts[i]
    const p2 = pts[i + 1]
    const dx = (p2.x - p1.x) / 3
    d += ` C${p1.x + dx},${p1.y} ${p2.x - dx},${p2.y} ${p2.x},${p2.y}`
  }
  return d
}

function Sparkline({ points, color, height = 48 }: { points: number[]; color: string; height?: number }) {
  const pathData = useMemo(() => {
    if (points.length < 2) return null
    const max = Math.max(...points) * 1.1 || 1
    const min = Math.min(...points) * 0.9
    const range = max - min || 1
    const w = 300
    const coords = points.map((v, i) => ({
      x: (i / (points.length - 1)) * w,
      y: height - ((v - min) / range) * (height - 4),
    }))
    const line = smoothPath(coords)
    const last = coords[coords.length - 1]
    const area = `${line} L${last.x},${height} L${coords[0].x},${height} Z`
    return { line, area, w }
  }, [points, height])

  if (!pathData) return null
  return (
    <svg viewBox={`0 0 ${pathData.w} ${height}`} className="w-full" style={{ height }} preserveAspectRatio="none">
      <defs>
        <linearGradient id={`area-${color}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={color} stopOpacity="0.3" />
          <stop offset="100%" stopColor={color} stopOpacity="0.02" />
        </linearGradient>
      </defs>
      <path d={pathData.area} fill={`url(#area-${color})`} />
      <path d={pathData.line} fill="none" stroke={color} strokeWidth="2" strokeLinecap="round" />
    </svg>
  )
}

function LiveChart({ points, color, height = 48, p90 }: { points: LivePoint[]; color: string; height?: number; p90?: number }) {
  const chartData = useMemo(() => {
    if (points.length < 2) return null
    const values = points.map(p => p.value)
    const maxVal = Math.max(...values) * 1.15 || 1
    const minVal = 0
    const range = maxVal || 1
    const minTime = points[0].time
    const maxTime = points[points.length - 1].time
    const timeRange = maxTime - minTime || 1

    const w = 590
    const pad = 2
    const coords = points.map(p => ({
      x: pad + ((p.time - minTime) / timeRange) * (w - 2 * pad),
      y: height - ((p.value - minVal) / range) * (height - 4),
    }))

    const line = monotonePath(coords)
    const last = coords[coords.length - 1]
    const area = `${line} L${last.x},${height} L${coords[0].x},${height} Z`
    const p90y = p90 !== undefined ? height - ((p90 - minVal) / range) * (height - 4) : null

    return { line, area, coords, p90y, w }
  }, [points, height, p90])

  if (!chartData) return null
  return (
    <svg viewBox={`0 0 ${chartData.w} ${height}`} className="w-full" style={{ height }} preserveAspectRatio="none">
      <defs>
        <linearGradient id={`live-${color}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={color} stopOpacity="0.25" />
          <stop offset="100%" stopColor={color} stopOpacity="0.02" />
        </linearGradient>
      </defs>
      <path d={chartData.area} fill={`url(#live-${color})`} />
      {chartData.p90y !== null && (
        <g opacity="0.35">
          <line x1={2} x2={chartData.w - 2} y1={chartData.p90y} y2={chartData.p90y} stroke={color} strokeWidth="1" strokeDasharray="4 2" />
          <text x={4} y={chartData.p90y - 4} fontSize="9" fill={color}>P90</text>
        </g>
      )}
      <path d={chartData.line} fill="none" stroke={color} strokeWidth="2" />
      {chartData.coords.map((c, i) => (
        <circle key={i} cx={c.x} cy={c.y} r="2" fill={color} />
      ))}
    </svg>
  )
}

function QualityBadge({ label, level }: { label: string; level: 'good' | 'fair' | 'bad' | 'unknown' }) {
  const styles = { good: 'text-green-400', fair: 'text-yellow-400', bad: 'text-red-400', unknown: 'text-gray-500' }
  const labels = { good: 'Good', fair: 'Fair', bad: 'Bad', unknown: '—' }
  return (
    <div className="flex-1 text-center">
      <div className="text-xs text-gray-500 mb-0.5">{label}</div>
      <div className={`text-sm font-semibold ${styles[level]}`}>{labels[level]}</div>
    </div>
  )
}

function PluginDot({ name, healthy }: { name: string; healthy: boolean }) {
  const short = name.replace(/^(collector|analyzer|executor|notifier)-/, '')
  return (
    <div className="flex items-center gap-1.5" title={name}>
      <span className={`w-1.5 h-1.5 rounded-full ${healthy ? 'bg-green-400' : 'bg-red-400'}`} />
      <span className="text-xs text-gray-500">{short}</span>
    </div>
  )
}

function computeQuality(download?: number, latency?: number, loss?: number) {
  const streaming = download === undefined ? 'unknown' : download >= 25 && (latency ?? 999) < 150 ? 'good' : download >= 10 ? 'fair' : 'bad'
  const gaming = latency === undefined ? 'unknown' : latency < 50 && (loss ?? 0) < 1 ? 'good' : latency < 100 ? 'fair' : 'bad'
  const calling = download === undefined ? 'unknown' : download >= 5 && (latency ?? 999) < 150 && (loss ?? 0) < 2 ? 'good' : download >= 2 && (latency ?? 999) < 300 ? 'fair' : 'bad'
  return { streaming, gaming, calling } as Record<string, 'good' | 'fair' | 'bad' | 'unknown'>
}

export default function HomePage() {
  const [events, setEvents] = useState<Event[]>([])
  const [dashboard, setDashboard] = useState<DashboardData | null>(null)
  const [netInfo, setNetInfo] = useState<NetworkInfo | null>(null)
  const [dlHistory, setDlHistory] = useState<number[]>([])
  const [ulHistory, setUlHistory] = useState<number[]>([])
  const [collecting, setCollecting] = useState(false)
  const [topology, setTopology] = useState<TopologyData | null>(null)
  const [routerDetect, setRouterDetect] = useState<RouterDetectResult | null>(null)
  const [testPhase, setTestPhase] = useState<TestPhase>('idle')
  const [liveDownload, setLiveDownload] = useState<number | undefined>()
  const [liveUpload, setLiveUpload] = useState<number | undefined>()
  const [liveDlCurve, setLiveDlCurve] = useState<LivePoint[]>([])
  const [liveUlCurve, setLiveUlCurve] = useState<LivePoint[]>([])
  const collectingRef = useRef(false)

  const load = async () => {
    const [evts, dash, info] = await Promise.all([
      fetchEvents(), fetchDashboard(), fetchNetworkInfo()
    ])
    setEvents(evts)
    setDashboard(dash)
    setNetInfo(info)
    const [dlH, ulH] = await Promise.all([
      fetchMetricHistory('download_speed', 24),
      fetchMetricHistory('upload_speed', 24),
    ])
    setDlHistory(dlH.map((p: MetricPoint) => p.value))
    setUlHistory(ulH.map((p: MetricPoint) => p.value))
    fetchTopology().then(setTopology).catch(() => {})
  }

  useEffect(() => { load() }, [])

  const handleWS = useCallback((data: any) => {
    if (data.type === 'speed_progress') return
    if (data.type) setEvents(prev => [data, ...prev].slice(0, 20))
  }, [])

  useWebSocket(handleWS)

  const engineRef = useRef<SpeedTestEngine | null>(null)

  useEffect(() => {
    return () => { engineRef.current?.pause() }
  }, [])

  async function handleCollect() {
    if (collectingRef.current) return
    collectingRef.current = true
    setCollecting(true)
    setTestPhase('other')
    setLiveDownload(undefined)
    setLiveUpload(undefined)
    setLiveDlCurve([])
    setLiveUlCurve([])

    const otherCollectors = runCollect('collector-speedtest').catch(() => {})

    try {
      const engine = new SpeedTestEngine({ autoStart: true })
      engineRef.current = engine

      await new Promise<void>((resolve) => {
        engine.onResultsChange = ({ type }: { type: string }) => {
          if (type === 'download') {
            setTestPhase('download')
            const dl = engine.results.getDownloadBandwidth()
            if (dl) setLiveDownload(dl / 1_000_000)
            const pts = engine.results.getDownloadBandwidthPoints()
            if (pts.length) {
              setLiveDlCurve(pts.map(p => ({ value: p.bps / 1_000_000, time: p.measTime })))
            }
          } else if (type === 'upload') {
            setTestPhase('upload')
            const ul = engine.results.getUploadBandwidth()
            if (ul) setLiveUpload(ul / 1_000_000)
            const pts = engine.results.getUploadBandwidthPoints()
            if (pts.length) {
              setLiveUlCurve(pts.map(p => ({ value: p.bps / 1_000_000, time: p.measTime })))
            }
          }
        }

        engine.onFinish = async (results) => {
          const summary = results.getSummary()
          await submitSpeedTest({
            download: (summary.download ?? 0) / 1_000_000,
            upload: (summary.upload ?? 0) / 1_000_000,
            latency: summary.latency,
            jitter: summary.jitter,
          })
          resolve()
        }

        engine.onError = () => {}
      })
    } catch { /* ignore */ }

    await otherCollectors
    await load()
    setCollecting(false)
    setTestPhase('idle')
    collectingRef.current = false
    engineRef.current = null
  }

  const m = dashboard?.metrics || {}
  const download = m['collector-speedtest.download_speed']?.value
  const upload = m['collector-speedtest.upload_speed']?.value
  const ping = m['collector-ping.ping_latency']?.value
  const loss = m['collector-ping.ping_loss']?.value
  const dns = m['collector-dns.dns_latency']?.value
  const hops = m['collector-ping.traceroute_hops']?.value

  let pingTarget = '', dnsResolver = ''
  try { pingTarget = JSON.parse(m['collector-ping.ping_latency']?.tags || '{}').target || '' } catch {}
  try { dnsResolver = JSON.parse(m['collector-dns.dns_latency']?.tags || '{}').resolver || '' } catch {}

  const lastCheck = m['collector-speedtest.download_speed']?.timestamp
    ? new Date(m['collector-speedtest.download_speed'].timestamp).toLocaleTimeString()
    : null

  const quality = computeQuality(download, ping, loss)

  if (!dashboard?.has_data && !collecting) {
    return (
      <div className="flex flex-col items-center justify-center py-24 space-y-6">
        <div className="text-5xl">📡</div>
        <div>
          <h1 className="text-xl font-semibold text-center text-gray-200">Internet Doctor</h1>
          <p className="text-gray-500 text-sm text-center mt-1">Run a network check to see your connection details</p>
        </div>
        <button className="px-8 py-3 rounded-full text-sm font-medium bg-gradient-to-r from-orange-500 to-orange-400 hover:from-orange-400 hover:to-orange-300 text-white shadow-lg shadow-orange-500/20 transition-all" onClick={handleCollect}>
          Start Test
        </button>
        {/* Network Environment even before first test */}
        {netInfo && (
          <div className="w-full max-w-md mt-8 bg-gray-800/40 rounded-xl border border-gray-700/50 p-4 text-xs text-gray-400 space-y-1">
            {netInfo.public_ip && <div><span className="text-gray-500 w-20 inline-block">Public IP</span> {netInfo.public_ip}</div>}
            {netInfo.local_ip && <div><span className="text-gray-500 w-20 inline-block">Local IP</span> {netInfo.local_ip}</div>}
            {netInfo.isp && <div><span className="text-gray-500 w-20 inline-block">Network</span> {netInfo.isp}</div>}
            {netInfo.gateway && <div><span className="text-gray-500 w-20 inline-block">Gateway</span> {netInfo.gateway}</div>}
          </div>
        )}
      </div>
    )
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <h1 className="text-lg font-semibold text-gray-200">Your Internet Speed</h1>
        <div className="flex items-center gap-3">
          <button
            className={`px-4 py-1.5 rounded-full text-xs font-medium transition-all ${collecting ? 'bg-gray-700 text-gray-400' : 'bg-orange-500/10 text-orange-400 hover:bg-orange-500/20 border border-orange-500/30'}`}
            onClick={handleCollect} disabled={collecting}
          >
            {collecting ? 'Testing...' : 'Retest'}
          </button>
        </div>
      </div>

      {/* Speed Results — always visible when has_data or testing */}
      {(dashboard?.has_data || collecting) && (
        <div className="grid grid-cols-1 md:grid-cols-5 gap-6">
          {/* Left: Download & Upload */}
          <div className="md:col-span-3 space-y-6">
            {/* Download */}
            <div>
              <div className="flex items-center gap-2 mb-1">
                <span className="text-sm text-gray-400">Download</span>
                {testPhase === 'download' && <span className="w-1.5 h-1.5 rounded-full bg-orange-500 animate-pulse" />}
              </div>
              <div className="flex items-baseline gap-2">
                <SpeedNumber
                  value={testPhase === 'download' || testPhase === 'upload' ? liveDownload : download}
                  className={`text-5xl font-bold tracking-tight ${testPhase === 'download' ? 'text-orange-400' : 'text-white'}`}
                />
                <span className="text-lg text-gray-400">Mbps</span>
              </div>
              {/* Live curve during download test */}
              {collecting && liveDlCurve.length >= 2 && (
                <div className="mt-2">
                  <LiveChart points={liveDlCurve} color="#f97316" p90={liveDownload} />
                </div>
              )}
              {/* Historical sparkline when idle */}
              {!collecting && dlHistory.length >= 2 && (
                <div className="mt-2">
                  <Sparkline points={dlHistory} color="#f97316" />
                  <div className="flex justify-between text-xs text-gray-600 mt-0.5">
                    <span>24h ago</span>
                    <span>now</span>
                  </div>
                </div>
              )}
            </div>

            {/* Upload */}
            <div>
              <div className="flex items-center gap-2 mb-1">
                <span className="text-sm text-gray-400">Upload</span>
                {testPhase === 'upload' && <span className="w-1.5 h-1.5 rounded-full bg-purple-500 animate-pulse" />}
              </div>
              <div className="flex items-baseline gap-2">
                <SpeedNumber
                  value={collecting ? liveUpload : upload}
                  className={`text-3xl font-bold tracking-tight ${testPhase === 'upload' ? 'text-purple-400' : (liveUpload !== undefined || upload !== undefined) ? 'text-white' : 'text-gray-600'}`}
                />
                <span className="text-sm text-gray-400">Mbps</span>
              </div>
              {/* Live curve during upload test */}
              {collecting && liveUlCurve.length >= 2 && (
                <div className="mt-2">
                  <LiveChart points={liveUlCurve} color="#a855f7" height={36} p90={liveUpload} />
                </div>
              )}
              {/* Historical sparkline when idle */}
              {!collecting && ulHistory.length >= 2 && (
                <div className="mt-2">
                  <Sparkline points={ulHistory} color="#a855f7" height={36} />
                </div>
              )}
            </div>

            {/* Phase indicator during other collectors */}
            {collecting && testPhase === 'other' && (
              <div className="flex items-center gap-2 text-sm text-gray-500">
                <span className="w-1.5 h-1.5 rounded-full bg-gray-500 animate-pulse" />
                Measuring network...
              </div>
            )}
          </div>

          {/* Right: Latency, Loss, DNS */}
          <div className="md:col-span-2 space-y-5">
            <div>
              <div className="text-sm text-gray-400 mb-1">Latency</div>
              <div className="flex items-baseline gap-2">
                <span className="text-4xl font-bold text-white tracking-tight">{fmt(ping)}</span>
                <span className="text-sm text-gray-400">ms</span>
              </div>
              {pingTarget && <div className="text-xs text-gray-600 mt-0.5">to {pingTarget}</div>}
            </div>
            <div>
              <div className="text-sm text-gray-400 mb-1">Packet Loss</div>
              <div className="flex items-baseline gap-2">
                <span className="text-4xl font-bold text-white tracking-tight">{fmt(loss, 2)}</span>
                <span className="text-sm text-gray-400">%</span>
              </div>
            </div>
            <div>
              <div className="text-sm text-gray-400 mb-1">DNS Response</div>
              <div className="flex items-baseline gap-2">
                <span className="text-4xl font-bold text-white tracking-tight">{fmt(dns)}</span>
                <span className="text-sm text-gray-400">ms</span>
              </div>
              {dnsResolver && <div className="text-xs text-gray-600 mt-0.5">{dnsResolver}</div>}
            </div>
            {hops !== undefined && hops > 0 && (
              <div>
                <div className="text-sm text-gray-400 mb-1">Traceroute</div>
                <div className="flex items-baseline gap-2">
                  <span className="text-2xl font-bold text-white tracking-tight">{hops}</span>
                  <span className="text-sm text-gray-400">hops</span>
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      {/* Timestamp */}
      {dashboard?.has_data && !collecting && lastCheck && (
        <div className="text-xs text-gray-600">Measured at {lastCheck}</div>
      )}

      {/* Network Quality Score */}
      {dashboard?.has_data && !collecting && (
        <div className="bg-gray-800/40 rounded-xl border border-gray-700/50 p-4">
          <div className="text-sm font-medium text-gray-300 mb-3">Network Quality</div>
          <div className="flex divide-x divide-gray-700">
            <QualityBadge label="Video Streaming" level={quality.streaming} />
            <QualityBadge label="Online Gaming" level={quality.gaming} />
            <QualityBadge label="Video Calling" level={quality.calling} />
          </div>
        </div>
      )}

      {/* Network Environment */}
      {netInfo && (netInfo.public_ip || netInfo.local_ip) && (
        <div className="bg-gray-800/40 rounded-xl border border-gray-700/50 p-4">
          <div className="text-sm font-medium text-gray-300 mb-3">Network Environment</div>
          <div className="grid grid-cols-2 gap-x-8 gap-y-2 text-sm">
            {netInfo.public_ip && (
              <div className="flex justify-between">
                <span className="text-gray-500">Public IP</span>
                <span className="text-gray-300">{netInfo.public_ip}</span>
              </div>
            )}
            {netInfo.local_ip && (
              <div className="flex justify-between">
                <span className="text-gray-500">Local IP</span>
                <span className="text-gray-300">{netInfo.local_ip}</span>
              </div>
            )}
            {netInfo.isp && (
              <div className="flex justify-between">
                <span className="text-gray-500">ISP</span>
                <span className="text-gray-300">{netInfo.isp}</span>
              </div>
            )}
            {netInfo.gateway && (
              <div className="flex justify-between">
                <span className="text-gray-500">Gateway</span>
                <span className="text-gray-300">{netInfo.gateway}</span>
              </div>
            )}
            {netInfo.connection_type && (
              <div className="flex justify-between">
                <span className="text-gray-500">Connection</span>
                <span className="text-gray-300">{netInfo.connection_type}</span>
              </div>
            )}
            {netInfo.location && (
              <div className="flex justify-between">
                <span className="text-gray-500">Location</span>
                <span className="text-gray-300">{netInfo.location}</span>
              </div>
            )}
          </div>
        </div>
      )}

      {/* Network Topology */}
      {topology && topology.nodes.length > 1 && (
        <div className="bg-gray-800/40 rounded-xl border border-gray-700/50 p-4">
          <div className="flex items-center justify-between mb-3">
            <div className="text-sm font-medium text-gray-300">Network Topology</div>
            {!routerDetect && (
              <button
                className="text-xs text-blue-400 hover:text-blue-300"
                onClick={async () => {
                  const result = await detectRouter()
                  setRouterDetect(result)
                  if (result.detected) {
                    fetchTopology().then(setTopology)
                  }
                }}
              >
                Detect Router
              </button>
            )}
            {routerDetect?.detected && (
              <span className="text-xs text-green-400">
                {routerDetect.info?.brand} detected
              </span>
            )}
          </div>
          <TopologyMap data={topology} />
        </div>
      )}

      {/* Plugin Status */}
      {dashboard && dashboard.plugins.length > 0 && (
        <div className="flex items-center justify-between bg-gray-800/30 rounded-lg px-4 py-2.5 border border-gray-800/50">
          <div className="flex items-center gap-4 flex-wrap">
            {dashboard.plugins.map(p => <PluginDot key={p.name} name={p.name} healthy={p.healthy} />)}
          </div>
          {dashboard.diagnosis_total > 0 && (
            <div className="text-xs text-gray-500">
              {dashboard.diagnosis_total} diagnoses
              {dashboard.diag_unresolved > 0 && <span className="text-yellow-500 ml-1">({dashboard.diag_unresolved} open)</span>}
            </div>
          )}
        </div>
      )}

      {/* Recent Activity */}
      {events.length > 0 && (
        <div className="space-y-3">
          <h2 className="text-gray-500 text-xs font-semibold uppercase tracking-wider">Recent Activity</h2>
          {events.map(e => <EventCard key={e.id} event={e} />)}
        </div>
      )}
    </div>
  )
}
