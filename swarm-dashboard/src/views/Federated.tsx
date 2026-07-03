import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Brain, Users, TrendingDown, Clock, Filter, FlaskConical, Plus, X } from 'lucide-react'
import { useState } from 'react'
import {
  ComposedChart, Area, Bar, XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer, Legend,
} from 'recharts'
import { api, type AggregationRound } from '@/lib/api'
import { useTelemetry } from '@/hooks/useTelemetry'
import { cn } from '@/lib/utils'

const STATUS_BADGE: Record<string, string> = {
  collecting: 'bg-yellow-900 text-yellow-200',
  aggregating: 'bg-blue-900 text-blue-200',
  complete: 'bg-green-900 text-green-200',
  failed: 'bg-red-900 text-red-200',
}

function RoundRow({ round }: { round: AggregationRound }) {
  return (
    <div className="rounded border border-border bg-card/50 p-3 flex flex-col gap-2 text-sm">
      <div className="flex items-center gap-4">
        <span className={cn('text-xs px-2 py-0.5 rounded-full font-medium', STATUS_BADGE[round.status] ?? 'bg-secondary text-foreground')}>
          {round.status}
        </span>
        <span className="text-muted-foreground font-mono text-xs truncate flex-1">{round.skill_id.slice(0, 12)}…</span>
        <div className="flex items-center gap-1 text-muted-foreground">
          <Users className="h-3.5 w-3.5" />
          <span>{round.num_contributors}/{round.updates_required}</span>
        </div>
        {round.aggregate_loss > 0 && (
          <div className="flex items-center gap-1 text-muted-foreground">
            <TrendingDown className="h-3.5 w-3.5" />
            <span>{round.aggregate_loss.toFixed(4)}</span>
          </div>
        )}
        {round.new_version && (
          <span className="text-xs text-green-400 font-mono">→ {round.new_version.slice(-10)}</span>
        )}
        <div className="flex items-center gap-1 text-muted-foreground text-xs">
          <Clock className="h-3 w-3" />
          <span>{new Date(round.window_open_at).toLocaleTimeString()}</span>
        </div>
      </div>
      {round.insight_text && (
        <blockquote className="border-l-2 border-blue-700 pl-3 text-xs text-blue-300 italic">
          {round.insight_text}
        </blockquote>
      )}
    </div>
  )
}

// ── New Experiment dialog ─────────────────────────────────────────────────────

function NewExperimentDialog({ skillId, onClose }: { skillId: string; onClose: () => void }) {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [desc, setDesc] = useState('')
  const [tags, setTags] = useState('')

  const createMutation = useMutation({
    mutationFn: () => api.federated.createExperiment(
      name, desc, skillId, {},
      tags.split(',').map(t => t.trim()).filter(Boolean)
    ),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['fed-experiments'] })
      onClose()
    },
  })

  return (
    <div className="fixed inset-0 bg-black/60 flex items-center justify-center z-50 p-4" onClick={onClose}>
      <div className="rounded-xl border border-border bg-card w-full max-w-md p-6 space-y-4 shadow-2xl" onClick={e => e.stopPropagation()}>
        <div className="flex items-center justify-between">
          <h3 className="font-semibold">New Experiment</h3>
          <button onClick={onClose}><X className="h-4 w-4 text-muted-foreground" /></button>
        </div>
        <div className="space-y-3">
          <div>
            <label className="text-xs text-muted-foreground">Name *</label>
            <input
              className="w-full mt-1 bg-secondary border border-border rounded px-3 py-1.5 text-sm"
              value={name}
              onChange={e => setName(e.target.value)}
              placeholder="e.g. baseline-v1"
            />
          </div>
          <div>
            <label className="text-xs text-muted-foreground">Description</label>
            <input
              className="w-full mt-1 bg-secondary border border-border rounded px-3 py-1.5 text-sm"
              value={desc}
              onChange={e => setDesc(e.target.value)}
              placeholder="Short description"
            />
          </div>
          <div>
            <label className="text-xs text-muted-foreground">Tags (comma-separated)</label>
            <input
              className="w-full mt-1 bg-secondary border border-border rounded px-3 py-1.5 text-sm"
              value={tags}
              onChange={e => setTags(e.target.value)}
              placeholder="e.g. lr=0.01, warehouse, v2"
            />
          </div>
        </div>
        <button
          onClick={() => createMutation.mutate()}
          disabled={!name || createMutation.isPending}
          className="w-full rounded-lg bg-primary text-primary-foreground py-2 text-sm font-medium disabled:opacity-50"
        >
          {createMutation.isPending ? 'Creating…' : 'Create Experiment'}
        </button>
      </div>
    </div>
  )
}

