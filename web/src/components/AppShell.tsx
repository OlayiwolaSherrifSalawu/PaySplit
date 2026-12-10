import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, NavLink, useLocation } from 'react-router'
import { useMe } from '../auth/useMe'
import { jumpTo, useTitle } from './hooks'
import { SignOutButton } from '../pages/SignOutButton'
import { NotificationBell } from './NotificationBell'
import { CopyButton } from './CopyButton'
import { useKyc } from '../api/kyc'
import { useSalaryAccount } from '../api/money'

// The four main tabs, as in the Figma navigation. Wallets and
// beneficiaries share "Destinations"; Settings and Sign out live in the
// profile menu.
const tabs = [
  { to: '/dashboard', label: 'Dashboard', match: ['/dashboard'] },
  { to: '/transactions', label: 'Transactions', match: ['/transactions'] },
  { to: '/wallets', label: 'Destinations', match: ['/wallets', '/beneficiaries'] },
  { to: '/splits', label: 'Split Rules', match: ['/splits'] },
]

// AppShell is the signed-in customer layout: top bar, then the page.
// width "wide" is the full Figma page; "narrow" suits a single form or
// detail view.
export function AppShell({ children, width = 'wide' }: { children: ReactNode; width?: 'wide' | 'narrow' }) {
  const { pathname } = useLocation()
  return (
    <div className="min-h-screen bg-page">
<a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-lg focus:bg-white focus:px-4 focus:py-2 focus:text-ink focus:shadow focus:ring-2 focus:ring-brand-500">
        Skip to main content
      </a>
      <header className="sticky top-0 z-30 border-b border-line bg-white">
        <div className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-x-4 px-4 sm:px-9 md:h-16 md:flex-nowrap">
          <div className="flex h-16 items-center"><Brand to="/dashboard" /></div>
          {/* One nav: inline in the bar on wide screens, its own scrollable row on phones. */}
          <nav aria-label="Main" className="order-last -mx-4 flex w-[calc(100%+2rem)] overflow-x-auto border-t border-line px-2 md:order-none md:mx-0 md:h-16 md:w-auto md:items-stretch md:border-0 md:px-0">
            {tabs.map((t) => (
              <TabLink key={t.to} to={t.to} label={t.label} active={t.match.some((m) => pathname.startsWith(m))} />
            ))}
          </nav>
          <div className="flex h-16 items-center gap-3">
            <NotificationBell />
            <ProfileMenu />
          </div>
        </div>
      </header>
      <main id="main" tabIndex={-1} className={`mx-auto space-y-6 focus:outline-none px-4 py-6 sm:px-9 ${width === 'wide' ? 'max-w-[1440px]' : 'max-w-3xl'}`}>{children}</main>
    </div>
  )
}

function TabLink({ to, label, active }: { to: string; label: string; active: boolean }) {
  return (
    <NavLink to={to} aria-current={active ? 'page' : undefined}
      className={`flex shrink-0 items-center border-b-4 px-3 text-sm whitespace-nowrap focus:outline-none focus-visible:bg-brand-50 ${
        active ? 'border-brand-500 font-semibold text-ink' : 'border-transparent text-ink/80 hover:text-ink'} py-3 md:py-0`}>
      {label}
    </NavLink>
  )
}

// Brand is the PaySplit mark and name, linking home.
export function Brand({ to, light = false }: { to: string; light?: boolean }) {
  return (
    <Link to={to} className={`flex items-center gap-2 rounded-lg focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 ${light ? 'text-white' : 'text-ink'}`}>
      <Logo />
      <span className="text-base font-semibold">PaySplit</span>
    </Link>
  )
}

export function Logo({ className = 'size-7' }: { className?: string }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 32 32" className={className}>
      <circle cx="16" cy="16" r="14" fill="#33a7f5" />
      <path d="M7 25 25 7" stroke="#fff" strokeWidth="3" strokeLinecap="round" />
    </svg>
  )
}

