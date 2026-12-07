import { useMe } from '../../auth/useMe'
import { SignOutButton } from '../SignOutButton'

export default function AdminHome() {
  const { data: user } = useMe()
  if (!user) return null
  return (
    <main className="min-h-screen bg-slate-100">
      <header className="flex items-center justify-between bg-slate-900 px-4 py-3 text-white sm:px-8">
        <p className="text-lg font-bold">PaySplit Admin</p>
        <SignOutButton to="/admin/login" />
      </header>
      <div className="mx-auto max-w-5xl px-4 py-8 sm:px-8">
        <h1 className="text-2xl font-semibold text-slate-900">Admin dashboard</h1>
        <p className="mt-2 text-slate-600">Signed in as {user.email}. User management and salary pay-ins arrive in a later milestone.</p>
      </div>
    </main>
  )
}
