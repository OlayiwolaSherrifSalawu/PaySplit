import { Link } from 'react-router'
import { formatPaidAt } from '../api/money'
import { signedAmount, statusText, txTypeLabel, type Tx } from '../api/transactions'

// TxRow is one transaction in a list, linking to its detail page.
export function TxRow({ tx }: { tx: Tx }) {
  const tone = tx.status === 'failed' || tx.status === 'reversed' ? 'text-red-700' : tx.status === 'pending' ? 'text-amber-800' : 'text-slate-500'
  return (
    <li>
      <Link to={`/transactions/${encodeURIComponent(tx.id)}`}
        className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 rounded-md px-2 py-3 hover:bg-slate-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600">
        <span className="min-w-0">
          <span className="block font-medium text-slate-900">{tx.description}</span>
          <span className="block text-sm text-slate-600">
            {formatPaidAt(tx.createdAt)} · {txTypeLabel[tx.type]} · <span className={tone}>{statusText(tx)}</span>
          </span>
        </span>
        <span className={`tabular-nums font-medium ${tx.direction === 'in' ? 'text-emerald-800' : 'text-slate-900'}`}>{signedAmount(tx)}</span>
      </Link>
    </li>
  )
}
