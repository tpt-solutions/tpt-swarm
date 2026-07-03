import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Upload, ChevronRight, Cpu, X, Clock, Bot } from 'lucide-react'
import { useState, useRef, useMemo } from 'react'
import { api, type Skill, type Robot, type Deployment } from '@/lib/api'
import { cn } from '@/lib/utils'

interface ParamSpec {
  name: string
  param_type?: string
  default_value?: string
  description?: string
  required?: boolean
}

function parseParamsSchema(manifestRaw: string): ParamSpec[] {
  try {
    // minimal YAML parser for params_schema array — works for simple key: value YAML
    const match = manifestRaw.match(/params_schema:\s*\n((?:\s+-[\s\S]*?)*)(?=\n\w|\s*$)/m)
    if (!match) return []
    // split items and extract name/param_type/default_value/description/required
    return match[1].split(/\n\s+-\s+/).filter(Boolean).map(block => {
      const get = (key: string) => {
        const m = block.match(new RegExp(`${key}:\\s*(.+)`))
        return m ? m[1].trim() : ''
      }
      return {
        name: get('name') || block.split('\n')[0].trim(),
        param_type: get('param_type') || 'string',
        default_value: get('default_value'),
        description: get('description'),
        required: get('required') === 'true',
      }
    }).filter(p => p.name)
  } catch {
    return []
  }
}

// ── Upload form ───────────────────────────────────────────────────────────────

function UploadSkillForm({ onSuccess }: { onSuccess: () => void }) {
  const [uploading, setUploading] = useState(false)
  const [error, setError] = useState('')
  const [successMsg, setSuccessMsg] = useState('')
  const formRef = useRef<HTMLFormElement>(null)

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setError('')
    setSuccessMsg('')
    setUploading(true)
    try {
      const form = new FormData(e.currentTarget)
      const result = await api.skills.upload(form)
      if (result?.id) {
        setSuccessMsg(`Skill "${result.name}" v${result.version} uploaded.`)
        formRef.current?.reset()
        onSuccess()
      } else {
        setError(result?.message ?? 'Upload failed')
      }
    } catch (err) {
      setError(String(err))
    } finally {
      setUploading(false)
    }
  }

  return (
    <form ref={formRef} onSubmit={handleSubmit} className="rounded-lg border border-border bg-card p-5 flex flex-col gap-4">
      <h3 className="font-semibold">Upload Skill</h3>
      <div className="grid grid-cols-2 gap-3">
        <div className="flex flex-col gap-1">
          <label className="text-xs text-muted-foreground">Name</label>
          <input name="name" required className="bg-secondary rounded px-3 py-1.5 text-sm border border-border" />
        </div>
        <div className="flex flex-col gap-1">
          <label className="text-xs text-muted-foreground">Version</label>
          <input name="version" required defaultValue="1.0.0" className="bg-secondary rounded px-3 py-1.5 text-sm border border-border" />
        </div>
      </div>
      <div className="flex flex-col gap-1">
        <label className="text-xs text-muted-foreground">Description</label>
        <input name="description" placeholder="Optional" className="bg-secondary rounded px-3 py-1.5 text-sm border border-border" />
      </div>
      <div className="flex flex-col gap-1">
        <label className="text-xs text-muted-foreground">Author</label>
        <input name="author" placeholder="Optional" className="bg-secondary rounded px-3 py-1.5 text-sm border border-border" />
      </div>
      <div className="flex flex-col gap-1">
        <label className="text-xs text-muted-foreground">ONNX Model (.onnx, max 50 MB)</label>
        <input name="onnx_model" type="file" accept=".onnx" required className="text-sm text-muted-foreground file:mr-3 file:rounded file:border-0 file:bg-secondary file:px-3 file:py-1 file:text-xs" />
      </div>
      <div className="flex flex-col gap-1">
        <label className="text-xs text-muted-foreground">Manifest (.yaml)</label>
        <input name="manifest" type="file" accept=".yaml,.yml" required className="text-sm text-muted-foreground file:mr-3 file:rounded file:border-0 file:bg-secondary file:px-3 file:py-1 file:text-xs" />
      </div>
      {error && <p className="text-xs text-red-400">{error}</p>}
      {successMsg && <p className="text-xs text-green-400">{successMsg}</p>}
      <button
        type="submit"
        disabled={uploading}
        className="flex items-center justify-center gap-2 rounded bg-primary text-primary-foreground px-4 py-2 text-sm font-medium disabled:opacity-50"
      >
        <Upload className="h-4 w-4" />
        {uploading ? 'Uploading…' : 'Upload Skill'}
      </button>
    </form>
  )
}

