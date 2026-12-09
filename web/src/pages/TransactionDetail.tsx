import type { ReactNode } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError } from '../api/client'
import { formatPaidAt } from '../api/money'
import { receiptFile, receiptUrl, signedAmount, statusText, txTypeLabel, useTransaction } from '../api/transactions'
import { AppShell, card, Pill, quietButton, tintCard } from '../components/AppShell'
import { ShareButton } from '../components/ShareButton'
import { Alert } from '../components/ui'

// TransactionDetail (FR-22): everything known about one movement, the
// receipt once it has succeeded, and what to do when it failed.
export default function TransactionDetail() {
  const { id = '' } = useParams()
  const { data: tx, isPending, error } = useTransaction(id)
  const notFound = error instanceof ApiError && error.status === 404

  return (
    <AppShell width="narrow">
      <div className="space-y-6">
      <nav aria-label="Breadcrumb">
        <ol className="flex items-center gap-2 text-sm">
          <li><Link to="/transactions" className="font-medium text-brand-700 hover:underline">Transactions</Link></li>
          <li aria-hidden="true" className="text-[#bec2cc]">/</li>
          <li aria-current="page" className="text-muted">Details</li>
        </ol>
      </nav>
      {isPending && <p role="status" className="text-sm text-label">Loading…</p>}
      {notFound && <p className="text-sm text-label">We couldn't find that transaction.</p>}
      {error && !notFound && <p role="alert" className="text-sm text-loss">Couldn't load this transaction. Refresh to try again.</p>}
      {tx && (
        <>
          <div className={`${tintCard} text-center`}>
            <h1 className="text-lg font-medium text-label">{tx.description}</h1>
            <p className={`mt-2 text-4xl font-semibold tabular-nums ${tx.direction === 'in' ? 'text-gain' : tx.direction === 'out' ? 'text-loss' : 'text-ink'}`}>
              {signedAmount(tx)}
            </p>
            <p className="mt-3"><Pill tone={tx.status === 'successful' ? 'gain' : tx.status === 'pending' ? 'wait' : 'loss'}>{statusText(tx)}</Pill></p>
          </div>
          {tx.nextStep && <Alert>{tx.nextStep}</Alert>}
          <section aria-label="Details" className={card}>
            <dl className="grid gap-x-6 gap-y-4 text-sm sm:grid-cols-2">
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
            <div className="mt-6 flex flex-wrap gap-2 border-t border-line pt-4">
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
      </div>
    </AppShell>
  )
}

// Item is one label and value; an empty value is left out entirely.
function Item({ label, children }: { label: string; children: ReactNode }) {
  if (children === '' || children === null || children === undefined) return null
  return (
    <div>
      <dt className="text-muted">{label}</dt>
      <dd className="mt-0.5 font-medium text-ink">{children}</dd>
    </div>
  )
}
