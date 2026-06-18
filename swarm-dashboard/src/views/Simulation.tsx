import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Play, Square, Terminal } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { api } from '@/lib/api'

const WS_URL = import.meta.env.VITE_WS_URL ?? 'ws://localhost:8080'

const WORLDS = ['warehouse', 'outdoor']
const ROBOT_TYPES = ['generic_biped', 'generic_drone']

export function Simulation() {
  const qc = useQueryClient()
  const { data: status, isLoading } = useQuery({
    queryKey: ['sim-status'],
    queryFn: api.sim.status,
    refetchInterval: 2000,
  })

  const [world, setWorld] = useState('warehouse')
  const [robotCount, setRobotCount] = useState(3)
  const [robotType, setRobotType] = useState('generic_biped')
  const [launching, setLaunching] = useState(false)
  const [stopping, setStopping] = useState(false)
  const [logs, setLogs] = useState<string[]>([])
  const logRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const ws = new WebSocket(`${WS_URL}/ws/sim-logs`)
    ws.onmessage = (ev) => {
      setLogs(prev => {
        const next = [...prev, ev.data as string]
        return next.length > 200 ? next.slice(-200) : next
      })
    }
    return () => ws.close()
  }, [])

  useEffect(() => {
    if (logRef.current) {
      logRef.current.scrollTop = logRef.current.scrollHeight
    }
  }, [logs])

  async function launch() {
    setLaunching(true)
    try {
      await api.sim.launch(world, robotCount, robotType)
      qc.invalidateQueries({ queryKey: ['sim-status'] })
    } finally {
      setLaunching(false)
    }
  }

  async function stop() {
    setStopping(true)
    try {
      await api.sim.stop()
      qc.invalidateQueries({ queryKey: ['sim-status'] })
    } finally {
      setStopping(false)
    }
  }

  return (
    <div className="flex flex-col gap-6 p-6">
      <h1 className="text-2xl font-bold">Simulation</h1>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        {/* Control panel */}
        <div className="rounded-lg border border-border bg-card p-5 flex flex-col gap-4">
          <h3 className="font-semibold">Launch Configuration</h3>

          <div className="flex flex-col gap-1">
            <label className="text-xs text-muted-foreground">World</label>
            <select
              value={world}
              onChange={e => setWorld(e.target.value)}
              disabled={status?.running}
              className="bg-secondary rounded px-3 py-1.5 text-sm border border-border disabled:opacity-50"
            >
              {WORLDS.map(w => <option key={w} value={w}>{w}</option>)}
            </select>
          </div>

          <div className="flex flex-col gap-1">
            <label className="text-xs text-muted-foreground">Robot type</label>
            <select
              value={robotType}
              onChange={e => setRobotType(e.target.value)}
              disabled={status?.running}
              className="bg-secondary rounded px-3 py-1.5 text-sm border border-border disabled:opacity-50"
            >
              {ROBOT_TYPES.map(t => <option key={t} value={t}>{t}</option>)}
            </select>
          </div>

          <div className="flex flex-col gap-1">
            <label className="text-xs text-muted-foreground">Robot count</label>
            <input
              type="number"
              min={1}
              max={20}
              value={robotCount}
              onChange={e => setRobotCount(Number(e.target.value))}
              disabled={status?.running}
              className="bg-secondary rounded px-3 py-1.5 text-sm border border-border disabled:opacity-50"
            />
          </div>

          <div className="flex gap-3">
            {!status?.running ? (
              <button
                onClick={launch}
                disabled={launching || isLoading}
                className="flex-1 flex items-center justify-center gap-2 rounded bg-green-800 text-green-100 px-4 py-2 text-sm font-medium hover:bg-green-700 disabled:opacity-50"
              >
                <Play className="h-4 w-4" />
                {launching ? 'Launching…' : 'Launch'}
              </button>
            ) : (
              <button
                onClick={stop}
                disabled={stopping}
                className="flex-1 flex items-center justify-center gap-2 rounded bg-red-900 text-red-100 px-4 py-2 text-sm font-medium hover:bg-red-800 disabled:opacity-50"
              >
                <Square className="h-4 w-4" />
                {stopping ? 'Stopping…' : 'Stop'}
              </button>
            )}
          </div>

          {status && (
            <div className="rounded bg-secondary p-3 text-xs space-y-1">
              <div className="flex justify-between">
                <span className="text-muted-foreground">Status</span>
                <span className={status.running ? 'text-green-400' : 'text-gray-400'}>
                  {status.running ? 'Running' : 'Stopped'}
                </span>
              </div>
              {status.running && (
                <>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">World</span>
                    <span>{status.world}</span>
                  </div>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">Robots</span>
                    <span>{status.robot_count}</span>
                  </div>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">PID</span>
                    <span className="font-mono">{status.pid}</span>
                  </div>
                </>
              )}
            </div>
          )}
        </div>

        {/* Log stream */}
        <div className="lg:col-span-2 rounded-lg border border-border bg-card flex flex-col">
          <div className="flex items-center gap-2 px-4 py-3 border-b border-border">
            <Terminal className="h-4 w-4 text-muted-foreground" />
            <span className="text-sm font-medium">Gazebo Output</span>
          </div>
          <div
            ref={logRef}
            className="flex-1 overflow-y-auto p-4 font-mono text-xs text-green-300 space-y-0.5 min-h-[400px] max-h-[600px]"
          >
            {logs.length === 0 && (
              <span className="text-muted-foreground">Waiting for simulation output…</span>
            )}
            {logs.map((line, i) => (
              <div key={i}>{line}</div>
            ))}
          </div>
        </div>
      </div>
    </div>
  )
}
