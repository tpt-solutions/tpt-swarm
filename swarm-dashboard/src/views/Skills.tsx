import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Upload, ChevronRight, Cpu } from 'lucide-react'
import { useState, useRef } from 'react'
import { api, type Skill, type Robot } from '@/lib/api'
import { cn } from '@/lib/utils'

function UploadSkillForm({ onSuccess }: { onSuccess: () => void }) {
  const [uploading, setUploading] = useState(false)
  const [error, setError] = useState('')
  const formRef = useRef<HTMLFormElement>(null)

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setError('')
    setUploading(true)
    try {
      const form = new FormData(e.currentTarget)
      await api.skills.upload(form)
      formRef.current?.reset()
      onSuccess()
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
        <label className="text-xs text-muted-foreground">ONNX Model (.onnx)</label>
        <input name="onnx_model" type="file" accept=".onnx" required className="text-sm text-muted-foreground file:mr-3 file:rounded file:border-0 file:bg-secondary file:px-3 file:py-1 file:text-xs" />
      </div>
      <div className="flex flex-col gap-1">
        <label className="text-xs text-muted-foreground">Manifest (.yaml)</label>
        <input name="manifest" type="file" accept=".yaml,.yml" required className="text-sm text-muted-foreground file:mr-3 file:rounded file:border-0 file:bg-secondary file:px-3 file:py-1 file:text-xs" />
      </div>
      {error && <p className="text-xs text-red-400">{error}</p>}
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

function DeployDialog({ skill, robots, onClose }: { skill: Skill; robots: Robot[]; onClose: () => void }) {
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [deploying, setDeploying] = useState(false)

  async function deploy() {
    setDeploying(true)
    try {
      await api.skills.deploy(skill.id, Array.from(selected))
      onClose()
    } finally {
      setDeploying(false)
    }
  }

  return (
    <div className="fixed inset-0 bg-black/60 flex items-center justify-center z-50" onClick={onClose}>
      <div className="rounded-lg border border-border bg-card p-6 w-96 flex flex-col gap-4" onClick={e => e.stopPropagation()}>
        <h3 className="font-semibold">Deploy <span className="text-blue-400">{skill.name} v{skill.version}</span></h3>
        <div className="flex flex-col gap-2 max-h-64 overflow-y-auto">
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
        <div className="flex gap-3 justify-end">
          <button onClick={onClose} className="px-4 py-2 rounded text-sm border border-border hover:bg-accent">Cancel</button>
          <button
            onClick={deploy}
            disabled={selected.size === 0 || deploying}
            className="px-4 py-2 rounded bg-primary text-primary-foreground text-sm disabled:opacity-50"
          >
            {deploying ? 'Deploying…' : `Deploy to ${selected.size} robot${selected.size !== 1 ? 's' : ''}`}
          </button>
        </div>
      </div>
    </div>
  )
}

export function Skills() {
  const qc = useQueryClient()
  const { data: skills = [] } = useQuery({ queryKey: ['skills'], queryFn: api.skills.list })
  const { data: robots = [] } = useQuery({ queryKey: ['robots'], queryFn: api.robots.list })
  const [deployTarget, setDeployTarget] = useState<Skill | null>(null)

  return (
    <div className="flex flex-col gap-6 p-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold">Skill Registry</h1>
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
            <div key={skill.id} className="rounded-lg border border-border bg-card p-4 flex items-center gap-4">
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
                onClick={() => setDeployTarget(skill)}
                className={cn(
                  'flex items-center gap-1 rounded px-3 py-1.5 text-xs font-medium',
                  'bg-blue-900 text-blue-200 hover:bg-blue-800'
                )}
              >
                Deploy <ChevronRight className="h-3 w-3" />
              </button>
            </div>
          ))}
        </div>

        <UploadSkillForm onSuccess={() => qc.invalidateQueries({ queryKey: ['skills'] })} />
      </div>

      {deployTarget && (
        <DeployDialog
          skill={deployTarget}
          robots={robots}
          onClose={() => setDeployTarget(null)}
        />
      )}
    </div>
  )
}
