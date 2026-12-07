import { useMe } from '../auth/useMe'
import { SignOutButton } from './SignOutButton'

export default function Dashboard() {
  const { data: user } = useMe()
  if (!user) return null
  return (
    <main className="min-h-screen bg-slate-50">
      <header className="flex items-center justify-between border-b border-slate-200 bg-white px-4 py-3 sm:px-8">
        <p className="text-lg font-bold text-emerald-700">PaySplit</p>
        <SignOutButton to="/login" />
      </header>
      <div className="mx-auto max-w-3xl px-4 py-8 sm:px-8">
        <h1 className="text-2xl font-semibold text-slate-900">Welcome, {user.firstName}</h1>
        {/* FR-02: the dashboard shows which onboarding steps remain. */}
        <section aria-labelledby="setup" className="mt-6 rounded-xl bg-white p-6 shadow-sm ring-1 ring-slate-200">
          <h2 id="setup" className="text-lg font-semibold text-slate-900">Finish setting up your account</h2>
          <p className="mt-1 text-sm text-slate-600">
            Salary splitting unlocks once your identity is verified.
          </p>
          <ol className="mt-4 space-y-3">
            <li className="flex items-center justify-between rounded-md bg-emerald-50 px-3 py-2 text-sm">
              <span>Verify your email</span><span className="font-medium text-emerald-800">Done</span>
            </li>
            <li className="flex items-center justify-between rounded-md bg-slate-50 px-3 py-2 text-sm">
              <span>Add your country and phone number</span><span className="text-slate-500">Coming next</span>
            </li>
            <li className="flex items-center justify-between rounded-md bg-slate-50 px-3 py-2 text-sm">
              <span>Verify your identity (BVN or NIN)</span><span className="text-slate-500">Coming next</span>
            </li>
          </ol>
        </section>
      </div>
    </main>
  )
}
