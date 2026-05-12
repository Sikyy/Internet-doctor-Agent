import { useEffect, useState, useCallback } from 'react'
import { Link } from 'react-router-dom'
import EventCard from '../components/EventCard'
import { fetchEvents, fetchDashboard, runCollect } from '../api'
import { useWebSocket } from '../ws'
import type { Event, DashboardData } from '../types'

function fmt(v: number | undefined, decimals = 1): string {
  if (v === undefined) return '—'
  return (Math.round(v * 10 ** decimals) / 10 ** decimals).toString()
}

function SpeedGauge({ value, max, label, unit, color }: {
  value: number | undefined; max: number; label: string; unit: string; color: string
}) {
  const pct = value !== undefined ? Math.min((value / max) * 100, 100) : 0
  const displayVal = value !== undefined ? (value >= 100 ? Math.round(value).toString() : fmt(value)) : '—'
  return (
    <div className="flex flex-col items-center">
      <div className="relative w-32 h-32">
        <svg viewBox="0 0 120 120" className="w-full h-full -rotate-90">
          <circle cx="60" cy="60" r="52" fill="none" stroke="#1f2937" strokeWidth="8" />
          <circle
            cx="60" cy="60" r="52" fill="none"
            stroke={`url(#grad-${color})`}
            strokeWidth="8"
            strokeLinecap="round"
            strokeDasharray={`${pct * 3.267} 326.7`}
            className="transition-all duration-1000 ease-out"
          />
          <defs>
            <linearGradient id={`grad-${color}`} x1="0%" y1="0%" x2="100%" y2="0%">
              <stop offset="0%" stopColor={color === 'blue' ? '#3b82f6' : color === 'purple' ? '#8b5cf6' : '#06b6d4'} />
              <stop offset="100%" stopColor={color === 'blue' ? '#60a5fa' : color === 'purple' ? '#a78bfa' : '#22d3ee'} />
            </linearGradient>
          </defs>
        </svg>
        <div className="absolute inset-0 flex flex-col items-center justify-center">
          <span className="text-2xl font-bold text-white">{displayVal}</span>
          <span className="text-xs text-gray-400">{unit}</span>
        </div>
      </div>
      <span className="text-sm text-gray-400 mt-2">{label}</span>
    </div>
  )
}

function StatCard({ label, value, unit, sub }: {
  label: string; value: string; unit: string; sub?: string
}) {
  return (
    <div className="bg-gray-800/60 rounded-xl p-4 border border-gray-700/50">
      <div className="text-xs text-gray-500 uppercase tracking-wider mb-1">{label}</div>
      <div className="flex items-baseline gap-1">
        <span className="text-xl font-semibold text-white">{value}</span>
        <span className="text-sm text-gray-400">{unit}</span>
      </div>
      {sub && <div className="text-xs text-gray-500 mt-1">{sub}</div>}
    </div>
  )
}

function PluginDot({ name, healthy }: { name: string; healthy: boolean }) {
  const short = name.replace(/^(collector|analyzer|executor|notifier)-/, '')
  return (
    <div className="flex items-center gap-1.5" title={name}>
      <span className={`w-2 h-2 rounded-full ${healthy ? 'bg-green-400' : 'bg-red-400'}`} />
      <span className="text-xs text-gray-400">{short}</span>
    </div>
  )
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
    setTestPhase('Testing latency...')
    const t = setTimeout(() => setTestPhase('Measuring speed...'), 3000)
    const t2 = setTimeout(() => setTestPhase('Checking DNS...'), 8000)
    try {
      await runCollect()
      await load()
    } catch { /* ignore */ }
    clearTimeout(t)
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

  const pingTags = m['collector-ping.ping_latency']?.tags
  const dnsTags = m['collector-dns.dns_latency']?.tags
  let pingTarget = ''
  let dnsResolver = ''
  try { pingTarget = JSON.parse(pingTags || '{}').target || '' } catch {}
  try { dnsResolver = JSON.parse(dnsTags || '{}').resolver || '' } catch {}

  const lastCheck = download !== undefined
    ? new Date(m['collector-speedtest.download_speed'].timestamp).toLocaleTimeString()
    : null

  return (
    <div className="space-y-8">
      {/* Hero: Speed Test */}
      <div className="text-center">
        {collecting ? (
          <div className="py-8">
            <div className="w-20 h-20 mx-auto mb-4 rounded-full border-4 border-blue-500/30 border-t-blue-500 animate-spin" />
            <div className="text-gray-300 text-sm">{testPhase}</div>
          </div>
        ) : dashboard?.has_data ? (
          <div className="py-4">
            <div className="flex justify-center gap-8 md:gap-16">
              <SpeedGauge value={download} max={1000} label="Download" unit="Mbps" color="blue" />
              <SpeedGauge value={ping} max={200} label="Latency" unit="ms" color="cyan" />
            </div>
            {lastCheck && (
              <div className="text-xs text-gray-600 mt-4">Last check: {lastCheck}</div>
            )}
          </div>
        ) : (
          <div className="py-12">
            <div className="text-4xl mb-3 opacity-50">📡</div>
            <div className="text-gray-400 text-sm">No data yet</div>
          </div>
        )}

        <button
          className={`mt-4 px-8 py-3 rounded-full text-sm font-medium transition-all ${
            collecting
              ? 'bg-gray-700 text-gray-400 cursor-not-allowed'
              : 'bg-gradient-to-r from-blue-600 to-blue-500 hover:from-blue-500 hover:to-blue-400 text-white shadow-lg shadow-blue-500/25 hover:shadow-blue-500/40'
          }`}
          onClick={handleCollect}
          disabled={collecting}
        >
          {collecting ? 'Testing...' : dashboard?.has_data ? 'Run Again' : 'Start Test'}
        </button>
      </div>

      {/* Metrics Detail Grid */}
      {dashboard?.has_data && (
        <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
          <StatCard
            label="Download" value={fmt(download)} unit="Mbps"
            sub="via Cloudflare"
          />
          <StatCard
            label="Latency" value={fmt(ping)} unit="ms"
            sub={pingTarget ? `to ${pingTarget}` : undefined}
          />
          <StatCard
            label="Packet Loss" value={fmt(loss, 2)} unit="%"
            sub={loss !== undefined ? (loss === 0 ? 'No loss' : 'Loss detected') : undefined}
          />
          <StatCard
            label="DNS" value={fmt(dns)} unit="ms"
            sub={dnsResolver || undefined}
          />
        </div>
      )}

      {/* Extra metrics row */}
      {dashboard?.has_data && hops !== undefined && (
        <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
          <StatCard label="Traceroute" value={hops.toString()} unit="hops" />
        </div>
      )}

      {/* Quick Links */}
      <div className="flex gap-3 justify-center">
        <Link
          to="/chat"
          className="text-sm text-blue-400 hover:text-blue-300 flex items-center gap-1.5"
        >
          <span className="text-base">💬</span> Ask AI about your network
        </Link>
        <span className="text-gray-700">·</span>
        <Link
          to="/settings"
          className="text-sm text-gray-500 hover:text-gray-300 flex items-center gap-1.5"
        >
          <span className="text-base">⚙️</span> Settings
        </Link>
      </div>

      {/* Plugin Status Bar */}
      {dashboard && dashboard.plugins.length > 0 && (
        <div className="bg-gray-800/40 rounded-xl px-4 py-3 border border-gray-800">
          <div className="flex items-center justify-between">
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
