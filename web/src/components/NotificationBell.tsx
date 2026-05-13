import { useState, useEffect, useRef, useCallback } from 'react'
import { fetchNotifications, markNotifRead, dismissNotif, type NotificationItem } from '../api'

const severityStyles = {
  critical: { dot: 'bg-red-400', bg: 'border-l-red-500', icon: 'text-red-400' },
  warning: { dot: 'bg-yellow-400', bg: 'border-l-yellow-500', icon: 'text-yellow-400' },
  info: { dot: 'bg-blue-400', bg: 'border-l-blue-500', icon: 'text-blue-400' },
}

function timeAgo(ts: string): string {
  const diff = Date.now() - new Date(ts).getTime()
  const min = Math.floor(diff / 60000)
  if (min < 1) return 'just now'
  if (min < 60) return `${min}m ago`
  const hr = Math.floor(min / 60)
  if (hr < 24) return `${hr}h ago`
  return `${Math.floor(hr / 24)}d ago`
}

export default function NotificationBell() {
  const [notifications, setNotifications] = useState<NotificationItem[]>([])
  const [unread, setUnread] = useState(0)
  const [open, setOpen] = useState(false)
  const [toasts, setToasts] = useState<NotificationItem[]>([])
  const panelRef = useRef<HTMLDivElement>(null)
  const seenIds = useRef(new Set<number>())

  const load = useCallback(async () => {
    try {
      const data = await fetchNotifications(30)
      setNotifications(data.notifications || [])
      setUnread(data.unread || 0)
    } catch {}
  }, [])

  // Initial load + poll every 30s
  useEffect(() => {
    load()
    const interval = setInterval(load, 30000)
    return () => clearInterval(interval)
  }, [load])

  // Handle incoming WS push notifications
  useEffect(() => {
    const handler = (e: CustomEvent) => {
      const notif = e.detail as NotificationItem
      if (!notif?.id || seenIds.current.has(notif.id)) return
      seenIds.current.add(notif.id)

      // Add to toast queue
      setToasts(prev => [...prev, notif])
      // Auto-dismiss toast after 6s
      setTimeout(() => {
        setToasts(prev => prev.filter(t => t.id !== notif.id))
      }, 6000)

      // Refresh list
      load()
    }
    window.addEventListener('idoctor:notification', handler as EventListener)
    return () => window.removeEventListener('idoctor:notification', handler as EventListener)
  }, [load])

  // Click outside to close
  useEffect(() => {
    if (!open) return
    const handler = (e: MouseEvent) => {
      if (panelRef.current && !panelRef.current.contains(e.target as Node)) {
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', handler)
    return () => document.removeEventListener('mousedown', handler)
  }, [open])

  const handleMarkAllRead = async () => {
    await markNotifRead('all')
    setNotifications(prev => prev.map(n => ({ ...n, read: true })))
    setUnread(0)
  }

  const handleDismiss = async (id: number) => {
    await dismissNotif(id)
    setNotifications(prev => prev.filter(n => n.id !== id))
    load()
  }

  const handleMarkRead = async (id: number) => {
    await markNotifRead(id)
    setNotifications(prev => prev.map(n => n.id === id ? { ...n, read: true } : n))
    setUnread(prev => Math.max(0, prev - 1))
  }

  return (
    <>
      {/* Toast stack — fixed top right */}
      <div className="fixed top-4 right-4 z-50 flex flex-col gap-2 pointer-events-none">
        {toasts.map(t => {
          const s = severityStyles[t.severity] || severityStyles.info
          return (
            <div
              key={t.id}
              className={`pointer-events-auto max-w-sm bg-gray-800 border-l-4 ${s.bg} rounded-lg shadow-xl p-3 animate-slide-in`}
            >
              <div className="flex items-start gap-2">
                <span className={`mt-0.5 ${s.icon}`}>
                  {t.severity === 'critical' ? (
                    <svg className="w-4 h-4" viewBox="0 0 20 20" fill="currentColor"><path fillRule="evenodd" d="M8.257 3.099c.765-1.36 2.722-1.36 3.486 0l5.58 9.92c.75 1.334-.213 2.98-1.742 2.98H4.42c-1.53 0-2.493-1.646-1.743-2.98l5.58-9.92zM11 13a1 1 0 11-2 0 1 1 0 012 0zm-1-8a1 1 0 00-1 1v3a1 1 0 002 0V6a1 1 0 00-1-1z" clipRule="evenodd" /></svg>
                  ) : (
                    <svg className="w-4 h-4" viewBox="0 0 20 20" fill="currentColor"><path fillRule="evenodd" d="M18 10a8 8 0 11-16 0 8 8 0 0116 0zm-7-4a1 1 0 11-2 0 1 1 0 012 0zM9 9a1 1 0 000 2v3a1 1 0 001 1h1a1 1 0 100-2v-3a1 1 0 00-1-1H9z" clipRule="evenodd" /></svg>
                  )}
                </span>
                <div className="flex-1 min-w-0">
                  <div className="text-sm font-medium text-gray-200">{t.title}</div>
                  {t.body && <div className="text-xs text-gray-400 mt-0.5 line-clamp-2">{t.body}</div>}
                </div>
                <button
                  onClick={() => setToasts(prev => prev.filter(x => x.id !== t.id))}
                  className="text-gray-500 hover:text-gray-300 shrink-0"
                >
                  <svg className="w-3.5 h-3.5" viewBox="0 0 20 20" fill="currentColor"><path fillRule="evenodd" d="M4.293 4.293a1 1 0 011.414 0L10 8.586l4.293-4.293a1 1 0 111.414 1.414L11.414 10l4.293 4.293a1 1 0 01-1.414 1.414L10 11.414l-4.293 4.293a1 1 0 01-1.414-1.414L8.586 10 4.293 5.707a1 1 0 010-1.414z" clipRule="evenodd" /></svg>
                </button>
              </div>
            </div>
          )
        })}
      </div>

      {/* Bell button + dropdown */}
      <div className="relative" ref={panelRef}>
        <button
          onClick={() => setOpen(!open)}
          className="relative p-2 text-gray-400 hover:text-gray-200 transition-colors"
          title="Notifications"
        >
          <svg className="w-5 h-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M18 8A6 6 0 006 8c0 7-3 9-3 9h18s-3-2-3-9" />
            <path d="M13.73 21a2 2 0 01-3.46 0" />
          </svg>
          {unread > 0 && (
            <span className="absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-red-500 px-1 text-[10px] font-bold text-white">
              {unread > 99 ? '99+' : unread}
            </span>
          )}
        </button>

        {open && (
          <div className="absolute right-0 top-full mt-2 w-80 max-h-96 bg-gray-800 border border-gray-700 rounded-lg shadow-xl overflow-hidden z-40">
            {/* Header */}
            <div className="flex items-center justify-between px-3 py-2 border-b border-gray-700">
              <span className="text-sm font-medium text-gray-200">
                Notifications {unread > 0 && <span className="text-gray-500">({unread} new)</span>}
              </span>
              {unread > 0 && (
                <button onClick={handleMarkAllRead} className="text-xs text-blue-400 hover:text-blue-300">
                  Mark all read
                </button>
              )}
            </div>

            {/* List */}
            <div className="overflow-y-auto max-h-80">
              {notifications.length === 0 ? (
                <div className="py-8 text-center text-gray-600 text-sm">No notifications yet</div>
              ) : (
                notifications.map(n => {
                  const s = severityStyles[n.severity] || severityStyles.info
                  return (
                    <div
                      key={n.id}
                      className={`flex items-start gap-2 px-3 py-2 border-b border-gray-700/50 hover:bg-gray-700/30 transition-colors ${!n.read ? 'bg-gray-700/20' : ''}`}
                      onClick={() => !n.read && handleMarkRead(n.id)}
                    >
                      <span className={`w-2 h-2 rounded-full mt-1.5 shrink-0 ${!n.read ? s.dot : 'bg-transparent'}`} />
                      <div className="flex-1 min-w-0">
                        <div className={`text-xs font-medium ${!n.read ? 'text-gray-200' : 'text-gray-400'}`}>{n.title}</div>
                        {n.body && <div className="text-[11px] text-gray-500 mt-0.5 line-clamp-2">{n.body}</div>}
                        <div className="text-[10px] text-gray-600 mt-0.5">{timeAgo(n.timestamp)}</div>
                      </div>
                      <button
                        onClick={(e) => { e.stopPropagation(); handleDismiss(n.id) }}
                        className="text-gray-600 hover:text-gray-400 shrink-0 mt-1"
                        title="Dismiss"
                      >
                        <svg className="w-3 h-3" viewBox="0 0 20 20" fill="currentColor"><path fillRule="evenodd" d="M4.293 4.293a1 1 0 011.414 0L10 8.586l4.293-4.293a1 1 0 111.414 1.414L11.414 10l4.293 4.293a1 1 0 01-1.414 1.414L10 11.414l-4.293 4.293a1 1 0 01-1.414-1.414L8.586 10 4.293 5.707a1 1 0 010-1.414z" clipRule="evenodd" /></svg>
                      </button>
                    </div>
                  )
                })
              )}
            </div>
          </div>
        )}
      </div>
    </>
  )
}
