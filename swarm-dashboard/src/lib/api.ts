const BASE = import.meta.env.VITE_ORCHESTRATOR_URL ?? 'http://localhost:8080'

// Optional API key — set VITE_API_KEY in .env / docker-compose env to enable
// server-side auth. Leave empty for dev (server ignores missing key when
// API_KEY env var is unset).
const API_KEY = import.meta.env.VITE_API_KEY ?? ''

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
  experiment_id?: string
  status: 'collecting' | 'aggregating' | 'complete' | 'failed'
  updates_received: number
  updates_required: number
  new_version: string
  aggregate_loss: number
  num_contributors: number
  insight_text?: string
  window_open_at: string
  window_close_at: string
  completed_at?: string
}

export interface Experiment {
  id: string
  name: string
  description: string
  skill_id: string
  hyper_params: Record<string, string>
  tags: string[]
  created_at: string
}

export interface Mission {
  id: string
  goal_text: string
  plan_json: string
  report_md: string
  status: 'planning' | 'ready' | 'executing' | 'completed' | 'failed'
  created_at: string
  executed_at?: string
}

export interface MissionStep {
  id: string
  mission_id: string
  step_order: number
  robot_id: string
  skill_id: string
  params: Record<string, string>
  depends_on_step_id?: string
  task_id?: string
}

export interface Task {
  id: string
  robot_id: string
  skill_id: string
  params: Record<string, string>
  priority: number
  status: 'pending' | 'running' | 'completed' | 'failed' | 'cancelled'
  depends_on_task_id?: string
  created_at: string
  started_at?: string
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

function authHeaders(extra?: Record<string, string>): Record<string, string> {
  const headers: Record<string, string> = { ...extra }
  if (API_KEY) headers['X-API-Key'] = API_KEY
  return headers
}

async function get<T>(path: string): Promise<T> {
  const r = await fetch(`${BASE}${path}`, { headers: authHeaders() })
  if (!r.ok) throw new Error(`${r.status} ${r.statusText}`)
  return r.json() as Promise<T>
}

async function post<T>(path: string, body?: unknown): Promise<T> {
  const r = await fetch(`${BASE}${path}`, {
    method: 'POST',
    headers: authHeaders(body ? { 'Content-Type': 'application/json' } : undefined),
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
      fetch(`${BASE}/api/v1/skills`, {
        method: 'POST',
        headers: authHeaders(),
        body: form,
      }).then(r => r.json()),
    deploy: (id: string, robotIds: string[], rolloutPercentage = 100, params: Record<string, string> = {}) =>
      post(`/api/v1/skills/${id}/deploy`, { robot_ids: robotIds, rollout_percentage: rolloutPercentage, params }),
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
    experiments: (skillId?: string) =>
      get<Experiment[]>(`/api/v1/federated/experiments${skillId ? `?skill_id=${skillId}` : ''}`),
    createExperiment: (name: string, description: string, skillId: string, hyperParams: Record<string, string>, tags: string[]) =>
      post<Experiment>('/api/v1/federated/experiments', { name, description, skill_id: skillId, hyper_params: hyperParams, tags }),
  },
  missions: {
    list: () => get<Mission[]>('/api/v1/missions'),
    get: (id: string) => get<{ mission: Mission; steps: MissionStep[] }>(`/api/v1/missions/${id}`),
    create: (goal: string) => post<{ mission: Mission; steps: MissionStep[] }>('/api/v1/missions', { goal }),
    execute: (id: string) => post(`/api/v1/missions/${id}/execute`),
    report: (id: string) => post<{ report_md: string }>(`/api/v1/missions/${id}/report`),
    config: () => get<{ provider: string; model: string; available: boolean }>('/api/v1/config/llm'),
  },
  tasks: {
    list: (robotId: string, status?: string) =>
      get<Task[]>(`/api/v1/robots/${robotId}/tasks${status ? `?status=${status}` : ''}`),
    create: (robotId: string, skillId: string, params: Record<string, string> = {}, priority = 0, dependsOn = '') =>
      post<Task>(`/api/v1/robots/${robotId}/tasks`, {
        skill_id: skillId,
        params,
        priority,
        depends_on_task_id: dependsOn || undefined,
      }),
    cancel: (robotId: string, taskId: string) =>
      fetch(`${BASE}/api/v1/robots/${robotId}/tasks/${taskId}`, {
        method: 'DELETE',
        headers: authHeaders(),
      }).then(r => r.json()),
  },
}
