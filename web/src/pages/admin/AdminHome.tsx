import { useState, type FormEvent } from 'react'
import { useMe } from '../../auth/useMe'
import { payIn, type PayInResult } from '../../api/admin'
import { ApiError, errorText } from '../../api/client'
import { nairaPattern } from '../../api/money'
import { Alert, Field } from '../../components/ui'
import { SignOutButton } from '../SignOutButton'

export default function AdminHome() {
  const { data: user } = useMe()
  if (!user) return null
  return (
    <main className="min-h-screen bg-slate-100">
      <header className="flex items-center justify-between bg-slate-900 px-4 py-3 text-white sm:px-8">
        <p className="text-lg font-bold">PaySplit Admin</p>
        <SignOutButton to="/admin/login" />
      </header>
      <div className="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-8">
        <h1 className="text-2xl font-semibold text-slate-900">Admin dashboard</h1>
        <p className="text-slate-600">Signed in as {user.email}.</p>
        <PayInForm />
      </div>
    </main>
  )
}

// PayInForm simulates an employer paying salary into a verified customer's
// account (FR-32). The server checks eligibility and records it through the
// same webhook path as real money.
function PayInForm() {
  const [email, setEmail] = useState('')
  const [amount, setAmount] = useState('')
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState<(PayInResult & { amount: string }) | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const local: Record<string, string> = {}
    if (!email.trim()) local.email = "Enter the customer's email"
    if (!nairaPattern.test(amount)) local.amount = 'Enter an amount like 250000 or 250000.50'
    setFields(local)
    setError(null)
    setDone(null)
    if (Object.keys(local).length) return
    setBusy(true)
    try {
      setDone({ ...(await payIn(email.trim(), amount)), amount })
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="pay-in" className="max-w-xl rounded-xl bg-white p-6 shadow-sm ring-1 ring-slate-200">
      <h2 id="pay-in" className="text-lg font-semibold text-slate-900">Simulate a salary payment</h2>
      <p className="mt-1 mb-4 text-sm text-slate-600">
        Sandbox only: pays into a verified customer's salary account as if their employer sent it.
      </p>
      {error && <Alert>{error}</Alert>}
      {done && (
        <p role="status" className="mb-4 rounded-md bg-emerald-50 p-3 text-sm text-emerald-900">
          {done.outcome === 'credited' ? `₦${done.amount} paid in.` : `Not credited (${done.outcome}).`} Reference {done.reference}
        </p>
      )}
      <form noValidate onSubmit={submit}>
        <Field label="Customer email" name="customerEmail" type="email" value={email} error={fields.email}
          onChange={(e) => setEmail(e.target.value)} />
        <Field label="Amount (₦)" name="payInAmount" inputMode="decimal" value={amount} error={fields.amount}
          placeholder="250000" onChange={(e) => setAmount(e.target.value)} />
        <button type="submit" disabled={busy}
          className="rounded-md bg-slate-900 px-4 py-2 font-medium text-white hover:bg-slate-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-slate-600 focus-visible:ring-offset-2 disabled:opacity-60">
          {busy ? 'Paying in…' : 'Pay in salary'}
        </button>
      </form>
    </section>
  )
}
