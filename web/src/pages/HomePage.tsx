import { useEffect, useState, useCallback } from 'react'
import { Link } from 'react-router-dom'
import StatusIndicator from '../components/StatusIndicator'
import EventCard from '../components/EventCard'
import { fetchEvents, fetchDashboard, runCollect } from '../api'
import { useWebSocket } from '../ws'
import type { Event, DashboardData } from '../types'

function MetricCard({ label, value, unit, icon }: { label: string; value: string; unit: string; icon: string }) {
  return (
    <div className="bg-gray-800 rounded-lg p-4 flex items-center gap-3">
      <span className="text-2xl">{icon}</span>
      <div>
        <div className="text-gray-400 text-xs">{label}</div>
        <div className="text-white text-lg font-bold">
          {value} <span className="text-gray-500 text-sm font-normal">{unit}</span>
        </div>
      </div>
    </div>
  )
}

function PluginBadge({ name, healthy }: { name: string; healthy: boolean }) {
  const short = name.replace(/^(collector|analyzer|executor|notifier)-/, '')
  return (
    <span className={`text-xs px-2 py-1 rounded-full ${healthy ? 'bg-green-500/20 text-green-400' : 'bg-red-500/20 text-red-400'}`}>
      {short}
    </span>
  )
}

export default function HomePage() {
  const [events, setEvents] = useState<Event[]>([])
  const [dashboard, setDashboard] = useState<DashboardData | null>(null)
  const [collecting, setCollecting] = useState(false)
  const [status, setStatus] = useState<'good' | 'warning' | 'critical' | 'unknown'>('unknown')

  const load = async () => {
    const [evts, dash] = await Promise.all([fetchEvents(), fetchDashboard()])
    setEvents(evts)
    setDashboard(dash)
    if (dash.has_data) {
      const hasWarning = Object.keys(dash.metrics).some(k => k.includes('anomaly'))
      setStatus(hasWarning ? 'warning' : 'good')
    }
  }

  useEffect(() => { load() }, [])

  const handleWS = useCallback((data: any) => {
    if (data.type) {
      setEvents(prev => [data, ...prev].slice(0, 20))
      if (data.level === 'critical') setStatus('critical')
      else if (data.level === 'warning') setStatus('warning')
    }
  }, [])

  useWebSocket(handleWS)

  async function handleCollect() {
    setCollecting(true)
    try {
      await runCollect()
      await load()
    } catch { /* ignore */ }
    setCollecting(false)
  }

  const m = dashboard?.metrics || {}
  const downloadSpeed = m['collector-speedtest.download_speed']
  const pingLatency = m['collector-ping.ping_latency']
  const pingLoss = m['collector-ping.ping_loss']
  const dnsLatency = m['collector-dns.dns_latency']

  return (
    <div className="space-y-6">
      <StatusIndicator
        status={status}
        downloadMbps={downloadSpeed ? Math.round(downloadSpeed.value * 10) / 10 : undefined}
        latencyMs={pingLatency ? Math.round(pingLatency.value * 10) / 10 : undefined}
      />

      {/* Quick Actions */}
      <div className="flex gap-3 justify-center">
        <button
          className="bg-blue-600 hover:bg-blue-500 text-white text-sm px-5 py-2.5 rounded-lg disabled:opacity-50 flex items-center gap-2"
          onClick={handleCollect}
          disabled={collecting}
        >
          {collecting ? (
            <>
              <span className="animate-spin inline-block w-4 h-4 border-2 border-white/30 border-t-white rounded-full" />
              Checking...
            </>
          ) : (
            <>Run Network Check</>
          )}
        </button>
        <Link
          to="/chat"
          className="bg-gray-700 hover:bg-gray-600 text-white text-sm px-5 py-2.5 rounded-lg flex items-center gap-2"
        >
          Ask AI
        </Link>
      </div>

      {/* Metrics Grid */}
      {dashboard?.has_data ? (
        <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
          <MetricCard
            icon="⬇️" label="Download"
            value={downloadSpeed ? (Math.round(downloadSpeed.value * 10) / 10).toString() : '—'}
            unit={downloadSpeed ? downloadSpeed.unit : 'Mbps'}
          />
          <MetricCard
            icon="📶" label="Latency"
            value={pingLatency ? (Math.round(pingLatency.value * 10) / 10).toString() : '—'}
            unit={pingLatency ? pingLatency.unit : 'ms'}
          />
          <MetricCard
            icon="📉" label="Packet Loss"
            value={pingLoss ? (Math.round(pingLoss.value * 100) / 100).toString() : '—'}
            unit={pingLoss ? pingLoss.unit : '%'}
          />
          <MetricCard
            icon="🌐" label="DNS"
            value={dnsLatency ? (Math.round(dnsLatency.value * 10) / 10).toString() : '—'}
            unit={dnsLatency ? dnsLatency.unit : 'ms'}
          />
        </div>
      ) : (
        <div className="bg-gray-800/50 rounded-lg p-6 text-center">
          <p className="text-gray-400 text-sm">No network data yet. Click "Run Network Check" to start.</p>
        </div>
      )}

      {/* Plugin Status */}
      {dashboard && dashboard.plugins.length > 0 && (
        <div>
          <h2 className="text-gray-400 text-xs font-semibold mb-2">PLUGINS</h2>
          <div className="flex flex-wrap gap-2">
            {dashboard.plugins.map(p => (
              <PluginBadge key={p.name} name={p.name} healthy={p.healthy} />
            ))}
          </div>
        </div>
      )}

      {/* Diagnosis Stats */}
      {dashboard && dashboard.diagnosis_total > 0 && (
        <div className="bg-gray-800 rounded-lg p-4 flex items-center justify-between">
          <div className="text-sm text-gray-300">
            Diagnoses: <span className="text-white font-medium">{dashboard.diagnosis_total}</span>
          </div>
          {dashboard.diag_unresolved > 0 && (
            <div className="text-sm text-yellow-400">
              {dashboard.diag_unresolved} unresolved
            </div>
          )}
        </div>
      )}

      {/* Recent Activity */}
      <div className="space-y-3">
        <h2 className="text-gray-400 text-xs font-semibold">RECENT ACTIVITY</h2>
        {events.length === 0 && <p className="text-gray-600 text-sm">No events yet. Run a network check or start a chat diagnosis.</p>}
        {events.map((e) => <EventCard key={e.id} event={e} />)}
      </div>
    </div>
  )
}
