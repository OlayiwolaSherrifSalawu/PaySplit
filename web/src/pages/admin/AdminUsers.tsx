import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { kycLabel, kycTone, useAdminUsers } from '../../api/admin'
import { card, quietButton } from '../../components/AppShell'
import { AdminShell, Badge, Pager } from '../../components/AdminShell'
import { Field } from '../../components/ui'

// AdminUsers (FR-30): every customer, newest first, with their KYC status
// and whether a test salary can be sent to them.
export default function AdminUsers() {
  const [text, setText] = useState('')
  const [q, setQ] = useState('')
  const [page, setPage] = useState(1)
  const { data, isPending, isError } = useAdminUsers(q, page)

  const search = (e: FormEvent) => {
    e.preventDefault()
    setQ(text.trim())
    setPage(1)
  }

  return (
    <AdminShell>
      <h1 className="text-2xl font-semibold text-slate-900">Users</h1>
      <form role="search" aria-label="Search customers" noValidate onSubmit={search} className="flex flex-wrap items-end gap-2">
        <div className="min-w-64 flex-1">
          <Field label="Search by name or email" name="userSearch" value={text} onChange={(e) => setText(e.target.value)} />
        </div>
        <button type="submit" className={`mb-4 ${quietButton}`}>Search</button>
      </form>
      <section aria-label="Results" className={card}>
        {isPending && <p role="status" className="text-sm text-slate-600">Loading…</p>}
        {isError && <p role="alert" className="text-sm text-red-700">Couldn't load customers. Refresh to try again.</p>}
        {data && data.items.length === 0 && <p className="text-sm text-slate-600">{q ? 'No customers match.' : 'No customers yet.'}</p>}
        <ul aria-label="Customers" className="divide-y divide-slate-100">
          {data?.items.map((u) => (
            <li key={u.id} className="flex flex-wrap items-center justify-between gap-2 py-3">
              <div>
                <Link to={`/admin/users/${encodeURIComponent(u.id)}`} className="font-medium text-slate-900 underline-offset-2 hover:underline">{u.name}</Link>
                <p className="text-sm text-slate-600">{u.email}</p>
              </div>
              <div className="text-right text-sm">
                <Badge tone={kycTone(u.kycStatus)}>{kycLabel[u.kycStatus] ?? u.kycStatus}</Badge>
                {u.closed && <> <Badge tone="red">Closed</Badge></>}
                <p className={`mt-1 ${u.eligible ? 'text-emerald-800' : 'text-slate-600'}`}>
                  {u.eligible ? 'Eligible for pay-in' : `Not eligible: ${u.ineligibleReason}`}
                </p>
              </div>
            </li>
          ))}
        </ul>
        {data && data.pages > 1 && <Pager page={page} pages={data.pages} onPage={setPage} />}
      </section>
    </AdminShell>
  )
}
