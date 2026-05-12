export interface Event {
  id: number
  type: string
  source: string
  payload: string
  level: 'critical' | 'warning' | 'info' | 'silent'
  timestamp: string
}

export interface DiagnosisOutput {
  root_cause: string
  confidence: 'high' | 'medium' | 'low'
  explanation: string
  actions?: ActionItem[]
  excluded?: string[]
  next_steps?: string[]
}

export interface ActionItem {
  tool_name: string
  params: Record<string, string>
  description: string
  risk_level: 'low' | 'high'
}

export interface PluginInfo {
  name: string
  type: string
  version: string
  description: string
  healthy: boolean
  risk_level: string
}

export interface AIConfig {
  provider: string
  api_key_set: boolean
  model: string
  ollama_url: string
  custom_base_url: string
  custom_format: string
}

export interface ModelInfo {
  id: string
  recommended: boolean
  description: string
}

export interface DashboardData {
  metrics: Record<string, { value: number; unit: string; tags: string; timestamp: string }>
  plugins: { name: string; type: string; healthy: boolean }[]
  diagnosis_total: number
  diag_unresolved: number
  has_data: boolean
}

export interface CollectResult {
  status: string
  results: { plugin: string; metrics?: { name: string; value: number; unit: string }[]; error?: string }[]
}

export interface NetworkInfo {
  local_ip?: string
  public_ip?: string
  gateway?: string
  interface?: string
  connection_type?: string
  isp?: string
  location?: string
}

export interface MetricPoint {
  value: number
  unit: string
  timestamp: string
  tags: string
}

export interface RouterInfo {
  brand: string
  model: string
  firmware: string
  ip: string
}

export interface RouterDetectResult {
  detected: boolean
  gateway: string
  info?: RouterInfo
  error?: string
}

export interface RouterClient {
  mac: string
  ip: string
  hostname: string
  online: boolean
  interface: string
  up_speed: number
  down_speed: number
}

export interface TopoNode {
  id: string
  type: 'isp' | 'router' | 'device'
  label: string
  ip?: string
  online: boolean
  interface?: string
}

export interface TopoEdge {
  from: string
  to: string
  type: 'wan' | 'lan' | 'wifi'
}

export interface TopologyData {
  nodes: TopoNode[]
  edges: TopoEdge[]
}
