import { useState } from 'react'
import { Link } from 'react-router'
import { useMe } from '../auth/useMe'
import { statusLabel, useKyc, type KycView } from '../api/kyc'
import { formatDate, useSalarySchedule } from '../api/salary'
import { AppShell, card, primaryButton, tableCard, tintCard, tray } from '../components/AppShell'
import { formatPaidAt, useSalaryAccount } from '../api/money'
import { useDashboard } from '../api/dashboard'
import { statusLabel as runStatus, useRules, useSplitHistory } from '../api/splits'
import { useBeneficiaries } from '../api/beneficiaries'
import { useTitle } from '../components/hooks'
import { useTransactions } from '../api/transactions'
import { useWallets } from '../api/wallets'
import { CopyButton } from '../components/CopyButton'
import { ShareButton } from '../components/ShareButton'
import { TxRow } from '../components/TxRow'
import { WalletIcon } from '../components/walletLook'
import { useInbox } from '../api/notifications'

export default function Dashboard() {
  const { data: user } = useMe()
  const { data: kyc } = useKyc()
  useTitle('Dashboard')
  if (!user) return null
  const approved = kyc?.status === 'approved'
  return (
    <AppShell>
      <Hero firstName={user.firstName} approved={approved} />
      <SetupChecklist />
      <SalaryAwaited />
      {approved && <MonthCard />}
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          {approved && <RecentTransactions />}
          {approved && <SalaryAccountCard />}
          {approved && <RecentSplits />}
          {!approved && <KycCard />}
        </div>
        <div className="space-y-6">
          {approved && <Partition />}
          {approved && <WalletsCard />}
          <SalaryDaySummary />
          {approved && <KycCard />}
        </div>
      </div>
    </AppShell>
  )
}

// SetupChecklist walks a new customer through the four things that make
// PaySplit work, in order, with a link to each. It shows progress ("2 of 4")
// and disappears once everything is done. It waits until every answer is
// in, so it never flashes a wrong state.
function SetupChecklist() {
  const kyc = useKyc()
  const wallets = useWallets()
  const beneficiaries = useBeneficiaries()
  const rules = useRules()
  if (!kyc.data || !wallets.data || !beneficiaries.data || !rules.data) return null
  const steps = [
    { label: 'Verify your identity', hint: 'NIN or BVN and a selfie. Takes about two minutes.', done: kyc.data.status === 'approved', to: '/onboarding' },
    { label: 'Add somewhere to send money', hint: 'A wallet, like Rent or Savings, or a person you pay.', done: wallets.data.length + beneficiaries.data.length > 0, to: '/wallets' },
    { label: 'Create a split rule', hint: 'A fixed amount or a percentage of each salary.', done: rules.data.length > 0, to: '/splits#new-rule-form' },
    { label: 'Activate a rule', hint: 'Active rules run by themselves when salary arrives.', done: rules.data.some((r) => r.status === 'active'), to: '/splits' },
  ]
  const done = steps.filter((s) => s.done).length
  if (done === steps.length) return null
  const next = steps.findIndex((s) => !s.done)
  return (
    <section aria-labelledby="setup" className={card}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 id="setup" className="text-lg font-semibold text-ink">Get set up</h2>
        <p className="text-sm text-label">{done} of {steps.length} done</p>
      </div>
      <progress value={done} max={steps.length} aria-label="Set-up progress"
        className="mt-3 h-2 w-full overflow-hidden rounded-full [&::-moz-progress-bar]:bg-brand-500 [&::-webkit-progress-bar]:bg-line [&::-webkit-progress-value]:bg-brand-500" />
      <ol className="mt-4 grid gap-3 md:grid-cols-4">
        {steps.map((s, i) => (
          <li key={s.label} aria-current={i === next ? 'step' : undefined}
            className={`rounded-2xl border p-4 ${i === next ? 'border-brand-300 bg-brand-50' : 'border-line bg-white'}`}>
            <p className="flex items-center gap-2 text-sm font-medium text-ink">
              <span aria-hidden="true" className={`grid size-5 shrink-0 place-items-center rounded-full text-[11px] ${s.done ? 'bg-gain text-white' : 'border border-line bg-white text-label'}`}>
                {s.done ? '✓' : i + 1}
              </span>
              {s.label}
              <span className="sr-only">{s.done ? ' (done)' : ''}</span>
            </p>
            <p className="mt-1 text-sm text-label">{s.hint}</p>
            {!s.done && (
              <Link to={s.to} className={`mt-3 inline-block text-sm font-medium ${i === next ? 'text-brand-800' : 'text-brand-700'} underline-offset-2 hover:underline`}>
                {i === next ? 'Start' : 'Go'}<span className="sr-only">: {s.label}</span> →
              </Link>
            )}
          </li>
        ))}
      </ol>
    </section>
  )
}

