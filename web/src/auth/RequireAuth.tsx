import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'
import { homeFor, useMe } from './useMe'

// RequireAuth decides which screen to show. It is a convenience for the user,
// not the protection: every API call is checked again on the server.
export function RequireAuth({ role, children }: { role: 'customer' | 'admin'; children: ReactNode }) {
  const { data: user, isPending, isError } = useMe()
  const location = useLocation()

  if (isPending) return <p role="status" className="p-8 text-center text-slate-600">Loading…</p>
  if (isError) return <p role="alert" className="p-8 text-center text-red-700">Couldn't reach PaySplit. Refresh to try again.</p>
  if (!user) {
    const login = role === 'admin' ? '/admin/login' : '/login'
    return <Navigate to={`${login}?next=${encodeURIComponent(location.pathname)}`} replace />
  }
  if (user.role !== role) return <Navigate to={homeFor(user)} replace />
  return children
}
