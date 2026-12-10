import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { AppShell, PageHeader } from '../../components/AppShell'
import idCard from '../../assets/kyc/id-card.png'

const kycSteps = ['Profile Basics', 'Identity Verification', 'Biometrics Liveness', 'Verification Result'] as const

// KycFrame is the Figma "Complete KYC" screen (node 6096:31261): the app
// header, a left panel with the steps and a note about the current one,
// and the current step's form in a card on the right.
//
// The server decides which step is next (so a customer resumes where they
// left off), so there is no going back: "Previous" is shown as in the
// design but is never active. The design's "Skip step" becomes "Do this
// later", because leaving doesn't skip anything; the step waits.
export function KycFrame({ step, title, subtitle, note, children }: {
  step: 1 | 2 | 3 | 4
  title: string
  subtitle: ReactNode
  note: ReactNode
  children: ReactNode
}) {
  return (
    <AppShell>
      <PageHeader title="Complete KYC" crumbs={[{ to: '/dashboard', label: 'Dashboard' }, { label: 'Onboarding' }]} />
      <div className="mt-6 grid gap-4 rounded-[30px] border border-line bg-white p-3 sm:p-4 lg:grid-cols-[minmax(0,478px)_minmax(0,1fr)]">
        <aside className="flex flex-col items-center rounded-[20px] bg-gradient-to-b from-[#e8f5fe] via-[#f5fbff] to-white px-6 py-6 text-center lg:py-8 lg:pb-16">
          <img src={idCard} alt="" width={100} height={124} className="hidden h-[124px] w-[100px] lg:block" />
          <ol aria-label="Verification steps" className="flex flex-col items-center gap-5 lg:mt-16">
            {kycSteps.map((name, i) => {
              const n = i + 1
              const state = n < step ? 'done' : n === step ? 'current' : 'todo'
              return (
                <li key={name} aria-current={state === 'current' ? 'step' : undefined} className="flex flex-col items-center gap-1.5">
                  <StepIcon state={state} />
                  <span className={`text-lg sm:text-xl ${state === 'current' ? 'text-cta' : 'text-[#8a8f98]'}`}>
                    {name}{state === 'done' && <span className="sr-only"> (done)</span>}
                  </span>
                </li>
              )
            })}
          </ol>
          <p className="mt-6 max-w-[310px] text-base text-ink lg:mt-14">{note}</p>
        </aside>

        <section aria-labelledby="kyc-step-title" className="flex flex-col rounded-[20px] border border-line bg-[#f7f7f7] p-2">
          {step < 4 && (
            <div className="flex items-center justify-between px-4 py-3 text-base sm:px-5">
              <span aria-disabled="true" className="flex items-center gap-2 text-[#8a8f98]">
                <Chevron flip /> Previous<span className="sr-only"> (not available: steps are done in order)</span>
              </span>
              <Link to="/dashboard" className="flex items-center gap-2 rounded-lg text-cta hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
                Do this later <Chevron />
              </Link>
            </div>
          )}
          <div className="flex flex-1 flex-col rounded-[20px] border border-line bg-white px-5 py-8 sm:px-10 sm:py-12 lg:px-16 lg:py-16">
            <h2 id="kyc-step-title" className="text-[28px] font-medium leading-tight text-ink">{title}</h2>
            <p className="mt-1 text-lg text-label">{subtitle}</p>
            <div className="mt-8 flex flex-1 flex-col lg:mt-10">{children}</div>
          </div>
        </section>
      </div>
    </AppShell>
  )
}

// StepIcon: a dark tick for a finished step, blue for the current one, an
// outline for the ones to come (as the Figma frames).
function StepIcon({ state }: { state: 'done' | 'current' | 'todo' }) {
  return state !== 'todo' ? (
    <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" className="size-6">
      <circle cx="12" cy="12" r="11" fill={state === 'done' ? '#1b1b1b' : '#33a7f5'} />
      <path d="M7.5 12.2l3 3 6-6.2" fill="none" stroke="#fff" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  ) : (
    <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" className="size-6">
      <circle cx="12" cy="12" r="10.5" fill="none" stroke="#8a8f98" strokeWidth="1.3" />
      <path d="M7.5 12.2l3 3 6-6.2" fill="none" stroke="#8a8f98" strokeWidth="1.3" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

function Chevron({ flip = false }: { flip?: boolean }) {
  return (
    <svg aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" className={`size-4 ${flip ? 'rotate-180' : ''}`}>
      <path d="M6 3.5L10.5 8 6 12.5" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}
