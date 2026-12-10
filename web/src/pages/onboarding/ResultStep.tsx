import { Link, useNavigate } from 'react-router'
import type { KycView } from '../../api/kyc'
import { Modal } from '../../components/Modal'
import { authButton } from '../../components/ui'
import { KycFrame } from './KycFrame'

// ResultStep is the Figma's "Identity Approved" modal over the last KYC
// step. It shows once, right after the selfie passes; coming back to
// /onboarding later goes straight to the dashboard. Its button opens the
// setup checklist on the dashboard; closing it goes to the dashboard.
export default function ResultStep({ kyc }: { kyc: KycView }) {
  const navigate = useNavigate()
  const idName = kyc.idType === 'bvn' ? 'BVN' : 'NIN'
  return (
    <KycFrame step={4} title="Verification Result" subtitle="Your identity checks are complete."
      note="Your salary account is being set up. It appears on your dashboard shortly.">
      <Modal title="Identity Approved" width="max-w-[420px]" onClose={() => navigate('/dashboard')}
        icon={<ApprovedIcon />}
        subtitle={`Your ${idName} and liveness check have been authenticated by the provider.`}>
        <div className="border-t border-line p-6">
          <Link to="/dashboard?setup=1" className={authButton}>Continue to Setup Checklist</Link>
        </div>
      </Modal>
    </KycFrame>
  )
}

function ApprovedIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 96 96" className="mx-auto mb-6 size-24">
      <defs>
        <linearGradient id="approved" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#05090d" />
          <stop offset="1" stopColor="#33a7f5" />
        </linearGradient>
      </defs>
      <circle cx="48" cy="48" r="46" fill="url(#approved)" />
      <path d="M31 49l11 11 23-24" fill="none" stroke="#fff" strokeWidth="9" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}
