import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { runState, usePayInRuns, useStats } from '../../api/admin'
import { formatPaidAt } from '../../api/money'
import { card } from '../../components/AppShell'
import { AdminShell, Badge } from '../../components/AdminShell'

// AdminHome (FR-30): platform figures and the latest pay-in runs. Pay-ins
// start from a customer's page, where eligibility is shown.
export default function AdminHome() {
  return (
    <AdminShell>
      <h1 className="text-2xl font-semibold text-slate-900">Overview</h1>
      <StatsCards />
      <RecentRuns />
    </AdminShell>
  )
}

function StatsCards() {
  const { data: s, isPending, isError } = useStats()
  if (isPending) return <p role="status" className="text-sm text-slate-600">Loading…</p>
  if (isError) return <p role="alert" className="text-sm text-red-700">Couldn't load the figures. Refresh to try again.</p>
  return (
    <ul aria-label="Platform figures" className="grid gap-4 sm:grid-cols-4">
      <Stat label="Customers">{s.totalUsers}</Stat>
      <Stat label="Verified">{s.verifiedUsers}</Stat>
      <Stat label="Not verified">{s.unverifiedUsers}</Stat>
      <Stat label="Salary paid in" note={s.testSalaryPaidKobo > 0 ? `of which ₦${s.testSalaryPaid} test pay-ins` : undefined}>
        ₦{s.salaryPaid}
      </Stat>
    </ul>
  )
}

function Stat({ label, note, children }: { label: string; note?: string; children: ReactNode }) {
  return (
    <li className={card}>
      <p className="text-sm text-slate-600">{label}</p>
      <p className="mt-1 text-2xl font-semibold tabular-nums text-slate-900">{children}</p>
      {note && <p className="mt-1 text-xs text-slate-500">{note}</p>}
    </li>
  )
}

function RecentRuns() {
  const { data: runs, isPending, isError } = usePayInRuns()
  return (
    <section aria-labelledby="recent-runs" className={card}>
      <h2 id="recent-runs" className="text-lg font-semibold text-slate-900">Recent pay-ins</h2>
      <p className="mt-1 text-sm text-slate-600">
        To send a test salary, open a <Link to="/admin/users" className="text-slate-900 underline">customer</Link> who is eligible.
      </p>
      {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load pay-ins. Refresh to try again.</p>}
      {runs?.length === 0 && <p className="mt-2 text-sm text-slate-600">No pay-ins yet.</p>}
      <ul className="mt-2 divide-y divide-slate-100">
        {runs?.map((r) => (
          <li key={r.id}>
            <Link to={`/admin/pay-ins/${encodeURIComponent(r.id)}`}
              className="flex flex-wrap items-baseline justify-between gap-2 rounded-md px-2 py-3 hover:bg-slate-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-slate-600">
              <span>
                <span className="block font-medium text-slate-900">₦{r.amount} to {r.customer}</span>
                <span className="block text-sm text-slate-600">{formatPaidAt(r.createdAt)} · by {r.admin}</span>
              </span>
              <Badge tone={runState(r).tone}>{runState(r).text}</Badge>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}
