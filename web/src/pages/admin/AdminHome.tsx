import { Link } from 'react-router'
import { runState, usePayInRuns, useStats } from '../../api/admin'
import { wholeNaira } from '../../api/money'
import { tableDate } from '../../api/transactions'
import { PageHeader, panel, Pill } from '../../components/AppShell'
import { AdminShell, StatCard } from '../../components/AdminShell'

const tone = { green: 'gain', amber: 'wait', red: 'loss', slate: 'neutral' } as const

// AdminHome (FR-30) is the Overview tab. The Figma has no Overview frame,
// so it uses the admin frames' parts: figure cards, then the latest test
// pay-ins as a table, with the way to every salary payment.
export default function AdminHome() {
  return (
    <AdminShell>
      <PageHeader title="Overview" actions={
        <Link to="/admin/salary-payments"
          className="inline-flex h-11 items-center gap-2 rounded-xl border border-line bg-white px-4 text-sm font-medium text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
          All salary payments
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round"><path d="M5 12h14M13 6l6 6-6 6" /></svg>
        </Link>
      } />
      <Figures />
      <RecentRuns />
    </AdminShell>
  )
}

function Figures() {
  const { data: s, isError } = useStats()
  if (isError) return <p role="alert" className="text-sm text-loss">Couldn't load the figures. Refresh to try again.</p>
  const rate = s && s.totalUsers > 0 ? Math.round((s.verifiedUsers / s.totalUsers) * 100) : 0
  return (
    <ul aria-label="Platform figures" className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard title="Total Users" value={s?.totalUsers ?? '…'} note="Enrolled employees" />
      <StatCard title="Verified Users" value={s?.verifiedUsers ?? '…'} note={`${rate}% verification rate`} />
      <StatCard title="Pending Verification" value={s?.pendingUsers ?? '…'} note="Started verification, not finished" />
      <StatCard title="Salary Paid In" value={s ? `₦${wholeNaira(s.salaryPaid)}` : '…'}
        note={s && s.testSalaryPaidKobo > 0 ? `of which ₦${wholeNaira(s.testSalaryPaid)} test pay-ins` : 'All salary payments'} />
    </ul>
  )
}

function RecentRuns() {
  const { data: runs, isPending, isError } = usePayInRuns()
  return (
    <div className={panel}>
      <section aria-labelledby="recent-runs" className="rounded-3xl border border-line bg-tray p-2">
        <div className="flex flex-wrap items-center justify-between gap-3 px-3 py-2 sm:px-4">
          <h2 id="recent-runs" className="text-lg text-ink sm:text-xl">Recent Pay-ins</h2>
          <p className="text-sm text-label">
            To pay a salary, use <Link to="/admin/users" className="font-medium text-cta hover:underline">Manage Users</Link>.
          </p>
        </div>
        <div className="overflow-x-auto rounded-[20px] border border-line bg-white">
          <table className="w-full min-w-[760px] text-left text-sm">
            <caption className="sr-only">Recent Pay-ins</caption>
            <thead>
              <tr className="border-b border-line text-[13px] text-label">
                <th scope="col" className="py-3 pl-5 font-normal">Employee</th>
                <th scope="col" className="px-4 py-3 font-normal">Amount</th>
                <th scope="col" className="px-4 py-3 font-normal">Date</th>
                <th scope="col" className="px-4 py-3 font-normal">Sent by</th>
                <th scope="col" className="px-4 py-3 font-normal">Status</th>
                <th scope="col" className="w-12 py-3"><span className="sr-only">Open</span></th>
              </tr>
            </thead>
            <tbody>
              {runs?.map((r) => {
                const state = runState(r)
                return (
                  <tr key={r.id} className="border-b border-line last:border-b-0">
                    <td className="py-3 pl-5">
                      <Link to={`/admin/pay-ins/${encodeURIComponent(r.id)}`} className="text-ink hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
                        {r.customer}
                      </Link>
                    </td>
                    <td className="whitespace-nowrap px-4 py-3 font-medium tabular-nums text-ink">₦{wholeNaira(r.amount)}</td>
                    <td className="whitespace-nowrap px-4 py-3 text-ink">{tableDate(r.createdAt)}</td>
                    <td className="px-4 py-3 text-label">{r.admin}</td>
                    <td className="px-4 py-3"><Pill tone={tone[state.tone]}>{state.text}</Pill></td>
                    <td className="py-3 pr-4 text-right">
                      <svg aria-hidden="true" viewBox="0 0 24 24" className="ml-auto size-5 text-ink" fill="none" stroke="currentColor" strokeWidth="1.5"><path d="m9 6 6 6-6 6" strokeLinecap="round" strokeLinejoin="round" /></svg>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
          {isPending && <p role="status" className="p-4 text-sm text-label">Loading…</p>}
          {isError && <p role="alert" className="p-4 text-sm text-loss">Couldn't load pay-ins. Refresh to try again.</p>}
          {runs?.length === 0 && <p className="p-4 text-sm text-label">No pay-ins yet. They appear here once you pay a salary.</p>}
        </div>
      </section>
    </div>
  )
}
