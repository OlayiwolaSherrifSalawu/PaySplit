import { Link } from 'react-router'
import { AuthLayout, authButton, TextLink } from '../components/ui'

export default function NotFound() {
  return (
    <AuthLayout title="Page not found">
      <p className="mb-6 text-label">That page doesn't exist. The link may be old, or the address may have a typo.</p>
      <Link to="/" className={authButton}>Go to the home page</Link>
      <p className="mt-4 text-center text-sm text-label">Signed in? <TextLink to="/dashboard">Open your dashboard</TextLink></p>
    </AuthLayout>
  )
}
