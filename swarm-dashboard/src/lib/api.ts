const BASE = import.meta.env.VITE_ORCHESTRATOR_URL ?? 'http://localhost:8080'

export type RobotStatus = 'idle' | 'executing_skill' | 'error' | 'charging' | 'offline'

export interface Robot {
  id: string
  name: string
  chassis_type: string
  last_seen: string
  status: RobotStatus
  battery_percent: number
  pose_x: number
  pose_y: number
  pose_yaw: number
  current_skill_id: string
  is_simulated: boolean
  sensors: string[]
  dof: number
  agent_version: string
  created_at: string
}

export interface Skill {
  id: string
  name: string
  version: string
  description: string
  author: string
  manifest: string
  size_bytes: number
  created_at: string
}

export interface Deployment {
  id: string
  skill_id: string
  robot_id: string
  status: 'pending' | 'active' | 'completed' | 'failed'
  deployed_at: string
}

export interface FleetStatus {
  total: number
  online: number
  idle: number
  executing: number
  error: number
  simulated: number
}

export interface AggregationRound {
  id: string
  skill_id: string
  status: 'collecting' | 'aggregating' | 'complete' | 'failed'
  updates_received: number
  updates_required: number
  new_version: string
  aggregate_loss: number
  num_contributors: number
  window_open_at: string
  window_close_at: string
  completed_at?: string
}

export interface SimStatus {
  running: boolean
  world: string
  robot_count: number
  robot_type: string
  started_at?: string
  pid?: number
}

async function get<T>(path: string): Promise<T> {
  const r = await fetch(`${BASE}${path}`)
  if (!r.ok) throw new Error(`${r.status} ${r.statusText}`)
  return r.json() as Promise<T>
}

async function post<T>(path: string, body?: unknown): Promise<T> {
  const r = await fetch(`${BASE}${path}`, {
    method: 'POST',
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  })
  if (!r.ok) throw new Error(`${r.status} ${r.statusText}`)
  return r.json() as Promise<T>
}

export const api = {
  robots: {
    list: () => get<Robot[]>('/api/v1/robots'),
    get: (id: string) => get<{ robot: Robot; deployments: Deployment[] }>(`/api/v1/robots/${id}`),
    assign: (id: string, skillId: string) => post(`/api/v1/robots/${id}/assign`, { skill_id: skillId }),
  },
  fleet: {
    status: () => get<FleetStatus>('/api/v1/fleet/status'),
  },
  skills: {
    list: () => get<Skill[]>('/api/v1/skills'),
    get: (id: string) => get<{ skill: Skill; deployments: Deployment[] }>(`/api/v1/skills/${id}`),
    upload: (form: FormData) =>
      fetch(`${BASE}/api/v1/skills`, { method: 'POST', body: form }).then(r => r.json()),
    deploy: (id: string, robotIds: string[]) =>
      post(`/api/v1/skills/${id}/deploy`, { robot_ids: robotIds }),
  },
  sim: {
    status: () => get<SimStatus>('/api/v1/sim/status'),
    launch: (world: string, robotCount: number, robotType: string) =>
      post<SimStatus>('/api/v1/sim/launch', { world, robot_count: robotCount, robot_type: robotType }),
    stop: () => post('/api/v1/sim/stop'),
  },
  federated: {
    rounds: (skillId?: string) =>
      get<AggregationRound[]>(`/api/v1/federated/rounds${skillId ? `?skill_id=${skillId}` : ''}`),
    round: (id: string) => get(`/api/v1/federated/rounds/${id}`),
  },
}
