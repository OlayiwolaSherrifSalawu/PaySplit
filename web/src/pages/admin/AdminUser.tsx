import { useQueryClient } from '@tanstack/react-query'
import { useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useParams, useSearchParams } from 'react-router'
import {
  adminTransactionsPath, countryName, declineReview, kycLabel, reverify, useAdminBeneficiaries, useAdminRules, useAdminSplits, useAdminUser, useAdminWallets,
  type AdminUser as User,
} from '../../api/admin'
import { beneficiaryCategories } from '../../api/beneficiaries'
import { ApiError, errorText } from '../../api/client'
import { formatKobo, formatPaidAt, nextPayday, ordinal, wholeNaira } from '../../api/money'
import { categoryLabel, statusLabel, thisMonthByRule, type Rule } from '../../api/splits'
import { lagosDate, tableDate } from '../../api/transactions'
import { PageHeader, panel, Pill, primaryButton, quietButton, Segmented } from '../../components/AppShell'
import { AdminShell, StatCard } from '../../components/AdminShell'
import { ActivityTable } from '../../components/ActivityTable'
import { HistoryLines, RunTotals } from '../../components/SplitRun'
import { WalletCard } from '../../components/WalletCard'
import { PayInModal } from './PayInForm'

const tabs = [
  { id: 'transactions', label: 'Transactions' },
  { id: 'split', label: 'Split' },
  { id: 'wallets', label: 'Wallets' },
  { id: 'beneficiary', label: 'Beneficiary' },
  { id: 'profile', label: 'Profile & Verification' },
] as const
type Tab = (typeof tabs)[number]['id']

