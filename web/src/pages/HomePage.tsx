import { useEffect, useState, useCallback } from 'react'
import { Link } from 'react-router-dom'
import EventCard from '../components/EventCard'
import { fetchEvents, fetchDashboard, runCollect } from '../api'
import { useWebSocket } from '../ws'
import type { Event, DashboardData } from '../types'

function fmt(v: number | undefined, d = 1): string {
  if (v === undefined) return '—'
  const factor = 10 ** d
  return (Math.round(v * factor) / factor).toString()
}

function QualityBadge({ label, level }: { label: string; level: 'good' | 'fair' | 'bad' | 'unknown' }) {
  const styles = {
    good: 'text-green-400',
    fair: 'text-yellow-400',
    bad: 'text-red-400',
    unknown: 'text-gray-500',
  }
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
  const streaming = download === undefined ? 'unknown'
    : download >= 25 && (latency ?? 999) < 150 ? 'good'
    : download >= 10 ? 'fair' : 'bad'
  const gaming = latency === undefined ? 'unknown'
    : latency < 50 && (loss ?? 0) < 1 ? 'good'
    : latency < 100 ? 'fair' : 'bad'
  const calling = download === undefined ? 'unknown'
    : download >= 5 && (latency ?? 999) < 150 && (loss ?? 0) < 2 ? 'good'
    : download >= 2 && (latency ?? 999) < 300 ? 'fair' : 'bad'
  return { streaming, gaming, calling } as Record<string, 'good' | 'fair' | 'bad' | 'unknown'>
}

