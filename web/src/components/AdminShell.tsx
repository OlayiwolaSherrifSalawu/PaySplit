import type { ReactNode } from 'react'
import { Link, useLocation } from 'react-router'
import { Brand, ProfileMenu } from './AppShell'
import { useTitle } from './hooks'

// The Figma admin navigation. Salary payments and pay-in runs have no tab
// in the design: Overview links to them.
const links = [
  { to: '/admin', label: 'Overview', match: (p: string) => p === '/admin' || p.startsWith('/admin/salary-payments') || p.startsWith('/admin/pay-ins') },
  { to: '/admin/users', label: 'Manage Users', match: (p: string) => p.startsWith('/admin/users') },
  { to: '/admin/settings', label: 'Settings', match: (p: string) => p.startsWith('/admin/settings') },
]

// AdminShell is the admin area's layout, as the Figma admin frames: logo,
// the three tabs in the middle and the admin's name on the right. A small
// "Admin" tag beside the logo keeps the area unmistakable; the Figma's
// search and bell are left out (admins have no search or notifications).
export function AdminShell({ children }: { children: ReactNode }) {
  useTitle('Admin')
  const { pathname } = useLocation()
  return (
    <div className="min-h-screen bg-page">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-lg focus:bg-white focus:px-4 focus:py-2 focus:text-ink focus:shadow focus:ring-2 focus:ring-brand-500">
        Skip to main content
      </a>
      <header className="sticky top-0 z-30 border-b border-line bg-white">
        <div className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-x-4 px-4 sm:px-9 md:h-16 md:flex-nowrap">
          <div className="flex h-16 items-center gap-2.5">
            <Brand to="/admin" />
            <span className="rounded-md bg-brand-50 px-1.5 py-0.5 text-[11px] font-semibold uppercase tracking-wide text-brand-800">Admin</span>
          </div>
          <nav aria-label="Admin" className="order-last -mx-4 flex w-[calc(100%+2rem)] overflow-x-auto border-t border-line px-2 md:order-none md:mx-0 md:h-16 md:w-auto md:items-stretch md:border-0 md:px-0">
            {links.map((l) => {
              const active = l.match(pathname)
              return (
                <Link key={l.to} to={l.to} aria-current={active ? 'page' : undefined}
                  className={`flex shrink-0 items-center border-b-4 px-3 py-3 text-sm whitespace-nowrap focus:outline-none focus-visible:bg-brand-50 md:py-0 ${
                    active ? 'border-cta font-semibold text-ink' : 'border-transparent text-ink/80 hover:text-ink'}`}>
                  {l.label}
                </Link>
              )
            })}
          </nav>
          <div className="flex h-16 items-center">
            <ProfileMenu settings="/admin/settings" signIn="/admin/login" admin />
          </div>
        </div>
      </header>
      <main id="main" tabIndex={-1} className="mx-auto max-w-[1440px] space-y-6 px-4 py-6 focus:outline-none sm:px-9">{children}</main>
    </div>
  )
}

// A small label, like a KYC status or "Test".
export function Badge({ tone = 'slate', children }: { tone?: 'slate' | 'green' | 'amber' | 'red'; children: ReactNode }) {
  const tones = {
    slate: 'bg-tray text-label ring-line',
    green: 'bg-gain-bg text-gain ring-green-200',
    amber: 'bg-amber-50 text-amber-900 ring-amber-200',
    red: 'bg-loss-bg text-loss ring-red-200',
  }
  return <span className={`inline-block rounded-full px-2 py-0.5 text-xs font-medium ring-1 ${tones[tone]}`}>{children}</span>
}

// pageNumbers is the Figma pager's numbers: all of them when few, else the
// first, the last and the ones around the current page, with gaps as 0.
function pageNumbers(page: number, pages: number): number[] {
  if (pages <= 7) return Array.from({ length: pages }, (_, i) => i + 1)
  const keep = new Set([1, pages, page - 1, page, page + 1].filter((n) => n >= 1 && n <= pages))
  const out: number[] = []
  for (const n of [...keep].sort((a, b) => a - b)) {
    if (out.length && n - out[out.length - 1] > 1) out.push(0)
    out.push(n)
  }
  return out
}

// Pager is the Figma table footer: "Showing …" on the left, numbered pages
// on the right.
export function Pager({ page, pages, onPage, summary }: { page: number; pages: number; onPage: (p: number) => void; summary?: string }) {
  const arrow = 'grid size-8 place-items-center rounded-full bg-[#f1f1f1] text-ink hover:bg-line focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:bg-transparent disabled:text-muted'
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 px-3 py-3 text-sm text-label sm:px-4">
      <p>{summary}</p>
      {pages > 1 && (
        <nav aria-label="Pages" className="flex items-center gap-1.5">
          <button type="button" aria-label="Previous page" className={arrow} disabled={page <= 1} onClick={() => onPage(page - 1)}>
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4 rotate-180" fill="none" stroke="currentColor" strokeWidth="2"><path d="m9 6 6 6-6 6" strokeLinecap="round" strokeLinejoin="round" /></svg>
          </button>
          {pageNumbers(page, pages).map((n, i) => n === 0 ? <span key={`gap${i}`} aria-hidden="true" className="px-1">…</span> : (
            <button key={n} type="button" aria-current={n === page ? 'page' : undefined} onClick={() => onPage(n)}
              className={`grid size-8 place-items-center rounded-full text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 ${
                n === page ? 'bg-ink text-white' : 'text-ink hover:bg-tray'}`}>
              <span className="sr-only">Page </span>{n}
            </button>
          ))}
          <button type="button" aria-label="Next page" className={arrow} disabled={page >= pages} onClick={() => onPage(page + 1)}>
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2"><path d="m9 6 6 6-6 6" strokeLinecap="round" strokeLinejoin="round" /></svg>
          </button>
        </nav>
      )}
    </div>
  )
}

// StatCard is the Figma admin figure card: a pale blue fade with the title
// and a chevron, the number, and a line under it. onClick makes the card
// a button (e.g. filter the table, or open a tab).
export function StatCard({ title, value, note, onClick, pressed }: {
  title: string; value: ReactNode; note?: ReactNode; onClick?: () => void; pressed?: boolean
}) {
  const inner = (
    <>
      <span className="flex items-center justify-between text-lg text-ink">
        {title}
        <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.5"><path d="m9 6 6 6-6 6" strokeLinecap="round" strokeLinejoin="round" /></svg>
      </span>
      <span className="mt-8 block text-[32px] font-medium leading-10 tabular-nums text-ink">{value}</span>
      {note && <span className="mt-1 block text-sm text-label">{note}</span>}
    </>
  )
  const look = 'flex h-full w-full flex-col rounded-[20px] bg-gradient-to-b from-[#eaf6ff] to-white/0 p-5 text-left'
  return (
    <li>
      {onClick ? (
        <button type="button" onClick={onClick} aria-pressed={pressed}
          className={`${look} hover:from-[#dff0fe] focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 ${pressed ? 'ring-1 ring-cta/40' : ''}`}>
          {inner}
        </button>
      ) : <div className={look}>{inner}</div>}
    </li>
  )
}
