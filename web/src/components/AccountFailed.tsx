import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { errorText } from '../api/client'
import { retrySalaryAccount } from '../api/money'
import { quietButton } from './AppShell'

// AccountFailed is shown when the provider couldn't make the customer's
// salary account after every automatic try (FR-07): what happened, and
// what to do next.
export function AccountFailed() {
  const queryClient = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const retry = async () => {
    setBusy(true)
    setError(null)
    try {
      queryClient.setQueryData(['salary-account'], await retrySalaryAccount())
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  return (
    <div className="mt-3 text-sm text-label">
      <p className="font-medium text-loss">We couldn't set up your salary account</p>
      <p>Try again, or contact PaySplit support if it keeps happening.</p>
      {error && <p role="alert" className="mt-1 text-loss">{error}</p>}
      <button type="button" disabled={busy} onClick={retry} className={`mt-3 ${quietButton}`}>{busy ? 'Trying…' : 'Try again'}</button>
    </div>
  )
}
