import { useEffect, useRef, useState } from 'react'
import type { Robot } from '@/lib/api'

const WS_URL = import.meta.env.VITE_WS_URL ?? 'ws://localhost:8080'

export interface TelemetryEvent {
  type: 'robot_state' | 'p2p_health'
  data: unknown
}

// useTelemetry opens a WebSocket to /ws/telemetry and returns a map of
// robot states keyed by robot ID, updated in real time.
export function useTelemetry() {
  const [robots, setRobots] = useState<Map<string, Robot>>(new Map())
  const [p2pPeerCount, setP2pPeerCount] = useState(0)
  const [connected, setConnected] = useState(false)
  const wsRef = useRef<WebSocket | null>(null)

  useEffect(() => {
    let reconnectTimer: ReturnType<typeof setTimeout>

    function connect() {
      const ws = new WebSocket(`${WS_URL}/ws/telemetry`)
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

  return { robots, p2pPeerCount, connected }
}
