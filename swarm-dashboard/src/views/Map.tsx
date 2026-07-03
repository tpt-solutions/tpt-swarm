import { useState } from 'react'
import { MapPin } from 'lucide-react'
import { useTelemetry } from '@/hooks/useTelemetry'
import type { Robot } from '@/lib/api'
import { cn } from '@/lib/utils'

const STATUS_COLOR: Record<string, string> = {
  idle: '#22c55e',
  executing_skill: '#3b82f6',
  error: '#ef4444',
  charging: '#f59e0b',
  offline: '#6b7280',
}

const WORLD_SIZE = 20 // metres, -10 to +10 on each axis

function worldToSvg(world: number, svgSize: number): number {
  return ((world + WORLD_SIZE / 2) / WORLD_SIZE) * svgSize
}

interface RobotPinProps {
  robot: Robot
  svgSize: number
  onSelect: (r: Robot) => void
}

function RobotPin({ robot, svgSize, onSelect }: RobotPinProps) {
  const x = worldToSvg(robot.pose_x ?? 0, svgSize)
  const y = svgSize - worldToSvg(robot.pose_y ?? 0, svgSize) // flip Y
  const yaw = robot.pose_yaw ?? 0
  const color = STATUS_COLOR[robot.status] ?? STATUS_COLOR.offline

  return (
    <g
      transform={`translate(${x},${y}) rotate(${(yaw * 180) / Math.PI})`}
      onClick={() => onSelect(robot)}
      className="cursor-pointer"
    >
      {/* Robot body */}
      <circle r={8} fill={color} opacity={0.85} />
      {/* Direction arrow */}
      <line x1={0} y1={0} x2={0} y2={-12} stroke={color} strokeWidth={2.5} markerEnd="url(#arrow)" />
      {/* Pulse ring for executing robots */}
      {robot.status === 'executing_skill' && (
        <circle r={12} fill="none" stroke={color} strokeWidth={1} opacity={0.4} />
      )}
    </g>
  )
}

export function FleetMap() {
  const { robots, connected } = useTelemetry()
  const [selected, setSelected] = useState<Robot | null>(null)
  const SVG_SIZE = 560

  const robotList = Array.from(robots.values())

  return (
    <div className="flex flex-col gap-6 p-6 h-full">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold">Fleet Map</h1>
        <span className={cn('text-xs px-2 py-1 rounded-full font-medium',
          connected ? 'bg-green-900 text-green-200' : 'bg-secondary text-muted-foreground'
        )}>
          {connected ? 'Live' : 'Reconnecting…'}
        </span>
      </div>

      <div className="flex gap-6 flex-1 min-h-0">
        {/* Map canvas */}
        <div className="rounded-lg border border-border bg-card flex-1 p-4 flex items-center justify-center overflow-hidden">
          {robotList.length === 0 ? (
            <div className="text-center text-muted-foreground">
              <MapPin className="mx-auto h-12 w-12 mb-3 opacity-30" />
              <p>No robots online. Connect agents or launch the simulation.</p>
            </div>
          ) : (
            <svg
              width={SVG_SIZE}
              height={SVG_SIZE}
              viewBox={`0 0 ${SVG_SIZE} ${SVG_SIZE}`}
              className="max-w-full max-h-full"
            >
              <defs>
                <marker id="arrow" markerWidth="6" markerHeight="6" refX="3" refY="6" orient="auto">
                  <path d="M0,0 L3,6 L6,0 Z" fill="#94a3b8" />
                </marker>
              </defs>
              {/* Grid lines */}
              {Array.from({ length: 11 }, (_, i) => {
                const coord = (i / 10) * SVG_SIZE
                return (
                  <g key={i}>
                    <line x1={coord} y1={0} x2={coord} y2={SVG_SIZE} stroke="hsl(var(--border))" strokeWidth={0.5} />
                    <line x1={0} y1={coord} x2={SVG_SIZE} y2={coord} stroke="hsl(var(--border))" strokeWidth={0.5} />
                  </g>
                )
              })}
              {/* Origin cross */}
              <line x1={SVG_SIZE / 2} y1={SVG_SIZE / 2 - 8} x2={SVG_SIZE / 2} y2={SVG_SIZE / 2 + 8} stroke="hsl(var(--muted-foreground))" strokeWidth={1} opacity={0.5} />
              <line x1={SVG_SIZE / 2 - 8} y1={SVG_SIZE / 2} x2={SVG_SIZE / 2 + 8} y2={SVG_SIZE / 2} stroke="hsl(var(--muted-foreground))" strokeWidth={1} opacity={0.5} />
              {/* Robot pins */}
              {robotList.map(r => (
                <RobotPin key={r.id} robot={r} svgSize={SVG_SIZE} onSelect={setSelected} />
              ))}
            </svg>
          )}
        </div>

        {/* Sidebar: robot list + selected detail */}
        <div className="w-64 shrink-0 flex flex-col gap-3">
          {/* Legend */}
          <div className="rounded-lg border border-border bg-card p-3 flex flex-wrap gap-2 text-xs">
            {Object.entries(STATUS_COLOR).map(([status, color]) => (
              <div key={status} className="flex items-center gap-1">
                <span className="inline-block w-2.5 h-2.5 rounded-full" style={{ background: color }} />
                <span className="text-muted-foreground capitalize">{status.replace('_', ' ')}</span>
              </div>
            ))}
          </div>

          {/* Robot list */}
          <div className="flex flex-col gap-1.5 flex-1 overflow-y-auto">
            {robotList.map(r => (
              <button
                key={r.id}
                onClick={() => setSelected(r)}
                className={cn(
                  'rounded border text-left p-2 text-xs transition-colors',
                  selected?.id === r.id
                    ? 'border-accent bg-accent/20'
                    : 'border-border bg-card/50 hover:bg-accent/10'
                )}
              >
                <div className="flex items-center gap-2">
                  <span className="inline-block w-2 h-2 rounded-full" style={{ background: STATUS_COLOR[r.status] ?? STATUS_COLOR.offline }} />
                  <span className="font-mono truncate">{r.id.slice(0, 14)}</span>
                </div>
                <div className="text-muted-foreground mt-0.5">
                  ({(r.pose_x ?? 0).toFixed(1)}, {(r.pose_y ?? 0).toFixed(1)}) • {r.chassis_type}
                </div>
              </button>
            ))}
          </div>

          {/* Selected robot detail */}
          {selected && (
            <div className="rounded-lg border border-border bg-card p-3 text-xs space-y-1">
              <div className="font-semibold text-sm mb-2 truncate">{selected.name || selected.id}</div>
              {[
                ['Status', selected.status],
                ['Battery', `${selected.battery_percent?.toFixed(0) ?? '?'}%`],
                ['Pose X', (selected.pose_x ?? 0).toFixed(2)],
                ['Pose Y', (selected.pose_y ?? 0).toFixed(2)],
                ['Yaw', `${((selected.pose_yaw ?? 0) * 180 / Math.PI).toFixed(1)}°`],
                ['Skill', selected.current_skill_id || '—'],
              ].map(([label, val]) => (
                <div key={label} className="flex justify-between">
                  <span className="text-muted-foreground">{label}</span>
                  <span className="font-mono">{val}</span>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
