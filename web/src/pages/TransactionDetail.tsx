import type { ReactNode } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError } from '../api/client'
import { formatPaidAt } from '../api/money'
import { receiptFile, receiptUrl, signedAmount, statusText, txTypeLabel, useTransaction } from '../api/transactions'
import { AppShell, card, quietButton } from '../components/AppShell'
import { ShareButton } from '../components/ShareButton'
import { Alert } from '../components/ui'

// TransactionDetail (FR-22): everything known about one movement, the
// receipt once it has succeeded, and what to do when it failed.
export default function TransactionDetail() {
  const { id = '' } = useParams()
  const { data: tx, isPending, error } = useTransaction(id)
  const notFound = error instanceof ApiError && error.status === 404

  return (
    <AppShell>
      <p className="text-sm">
        <Link to="/transactions" className="text-slate-700 underline">Back to transactions</Link>
      </p>
      {isPending && <p role="status" className="text-sm text-slate-600">Loading…</p>}
      {notFound && <p className="text-sm text-slate-700">We couldn't find that transaction.</p>}
      {error && !notFound && <p role="alert" className="text-sm text-red-700">Couldn't load this transaction. Refresh to try again.</p>}
      {tx && (
        <>
          <div>
            <h1 className="text-2xl font-semibold text-slate-900">{tx.description}</h1>
            <p className="mt-1 text-3xl font-semibold tabular-nums text-slate-900">{signedAmount(tx)}</p>
          </div>
          {tx.nextStep && <Alert>{tx.nextStep}</Alert>}
          <section aria-label="Details" className={card}>
            <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
              <Item label="Status">{statusText(tx)}</Item>
              <Item label="Type">{txTypeLabel[tx.type]}</Item>
              <Item label="Date">{formatPaidAt(tx.createdAt)}</Item>
              <Item label="Reference"><span className="break-all">{tx.reference}</span></Item>
              <Item label="From">{tx.source}</Item>
              <Item label="To">{tx.destination}</Item>
              <Item label="Fee">₦{tx.fee}</Item>
              <Item label="Provider reference">{tx.providerReference}</Item>
              <Item label="Failure reason">{tx.failureReason}</Item>
              <Item label="Split run">{tx.trigger === 'auto' ? 'Automatic, when salary arrived' : tx.trigger === 'manual' ? 'Run now' : ''}</Item>
              <Item label="Send attempts">{tx.attempts > 1 ? String(tx.attempts) : ''}</Item>
              <Item label="Last attempt">{tx.lastAttemptAt && tx.attempts > 1 ? formatPaidAt(tx.lastAttemptAt) : ''}</Item>
            </dl>
            <div className="mt-4 flex flex-wrap gap-2">
              {tx.receiptAvailable && (
                <>
                  <a href={receiptUrl(tx.id)} download className={quietButton}>Download receipt</a>
                  <ShareButton label="Share receipt" title="PaySplit receipt" file={() => receiptFile(tx)} />
                </>
              )}
              {tx.executionId && <Link to="/splits" className={quietButton}>See the split run</Link>}
            </div>
          </section>
        </>
      )}
    </AppShell>
  )
}

// Item is one label and value; an empty value is left out entirely.
function Item({ label, children }: { label: string; children: ReactNode }) {
  if (children === '' || children === null || children === undefined) return null
  return (
    <div>
      <dt className="text-slate-500">{label}</dt>
      <dd className="text-slate-900">{children}</dd>
    </div>
  )
}
