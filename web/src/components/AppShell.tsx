import type { ReactNode } from 'react'
import { NavLink } from 'react-router'
import { SignOutButton } from '../pages/SignOutButton'
import { NotificationBell } from './NotificationBell'

const links = [
  { to: '/dashboard', label: 'Dashboard' },
  { to: '/wallets', label: 'Wallets' },
  { to: '/beneficiaries', label: 'Beneficiaries' },
  { to: '/splits', label: 'Splits' },
  { to: '/transactions', label: 'Transactions' },
  { to: '/settings', label: 'Settings' },
]

// AppShell is the signed-in customer layout: brand, navigation, the
// notification bell, sign out.
export function AppShell({ children }: { children: ReactNode }) {
  return (
    <main className="min-h-screen bg-slate-50">
      <header className="border-b border-slate-200 bg-white px-4 sm:px-8">
        <div className="mx-auto flex max-w-3xl flex-wrap items-center justify-between gap-x-6 gap-y-2 py-3">
          <p className="text-lg font-bold text-emerald-700">PaySplit</p>
          <nav aria-label="Main" className="order-3 flex w-full gap-4 text-sm sm:order-none sm:w-auto">
            {links.map((l) => (
              <NavLink key={l.to} to={l.to}
                className={({ isActive }) =>
                  `rounded py-1 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 ${isActive ? 'font-semibold text-emerald-800' : 'text-slate-600 hover:text-slate-900'}`}>
                {l.label}
              </NavLink>
            ))}
          </nav>
          <div className="flex items-center gap-3">
            <NotificationBell />
            <SignOutButton to="/login" />
          </div>
        </div>
      </header>
      <div className="mx-auto max-w-3xl space-y-6 px-4 py-8 sm:px-8">{children}</div>
    </main>
  )
}

export const card = 'rounded-xl bg-white p-6 shadow-sm ring-1 ring-slate-200'
export const primaryButton =
  'rounded-md bg-emerald-700 px-4 py-2 font-medium text-white hover:bg-emerald-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 focus-visible:ring-offset-2 disabled:opacity-60'
export const quietButton =
  'rounded-md px-3 py-1.5 text-sm font-medium text-slate-700 ring-1 ring-slate-300 hover:bg-slate-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 disabled:opacity-60'
