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
