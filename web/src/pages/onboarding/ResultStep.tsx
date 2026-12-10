import { Link } from 'react-router'
import { authButton } from '../../components/ui'
import { KycFrame } from './KycFrame'

// ResultStep is the Figma's last step, "Verification Result". It shows once,
// right after the selfie passes; coming back to /onboarding later goes
// straight to the dashboard, as there is nothing left to do.
export default function ResultStep() {
  return (
    <KycFrame step={4} title="Verification Result" subtitle="Your identity checks are complete."
      note="Your salary account is being set up. It appears on your dashboard shortly.">
      <div role="status" className="flex flex-1 flex-col">
        <div className="flex items-center gap-3 rounded-2xl bg-gain-bg p-4">
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-8 shrink-0">
            <circle cx="12" cy="12" r="11" fill="#0f9523" />
            <path d="M7.5 12.2l3 3 6-6.2" fill="none" stroke="#fff" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
          <div>
            <p className="text-lg font-medium text-gain">You’re verified</p>
            <p className="text-sm text-ink">Your BVN or NIN and your selfie both passed.</p>
          </div>
        </div>
        <ul className="mt-6 space-y-2 text-base text-label">
          <li>Next, we set up your salary account. Give its details to your employer.</li>
          <li>Then create wallets and split rules, so each salary is shared out the moment it lands.</li>
        </ul>
      </div>
      <div className="mt-auto pt-8">
        <Link to="/dashboard" className={authButton}>Go to dashboard</Link>
      </div>
    </KycFrame>
  )
}
