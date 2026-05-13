import { useEffect, useState, useCallback, useRef, useMemo } from 'react'
import NumberFlow from '@number-flow/react'
import SpeedTestEngine from '@cloudflare/speedtest'
import EventCard from '../components/EventCard'
import TopologyMap from '../components/TopologyMap'
import WiFiSelector from '../components/WiFiSelector'
import { fetchEvents, fetchDashboard, runCollect, submitSpeedTest, fetchNetworkInfo, fetchMetricHistory, fetchTopology, detectRouter, fetchRouterClients, fetchTraffic, fetchRouterConfig, fullDiscovery } from '../api'
import { useWebSocket } from '../ws'
import type { Event, DashboardData, NetworkInfo, MetricPoint, TopologyData, TopoNode, TopoEdge, RouterDetectResult, RouterClient, WiFiGroup, DiscoveryResult } from '../types'

function fmtBytes(b: number): string {
  if (b < 1024) return b.toFixed(0) + ' B'
  if (b < 1024 * 1024) return (b / 1024).toFixed(1) + ' KB'
  return (b / 1024 / 1024).toFixed(1) + ' MB'
}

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

const devTypeLabels: Record<string, string> = {
  phone: 'Phone', laptop: 'Laptop', desktop: 'Desktop', pc: 'PC', tablet: 'Tablet',
  tv: 'Smart TV', game_console: 'Game Console', printer: 'Printer',
  nas: 'NAS', speaker: 'Speaker', smart_home: 'Smart Home', smart_light: 'Smart Light',
  camera: 'Camera', vacuum: 'Robot Vacuum', iot: 'IoT Device',
  router: 'Router', modem: 'Modem/CPE', sbc: 'SBC', vm: 'Virtual Machine',
  media: 'Media Device',
}

function devTypeLabel(dt?: string): string {
  if (!dt) return ''
  return devTypeLabels[dt] || dt
}

