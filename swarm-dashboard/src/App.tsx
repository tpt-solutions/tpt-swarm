import { Component, type ReactNode } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Layout } from '@/components/Layout'
import { Fleet } from '@/views/Fleet'
import { Skills } from '@/views/Skills'
import { Simulation } from '@/views/Simulation'
import { FederatedLearning } from '@/views/Federated'
import { FleetMap } from '@/views/Map'
import { Missions } from '@/views/Missions'

class ErrorBoundary extends Component<{ children: ReactNode }, { error: Error | null }> {
  constructor(props: { children: ReactNode }) {
    super(props)
    this.state = { error: null }
  }
  static getDerivedStateFromError(error: Error) { return { error } }
  render() {
    if (this.state.error) {
      return (
        <div className="flex h-screen items-center justify-center bg-background text-foreground">
          <div className="text-center space-y-4 max-w-md px-6">
            <div className="text-4xl">⚠️</div>
            <h1 className="text-xl font-bold">Something went wrong</h1>
            <p className="text-sm text-muted-foreground font-mono">{this.state.error.message}</p>
            <button
              onClick={() => this.setState({ error: null })}
              className="mt-4 px-4 py-2 rounded bg-accent text-accent-foreground text-sm hover:opacity-90"
            >
              Try again
            </button>
          </div>
        </div>
      )
    }
    return this.props.children
  }
}

const qc = new QueryClient({ defaultOptions: { queries: { staleTime: 2000 } } })

export default function App() {
  return (
    <ErrorBoundary>
      <QueryClientProvider client={qc}>
        <BrowserRouter>
          <Routes>
            <Route path="/" element={<Layout />}>
              <Route index element={<Navigate to="/fleet" replace />} />
              <Route path="fleet" element={<Fleet />} />
              <Route path="skills" element={<Skills />} />
              <Route path="simulation" element={<Simulation />} />
              <Route path="federated" element={<FederatedLearning />} />
              <Route path="map" element={<FleetMap />} />
              <Route path="missions" element={<Missions />} />
            </Route>
          </Routes>
        </BrowserRouter>
      </QueryClientProvider>
    </ErrorBoundary>
  )
}
