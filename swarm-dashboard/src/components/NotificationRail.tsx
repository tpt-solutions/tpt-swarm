import { useState, useEffect, useRef } from 'react'
import { Bell, X } from 'lucide-react'
import { cn } from '@/lib/utils'
import type { Robot } from '@/lib/api'
import type { AnomalyEvent } from '@/hooks/useTelemetry'

export interface SwarmAlert {
  id: string
  type: 'battery' | 'offline' | 'p2p' | 'skill_failed' | 'anomaly'
  message: string
  robotId?: string
  timestamp: number
  severity?: string
}

interface NotificationRailProps {
  robots: Map<string, Robot>
  p2pPeerCount: number
  anomalyEvents?: AnomalyEvent[]
}

export function NotificationRail({ robots, p2pPeerCount, anomalyEvents = [] }: NotificationRailProps) {
  const [alerts, setAlerts] = useState<SwarmAlert[]>([])
  const [open, setOpen] = useState(false)
  const prevPeers = useRef(p2pPeerCount)
  const seenRobots = useRef<Set<string>>(new Set())

  useEffect(() => {
    const newAlerts: SwarmAlert[] = []
    const now = Date.now()

    robots.forEach(robot => {
      // Low battery alert (< 20%)
      if ((robot.battery_percent ?? 100) <= 20 && robot.status !== 'offline') {
        const alertId = `battery-${robot.id}`
        if (!alerts.find(a => a.id === alertId)) {
          newAlerts.push({
            id: alertId,
            type: 'battery',
            message: `${robot.name || robot.id.slice(0, 8)}: battery at ${robot.battery_percent?.toFixed(0)}%`,
            robotId: robot.id,
            timestamp: now,
          })
        }
      }
      // Offline detection (was seen, now offline)
      if (robot.status === 'offline' && seenRobots.current.has(robot.id)) {
        const alertId = `offline-${robot.id}-${Math.floor(now / 60000)}`
        if (!alerts.find(a => a.id === alertId)) {
          newAlerts.push({
            id: alertId,
            type: 'offline',
            message: `${robot.name || robot.id.slice(0, 8)}: went offline`,
            robotId: robot.id,
            timestamp: now,
          })
        }
      } else if (robot.status !== 'offline') {
        seenRobots.current.add(robot.id)
      }
    })

    // P2P connectivity drop
    if (p2pPeerCount === 0 && prevPeers.current > 0) {
      newAlerts.push({
        id: `p2p-drop-${now}`,
        type: 'p2p',
        message: 'P2P network: all peers disconnected',
        timestamp: now,
      })
    }
    prevPeers.current = p2pPeerCount

    if (newAlerts.length > 0) {
      setAlerts(prev => [...newAlerts, ...prev].slice(0, 50))
    }
  }, [robots, p2pPeerCount])

  // Merge incoming anomaly events from WebSocket into the alert list.
  const seenAnomalyIds = useRef<Set<string>>(new Set())
  useEffect(() => {
    const newAlerts: SwarmAlert[] = []
    for (const ev of anomalyEvents) {
      const alertId = `anomaly-${ev.type}-${ev.robot_id}-${ev.timestamp}`
      if (!seenAnomalyIds.current.has(alertId)) {
        seenAnomalyIds.current.add(alertId)
        newAlerts.push({
          id: alertId,
          type: 'anomaly',
          message: ev.message,
          robotId: ev.robot_id,
          severity: ev.severity,
          timestamp: new Date(ev.timestamp).getTime(),
        })
      }
    }
    if (newAlerts.length > 0) {
      setAlerts(prev => [...newAlerts, ...prev].slice(0, 50))
    }
  }, [anomalyEvents])

  const unread = alerts.filter(a => Date.now() - a.timestamp < 300_000).length

  return (
    <div className="relative">
      <button
        onClick={() => setOpen(v => !v)}
        className="relative p-1.5 rounded hover:bg-accent transition-colors"
        aria-label="Notifications"
      >
        <Bell className="h-4 w-4 text-muted-foreground" />
        {unread > 0 && (
          <span className="absolute -top-0.5 -right-0.5 min-w-[14px] h-3.5 px-0.5 rounded-full bg-red-500 text-[10px] text-white font-bold flex items-center justify-center">
            {unread > 9 ? '9+' : unread}
          </span>
        )}
      </button>

      {open && (
        <div className="absolute right-0 top-8 w-80 rounded-lg border border-border bg-card shadow-lg z-50">
          <div className="flex items-center justify-between px-4 py-2.5 border-b border-border">
            <span className="text-sm font-semibold">Alerts</span>
            <div className="flex items-center gap-2">
              {alerts.length > 0 && (
                <button
                  onClick={() => setAlerts([])}
                  className="text-xs text-muted-foreground hover:text-foreground"
                >
                  Clear all
                </button>
              )}
              <button onClick={() => setOpen(false)} className="text-muted-foreground hover:text-foreground">
                <X className="h-4 w-4" />
              </button>
            </div>
          </div>

          <div className="max-h-80 overflow-y-auto divide-y divide-border">
            {alerts.length === 0 && (
              <div className="px-4 py-6 text-center text-sm text-muted-foreground">
                No alerts — fleet is healthy
              </div>
            )}
            {alerts.map(alert => (
              <div key={alert.id} className="px-4 py-2.5 flex items-start gap-3">
                <span className={cn('mt-0.5 text-xs font-bold px-1.5 py-0.5 rounded shrink-0',
                  alert.type === 'battery' && 'bg-yellow-900 text-yellow-200',
                  alert.type === 'offline' && 'bg-secondary text-foreground',
                  alert.type === 'p2p' && 'bg-red-900 text-red-200',
                  alert.type === 'skill_failed' && 'bg-red-900 text-red-200',
                  alert.type === 'anomaly' && alert.severity === 'critical' && 'bg-red-900 text-red-200',
                  alert.type === 'anomaly' && alert.severity !== 'critical' && 'bg-orange-900 text-orange-200',
                )}>
                  {alert.type === 'battery' ? '🔋'
                    : alert.type === 'offline' ? '📡'
                    : alert.type === 'p2p' ? '🕸'
                    : alert.type === 'anomaly' ? '⚡'
                    : '⚠️'}
                </span>
                <div className="min-w-0">
                  <p className="text-sm leading-tight">{alert.message}</p>
                  <p className="text-xs text-muted-foreground mt-0.5">
                    {new Date(alert.timestamp).toLocaleTimeString()}
                  </p>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}
