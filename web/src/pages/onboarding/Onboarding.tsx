import { useState } from 'react'
import { Navigate } from 'react-router'
import { useKyc } from '../../api/kyc'
import { AuthLayout, TextLink } from '../../components/ui'
import ProfileStep from './ProfileStep'
import IdentityStep from './IdentityStep'
import SelfieStep from './SelfieStep'

const steps = { profile: 1, identity: 2, selfie: 3 } as const

// Onboarding shows whichever step the SERVER says is next, so a customer
// who closes the tab resumes exactly where they left off (FR-02).
export default function Onboarding() {
  const { data: kyc, isPending, isError } = useKyc()
  // The full ID number is never sent back by the server (only the last 4),
  // so we keep what was typed for the selfie step. After a reload it's gone
  // and the selfie step asks for it again.
  const [idNumber, setIdNumber] = useState<string | undefined>()

  if (isPending) return <p role="status" className="p-8 text-center text-slate-600">Loading…</p>
  if (isError) return <p role="alert" className="p-8 text-center text-red-700">Couldn't load your verification. Refresh to try again.</p>

  if (kyc.nextStep === 'done') return <Navigate to="/dashboard" replace />
  if (kyc.nextStep === 'support') {
    return (
      <AuthLayout title="We couldn't verify you">
        <p className="mb-4 text-slate-700">
          You've used all your verification attempts, so we can't verify your identity online.
          Please contact PaySplit support to continue.
        </p>
        <TextLink to="/dashboard">Back to dashboard</TextLink>
      </AuthLayout>
    )
  }

  const step = steps[kyc.nextStep]
  return (
    <>
      <p className="sr-only" aria-live="polite">Step {step} of 3</p>
      {kyc.nextStep === 'profile' && <ProfileStep step={step} />}
      {kyc.nextStep === 'identity' && <IdentityStep step={step} kyc={kyc} onVerified={setIdNumber} />}
      {kyc.nextStep === 'selfie' && <SelfieStep step={step} kyc={kyc} idNumber={idNumber} />}
    </>
  )
}
