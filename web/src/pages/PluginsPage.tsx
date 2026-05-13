import React, { useEffect, useState } from 'react'
import { fetchPlugins } from '../api'
import type { PluginInfo } from '../types'

const typeColors: Record<string, string> = {
  collector: '#3b82f6',
  analyzer: '#a855f7',
  executor: '#f97316',
  notifier: '#10b981',
}

const typeIcons: Record<string, React.ReactNode> = {
  collector: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" className="w-6 h-6">
      <path d="M22 12h-4l-3 9L9 3l-3 9H2" />
    </svg>
  ),
  analyzer: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" className="w-6 h-6">
      <circle cx="11" cy="11" r="8" />
      <line x1="21" y1="21" x2="16.65" y2="16.65" />
    </svg>
  ),
  executor: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" className="w-6 h-6">
      <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2" />
    </svg>
  ),
  notifier: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" className="w-6 h-6">
      <path d="M18 8A6 6 0 006 8c0 7-3 9-3 9h18s-3-2-3-9" />
      <path d="M13.73 21a2 2 0 01-3.46 0" />
    </svg>
  ),
}

function PluginCard({ plugin }: { plugin: PluginInfo }) {
  const color = typeColors[plugin.type] || '#6b7280'
  const icon = typeIcons[plugin.type]

  return (
    <div className="bg-gray-800/40 rounded-2xl border border-gray-700/50 p-5 flex gap-4">
      <div
        className="w-12 h-12 rounded-xl flex items-center justify-center shrink-0"
        style={{ backgroundColor: color + '20', color }}
      >
        {icon || <span className="text-lg font-bold">{plugin.name[0].toUpperCase()}</span>}
      </div>
      <div className="flex-1 min-w-0">
        <div className="flex items-center gap-2">
          <span className="font-medium text-sm text-gray-100">{plugin.name}</span>
          <span className="text-xs text-gray-600">v{plugin.version}</span>
        </div>
        <div className="text-gray-500 text-xs mt-0.5 leading-relaxed">{plugin.description}</div>
        <div className="flex items-center gap-4 mt-3">
          <span className="text-xs text-gray-600">
            Risk: <span className={plugin.risk_level === 'low' ? 'text-green-500' : plugin.risk_level === 'medium' ? 'text-yellow-500' : 'text-red-500'}>{plugin.risk_level}</span>
          </span>
        </div>
      </div>
      <div className="flex flex-col items-end justify-between shrink-0">
        <div
          className={`w-9 h-5 rounded-full flex items-center px-0.5 ${plugin.healthy ? 'bg-blue-500' : 'bg-gray-600'}`}
        >
          <div className={`w-4 h-4 rounded-full bg-white shadow-sm transition-transform ${plugin.healthy ? 'translate-x-4' : 'translate-x-0'}`} />
        </div>
        <span className={`text-xs ${plugin.healthy ? 'text-gray-400' : 'text-red-400'}`}>
          {plugin.healthy ? 'Running' : 'Stopped'}
        </span>
      </div>
    </div>
  )
}

export default function PluginsPage() {
  const [plugins, setPlugins] = useState<PluginInfo[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    fetchPlugins().then(p => { setPlugins(p); setLoading(false) })
  }, [])

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-lg font-semibold text-gray-200">Plugins</h1>
        <div className="text-xs text-gray-500">{plugins.length} loaded</div>
      </div>

      {loading ? (
        <div className="text-center text-gray-600 py-20 text-sm">Loading...</div>
      ) : plugins.length === 0 ? (
        <div className="text-center text-gray-600 py-20 text-sm">No plugins loaded.</div>
      ) : (
        <div className="space-y-3">
          {plugins.map(p => <PluginCard key={p.name} plugin={p} />)}
        </div>
      )}
    </div>
  )
}
