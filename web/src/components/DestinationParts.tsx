import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { amountText, useRules, type Rule } from '../api/splits'
import { useTransactions, type TxFilters } from '../api/transactions'
import { card, quietButton } from './AppShell'
import { TxRow } from './TxRow'

// Parts shared by the wallet and beneficiary pages (FR-10, FR-13).

// LinkedRule shows the split rule that pays into this destination, or
// offers to create one with the destination already chosen. A destination
// has at most one rule (the database enforces it).
export function LinkedRule({ type, id }: { type: Rule['destinationType']; id: string }) {
  const { data: rules, isPending, isError } = useRules()
  const rule = rules?.find((r) => r.destinationType === type && r.destinationId === id)
  return (
    <section aria-labelledby="linked-rule" className={card}>
      <h2 id="linked-rule" className="text-lg font-semibold text-slate-900">Split rule</h2>
      {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load your split rules. Refresh to try again.</p>}
      {rules && rule && (
        <div className="mt-2 flex flex-wrap items-center justify-between gap-3">
          <p className="text-sm text-slate-700">
            <span className="font-medium text-slate-900">{rule.name}</span> · {amountText(rule)} · priority {rule.priority} ·{' '}
            {rule.status === 'active' ? 'Active' : rule.status === 'paused' ? 'Paused' : 'Draft'}
          </p>
          <Link to={`/splits/rules/${encodeURIComponent(rule.id)}`} className={quietButton}>View or edit rule</Link>
        </div>
      )}
      {rules && !rule && (
        <div className="mt-2 flex flex-wrap items-center justify-between gap-3">
          <p className="text-sm text-slate-700">No split rule sends money here yet.</p>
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
        <h2 id="recent-activity" className="text-lg font-semibold text-slate-900">{title}</h2>
        <Link to={seeAll} className="text-sm font-medium text-emerald-700 underline-offset-2 hover:underline">See all</Link>
      </div>
      {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
      {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load the activity. Refresh to try again.</p>}
      {data && items.length === 0 && <p className="mt-2 text-sm text-slate-600">{empty}</p>}
      <ul aria-label={title} className="mt-2 divide-y divide-slate-100">
        {items.map((tx) => <TxRow key={tx.id} tx={tx} receipt={receipts} />)}
      </ul>
    </section>
  )
}
