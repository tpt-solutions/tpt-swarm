import { NavLink, Outlet } from 'react-router-dom'
import { Bot, Cpu, FlaskConical, Network } from 'lucide-react'
import { cn } from '@/lib/utils'

const nav = [
  { to: '/fleet', icon: Bot, label: 'Fleet' },
  { to: '/skills', icon: Cpu, label: 'Skills' },
  { to: '/simulation', icon: FlaskConical, label: 'Simulation' },
  { to: '/federated', icon: Network, label: 'Federated' },
]

export function Layout() {
  return (
    <div className="flex h-screen overflow-hidden">
      {/* Sidebar */}
      <aside className="w-56 shrink-0 border-r border-border bg-card flex flex-col">
        <div className="px-5 py-4 border-b border-border">
          <span className="font-bold text-sm tracking-wide">TPT SwarmOS</span>
        </div>
        <nav className="flex flex-col gap-1 p-3 flex-1">
          {nav.map(({ to, icon: Icon, label }) => (
            <NavLink
              key={to}
              to={to}
              className={({ isActive }) =>
                cn(
                  'flex items-center gap-3 rounded-md px-3 py-2 text-sm transition-colors',
                  isActive
                    ? 'bg-accent text-accent-foreground font-medium'
                    : 'text-muted-foreground hover:bg-accent hover:text-accent-foreground'
                )
              }
            >
              <Icon className="h-4 w-4" />
              {label}
            </NavLink>
          ))}
        </nav>
        <div className="px-5 py-3 border-t border-border text-xs text-muted-foreground">
          v0.1.0-alpha
        </div>
      </aside>

      {/* Main content */}
      <main className="flex-1 overflow-y-auto">
        <Outlet />
      </main>
    </div>
  )
}
