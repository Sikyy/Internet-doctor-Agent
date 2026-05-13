import type { Event, DiagnosisOutput, PluginInfo, AIConfig, ModelInfo, DashboardData, CollectResult, NetworkInfo, MetricPoint, RouterDetectResult, RouterClient, TopologyData, DiscoveryResult, WiFiGroup, NetworkEntry } from './types'

const BASE = '/api'

export async function fetchEvents(limit = 20): Promise<Event[]> {
  const res = await fetch(`${BASE}/events?limit=${limit}`)
  return res.json()
}

export async function fetchStatus() {
  const res = await fetch(`${BASE}/status`)
  return res.json()
}

export async function sendChat(message: string): Promise<DiagnosisOutput> {
  const res = await fetch(`${BASE}/chat`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ message }),
  })
  return res.json()
}

export async function sendFeedback(diagnosisId: number, resolved: boolean) {
  await fetch(`${BASE}/diagnosis/${diagnosisId}/feedback`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ resolved }),
  })
}

export async function fetchPlugins(): Promise<PluginInfo[]> {
  const res = await fetch(`${BASE}/plugins`)
  return res.json()
}

export async function fetchConfig(): Promise<AIConfig> {
  const res = await fetch(`${BASE}/config`)
  return res.json()
}

export async function saveAIConfig(cfg: { provider: string; api_key?: string; model: string; ollama_url: string; custom_base_url?: string; custom_format?: string }) {
  const res = await fetch(`${BASE}/config`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(cfg),
  })
  if (!res.ok) throw new Error('save failed')
}

export async function verifyAPIKey(provider: string, apiKey: string, baseURL?: string, format?: string): Promise<{ valid: boolean; error?: string }> {
  const res = await fetch(`${BASE}/config/verify`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ provider, api_key: apiKey, base_url: baseURL, format }),
  })
  return res.json()
}

export async function fetchDashboard(): Promise<DashboardData> {
  const res = await fetch(`${BASE}/dashboard`)
  return res.json()
}

export async function runCollect(skip?: string): Promise<CollectResult> {
  const url = skip ? `${BASE}/collect?skip=${skip}` : `${BASE}/collect`
  const res = await fetch(url, { method: 'POST' })
  return res.json()
}

export async function submitSpeedTest(data: { download: number; upload: number; latency?: number; jitter?: number }) {
  await fetch(`${BASE}/metrics/speedtest`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  })
}

export async function fetchNetworkInfo(): Promise<NetworkInfo> {
  const res = await fetch(`${BASE}/network-info`)
  return res.json()
}

export async function fetchMetricHistory(name: string, hours = 24): Promise<MetricPoint[]> {
  const res = await fetch(`${BASE}/metrics/history?name=${name}&hours=${hours}`)
  return res.json()
}

export async function fetchModels(provider: string, baseURL?: string, apiKey?: string, format?: string): Promise<{ models: ModelInfo[]; error?: string }> {
  const res = await fetch(`${BASE}/config/models`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ provider, base_url: baseURL, api_key: apiKey, format }),
  })
  const data = await res.json()
  if (Array.isArray(data)) return { models: data }
  return { models: data.models || [], error: data.error }
}

export async function fetchRouterConfig(): Promise<{ gateway_ip: string; brand: string; username: string; connected: boolean; adapters: string[] }> {
  const res = await fetch(`${BASE}/router/config`)
  return res.json()
}

export async function detectRouter(ip?: string): Promise<RouterDetectResult> {
  const url = ip ? `${BASE}/router/detect?ip=${ip}` : `${BASE}/router/detect`
  const res = await fetch(url, { method: 'POST' })
  return res.json()
}

export async function fetchRouterClients(): Promise<RouterClient[]> {
  const res = await fetch(`${BASE}/router/clients`)
  return res.json()
}

export async function fetchTopology(): Promise<TopologyData> {
  const res = await fetch(`${BASE}/topology`)
  return res.json()
}

export async function fetchTraffic(): Promise<{ ok: boolean; interface?: string; rx_bytes?: number; tx_bytes?: number }> {
  const res = await fetch(`${BASE}/traffic`)
  return res.json()
}

export async function loginRouter(data: { ip: string; brand: string; username: string; password: string }): Promise<{ success: boolean; error?: string }> {
  const res = await fetch(`${BASE}/router/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  })
  return res.json()
}

export async function fullDiscovery(): Promise<DiscoveryResult> {
  const res = await fetch(`${BASE}/network/scan`, { method: 'POST' })
  return res.json()
}

export async function scanWiFi(): Promise<{ groups: WiFiGroup[] }> {
  const res = await fetch(`${BASE}/network/wifi`)
  return res.json()
}

export async function fetchNetworks(): Promise<{ networks: NetworkEntry[]; adapters: string[] }> {
  const res = await fetch(`${BASE}/networks`)
  return res.json()
}

export async function saveNetworks(networks: { ssid: string; gateway_ip: string; brand: string; username: string }[]): Promise<void> {
  await fetch(`${BASE}/networks`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ networks }),
  })
}

export async function loginNetwork(data: { ssid: string; ip: string; brand: string; username: string; password: string }): Promise<{ success: boolean; error?: string }> {
  const res = await fetch(`${BASE}/networks/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  })
  return res.json()
}

// --- Notifications ---

export interface NotificationItem {
  id: number
  title: string
  body: string
  severity: 'info' | 'warning' | 'critical'
  source: string
  category: string
  read: boolean
  dismissed: boolean
  timestamp: string
}

export async function fetchNotifications(limit = 50): Promise<{ notifications: NotificationItem[]; unread: number }> {
  const res = await fetch(`${BASE}/notifications?limit=${limit}`)
  return res.json()
}

export async function markNotifRead(id: number | 'all'): Promise<void> {
  await fetch(`${BASE}/notifications/${id}/read`, { method: 'POST' })
}

export async function dismissNotif(id: number): Promise<void> {
  await fetch(`${BASE}/notifications/${id}`, { method: 'DELETE' })
}
