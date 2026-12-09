import type { ReactNode } from 'react'
import { NavLink } from 'react-router'
import { SignOutButton } from '../pages/SignOutButton'
import { Brand, quietButton } from './AppShell'
import { useTitle } from './hooks'

const links = [
  { to: '/admin', label: 'Overview', end: true },
  { to: '/admin/users', label: 'Users', end: false },
  { to: '/admin/salary-payments', label: 'Salary payments', end: false },
  { to: '/admin/settings', label: 'Settings', end: false },
]

// AdminShell is the admin area's layout: the customer app's look, with a
// dark "Admin" tag and strip so an admin always knows where they are.
export function AdminShell({ children }: { children: ReactNode }) {
  useTitle('Admin')
  return (
    <div className="min-h-screen bg-page">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-lg focus:bg-white focus:px-4 focus:py-2 focus:text-ink focus:shadow focus:ring-2 focus:ring-brand-500">
        Skip to main content
      </a>
      <header className="sticky top-0 z-30 border-t-4 border-ink border-b border-b-line bg-white">
        <div className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-x-6 px-4 sm:px-8">
          <div className="flex h-[63px] items-center gap-3">
            <Brand to="/admin" />
            <span className="rounded-md bg-ink px-2 py-0.5 text-xs font-semibold uppercase tracking-wide text-white">Admin</span>
          </div>
          <nav aria-label="Admin" className="order-last -mx-4 flex w-[calc(100%+2rem)] gap-6 overflow-x-auto border-t border-line px-4 text-sm sm:-mx-8 sm:w-[calc(100%+4rem)] sm:px-8 md:order-none md:mx-0 md:w-auto md:border-t-0 md:px-0">
            {links.map((l) => (
              <NavLink key={l.to} to={l.to} end={l.end}
                className={({ isActive }) =>
                  `flex h-[52px] items-center whitespace-nowrap border-b-4 px-1 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 md:h-[63px] ${
                    isActive ? 'border-brand-500 font-semibold text-ink' : 'border-transparent text-label hover:text-ink'}`}>
                {l.label}
              </NavLink>
            ))}
          </nav>
          <SignOutButton to="/admin/login" />
        </div>
      </header>
      <main id="main" tabIndex={-1} className="mx-auto max-w-[1440px] focus:outline-none space-y-6 px-4 py-8 sm:px-8">{children}</main>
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

// Pager moves through a paged admin list.
export function Pager({ page, pages, onPage }: { page: number; pages: number; onPage: (p: number) => void }) {
  return (
    <nav aria-label="Pages" className="mt-4 flex items-center justify-between text-sm">
      <button type="button" className={quietButton} disabled={page <= 1} onClick={() => onPage(page - 1)}>Previous</button>
      <span className="text-label">Page {page} of {pages}</span>
      <button type="button" className={quietButton} disabled={page >= pages} onClick={() => onPage(page + 1)}>Next</button>
    </nav>
  )
}
