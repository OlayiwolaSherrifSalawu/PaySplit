import { useLocation } from 'react-router'
import { AuthLayout, TextLink } from '../components/ui'

export default function CheckEmail() {
  const email = (useLocation().state as { email?: string } | null)?.email
  return (
    <AuthLayout title="Check your email">
      <p className="text-slate-700">
        We've sent a verification link{email ? <> to <strong>{email}</strong></> : null}. It expires in 24 hours.
      </p>
      <p className="mt-4 text-sm text-slate-600">
        Didn't get it? Check spam, or <TextLink to="/login">sign in</TextLink> to request a new link.
      </p>
    </AuthLayout>
  )
}
