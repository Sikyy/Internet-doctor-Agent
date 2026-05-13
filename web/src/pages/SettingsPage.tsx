import { useEffect, useState } from 'react'
import { fetchConfig, saveAIConfig, verifyAPIKey, fetchModels, fetchRouterConfig, detectRouter, loginRouter } from '../api'
import type { AIConfig, ModelInfo } from '../types'

export default function SettingsPage() {
  const [aiConfig, setAiConfig] = useState<AIConfig>({
    provider: 'ollama', api_key_set: false, model: '',
    ollama_url: 'http://localhost:11434', custom_base_url: '', custom_format: 'openai',
  })
  const [apiKeyInput, setApiKeyInput] = useState('')
  const [saving, setSaving] = useState(false)
  const [saveMsg, setSaveMsg] = useState('')
  const [verifying, setVerifying] = useState(false)
  const [verifyResult, setVerifyResult] = useState<{ valid: boolean; error?: string } | null>(null)
  const [models, setModels] = useState<ModelInfo[]>([])
  const [loadingModels, setLoadingModels] = useState(false)
  const [modelError, setModelError] = useState('')

  const [routerIP, setRouterIP] = useState('')
  const [routerBrand, setRouterBrand] = useState('')
  const [routerUser, setRouterUser] = useState('admin')
  const [routerPass, setRouterPass] = useState('')
  const [routerConnected, setRouterConnected] = useState(false)
  const [adapters, setAdapters] = useState<string[]>([])
  const [detecting, setDetecting] = useState(false)
  const [routerLogging, setRouterLogging] = useState(false)
  const [routerMsg, setRouterMsg] = useState('')

  useEffect(() => {
    fetchConfig().then(cfg => {
      setAiConfig(cfg)
      loadModels(cfg.provider, cfg.custom_base_url, cfg.custom_format)
    })
    fetchRouterConfig().then(rc => {
      if (rc.gateway_ip) setRouterIP(rc.gateway_ip)
      if (rc.brand) setRouterBrand(rc.brand)
      if (rc.username) setRouterUser(rc.username)
      setRouterConnected(rc.connected)
      setAdapters(rc.adapters || [])
    }).catch(() => {})
  }, [])

  async function loadModels(provider: string, baseURL?: string, format?: string, apiKey?: string) {
    setLoadingModels(true)
    setModelError('')
    try {
      const result = await fetchModels(provider, baseURL, apiKey, format)
      setModels(result.models)
      if (result.error) setModelError(result.error)
    } catch {
      setModels([])
      setModelError('Failed to fetch models')
    }
    setLoadingModels(false)
  }

  function handleProviderChange(provider: string) {
    setAiConfig(prev => ({ ...prev, provider, model: '' }))
    setVerifyResult(null)
    setApiKeyInput('')
    if (provider !== 'custom') {
      loadModels(provider)
    } else {
      setModels([])
    }
  }

  async function handleVerify() {
    setVerifying(true)
    setVerifyResult(null)
    try {
      const result = await verifyAPIKey(
        aiConfig.provider,
        apiKeyInput || '',
        aiConfig.custom_base_url,
        aiConfig.custom_format,
      )
      setVerifyResult(result)
    } catch {
      setVerifyResult({ valid: false, error: 'Verification request failed' })
    }
    setVerifying(false)
  }

  async function handleFetchCustomModels() {
    if (!aiConfig.custom_base_url) return
    loadModels('custom', aiConfig.custom_base_url, aiConfig.custom_format, apiKeyInput)
  }

  async function handleSaveAI() {
    setSaving(true)
    setSaveMsg('')
    try {
      await saveAIConfig({
        provider: aiConfig.provider,
        api_key: apiKeyInput || undefined,
        model: aiConfig.model,
        ollama_url: aiConfig.ollama_url,
        custom_base_url: aiConfig.custom_base_url,
        custom_format: aiConfig.custom_format,
      })
      setSaveMsg('Saved')
      setApiKeyInput('')
      const updated = await fetchConfig()
      setAiConfig(updated)
    } catch {
      setSaveMsg('Save failed')
    }
    setSaving(false)
  }

  const needsAPIKey = aiConfig.provider === 'claude' || aiConfig.provider === 'openai' || aiConfig.provider === 'custom'
  const recommendedModel = models.find(m => m.recommended)

  return (
    <div className="space-y-8">
      <section>
        <h2 className="text-lg font-bold mb-4">AI Provider</h2>
        <div className="bg-gray-800 rounded-lg p-4 space-y-4">
          <div>
            <label className="text-sm text-gray-400 block mb-1">Provider</label>
            <select
              className="bg-gray-700 text-white rounded px-3 py-2 text-sm w-full"
              value={aiConfig.provider}
              onChange={e => handleProviderChange(e.target.value)}
            >
              <option value="ollama">Ollama (local, free)</option>
              <option value="claude">Claude</option>
              <option value="openai">OpenAI</option>
              <option value="custom">Custom API</option>
            </select>
          </div>

          {aiConfig.provider === 'custom' && (
            <>
              <div>
                <label className="text-sm text-gray-400 block mb-1">API Base URL</label>
                <input
                  type="text"
                  className="bg-gray-700 text-white rounded px-3 py-2 text-sm w-full"
                  value={aiConfig.custom_base_url}
                  onChange={e => setAiConfig(prev => ({ ...prev, custom_base_url: e.target.value }))}
                  placeholder="e.g. https://api.deepseek.com/v1"
                />
                <p className="text-xs text-gray-500 mt-1">
                  Compatible with: OpenRouter, DeepSeek, Together, Groq, SiliconFlow, or any OpenAI/Claude-compatible API
                </p>
              </div>
              <div>
                <label className="text-sm text-gray-400 block mb-1">API Format</label>
                <select
                  className="bg-gray-700 text-white rounded px-3 py-2 text-sm w-full"
                  value={aiConfig.custom_format}
                  onChange={e => setAiConfig(prev => ({ ...prev, custom_format: e.target.value }))}
                >
                  <option value="openai">OpenAI Compatible (most providers)</option>
                  <option value="claude">Claude Compatible</option>
                </select>
              </div>
            </>
          )}

          {aiConfig.provider === 'ollama' && (
            <div>
              <label className="text-sm text-gray-400 block mb-1">Ollama URL</label>
              <div className="flex gap-2">
                <input
                  type="text"
                  className="bg-gray-700 text-white rounded px-3 py-2 text-sm flex-1"
                  value={aiConfig.ollama_url}
                  onChange={e => setAiConfig(prev => ({ ...prev, ollama_url: e.target.value }))}
                  placeholder="http://localhost:11434"
                />
                <button
                  className="bg-gray-600 hover:bg-gray-500 text-white text-sm px-3 py-2 rounded disabled:opacity-50"
                  onClick={handleVerify}
                  disabled={verifying}
                >
                  {verifying ? 'Testing...' : 'Test'}
                </button>
              </div>
              {verifyResult && (
                <p className={`text-xs mt-1 ${verifyResult.valid ? 'text-green-400' : 'text-red-400'}`}>
                  {verifyResult.valid ? 'Ollama is reachable' : verifyResult.error}
                </p>
              )}
            </div>
          )}

          {needsAPIKey && (
            <div>
              <label className="text-sm text-gray-400 block mb-1">
                API Key {aiConfig.api_key_set && <span className="text-green-400 ml-1">(configured)</span>}
              </label>
              <div className="flex gap-2">
                <input
                  type="password"
                  className="bg-gray-700 text-white rounded px-3 py-2 text-sm flex-1"
                  value={apiKeyInput}
                  onChange={e => { setApiKeyInput(e.target.value); setVerifyResult(null) }}
                  placeholder={aiConfig.api_key_set ? 'Enter new key to replace' : 'Enter API key'}
                />
                <button
                  className="bg-gray-600 hover:bg-gray-500 text-white text-sm px-3 py-2 rounded disabled:opacity-50"
                  onClick={handleVerify}
                  disabled={verifying || (!apiKeyInput && !aiConfig.api_key_set) || (aiConfig.provider === 'custom' && !aiConfig.custom_base_url)}
                >
                  {verifying ? 'Verifying...' : 'Verify'}
                </button>
              </div>
              {verifyResult && (
                <p className={`text-xs mt-1 ${verifyResult.valid ? 'text-green-400' : 'text-red-400'}`}>
                  {verifyResult.valid ? 'API key is valid' : verifyResult.error}
                </p>
              )}
            </div>
          )}

          <div>
            <label className="text-sm text-gray-400 block mb-1">
              Model
              {recommendedModel && !aiConfig.model && (
                <span className="text-blue-400 ml-1">(recommended: {recommendedModel.id})</span>
              )}
            </label>
            <div className="flex gap-2">
              {loadingModels ? (
                <div className="bg-gray-700 text-gray-500 rounded px-3 py-2 text-sm flex-1">Loading models...</div>
              ) : models.length > 0 ? (
                <select
                  className="bg-gray-700 text-white rounded px-3 py-2 text-sm flex-1"
                  value={aiConfig.model}
                  onChange={e => setAiConfig(prev => ({ ...prev, model: e.target.value }))}
                >
                  <option value="">Auto (use recommended)</option>
                  {models.map(m => (
                    <option key={m.id} value={m.id}>
                      {m.recommended ? '⭐ ' : ''}{m.id} — {m.description}
                    </option>
                  ))}
                </select>
              ) : (
                <input
                  type="text"
                  className="bg-gray-700 text-white rounded px-3 py-2 text-sm flex-1"
                  value={aiConfig.model}
                  onChange={e => setAiConfig(prev => ({ ...prev, model: e.target.value }))}
                  placeholder="Enter model name"
                />
              )}
              {aiConfig.provider === 'custom' && (
                <button
                  className="bg-gray-600 hover:bg-gray-500 text-white text-sm px-3 py-2 rounded disabled:opacity-50"
                  onClick={handleFetchCustomModels}
                  disabled={!aiConfig.custom_base_url || loadingModels}
                >
                  Refresh
                </button>
              )}
            </div>
            {modelError && (
              <p className="text-xs text-red-400 mt-1">{modelError}</p>
            )}
          </div>

          <div className="flex items-center gap-3">
            <button
              className="bg-blue-600 hover:bg-blue-500 text-white text-sm px-4 py-2 rounded disabled:opacity-50"
              onClick={handleSaveAI}
              disabled={saving}
            >
              {saving ? 'Saving...' : 'Save'}
            </button>
            {saveMsg && <span className={`text-sm ${saveMsg === 'Saved' ? 'text-green-400' : 'text-red-400'}`}>{saveMsg}</span>}
          </div>
        </div>
      </section>

      <section>
        <h2 className="text-lg font-bold mb-4">Router</h2>
        <div className="bg-gray-800 rounded-lg p-4 space-y-4">
          <div>
            <label className="text-sm text-gray-400 block mb-1">Gateway IP</label>
            <div className="flex gap-2">
              <input
                type="text"
                className="bg-gray-700 text-white rounded px-3 py-2 text-sm flex-1"
                value={routerIP}
                onChange={e => setRouterIP(e.target.value)}
                placeholder="e.g. 192.168.1.1"
              />
              <button
                className="bg-gray-600 hover:bg-gray-500 text-white text-sm px-3 py-2 rounded disabled:opacity-50"
                disabled={detecting}
                onClick={async () => {
                  setDetecting(true)
                  setRouterMsg('')
                  try {
                    const r = await detectRouter(routerIP || undefined)
                    if (r.gateway) setRouterIP(r.gateway)
                    if (r.gateway_info?.brand && r.gateway_info.brand !== 'unknown') {
                      setRouterBrand(r.gateway_info.brand)
                    } else if (r.router?.brand && r.router.brand !== 'unknown') {
                      setRouterBrand(r.router.brand)
                    }
                    const label = r.is_ont
                      ? `ONT: ${r.gateway_info?.model || 'detected'}` + (r.router ? ` → Router: ${r.router.model}` : '')
                      : r.detected ? `Router: ${r.router?.model || 'detected'}` : 'No router identified'
                    setRouterMsg(label)
                  } catch {
                    setRouterMsg('Detection failed')
                  }
                  setDetecting(false)
                }}
              >
                {detecting ? 'Detecting...' : 'Auto Detect'}
              </button>
            </div>
            {routerMsg && <p className="text-xs text-gray-400 mt-1">{routerMsg}</p>}
          </div>

          <div>
            <label className="text-sm text-gray-400 block mb-1">
              Brand
              {routerConnected && <span className="text-green-400 ml-1">(connected)</span>}
            </label>
            <select
              className="bg-gray-700 text-white rounded px-3 py-2 text-sm w-full"
              value={routerBrand}
              onChange={e => setRouterBrand(e.target.value)}
            >
              <option value="">Select brand...</option>
              {adapters.map(a => (
                <option key={a} value={a}>{a.charAt(0).toUpperCase() + a.slice(1)}</option>
              ))}
              <option disabled>── detection only ──</option>
              {['xiaomi', 'asus', 'netgear', 'mercury', 'tenda', 'h3c'].filter(b => !adapters.includes(b)).map(b => (
                <option key={b} value={b}>{b.charAt(0).toUpperCase() + b.slice(1)}</option>
              ))}
            </select>
            {routerBrand && !adapters.includes(routerBrand) && (
              <p className="text-xs text-yellow-500 mt-1">This brand only supports detection, not login/client monitoring</p>
            )}
          </div>

          <div>
            <label className="text-sm text-gray-400 block mb-1">Username</label>
            <input
              type="text"
              className="bg-gray-700 text-white rounded px-3 py-2 text-sm w-full"
              value={routerUser}
              onChange={e => setRouterUser(e.target.value)}
              placeholder="admin"
            />
          </div>

          <div>
            <label className="text-sm text-gray-400 block mb-1">Password</label>
            <input
              type="password"
              className="bg-gray-700 text-white rounded px-3 py-2 text-sm w-full"
              value={routerPass}
              onChange={e => setRouterPass(e.target.value)}
              placeholder="Router admin password"
            />
          </div>

          <div className="flex items-center gap-3">
            <button
              className="bg-blue-600 hover:bg-blue-500 text-white text-sm px-4 py-2 rounded disabled:opacity-50"
              disabled={routerLogging || !routerIP || !routerBrand || !routerPass}
              onClick={async () => {
                setRouterLogging(true)
                setRouterMsg('')
                try {
                  const res = await loginRouter({ ip: routerIP, brand: routerBrand, username: routerUser, password: routerPass })
                  if (res.success) {
                    setRouterConnected(true)
                    setRouterMsg('Login successful')
                    setRouterPass('')
                  } else {
                    setRouterMsg(res.error || 'Login failed')
                  }
                } catch {
                  setRouterMsg('Connection failed')
                }
                setRouterLogging(false)
              }}
            >
              {routerLogging ? 'Connecting...' : 'Login & Save'}
            </button>
            {routerConnected && <span className="text-sm text-green-400">Connected</span>}
          </div>
        </div>
      </section>

    </div>
  )
}
