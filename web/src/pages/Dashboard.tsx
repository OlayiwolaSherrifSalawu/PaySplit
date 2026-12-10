import { useState, type ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useMe } from '../auth/useMe'
import { useKyc } from '../api/kyc'
import { formatDate, useSalarySchedule } from '../api/salary'
import { AppShell, Pill } from '../components/AppShell'
import { Modal } from '../components/Modal'
import { SetupChecklist } from './SetupChecklist'
import { AccountFailed } from '../components/AccountFailed'
import { compactKobo, formatKobo, formatPaidAt, useSalaryAccount, wholeNaira } from '../api/money'
import { useCashFlow, useDashboard, type MonthFlow } from '../api/dashboard'
import { useRules } from '../api/splits'
import { useTitle } from '../components/hooks'
import { useWallets, walletCategories } from '../api/wallets'
import { ActivityTable } from '../components/ActivityTable'
import { CopyButton } from '../components/CopyButton'
import { ShareButton } from '../components/ShareButton'
import { WalletIcon } from '../components/walletLook'
import { walletLook } from '../components/walletLooks'
import { useInbox, type Notice } from '../api/notifications'

// Dashboard is the Figma "Dashboard" frame (node 6003:23263): the dark
// welcome banner, the balance and three month cards, then one panel with
// the cash-flow chart and recent activity on the left, and the salary
// partition ring and wallets on the right. A new customer sees the same
// page at zero (the Figma's empty dashboard), with the Complete Onboarding
// banner on top until they are verified and set up.
export default function Dashboard() {
  const { data: user } = useMe()
  const [params, setParams] = useSearchParams()
  useTitle('Dashboard')
  if (!user) return null
  // ?setup=1 opens the setup checklist (from Identity Approved or the
  // Complete Onboarding popover); closing it drops the parameter.
  const setup = params.get('setup') === '1'
  return (
    <AppShell>
      <Hero firstName={user.firstName} />
      <OnboardingBanner />
      {setup && <SetupChecklist onClose={() => setParams({}, { replace: true })} />}
      <SalaryAwaited />
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_repeat(3,minmax(0,293px))] lg:items-stretch">
        <Balance />
        <MonthCards />
      </div>
      <RunSplitPrompt />
      <div className="grid gap-4 rounded-[30px] border border-line bg-white p-3 sm:p-4 xl:grid-cols-[minmax(0,1fr)_420px]">
        <div className="min-w-0 space-y-4">
          <CashFlow />
          <ActivityTable id="dash-activity" title="Recent Activity & Splits" limit={5}
            kinds={[{ label: 'All Transactions', type: '' }, { label: 'Wallets', type: 'wallet_allocation' }, { label: 'Beneficiaries', type: 'transfer' }]}
            empty={<Empty title="No activity yet" text="Activities will be displayed here." />}
            footer={<>
              <p>Showing the latest activity entries</p>
              <Link to="/transactions" className="flex items-center gap-1 text-cta hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
                View Full Ledger <Chevron />
              </Link>
            </>} />
        </div>
        <div className="min-w-0 space-y-4">
          <Partition />
          <WalletsCard />
        </div>
      </div>
    </AppShell>
  )
}

function Chevron({ className = 'size-4' }: { className?: string }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" className={className} fill="none" stroke="currentColor" strokeWidth="1.6">
      <path d="m9 6 6 6-6 6" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

// Empty is the Figma empty state: a short title and one line under it.
function Empty({ title, text, children }: { title: string; text: string; children?: ReactNode }) {
  return (
    <div className="px-4 py-10 text-center">
      <p className="text-lg font-medium text-ink">{title}</p>
      <p className="mx-auto mt-1 max-w-[240px] text-sm text-ink/80">{text}</p>
      {children}
    </div>
  )
}

// setupSteps is the Figma "Complete Onboarding" checklist: signing up
// (always done here), KYC, and the setup checklist (salary day and a first
// rule). It waits until every answer is in, so it never flashes a wrong
// state.
function useSetupSteps() {
  const kyc = useKyc()
  const schedule = useSalarySchedule()
  const rules = useRules()
  if (!kyc.data || !schedule.data || !rules.data) return null
  const k = kyc.data
  const verified = k.status === 'approved'
  const configured = !!schedule.data.day && rules.data.length > 0
  return { kyc: k, verified, configured, done: 1 + Number(verified) + Number(configured) }
}

// OnboardingBanner is the Figma "Complete Onboarding" strip under the
// welcome banner. Its button opens the checklist.
function OnboardingBanner() {
  const steps = useSetupSteps()
  const [open, setOpen] = useState(false)
  if (!steps || steps.done === 3) return null
  return (
    <section aria-labelledby="onboarding-banner" className="rounded-[20px] border border-[#cfe7f9] bg-gradient-to-r from-[#f3faff] to-white p-4 sm:px-5">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-start gap-3">
          <IdIcon />
          <div>
            <h2 id="onboarding-banner" className="text-base font-medium text-cta">Complete Onboarding</h2>
            <p className="mt-0.5 text-sm text-ink">
              {steps.verified ? 'Add your salary source and set your first rule to start splitting' : 'Verify your account to unlock splitting and get a dedicated account number'}
            </p>
          </div>
        </div>
        <button type="button" onClick={() => setOpen(true)}
          className="inline-flex h-12 shrink-0 items-center justify-center gap-2 rounded-xl bg-cta px-5 text-sm font-medium text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2">
          Complete Onboarding <span aria-hidden="true">→</span>
        </button>
      </div>
      {open && <OnboardingChecklist steps={steps} onClose={() => setOpen(false)} />}
    </section>
  )
}

function IdIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 40 40" className="size-10 shrink-0">
      <rect x="6" y="3" width="28" height="34" rx="4" fill="#eaf6ff" stroke="#cfe7f9" />
      <circle cx="20" cy="15" r="5" fill="#33a7f5" />
      <path d="M11 29c1.5-4.5 5-6.5 9-6.5s7.5 2 9 6.5" fill="#33a7f5" />
    </svg>
  )
}

