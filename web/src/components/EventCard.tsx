import type { Event } from '../types'
import ActionButton from './ActionButton'

const LEVEL_STYLES = {
  critical: 'border-red-500/30 bg-red-500/5',
  warning: 'border-yellow-500/30 bg-yellow-500/5',
  info: 'border-blue-500/30 bg-blue-500/5',
  silent: 'border-gray-700 bg-gray-800/50',
}

const LEVEL_ICONS = { critical: '🔴', warning: '⚠️', info: '✅', silent: '📝' }

export default function EventCard({ event }: { event: Event }) {
  const payload = JSON.parse(event.payload || '{}')
  const style = LEVEL_STYLES[event.level] || LEVEL_STYLES.info
  const icon = LEVEL_ICONS[event.level] || '📝'

  return (
    <div className={`rounded-lg border p-4 ${style}`}>
      <div className="flex justify-between items-start">
        <div className="flex gap-2">
          <span>{icon}</span>
          <span className="text-gray-200">{payload.explanation || event.type}</span>
        </div>
        <span className="text-gray-600 text-xs">{new Date(event.timestamp).toLocaleTimeString()}</span>
      </div>
      {payload.actions?.length > 0 && (
        <div className="mt-2 flex gap-2">
          {payload.actions.map((a: any, i: number) => (
            <ActionButton key={i} label={a.description} riskLevel={a.risk_level} />
          ))}
        </div>
      )}
    </div>
  )
}
