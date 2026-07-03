import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bot, ChevronRight, FileText, Play, Target, Zap } from 'lucide-react'
import { useState } from 'react'
import { api, type Mission, type MissionStep } from '@/lib/api'
import { cn } from '@/lib/utils'

const MISSION_STATUS_COLOR: Record<string, string> = {
  planning:  'text-yellow-400 bg-yellow-900/30',
  ready:     'text-blue-400 bg-blue-900/30',
  executing: 'text-purple-400 bg-purple-900/30',
  completed: 'text-green-400 bg-green-900/30',
  failed:    'text-red-400 bg-red-900/30',
}

// ── Mission detail panel ──────────────────────────────────────────────────────

function MissionDetail({ missionId, onClose }: { missionId: string; onClose: () => void }) {
  const qc = useQueryClient()

  const { data, isLoading } = useQuery({
    queryKey: ['mission', missionId],
    queryFn: () => api.missions.get(missionId),
    refetchInterval: 3000,
  })

  const executeMutation = useMutation({
    mutationFn: () => api.missions.execute(missionId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['mission', missionId] }),
  })

  const reportMutation = useMutation({
    mutationFn: () => api.missions.report(missionId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['mission', missionId] }),
  })

  const mission = data?.mission
  const steps: MissionStep[] = data?.steps ?? []

  return (
    <div className="fixed inset-0 bg-black/60 flex items-center justify-center z-50 p-4" onClick={onClose}>
      <div
        className="rounded-xl border border-border bg-card w-full max-w-2xl max-h-[85vh] flex flex-col shadow-2xl overflow-hidden"
        onClick={e => e.stopPropagation()}
      >
        <div className="flex items-center justify-between px-6 py-4 border-b border-border">
          <div className="flex items-center gap-2">
            <Target className="h-4 w-4 text-muted-foreground" />
            <span className="font-semibold">Mission</span>
            {mission && (
              <span className={cn('text-xs px-2 py-0.5 rounded-full font-medium', MISSION_STATUS_COLOR[mission.status])}>
                {mission.status}
              </span>
            )}
          </div>
          <button onClick={onClose} className="text-muted-foreground hover:text-foreground text-sm">✕</button>
        </div>

        {isLoading && <div className="flex-1 flex items-center justify-center text-muted-foreground p-10">Loading…</div>}

        {mission && (
          <div className="flex-1 overflow-y-auto p-6 space-y-5">
            <section>
              <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-2">Goal</h4>
              <p className="text-sm">{mission.goal_text}</p>
            </section>

            {steps.length > 0 && (
              <section>
                <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-2">Plan Steps</h4>
                <div className="flex flex-col gap-1.5">
                  {steps.map((s, i) => (
                    <div key={s.id} className="flex items-center gap-2 rounded-lg border border-border bg-secondary/50 px-3 py-2 text-xs">
                      <span className="text-muted-foreground w-5 shrink-0">{i + 1}.</span>
                      <Bot className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
                      <span className="font-mono truncate flex-1">
                        {s.robot_id.slice(0, 10)}… → {s.skill_id.slice(0, 16)}
                      </span>
                      {Object.keys(s.params ?? {}).length > 0 && (
                        <span className="text-muted-foreground">{Object.keys(s.params).length} params</span>
                      )}
                    </div>
                  ))}
                </div>
              </section>
            )}

            {mission.report_md && (
              <section>
                <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-2">Report</h4>
                <pre className="text-xs bg-secondary/50 rounded-lg p-3 whitespace-pre-wrap font-sans leading-relaxed">
                  {mission.report_md}
                </pre>
              </section>
            )}

            <div className="flex gap-2 pt-2">
              {mission.status === 'ready' && (
                <button
                  onClick={() => executeMutation.mutate()}
                  disabled={executeMutation.isPending}
                  className="flex items-center gap-1.5 rounded-lg bg-blue-600 hover:bg-blue-700 text-white px-3 py-2 text-xs font-medium disabled:opacity-50"
                >
                  <Play className="h-3.5 w-3.5" />
                  Execute Mission
                </button>
              )}
              {(mission.status === 'completed' || mission.status === 'executing') && (
                <button
                  onClick={() => reportMutation.mutate()}
                  disabled={reportMutation.isPending}
                  className="flex items-center gap-1.5 rounded-lg border border-border hover:bg-accent px-3 py-2 text-xs"
                >
                  <FileText className="h-3.5 w-3.5" />
                  {reportMutation.isPending ? 'Generating…' : 'Generate Report'}
                </button>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

// ── Missions view ─────────────────────────────────────────────────────────────

export function Missions() {
  const qc = useQueryClient()
  const [goal, setGoal] = useState('')
  const [selectedId, setSelectedId] = useState<string | null>(null)

  const { data: llmConfig } = useQuery({
    queryKey: ['llm-config'],
    queryFn: api.missions.config,
    retry: false,
  })

  const { data: missions = [], isLoading } = useQuery({
    queryKey: ['missions'],
    queryFn: api.missions.list,
    refetchInterval: 5000,
  })

  const planMutation = useMutation({
    mutationFn: (g: string) => api.missions.create(g),
    onSuccess: (data) => {
      qc.invalidateQueries({ queryKey: ['missions'] })
      setGoal('')
      setSelectedId(data.mission.id)
    },
  })

  const llmAvailable = llmConfig?.available ?? false

  return (
    <div className="flex flex-col gap-6 p-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-3">
          <h1 className="text-2xl font-bold">Missions</h1>
          {llmConfig && (
            <span className={cn(
              'flex items-center gap-1 text-xs px-2 py-0.5 rounded-full font-medium',
              llmAvailable ? 'bg-green-900/40 text-green-300' : 'bg-secondary text-muted-foreground'
            )}>
              <Zap className="h-3 w-3" />
              {llmAvailable ? `${llmConfig.provider} / ${llmConfig.model}` : 'LLM not configured'}
            </span>
          )}
        </div>
      </div>

      {/* Mission planner input */}
      <div className="rounded-xl border border-border bg-card p-5 space-y-3">
        <h2 className="text-sm font-semibold">Plan a New Mission</h2>
        {!llmAvailable && (
          <p className="text-xs text-yellow-400 bg-yellow-900/20 rounded-lg px-3 py-2">
            LLM not configured. Set <code className="font-mono">LLM_PROVIDER</code> and <code className="font-mono">LLM_API_KEY</code> environment variables to enable AI mission planning.
          </p>
        )}
        <textarea
          className="w-full bg-secondary border border-border rounded-lg px-3 py-2 text-sm placeholder:text-muted-foreground resize-none focus:outline-none focus:ring-1 focus:ring-ring h-24 disabled:opacity-50"
          placeholder="Describe your mission goal in plain English…&#10;e.g. 'Navigate robots 1 and 2 to the loading dock, pick up pallets A and B, and deliver to zone 4'"
          value={goal}
          onChange={e => setGoal(e.target.value)}
          disabled={!llmAvailable || planMutation.isPending}
        />
        <div className="flex items-center justify-between">
          <span className="text-xs text-muted-foreground">
            The AI planner will decompose your goal into skill assignments.
          </span>
          <button
            onClick={() => goal.trim() && planMutation.mutate(goal.trim())}
            disabled={!llmAvailable || !goal.trim() || planMutation.isPending}
            className="flex items-center gap-1.5 rounded-lg bg-primary text-primary-foreground hover:bg-primary/90 px-4 py-2 text-sm font-medium disabled:opacity-50 transition-colors"
          >
            <Target className="h-4 w-4" />
            {planMutation.isPending ? 'Planning…' : 'Plan Mission'}
          </button>
        </div>
        {planMutation.isError && (
          <p className="text-xs text-red-400">
            Error: {(planMutation.error as Error).message}
          </p>
        )}
      </div>

      {/* Mission history */}
      <div>
        <h2 className="text-sm font-semibold mb-3">Mission History</h2>
        {isLoading && <p className="text-sm text-muted-foreground">Loading…</p>}
        {missions.length === 0 && !isLoading && (
          <div className="text-center py-12 text-muted-foreground">
            <Target className="mx-auto h-10 w-10 mb-3 opacity-30" />
            <p>No missions yet. Describe a goal above to plan your first mission.</p>
          </div>
        )}
        <div className="flex flex-col gap-2">
          {(missions as Mission[]).map(m => (
            <button
              key={m.id}
              onClick={() => setSelectedId(m.id)}
              className="text-left rounded-lg border border-border bg-card hover:bg-accent/30 transition-colors px-4 py-3 flex items-center gap-3"
            >
              <Target className="h-4 w-4 text-muted-foreground shrink-0" />
              <div className="flex-1 min-w-0">
                <p className="text-sm font-medium truncate">{m.goal_text}</p>
                <p className="text-xs text-muted-foreground">{new Date(m.created_at).toLocaleString()}</p>
              </div>
              <span className={cn('text-xs px-1.5 py-0.5 rounded font-medium shrink-0', MISSION_STATUS_COLOR[m.status])}>
                {m.status}
              </span>
              <ChevronRight className="h-4 w-4 text-muted-foreground shrink-0" />
            </button>
          ))}
        </div>
      </div>

      {selectedId && (
        <MissionDetail missionId={selectedId} onClose={() => setSelectedId(null)} />
      )}
    </div>
  )
}