// OnboardingChecklist is the Figma "Complete Onboarding" popover: how far
// along the customer is, and the next thing to do for each step.
function OnboardingChecklist({ steps, onClose }: { steps: NonNullable<ReturnType<typeof useSetupSteps>>; onClose: () => void }) {
  const pct = Math.round((steps.done / 3) * 100)
  const { kyc } = steps
  const kycAction = steps.verified ? <DoneTag />
    : kyc.nextStep === 'support' ? <Link to="/onboarding" onClick={onClose} className="shrink-0 text-sm font-medium text-cta underline">Ask for a review</Link>
    : kyc.status === 'pending_review' ? <span className="rounded-full bg-sky-50 px-3 py-1 text-sm text-sky-800">In review</span>
    : <StartLink to="/onboarding" label="Complete KYC" />
  return (
    <Modal title="Complete Onboarding" onClose={onClose} width="max-w-[440px]">
      <div className="px-4 pb-4">
        <div className="rounded-[20px] border border-line">
          <div className="flex items-center justify-between gap-4 border-b border-line p-5">
            <div>
              <h3 className="text-2xl font-semibold leading-tight text-ink">Complete your account setup</h3>
              <p className="mt-2 text-sm text-ink">Verify your account to unlock splitting and get a dedicated account number</p>
            </div>
            <Donut pct={pct} />
          </div>
          <ul aria-label="Setup steps" className="space-y-3 p-4">
            <Step title="Signup Account" text="Create your PaySplit account" action={<DoneTag />} />
            <Step title="Complete KYC" text={kyc.nextStep === 'support' && !steps.verified ? 'We couldn’t verify you online. You can ask us to review it.' : kyc.status === 'reverification_required' ? 'We need you to verify your identity again' : 'Verify using a government-issued ID'} action={kycAction} />
            <Step title="Setup Checklist" text="Add salary source and set your first rule." action={steps.configured ? <DoneTag /> : <StartLink to="/dashboard?setup=1" label="Setup Checklist" onClick={onClose} />} />
          </ul>
        </div>
      </div>
    </Modal>
  )
}

function Step({ title, text, action }: { title: string; text: string; action: ReactNode }) {
  return (
    <li className="flex items-center justify-between gap-3 rounded-[20px] border border-line p-4">
      <div>
        <h3 className="text-lg text-ink">{title}</h3>
        <p className="mt-0.5 text-sm text-label">{text}</p>
      </div>
      {action}
    </li>
  )
}

function DoneTag() {
  return (
    <span className="flex shrink-0 items-center gap-1.5 rounded-full bg-[#eff0f3] px-3 py-1 text-sm text-label">
      <svg aria-hidden="true" viewBox="0 0 20 20" className="size-4"><circle cx="10" cy="10" r="9" fill="#16a34a" /><path d="m6 10 3 3 5-6" fill="none" stroke="#fff" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" /></svg>
      Done
    </span>
  )
}

function StartLink({ to, label, onClick }: { to: string; label: string; onClick?: () => void }) {
  return (
    <Link to={to} onClick={onClick}
      className="shrink-0 rounded-lg bg-cta px-3 py-1.5 text-sm font-medium text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2">
      Start<span className="sr-only">: {label}</span>
    </Link>
  )
}

