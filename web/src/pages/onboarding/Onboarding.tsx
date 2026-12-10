import { useState } from 'react'
import { Link, Navigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { errorText } from '../../api/client'
import { requestReview, useKyc } from '../../api/kyc'
import { Alert, AuthLayout, authButton, ModalActions, ModalBody, TextLink } from '../../components/ui'
import ProfileStep from './ProfileStep'
import IdentityStep from './IdentityStep'
import SelfieStep from './SelfieStep'
import ResultStep from './ResultStep'

// Onboarding shows whichever step the SERVER says is next, so a customer
// who closes the tab resumes exactly where they left off (FR-02).
export default function Onboarding() {
  const { data: kyc, isPending, isError } = useKyc()
  // The full ID number is never sent back by the server (only the last 4),
  // so we keep what was typed for the selfie step. After a reload it's gone
  // and the selfie step asks for it again.
  const [idNumber, setIdNumber] = useState<string | undefined>()
  // Set when the selfie passes in this visit, so the result step shows
  // before the dashboard.
  const [passed, setPassed] = useState(false)

  const queryClient = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const askForReview = async () => {
    setBusy(true)
    setError(null)
    try {
      queryClient.setQueryData(['kyc'], await requestReview())
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  if (isPending) return <p role="status" className="p-8 text-center text-label">Loading…</p>
  if (isError) return <p role="alert" className="p-8 text-center text-loss">Couldn't load your verification. Refresh to try again.</p>

  if (kyc.nextStep === 'done') return passed ? <ResultStep kyc={kyc} /> : <Navigate to="/dashboard" replace />
  if (kyc.nextStep === 'wait') {
    return (
      <AuthLayout title="Your verification is under review">
        <ModalBody><p className="text-center text-label">Our team is looking at it. We'll email you when there's an answer.</p></ModalBody>
        <ModalActions><Link to="/dashboard" className={authButton}>Back to dashboard</Link></ModalActions>
      </AuthLayout>
    )
  }
  if (kyc.nextStep === 'support') {
    return (
      <AuthLayout title="We couldn't verify you">
        <ModalBody>
          <p className="text-center text-label">
            You've used all your verification attempts, so we can't verify your identity online.
            If you think this is wrong, ask us to review it.
          </p>
          {error && <div className="mt-4"><Alert>{error}</Alert></div>}
        </ModalBody>
        <ModalActions>
          <button type="button" disabled={busy} onClick={askForReview} className={authButton}>{busy ? 'Please wait…' : 'Ask for a review'}</button>
          <TextLink to="/dashboard">Back to dashboard</TextLink>
        </ModalActions>
      </AuthLayout>
    )
  }

  return (
    <>
      {kyc.nextStep === 'profile' && <ProfileStep />}
      {kyc.nextStep === 'identity' && <IdentityStep kyc={kyc} onVerified={setIdNumber} />}
      {kyc.nextStep === 'selfie' && <SelfieStep kyc={kyc} idNumber={idNumber} onPassed={() => setPassed(true)} />}
    </>
  )
}
