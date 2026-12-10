import { useState } from 'react'
import { Link, Navigate } from 'react-router'
import { useKyc } from '../../api/kyc'
import { AuthLayout, authButton, ModalActions, ModalBody } from '../../components/ui'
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

  if (isPending) return <p role="status" className="p-8 text-center text-label">Loading…</p>
  if (isError) return <p role="alert" className="p-8 text-center text-loss">Couldn't load your verification. Refresh to try again.</p>

  if (kyc.nextStep === 'done') return passed ? <ResultStep kyc={kyc} /> : <Navigate to="/dashboard" replace />
  if (kyc.nextStep === 'support') {
    return (
      <AuthLayout title="We couldn't verify you">
        <ModalBody>
          <p className="text-center text-label">
            You've used all your verification attempts, so we can't verify your identity online.
            Please contact PaySplit support to continue.
          </p>
        </ModalBody>
        <ModalActions><Link to="/dashboard" className={authButton}>Back to dashboard</Link></ModalActions>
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