function buildTopologyFromDetect(result: RouterDetectResult, wifiGroups?: WiFiGroup[], discovery?: DiscoveryResult): TopologyData {
  const nodes: TopoNode[] = []
  const edges: TopoEdge[] = []
  const addedIPs = new Set<string>()

  // Multi-WAN or single ISP
  const wanLinks = result.wan_links || []
  if (wanLinks.length > 1) {
    for (let i = 0; i < wanLinks.length; i++) {
      const link = wanLinks[i]
      let label = 'Internet'
      if (link.type === '4g/5g') label = '4G/5G'
      else if (link.type === 'backup') label = 'Backup WAN'
      nodes.push({ id: `isp-${i}`, type: 'isp', label, ip: link.ip, online: link.status === 'up' })
    }
  } else {
    nodes.push({ id: 'isp', type: 'isp', label: 'Internet', online: true })
  }

  let parentID = wanLinks.length > 1 ? 'isp-0' : 'isp'

  if (result.is_ont && result.gateway_info) {
    nodes.push({
      id: 'ont', type: 'ont', label: result.gateway_info.model || 'ONT/Modem',
      ip: result.gateway_info.ip, online: true,
    })
    if (wanLinks.length > 1) {
      for (let i = 0; i < wanLinks.length; i++) {
        edges.push({ from: `isp-${i}`, to: 'ont', type: 'wan', label: wanLinks[i].name })
      }
    } else {
      edges.push({ from: parentID, to: 'ont', type: 'wan' })
    }
    parentID = 'ont'

    if (result.router && result.router.ip !== result.gateway_info.ip) {
      nodes.push({
        id: 'router', type: 'router', label: result.router.model || 'Router',
        ip: result.router.ip, online: true,
      })
      edges.push({ from: 'ont', to: 'router', type: 'lan' })
      parentID = 'router'
    }
  } else {
    nodes.push({
      id: 'router', type: 'router', label: result.gateway_info?.model || 'Router',
      ip: result.gateway || result.gateway_info?.ip, online: true,
    })
    if (wanLinks.length > 1) {
      for (let i = 0; i < wanLinks.length; i++) {
        edges.push({ from: `isp-${i}`, to: 'router', type: 'wan', label: wanLinks[i].name })
      }
    } else {
      edges.push({ from: parentID, to: 'router', type: 'wan' })
    }
    parentID = 'router'
  }

  if (result.devices) {
    for (const dev of result.devices) {
      if (dev.ip === result.gateway_info?.ip || dev.ip === result.router?.ip) continue
      nodes.push({
        id: 'scan-' + dev.ip, type: 'router', label: dev.model || dev.ip,
        ip: dev.ip, online: true,
      })
      edges.push({ from: parentID, to: 'scan-' + dev.ip, type: 'lan' })
      addedIPs.add(dev.ip)
    }
  }

  // Mesh AP nodes
  const meshClientMap = new Map<string, string>()
  if (result.mesh_nodes) {
    for (let i = 0; i < result.mesh_nodes.length; i++) {
      const mn = result.mesh_nodes[i]
      const apID = `ap-${i}`
      let label = mn.model || 'AP'
      if (mn.band) label += ` (${mn.band})`
      nodes.push({ id: apID, type: 'router', label, ip: mn.ip, online: mn.online })
      edges.push({
        from: parentID, to: apID,
        type: mn.conn_type === 'wifi' ? 'wifi' : 'lan',
      })
      if (mn.clients) {
        for (const c of mn.clients) meshClientMap.set(c.ip, apID)
      }
      if (mn.ip) addedIPs.add(mn.ip)
    }
  }

  if (result.lan_devices) {
    for (const dev of result.lan_devices) {
      if (addedIPs.has(dev.ip)) continue
      let label = dev.hostname || dev.vendor || dev.ip
      if (dev.is_local) label += ' (this device)'
      const nodeId = 'lan-' + (dev.mac || dev.ip)
      const connectTo = meshClientMap.get(dev.ip) || parentID
      nodes.push({
        id: nodeId, type: 'device', label, ip: dev.ip, online: true,
        dev_type: dev.dev_type,
      })
      edges.push({
        from: connectTo, to: nodeId,
        type: dev.conn_type === 'wifi' ? 'wifi' : 'lan',
      })
      addedIPs.add(dev.ip)
    }
  }

  // SSDP-discovered devices
  if (result.discovered_devices) {
    for (const disc of result.discovered_devices) {
      if (addedIPs.has(disc.ip) || disc.ip === result.gateway) continue
      const nodeId = 'ssdp-' + disc.ip
      const label = disc.hostname || disc.model || disc.ip
      nodes.push({
        id: nodeId, type: disc.type === 'router' ? 'router' : 'device',
        label, ip: disc.ip, online: true, dev_type: disc.type,
      })
      edges.push({ from: parentID, to: nodeId, type: 'lan' })
      addedIPs.add(disc.ip)
    }
  }

  // Enrich with discovery data
  if (discovery) {
    // UPnP WAN IP on ISP node
    if (discovery.wan?.external_ip) {
      const ispNode = nodes.find(n => n.type === 'isp')
      if (ispNode) ispNode.ip = discovery.wan.external_ip
    }

    // mDNS hostname enrichment for LAN devices
    if (discovery.mdns_devices?.length) {
      const mdnsMap = new Map(discovery.mdns_devices.filter(m => m.ip).map(m => [m.ip, m]))
      for (const node of nodes) {
        if (node.type !== 'device' || !node.ip) continue
        const m = mdnsMap.get(node.ip)
        if (m && node.label === node.ip) {
          node.label = m.name || m.hostname
          if (m.dev_type) node.dev_type = m.dev_type
        }
      }
    }

    // Double NAT indicator
    if (discovery.trace?.double_nat) {
      const routerNode = nodes.find(n => n.id === 'router')
      if (routerNode) routerNode.label += ' [Double NAT]'
    }
  }

  // WiFi AP nodes from user-selected groups
  if (wifiGroups && wifiGroups.length > 0) {
    const routerNode = nodes.find(n => n.id === 'router')
    for (let i = 0; i < wifiGroups.length; i++) {
      const group = wifiGroups[i]
      const stem = group.ssid_stem || group.bssid_prefix || ''
      if (!stem) continue
      const bands = [...new Set(group.networks.map(n => n.band))].join('/')

      if (i === 0 && routerNode) {
        routerNode.label += ` (${bands})`
      } else {
        const apId = `wifi-ap-${i}`
        nodes.push({
          id: apId, type: 'router',
          label: `${stem} (${bands})`,
          online: true,
        })
        edges.push({ from: parentID, to: apId, type: 'wifi' })
      }
    }
  }

  return { nodes, edges }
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
  const [selectedNode, setSelectedNode] = useState<string | null>(null)
  const [deviceFilter, setDeviceFilter] = useState<'all' | 'infra' | 'device'>('all')
  const [clientSpeeds, setClientSpeeds] = useState<RouterClient[]>([])
  const [localSpeed, setLocalSpeed] = useState<{ down: number; up: number } | null>(null)
  const [routerLoggedIn, setRouterLoggedIn] = useState(false)
  const [myWiFiGroups, setMyWiFiGroups] = useState<WiFiGroup[]>([])
  const [showWiFiPanel, setShowWiFiPanel] = useState(false)
  const [discoveryData, setDiscoveryData] = useState<DiscoveryResult | null>(null)
  const [detecting, setDetecting] = useState(false)
  const trafficRef = useRef<{ rx: number; tx: number; t: number } | null>(null)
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
    fetchRouterConfig().then(rc => setRouterLoggedIn(rc.connected)).catch(() => {})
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

  useEffect(() => {
    if (!topology || topology.nodes.length <= 1) return
    const pollTraffic = async () => {
      try {
        const stats = await fetchTraffic()
        if (!stats.ok || stats.rx_bytes === undefined) return
        const prev = trafficRef.current
        const now = Date.now()
        if (prev) {
          const dt = (now - prev.t) / 1000
          if (dt > 0) {
            setLocalSpeed({
              down: (stats.rx_bytes - prev.rx) / dt,
              up: (stats.tx_bytes! - prev.tx) / dt,
            })
          }
        }
        trafficRef.current = { rx: stats.rx_bytes, tx: stats.tx_bytes!, t: now }
      } catch {}
    }
    const pollClients = () => {
      if (routerLoggedIn) fetchRouterClients().then(c => { if (c.length) setClientSpeeds(c) }).catch(() => {})
    }
    pollTraffic()
    pollClients()
    const id = setInterval(() => { pollTraffic(); pollClients() }, 3000)
    return () => clearInterval(id)
  }, [topology, routerLoggedIn])

  const speedMap = useMemo(() => {
    const map = new Map<string, { up: number; down: number }>()
    for (const c of clientSpeeds) map.set(c.ip, { up: c.up_speed, down: c.down_speed })
    if (localSpeed && netInfo?.local_ip) map.set(netInfo.local_ip, localSpeed)
    return map
  }, [clientSpeeds, localSpeed, netInfo])

  const edgeTypeMap = useMemo(() => {
    if (!topology) return new Map<string, string>()
    const map = new Map<string, string>()
    for (const e of topology.edges) map.set(e.to, e.type)
    return map
  }, [topology])

  const filteredNodes = useMemo(() => {
    if (!topology) return []
    return topology.nodes.filter(n => {
      if (n.type === 'isp') return false
      if (deviceFilter === 'all') return true
      if (deviceFilter === 'infra') return n.type === 'router' || n.type === 'ont'
      return n.type === 'device'
    })
  }, [topology, deviceFilter])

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
            <div className="flex items-center gap-3">
              <button
                onClick={() => setShowWiFiPanel(p => !p)}
                className={`text-xs transition-colors ${showWiFiPanel ? 'text-blue-300' : 'text-gray-500 hover:text-gray-400'}`}
              >
                WiFi{myWiFiGroups.length > 0 && ` (${myWiFiGroups.length})`}
              </button>
              <button
                className="text-xs text-blue-400 hover:text-blue-300 disabled:text-gray-600"
              disabled={detecting}
              onClick={async () => {
                setDetecting(true)
                try {
                  const [result, disc] = await Promise.all([detectRouter(), fullDiscovery()])
                  setRouterDetect(result)
                  setDiscoveryData(disc)
                  setTopology(buildTopologyFromDetect(result, myWiFiGroups, disc))
                } catch {}
                setDetecting(false)
              }}
            >
              {detecting ? 'Detecting...' : routerDetect ? 'Re-detect' : 'Detect Router'}
            </button>
            </div>
          </div>
          {showWiFiPanel && (
            <div className="mb-3 p-3 bg-gray-900/40 rounded-lg border border-gray-700/40">
              <WiFiSelector onSelect={(groups) => {
                setMyWiFiGroups(groups)
                if (routerDetect?.detected) {
                  setTopology(buildTopologyFromDetect(routerDetect, groups, discoveryData ?? undefined))
                }
              }} />
            </div>
          )}
          <div className="flex gap-4">
            {/* Left: Device Panel */}
            <div className="w-52 shrink-0 border-r border-gray-700/40 pr-3 flex flex-col">
              <div className="flex gap-1 mb-2">
                {(['all', 'infra', 'device'] as const).map(f => (
                  <button
                    key={f}
                    onClick={() => setDeviceFilter(f)}
                    className={`text-xs px-2 py-0.5 rounded transition-colors ${deviceFilter === f ? 'bg-gray-600 text-gray-200' : 'text-gray-500 hover:text-gray-400'}`}
                  >
                    {f === 'all' ? 'All' : f === 'infra' ? 'Infra' : 'Devices'}
                  </button>
                ))}
              </div>
              <div className="space-y-0.5 overflow-y-auto max-h-80 flex-1">
                {filteredNodes.map(node => {
                  const edge = edgeTypeMap.get(node.id)
                  const speed = node.ip ? speedMap.get(node.ip) : undefined
                  const isSelected = selectedNode === node.id
                  const connLabel = edge === 'wifi' ? 'WiFi' : edge === 'wan' ? 'WAN' : 'LAN'
                  return (
                    <div
                      key={node.id}
                      onClick={() => setSelectedNode(isSelected ? null : node.id)}
                      className={`flex items-center gap-2 px-2 py-1.5 rounded cursor-pointer transition-colors ${isSelected ? 'bg-gray-700/60' : 'hover:bg-gray-700/30'}`}
                    >
                      <span className={`w-1.5 h-1.5 rounded-full shrink-0 ${node.online ? 'bg-green-400' : 'bg-red-400'}`} />
                      <div className="flex-1 min-w-0">
                        <div className="text-xs text-gray-300 truncate">{node.label}</div>
                        <div className="text-[10px] text-gray-600 truncate">
                          {node.dev_type && <span className="text-gray-500">{devTypeLabel(node.dev_type)}</span>}
                          {node.dev_type && node.ip && <span className="mx-1">·</span>}
                          {node.ip && <span>{node.ip}</span>}
                          {node.ip && <span className="mx-1">·</span>}
                          <span className={edge === 'wifi' ? 'text-purple-500' : ''}>{connLabel}</span>
                        </div>
                      </div>
                      <div className="text-[10px] text-gray-600 text-right shrink-0 leading-tight">
                        <div>↓ {speed ? fmtBytes(speed.down) : '—'}</div>
                        <div>↑ {speed ? fmtBytes(speed.up) : '—'}</div>
                      </div>
                    </div>
                  )
                })}
              </div>
              {/* Detail for selected node */}
              {selectedNode && (() => {
                const node = topology.nodes.find(n => n.id === selectedNode)
                if (!node) return null
                const edge = edgeTypeMap.get(node.id)
                const speed = node.ip ? speedMap.get(node.ip) : undefined
                const mac = node.id.startsWith('lan-') && node.id.includes(':') ? node.id.slice(4) : null
                const client = clientSpeeds.find(c => c.ip === node.ip)
                return (
                  <div className="mt-2 pt-2 border-t border-gray-700/40 space-y-1 text-[10px]">
                    <div className="flex justify-between"><span className="text-gray-500">Type</span><span className="text-gray-400">{devTypeLabel(node.dev_type) || node.type.toUpperCase()}</span></div>
                    {node.ip && <div className="flex justify-between"><span className="text-gray-500">IP</span><span className="text-gray-400">{node.ip}</span></div>}
                    {mac && <div className="flex justify-between"><span className="text-gray-500">MAC</span><span className="text-gray-400 font-mono">{mac}</span></div>}
                    {client?.hostname && <div className="flex justify-between"><span className="text-gray-500">Host</span><span className="text-gray-400 truncate ml-2">{client.hostname}</span></div>}
                    <div className="flex justify-between"><span className="text-gray-500">Link</span><span className={`${edge === 'wifi' ? 'text-purple-400' : 'text-gray-400'}`}>{edge === 'wifi' ? 'WiFi' : edge === 'wan' ? 'WAN' : 'Ethernet'}</span></div>
                    {client?.interface && <div className="flex justify-between"><span className="text-gray-500">Band</span><span className="text-gray-400">{client.interface === 'wifi_5g' ? '5 GHz' : client.interface === 'wifi_2g' ? '2.4 GHz' : client.interface}</span></div>}
                    {speed && (
                      <>
                        <div className="flex justify-between"><span className="text-gray-500">Down</span><span className="text-green-400">{fmtBytes(speed.down)}/s</span></div>
                        <div className="flex justify-between"><span className="text-gray-500">Up</span><span className="text-blue-400">{fmtBytes(speed.up)}/s</span></div>
                      </>
                    )}
                  </div>
                )
              })()}
              {!routerLoggedIn && (
                <div className="mt-2 pt-2 border-t border-gray-700/40 text-[10px] text-gray-600 text-center">
                  <a href="#/settings" className="text-blue-500 hover:text-blue-400">Settings</a> → Router login for all device speeds
                </div>
              )}
            </div>
            {/* Right: Topology Map */}
            <div className="flex-1 min-w-0">
              <TopologyMap data={topology} selectedId={selectedNode} onSelectNode={setSelectedNode} />
            </div>
          </div>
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
