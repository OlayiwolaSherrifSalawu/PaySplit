import type { ReactNode } from 'react'
import { NavLink } from 'react-router'
import { SignOutButton } from '../pages/SignOutButton'
import { quietButton } from './AppShell'

const links = [
  { to: '/admin', label: 'Overview', end: true },
  { to: '/admin/users', label: 'Users', end: false },
  { to: '/admin/salary-payments', label: 'Salary payments', end: false },
  { to: '/admin/settings', label: 'Settings', end: false },
]

// AdminShell is the admin area's layout: a dark header so it never looks
// like the customer app, navigation and sign out.
export function AdminShell({ children }: { children: ReactNode }) {
  return (
    <main className="min-h-screen bg-slate-100">
      <header className="bg-slate-900 px-4 text-white sm:px-8">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-x-6 gap-y-2 py-3">
          <p className="text-lg font-bold">PaySplit Admin</p>
          <nav aria-label="Admin" className="order-3 flex w-full gap-4 text-sm sm:order-none sm:w-auto">
            {links.map((l) => (
              <NavLink key={l.to} to={l.to} end={l.end}
                className={({ isActive }) =>
                  `rounded py-1 focus:outline-none focus-visible:ring-2 focus-visible:ring-white ${isActive ? 'font-semibold text-white' : 'text-slate-300 hover:text-white'}`}>
                {l.label}
              </NavLink>
            ))}
          </nav>
          <div className="rounded-md bg-white"><SignOutButton to="/admin/login" /></div>
        </div>
      </header>
      <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-8">{children}</div>
    </main>
  )
}

// A small label, like a KYC status or "Test".
export function Badge({ tone = 'slate', children }: { tone?: 'slate' | 'green' | 'amber' | 'red'; children: ReactNode }) {
  const tones = {
    slate: 'bg-slate-100 text-slate-700 ring-slate-300',
    green: 'bg-emerald-50 text-emerald-800 ring-emerald-200',
    amber: 'bg-amber-50 text-amber-900 ring-amber-200',
    red: 'bg-red-50 text-red-800 ring-red-200',
  }
  return <span className={`inline-block rounded-full px-2 py-0.5 text-xs font-medium ring-1 ${tones[tone]}`}>{children}</span>
}

// Pager moves through a paged admin list.
export function Pager({ page, pages, onPage }: { page: number; pages: number; onPage: (p: number) => void }) {
  return (
    <nav aria-label="Pages" className="mt-4 flex items-center justify-between text-sm">
      <button type="button" className={quietButton} disabled={page <= 1} onClick={() => onPage(page - 1)}>Previous</button>
      <span className="text-slate-600">Page {page} of {pages}</span>
      <button type="button" className={quietButton} disabled={page >= pages} onClick={() => onPage(page + 1)}>Next</button>
    </nav>
  )
}
