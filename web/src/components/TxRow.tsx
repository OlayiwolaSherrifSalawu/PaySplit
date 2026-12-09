import { Link } from 'react-router'
import { formatPaidAt } from '../api/money'
import { receiptUrl, signedAmount, statusText, txTypeLabel, type Tx } from '../api/transactions'
import { Pill } from './AppShell'

// TxRow is one transaction in a list, linking to its detail page, laid out
// as the Figma table row: direction icon, description, category, date,
// status pill and amount. With receipt, a successful one also links its
// PDF receipt (FR-23), as a sibling of the row's link because links can't
// nest. The sign (+/−) is always shown, so colour is never the only cue.
export function TxRow({ tx, receipt = false }: { tx: Tx; receipt?: boolean }) {
  const tone = tx.status === 'failed' || tx.status === 'reversed' ? 'loss' : tx.status === 'pending' ? 'wait' : 'gain'
  const amountTone = tx.direction === 'in' ? 'text-gain' : tx.direction === 'out' ? 'text-loss' : 'text-brand-700'
  return (
    <li className="border-b border-line last:border-b-0">
      <Link to={`/transactions/${encodeURIComponent(tx.id)}`}
        className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-4 px-4 py-3 hover:bg-tray focus:outline-none focus-visible:bg-brand-50 md:grid-cols-[2rem_minmax(0,2fr)_minmax(0,1fr)_minmax(0,1fr)_9rem]">
        <DirectionIcon direction={tx.direction} />
        <span className="min-w-0">
          <span className="block truncate text-sm font-medium text-ink">{tx.description}</span>
          <span className="block text-xs text-muted md:hidden">{formatPaidAt(tx.createdAt)} · {txTypeLabel[tx.type]}</span>
        </span>
        <span className="hidden md:block">
          <span className="inline-block rounded-lg border border-line px-2 py-0.5 text-xs text-ink">{txTypeLabel[tx.type]}</span>
        </span>
        <span className="hidden text-sm text-ink md:block">{formatPaidAt(tx.createdAt)}</span>
        <span className="flex flex-col items-end gap-1">
          <span className={`text-sm font-medium tabular-nums ${amountTone}`}>{signedAmount(tx)}</span>
          <Pill tone={tone}>{statusText(tx)}</Pill>
        </span>
      </Link>
      {receipt && tx.status === 'successful' && (
        <a href={receiptUrl(tx.id)} aria-label={`Receipt for ${tx.description}`}
          className="mb-2 ml-16 inline-block text-xs font-medium text-brand-700 underline-offset-2 hover:underline">
          Receipt (PDF)
        </a>
      )}
    </li>
  )
}

function DirectionIcon({ direction }: { direction: Tx['direction'] }) {
  const look = direction === 'in'
    ? { bg: 'bg-gain-bg text-gain', d: 'M12 19V5M5 12l7-7 7 7' }
    : direction === 'out'
      ? { bg: 'bg-loss-bg text-loss', d: 'M12 5v14M19 12l-7 7-7-7' }
      : { bg: 'bg-brand-50 text-brand-700', d: 'M4 9h14l-4-4M20 15H6l4 4' }
  return (
    <span aria-hidden="true" className={`grid size-8 place-items-center rounded-full ${look.bg}`}>
      <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
        <path d={look.d} />
      </svg>
    </span>
  )
}
