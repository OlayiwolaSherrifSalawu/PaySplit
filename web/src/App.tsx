import { useEffect, useState } from 'react'
import { BrowserRouter, Route, Routes } from 'react-router'
import { fetchHealth } from './api/health'

function Home() {
  const [apiStatus, setApiStatus] = useState<string>('checking…')

  useEffect(() => {
    let cancelled = false // ignore the result if the component unmounted meanwhile
    fetchHealth()
      .then((h) => !cancelled && setApiStatus(h.status))
      .catch(() => !cancelled && setApiStatus('unreachable'))
    return () => {
      cancelled = true
    }
  }, [])

  return (
    <main className="min-h-screen grid place-items-center bg-slate-50">
      <div className="text-center">
        <h1 className="text-4xl font-bold text-slate-900">PaySplit</h1>
        <p className="mt-2 text-slate-600" role="status">
          API: {apiStatus}
        </p>
      </div>
    </main>
  )
}

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        {/* Unknown paths also render Home for now; real pages arrive in later milestones. */}
        <Route path="*" element={<Home />} />
      </Routes>
    </BrowserRouter>
  )
}
