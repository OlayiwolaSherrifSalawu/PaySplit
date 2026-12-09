import { useEffect, useState } from 'react'
import { useLocation } from 'react-router'
import { resendVerification } from '../api/auth'
import { errorText } from '../api/client'
import { Alert, AuthLayout, Notice, TextLink } from '../components/ui'

// Seconds to wait between resends. The server rate-limits as well; this
// just stops people pressing the button again before the email can arrive.
const cooldown = 60

export default function CheckEmail() {
  const email = (useLocation().state as { email?: string } | null)?.email
  const [wait, setWait] = useState(0)
  const [notice, setNotice] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (wait <= 0) return
    const t = setTimeout(() => setWait(wait - 1), 1000)
    return () => clearTimeout(t)
  }, [wait])

  const resend = async () => {
    if (!email) return
    setBusy(true)
    setError(null)
    try {
      setNotice((await resendVerification(email)).message)
      setWait(cooldown)
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthLayout title="Check your email">
      <p className="text-label">
        We've sent a verification link{email ? <> to <strong className="text-ink">{email}</strong></> : null}. It expires in 24 hours.
      </p>
      <p className="mt-2 text-sm text-label">Open it on this device to finish creating your account.</p>
      <div className="mt-6">
        {notice && <Notice>{notice}</Notice>}
        {error && <Alert>{error}</Alert>}
        {email ? (
          <button type="button" onClick={resend} disabled={busy || wait > 0}
            className="h-12 w-full rounded-xl border border-line bg-white px-4 font-medium text-ink hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:text-muted">
            {busy ? 'Sending…' : wait > 0 ? `Resend email in ${wait}s` : 'Resend email'}
          </button>
        ) : (
          <p className="text-sm text-label">Didn't get it? <TextLink to="/login">Sign in</TextLink> to request a new link.</p>
        )}
      </div>
      <p className="mt-6 text-sm text-label">
        Not in your inbox? Check spam or promotions. Wrong address? <TextLink to="/register">Create the account again</TextLink>.
      </p>
    </AuthLayout>
  )
}
