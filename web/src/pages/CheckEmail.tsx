import { useEffect, useState } from 'react'
import { useLocation } from 'react-router'
import { resendVerification } from '../api/auth'
import { errorText } from '../api/client'
import { Alert, AuthLayout, ModalActions, ModalBody, ModalFooterText, Notice, TextLink } from '../components/ui'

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
    <AuthLayout title="Check your email" subtitle="Open it on this device to finish creating your account">
      <ModalBody>
        <p className="text-center text-label">
          We've sent a verification link{email ? <> to <strong className="text-ink">{email}</strong></> : null}. It expires in 24 hours.
        </p>
        <p className="mt-4 text-center text-sm text-label">
          Not in your inbox? Check spam or promotions. Wrong address? <TextLink to="/register">Create the account again</TextLink>.
        </p>
      </ModalBody>
      <ModalActions>
        {notice && <div className="w-full"><Notice>{notice}</Notice></div>}
        {error && <div className="w-full"><Alert>{error}</Alert></div>}
        {email ? (
          <button type="button" onClick={resend} disabled={busy || wait > 0}
            className="h-[60px] w-full rounded-xl border border-field bg-white px-4 font-medium text-field-label shadow-[0px_1px_2px_0px_#1018280d] hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:text-muted">
            {busy ? 'Sending…' : wait > 0 ? `Resend email in ${wait}s` : 'Resend email'}
          </button>
        ) : (
          <ModalFooterText>Didn't get it? <TextLink to="/login">Sign in</TextLink> to request a new link.</ModalFooterText>
        )}
      </ModalActions>
    </AuthLayout>
  )
}
