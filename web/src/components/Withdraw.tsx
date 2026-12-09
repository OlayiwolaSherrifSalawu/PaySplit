import { useState, type FormEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { nairaPattern, nairaPreview } from '../api/money'
import { withdrawWallet, type Wallet } from '../api/wallets'
import { primaryButton, quietButton } from './AppShell'
import { Field } from './ui'

// Withdraw asks for the amount, then shows a review with the fee before any
// money moves (FR-11). The request ID is made when the review opens and
// reused if the customer retries after an error, so the server moves the
// money at most once. The server checks the balance under a lock; this only
// catches typing mistakes.
export function Withdraw({ wallet: w }: { wallet: Wallet }) {
  const queryClient = useQueryClient()
  const [amount, setAmount] = useState('')
  const [fieldError, setFieldError] = useState<string | undefined>()
  const [review, setReview] = useState<{ amount: string; requestId: string } | null>(null)
  const [reviewError, setReviewError] = useState<string | null>(null)
  const [done, setDone] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const open = (e: FormEvent) => {
    e.preventDefault()
    setDone(null)
    if (!nairaPattern.test(amount)) {
      setFieldError('Enter an amount like 5000 or 5000.50')
      return
    }
    setFieldError(undefined)
    setReviewError(null)
    setReview({ amount, requestId: crypto.randomUUID() })
  }

  const confirm = async () => {
    if (!review) return
    setBusy(true)
    setReviewError(null)
    try {
      await withdrawWallet(w.id, review.amount, review.requestId)
      setDone(`₦${review.amount} moved to your salary account.`)
      setAmount('')
      setReview(null)
      await Promise.all(['wallets', 'salary-account', 'transactions'].map((k) => queryClient.invalidateQueries({ queryKey: [k] })))
    } catch (err) {
      if (err instanceof ApiError && err.fields?.amount) {
        setFieldError(err.fields.amount)
        setReview(null)
      } else {
        setReviewError(errorText(err))
      }
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="mt-3">
      <form noValidate onSubmit={open} className="flex flex-wrap items-start gap-2">
        <div className="min-w-48 flex-1">
          <Field label="Amount to move to salary (₦)" name={`withdraw-${w.id}`} inputMode="decimal" value={amount} hint={nairaPreview(amount) ?? undefined}
            error={fieldError} disabled={!!review} onChange={(e) => setAmount(e.target.value)} />
        </div>
        {!review && <button type="submit" className={`mt-6 ${quietButton}`}>Move to salary</button>}
      </form>
      {review && (
        <div role="group" aria-labelledby={`review-move-${w.id}`} className="rounded-2xl border border-line bg-white p-3">
          <p id={`review-move-${w.id}`} className="font-medium text-ink">Review move</p>
          <p className="mt-1 text-sm text-label">Move ₦{review.amount} from {w.name} to your salary account. Fee: ₦0.00</p>
          {reviewError && <p role="alert" className="mt-2 text-sm text-loss">{reviewError}</p>}
          <div className="mt-3 flex flex-wrap gap-2">
            <button type="button" disabled={busy} className={primaryButton} onClick={confirm}>{busy ? 'Moving…' : 'Confirm move'}</button>
            <button type="button" disabled={busy} className={quietButton} onClick={() => setReview(null)}>Cancel</button>
          </div>
        </div>
      )}
      {done && <p role="status" className="mt-2 text-sm text-brand-800">{done}</p>}
    </div>
  )
}
