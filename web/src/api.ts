import type { Event, DiagnosisOutput, PluginInfo, AIConfig, ModelInfo, DashboardData, CollectResult, NetworkInfo, MetricPoint } from './types'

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

export async function runCollect(): Promise<CollectResult> {
  const res = await fetch(`${BASE}/collect`, { method: 'POST' })
  return res.json()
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
