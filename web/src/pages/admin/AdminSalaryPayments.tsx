import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { splitStatusLabel, useSalaryPayments, type SalaryFilters, type SplitStatus } from '../../api/admin'
import { formatPaidAt } from '../../api/money'
import { card, PageHeader, quietButton } from '../../components/AppShell'
import { AdminShell, Badge, Pager } from '../../components/AdminShell'
import { Field, SelectField } from '../../components/ui'

// AdminSalaryPayments (FR-31): every salary payment on the platform, with
// what its automatic split did. Test pay-ins are marked so demo money is
// never mistaken for real salary.
export default function AdminSalaryPayments() {
  const [filters, setFilters] = useState<SalaryFilters>({})
  const [page, setPage] = useState(1)
  const { data, isPending, isError } = useSalaryPayments({ ...filters, page })
  return (
    <AdminShell>
      <PageHeader title="Salary payments" crumbs={[{ to: '/admin', label: 'Dashboard' }, { label: 'Salary payments' }]} />
      <Filters onApply={(f) => { setFilters(f); setPage(1) }} />
      <section aria-label="Results" className={card}>
        {isPending && <p role="status" className="text-sm text-label">Loading…</p>}
        {isError && <p role="alert" className="text-sm text-loss">Couldn't load salary payments. Check the filters and try again.</p>}
        {data && data.items.length === 0 && <p className="text-sm text-label">No salary payments match.</p>}
        {data && data.items.length > 0 && (
          <div className="overflow-x-auto">
            <table aria-label="Salary payments" className="w-full text-left text-sm">
              <thead className="text-label">
                <tr>
                  <th scope="col" className="py-2 pr-4 font-medium">Paid</th>
                  <th scope="col" className="py-2 pr-4 font-medium">Customer</th>
                  <th scope="col" className="py-2 pr-4 text-right font-medium">Amount</th>
                  <th scope="col" className="py-2 pr-4 font-medium">Split</th>
                  <th scope="col" className="py-2 font-medium">Reference</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {data.items.map((p) => (
                  <tr key={p.id}>
                    <td className="py-2 pr-4 whitespace-nowrap">{formatPaidAt(p.paidAt)}</td>
                    <td className="py-2 pr-4">
                      <Link to={`/admin/users/${encodeURIComponent(p.userId)}`} className="text-ink underline-offset-2 hover:underline">{p.customer}</Link>
                      <span className="block text-muted">{p.email}</span>
                    </td>
                    <td className="py-2 pr-4 text-right tabular-nums">₦{p.amount}</td>
                    <td className="py-2 pr-4">{splitStatusLabel[p.splitStatus]}</td>
                    <td className="py-2 break-all">{p.test && <><Badge tone="amber">Test</Badge>{' '}</>}{p.providerReference}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {data && data.pages > 1 && <Pager page={page} pages={data.pages} onPage={setPage} summary={`${data.total} salary payments`} />}
      </section>
    </AdminShell>
  )
}

function Filters({ onApply }: { onApply: (f: SalaryFilters) => void }) {
  const [q, setQ] = useState('')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [splitStatus, setSplitStatus] = useState('')
  const apply = (e: FormEvent) => {
    e.preventDefault()
    onApply({ q: q.trim(), from, to, splitStatus })
  }
  return (
    <form role="search" aria-label="Filter salary payments" noValidate onSubmit={apply} className={card}>
      <div className="grid gap-x-4 sm:grid-cols-4">
        <Field label="Customer name or email" name="salaryQuery" value={q} onChange={(e) => setQ(e.target.value)} />
        <Field label="From" name="salaryFrom" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
        <Field label="To" name="salaryTo" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
        <SelectField label="Split" name="salarySplit" value={splitStatus} onChange={(e) => setSplitStatus(e.target.value)}>
          <option value="">Any</option>
          {(Object.keys(splitStatusLabel) as SplitStatus[]).map((s) => <option key={s} value={s}>{splitStatusLabel[s]}</option>)}
        </SelectField>
      </div>
      <button type="submit" className={quietButton}>Apply filters</button>
    </form>
  )
}