// AdminUser is the Figma user-detail frames (FR-31): who the customer is,
// four figures, and tabs for their transactions, split rules, wallets,
// beneficiaries, and profile and verification. The only actions are Pay
// salary (FR-32) for an eligible customer and the verification review
// (FR-05); the rest is read-only. Opening
// this page is written to the audit log by the server (FR-29).
export default function AdminUser() {
  const { id = '' } = useParams()
  const { data: u, isPending, error } = useAdminUser(id)
  const notFound = error instanceof ApiError && error.status === 404
  const [params, setParams] = useSearchParams()
  const tab: Tab = tabs.some((t) => t.id === params.get('tab')) ? (params.get('tab') as Tab) : 'transactions'
  const choose = (t: Tab) => setParams(t === 'transactions' ? {} : { tab: t }, { replace: true })

  return (
    <AdminShell>
      <PageHeader title="Users" crumbs={[{ to: '/admin', label: 'Dashboard' }, { to: '/admin/users', label: 'Manage Users' }, { label: u?.name ?? 'Customer' }]} />
      {isPending && <p role="status" className="text-sm text-label">Loading…</p>}
      {notFound && <p className="text-sm text-label">No customer has that ID.</p>}
      {error && !notFound && <p role="alert" className="text-sm text-loss">Couldn't load this customer. Refresh to try again.</p>}
      {u && (
        <>
          <Header u={u} />
          <Figures u={u} onOpen={choose} />
          <Tabs tab={tab} onChoose={choose} />
          <div id={`panel-${tab}`} role="tabpanel" aria-labelledby={`tab-${tab}`} className={panel}>
            {tab === 'transactions' && (
              <ActivityTable id="financial-activity" title="Financial Activity" limit={10} reference paged source={adminTransactionsPath(u.id)}
                kinds={[{ label: 'All', type: '' }, { label: 'Wallet', type: 'wallet_allocation' }, { label: 'Beneficiary', type: 'transfer' }]} />
            )}
            {tab === 'split' && <Rules id={u.id} />}
            {tab === 'wallets' && <Wallets u={u} />}
            {tab === 'beneficiary' && <Beneficiaries u={u} />}
            {tab === 'profile' && <Profile u={u} />}
          </div>
        </>
      )}
    </AdminShell>
  )
}

const initials = (name: string) => name.split(/\s+/).filter(Boolean).slice(0, 2).map((p) => p[0]?.toUpperCase()).join('')
const day = (iso: string | null) => (iso ? lagosDate(new Date(iso)) : '')

function Header({ u }: { u: User }) {
  const [paying, setPaying] = useState(false)
  const verified = u.kycStatus === 'approved'
  return (
    <section aria-labelledby="customer-name" className="flex flex-wrap items-center justify-between gap-4 rounded-[20px] bg-tray p-6">
      <div className="flex min-w-0 items-center gap-4">
        <span aria-hidden="true" className="grid size-[72px] shrink-0 place-items-center rounded-full border-4 border-white bg-brand-100 text-2xl font-medium text-brand-800">
          {initials(u.name)}
        </span>
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-3">
            <h2 id="customer-name" className="text-[28px] leading-9 text-ink">{u.name}</h2>
            <Pill tone={verified ? 'gain' : u.kycStatus === 'rejected' ? 'loss' : 'wait'}>{verified ? 'Verified' : kycLabel[u.kycStatus] ?? u.kycStatus}</Pill>
            {u.closed && <Pill tone="loss">Closed</Pill>}
          </div>
          <p className="mt-1 flex flex-wrap items-baseline gap-x-3 gap-y-1">
            <span className="break-all text-lg text-ink">{u.email}</span>
            <span className="text-sm text-ink">Country: {u.country ? countryName[u.country] ?? u.country : 'Not given'}</span>
            <span className="text-sm text-ink">Joined: {day(u.createdAt)}</span>
          </p>
        </div>
      </div>
      {u.eligible ? (
        <button type="button" onClick={() => setPaying(true)} aria-label={`Pay salary to ${u.name}`}
          className="h-11 rounded-xl bg-cta px-5 text-sm font-medium text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2">
          Pay salary
        </button>
      ) : <p className="text-sm text-label">Not eligible: {u.ineligibleReason}</p>}
      {paying && <PayInModal user={u} onClose={() => setPaying(false)} />}
    </section>
  )
}

// Figures are the four Figma cards; each opens its tab.
function Figures({ u, onOpen }: { u: User; onOpen: (t: Tab) => void }) {
  const { data: wallets } = useAdminWallets(u.id)
  const { data: bens } = useAdminBeneficiaries(u.id)
  const { data: rules } = useAdminRules(u.id)
  const total = wallets?.reduce((sum, w) => sum + w.balanceKobo, 0) ?? 0
  const categories = new Set(bens?.map((b) => b.category)).size
  const active = rules?.filter((r) => r.status === 'active').length
  return (
    <ul aria-label="Customer figures" className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard title="Active Wallets" value={wallets?.length ?? '…'} onClick={() => onOpen('wallets')}
        note={wallets && `Cumulative balance: ₦${wholeNaira(formatKobo(total))}`} />
      <StatCard title="Saved Beneficiaries" value={bens?.length ?? '…'} onClick={() => onOpen('beneficiary')}
        note={bens && `Across ${categories} ${categories === 1 ? 'category' : 'categories'}`} />
      <StatCard title="Active Split Rules" value={active ?? '…'} onClick={() => onOpen('split')}
        note={rules && `of ${rules.length} ${rules.length === 1 ? 'rule' : 'rules'}`} />
      <StatCard title="Expected Salary Date" value={u.salaryDay ? `${ordinal(u.salaryDay)} of month` : 'Not set'} onClick={() => onOpen('profile')}
        note={u.salaryDay ? `Next: ${nextPayday(u.salaryDay)}` : 'The customer hasn’t chosen a payday'} />
    </ul>
  )
}

// Tabs is the Figma tab strip, as an ARIA tablist: arrow keys move
// between tabs, and the chosen tab is kept in the address (?tab=).
function Tabs({ tab, onChoose }: { tab: Tab; onChoose: (t: Tab) => void }) {
  const refs = useRef<(HTMLButtonElement | null)[]>([])
  const onKey = (e: KeyboardEvent, i: number) => {
    const to = e.key === 'ArrowRight' ? i + 1 : e.key === 'ArrowLeft' ? i - 1 : e.key === 'Home' ? 0 : e.key === 'End' ? tabs.length - 1 : null
    if (to === null) return
    e.preventDefault()
    const next = (to + tabs.length) % tabs.length
    onChoose(tabs[next].id)
    refs.current[next]?.focus()
  }
  return (
    <div role="tablist" aria-label="Customer details" className="inline-flex max-w-full overflow-x-auto rounded-xl bg-tray p-1">
      {tabs.map((t, i) => (
        <button key={t.id} ref={(el) => { refs.current[i] = el }} type="button" role="tab" id={`tab-${t.id}`} aria-selected={tab === t.id}
          aria-controls={`panel-${t.id}`} tabIndex={tab === t.id ? 0 : -1} onClick={() => onChoose(t.id)} onKeyDown={(e) => onKey(e, i)}
          className={`h-9 shrink-0 whitespace-nowrap rounded-[10px] px-3 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 ${
            tab === t.id ? 'bg-[#e9e9e9] font-medium text-ink' : 'text-label hover:text-ink'}`}>
          {t.label}
        </button>
      ))}
    </div>
  )
}

// Tray is the Figma grey table tray: title and tools, then a white card.
function Tray({ id, title, tools, footer, children }: { id: string; title: string; tools?: ReactNode; footer?: ReactNode; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="rounded-3xl border border-line bg-tray p-2">
      <div className="flex flex-wrap items-center justify-between gap-3 px-3 py-2 sm:px-4">
        <h2 id={id} className="text-lg text-ink sm:text-xl">{title}</h2>
        {tools && <div className="flex flex-wrap items-center gap-2">{tools}</div>}
      </div>
      <div className="overflow-x-auto rounded-[20px] border border-line bg-white">{children}</div>
      {footer && <p className="px-3 py-3 text-sm text-label sm:px-4">{footer}</p>}
    </section>
  )
}

function Search({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) {
  return (
    <label className="flex h-10 w-full items-center gap-2 rounded-xl border border-line bg-white px-3 text-sm focus-within:ring-2 focus-within:ring-brand-500 sm:w-[146px]">
      <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted" fill="none" stroke="currentColor" strokeWidth="1.5">
        <circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" strokeLinecap="round" />
      </svg>
      <span className="sr-only">{label}</span>
      <input type="search" value={value} onChange={(e) => onChange(e.target.value)} placeholder="Search"
        className="min-w-0 flex-1 bg-transparent text-ink placeholder:text-muted focus:outline-none" />
    </label>
  )
}

const Loading = ({ pending, failed }: { pending: boolean; failed: boolean }) => (
  <>
    {pending && <p role="status" className="p-4 text-sm text-label">Loading…</p>}
    {failed && <p role="alert" className="p-4 text-sm text-loss">Couldn't load this. Refresh to try again.</p>}
  </>
)

const th = 'px-4 py-3 font-normal'
const ruleStatus: Record<Rule['status'], string> = { active: 'Active', paused: 'Paused', draft: 'Draft' }
const ruleTone: Record<Rule['status'], 'gain' | 'wait' | 'neutral'> = { active: 'gain', paused: 'wait', draft: 'neutral' }

// Rules is the Figma "All Split Rules" table, read-only, with the
// customer's split history under it (what each run did, line by line).
function Rules({ id }: { id: string }) {
  const { data: rules, isPending, isError } = useAdminRules(id)
  const { data: runs, isPending: runsPending, isError: runsFailed } = useAdminSplits(id)
  const [text, setText] = useState('')
  const [show, setShow] = useState<'all' | Rule['status']>('all')
  const moved = thisMonthByRule(runs)
  const shown = [...(rules ?? [])]
    .filter((r) => (show === 'all' || r.status === show) && r.name.toLowerCase().includes(text.trim().toLowerCase()))
    .sort((a, b) => a.priority - b.priority)
  return (
    <div className="space-y-4">
      <Tray id="all-split-rules" title="All Split Rules"
        tools={<>
          <Search label="Search rules" value={text} onChange={setText} />
          <Segmented label="Show" value={show} onChange={setShow}
            options={[{ value: 'all', label: 'All' }, { value: 'active', label: 'Active' }, { value: 'paused', label: 'Paused' }, { value: 'draft', label: 'Draft' }]} />
        </>}
        footer={rules && rules.length > 0 ? `Showing ${shown.length} of ${rules.length} ${rules.length === 1 ? 'rule' : 'rules'}` : undefined}>
        <table className="w-full min-w-[820px] text-left text-sm">
          <caption className="sr-only">All Split Rules</caption>
          <thead>
            <tr className="border-b border-line text-[13px] text-label">
              <th scope="col" className="py-3 pl-5 font-normal">Rule Name</th>
              <th scope="col" className={th}>Destination</th>
              <th scope="col" className={th}>Method</th>
              <th scope="col" className={th}>Date Created</th>
              <th scope="col" className={th}>Allocated This Month</th>
            </tr>
          </thead>
          <tbody>
            {shown.map((r) => (
              <tr key={r.id} className="border-b border-line last:border-b-0">
                <td className="py-3 pl-5">
                  <span className="text-ink">{r.name}</span>
                  <span className="mt-0.5 flex items-center gap-2 text-xs text-muted">
                    <Pill tone={ruleTone[r.status]}>{ruleStatus[r.status]}</Pill> Priority {r.priority}
                  </span>
                </td>
                <td className="px-4 py-3 text-ink">
                  {r.destinationLabel} <span className="text-muted">({r.destinationType === 'wallet' ? 'wallet' : categoryLabel(r.destinationType, r.destinationCategory)})</span>
                </td>
                <td className="px-4 py-3 text-ink">{r.amountKind === 'percent' ? `${r.percent}%` : `₦${wholeNaira(r.amount ?? '')}`}</td>
                <td className="whitespace-nowrap px-4 py-3 text-ink">{tableDate(r.createdAt)}</td>
                <td className="whitespace-nowrap px-4 py-3 font-medium tabular-nums text-ink">₦{wholeNaira(formatKobo(moved.get(r.id) ?? 0))}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <Loading pending={isPending} failed={isError} />
        {rules && shown.length === 0 && <p className="p-4 text-sm text-label">{rules.length === 0 ? 'No split rules yet.' : 'No rules match.'}</p>}
      </Tray>
      <section aria-labelledby="split-history" className="rounded-3xl border border-line bg-tray p-2">
        <h2 id="split-history" className="px-4 pb-3 pt-2 text-lg text-ink">Split history</h2>
        <div className="rounded-[20px] border border-line bg-white px-5">
          {runsPending && <p role="status" className="py-4 text-sm text-label">Loading…</p>}
          {runsFailed && <p role="alert" className="py-4 text-sm text-loss">Couldn't load the split history. Refresh to try again.</p>}
          {runs?.length === 0 && <p className="py-4 text-sm text-label">No splits have run yet.</p>}
          <ul className="divide-y divide-line">
            {runs?.map((e) => (
              <li key={e.id} className="py-4">
                <p className="text-sm font-medium text-ink">
                  {e.trigger === 'auto' ? 'Automatic' : 'Run now'} · {statusLabel[e.status]} · {formatPaidAt(e.createdAt)}
                </p>
                <RunTotals run={e} />
                <HistoryLines lines={e.lines} link={false} />
              </li>
            ))}
          </ul>
        </div>
      </section>
    </div>
  )
}

function Wallets({ u }: { u: User }) {
  const { data: wallets, isPending, isError } = useAdminWallets(u.id)
  return (
    <div className="space-y-4">
      <Loading pending={isPending} failed={isError} />
      {wallets?.length === 0 && <p className="rounded-3xl bg-tray p-6 text-sm text-label">No wallets yet.</p>}
      <ul aria-label={`${u.name}’s wallets`} className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {wallets?.map((w) => <WalletCard key={w.id} wallet={w} link={false} />)}
      </ul>
      <ActivityTable id="wallet-activity" title="All Wallet Activity" limit={10} base={{ scope: 'wallets' }} reference paged
        source={adminTransactionsPath(u.id)}
        kinds={[{ label: 'All', type: '' }, { label: 'Money in', type: 'wallet_allocation' }, { label: 'Money out', type: 'withdrawal' }]} />
    </div>
  )
}

// Beneficiaries is the Figma "All Beneficiary" table, read-only. "Next
// split" is the next payday when an active rule pays this beneficiary.
function Beneficiaries({ u }: { u: User }) {
  const { data: bens, isPending, isError } = useAdminBeneficiaries(u.id)
  const { data: rules } = useAdminRules(u.id)
  const [text, setText] = useState('')
  const paid = new Set(rules?.filter((r) => r.status === 'active' && r.destinationType === 'beneficiary').map((r) => r.destinationId))
  const needle = text.trim().toLowerCase()
  const shown = (bens ?? []).filter((b) => `${b.nickname} ${b.accountName} ${b.bankName}`.toLowerCase().includes(needle))
  return (
    <Tray id="all-beneficiaries" title="All Beneficiaries" tools={<Search label="Search beneficiaries" value={text} onChange={setText} />}
      footer={bens && bens.length > 0 ? `Showing ${shown.length} of ${bens.length} ${bens.length === 1 ? 'beneficiary' : 'beneficiaries'}` : undefined}>
      <table className="w-full min-w-[760px] text-left text-sm">
        <caption className="sr-only">All Beneficiaries</caption>
        <thead>
          <tr className="border-b border-line text-[13px] text-label">
            <th scope="col" className="py-3 pl-5 font-normal">Recipient / Entity</th>
            <th scope="col" className={th}>Bank Name</th>
            <th scope="col" className={th}>Account Number</th>
            <th scope="col" className={th}>Category</th>
            <th scope="col" className={th}>Next Split</th>
          </tr>
        </thead>
        <tbody>
          {shown.map((b) => (
            <tr key={b.id} className="border-b border-line last:border-b-0">
              <td className="py-3 pl-5">
                <span className="block text-ink">{b.nickname || b.accountName}</span>
                {b.nickname && <span className="block text-xs text-muted">{b.accountName}</span>}
              </td>
              <td className="px-4 py-3 text-ink">{b.bankName}</td>
              <td className="px-4 py-3 tabular-nums text-ink">{b.accountNumber}</td>
              <td className="px-4 py-3">
                <span className="inline-flex whitespace-nowrap rounded-lg border border-line bg-white px-3 py-1 text-ink shadow-[0px_1px_2px_0px_#1018280d]">
                  {beneficiaryCategories[b.category] ?? 'Other'}
                </span>
              </td>
              <td className="whitespace-nowrap px-4 py-3">
                {!paid.has(b.id) ? <span className="text-muted">No active rule</span>
                  : u.salaryDay ? <span className="font-medium text-ink">{nextPayday(u.salaryDay)}</span>
                    : <span className="text-muted">Next salary (no payday set)</span>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <Loading pending={isPending} failed={isError} />
      {bens && shown.length === 0 && <p className="p-4 text-sm text-label">{bens.length === 0 ? 'No beneficiaries yet.' : 'No beneficiaries match.'}</p>}
    </Tray>
  )
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-sm text-label">{label}</dt>
      <dd className="mt-0.5 text-base text-ink">{children}</dd>
    </div>
  )
}

function Group({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="rounded-3xl border border-line bg-tray p-2">
      <h2 id={id} className="px-4 pb-3 pt-2 text-lg text-ink">{title}</h2>
      <div className="rounded-[20px] border border-line bg-white p-4 sm:p-5">{children}</div>
    </section>
  )
}

// Profile is the Figma "Profile & Verification" tab. The salary account
// number stays masked for admins (FR-31), so the Figma's copy button is
// left out; of the BVN or NIN only the last four digits exist.
function Profile({ u }: { u: User }) {
  const idName = u.idType ? u.idType.toUpperCase() : 'BVN / NIN'
  return (
    <div className="grid gap-4 lg:grid-cols-[minmax(0,26rem)_1fr]">
      <div className="space-y-4">
        <Group id="account-details" title="Account Details">
          {u.salaryAccount ? (
            <dl className="space-y-3">
              <Detail label="Account Number:"><span className="text-[32px] leading-10 tabular-nums">{u.salaryAccount.accountNumber}</span></Detail>
              <Detail label="Account Name:">{u.salaryAccount.accountName}</Detail>
              <Detail label="Bank Name:">{u.salaryAccount.bankName}</Detail>
            </dl>
          ) : <p className="text-sm text-label">Salary account not set up yet.</p>}
        </Group>
        <Group id="other-details" title="Other Details">
          <dl className="space-y-3">
            <Detail label="Unallocated salary"><span className="tabular-nums">₦{u.balance}</span></Detail>
            <Detail label="Last salary">{u.payments[0] ? `₦${u.payments[0].amount} on ${formatPaidAt(u.payments[0].paidAt)}` : 'None yet'}</Detail>
            <Detail label="Phone Number:">{u.phone || 'Not given'}</Detail>
            <Detail label="Government ID / BVN / NIN:">{u.idLast4 ? `${idName} ******${u.idLast4}` : 'Not given'}</Detail>
          </dl>
        </Group>
      </div>
      <section aria-labelledby="kyc-checklist" className="self-start rounded-3xl border border-line bg-tray p-2">
        <h2 id="kyc-checklist" className="px-4 pb-3 pt-2 text-lg text-ink">KYC Verification Checklist:</h2>
        <div className="rounded-[20px] border border-line bg-white p-4 sm:p-5">
          <ul aria-label="KYC Verification Checklist" className="space-y-4">
            <Check title="Biometric Selfie" at={u.selfiePassedAt} by="Automated liveness check" />
            <Check title={idName} at={u.identityPassedAt} by="Identity record match" />
          </ul>
          <p className="mt-4 border-t border-line pt-4 text-sm text-label">
            Overall status: <span className="text-ink">{kycLabel[u.kycStatus] ?? u.kycStatus}</span>
          </p>
          {!u.closed && <Review u={u} />}
        </div>
      </section>
    </div>
  )
}

// Review is what an admin can do about a finished verification (FR-05):
// ask the customer to verify again, or decline the review they asked for.
function Review({ u }: { u: User }) {
  const queryClient = useQueryClient()
  const [choice, setChoice] = useState<'reverify' | 'decline' | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const waiting = u.kycStatus === 'pending_review'
  if (!waiting && u.kycStatus !== 'approved' && u.kycStatus !== 'rejected') return null

  const confirm = async () => {
    setBusy(true)
    setError(null)
    try {
      await (choice === 'decline' ? declineReview(u.id) : reverify(u.id))
      setChoice(null)
      await queryClient.invalidateQueries({ queryKey: ['admin'] })
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="mt-4 border-t border-line pt-4">
      {error && <p role="alert" className="mb-2 text-sm text-loss">{error}</p>}
      {choice ? (
        <div role="group" aria-label="Confirm">
          <p className="text-sm text-ink">
            {choice === 'decline' ? 'The verification stays rejected, and the customer is told.'
              : `${u.name} must pass the ID and selfie checks again. Until then their rules don't run and no money can be moved.`}
          </p>
          <div className="mt-3 flex flex-wrap gap-2">
            <button type="button" disabled={busy} onClick={confirm} className={primaryButton}>{choice === 'decline' ? 'Yes, decline' : 'Yes, ask to verify again'}</button>
            <button type="button" disabled={busy} onClick={() => setChoice(null)} className={quietButton}>Cancel</button>
          </div>
        </div>
      ) : (
        <div className="flex flex-wrap gap-2">
          <button type="button" onClick={() => setChoice('reverify')} className={quietButton}>Ask to verify again</button>
          {waiting && <button type="button" onClick={() => setChoice('decline')} className={quietButton}>Decline review</button>}
        </div>
      )}
    </div>
  )
}

function Check({ title, at, by }: { title: string; at: string | null; by: string }) {
  return (
    <li className="flex flex-wrap items-start justify-between gap-2">
      <div>
        <p className="text-base text-ink">{title}</p>
        <p className="text-sm text-label">{at ? `Passed: ${day(at)}` : 'Not passed yet'}</p>
      </div>
      <div className="text-right">
        <Pill tone={at ? 'gain' : 'neutral'}>{at ? 'Approved' : 'Not done'}</Pill>
        {at && <p className="mt-1 text-sm text-label">by: {by}</p>}
      </div>
    </li>
  )
}
