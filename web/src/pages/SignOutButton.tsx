import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router'
import { logout } from '../api/auth'
import { forgetPush } from '../api/push'

export function SignOutButton({ to }: { to: string }) {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const signOut = async () => {
    await forgetPush({ server: true }) // while the session can still say whose endpoint it is
    await logout().catch(() => undefined) // even if the call fails, forget the user locally
    queryClient.setQueryData(['me'], null)
    navigate(to, { replace: true })
  }
  return (
    <button type="button" onClick={signOut}
      className="rounded-md border border-slate-300 px-3 py-1.5 text-sm font-medium text-slate-800 hover:bg-slate-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600">
      Sign out
    </button>
  )
}
