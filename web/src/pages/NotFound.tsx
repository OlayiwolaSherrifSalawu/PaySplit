import { Link } from 'react-router'
import { AuthLayout, authButton, ModalActions, ModalFooterText, TextLink } from '../components/ui'

export default function NotFound() {
  return (
    <AuthLayout title="Page not found" subtitle="That page doesn't exist. The link may be old, or the address may have a typo.">
      <ModalActions>
        <Link to="/" className={authButton}>Go to the home page</Link>
        <ModalFooterText>Signed in? <TextLink to="/dashboard">Open your dashboard</TextLink></ModalFooterText>
      </ModalActions>
    </AuthLayout>
  )
}
