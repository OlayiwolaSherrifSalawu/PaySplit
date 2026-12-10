import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { countryName, kycLabel, useAdminUsers, useStats, type AdminUserRow, type KycFilter } from '../../api/admin'
import { ordinal, wholeNaira } from '../../api/money'
import { tableDate } from '../../api/transactions'
import { PageHeader, panel, Pill, Segmented } from '../../components/AppShell'
import { AdminShell, Pager, StatCard } from '../../components/AdminShell'
import { PayInModal } from './PayInForm'

// AdminUsers is the Figma "Manage Users" frame (FR-30/31): three figures,
// then "All Employees" with search, a Verified / Unverified switch, and
// one row per customer with what was paid in and a way to pay salary.
//
// The Figma's "Salary Amount" is an expected salary PaySplit never asks
// for, so the column shows the last salary actually received.
export default function AdminUsers() {
  const [text, setText] = useState('')
  const [q, setQ] = useState('')
  const [kyc, setKyc] = useState<KycFilter>('')
  const [page, setPage] = useState(1)
  const [paying, setPaying] = useState<AdminUserRow | null>(null)
  useEffect(() => {
    const t = setTimeout(() => { setQ(text.trim()); setPage(1) }, 300)
    return () => clearTimeout(t)
  }, [text])
  const show = (k: KycFilter) => { setKyc(k); setPage(1) }
  const { data, isPending, isError } = useAdminUsers(q, kyc, page)

  return (
    <AdminShell>
      <PageHeader title="Users" crumbs={[{ to: '/admin', label: 'Dashboard' }, { label: 'Manage Users' }]} />
      <Figures kyc={kyc} onShow={show} />
      <div className={panel}>
        <section aria-labelledby="all-employees" className="rounded-3xl border border-line bg-tray p-2">
          <div className="flex flex-wrap items-center justify-between gap-3 px-3 py-2 sm:px-4">
            <h2 id="all-employees" className="text-lg text-ink sm:text-xl">All Employees</h2>
            <div className="flex flex-wrap items-center gap-2">
              <label className="flex h-10 w-full items-center gap-2 rounded-xl border border-line bg-white px-3 text-sm focus-within:ring-2 focus-within:ring-brand-500 sm:w-[146px]">
                <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted" fill="none" stroke="currentColor" strokeWidth="1.5">
                  <circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" strokeLinecap="round" />
                </svg>
                <span className="sr-only">Search employees</span>
                <input type="search" value={text} onChange={(e) => setText(e.target.value)} placeholder="Search"
                  className="min-w-0 flex-1 bg-transparent text-ink placeholder:text-muted focus:outline-none" />
              </label>
              <Segmented label="Show" value={kyc} onChange={show}
                options={[{ value: '', label: 'All' }, { value: 'verified', label: 'Verified' }, { value: 'unverified', label: 'Unverified' }]} />
            </div>
          </div>
          <div className="overflow-x-auto rounded-[20px] border border-line bg-white">
            <table className="w-full min-w-[1100px] text-left text-sm">
              <caption className="sr-only">All Employees</caption>
              <thead>
                <tr className="border-b border-line text-[13px] text-label">
                  <th scope="col" className="py-3 pl-5 font-normal">Employee</th>
                  <th scope="col" className="px-4 py-3 font-normal">Country</th>
                  <th scope="col" className="px-4 py-3 font-normal">Date Joined</th>
                  <th scope="col" className="px-4 py-3 font-normal">KYC Verification</th>
                  <th scope="col" className="px-4 py-3 font-normal">Salary Account</th>
                  <th scope="col" className="px-4 py-3 font-normal">Total Amount Paid</th>
                  <th scope="col" className="px-4 py-3 font-normal">Pay Date</th>
                  <th scope="col" className="px-4 py-3 font-normal">Last Salary</th>
                  <th scope="col" className="py-3 pl-4 pr-5 text-right font-normal">Action</th>
                </tr>
              </thead>
              <tbody>
                {data?.items.map((u) => <Row key={u.id} user={u} onPay={() => setPaying(u)} />)}
              </tbody>
            </table>
            {isPending && <p role="status" className="p-4 text-sm text-label">Loading…</p>}
            {isError && <p role="alert" className="p-4 text-sm text-loss">Couldn't load customers. Refresh to try again.</p>}
            {data?.items.length === 0 && <p className="p-4 text-sm text-label">{q || kyc ? 'No customers match.' : 'No customers yet.'}</p>}
          </div>
          {data && (
            <Pager page={data.page} pages={data.pages} onPage={setPage}
              summary={data.total > 0 ? `Showing ${data.items.length} of ${data.total} ${data.total === 1 ? 'customer' : 'customers'}` : ''} />
          )}
        </section>
      </div>
      {paying && <PayInModal user={paying} onClose={() => setPaying(null)} />}
    </AdminShell>
  )
}

// Figures are the three Figma cards; each one filters the table.
function Figures({ kyc, onShow }: { kyc: KycFilter; onShow: (k: KycFilter) => void }) {
  const { data: s, isError } = useStats()
  if (isError) return <p role="alert" className="text-sm text-loss">Couldn't load the figures. Refresh to try again.</p>
  const rate = s && s.totalUsers > 0 ? Math.round((s.verifiedUsers / s.totalUsers) * 100) : 0
  return (
    <ul aria-label="User figures" className="grid gap-4 md:grid-cols-3">
      <StatCard title="Total Users" value={s?.totalUsers ?? '…'} note="Enrolled employees" onClick={() => onShow('')} pressed={kyc === ''} />
      <StatCard title="Verified Users" value={s?.verifiedUsers ?? '…'} note={`${rate}% verification rate`}
        onClick={() => onShow('verified')} pressed={kyc === 'verified'} />
      <StatCard title="Pending Verification" value={s?.pendingUsers ?? '…'} note="Started verification, not finished"
        onClick={() => onShow('unverified')} pressed={kyc === 'unverified'} />
    </ul>
  )
}

const method = { bvn: 'BVN + selfie', nin: 'NIN + selfie' }

function Row({ user: u, onPay }: { user: AdminUserRow; onPay: () => void }) {
  const to = `/admin/users/${encodeURIComponent(u.id)}`
  const verified = u.kycStatus === 'approved'
  return (
    <tr className="border-b border-line align-top last:border-b-0">
      <td className="max-w-[12rem] py-3 pl-5">
        <Link to={to} className="block truncate text-ink hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">{u.name}</Link>
        <span className="block truncate text-xs text-muted" title={u.email}>{u.email}</span>
        {u.closed && <span className="mt-1 inline-block"><Pill tone="loss">Closed</Pill></span>}
      </td>
      <td className="px-4 py-3 text-ink">{u.country ? countryName[u.country] ?? u.country : <span className="text-muted">Not given</span>}</td>
      <td className="whitespace-nowrap px-4 py-3 text-ink">{tableDate(u.createdAt)}</td>
      <td className="px-4 py-3">
        <span className={verified ? 'text-gain' : u.kycStatus === 'rejected' ? 'text-loss' : 'text-amber-800'}>
          {verified ? 'Verified' : kycLabel[u.kycStatus] ?? u.kycStatus}
        </span>
        {u.idType && <span className="block text-xs text-muted">{method[u.idType]}</span>}
      </td>
      <td className="px-4 py-3">
        {u.salaryAccount ? (
          <>
            <span className="block whitespace-nowrap text-ink">{u.salaryAccount.bankName}</span>
            <span className="block text-xs tabular-nums text-muted">{u.salaryAccount.accountNumber}</span>
          </>
        ) : <span className="text-muted">Not set up</span>}
      </td>
      <td className="whitespace-nowrap px-4 py-3 font-medium tabular-nums text-ink">₦{wholeNaira(u.totalPaid)}</td>
      <td className="whitespace-nowrap px-4 py-3 text-ink">{u.salaryDay ? ordinal(u.salaryDay) : <span className="text-muted">Not set</span>}</td>
      <td className="whitespace-nowrap px-4 py-3 font-medium tabular-nums text-ink">
        {u.lastSalary ? `₦${wholeNaira(u.lastSalary)}` : <span className="font-normal text-muted">None yet</span>}
      </td>
      <td className="py-3 pl-4 pr-5">
        <div className="flex items-center justify-end gap-3">
          {u.paidThisMonth ? <span className="text-gain">Paid</span>
            : u.eligible ? (
              <button type="button" onClick={onPay} aria-label={`Pay salary to ${u.name}`}
                className="h-8 whitespace-nowrap rounded-lg bg-cta px-3 text-sm font-medium text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2">
                Pay salary
              </button>
            ) : <span className="max-w-[10rem] text-right text-xs text-muted">{u.ineligibleReason}</span>}
          <Link to={to} aria-label={`View ${u.name}`}
            className="grid size-8 shrink-0 place-items-center rounded-lg text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.5">
              <path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12Z" /><circle cx="12" cy="12" r="3" />
            </svg>
          </Link>
        </div>
      </td>
    </tr>
  )
}
