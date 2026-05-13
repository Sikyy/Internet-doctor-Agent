import { useState, useEffect } from 'react'
import { scanWiFi, fetchNetworks, saveNetworks, loginNetwork } from '../api'
import type { WiFiGroup, NetworkEntry } from '../types'

function signalBars(dbm: number): number {
  if (dbm >= -50) return 4
  if (dbm >= -60) return 3
  if (dbm >= -70) return 2
  if (dbm >= -80) return 1
  return 0
}

function SignalIcon({ dbm }: { dbm: number }) {
  const bars = signalBars(dbm)
  const heights = [6, 10, 14, 18]
  return (
    <svg width="16" height="18" viewBox="0 0 16 18" className="inline-block">
      {heights.map((h, i) => (
        <rect
          key={i}
          x={i * 4}
          y={18 - h}
          width="3"
          height={h}
          rx="0.5"
          className={i < bars ? 'fill-green-400' : 'fill-gray-700'}
        />
      ))}
    </svg>
  )
}

interface Props {
  onSelect: (groups: WiFiGroup[]) => void
}

interface NetworkForm {
  gateway_ip: string
  brand: string
  username: string
  password: string
}

export default function WiFiSelector({ onSelect }: Props) {
  const [groups, setGroups] = useState<WiFiGroup[]>([])
  const [scanning, setScanning] = useState(false)
  const [scanned, setScanned] = useState(false)
  const [adapters, setAdapters] = useState<string[]>([])
  const [savedNetworks, setSavedNetworks] = useState<NetworkEntry[]>([])
  const [forms, setForms] = useState<Record<string, NetworkForm>>({})
  const [expandedSSID, setExpandedSSID] = useState<string | null>(null)
  const [loginStatus, setLoginStatus] = useState<Record<string, 'idle' | 'loading' | 'ok' | 'error'>>({})
  const [loginErrors, setLoginErrors] = useState<Record<string, string>>({})

  useEffect(() => {
    fetchNetworks().then(res => {
      setAdapters(res.adapters || [])
      setSavedNetworks(res.networks || [])
    }).catch(() => {})
  }, [])

  async function handleScan() {
    setScanning(true)
    try {
      const res = await scanWiFi()
      const savedSSIDs = new Set(savedNetworks.map(n => n.ssid))
      const gs = (res.groups || []).map(g => ({
        ...g,
        is_mine: savedSSIDs.has(g.ssid_stem || g.bssid_prefix || ''),
      }))
      setGroups(gs)
      setScanned(true)
      onSelect(gs.filter(g => g.is_mine))

      const initialForms: Record<string, NetworkForm> = {}
      const initialStatus: Record<string, 'idle' | 'loading' | 'ok' | 'error'> = {}
      for (const saved of savedNetworks) {
        initialForms[saved.ssid] = {
          gateway_ip: saved.gateway_ip,
          brand: saved.brand,
          username: saved.username,
          password: '',
        }
        initialStatus[saved.ssid] = saved.connected ? 'ok' : 'idle'
      }
      setForms(prev => ({ ...initialForms, ...prev }))
      setLoginStatus(prev => ({ ...initialStatus, ...prev }))
    } catch {
      setGroups([])
    }
    setScanning(false)
  }

  function getSSID(group: WiFiGroup) {
    return group.ssid_stem || group.bssid_prefix || group.networks[0]?.ssid || ''
  }

  function toggleGroup(idx: number) {
    setGroups(prev => {
      const next = prev.map((g, i) => {
        if (i !== idx) return g
        const toggled = { ...g, is_mine: !g.is_mine }
        const ssid = getSSID(g)
        if (toggled.is_mine && !forms[ssid]) {
          setForms(f => ({ ...f, [ssid]: { gateway_ip: '', brand: adapters[0] || '', username: 'admin', password: '' } }))
          setExpandedSSID(ssid)
        }
        if (!toggled.is_mine) {
          setExpandedSSID(null)
        }
        return toggled
      })
      const selected = next.filter(g => g.is_mine)
      onSelect(selected)
      persistNetworks(next)
      return next
    })
  }

  function persistNetworks(current: WiFiGroup[]) {
    const nets = current.filter(g => g.is_mine).map(g => {
      const ssid = getSSID(g)
      const f = forms[ssid]
      return {
        ssid,
        gateway_ip: f?.gateway_ip || '',
        brand: f?.brand || '',
        username: f?.username || '',
      }
    })
    saveNetworks(nets).catch(() => {})
  }

  function updateForm(ssid: string, field: keyof NetworkForm, value: string) {
    setForms(prev => ({ ...prev, [ssid]: { ...prev[ssid], [field]: value } }))
  }

  async function handleLogin(ssid: string) {
    const f = forms[ssid]
    if (!f?.gateway_ip || !f?.password) return
    setLoginStatus(prev => ({ ...prev, [ssid]: 'loading' }))
    setLoginErrors(prev => ({ ...prev, [ssid]: '' }))
    try {
      const res = await loginNetwork({ ssid, ip: f.gateway_ip, brand: f.brand, username: f.username, password: f.password })
      if (res.success) {
        setLoginStatus(prev => ({ ...prev, [ssid]: 'ok' }))
        persistNetworks(groups)
      } else {
        setLoginStatus(prev => ({ ...prev, [ssid]: 'error' }))
        setLoginErrors(prev => ({ ...prev, [ssid]: res.error || 'Login failed' }))
      }
    } catch {
      setLoginStatus(prev => ({ ...prev, [ssid]: 'error' }))
      setLoginErrors(prev => ({ ...prev, [ssid]: 'Connection failed' }))
    }
  }

  if (!scanned) {
    return (
      <div className="flex items-center justify-between">
        <button
          onClick={handleScan}
          disabled={scanning}
          className="text-xs text-blue-400 hover:text-blue-300 disabled:text-gray-600 transition-colors"
        >
          {scanning ? 'Scanning...' : 'Scan WiFi'}
        </button>
        {savedNetworks.length > 0 && (
          <span className="text-[10px] text-gray-600">{savedNetworks.length} saved</span>
        )}
      </div>
    )
  }

  if (groups.length === 0) {
    return <div className="text-xs text-gray-500">No WiFi networks found</div>
  }

  const selected = groups.filter(g => g.is_mine).length

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <div className="text-xs text-gray-500">
          {groups.length} networks{selected > 0 && <span className="text-blue-400 ml-1">({selected} selected)</span>}
        </div>
        <button
          onClick={handleScan}
          disabled={scanning}
          className="text-[10px] text-gray-500 hover:text-gray-400 disabled:text-gray-700"
        >
          {scanning ? 'Scanning...' : 'Rescan'}
        </button>
      </div>
      <div className="space-y-1 max-h-72 overflow-y-auto">
        {groups.map((group, idx) => {
          const best = group.networks[0]
          const ssid = getSSID(group)
          const bands = [...new Set(group.networks.map(n => n.band))].join(' / ')
          const isExpanded = expandedSSID === ssid && group.is_mine
          const status = loginStatus[ssid] || 'idle'
          return (
            <div key={idx}>
              <div
                onClick={() => toggleGroup(idx)}
                className={`flex items-center gap-2 px-2 py-1.5 rounded cursor-pointer transition-colors ${
                  group.is_mine ? 'bg-blue-500/10 border border-blue-500/30' : 'bg-gray-800/40 border border-transparent hover:border-gray-700/50'
                }`}
              >
                <div className={`w-3.5 h-3.5 rounded border flex items-center justify-center shrink-0 transition-colors ${
                  group.is_mine ? 'bg-blue-500 border-blue-500' : 'border-gray-600'
                }`}>
                  {group.is_mine && (
                    <svg width="8" height="8" viewBox="0 0 10 10">
                      <path d="M1.5 5.5L4 8L8.5 2" stroke="white" strokeWidth="2" fill="none" strokeLinecap="round" strokeLinejoin="round" />
                    </svg>
                  )}
                </div>
                <div className="flex-1 min-w-0">
                  <div className="text-xs text-gray-300 truncate">{ssid}</div>
                  <div className="text-[10px] text-gray-600">
                    {bands}
                    {group.networks.length > 1 && <span className="ml-1">({group.networks.length} bands)</span>}
                    {group.vendor && <span className="ml-1">· {group.vendor}</span>}
                  </div>
                </div>
                <div className="flex items-center gap-1.5">
                  {status === 'ok' && <span className="w-1.5 h-1.5 rounded-full bg-green-400" title="Connected" />}
                  {status === 'error' && <span className="w-1.5 h-1.5 rounded-full bg-red-400" title="Failed" />}
                  <SignalIcon dbm={best?.signal ?? -90} />
                </div>
              </div>

              {/* Credentials form for selected network */}
              {group.is_mine && (
                <div className="ml-6 mt-1 mb-1">
                  <button
                    onClick={(e) => { e.stopPropagation(); setExpandedSSID(isExpanded ? null : ssid) }}
                    className="text-[10px] text-gray-500 hover:text-gray-400"
                  >
                    {isExpanded ? 'Hide config' : (status === 'ok' ? 'Connected' : 'Configure router')}
                  </button>
                  {isExpanded && (
                    <div className="mt-1.5 space-y-1.5 p-2 bg-gray-800/60 rounded border border-gray-700/40">
                      <div className="grid grid-cols-2 gap-1.5">
                        <div>
                          <label className="text-[10px] text-gray-500 block mb-0.5">Gateway IP</label>
                          <input
                            type="text"
                            value={forms[ssid]?.gateway_ip || ''}
                            onChange={(e) => updateForm(ssid, 'gateway_ip', e.target.value)}
                            placeholder="192.168.1.1"
                            className="w-full text-xs bg-gray-900/60 border border-gray-700 rounded px-2 py-1 text-gray-300 placeholder-gray-600"
                          />
                        </div>
                        <div>
                          <label className="text-[10px] text-gray-500 block mb-0.5">Brand</label>
                          <select
                            value={forms[ssid]?.brand || ''}
                            onChange={(e) => updateForm(ssid, 'brand', e.target.value)}
                            className="w-full text-xs bg-gray-900/60 border border-gray-700 rounded px-2 py-1 text-gray-300"
                          >
                            <option value="">Select...</option>
                            {adapters.map(a => <option key={a} value={a}>{a}</option>)}
                          </select>
                        </div>
                        <div>
                          <label className="text-[10px] text-gray-500 block mb-0.5">Username</label>
                          <input
                            type="text"
                            value={forms[ssid]?.username || ''}
                            onChange={(e) => updateForm(ssid, 'username', e.target.value)}
                            placeholder="admin"
                            className="w-full text-xs bg-gray-900/60 border border-gray-700 rounded px-2 py-1 text-gray-300 placeholder-gray-600"
                          />
                        </div>
                        <div>
                          <label className="text-[10px] text-gray-500 block mb-0.5">Password</label>
                          <input
                            type="password"
                            value={forms[ssid]?.password || ''}
                            onChange={(e) => updateForm(ssid, 'password', e.target.value)}
                            className="w-full text-xs bg-gray-900/60 border border-gray-700 rounded px-2 py-1 text-gray-300"
                          />
                        </div>
                      </div>
                      <div className="flex items-center gap-2">
                        <button
                          onClick={() => handleLogin(ssid)}
                          disabled={status === 'loading' || !forms[ssid]?.gateway_ip || !forms[ssid]?.password}
                          className="text-[10px] px-3 py-1 rounded bg-blue-500/20 text-blue-400 hover:bg-blue-500/30 disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
                        >
                          {status === 'loading' ? 'Connecting...' : 'Connect'}
                        </button>
                        <button
                          onClick={() => { persistNetworks(groups) }}
                          className="text-[10px] px-3 py-1 rounded bg-gray-700/40 text-gray-400 hover:bg-gray-700/60 transition-colors"
                        >
                          Save
                        </button>
                        {loginErrors[ssid] && <span className="text-[10px] text-red-400">{loginErrors[ssid]}</span>}
                      </div>
                    </div>
                  )}
                </div>
              )}
            </div>
          )
        })}
      </div>
      <div className="text-[10px] text-gray-600 pt-1">
        Select your WiFi networks and configure router credentials
      </div>
    </div>
  )
}