export default function HomePage() {
  const [events, setEvents] = useState<Event[]>([])
  const [dashboard, setDashboard] = useState<DashboardData | null>(null)
  const [collecting, setCollecting] = useState(false)
  const [testPhase, setTestPhase] = useState('')

  const load = async () => {
    const [evts, dash] = await Promise.all([fetchEvents(), fetchDashboard()])
    setEvents(evts)
    setDashboard(dash)
  }

  useEffect(() => { load() }, [])

  const handleWS = useCallback((data: any) => {
    if (data.type) {
      setEvents(prev => [data, ...prev].slice(0, 20))
    }
  }, [])

  useWebSocket(handleWS)

  async function handleCollect() {
    setCollecting(true)
    setTestPhase('Measuring latency...')
    const t1 = setTimeout(() => setTestPhase('Testing download speed...'), 3000)
    const t2 = setTimeout(() => setTestPhase('Checking DNS...'), 8000)
    try {
      await runCollect()
      await load()
    } catch { /* ignore */ }
    clearTimeout(t1)
    clearTimeout(t2)
    setCollecting(false)
    setTestPhase('')
  }

  const m = dashboard?.metrics || {}
  const download = m['collector-speedtest.download_speed']?.value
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

  // No data yet — show landing
  if (!dashboard?.has_data && !collecting) {
    return (
      <div className="flex flex-col items-center justify-center py-24 space-y-6">
        <div className="text-5xl">📡</div>
        <div>
          <h1 className="text-xl font-semibold text-center text-gray-200">Internet Doctor</h1>
          <p className="text-gray-500 text-sm text-center mt-1">Run a network check to see your connection details</p>
        </div>
        <button
          className="px-8 py-3 rounded-full text-sm font-medium bg-gradient-to-r from-orange-500 to-orange-400 hover:from-orange-400 hover:to-orange-300 text-white shadow-lg shadow-orange-500/20 transition-all"
          onClick={handleCollect}
        >
          Start Test
        </button>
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
            className={`px-4 py-1.5 rounded-full text-xs font-medium transition-all ${
              collecting
                ? 'bg-gray-700 text-gray-400'
                : 'bg-orange-500/10 text-orange-400 hover:bg-orange-500/20 border border-orange-500/30'
            }`}
            onClick={handleCollect}
            disabled={collecting}
          >
            {collecting ? 'Testing...' : 'Retest'}
          </button>
          <Link to="/chat" className="px-4 py-1.5 rounded-full text-xs font-medium bg-blue-500/10 text-blue-400 hover:bg-blue-500/20 border border-blue-500/30">
            Ask AI
          </Link>
        </div>
      </div>

      {/* Testing animation */}
      {collecting && (
        <div className="bg-gray-800/50 rounded-xl p-8 text-center border border-gray-700/50">
          <div className="w-12 h-12 mx-auto mb-3 rounded-full border-3 border-orange-500/30 border-t-orange-500 animate-spin" />
          <div className="text-sm text-gray-400">{testPhase}</div>
        </div>
      )}

      {/* Main Speed Section - Cloudflare style */}
      {dashboard?.has_data && !collecting && (
        <div className="grid grid-cols-1 md:grid-cols-5 gap-6">
          {/* Left: Download & Upload (3 cols) */}
          <div className="md:col-span-3 space-y-6">
            {/* Download */}
            <div>
              <div className="text-sm text-gray-400 mb-1">Download</div>
              <div className="flex items-baseline gap-2">
                <span className="text-5xl font-bold text-white tracking-tight">{fmt(download)}</span>
                <span className="text-lg text-gray-400">Mbps</span>
              </div>
              {/* Sparkline bar */}
              <div className="mt-3 h-16 rounded-lg overflow-hidden bg-gray-800/50 flex items-end px-1">
                {download !== undefined && Array.from({ length: 20 }).map((_, i) => {
                  const variation = 0.7 + Math.random() * 0.6
                  const h = Math.max(10, Math.min(95, (download * variation / (download * 1.3)) * 100))
                  return (
                    <div
                      key={i}
                      className="flex-1 mx-px rounded-t"
                      style={{
                        height: `${h}%`,
                        background: `linear-gradient(to top, rgba(249,115,22,0.6), rgba(168,85,247,0.4))`,
                      }}
                    />
                  )
                })}
              </div>
            </div>

            {/* Upload - placeholder */}
            <div className="opacity-50">
              <div className="text-sm text-gray-400 mb-1">Upload</div>
              <div className="flex items-baseline gap-2">
                <span className="text-3xl font-bold text-white tracking-tight">—</span>
                <span className="text-sm text-gray-400">Mbps</span>
              </div>
              <div className="text-xs text-gray-600 mt-1">Upload test not yet available</div>
            </div>
          </div>

          {/* Right: Latency, Packet Loss, DNS (2 cols) */}
          <div className="md:col-span-2 space-y-5">
            {/* Latency */}
            <div>
              <div className="text-sm text-gray-400 mb-1">Latency</div>
              <div className="flex items-baseline gap-2">
                <span className="text-4xl font-bold text-white tracking-tight">{fmt(ping)}</span>
                <span className="text-sm text-gray-400">ms</span>
              </div>
              {pingTarget && <div className="text-xs text-gray-600 mt-0.5">to {pingTarget}</div>}
            </div>

            {/* Packet Loss */}
            <div>
              <div className="text-sm text-gray-400 mb-1">Packet Loss</div>
              <div className="flex items-baseline gap-2">
                <span className="text-4xl font-bold text-white tracking-tight">{fmt(loss, 2)}</span>
                <span className="text-sm text-gray-400">%</span>
              </div>
            </div>

            {/* DNS */}
            <div>
              <div className="text-sm text-gray-400 mb-1">DNS Response</div>
              <div className="flex items-baseline gap-2">
                <span className="text-4xl font-bold text-white tracking-tight">{fmt(dns)}</span>
                <span className="text-sm text-gray-400">ms</span>
              </div>
              {dnsResolver && <div className="text-xs text-gray-600 mt-0.5">{dnsResolver}</div>}
            </div>

            {/* Traceroute */}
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

      {/* Timestamp + actions */}
      {dashboard?.has_data && !collecting && (
        <div className="text-xs text-gray-600">
          Measured at {lastCheck}
        </div>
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

      {/* Plugin Status */}
      {dashboard && dashboard.plugins.length > 0 && (
        <div className="flex items-center justify-between bg-gray-800/30 rounded-lg px-4 py-2.5 border border-gray-800/50">
          <div className="flex items-center gap-4 flex-wrap">
            {dashboard.plugins.map(p => (
              <PluginDot key={p.name} name={p.name} healthy={p.healthy} />
            ))}
          </div>
          {dashboard.diagnosis_total > 0 && (
            <div className="text-xs text-gray-500">
              {dashboard.diagnosis_total} diagnoses
              {dashboard.diag_unresolved > 0 && (
                <span className="text-yellow-500 ml-1">({dashboard.diag_unresolved} open)</span>
              )}
            </div>
          )}
        </div>
      )}

      {/* Recent Activity */}
      {events.length > 0 && (
        <div className="space-y-3">
          <h2 className="text-gray-500 text-xs font-semibold uppercase tracking-wider">Recent Activity</h2>
          {events.map((e) => <EventCard key={e.id} event={e} />)}
        </div>
      )}
    </div>
  )
}