function Donut({ pct }: { pct: number }) {
  const r = 38
  const len = 2 * Math.PI * r
  return (
    <div className="relative size-28 shrink-0">
      <svg viewBox="0 0 100 100" className="size-full -rotate-90" aria-hidden="true">
        <circle cx="50" cy="50" r={r} fill="none" stroke="#eaf6ff" strokeWidth="20" />
        <circle cx="50" cy="50" r={r} fill="none" stroke="#33a7f5" strokeWidth="20" strokeDasharray={`${(pct / 100) * len} ${len}`} />
      </svg>
      <p className="absolute inset-0 grid place-content-center text-lg text-ink"><span className="sr-only">Set-up progress: </span>{pct}%</p>
    </div>
  )
}

// Hero is the Figma welcome banner, edge to edge: the greeting and date
// bottom left, the newest notifications in the middle (dots switch between
// the latest three), and Export and Create Wallet bottom right.
function Hero({ firstName }: { firstName: string }) {
  const { data: inbox } = useInbox()
  const { data: kyc } = useKyc()
  // The newest three notifications; a customer with none who still has to
  // verify is told the next step instead (the Figma's welcome card).
  let latest: Card[] = (inbox?.items.slice(0, 3) ?? []).map((n) => ({ id: n.id, title: n.title, body: n.body, link: noticeLink(n) }))
  if (inbox && latest.length === 0 && kyc && kyc.status !== 'approved') {
    latest = [{ id: 'welcome', title: 'Welcome', body: 'Welcome to PaySplit. Your next step is to complete onboarding.', link: '/onboarding' }]
  }
  const [shown, setShown] = useState(0)
  // Read the clock once per mount, not on every render.
  const [{ weekday, date, hello }] = useState(() => {
    const now = new Date()
    const part = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat('en-US', { ...o, timeZone: 'Africa/Lagos' }).format(now)
    const day = Number(part({ day: 'numeric' }))
    return { weekday: part({ weekday: 'long' }), date: `${part({ month: 'long' })} ${day}${ordinal(day)}, ${part({ year: 'numeric' })}`, hello: greeting() }
  })
  const note = latest[Math.min(shown, latest.length - 1)]
  return (
    <section aria-label="Welcome"
      className="relative -mx-4 -mt-6 overflow-hidden bg-[radial-gradient(60%_90%_at_50%_0%,#0d2a40_0%,rgba(13,42,64,0)_70%),linear-gradient(90deg,#000_0%,#1b1b1b_100%)] px-4 pb-6 pt-8 text-white sm:-mx-9 sm:px-9 lg:h-[340px] lg:pb-5 lg:pt-0">
      <div className="flex h-full flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
        <div className="lg:pb-1">
          <h1 className="text-3xl font-normal tracking-tight sm:text-4xl">{hello}, {firstName}!</h1>
          <p className="mt-2 text-lg text-white/80"><span className="font-semibold text-white">{weekday},</span> {date}</p>
        </div>
        {note && (
          <div className="relative w-full max-w-[328px] self-center lg:absolute lg:bottom-0 lg:left-1/2 lg:h-[244px] lg:-translate-x-1/2">
            {/* The two cards peeking out behind, as in the design. */}
            <div aria-hidden="true" className="absolute inset-y-6 -right-12 hidden w-full rounded-t-[20px] border border-white/5 bg-white/[0.03] lg:block" />
            <div aria-hidden="true" className="absolute inset-y-14 -right-6 hidden w-full rounded-t-[20px] border border-white/5 bg-white/[0.04] lg:block" />
            <div role="status" className="relative flex h-full flex-col rounded-[20px] bg-gradient-to-b from-[#0c2335] to-[#07131d] p-5 lg:rounded-b-none">
              <div className="flex items-center justify-between text-sm">
                <p className="flex items-center gap-2">
                  <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2"><path d="M6 8a6 6 0 1 1 12 0c0 7 3 9 3 9H3s3-2 3-9M10.3 21a1.94 1.94 0 0 0 3.4 0" /></svg>
                  Notification
                </p>
                {note.link && (
                  <Link to={note.link} className="flex items-center gap-1 text-cta hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-300">
                    View<span className="sr-only">: {note.title}</span> <Chevron />
                  </Link>
                )}
              </div>
              <p className="mt-6 text-lg leading-snug"><span className="sr-only">{note.title}. </span>{note.body}</p>
              {latest.length > 1 && (
                <div className="mt-auto flex justify-center gap-1 pt-4">
                  {latest.map((n, i) => (
                    <button key={n.id} type="button" aria-label={`Show notification ${i + 1} of ${latest.length}`} aria-pressed={i === shown}
                      onClick={() => setShown(i)}
                      className={`h-1 rounded-full focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-300 ${i === shown ? 'w-7 bg-cta' : 'w-2 bg-white/30'}`} />
                  ))}
                </div>
              )}
            </div>
          </div>
        )}
        <div className="flex flex-wrap gap-3">
          <Link to="/transactions#statement"
            className="inline-flex h-[60px] items-center gap-2 rounded-xl border border-white/30 px-5 text-sm text-white hover:bg-white/10 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-300">
            Export
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="1.8"><path d="M12 15V3M8 7l4-4 4 4M5 13v6a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-6" strokeLinecap="round" strokeLinejoin="round" /></svg>
          </Link>
          <Link to="/wallets#new-wallet-form"
            className="inline-flex h-[60px] items-center gap-2 rounded-xl bg-cta px-6 text-sm font-medium text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-white">
            <span aria-hidden="true" className="text-lg">+</span> Create Wallet
          </Link>
        </div>
      </div>
    </section>
  )
}

