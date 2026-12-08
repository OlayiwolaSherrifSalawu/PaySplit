import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { nairaPattern } from '../api/money'
import { archiveWallet, createWallet, useWallets, walletCategories, withdrawWallet, type Wallet } from '../api/wallets'
import { AppShell, card, primaryButton, quietButton } from '../components/AppShell'
import { Alert, Field, SelectField } from '../components/ui'

// Wallets (FR-09/10): named pots with an optional target. Creating them is
// allowed before verification; money moves into them from M4's splits.
export default function Wallets() {
  const { data: wallets, isPending, isError } = useWallets()
  return (
    <AppShell>
      <h1 className="text-2xl font-semibold text-slate-900">Wallets</h1>
      <NewWallet />
      <section aria-labelledby="your-wallets" className={card}>
        <h2 id="your-wallets" className="text-lg font-semibold text-slate-900">Your wallets</h2>
        {isPending && <p role="status" className="mt-2 text-sm text-slate-600">Loading…</p>}
        {isError && <p role="alert" className="mt-2 text-sm text-red-700">Couldn't load your wallets. Refresh to try again.</p>}
        {wallets?.length === 0 && <p className="mt-2 text-sm text-slate-600">No wallets yet. Create one above, like "Rent" or "Savings".</p>}
        <ul className="mt-2 divide-y divide-slate-100">
          {wallets?.map((w) => <WalletRow key={w.id} wallet={w} />)}
        </ul>
      </section>
    </AppShell>
  )
}

function NewWallet() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [category, setCategory] = useState('')
  const [target, setTarget] = useState('')
  const [description, setDescription] = useState('')
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  // save creates the wallet; with andRule it then opens Splits with this
  // wallet already chosen as the rule's destination (FR-09).
  const save = async (andRule: boolean) => {
    const local: Record<string, string> = {}
    if (!name.trim()) local.name = 'Give the wallet a name'
    if (!category) local.category = 'Choose a category'
    if (target && !nairaPattern.test(target)) local.target = 'Enter a target like 500000 or 500000.50, or leave it empty'
    setFields(local)
    setError(null)
    if (Object.keys(local).length) return
    setBusy(true)
    try {
      const w = await createWallet({ name, category, target, description })
      setName('')
      setCategory('')
      setTarget('')
      setDescription('')
      await queryClient.invalidateQueries({ queryKey: ['wallets'] })
      if (andRule) navigate(`/splits?destination=wallet:${encodeURIComponent(w.id)}`)
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    void save(false)
  }

  return (
    <section aria-labelledby="new-wallet" className={card}>
      <h2 id="new-wallet" className="mb-4 text-lg font-semibold text-slate-900">New wallet</h2>
      {error && <Alert>{error}</Alert>}
      <form noValidate onSubmit={submit} className="sm:grid sm:grid-cols-2 sm:gap-x-4">
        <Field label="Name" name="walletName" value={name} maxLength={40} error={fields.name}
          onChange={(e) => setName(e.target.value)} />
        <SelectField label="Category" name="walletCategory" value={category} error={fields.category}
          onChange={(e) => setCategory(e.target.value)}>
          <option value="">Choose…</option>
          {Object.entries(walletCategories).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </SelectField>
        <Field label="Target (₦, optional)" name="walletTarget" inputMode="decimal" value={target} error={fields.target}
          placeholder="500000" onChange={(e) => setTarget(e.target.value)} />
        <Field label="Description (optional)" name="walletDescription" value={description} maxLength={200}
          error={fields.description} onChange={(e) => setDescription(e.target.value)} />
        <div className="flex flex-wrap gap-2 sm:col-span-2">
          <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Saving…' : 'Save wallet'}</button>
          <button type="button" disabled={busy} className={quietButton} onClick={() => void save(true)}>
            Save and create split rule
          </button>
        </div>
      </form>
    </section>
  )
}

function WalletRow({ wallet: w }: { wallet: Wallet }) {
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const archive = async () => {
    setBusy(true)
    setError(null)
    try {
      await archiveWallet(w.id)
      await queryClient.invalidateQueries({ queryKey: ['wallets'] })
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <li className="py-4">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <p className="font-medium text-slate-900">
          {w.name} <span className="ml-1 text-sm font-normal text-slate-500">{walletCategories[w.category] ?? 'Other'}</span>
        </p>
        <p className="tabular-nums text-slate-900">₦{w.balance}</p>
      </div>
      {w.description && <p className="text-sm text-slate-600">{w.description}</p>}
      {w.targetKobo !== null && (
        <div className="mt-2">
          {/* A native <progress>: no inline styles, which our CSP forbids. */}
          <progress value={w.progressPercent} max={100} aria-label={`${w.name} progress towards target`}
            className="h-2 w-full overflow-hidden rounded-full [&::-moz-progress-bar]:bg-emerald-600 [&::-webkit-progress-bar]:bg-slate-100 [&::-webkit-progress-value]:bg-emerald-600" />
          <p className="mt-1 text-sm text-slate-600">{w.progressPercent}% of ₦{w.target}</p>
        </div>
      )}
      {error && <p role="alert" className="mt-2 text-sm text-red-700">{error}</p>}
      {w.balanceKobo > 0 && <Withdraw wallet={w} />}
      <button type="button" onClick={archive} disabled={busy} className={`mt-3 ${quietButton}`}>
        {busy ? 'Archiving…' : `Archive ${w.name}`}
      </button>
    </li>
  )
}

// Withdraw moves money back to the salary account (FR-11). The server
// checks the balance under a lock; this only catches typing mistakes.
// Withdraw asks for the amount, then shows a review with the fee before any
// money moves (FR-11). The request ID is made when the review opens and
// reused if the customer retries after an error, so the server moves the
// money at most once.
function Withdraw({ wallet: w }: { wallet: Wallet }) {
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
      await Promise.all(['wallets', 'salary-account'].map((k) => queryClient.invalidateQueries({ queryKey: [k] })))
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
          <Field label="Amount to move to salary (₦)" name={`withdraw-${w.id}`} inputMode="decimal" value={amount}
            error={fieldError} disabled={!!review} onChange={(e) => setAmount(e.target.value)} />
        </div>
        {!review && <button type="submit" className={`mt-6 ${quietButton}`}>Move to salary</button>}
      </form>
      {review && (
        <div role="group" aria-labelledby={`review-move-${w.id}`} className="rounded-md bg-slate-50 p-3">
          <p id={`review-move-${w.id}`} className="font-medium text-slate-900">Review move</p>
          <p className="mt-1 text-sm text-slate-700">Move ₦{review.amount} from {w.name} to your salary account. Fee: ₦0.00</p>
          {reviewError && <p role="alert" className="mt-2 text-sm text-red-700">{reviewError}</p>}
          <div className="mt-3 flex flex-wrap gap-2">
            <button type="button" disabled={busy} className={primaryButton} onClick={confirm}>{busy ? 'Moving…' : 'Confirm move'}</button>
            <button type="button" disabled={busy} className={quietButton} onClick={() => setReview(null)}>Cancel</button>
          </div>
        </div>
      )}
      {done && <p role="status" className="mt-2 text-sm text-emerald-800">{done}</p>}
    </div>
  )
}
