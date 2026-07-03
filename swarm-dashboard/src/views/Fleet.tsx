import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Battery, Bot, CircleDot, Cpu, ListOrdered, Trash2, Wifi, WifiOff, X, Clock } from 'lucide-react'
import { useState } from 'react'
import { useTelemetry } from '@/hooks/useTelemetry'
import { api, type Robot, type Deployment, type Task } from '@/lib/api'
import { cn } from '@/lib/utils'

const STATUS_COLOR: Record<string, string> = {
  idle: 'bg-green-500',
  executing_skill: 'bg-blue-500',
  error: 'bg-red-500',
  charging: 'bg-yellow-500',
  offline: 'bg-gray-500',
}

const DEPLOY_STATUS_COLOR: Record<string, string> = {
  pending: 'text-yellow-400',
  active: 'text-blue-400',
  completed: 'text-green-400',
  failed: 'text-red-400',
}

const TASK_STATUS_COLOR: Record<string, string> = {
  pending: 'text-yellow-400',
  running: 'text-blue-400',
  completed: 'text-green-400',
  failed: 'text-red-400',
  cancelled: 'text-muted-foreground',
}

// ── Task queue panel ──────────────────────────────────────────────────────────

function TaskQueuePanel({ robotId }: { robotId: string }) {
  const qc = useQueryClient()

  const { data: tasks = [] } = useQuery({
    queryKey: ['tasks', robotId],
    queryFn: () => api.tasks.list(robotId),
    refetchInterval: 3000,
  })

  const cancelMutation = useMutation({
    mutationFn: (taskId: string) => api.tasks.cancel(robotId, taskId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['tasks', robotId] }),
  })

  const activeTasks = tasks.filter((t: Task) => t.status === 'pending' || t.status === 'running')
  const pastTasks = tasks.filter((t: Task) => t.status !== 'pending' && t.status !== 'running').slice(0, 5)

  return (
    <section>
      <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-3 flex items-center gap-1.5">
        <ListOrdered className="h-3.5 w-3.5" />
        Task Queue
        {activeTasks.length > 0 && (
          <span className="ml-1 rounded-full bg-blue-900 text-blue-200 text-xs px-1.5 py-0.5">{activeTasks.length}</span>
        )}
      </h4>

      {activeTasks.length === 0 && pastTasks.length === 0 ? (
        <p className="text-xs text-muted-foreground">No tasks queued.</p>
      ) : (
        <div className="flex flex-col gap-1.5">
          {activeTasks.map((t: Task) => (
            <div key={t.id} className="flex items-center gap-2 rounded-lg border border-border bg-secondary/50 px-3 py-2 text-xs">
              <span className={cn('font-medium w-14 shrink-0', TASK_STATUS_COLOR[t.status])}>{t.status}</span>
              <span className="font-mono truncate flex-1">{t.skill_id.slice(0, 20)}</span>
              {t.priority > 0 && (
                <span className="text-muted-foreground shrink-0">p{t.priority}</span>
              )}
              {t.status === 'pending' && (
                <button
                  onClick={() => cancelMutation.mutate(t.id)}
                  className="rounded p-0.5 hover:bg-red-900/50 text-muted-foreground hover:text-red-300 transition-colors"
                  title="Cancel task"
                >
                  <Trash2 className="h-3 w-3" />
                </button>
              )}
            </div>
          ))}
          {pastTasks.length > 0 && (
            <details className="text-xs">
              <summary className="cursor-pointer text-muted-foreground hover:text-foreground py-1">
                {pastTasks.length} completed/failed
              </summary>
              <div className="flex flex-col gap-1 mt-1">
                {pastTasks.map((t: Task) => (
                  <div key={t.id} className="flex items-center gap-2 rounded-lg border border-border/50 bg-secondary/30 px-3 py-1.5 text-xs opacity-60">
                    <span className={cn('font-medium w-14 shrink-0', TASK_STATUS_COLOR[t.status])}>{t.status}</span>
                    <span className="font-mono truncate flex-1">{t.skill_id.slice(0, 20)}</span>
                  </div>
                ))}
              </div>
            </details>
          )}
        </div>
      )}
    </section>
  )
}

