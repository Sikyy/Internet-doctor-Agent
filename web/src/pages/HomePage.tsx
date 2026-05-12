import { useEffect, useState, useCallback } from 'react'
import StatusIndicator from '../components/StatusIndicator'
import EventCard from '../components/EventCard'
import { fetchEvents, fetchStatus } from '../api'
import { useWebSocket } from '../ws'
import type { Event } from '../types'

export default function HomePage() {
  const [events, setEvents] = useState<Event[]>([])
  const [status, setStatus] = useState<'good' | 'warning' | 'critical' | 'unknown'>('unknown')

  const load = async () => {
    const [evts, st] = await Promise.all([fetchEvents(), fetchStatus()])
    setEvents(evts)
    setStatus(st.status === 'running' ? 'good' : 'unknown')
  }

  useEffect(() => { load() }, [])

  const handleWS = useCallback((data: any) => {
    if (data.type) {
      setEvents(prev => [data, ...prev].slice(0, 20))
      if (data.level === 'critical') setStatus('critical')
      else if (data.level === 'warning') setStatus('warning')
    }
  }, [])

  useWebSocket(handleWS)

  return (
    <div>
      <StatusIndicator status={status} />
      <div className="space-y-3 mt-6">
        <h2 className="text-gray-400 text-sm font-semibold">Recent Activity</h2>
        {events.length === 0 && <p className="text-gray-600 text-sm">No events yet. Diagnostics will appear here.</p>}
        {events.map((e) => <EventCard key={e.id} event={e} />)}
      </div>
    </div>
  )
}
