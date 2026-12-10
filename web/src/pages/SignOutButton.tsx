import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router'
import { logout } from '../api/auth'
import { forgetPush } from '../api/push'

export function SignOutButton({ to, className, label = 'Sign out' }: { to: string; className?: string; label?: string }) {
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
      className={className ?? "rounded-xl border border-line bg-white px-3 py-2 text-sm font-medium text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500"}>
      {label}
    </button>
  )
}
