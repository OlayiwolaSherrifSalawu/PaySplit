import { Link } from 'react-router'
import { formatPaidAt } from '../api/money'
import { receiptUrl, signedAmount, statusText, txTypeLabel, type Tx } from '../api/transactions'

// TxRow is one transaction in a list, linking to its detail page. With
// receipt, a successful one also links its PDF receipt (FR-23), as a
// sibling of the row's link because links can't nest.
export function TxRow({ tx, receipt = false }: { tx: Tx; receipt?: boolean }) {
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
      {receipt && tx.status === 'successful' && (
        <a href={receiptUrl(tx.id)} aria-label={`Receipt for ${tx.description}`}
          className="ml-2 text-sm font-medium text-emerald-700 underline-offset-2 hover:underline">
          Receipt (PDF)
        </a>
      )}
    </li>
  )
}