export function FederatedLearning() {
  const [skillFilter, setSkillFilter] = useState('')
  const [showNewExp, setShowNewExp] = useState(false)

  const { data: allRounds = [] } = useQuery({
    queryKey: ['fed-rounds'],
    queryFn: () => api.federated.rounds(),
    refetchInterval: 5000,
  })

  const { data: skills = [] } = useQuery({
    queryKey: ['skills'],
    queryFn: api.skills.list,
  })

  const { p2pPeerCount } = useTelemetry()

  const { data: experiments = [] } = useQuery({
    queryKey: ['fed-experiments', skillFilter],
    queryFn: () => api.federated.experiments(skillFilter || undefined),
    refetchInterval: 10000,
  })

  // Apply skill filter
  const rounds = skillFilter
    ? allRounds.filter(r => r.skill_id === skillFilter)
    : allRounds

  // Build loss chart data from completed rounds (most recent first from API → reverse for chart)
  const chartData = rounds
    .filter(r => r.status === 'complete' && r.aggregate_loss > 0)
    .slice(0, 30)
    .reverse()
    .map((r, i) => ({ round: i + 1, loss: r.aggregate_loss, contributors: r.num_contributors }))

  const totalRounds = rounds.length
  const completedRounds = rounds.filter(r => r.status === 'complete').length
  const activeRounds = rounds.filter(r => r.status === 'collecting' || r.status === 'aggregating').length
  const avgContributors = completedRounds > 0
    ? (rounds.filter(r => r.status === 'complete').reduce((s, r) => s + r.num_contributors, 0) / completedRounds).toFixed(1)
    : '—'

  return (
    <div className="flex flex-col gap-6 p-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold">Federated Learning</h1>

        {/* Per-skill filter */}
        <div className="flex items-center gap-2">
          <Filter className="h-4 w-4 text-muted-foreground" />
          <select
            value={skillFilter}
            onChange={e => setSkillFilter(e.target.value)}
            className="bg-secondary border border-border rounded px-3 py-1.5 text-sm text-foreground"
          >
            <option value="">All skills</option>
            {skills.map(s => (
              <option key={s.id} value={s.id}>{s.name} v{s.version}</option>
            ))}
          </select>
        </div>
      </div>

      {/* Stats */}
      <div className="grid grid-cols-2 sm:grid-cols-5 gap-4">
        {[
          { label: 'Total Rounds', value: totalRounds, color: undefined },
          { label: 'Completed', value: completedRounds, color: 'text-green-400' },
          { label: 'Active', value: activeRounds, color: 'text-yellow-400' },
          { label: 'Avg Contributors', value: avgContributors, color: 'text-blue-400' },
          { label: 'P2P Peers', value: p2pPeerCount, color: 'text-purple-400' },
        ].map(({ label, value, color }) => (
          <div key={label} className="rounded-lg border border-border bg-card p-4 text-center">
            <div className={cn('text-3xl font-bold', color ?? 'text-foreground')}>{value}</div>
            <div className="text-xs text-muted-foreground mt-1">{label}</div>
          </div>
        ))}
      </div>

      {/* Experiments */}
      {experiments.length > 0 && (
        <div className="rounded-lg border border-border bg-card p-4 space-y-2">
          <div className="flex items-center justify-between">
            <h3 className="font-semibold text-sm flex items-center gap-1.5">
              <FlaskConical className="h-4 w-4 text-muted-foreground" />
              Experiments
            </h3>
            <button
              onClick={() => setShowNewExp(true)}
              className="flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground"
            >
              <Plus className="h-3.5 w-3.5" /> New
            </button>
          </div>
          <div className="flex flex-wrap gap-2">
            {experiments.map(exp => (
              <div key={exp.id} className="rounded-lg border border-border bg-secondary/50 px-3 py-1.5 text-xs">
                <span className="font-medium">{exp.name}</span>
                {exp.tags?.length > 0 && (
                  <span className="ml-1.5 text-muted-foreground">{exp.tags.join(', ')}</span>
                )}
              </div>
            ))}
          </div>
        </div>
      )}

      {experiments.length === 0 && (
        <div className="flex items-center justify-between rounded-lg border border-dashed border-border p-3 text-xs text-muted-foreground">
          <span>No experiments yet for this skill.</span>
          <button
            onClick={() => setShowNewExp(true)}
            className="flex items-center gap-1 hover:text-foreground"
          >
            <Plus className="h-3 w-3" /> Create experiment
          </button>
        </div>
      )}

      {/* Loss chart */}
      {chartData.length > 1 && (
        <div className="rounded-lg border border-border bg-card p-5">
          <h3 className="font-semibold mb-4">
            Aggregate Loss over Rounds
            {skillFilter && skills.find(s => s.id === skillFilter) && (
              <span className="ml-2 text-sm font-normal text-muted-foreground">
                — {skills.find(s => s.id === skillFilter)!.name}
              </span>
            )}
          </h3>
          <ResponsiveContainer width="100%" height={220}>
            <ComposedChart data={chartData}>
              <defs>
                <linearGradient id="lossGrad" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="5%" stopColor="#3b82f6" stopOpacity={0.3} />
                  <stop offset="95%" stopColor="#3b82f6" stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid strokeDasharray="3 3" stroke="hsl(var(--border))" />
              <XAxis dataKey="round" tick={{ fontSize: 11, fill: 'hsl(var(--muted-foreground))' }} />
              <YAxis yAxisId="loss" tick={{ fontSize: 11, fill: 'hsl(var(--muted-foreground))' }} />
              <YAxis yAxisId="contributors" orientation="right" tick={{ fontSize: 11, fill: 'hsl(var(--muted-foreground))' }} allowDecimals={false} />
              <Tooltip
                contentStyle={{ background: 'hsl(var(--card))', border: '1px solid hsl(var(--border))' }}
                labelStyle={{ color: 'hsl(var(--foreground))' }}
              />
              <Legend wrapperStyle={{ fontSize: 12, color: 'hsl(var(--muted-foreground))' }} />
              <Bar yAxisId="contributors" dataKey="contributors" fill="#8b5cf6" opacity={0.4} name="Contributors" />
              <Area yAxisId="loss" type="monotone" dataKey="loss" stroke="#3b82f6" fill="url(#lossGrad)" strokeWidth={2} name="Aggregate Loss" />
            </ComposedChart>
          </ResponsiveContainer>
        </div>
      )}

      {/* Round list */}
      <div className="flex flex-col gap-2">
        <h3 className="font-semibold">
          Aggregation Rounds
          {skillFilter && <span className="text-sm font-normal text-muted-foreground ml-2">(filtered)</span>}
        </h3>
        {rounds.length === 0 && (
          <div className="text-center py-12 text-muted-foreground">
            <Brain className="mx-auto h-12 w-12 mb-3 opacity-30" />
            <p>{skillFilter ? 'No rounds for this skill yet.' : 'No aggregation rounds yet. Deploy a skill and let robots train.'}</p>
          </div>
        )}
        {rounds.map(r => <RoundRow key={r.id} round={r} />)}
      </div>

      {showNewExp && (
        <NewExperimentDialog skillId={skillFilter} onClose={() => setShowNewExp(false)} />
      )}
    </div>
  )
}
