import { useEffect, useRef, useState } from 'react'
import { errorText } from '../api/client'
import { verifyEmail } from '../api/auth'
import { Alert, AuthLayout, Notice, TextLink } from '../components/ui'

// The email link opens this page; the page POSTs the token. A plain GET link
// that verified on load would be "clicked" by email scanners before the user.
export default function VerifyEmail() {
  const [token] = useState(() => new URLSearchParams(window.location.search).get('token'))
  const [state, setState] = useState<{ ok: boolean; text: string } | null>(() =>
    token ? null : { ok: false, text: 'This link is missing its token. Open the link from your email again.' },
  )
  const sent = useRef(false) // tokens are single-use: never POST twice (e.g. React StrictMode)

  useEffect(() => {
    // Remove the token from the address bar and browser history right away.
    window.history.replaceState(null, '', window.location.pathname)
    if (sent.current || !token) return
    sent.current = true
    verifyEmail(token)
      .then((r) => setState({ ok: true, text: r.message }))
      .catch((err) => setState({ ok: false, text: errorText(err) }))
  }, [token])

  return (
    <AuthLayout title="Verify your email">
      {!state && <p role="status" className="text-slate-600">Verifying…</p>}
      {state?.ok && <Notice>{state.text}</Notice>}
      {state && !state.ok && <Alert>{state.text}</Alert>}
      {state && <p className="text-sm"><TextLink to="/login">Go to sign in</TextLink></p>}
    </AuthLayout>
  )
}