// ProfileMenu is the name button on the right of the bar. It opens the
// Figma profile card: initials, name and status; for a customer, the
// salary account to give an employer; then Log Out and View Profile.
// Escape, the close button or a click outside closes it. The admin area
// passes its own settings and sign-in pages and has no salary account.
export function ProfileMenu({ settings = '/settings', signIn = '/login', admin = false }: { settings?: string; signIn?: string; admin?: boolean }) {
  const { data: user } = useMe()
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const close = () => {
    setOpen(false)
    button.current?.focus()
  }
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false)
        button.current?.focus()
      }
    }
    const onClick = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('keydown', onKey)
    document.addEventListener('mousedown', onClick)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('mousedown', onClick)
    }
  }, [open])
  const first = user?.firstName ?? ''
  const name = user ? `${user.firstName} ${user.lastName}`.trim() : ''
  const initials = user ? `${user.firstName.slice(0, 1)}${user.lastName.slice(0, 1)}`.toUpperCase() : ''
  return (
    <div ref={box} className="relative">
      <button ref={button} type="button" onClick={() => setOpen((o) => !o)} aria-expanded={open} aria-controls="profile-menu"
        className="flex h-10 items-center gap-2 rounded-xl border border-line bg-white px-2.5 text-sm text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
        <span aria-hidden="true" className="grid size-6 place-items-center rounded-full bg-brand-100 text-xs font-semibold text-brand-800">
          {first.slice(0, 1).toUpperCase()}
        </span>
        <span className="hidden sm:inline">{first || 'Account'}</span>
        <span className="sr-only">account menu</span>
      </button>
      {open && user && (
        <div id="profile-menu" role="dialog" aria-labelledby="profile-name"
          className="absolute right-0 z-30 mt-2 w-[min(340px,calc(100vw-2rem))] rounded-[20px] border border-line bg-white shadow-[0px_20px_24px_-4px_#1018281a,0px_8px_8px_-4px_#1018280a]">
          <div className="flex items-center gap-3 border-b border-line px-5 py-4">
            <span aria-hidden="true" className="grid size-11 shrink-0 place-items-center rounded-full bg-brand-100 text-base font-semibold text-brand-800">{initials}</span>
            <div className="min-w-0 flex-1">
              <h2 id="profile-name" className="truncate text-lg font-semibold text-ink">{name}</h2>
              <p className="text-sm text-muted">{admin ? 'Admin' : <KycLine />}</p>
            </div>
            <button type="button" aria-label="Close" onClick={close}
              className="self-start rounded-lg p-1 text-subtle hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round"><path d="M6 6l12 12M18 6 6 18" /></svg>
            </button>
          </div>
          {!admin && <SalaryAccountLines />}
          <div className="grid grid-cols-2 gap-3 border-t border-line px-5 py-4">
            <SignOutButton to={signIn} label="Log Out"
              className="h-11 rounded-xl border border-line bg-white text-sm text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500" />
            <Link to={settings} onClick={() => setOpen(false)}
              className="grid h-11 place-items-center rounded-xl bg-cta text-sm font-medium text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2">
              View Profile
            </Link>
          </div>
        </div>
      )}
    </div>
  )
}

// KycLine stands where the Figma says "Tier 1": PaySplit has no tiers,
// so it says whether the customer is verified.
function KycLine() {
  const { data: kyc } = useKyc()
  if (!kyc) return null
  return <>{kyc.status === 'approved' ? 'Verified' : kyc.status === 'pending_review' ? 'Under review' : 'Not verified'}</>
}

// SalaryAccountLines are the account details an employer pays salary
// into. Before the account exists it says when it will.
function SalaryAccountLines() {
  const { data: acct } = useSalaryAccount()
  const { data: kyc } = useKyc()
  if (!acct || !kyc) return null
  if (acct.status !== 'ready') {
    return (
      <p className="px-5 py-4 text-sm text-label">
        {acct.status === 'failed' ? "We couldn't set up your account number. Try again from your dashboard."
          : kyc.status === 'approved' ? 'Your account number is being set up' : 'Your account number comes after verification'}
      </p>
    )
  }
  return (
    <dl className="space-y-3 px-5 py-4">
      <div>
        <dt className="text-sm text-muted">Account Number:</dt>
        <dd className="flex items-center justify-between gap-2 text-2xl font-medium tabular-nums text-ink">
          {acct.accountNumber} <CopyButton text={acct.accountNumber} label="Copy account number" />
        </dd>
      </div>
      <div><dt className="text-sm text-muted">Account Name:</dt><dd className="text-ink">{acct.accountName}</dd></div>
      <div><dt className="text-sm text-muted">Bank Name:</dt><dd className="text-ink">{acct.bankName}</dd></div>
    </dl>
  )
}