type Card = { id: string; title: string; body: string; link: string | null }

// noticeLink is where a notification's "View" goes, when it has a place.
function noticeLink(n: Notice): string | null {
  if (n.event.includes('split')) return '/splits'
  if (n.event.includes('transfer') || n.event.includes('salary')) return '/transactions'
  return null
}

function greeting(): string {
  const h = Number(new Intl.DateTimeFormat('en-GB', { hour: 'numeric', hour12: false, timeZone: 'Africa/Lagos' }).format(new Date()))
  return h < 12 ? 'Good Morning' : h < 17 ? 'Good Afternoon' : 'Good Evening'
}

// SalaryAwaited says plainly when this cycle's salary is late, so the
// customer isn't left wondering why nothing was split (FR-08, FR-21).
function SalaryAwaited() {
  const { data: schedule } = useSalarySchedule()
  if (!schedule?.awaiting || !schedule.awaitingDate) return null
  return (
    <p role="status" className="rounded-xl bg-amber-50 p-3 text-sm text-amber-900">
      Salary expected {formatDate(schedule.awaitingDate)} hasn’t arrived yet.
    </p>
  )
}

// Balance is the Figma "Salary Account Balance": the balance with an eye
// to hide it (for people checking their phone in public), and the account
// details behind "View Account Details".
function Balance() {
  const { data: acct, isPending, isError } = useSalaryAccount()
  const { data: kyc } = useKyc()
  const verified = kyc?.status === 'approved'
  const [hidden, setHidden] = useState(false)
  const [open, setOpen] = useState(false)
  return (
    <section aria-labelledby="balance-label" className="flex flex-col justify-center py-2 lg:py-4">
      <p id="balance-label" className="text-lg text-ink">Salary Account Balance</p>
      {isPending && <p role="status" className="mt-2 text-sm text-label">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-loss">Couldn't load your salary account. Refresh to try again.</p>}
      {acct?.status === 'pending' && (
        <>
          <p className="mt-3 text-[40px] font-semibold leading-none tracking-tight tabular-nums text-ink sm:text-5xl">₦{acct.balance}</p>
          {verified ? (
            <p className="mt-3 text-sm text-label">
              <span className="font-medium">Salary account: being set up</span>
              <span className="block text-muted">Your account number for receiving salary will appear here once it's ready.</span>
            </p>
          ) : (
            <p className="mt-3 text-sm text-label">Your account number comes after verification</p>
          )}
        </>
      )}
      {acct?.status === 'failed' && <AccountFailed />}
      {acct?.status === 'ready' && (
        <>
          <div className="mt-3 flex items-center gap-4">
            <p className="text-[40px] font-semibold leading-none tracking-tight tabular-nums text-ink sm:text-5xl">
              {hidden ? <span aria-label="Balance hidden">₦••••••</span> : `₦${wholeNaira(acct.balance)}`}
            </p>
            <button type="button" onClick={() => setHidden(!hidden)} aria-label={hidden ? 'Show balance' : 'Hide balance'}
              className="grid size-10 place-items-center rounded-full text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-7" fill="none" stroke="currentColor" strokeWidth="1.5">
                <path d="M15.6 12a3.6 3.6 0 1 1-7.2 0 3.6 3.6 0 0 1 7.2 0Z" /><path d="M12 20.3c3.5 0 6.8-2.1 9.1-5.7.9-1.4.9-3.8 0-5.2C18.8 5.8 15.5 3.7 12 3.7S5.2 5.8 2.9 9.4c-.9 1.4-.9 3.8 0 5.2 2.3 3.6 5.6 5.7 9.1 5.7Z" />
                {hidden && <path d="M3 3l18 18" strokeLinecap="round" />}
              </svg>
            </button>
          </div>
          <p className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
            <span className="text-ink">******{acct.accountNumber.slice(-4)} {acct.accountName}</span>
            <button type="button" aria-expanded={open} aria-controls="account-details" onClick={() => setOpen(!open)}
              className="text-cta underline underline-offset-2 hover:text-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
              {open ? 'Hide Account Details' : 'View Account Details'}
            </button>
          </p>
          {open && (
            <div id="account-details" className="mt-3 rounded-2xl border border-line bg-white p-4 text-sm">
              <dl className="grid gap-3 sm:grid-cols-3">
                <div><dt className="text-muted">Bank</dt><dd className="font-medium text-ink">{acct.bankName}</dd></div>
                <div>
                  <dt className="text-muted">Account number</dt>
                  <dd className="flex items-center gap-2 font-medium tabular-nums text-ink">
                    {acct.accountNumber} <CopyButton text={acct.accountNumber} label="Copy account number" />
                  </dd>
                </div>
                <div><dt className="text-muted">Account name</dt><dd className="font-medium text-ink">{acct.accountName}</dd></div>
              </dl>
              <p className="mt-3 flex flex-wrap items-center gap-2 text-label">
                Give your employer these details to have your salary paid into PaySplit.
                <ShareButton label="Share account details" title="My salary account"
                  text={`Pay my salary into: ${acct.bankName}, ${acct.accountNumber}, ${acct.accountName}`} />
              </p>
              <h3 className="mt-4 font-semibold text-ink">Recent salary payments</h3>
              {acct.recentPayments.length === 0 ? (
                <p className="mt-1 text-label">No salary received yet.</p>
              ) : (
                <ul className="mt-1 divide-y divide-line">
                  {acct.recentPayments.map((p) => (
                    <li key={p.reference} className="flex justify-between py-2">
                      <span className="text-label">{formatPaidAt(p.paidAt)}</span>
                      <span className="font-medium tabular-nums text-ink">+₦{p.amount}</span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}
        </>
      )}
    </section>
  )
}

// MonthCards are the three Figma cards: this month's split allocation,
// what's in wallets, and when the next split should run.
function MonthCards() {
  const { data: d, isError } = useDashboard()
  const { data: wallets } = useWallets()
  const { data: schedule } = useSalarySchedule()
  if (isError) return <p role="alert" className="text-sm text-loss lg:col-span-3">Couldn't load this month's figures. Refresh to try again.</p>
  if (!d) return null
  const share = d.salaryReceivedKobo > 0 ? Math.round((d.allocatedKobo / d.salaryReceivedKobo) * 100) : null
  const targets = wallets?.filter((w) => w.targetKobo !== null).length ?? 0
  const box = 'flex flex-col rounded-[20px] bg-gradient-to-b from-[#eaf6ff] to-white/0 p-5'
  const title = 'flex items-center justify-between rounded-lg text-lg text-ink hover:text-cta focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500'
  return (
    <section aria-label={`This month (${d.month})`} className="contents">
      <div className={box}>
        <Link to="/splits" className={title}>Split Allocation <Chevron className="size-5" /></Link>
        <p className="mt-6 text-[28px] font-medium tabular-nums text-ink xl:text-[32px]">₦{wholeNaira(d.allocated)}</p>
        <div className="mt-1 flex flex-wrap justify-between gap-x-3 text-sm">
          <span className="text-label">{d.activeRules === 0 ? 'No set rule' : `${d.activeRules} ${d.activeRules === 1 ? 'rule' : 'rules'} running`}</span>
          <span className="text-gain"><span aria-hidden="true">↑ </span>{share !== null ? `${share}% of salary` : <><span aria-hidden="true">-</span><span className="sr-only">No salary yet</span></>}</span>
        </div>
      </div>
      <div className={box}>
        <Link to="/wallets" className={title}>Total in Wallets <Chevron className="size-5" /></Link>
        <p className="mt-6 text-[28px] font-medium tabular-nums text-ink xl:text-[32px]">₦{wholeNaira(d.walletTotal)}</p>
        <div className="mt-1 flex flex-wrap justify-between gap-x-3 text-sm">
          {wallets?.length ? (
            <>
              <span className="text-label">{wallets.length} active {wallets.length === 1 ? 'wallet' : 'wallets'}</span>
              <span className="text-ink">{targets} target {targets === 1 ? 'wallet' : 'wallets'}</span>
            </>
          ) : (
            <>
              <span className="text-label">Active wallets</span>
              <span className="text-ink">No wallet created</span>
            </>
          )}
        </div>
      </div>
      <div className={box}>
        <Link to="/settings" className={title}>Expected Next Split Run <Chevron className="size-5" /></Link>
        <p className="mt-6 text-[28px] font-medium text-ink xl:text-[32px]">
          {schedule?.nextExpectedDate ? formatDate(schedule.nextExpectedDate) : <><span aria-hidden="true">-</span><span className="sr-only">Not set</span></>}
        </p>
        <div className="mt-1 flex items-center justify-between gap-3 text-sm">
          <span className="text-label">Fund Status:</span>
          <Pill tone={d.canRunSplit ? 'gain' : 'loss'}>{d.canRunSplit ? 'Ready' : 'Unavailable'}</Pill>
        </div>
      </div>
    </section>
  )
}

function RunSplitPrompt() {
  const { data: d } = useDashboard()
  if (!d?.canRunSplit) return null
  return (
    <p className="rounded-xl bg-brand-50 px-4 py-3 text-sm text-ink">
      You have a salary that hasn't been split yet.{' '}
      <Link to="/splits" className="font-medium text-cta underline">Run a split now</Link>
    </p>
  )
}

const monthName = (m: string) => {
  const [y, mo] = m.split('-').map(Number)
  return new Date(Date.UTC(y, mo - 1, 1)).toLocaleDateString('en-GB', { month: 'long', year: 'numeric', timeZone: 'UTC' })
}

// CashFlow is the Figma "Salary Allocation & Split Cash Flow" chart: per
// month, money put in wallets rises above the line (blue) and money paid
// to beneficiaries hangs below it (black). Pointing at, tapping or tabbing
// to a month picks it; its totals show in the heading and a tooltip.
function CashFlow() {
  const [months, setMonths] = useState(9)
  const [picked, setPicked] = useState<number | null>(null)
  const { data, isPending, isError } = useCashFlow(months)
  const flow = data?.months ?? []
  const sel = picked !== null && picked < flow.length ? picked : flow.length - 1
  const m: MonthFlow | undefined = flow[sel]
  const prev: MonthFlow | undefined = flow[sel - 1]
  const total = m ? m.toWalletsKobo + m.toBeneficiariesKobo : 0
  const prevTotal = prev ? prev.toWalletsKobo + prev.toBeneficiariesKobo : 0
  const change = prevTotal > 0 ? Math.round(((total - prevTotal) / prevTotal) * 100) : null
  const max = Math.max(1, ...flow.flatMap((f) => [f.toWalletsKobo, f.toBeneficiariesKobo]))
  // Nothing has moved yet: draw the empty grid with only the ₦0 line.
  const still = flow.every((f) => f.toWalletsKobo === 0 && f.toBeneficiariesKobo === 0)
  const ticks = [1, 2 / 3, 1 / 3]
  const tipLeft = flow.length > 0 && sel >= flow.length * 0.6

  return (
    <section aria-labelledby="cash-flow" className="rounded-[20px] p-3 sm:p-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 id="cash-flow" className="text-lg text-ink">Salary Allocation & Split Cash Flow</h2>
          {m && (
            <p className="mt-3 flex flex-wrap items-baseline gap-x-3">
              <span className="text-[32px] font-medium tabular-nums text-ink sm:text-4xl">₦{wholeNaira(formatKobo(total))}</span>
              {change !== null && (
                <span className="text-xs">
                  <span className={change >= 0 ? 'text-gain' : 'text-loss'}>{change >= 0 ? '+' : ''}{change}%</span>
                  <span className="text-label"> from last month</span>
                </span>
              )}
            </p>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-5 text-sm text-ink">
          <span className="flex items-center gap-2"><span aria-hidden="true" className="size-2 rounded-full bg-cta" />Wallets</span>
          <span className="flex items-center gap-2"><span aria-hidden="true" className="size-2 rounded-full bg-ink" />Beneficiaries</span>
          <label className="relative">
            <span className="sr-only">Period</span>
            <select value={months} onChange={(e) => { setMonths(Number(e.target.value)); setPicked(null) }}
              className="h-10 appearance-none rounded-xl border border-line bg-[#f9f7f2] pl-4 pr-10 text-sm text-ink focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
              {[3, 6, 9, 12].map((n) => <option key={n} value={n}>Last {n} months</option>)}
            </select>
            <span aria-hidden="true" className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2"><Chevron className="size-4 rotate-90" /></span>
          </label>
        </div>
      </div>

      {isPending && <p role="status" className="mt-6 text-sm text-label">Loading…</p>}
      {isError && <p role="alert" className="mt-6 text-sm text-loss">Couldn't load the cash flow. Refresh to try again.</p>}
      {flow.length > 0 && (
        <div className="mt-6 grid grid-cols-[3.75rem_minmax(0,1fr)] gap-x-2">
          <div aria-hidden="true" className="relative h-[300px] whitespace-nowrap text-right text-[11px] text-label">
            {!still && ticks.map((t) => <span key={t} className="absolute right-0 -translate-y-1/2" style={{ top: `${(1 - t) * 50}%` }}>{compactKobo(max * t)}</span>)}
            <span className="absolute right-0 top-1/2 -translate-y-1/2">₦0</span>
            {!still && ticks.map((t) => <span key={-t} className="absolute right-0 -translate-y-1/2" style={{ top: `${50 + t * 50}%` }}>-{compactKobo(max * t)}</span>)}
          </div>
          <div className="relative h-[300px] border-b border-l border-line">
            <span aria-hidden="true" className="absolute inset-x-0 top-1/2 border-t border-dashed border-[#6b6b6b]" />
            <div role="group" aria-label="Months" className="absolute inset-0 flex">
              {flow.map((f, i) => {
                const on = i === sel
                const up = (f.toWalletsKobo / max) * 50
                const down = (f.toBeneficiariesKobo / max) * 50
                return (
                  <button key={f.month} type="button" aria-pressed={on}
                    aria-label={`${f.label}: ₦${f.toWallets} to wallets, ₦${f.toBeneficiaries} to beneficiaries`}
                    onClick={() => setPicked(i)} onMouseEnter={() => setPicked(i)} onFocus={() => setPicked(i)}
                    className="relative flex-1 border-r border-dashed border-line last:border-r-0 focus:outline-none focus-visible:bg-brand-50/60">
                    {up > 0 && (
                      <span aria-hidden="true" style={{ height: `${up}%` }}
                        className={`absolute inset-x-[10%] bottom-1/2 ${on ? 'rounded-t-xl bg-cta' : 'border-t-2 border-cta bg-gradient-to-b from-[#e1f1fd] to-transparent'}`} />
                    )}
                    {down > 0 && (
                      <span aria-hidden="true" style={{ height: `${down}%` }}
                        className={`absolute inset-x-[10%] top-1/2 ${on ? 'rounded-b-xl bg-[#1b1b1b]' : 'border-b-2 border-ink bg-gradient-to-t from-[#ececec] to-transparent'}`} />
                    )}
                  </button>
                )
              })}
            </div>
            {m && !still && (
              <>
                <span aria-hidden="true" className="pointer-events-none absolute inset-y-0 border-l border-dashed border-[#6b6b6b]"
                  style={{ left: `${((sel + 1) / flow.length) * 100}%` }} />
                <span aria-hidden="true" className="pointer-events-none absolute top-1/2 size-3 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-cta bg-white"
                  style={{ left: `${((sel + 1) / flow.length) * 100}%` }} />
                <div aria-hidden="true" className="pointer-events-none absolute top-[12%] z-10 w-max rounded-xl border border-line bg-white px-3 py-2.5 text-sm shadow-sm"
                  style={tipLeft ? { right: `${(1 - sel / flow.length) * 100 + 1}%` } : { left: `${((sel + 1) / flow.length) * 100 + 1}%` }}>
                  <p className="text-xs text-label">{monthName(m.month)}</p>
                  <p className="mt-2 flex items-center gap-2 font-medium tabular-nums text-ink"><span className="size-2 rounded-full bg-cta" />+₦{wholeNaira(m.toWallets)}</p>
                  <p className="mt-1.5 flex items-center gap-2 font-medium tabular-nums text-ink"><span className="size-2 rounded-full bg-ink" />-₦{wholeNaira(m.toBeneficiaries)}</p>
                </div>
              </>
            )}
          </div>
          <span />
          <div aria-hidden="true" className="flex pt-3 text-sm text-label">
            {flow.map((f) => <span key={f.month} className="flex-1 text-center">{f.label}</span>)}
          </div>
        </div>
      )}
    </section>
  )
}

// Partition is the Figma "Salary Partition" ring for this month's salary:
// blue for what went to wallets, black for what the bank paid to
// beneficiaries, grey for the rest. The amounts are the server's; the
// ratios only size the arcs.
function Partition() {
  const { data: d } = useDashboard()
  const { data: cf } = useCashFlow(9)
  const now = cf?.months.at(-1)
  if (!d) return null
  const received = d.salaryReceivedKobo
  const w = now?.toWalletsKobo ?? 0
  const b = now?.toBeneficiariesKobo ?? 0
  const r = 80
  const len = 2 * Math.PI * r
  const wl = received > 0 ? Math.min(1, w / received) * len : 0
  const bl = received > 0 ? Math.min(1 - wl / len, b / received) * len : 0
  const left = received > 0 ? Math.max(0, Math.min(100, Math.round((d.unallocatedKobo / received) * 100))) : null
  return (
    <section aria-labelledby="partition" className="rounded-3xl border border-line bg-tray p-2">
      <div className="flex items-center justify-between px-4 py-3">
        <h2 id="partition" className="text-xl text-ink">Salary Partition</h2>
        <Link to="/splits" className="flex items-center gap-1 text-lg text-cta hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
          See rules <Chevron className="size-5" />
        </Link>
      </div>
      <div className="rounded-[20px] border border-line bg-white px-5 pb-5 pt-10">
        <div className="relative mx-auto size-[200px]">
          <svg viewBox="0 0 200 200" className="size-full -rotate-90" aria-hidden="true">
            <circle cx="100" cy="100" r={r} fill="none" stroke="#e4e4e4" strokeWidth="10" />
            <circle cx="100" cy="100" r="66" fill="none" stroke="#d0d5dd" strokeWidth="1" strokeDasharray="4 4" />
            {wl > 0 && <circle cx="100" cy="100" r={r} fill="none" stroke="#33a7f5" strokeWidth="10" strokeLinecap="round" strokeDasharray={`${wl} ${len}`} />}
            {bl > 0 && <circle cx="100" cy="100" r={r} fill="none" stroke="#1b1b1b" strokeWidth="10" strokeLinecap="round"
              strokeDasharray={`${bl} ${len}`} strokeDashoffset={-wl} />}
          </svg>
          <div className="absolute inset-0 grid place-content-center text-center">
            <p className="text-xs text-ink">Salary Remaining</p>
            <p className="text-2xl font-medium tabular-nums text-ink">₦{wholeNaira(d.unallocated)}</p>
            {left !== null ? <p className="text-xs text-gain">{left}% left</p> : <p className="text-xs text-label">No salary yet this month</p>}
          </div>
        </div>
        <div className="mt-8 grid grid-cols-2 gap-4">
          <Link to="/wallets" className="flex items-center justify-between gap-2 rounded-lg border-l-4 border-cta pl-3 hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
            <span><span className="block text-lg font-medium tabular-nums text-ink">₦{wholeNaira(now?.toWallets ?? '0')}</span> <span className="block text-sm text-label">Wallets</span></span>
            <Chevron className="size-5 shrink-0" />
          </Link>
          <Link to="/beneficiaries" className="flex items-center justify-between gap-2 rounded-lg border-l-4 border-ink pl-3 hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
            <span><span className="block text-lg font-medium tabular-nums text-ink">₦{wholeNaira(now?.toBeneficiaries ?? '0')}</span> <span className="block text-sm text-label">Beneficiaries</span></span>
            <Chevron className="size-5 shrink-0" />
          </Link>
        </div>
      </div>
    </section>
  )
}

// WalletsCard is the Figma wallet list: each row tinted in its category's
// colour, with the icon tile, name, category and balance.
function WalletsCard() {
  const { data: wallets, isError } = useWallets()
  return (
    <section aria-labelledby="dash-wallets" className="rounded-3xl border border-line bg-tray p-2">
      <div className="flex items-center justify-between px-4 py-3">
        <h2 id="dash-wallets" className="text-xl text-ink">Wallets</h2>
        <Link to="/wallets" aria-label="Manage wallets" className="rounded-lg p-1 text-ink hover:bg-white focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
          <Chevron className="size-5" />
        </Link>
      </div>
      {isError && <p role="alert" className="p-3 text-sm text-loss">Couldn't load your wallets.</p>}
      {wallets?.length === 0 && (
        <Empty title="No wallet yet" text="You have no wallet to display yet. Create a wallet">
          <Link to="/wallets#new-wallet-form"
            className="mt-3 inline-block rounded-lg bg-cta px-3 py-1.5 text-sm font-medium text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2">
            Create Wallet
          </Link>
        </Empty>
      )}
      <ul className="space-y-1">
        {wallets?.slice(0, 4).map((w) => (
          <li key={w.id}>
            <Link to={`/wallets/${encodeURIComponent(w.id)}`}
              className={`flex items-center gap-3 rounded-[20px] bg-gradient-to-r ${walletLook(w.category).tint} to-white px-4 py-4 hover:brightness-[0.98] focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500`}>
              <WalletIcon category={w.category} />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-base text-ink">{w.name}</span>
                <span className="block text-sm text-label">{walletCategories[w.category] ?? 'Other'}</span>
              </span>
              <span className="text-xl tabular-nums text-ink">₦{wholeNaira(w.balance)}</span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}

const ordinal = (n: number) => (n % 10 === 1 && n !== 11 ? 'st' : n % 10 === 2 && n !== 12 ? 'nd' : n % 10 === 3 && n !== 13 ? 'rd' : 'th')