// ── Robot detail modal ────────────────────────────────────────────────────────

function RobotModal({ robotId, onClose }: { robotId: string; onClose: () => void }) {
  const { data, isLoading } = useQuery({
    queryKey: ['robot', robotId],
    queryFn: () => api.robots.get(robotId),
    refetchInterval: 2000,
  })

  const robot = data?.robot
  const deployments: Deployment[] = data?.deployments ?? []

  return (
    <div
      className="fixed inset-0 bg-black/60 flex items-center justify-center z-50 p-4"
      onClick={onClose}
    >
      <div
        className="rounded-xl border border-border bg-card w-full max-w-2xl max-h-[85vh] flex flex-col overflow-hidden shadow-2xl"
        onClick={e => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-6 py-4 border-b border-border">
          <div className="flex items-center gap-3">
            <Bot className="h-5 w-5 text-muted-foreground" />
            <span className="font-semibold">{robot?.name || robotId.slice(0, 8)}</span>
            {robot?.is_simulated && (
              <span className="text-xs px-1.5 py-0.5 rounded bg-purple-900 text-purple-200">sim</span>
            )}
            {robot && (
              <span className={cn('h-2 w-2 rounded-full', STATUS_COLOR[robot.status] ?? 'bg-gray-500')} />
            )}
          </div>
          <button onClick={onClose} className="rounded-md p-1 hover:bg-accent">
            <X className="h-4 w-4" />
          </button>
        </div>

        {isLoading && (
          <div className="flex-1 flex items-center justify-center text-muted-foreground p-10">
            Loading…
          </div>
        )}

        {robot && (
          <div className="flex-1 overflow-y-auto p-6 space-y-6">
            {/* Live telemetry */}
            <section>
              <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-3">Telemetry</h4>
              <div className="grid grid-cols-2 gap-3 text-sm">
                <div className="rounded-lg bg-secondary p-3">
                  <div className="text-xs text-muted-foreground mb-1">Battery</div>
                  <div className="flex items-center gap-2">
                    <div className="flex-1 h-2 bg-background rounded-full overflow-hidden">
                      <div
                        className={cn('h-full rounded-full', robot.battery_percent > 20 ? 'bg-green-500' : 'bg-red-500')}
                        style={{ width: `${robot.battery_percent}%` }}
                      />
                    </div>
                    <span className={cn('font-medium', robot.battery_percent <= 20 ? 'text-red-400' : '')}>
                      {robot.battery_percent.toFixed(0)}%
                    </span>
                  </div>
                </div>

                <div className="rounded-lg bg-secondary p-3">
                  <div className="text-xs text-muted-foreground mb-1">Status</div>
                  <div className="flex items-center gap-2">
                    <span className={cn('h-2 w-2 rounded-full', STATUS_COLOR[robot.status] ?? 'bg-gray-500')} />
                    <span className="capitalize">{robot.status.replace('_', ' ')}</span>
                  </div>
                </div>

                <div className="rounded-lg bg-secondary p-3">
                  <div className="text-xs text-muted-foreground mb-1">Pose</div>
                  <div className="font-mono text-xs">
                    x={robot.pose_x.toFixed(3)} y={robot.pose_y.toFixed(3)}<br />
                    yaw={robot.pose_yaw.toFixed(3)} rad
                  </div>
                </div>

                <div className="rounded-lg bg-secondary p-3">
                  <div className="text-xs text-muted-foreground mb-1">Hardware</div>
                  <div className="text-xs">{robot.chassis_type}</div>
                  <div className="text-xs text-muted-foreground">{robot.dof} DoF · {robot.sensors?.join(', ')}</div>
                </div>
              </div>
            </section>

            {/* Current skill */}
            {robot.current_skill_id && (
              <section>
                <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-3">Active Skill</h4>
                <div className="flex items-center gap-2 rounded-lg bg-blue-950/50 border border-blue-800 px-4 py-3 text-sm">
                  <CircleDot className="h-4 w-4 text-blue-400 shrink-0" />
                  <span className="font-mono text-blue-300">{robot.current_skill_id}</span>
                </div>
              </section>
            )}

            {/* Meta */}
            <section>
              <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-3">Info</h4>
              <dl className="grid grid-cols-2 gap-2 text-xs">
                <dt className="text-muted-foreground">Agent version</dt>
                <dd className="font-mono">{robot.agent_version || '—'}</dd>
                <dt className="text-muted-foreground">Robot ID</dt>
                <dd className="font-mono truncate">{robot.id}</dd>
                <dt className="text-muted-foreground">Registered</dt>
                <dd>{new Date(robot.created_at).toLocaleString()}</dd>
                <dt className="text-muted-foreground">Last seen</dt>
                <dd>{new Date(robot.last_seen).toLocaleString()}</dd>
              </dl>
            </section>

            {/* Task queue */}
            <TaskQueuePanel robotId={robotId} />

            {/* Deployment history */}
            <section>
              <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-3">
                Deployment History
              </h4>
              {deployments.length === 0 ? (
                <p className="text-xs text-muted-foreground">No deployments yet.</p>
              ) : (
                <div className="flex flex-col gap-2">
                  {deployments.map(d => (
                    <div key={d.id} className="flex items-center gap-3 rounded-lg border border-border bg-secondary/50 px-3 py-2 text-xs">
                      <Cpu className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
                      <span className="font-mono truncate flex-1">{d.skill_id.slice(0, 16)}…</span>
                      <span className={cn('font-medium', DEPLOY_STATUS_COLOR[d.status] ?? 'text-foreground')}>{d.status}</span>
                      <div className="flex items-center gap-1 text-muted-foreground">
                        <Clock className="h-3 w-3" />
                        {new Date(d.deployed_at).toLocaleDateString()}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </section>
          </div>
        )}
      </div>
    </div>
  )
}

// ── Robot card ────────────────────────────────────────────────────────────────

function RobotCard({ robot, onClick }: { robot: Robot; onClick: () => void }) {
  const batteryLow = robot.battery_percent <= 20
  return (
    <button
      className="rounded-lg border border-border bg-card p-4 flex flex-col gap-3 text-left hover:bg-accent/30 transition-colors w-full"
      onClick={onClick}
    >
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
        <Battery className={cn('h-3.5 w-3.5', batteryLow ? 'text-red-400' : '')} />
        <div className="flex-1 h-1.5 bg-secondary rounded-full overflow-hidden">
          <div
            className={cn('h-full rounded-full transition-all', batteryLow ? 'bg-red-500' : 'bg-green-500')}
            style={{ width: `${robot.battery_percent}%` }}
          />
        </div>
        <span className={cn(batteryLow ? 'text-red-400 font-medium' : '')}>{robot.battery_percent.toFixed(0)}%</span>
        {batteryLow && <span className="text-red-400 text-xs">⚠</span>}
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
    </button>
  )
}

// ── Fleet view ────────────────────────────────────────────────────────────────

export function Fleet() {
  const { robots: liveRobots, connected } = useTelemetry()
  const [selectedRobotId, setSelectedRobotId] = useState<string | null>(null)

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

  const lowBatteryCount = robots.filter(r => r.battery_percent <= 20 && r.status !== 'offline').length

  return (
    <div className="flex flex-col gap-6 p-6">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-3">
          <h1 className="text-2xl font-bold">Fleet</h1>
          {lowBatteryCount > 0 && (
            <span className="text-xs bg-red-900 text-red-200 px-2 py-0.5 rounded-full font-medium">
              {lowBatteryCount} low battery
            </span>
          )}
        </div>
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
          {robots.map(r => (
            <RobotCard key={r.id} robot={r} onClick={() => setSelectedRobotId(r.id)} />
          ))}
        </div>
      )}

      {selectedRobotId && (
        <RobotModal robotId={selectedRobotId} onClose={() => setSelectedRobotId(null)} />
      )}
    </div>
  )
}
