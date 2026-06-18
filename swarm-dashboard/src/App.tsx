import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Layout } from '@/components/Layout'
import { Fleet } from '@/views/Fleet'
import { Skills } from '@/views/Skills'
import { Simulation } from '@/views/Simulation'
import { FederatedLearning } from '@/views/Federated'

const qc = new QueryClient({ defaultOptions: { queries: { staleTime: 2000 } } })

export default function App() {
  return (
    <QueryClientProvider client={qc}>
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<Layout />}>
            <Route index element={<Navigate to="/fleet" replace />} />
            <Route path="fleet" element={<Fleet />} />
            <Route path="skills" element={<Skills />} />
            <Route path="simulation" element={<Simulation />} />
            <Route path="federated" element={<FederatedLearning />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </QueryClientProvider>
  )
}
