import type { ReactNode } from 'react'
import { Link, NavLink } from 'react-router'
import { amountText, useRules, type Rule } from '../api/splits'
import { useTransactions, type TxFilters } from '../api/transactions'
import { card, PageHeader, primaryButton, quietButton } from './AppShell'
import { TxRow } from './TxRow'

// Parts shared by the wallet and beneficiary pages (FR-10, FR-13).

// DestinationsLayout is the Figma "Destinations" page (node 6049:28190):
// the heading, then one panel with the Wallets / Beneficiaries switch
// (real links, so each has its own address) and the page's main action,
// above the page's content.
export function DestinationsLayout({ action, children }: { action: ReactNode; children: ReactNode }) {
  const tab = ({ isActive }: { isActive: boolean }) =>
    `inline-flex h-full items-center rounded-[10px] px-3 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 ${
      isActive ? 'bg-white text-ink shadow-sm' : 'text-ink/60 hover:text-ink'}`
  return (
    <div className="space-y-6">
      <PageHeader title="Destinations" crumbs={[{ to: '/dashboard', label: 'Dashboard' }, { label: 'Destinations' }]} />
      <div className="space-y-6 rounded-[30px] border border-line bg-white p-3 sm:p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <nav aria-label="Destination type" className="inline-flex h-10 items-center rounded-xl border border-line bg-[#e4e4e4]/30 p-0.5">
            <NavLink to="/wallets" end className={tab}>Wallets</NavLink>
            <NavLink to="/beneficiaries" end className={tab}>Beneficiaries</NavLink>
          </nav>
          {action}
        </div>
        {children}
      </div>
    </div>
  )
}

// PlusButton is the Figma "+ Create Wallet" button.
export function PlusButton({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <button type="button" onClick={onClick} className={`${primaryButton} h-10 px-4`}>
      <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round">
        <path d="M6 12h12M12 18V6" />
      </svg>
      {children}
    </button>
  )
}

// LinkedRule shows the split rule that pays into this destination, or
// offers to create one with the destination already chosen. A destination
// has at most one rule (the database enforces it).
export function LinkedRule({ type, id }: { type: Rule['destinationType']; id: string }) {
  const { data: rules, isPending, isError } = useRules()
  const rule = rules?.find((r) => r.destinationType === type && r.destinationId === id)
  return (
    <section aria-labelledby="linked-rule" className={card}>
      <h2 id="linked-rule" className="text-lg font-semibold text-ink">Split rule</h2>
      {isPending && <p role="status" className="mt-2 text-sm text-label">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-loss">Couldn't load your split rules. Refresh to try again.</p>}
      {rules && rule && (
        <div className="mt-2 flex flex-wrap items-center justify-between gap-3">
          <p className="text-sm text-label">
            <span className="font-medium text-ink">{rule.name}</span> · {amountText(rule)} · priority {rule.priority} ·{' '}
            {rule.status === 'active' ? 'Active' : rule.status === 'paused' ? 'Paused' : 'Draft'}
          </p>
          <Link to={`/splits/rules/${encodeURIComponent(rule.id)}`} className={quietButton}>View or edit rule</Link>
        </div>
      )}
      {rules && !rule && (
        <div className="mt-2 flex flex-wrap items-center justify-between gap-3">
          <p className="text-sm text-label">No split rule sends money here yet.</p>
          <Link to={`/splits?destination=${type}:${encodeURIComponent(id)}`} className={quietButton}>Create split rule</Link>
        </div>
      )}
    </section>
  )
}

// RecentActivity is the 10 most recent transactions for one destination,
// with a link to the full, filtered list.
export function RecentActivity({ title, filters, empty, receipts = false }: {
  title: string; filters: TxFilters; empty: ReactNode; receipts?: boolean
}) {
  const { data, isPending, isError } = useTransactions({ ...filters, limit: '10' })
  const items = data?.pages[0]?.items ?? []
  const seeAll = `/transactions?${new URLSearchParams(Object.entries(filters).filter(([, v]) => v) as [string, string][])}`
  return (
    <section aria-labelledby="recent-activity" className={card}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 id="recent-activity" className="text-lg font-semibold text-ink">{title}</h2>
        <Link to={seeAll} className="text-sm font-medium text-cta underline-offset-2 hover:underline">See all</Link>
      </div>
      {isPending && <p role="status" className="mt-2 text-sm text-label">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-loss">Couldn't load the activity. Refresh to try again.</p>}
      {data && items.length === 0 && <p className="mt-2 text-sm text-label">{empty}</p>}
      <ul aria-label={title} className="-mx-5 mt-3 border-t border-line sm:-mx-6">
        {items.map((tx) => <TxRow key={tx.id} tx={tx} receipt={receipts} />)}
      </ul>
    </section>
  )
}