// Hero is the dark Figma welcome banner: greeting, today's date, the
// newest notice, and the two main actions.
function Hero({ firstName, approved }: { firstName: string; approved: boolean }) {
  const { data: inbox } = useInbox()
  const latest = inbox?.items[0]
  // Read the clock once per mount, not on every render.
  const [{ today, hello }] = useState(() => ({
    today: new Intl.DateTimeFormat('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: 'Africa/Lagos' }).format(new Date()),
    hello: greeting(),
  }))
  return (
    <section aria-label="Welcome" className="relative overflow-hidden rounded-[32px] bg-[radial-gradient(ellipse_at_top_right,#0c3a5e_0%,#0b0f14_60%,#050607_100%)] p-6 text-white sm:p-9">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <p className="text-sm text-white/70">{hello}</p>
          <h1 className="mt-1 text-3xl font-normal tracking-tight sm:text-4xl">Welcome, {firstName}</h1>
          <p className="mt-2 text-sm text-white/80">{today}</p>
        </div>
        {latest && (
          <div className="w-full max-w-sm rounded-2xl border border-white/10 bg-white/5 p-4 backdrop-blur sm:w-auto">
            <p className="flex items-center gap-2 text-xs text-white/70">
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2"><path d="M6 8a6 6 0 1 1 12 0c0 7 3 9 3 9H3s3-2 3-9M10.3 21a1.94 1.94 0 0 0 3.4 0" /></svg>
              Latest notification
            </p>
            <p className="mt-2 text-sm font-medium">{latest.title}</p>
            <p className="mt-1 text-sm text-white/80">{latest.body}</p>
          </div>
        )}
        {approved && (
          <div className="flex flex-wrap gap-3">
            <Link to="/transactions" className="inline-flex items-center gap-2 rounded-xl border border-white/30 px-4 py-2.5 text-sm text-white hover:bg-white/10 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-300">
              Statements
            </Link>
            <Link to="/wallets" className={primaryButton}>+ Create wallet</Link>
          </div>
        )}
      </div>
    </section>
  )
}

function greeting(): string {
  const h = Number(new Intl.DateTimeFormat('en-GB', { hour: 'numeric', hour12: false, timeZone: 'Africa/Lagos' }).format(new Date()))
  return h < 12 ? 'Good morning' : h < 17 ? 'Good afternoon' : 'Good evening'
}

// SalaryAccountCard shows where the employer pays salary in, and the
// balance the ledger holds for it (FR-07, FR-21).
function SalaryAccountCard() {
  const { data: acct, isPending, isError } = useSalaryAccount()
  return (
    <section aria-labelledby="salary-account" className={card}>
      <h2 id="salary-account" className="text-lg text-ink">Salary account</h2>
      {isPending && <p role="status" className="mt-2 text-sm text-label">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-loss">Couldn't load your salary account. Refresh to try again.</p>}
      {acct?.status === 'pending' && (
        <p className="mt-2 text-sm text-label">
          <span className="font-medium">Salary account: being set up</span>
          <span className="block text-muted">Your account number for receiving salary will appear here once it's ready.</span>
        </p>
      )}
      {acct?.status === 'ready' && (
        <>
          <p className="mt-3 text-sm text-label">Balance</p>
          <p className="text-4xl font-medium tracking-tight tabular-nums text-ink">₦{acct.balance}</p>
          <dl className="mt-4 grid gap-x-6 gap-y-3 rounded-2xl bg-gradient-to-b from-brand-50 to-white p-4 text-sm sm:grid-cols-3">
            <div><dt className="text-muted">Bank</dt><dd className="font-medium text-ink">{acct.bankName}</dd></div>
            <div>
              <dt className="text-muted">Account number</dt>
              <dd className="flex items-center gap-2 font-medium tabular-nums text-ink">
                {acct.accountNumber} <CopyButton text={acct.accountNumber} label="Copy account number" />
              </dd>
            </div>
            <div><dt className="text-muted">Account name</dt><dd className="font-medium text-ink">{acct.accountName}</dd></div>
          </dl>
          <p className="mt-2 flex flex-wrap items-center gap-2 text-sm text-label">
            Give your employer these details to have your salary paid into PaySplit.
            <ShareButton label="Share account details" title="My salary account"
              text={`Pay my salary into: ${acct.bankName}, ${acct.accountNumber}, ${acct.accountName}`} />
          </p>
          <h3 className="mt-5 text-sm font-semibold text-ink">Recent salary payments</h3>
          {acct.recentPayments.length === 0 ? (
            <p className="mt-1 text-sm text-label">No salary received yet.</p>
          ) : (
            <ul className="mt-2 divide-y divide-line text-sm">
              {acct.recentPayments.map((p) => (
                <li key={p.reference} className="flex justify-between py-2">
                  <span className="text-label">{formatPaidAt(p.paidAt)}</span>
                  <span className="font-medium tabular-nums text-ink">+₦{p.amount}</span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </section>
  )
}

// SalaryAwaited says plainly when this cycle's salary is late, so the
// customer isn't left wondering why nothing was split (FR-08, FR-21).
function SalaryAwaited() {
  const { data: schedule } = useSalarySchedule()
  if (!schedule?.awaiting || !schedule.awaitingDate) return null
  return (
    <p role="status" className="rounded-md bg-amber-50 p-3 text-sm text-amber-900">
      Salary expected {formatDate(schedule.awaitingDate)} hasn’t arrived yet.
    </p>
  )
}

// MonthCard is this Lagos month at a glance (FR-21). "Allocated" counts a
// transfer only once the bank has paid it.
function MonthCard() {
  const { data: d, isError } = useDashboard()
  if (isError) return <p role="alert" className="text-sm text-loss">Couldn't load this month's figures. Refresh to try again.</p>
  if (!d) return null
  const figures: [string, string, string][] = [
    ['Salary received', d.salaryReceived, 'Paid into your salary account'],
    ['Allocated', d.allocated, `${d.activeRules} active rule${d.activeRules === 1 ? '' : 's'}`],
    ['In wallets', d.walletTotal, 'Across all your wallets'],
    ['Still in salary', d.unallocated, 'Not split yet'],
  ]
  return (
    <section aria-labelledby="month">
      <h2 id="month" className="mb-3 text-sm font-medium text-label">This month ({d.month})</h2>
      <dl className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {figures.map(([label, value, note], i) => (
          <div key={label} className={i === 0 ? `${card} flex flex-col justify-between` : `${tintCard} border border-line`}>
            <dt className="text-sm text-ink">{label}</dt>
            <dd className={`mt-3 font-medium tabular-nums text-ink ${i === 0 ? 'text-3xl' : 'text-2xl'}`}>₦{value}</dd>
            <p className="mt-2 text-xs text-label">{note}</p>
          </div>
        ))}
      </dl>
      {d.canRunSplit && (
        <p className="mt-3 rounded-xl bg-brand-50 px-4 py-3 text-sm text-ink">
          ₦{d.unallocated} is waiting in your salary account.{' '}
          <Link to="/splits" className="font-medium text-brand-700 underline">Run a split now</Link>
        </p>
      )}
    </section>
  )
}

// Partition is the Figma "Salary partition" ring: how much of this month's
// salary the rules have allocated. The ratio only sizes the ring; the
// amounts shown are the server's.
function Partition() {
  const { data: d } = useDashboard()
  if (!d || d.salaryReceivedKobo <= 0) return null
  const share = Math.min(1, d.allocatedKobo / d.salaryReceivedKobo)
  const r = 52
  const len = 2 * Math.PI * r
  const leftPct = Math.round((1 - share) * 100)
  return (
    <section aria-labelledby="partition" className={tray}>
      <div className="flex items-center justify-between px-3 py-2">
        <h2 id="partition" className="text-lg text-ink">Salary partition</h2>
        <Link to="/splits" className="text-sm font-medium text-brand-700 hover:underline">See rules</Link>
      </div>
      <div className={`${tableCard} p-5`}>
        <div className="relative mx-auto size-48">
          <svg viewBox="0 0 120 120" className="size-full -rotate-90" aria-hidden="true">
            <circle cx="60" cy="60" r={r} fill="none" stroke="#e4e4e4" strokeWidth="10" />
            <circle cx="60" cy="60" r={r} fill="none" stroke="#33a7f5" strokeWidth="10" strokeLinecap="round"
              strokeDasharray={`${share * len} ${len}`} />
          </svg>
          <div className="absolute inset-0 grid place-content-center text-center">
            <p className="text-xs text-label">Salary remaining</p>
            <p className="text-lg font-medium tabular-nums text-ink">₦{d.unallocated}</p>
            <p className="text-xs text-gain">{leftPct}% left</p>
          </div>
        </div>
        <dl className="mt-5 grid grid-cols-2 gap-4 text-sm">
          <div className="border-l-4 border-brand-500 pl-3">
            <dt className="text-xs text-label">Allocated</dt>
            <dd className="font-medium tabular-nums text-ink">₦{d.allocated}</dd>
          </div>
          <div className="border-l-4 border-line pl-3">
            <dt className="text-xs text-label">Received</dt>
            <dd className="font-medium tabular-nums text-ink">₦{d.salaryReceived}</dd>
          </div>
        </dl>
      </div>
    </section>
  )
}

function WalletsCard() {
  const { data: wallets, isError } = useWallets()
  return (
    <section aria-labelledby="dash-wallets" className={tray}>
      <div className="flex items-center justify-between px-3 py-2">
        <h2 id="dash-wallets" className="text-lg text-ink">Wallets</h2>
        <Link to="/wallets" className="text-sm font-medium text-brand-700 hover:underline">Manage</Link>
      </div>
      <div className={`${tableCard} p-2`}>
        {isError && <p role="alert" className="p-3 text-sm text-loss">Couldn't load your wallets.</p>}
        {wallets?.length === 0 && <p className="p-3 text-sm text-label">No wallets yet.</p>}
        <ul className="space-y-1.5">
          {wallets?.map((w) => (
            <li key={w.id}>
              <Link to={`/wallets/${encodeURIComponent(w.id)}`}
                className="flex items-center gap-3 rounded-2xl p-3 hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
                <WalletIcon category={w.category} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-medium text-ink">{w.name}</span>
                  {w.targetKobo !== null && <span className="block text-xs text-label">{w.progressPercent}% of ₦{w.target}</span>}
                </span>
                <span className="text-sm font-medium tabular-nums text-ink">₦{w.balance}</span>
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

function RecentTransactions() {
  const { data, isError } = useTransactions({})
  const items = data?.pages[0]?.items.slice(0, 5) ?? []
  return (
    <section aria-labelledby="dash-tx" className={tray}>
      <div className="flex items-center justify-between px-3 py-2">
        <h2 id="dash-tx" className="text-lg text-ink">Recent transactions</h2>
        <Link to="/transactions" className="text-sm font-medium text-brand-700 hover:underline">See all</Link>
      </div>
      <div className={tableCard}>
        {isError && <p role="alert" className="p-4 text-sm text-loss">Couldn't load your transactions.</p>}
        {data && items.length === 0 && <p className="p-4 text-sm text-label">No transactions yet.</p>}
        <ul aria-label="Recent transactions">
          {items.map((tx) => <TxRow key={tx.id} tx={tx} />)}
        </ul>
      </div>
    </section>
  )
}

function RecentSplits() {
  const { data: runs, isError } = useSplitHistory()
  const recent = runs?.slice(0, 3) ?? []
  return (
    <section aria-labelledby="dash-splits" className={tray}>
      <div className="flex items-center justify-between px-3 py-2">
        <h2 id="dash-splits" className="text-lg text-ink">Recent splits</h2>
        <Link to="/splits" className="text-sm font-medium text-brand-700 hover:underline">See all</Link>
      </div>
      <div className={tableCard}>
        {isError && <p role="alert" className="p-4 text-sm text-loss">Couldn't load your splits.</p>}
        {runs && recent.length === 0 && <p className="p-4 text-sm text-label">No splits yet. One runs automatically when salary arrives.</p>}
        <ul className="text-sm">
          {recent.map((e) => (
            <li key={e.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3 last:border-b-0">
              <span className="text-ink">
                {formatPaidAt(e.createdAt)} · {e.trigger === 'auto' ? 'Automatic' : 'Run now'} · {runStatus[e.status]}
              </span>
              <span className="font-medium tabular-nums text-ink">₦{e.allocated}</span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

const badgeTone: Record<KycView['status'], string> = {
  not_started: 'bg-slate-100 text-label',
  in_progress: 'bg-sky-50 text-sky-800',
  action_required: 'bg-amber-50 text-amber-900',
  pending_review: 'bg-sky-50 text-sky-800',
  approved: 'bg-gain-bg text-gain',
  rejected: 'bg-red-50 text-loss',
  reverification_required: 'bg-amber-50 text-amber-900',
}

// KycCard shows where the customer is in verification (FR-02) and what
// unlocks next. The server decides eligibility; this card only explains it.
function KycCard() {
  const { data: kyc, isPending, isError } = useKyc()
  const approved = kyc?.status === 'approved'
  return (
    <section aria-labelledby="kyc" className={card}>
      <h2 id="kyc" className="text-lg text-ink">
        {approved ? 'Your account' : 'Finish setting up your account'}
      </h2>
      {isPending && <p role="status" className="mt-2 text-sm text-label">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-loss">Couldn't load your verification status. Refresh to try again.</p>}
      {kyc && (
        <>
          <div className="mt-4 flex items-center justify-between gap-3 rounded-xl bg-tray px-3 py-2.5 text-sm">
            <span>
              Identity verification
              {kyc.idMasked && <span className="ml-2 text-muted">{kyc.idType.toUpperCase()} {kyc.idMasked}</span>}
            </span>
            <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${badgeTone[kyc.status]}`}>{statusLabel[kyc.status]}</span>
          </div>
          {approved ? null : kyc.nextStep === 'support' ? (
            <p className="mt-4 text-sm text-label">We couldn't verify your identity online. Please contact PaySplit support.</p>
          ) : (
            <>
              <p className="mt-2 text-sm text-label">Salary splitting unlocks once your identity is verified.</p>
              <Link to="/onboarding"
                className={`mt-4 ${primaryButton}`}>
                Continue verification
              </Link>
            </>
          )}
        </>
      )}
    </section>
  )
}

// SalaryDaySummary shows the expected salary day; it is changed in
// Settings (FR-08, FR-25).
function SalaryDaySummary() {
  const { data: schedule } = useSalarySchedule()
  if (!schedule) return null
  return (
    <section aria-labelledby="salary" className={card}>
      <h2 id="salary" className="text-lg text-ink">Expected salary day</h2>
      {schedule.day ? (
        <p className="mt-1 text-sm text-label">
          The {schedule.day}{ordinal(schedule.day)} of each month
          {schedule.nextExpectedDate && <>. Next expected salary: {formatDate(schedule.nextExpectedDate)} (estimate)</>}.{' '}
          <Link to="/settings" className="font-medium text-brand-700 underline-offset-2 hover:underline">Change</Link>
        </p>
      ) : (
        <p className="mt-1 text-sm text-label">
          Not set yet. <Link to="/settings" className="font-medium text-brand-700 underline-offset-2 hover:underline">Set your salary day</Link>
        </p>
      )}
    </section>
  )
}

const ordinal = (n: number) => (n % 10 === 1 && n !== 11 ? 'st' : n % 10 === 2 && n !== 12 ? 'nd' : n % 10 === 3 && n !== 13 ? 'rd' : 'th')