// ── Deploy dialog ─────────────────────────────────────────────────────────────

function DeployDialog({ skill, robots, onClose, onSuccess }: {
  skill: Skill
  robots: Robot[]
  onClose: () => void
  onSuccess: () => void
}) {
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [deploying, setDeploying] = useState(false)
  const [error, setError] = useState('')
  const [rolloutPct, setRolloutPct] = useState(100)

  const paramsSchema = useMemo(() => parseParamsSchema(skill.manifest ?? ''), [skill.manifest])
  const [paramValues, setParamValues] = useState<Record<string, string>>(() =>
    Object.fromEntries(paramsSchema.map(p => [p.name, p.default_value ?? '']))
  )

  const effectiveCount = selected.size === 0
    ? 0
    : rolloutPct >= 100
    ? selected.size
    : Math.max(1, Math.ceil(selected.size * rolloutPct / 100))

  async function deploy() {
    setDeploying(true)
    setError('')
    try {
      await api.skills.deploy(skill.id, Array.from(selected), rolloutPct, paramValues)
      onSuccess()
      onClose()
    } catch (err) {
      setError(String(err))
    } finally {
      setDeploying(false)
    }
  }

  return (
    <div className="fixed inset-0 bg-black/60 flex items-center justify-center z-50" onClick={onClose}>
      <div className="rounded-lg border border-border bg-card p-6 w-96 flex flex-col gap-4" onClick={e => e.stopPropagation()}>
        <h3 className="font-semibold">Deploy <span className="text-blue-400">{skill.name} v{skill.version}</span></h3>
        <div className="flex flex-col gap-2 max-h-48 overflow-y-auto">
          {robots.length === 0 && <p className="text-sm text-muted-foreground">No robots available.</p>}
          {robots.map(r => (
            <label key={r.id} className="flex items-center gap-3 rounded p-2 hover:bg-accent cursor-pointer">
              <input
                type="checkbox"
                checked={selected.has(r.id)}
                onChange={e => {
                  const s = new Set(selected)
                  e.target.checked ? s.add(r.id) : s.delete(r.id)
                  setSelected(s)
                }}
              />
              <span className="text-sm">{r.name || r.id.slice(0, 8)}</span>
              <span className="text-xs text-muted-foreground ml-auto">{r.status}</span>
            </label>
          ))}
        </div>

        {/* Skill parameters (from manifest params_schema) */}
        {paramsSchema.length > 0 && (
          <div className="flex flex-col gap-2">
            <p className="text-xs font-semibold text-muted-foreground uppercase tracking-wider">Skill Parameters</p>
            {paramsSchema.map(spec => (
              <div key={spec.name} className="flex flex-col gap-1">
                <label className="text-xs flex items-center gap-1">
                  <span className="text-foreground">{spec.name}</span>
                  {spec.required && <span className="text-red-400">*</span>}
                  {spec.description && (
                    <span className="text-muted-foreground">— {spec.description}</span>
                  )}
                </label>
                <input
                  type={spec.param_type === 'int' || spec.param_type === 'float' ? 'number' : 'text'}
                  value={paramValues[spec.name] ?? ''}
                  placeholder={spec.default_value || spec.name}
                  onChange={e => setParamValues(v => ({ ...v, [spec.name]: e.target.value }))}
                  className="bg-secondary rounded px-2 py-1 text-sm border border-border"
                />
              </div>
            ))}
          </div>
        )}

        {/* Canary rollout slider */}
        <div className="flex flex-col gap-2">
          <div className="flex items-center justify-between text-xs">
            <span className="text-muted-foreground">Rollout percentage</span>
            <span className={cn('font-medium tabular-nums', rolloutPct < 100 ? 'text-yellow-400' : 'text-green-400')}>
              {rolloutPct}%
              {selected.size > 0 && rolloutPct < 100 && (
                <span className="text-muted-foreground font-normal ml-1">
                  → {effectiveCount} of {selected.size} robot{selected.size !== 1 ? 's' : ''}
                </span>
              )}
            </span>
          </div>
          <input
            type="range"
            min={1}
            max={100}
            value={rolloutPct}
            onChange={e => setRolloutPct(Number(e.target.value))}
            className="w-full accent-blue-500 h-1.5"
          />
          {rolloutPct < 100 && (
            <p className="text-xs text-yellow-400/80">
              Canary — orchestrator will randomly select {rolloutPct}% of chosen robots.
            </p>
          )}
        </div>

        {error && <p className="text-xs text-red-400">{error}</p>}
        <div className="flex gap-3 justify-end">
          <button onClick={onClose} className="px-4 py-2 rounded text-sm border border-border hover:bg-accent">Cancel</button>
          <button
            onClick={deploy}
            disabled={selected.size === 0 || deploying}
            className="px-4 py-2 rounded bg-primary text-primary-foreground text-sm disabled:opacity-50"
          >
            {deploying
              ? 'Deploying…'
              : rolloutPct < 100
              ? `Deploy to ~${effectiveCount} of ${selected.size} robot${selected.size !== 1 ? 's' : ''}`
              : `Deploy to ${selected.size} robot${selected.size !== 1 ? 's' : ''}`}
          </button>
        </div>
      </div>
    </div>
  )
}

