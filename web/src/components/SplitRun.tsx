import { Link } from 'react-router'
import { lineOutcome, type Execution, type Line } from '../api/splits'

// One split run's totals and lines, shared by the customer's split history
// and the admin's view of a customer (FR-20, FR-31).

// RunTotals adds up: available = to wallets + to beneficiaries + left.
export function RunTotals({ run: e }: { run: Execution }) {
  return (
    <ul aria-label="Totals" className="mt-2 grid grid-cols-2 gap-2 text-sm sm:grid-cols-4">
      <Figure label="Available to split" value={e.available} />
      <Figure label="To wallets" value={e.wallets} />
      <Figure label="To beneficiaries" value={e.beneficiaries} />
      <Figure label="Left in salary" value={e.remaining} />
    </ul>
  )
}

function Figure({ label, value }: { label: string; value: string }) {
  return (
    <li>
      <span className="block text-slate-600">{label}</span>
      <span className="block font-medium tabular-nums text-slate-900">₦{value}</span>
    </li>
  )
}

// HistoryLines shows each rule's turn in priority order as it was when the
// split ran: what it asked for, what moved and why not. An allocated line
// links to its transaction (FR-20) unless link is off (an admin can't open
// a customer's transaction page).
export function HistoryLines({ lines, link = true }: { lines: Line[]; link?: boolean }) {
  return (
    <ul aria-label="Rules in this split" className="mt-3 space-y-1 text-sm">
      {lines.map((l, i) => {
        const body = (
          <>
            <span className="text-slate-900">#{l.priority} {l.destinationLabel}</span>
            <span className={l.outcome === 'allocated' ? 'tabular-nums text-slate-700' : 'tabular-nums text-amber-800'}>
              ₦{l.requested} requested → ₦{l.allocated} moved · {lineOutcome(l)}
            </span>
          </>
        )
        const row = 'flex flex-wrap justify-between gap-x-3 gap-y-0.5 rounded-md px-2 py-1'
        return (
          <li key={i}>
            {link && l.entryId ? (
              <Link to={`/transactions/${encodeURIComponent(l.entryId)}`}
                className={`${row} hover:bg-slate-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600`}>{body}</Link>
            ) : <div className={row}>{body}</div>}
          </li>
        )
      })}
    </ul>
  )
}

