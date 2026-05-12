import { useState } from 'react'

interface Props {
  provider: string
  onConsent: () => void
}

const DATA_SAMPLE = `{
  "download_speed": "503 Mbps",
  "contracted_bandwidth": "1000 Mbps",
  "wifi_channel": 6,
  "interference_sources": 3,
  "dns_resolution_time": "45ms",
  "recent_anomalies": 3
}`

export default function PrivacyConsent({ provider, onConsent }: Props) {
  const [agreed, setAgreed] = useState(false)

  return (
    <div className="space-y-4">
      <h3 className="text-lg font-bold">Data Privacy</h3>
      <p className="text-gray-400 text-sm">
        Your network diagnostic data will be sent to <strong className="text-white">{provider}</strong>'s servers for AI analysis. Here's an example of what gets sent:
      </p>
      <pre className="bg-gray-900 rounded-lg p-4 text-xs text-gray-400 overflow-auto">
        {DATA_SAMPLE}
      </pre>
      <p className="text-gray-400 text-sm">
        We <strong className="text-white">never</strong> send: IP addresses, MAC addresses, browsing history, or any personally identifiable information.
      </p>
      <label className="flex items-start gap-2 cursor-pointer">
        <input type="checkbox" checked={agreed} onChange={(e) => setAgreed(e.target.checked)}
          className="mt-1" />
        <span className="text-sm text-gray-300">
          I understand that my network metrics will be sent to {provider} for diagnosis
        </span>
      </label>
      <button disabled={!agreed} onClick={onConsent}
        className={`px-4 py-2 rounded-lg text-sm ${agreed ? 'bg-blue-600 hover:bg-blue-700' : 'bg-gray-700 text-gray-500 cursor-not-allowed'}`}>
        Continue
      </button>
    </div>
  )
}