// ── Skill detail drawer ───────────────────────────────────────────────────────

const DEPLOY_STATUS_COLOR: Record<string, string> = {
  pending: 'text-yellow-400',
  active: 'text-blue-400',
  completed: 'text-green-400',
  failed: 'text-red-400',
}

function SkillDrawer({ skillId, onClose, onDeploy }: {
  skillId: string
  onClose: () => void
  onDeploy: (skill: Skill) => void
}) {
  const { data, isLoading } = useQuery({
    queryKey: ['skill', skillId],
    queryFn: () => api.skills.get(skillId),
    refetchInterval: 5000,
  })

  const skill = data?.skill
  const deployments: Deployment[] = data?.deployments ?? []

  return (
    <div
      className="fixed inset-0 bg-black/40 flex justify-end z-40"
      onClick={onClose}
    >
      <div
        className="h-full w-full max-w-xl bg-card border-l border-border flex flex-col shadow-2xl"
        onClick={e => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-6 py-4 border-b border-border">
          <div className="flex items-center gap-3">
            <Cpu className="h-5 w-5 text-blue-400" />
            <div>
              <div className="font-semibold">{skill?.name ?? '…'}</div>
              {skill && <div className="text-xs text-muted-foreground">v{skill.version}</div>}
            </div>
          </div>
          <button onClick={onClose} className="rounded-md p-1 hover:bg-accent">
            <X className="h-4 w-4" />
          </button>
        </div>

        {isLoading && (
          <div className="flex-1 flex items-center justify-center text-muted-foreground">Loading…</div>
        )}

        {skill && (
          <div className="flex-1 overflow-y-auto p-6 space-y-6">
            {/* Meta */}
            <section>
              <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-3">Info</h4>
              <dl className="grid grid-cols-2 gap-y-2 text-xs">
                <dt className="text-muted-foreground">Author</dt>
                <dd>{skill.author || '—'}</dd>
                <dt className="text-muted-foreground">Description</dt>
                <dd>{skill.description || '—'}</dd>
                <dt className="text-muted-foreground">Size</dt>
                <dd>{(skill.size_bytes / 1024).toFixed(1)} KB</dd>
                <dt className="text-muted-foreground">Uploaded</dt>
                <dd>{new Date(skill.created_at).toLocaleString()}</dd>
                <dt className="text-muted-foreground">Skill ID</dt>
                <dd className="font-mono truncate">{skill.id}</dd>
              </dl>
            </section>

            {/* Manifest viewer */}
            {skill.manifest && (
              <section>
                <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-3">Manifest</h4>
                <pre className="bg-secondary rounded-lg p-4 text-xs font-mono overflow-x-auto whitespace-pre-wrap break-all text-green-300">
                  {skill.manifest}
                </pre>
              </section>
            )}

            {/* Deploy button */}
            <button
              onClick={() => onDeploy(skill)}
              className="w-full flex items-center justify-center gap-2 rounded bg-blue-800 text-blue-100 hover:bg-blue-700 px-4 py-2 text-sm font-medium"
            >
              Deploy <ChevronRight className="h-4 w-4" />
            </button>

            {/* Deployment log */}
            <section>
              <h4 className="text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-3">
                Deployment Log ({deployments.length})
              </h4>
              {deployments.length === 0 ? (
                <p className="text-xs text-muted-foreground">Not deployed to any robot yet.</p>
              ) : (
                <div className="flex flex-col gap-2">
                  {deployments.map(d => (
                    <div key={d.id} className="flex items-center gap-3 rounded-lg border border-border bg-secondary/50 px-3 py-2 text-xs">
                      <Bot className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
                      <span className="font-mono truncate flex-1">{d.robot_id.slice(0, 16)}…</span>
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

// ── Skills view ───────────────────────────────────────────────────────────────

export function Skills() {
  const qc = useQueryClient()
  const { data: skills = [] } = useQuery({ queryKey: ['skills'], queryFn: api.skills.list })
  const { data: robots = [] } = useQuery({ queryKey: ['robots'], queryFn: api.robots.list })
  const [deployTarget, setDeployTarget] = useState<Skill | null>(null)
  const [drawerSkillId, setDrawerSkillId] = useState<string | null>(null)

  function handleUploadSuccess() {
    qc.invalidateQueries({ queryKey: ['skills'] })
  }

  function handleDeploySuccess() {
    qc.invalidateQueries({ queryKey: ['skills'] })
    qc.invalidateQueries({ queryKey: ['robots'] })
  }

  return (
    <div className="flex flex-col gap-6 p-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold">Skill Registry</h1>
        <span className="text-sm text-muted-foreground">{skills.length} skill{skills.length !== 1 ? 's' : ''}</span>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <div className="lg:col-span-2 flex flex-col gap-3">
          {skills.length === 0 && (
            <div className="text-center py-16 text-muted-foreground">
              <Cpu className="mx-auto h-12 w-12 mb-3 opacity-30" />
              <p>No skills uploaded. Upload an ONNX model to get started.</p>
            </div>
          )}
          {skills.map(skill => (
            <div
              key={skill.id}
              className="rounded-lg border border-border bg-card p-4 flex items-center gap-4 hover:bg-accent/20 transition-colors cursor-pointer"
              onClick={() => setDrawerSkillId(skill.id)}
            >
              <Cpu className="h-8 w-8 text-blue-400 shrink-0" />
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-2">
                  <span className="font-medium">{skill.name}</span>
                  <span className="text-xs px-1.5 py-0.5 rounded bg-secondary text-muted-foreground">v{skill.version}</span>
                </div>
                <div className="text-xs text-muted-foreground mt-0.5 truncate">{skill.description || 'No description'}</div>
                <div className="text-xs text-muted-foreground">{(skill.size_bytes / 1024).toFixed(1)} KB · {skill.author || 'Unknown'}</div>
              </div>
              <button
                onClick={e => { e.stopPropagation(); setDeployTarget(skill) }}
                className={cn(
                  'flex items-center gap-1 rounded px-3 py-1.5 text-xs font-medium shrink-0',
                  'bg-blue-900 text-blue-200 hover:bg-blue-800'
                )}
              >
                Deploy <ChevronRight className="h-3 w-3" />
              </button>
            </div>
          ))}
        </div>

        <UploadSkillForm onSuccess={handleUploadSuccess} />
      </div>

      {deployTarget && (
        <DeployDialog
          skill={deployTarget}
          robots={robots}
          onClose={() => setDeployTarget(null)}
          onSuccess={handleDeploySuccess}
        />
      )}

      {drawerSkillId && (
        <SkillDrawer
          skillId={drawerSkillId}
          onClose={() => setDrawerSkillId(null)}
          onDeploy={skill => { setDrawerSkillId(null); setDeployTarget(skill) }}
        />
      )}
    </div>
  )
}
