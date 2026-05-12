interface Props {
  status: 'good' | 'warning' | 'critical' | 'unknown'
  downloadMbps?: number
  uploadMbps?: number
  latencyMs?: number
}

const STATUS_MAP = {
  good: { emoji: '😊', label: 'Network is healthy', color: 'text-green-400' },
  warning: { emoji: '😐', label: 'Issues detected', color: 'text-yellow-400' },
  critical: { emoji: '😵', label: 'Network down', color: 'text-red-400' },
  unknown: { emoji: '🔍', label: 'Checking...', color: 'text-gray-400' },
}

export default function StatusIndicator({ status, downloadMbps, uploadMbps, latencyMs }: Props) {
  const { emoji, label, color } = STATUS_MAP[status]
  return (
    <div className="text-center py-8">
      <div className="text-6xl mb-2">{emoji}</div>
      <div className={`text-xl font-bold ${color}`}>{label}</div>
      {downloadMbps !== undefined && (
        <div className="text-gray-500 text-sm mt-1">
          ↓ {downloadMbps} Mbps · ↑ {uploadMbps ?? '—'} Mbps · {latencyMs ?? '—'}ms
        </div>
      )}
    </div>
  )
}
