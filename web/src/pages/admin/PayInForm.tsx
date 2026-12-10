import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { payIn, useAdminRules } from '../../api/admin'
import { ApiError, errorText } from '../../api/client'
import { nairaPattern, nairaPreview } from '../../api/money'
import { amountText } from '../../api/splits'
import { Modal } from '../../components/Modal'
import { Alert, authButton, Field } from '../../components/ui'

// PayInModal is the Figma "Pay salary" dialog (FR-32): a sandbox salary
// for one eligible customer, through the same webhook path as real money.
// It lists the rules that will run, takes the amount, and opens the run.
// Only eligible customers get the button; the server checks again.
export function PayInModal({ user: u, onClose }: { user: { id: string; name: string }; onClose: () => void }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { data: rules, isPending } = useAdminRules(u.id)
  const active = [...(rules ?? [])].filter((r) => r.status === 'active' && r.destinationActive).sort((a, b) => a.priority - b.priority)
  const [amount, setAmount] = useState('')
  const [fieldError, setFieldError] = useState<string | undefined>()
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (!nairaPattern.test(amount)) {
      setFieldError('Enter an amount like 250000 or 250000.50')
      return
    }
    setFieldError(undefined)
    setBusy(true)
    try {
      const res = await payIn(u.id, amount)
      await queryClient.invalidateQueries({ queryKey: ['admin'] })
      navigate(`/admin/pay-ins/${encodeURIComponent(res.id)}`)
    } catch (err) {
      if (err instanceof ApiError && err.fields?.amount) setFieldError(err.fields.amount)
      else setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Modal title="Pay salary" subtitle={`Sandbox only: pays into ${u.name}’s salary account as if their employer sent it.`} onClose={onClose}>
      <form noValidate aria-label={`Pay salary to ${u.name}`} onSubmit={submit}>
        <div className="px-6">
          {error && <Alert>{error}</Alert>}
          <Field label="Amount (₦)" name="payInAmount" inputMode="decimal" data-autofocus value={amount} error={fieldError}
            hint={nairaPreview(amount) ?? undefined} placeholder="e.g 250000" onChange={(e) => setAmount(e.target.value)} />
          <div className="mb-2 rounded-2xl bg-tray p-4">
            <h3 id="will-run" className="text-sm font-medium text-ink">Rules that will run</h3>
            {isPending ? <p role="status" className="mt-1 text-sm text-label">Loading…</p>
              : active.length === 0 ? <p className="mt-1 text-sm text-label">No active rules: the salary will stay in the salary account.</p> : (
                <ul aria-labelledby="will-run" className="mt-1 space-y-1 text-sm text-label">
                  {active.map((r) => <li key={r.id}>{r.priority}. {r.name} · {amountText(r)} to {r.destinationLabel}</li>)}
                </ul>
              )}
          </div>
        </div>
        <div className="mt-2 flex flex-col gap-3 border-t border-line px-6 pb-6 pt-6">
          <button type="submit" disabled={busy} className={authButton}>{busy ? 'Sending…' : 'Send salary'}</button>
          <button type="button" onClick={onClose}
            className="h-11 rounded-xl text-base font-medium text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
            Cancel
          </button>
        </div>
      </form>
    </Modal>
  )
}
