import { useEffect, useState } from 'react'
import { useParams } from 'react-router'
import { runState, usePayInRun } from '../../api/admin'
import { ApiError } from '../../api/client'
import { formatPaidAt } from '../../api/money'
import { card, PageHeader } from '../../components/AppShell'
import { AdminShell, Badge } from '../../components/AdminShell'

const transferText: Record<string, string> = { pending: 'sending', success: 'sent', failed: 'failed, returned', reversed: 'reversed, returned' }

// AdminPayIn (FR-32) follows one test salary: the provider's confirmation,
// then the automatic split, rule by rule. It polls while the run settles
// and never shows a step as done before the server says so.
export default function AdminPayIn() {
  const { id = '' } = useParams()
  const [startedAt] = useState(() => Date.now())
  const { data: r, isPending, error } = usePayInRun(id, startedAt)
  // Polling stops after 30 s; then say so instead of waiting silently.
  const [gaveUp, setGaveUp] = useState(false)
  useEffect(() => {
    const t = setTimeout(() => setGaveUp(true), 30_000)
    return () => clearTimeout(t)
  }, [])
  const notFound = error instanceof ApiError && error.status === 404
  const settling = r && r.outcome === 'credited' && !r.split

  return (
    <AdminShell>
      {!r && <PageHeader title="Pay-in" crumbs={[{ to: '/admin', label: 'Dashboard' }, { label: 'Pay-in' }]} />}
      {isPending && <p role="status" className="text-sm text-label">Loading…</p>}
      {notFound && <p className="text-sm text-label">No pay-in has that ID.</p>}
      {error && !notFound && <p role="alert" className="text-sm text-loss">Couldn't load this pay-in. Refresh to try again.</p>}
      {r && (
        <>
          <div>
            <PageHeader title={`Pay-in to ${r.customer}`} crumbs={[{ to: '/admin', label: 'Dashboard' }, { to: `/admin/users/${encodeURIComponent(r.userId)}`, label: r.customer }, { label: 'Pay-in' }]} />
            <p className="mt-2 text-sm text-label">
              ₦{r.amount} · {formatPaidAt(r.createdAt)} · by {r.admin} · <span className="break-all">{r.reference}</span>
            </p>
          </div>
          <section aria-label="Progress" className={card}>
            <p><Badge tone={runState(r).tone}>{runState(r).text}</Badge></p>
            {r.outcome === 'credited' && !r.salaryConfirmed && <p role="status" className="mt-2 text-sm text-label">Waiting for the provider to confirm the salary…</p>}
            {r.salaryConfirmed && !r.split && <p role="status" className="mt-2 text-sm text-label">Waiting for the split to run…</p>}
            {settling && gaveUp && (
              <p className="mt-2 text-sm text-label">Still waiting. Refresh to check again.</p>
            )}
            {r.split && (
              <ul aria-label="Totals" className="mt-4 grid grid-cols-3 gap-2 text-sm">
                <li><span className="block text-label">Salary</span><span className="font-medium tabular-nums">₦{r.split.base}</span></li>
                <li><span className="block text-label">Allocated</span><span className="font-medium tabular-nums">₦{r.split.allocated}</span></li>
                <li><span className="block text-label">Left in salary</span><span className="font-medium tabular-nums">₦{r.split.remaining}</span></li>
              </ul>
            )}
          </section>
          {r.split && (
            <section aria-label="Rules" className={card}>
              {r.split.lines.length === 0 ? <p className="text-sm text-label">No active rules: the salary stayed in the salary account.</p> : (
                <div className="overflow-x-auto">
                  <table aria-label="Split by rule" className="w-full text-left text-sm">
                    <thead className="text-label">
                      <tr>
                        <th scope="col" className="py-2 pr-4 font-medium">Priority</th>
                        <th scope="col" className="py-2 pr-4 font-medium">Destination</th>
                        <th scope="col" className="py-2 pr-4 text-right font-medium">Requested</th>
                        <th scope="col" className="py-2 pr-4 text-right font-medium">Moved</th>
                        <th scope="col" className="py-2 font-medium">Status</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-line">
                      {r.split.lines.map((l, i) => (
                        <tr key={i}>
                          <td className="py-2 pr-4">#{l.priority}</td>
                          <td className="py-2 pr-4">{l.destination}</td>
                          <td className="py-2 pr-4 text-right tabular-nums">₦{l.requested}</td>
                          <td className="py-2 pr-4 text-right tabular-nums">₦{l.allocated}</td>
                          <td className="py-2">
                            {l.outcome === 'allocated' ? `Allocated${l.transferStatus ? `, ${transferText[l.transferStatus] ?? l.transferStatus}` : ''}` : l.reason}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          )}
        </>
      )}
    </AdminShell>
  )
}
