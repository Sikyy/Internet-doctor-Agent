import { useEffect, useState } from 'react'
import { fetchPlugins, fetchConfig, saveAIConfig } from '../api'
import type { PluginInfo, AIConfig } from '../types'

export default function SettingsPage() {
  const [plugins, setPlugins] = useState<PluginInfo[]>([])
  const [aiConfig, setAiConfig] = useState<AIConfig>({ provider: 'ollama', api_key_set: false, model: '', ollama_url: 'http://localhost:11434' })
  const [apiKeyInput, setApiKeyInput] = useState('')
  const [saving, setSaving] = useState(false)
  const [saveMsg, setSaveMsg] = useState('')

  useEffect(() => {
    fetchPlugins().then(setPlugins)
    fetchConfig().then(setAiConfig)
  }, [])

  async function handleSaveAI() {
    setSaving(true)
    setSaveMsg('')
    try {
      await saveAIConfig({
        provider: aiConfig.provider,
        api_key: apiKeyInput || undefined,
        model: aiConfig.model,
        ollama_url: aiConfig.ollama_url,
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
              onChange={e => setAiConfig(prev => ({ ...prev, provider: e.target.value }))}
            >
              <option value="ollama">Ollama (local, free)</option>
              <option value="claude">Claude</option>
              <option value="openai">OpenAI</option>
            </select>
          </div>

          {aiConfig.provider === 'ollama' ? (
            <div>
              <label className="text-sm text-gray-400 block mb-1">Ollama URL</label>
              <input
                type="text"
                className="bg-gray-700 text-white rounded px-3 py-2 text-sm w-full"
                value={aiConfig.ollama_url}
                onChange={e => setAiConfig(prev => ({ ...prev, ollama_url: e.target.value }))}
                placeholder="http://localhost:11434"
              />
            </div>
          ) : (
            <div>
              <label className="text-sm text-gray-400 block mb-1">
                API Key {aiConfig.api_key_set && <span className="text-green-400 ml-1">(configured)</span>}
              </label>
              <input
                type="password"
                className="bg-gray-700 text-white rounded px-3 py-2 text-sm w-full"
                value={apiKeyInput}
                onChange={e => setApiKeyInput(e.target.value)}
                placeholder={aiConfig.api_key_set ? 'Enter new key to replace' : 'Enter API key'}
              />
            </div>
          )}

          <div>
            <label className="text-sm text-gray-400 block mb-1">Model (optional)</label>
            <input
              type="text"
              className="bg-gray-700 text-white rounded px-3 py-2 text-sm w-full"
              value={aiConfig.model}
              onChange={e => setAiConfig(prev => ({ ...prev, model: e.target.value }))}
              placeholder={aiConfig.provider === 'ollama' ? 'qwen2.5:7b' : aiConfig.provider === 'claude' ? 'claude-sonnet-4-20250514' : 'gpt-4o'}
            />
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
        <h2 className="text-lg font-bold mb-4">Plugins</h2>
        <div className="space-y-2">
          {plugins.map(p => (
            <div key={p.name} className="flex justify-between items-center bg-gray-800 rounded-lg p-4">
              <div>
                <div className="font-medium text-sm">{p.name}</div>
                <div className="text-gray-500 text-xs">{p.description} · v{p.version}</div>
              </div>
              <span className={`text-xs px-2 py-1 rounded ${p.healthy ? 'bg-green-500/20 text-green-400' : 'bg-red-500/20 text-red-400'}`}>
                {p.healthy ? 'Healthy' : 'Unhealthy'}
              </span>
            </div>
          ))}
          {plugins.length === 0 && <p className="text-gray-600 text-sm">No plugins loaded.</p>}
        </div>
      </section>
    </div>
  )
}