// PageHeader is the Figma page heading: title, breadcrumbs, and the page's
// main action on the right.
export function PageHeader({ title, crumbs = [], actions }: { title: string; crumbs?: { to?: string; label: string }[]; actions?: ReactNode }) {
  useTitle(title)
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-2xl font-normal tracking-tight text-ink">{title}</h1>
        {crumbs.length > 0 && (
          <nav aria-label="Breadcrumb" className="mt-1.5">
            <ol className="flex items-center gap-2 text-sm">
              {crumbs.map((c, i) => (
                <li key={c.label} className="flex items-center gap-2">
                  {i > 0 && <span aria-hidden="true" className="text-[#bec2cc]">/</span>}
                  {c.to ? (
                    <Link to={c.to} className="font-medium text-cta hover:underline">{c.label}</Link>
                  ) : (
                    <span aria-current="page" className="text-muted">{c.label}</span>
                  )}
                </li>
              ))}
            </ol>
          </nav>
        )}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-3">{actions}</div>}
    </div>
  )
}

// Surfaces, from the outside in (Figma: page panel → grey tray → white
// table card). card is the plain white card most sections use.
export const card = 'rounded-[20px] border border-line bg-white p-5 sm:p-6'
export const panel = 'rounded-[32px] border border-line bg-white p-3 sm:p-4'
export const tray = 'rounded-3xl border border-line bg-tray p-2'
export const tableCard = 'overflow-hidden rounded-[20px] border border-line bg-white'
export const tintCard = 'rounded-[20px] bg-gradient-to-b from-brand-50 to-white p-5 sm:p-7'

export const primaryButton =
  'inline-flex items-center justify-center gap-2 rounded-xl bg-cta px-4 py-2.5 text-sm font-medium text-white hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2 disabled:opacity-60'
export const quietButton =
  'inline-flex items-center justify-center gap-2 rounded-xl border border-line bg-white px-3 py-2 text-sm font-medium text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:opacity-60'

// JumpButton is a header action that jumps to a form on the same page.
export function JumpButton({ to, children }: { to: string; children: ReactNode }) {
  return <button type="button" onClick={() => jumpTo(to)} className={primaryButton}>{children}</button>
}

// Segmented is the Figma pill filter (All / Active / Paused).
export function Segmented<T extends string>({ label, options, value, onChange }: {
  label: string
  options: { value: T; label: string }[]
  value: T
  onChange: (v: T) => void
}) {
  return (
    <div role="group" aria-label={label} className="inline-flex min-h-10 items-stretch rounded-xl border border-line bg-[#e4e4e4]/30 p-0.5">
      {options.map((o) => (
        <button key={o.value} type="button" aria-pressed={value === o.value} onClick={() => onChange(o.value)}
          className={`rounded-[10px] px-3 py-1.5 text-sm leading-tight focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 ${
            value === o.value ? 'bg-white text-ink shadow-sm' : 'text-ink/70 hover:text-ink'}`}>
          {o.label}
        </button>
      ))}
    </div>
  )
}

// SettingsSection is a Figma settings group: a grey tray with the title,
// and the content on a white card inside it.
export function SettingsSection({ id, title, danger = false, children }: { id: string; title: string; danger?: boolean; children: ReactNode }) {
  return (
    <section id={`${id}-section`} aria-labelledby={id} className={`scroll-mt-24 rounded-3xl border bg-tray p-2 ${danger ? 'border-[#f0c9c9]' : 'border-line'}`}>
      <h2 id={id} className="px-4 pb-3 pt-2 text-lg text-ink">{title}</h2>
      <div className="rounded-[20px] border border-line bg-white p-4 sm:p-5">{children}</div>
    </section>
  )
}

// Pill is a small status badge.
export function Pill({ tone, children }: { tone: 'gain' | 'loss' | 'wait' | 'neutral' | 'brand'; children: ReactNode }) {
  const tones = {
    gain: 'bg-gain-bg text-gain',
    loss: 'bg-loss-bg text-loss',
    wait: 'bg-amber-50 text-amber-800',
    neutral: 'bg-slate-100 text-label',
    brand: 'bg-brand-50 text-brand-800',
  }
  return <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ${tones[tone]}`}>{children}</span>
}
