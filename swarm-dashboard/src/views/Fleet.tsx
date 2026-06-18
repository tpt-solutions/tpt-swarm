import { useQuery } from '@tanstack/react-query'
import { Battery, Bot, CircleDot, Wifi, WifiOff } from 'lucide-react'
import { useTelemetry } from '@/hooks/useTelemetry'
import { api, type Robot } from '@/lib/api'
import { cn } from '@/lib/utils'

const STATUS_COLOR: Record<string, string> = {
  idle: 'bg-green-500',
  executing_skill: 'bg-blue-500',
  error: 'bg-red-500',
  charging: 'bg-yellow-500',
  offline: 'bg-gray-500',
}

function RobotCard({ robot }: { robot: Robot }) {
  return (
    <div className="rounded-lg border border-border bg-card p-4 flex flex-col gap-3">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <Bot className="h-5 w-5 text-muted-foreground" />
          <span className="font-semibold text-sm">{robot.name || robot.id.slice(0, 8)}</span>
          {robot.is_simulated && (
            <span className="text-xs px-1.5 py-0.5 rounded bg-purple-900 text-purple-200">sim</span>
          )}
        </div>
        <span className={cn('h-2.5 w-2.5 rounded-full', STATUS_COLOR[robot.status] ?? 'bg-gray-500')} />
      </div>

      <div className="text-xs text-muted-foreground">{robot.chassis_type}</div>

      <div className="flex items-center gap-1 text-xs">
        <Battery className="h-3.5 w-3.5" />
        <div className="flex-1 h-1.5 bg-secondary rounded-full overflow-hidden">
          <div
            className={cn('h-full rounded-full transition-all', robot.battery_percent > 20 ? 'bg-green-500' : 'bg-red-500')}
            style={{ width: `${robot.battery_percent}%` }}
          />
        </div>
        <span>{robot.battery_percent.toFixed(0)}%</span>
      </div>

      {robot.current_skill_id && (
        <div className="text-xs text-blue-400 truncate">
          <CircleDot className="inline h-3 w-3 mr-1" />
          {robot.current_skill_id}
        </div>
      )}

      <div className="text-xs text-muted-foreground font-mono">
        ({robot.pose_x.toFixed(2)}, {robot.pose_y.toFixed(2)}) yaw {robot.pose_yaw.toFixed(2)}rad
      </div>
    </div>
  )
}

export function Fleet() {
  const { robots: liveRobots, connected } = useTelemetry()
  const { data: fetchedRobots = [] } = useQuery({
    queryKey: ['robots'],
    queryFn: api.robots.list,
    refetchInterval: 5000,
  })
  const { data: fleetStatus } = useQuery({
    queryKey: ['fleet-status'],
    queryFn: api.fleet.status,
    refetchInterval: 2000,
  })

  // Merge: live WebSocket state takes precedence over REST poll
  const merged = new Map(fetchedRobots.map(r => [r.id, r]))
  liveRobots.forEach((r, id) => merged.set(id, { ...merged.get(id), ...r } as Robot))
  const robots = Array.from(merged.values())

  return (
    <div className="flex flex-col gap-6 p-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold">Fleet</h1>
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          {connected
            ? <><Wifi className="h-4 w-4 text-green-400" /> Live</>
            : <><WifiOff className="h-4 w-4 text-red-400" /> Reconnecting…</>}
        </div>
      </div>

      {fleetStatus && (
        <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
          {[
            { label: 'Total', value: fleetStatus.total, color: 'text-foreground' },
            { label: 'Online', value: fleetStatus.online, color: 'text-green-400' },
            { label: 'Idle', value: fleetStatus.idle, color: 'text-muted-foreground' },
            { label: 'Executing', value: fleetStatus.executing, color: 'text-blue-400' },
            { label: 'Simulated', value: fleetStatus.simulated, color: 'text-purple-400' },
          ].map(({ label, value, color }) => (
            <div key={label} className="rounded-lg border border-border bg-card p-3 text-center">
              <div className={cn('text-2xl font-bold', color)}>{value}</div>
              <div className="text-xs text-muted-foreground">{label}</div>
            </div>
          ))}
        </div>
      )}

      {robots.length === 0 ? (
        <div className="text-center py-16 text-muted-foreground">
          <Bot className="mx-auto h-12 w-12 mb-3 opacity-30" />
          <p>No robots registered. Start the Gazebo simulation or connect a real robot.</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4">
          {robots.map(r => <RobotCard key={r.id} robot={r} />)}
        </div>
      )}
    </div>
  )
}
