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

export interface LANDevice {
  mac: string
  ip: string
  hostname: string
  vendor?: string
  dev_type?: string
  is_local: boolean
  conn_type: string
}

export interface DiscoveredDevice {
  ip: string
  mac?: string
  hostname?: string
  model?: string
  type: string
  source: string
}

export interface MeshNode {
  mac: string
  ip: string
  model: string
  role: string
  band?: string
  clients?: RouterClient[]
  online: boolean
  conn_type: string
}

export interface WANLink {
  name: string
  type: string
  ip?: string
  status: string
  priority: number
}

export interface RouterDetectResult {
  detected: boolean
  gateway: string
  is_ont: boolean
  gateway_info?: RouterInfo
  router?: RouterInfo
  devices?: RouterInfo[]
  lan_devices?: LANDevice[]
  discovered_devices?: DiscoveredDevice[]
  mesh_nodes?: MeshNode[]
  wan_links?: WANLink[]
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
  type: 'isp' | 'ont' | 'router' | 'device'
  label: string
  ip?: string
  online: boolean
  interface?: string
  dev_type?: string
}

export interface TopoEdge {
  from: string
  to: string
  type: 'wan' | 'lan' | 'wifi'
  label?: string
}

export interface TopologyData {
  nodes: TopoNode[]
  edges: TopoEdge[]
}

export interface WiFiNetwork {
  ssid: string
  bssid: string
  channel: number
  band: string
  signal: number
  security: string
}

export interface WiFiGroup {
  bssid_prefix?: string
  ssid_stem?: string
  vendor?: string
  networks: WiFiNetwork[]
  is_mine: boolean
}

export interface MDNSService {
  name: string
  type: string
  ip: string
  port?: number
  hostname: string
  dev_type: string
}

export interface NetworkEntry {
  ssid: string
  gateway_ip: string
  brand: string
  username: string
  connected: boolean
}

export interface DiscoveryResult {
  lan_devices: LANDevice[]
  mdns_devices: MDNSService[]
  ssdp_devices: DiscoveredDevice[]
  wifi_groups: WiFiGroup[]
  wan?: { external_ip: string; connection_type: string; status: string }
  trace?: { hops: { hop: number; ip: string; rtt: string; is_local: boolean }[]; double_nat: boolean; hop_count: number }
}
