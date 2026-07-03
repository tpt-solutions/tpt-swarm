import { useEffect, useRef, useState } from 'react'
import type { Robot } from '@/lib/api'

const WS_URL = import.meta.env.VITE_WS_URL ?? 'ws://localhost:8080'
const API_URL = import.meta.env.VITE_ORCHESTRATOR_URL ?? 'http://localhost:8080'
const API_KEY = import.meta.env.VITE_API_KEY ?? ''

export interface TelemetryEvent {
  type: 'robot_state' | 'p2p_health' | 'anomaly'
  data: unknown
}

export interface AnomalyEvent {
  type: string       // LOW_BATTERY_DRAIN | ROBOT_STUCK | REPEATED_SKILL_FAILURE
  robot_id: string
  message: string
  severity: string   // warning | critical
  timestamp: string
}

async function getWsTicket(): Promise<string> {
  if (!API_KEY) return ''
  try {
    const res = await fetch(`${API_URL}/api/v1/ws-ticket`, {
      method: 'POST',
      headers: API_KEY ? { 'X-API-Key': API_KEY } : {},
    })
    if (!res.ok) return ''
    const data = await res.json() as { ticket: string }
    return data.ticket ?? ''
  } catch {
    return ''
  }
}

// useTelemetry opens a WebSocket to /ws/telemetry and returns a map of
// robot states keyed by robot ID, updated in real time.
export function useTelemetry() {
  const [robots, setRobots] = useState<Map<string, Robot>>(new Map())
  const [p2pPeerCount, setP2pPeerCount] = useState(0)
  const [connected, setConnected] = useState(false)
  const [anomalyEvents, setAnomalyEvents] = useState<AnomalyEvent[]>([])
  const wsRef = useRef<WebSocket | null>(null)

  useEffect(() => {
    let reconnectTimer: ReturnType<typeof setTimeout>

    async function connect() {
      const ticket = await getWsTicket()
      const wsUrl = ticket
        ? `${WS_URL}/ws/telemetry?ticket=${encodeURIComponent(ticket)}`
        : `${WS_URL}/ws/telemetry`
      const ws = new WebSocket(wsUrl)
      wsRef.current = ws

      ws.onopen = () => setConnected(true)
      ws.onclose = () => {
        setConnected(false)
        reconnectTimer = setTimeout(connect, 3000)
      }
      ws.onerror = () => ws.close()

      ws.onmessage = (ev) => {
        try {
          const event = JSON.parse(ev.data as string) as TelemetryEvent
          if (event.type === 'robot_state') {
            const state = event.data as Robot
            setRobots(prev => new Map(prev).set(state.id, state))
          } else if (event.type === 'p2p_health') {
            const h = event.data as { peer_count: number }
            setP2pPeerCount(h.peer_count)
          } else if (event.type === 'anomaly') {
            const ev = event.data as AnomalyEvent
            setAnomalyEvents(prev => [ev, ...prev].slice(0, 50))
          }
        } catch {
          // ignore malformed messages
        }
      }
    }

    connect()
    return () => {
      clearTimeout(reconnectTimer)
      wsRef.current?.close()
    }
  }, [])

  return { robots, p2pPeerCount, connected, anomalyEvents }
}
