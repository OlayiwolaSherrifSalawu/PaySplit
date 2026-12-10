import { useState, type FormEvent, type ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { errorText } from '../api/client'
import { ordinal } from '../api/money'
import { setSalaryDay, useSalarySchedule } from '../api/salary'
import { Modal } from '../components/Modal'
import { Alert, authButton, SelectField } from '../components/ui'
import { NewWallet } from './Wallets'
import { NewBeneficiary } from './Beneficiaries'
import { RuleForm, type Said } from './Splits'

// SetupChecklist is the Figma "Configure your Salary Partitions" wizard:
// payday, a first wallet, a first beneficiary, then a first split rule.
// Each step is the real form from its own page, so the same checks and
// API calls apply; the wizard only puts them in order. Every step but the
// rule can be skipped: a rule needs only one destination.
const steps = [
  { label: 'Income', hint: 'Salary Info', icon: 'M4 8h16v11H4zM9 8V6a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2M4 13h16' },
  { label: 'Wallets', hint: 'Savings Pocket', icon: 'M5 9a7 7 0 0 1 14 0v8a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2zM12 10v5M10 12.5h4' },
  { label: 'Recipients', hint: 'Beneficiary', icon: 'M7 4h7l4 4v12H7zM10 12h5M10 15h3' },
  { label: 'Rules', hint: 'Split Strategy', icon: 'M12 5a2 2 0 1 0 0 .1M5 17a2 2 0 1 0 0 .1M19 17a2 2 0 1 0 0 .1M8 7.5 6 14M16 7.5l2 6.5M7.5 18h9' },
]

export function SetupChecklist({ onClose }: { onClose: () => void }) {
  const [step, setStep] = useState(0)
  const [said, setSaid] = useState<Said | null>(null)
  const next = () => setStep((s) => Math.min(s + 1, steps.length - 1))
  const back = () => setStep((s) => Math.max(s - 1, 0))
  return (
    <Modal title="Configure your Salary Partitions" width="max-w-[600px]" onClose={onClose}
      subtitle="Complete 4 steps to activate automatic salary splitting.">
      <ol aria-label="Setup checklist steps" className="flex items-start justify-between px-6 pb-4">
        {steps.map((s, i) => (
          <li key={s.label} aria-current={i === step ? 'step' : undefined} className="relative flex flex-1 flex-col items-center text-center">
            {i > 0 && <span aria-hidden="true" className={`absolute right-1/2 top-6 h-0.5 w-full -translate-y-1/2 ${i <= step ? 'bg-cta' : 'bg-line'}`} />}
            <span aria-hidden="true" className={`relative grid size-12 place-items-center rounded-xl border ${i <= step ? 'border-transparent bg-[#d6edfd] text-cta' : 'border-line bg-white text-label'}`}>
              <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"><path d={s.icon} /></svg>
            </span>
            <span className="mt-2 text-base text-ink">{s.label}</span>
            <span className="text-xs text-label">{s.hint}<span className="sr-only">{i < step ? ' (done)' : ''}</span></span>
          </li>
        ))}
      </ol>
      {said ? (
        <div className="px-6 pb-6">
          <p role="status" className="rounded-xl bg-amber-50 p-3 text-sm text-amber-900">{said.text}</p>
          <button type="button" onClick={onClose} className={`mt-4 ${authButton}`}>Go to dashboard</button>
        </div>
      ) : step === 0 ? (
        <Income onNext={next} />
      ) : (
        <>
          <div className="flex items-center justify-between px-6">
            <button type="button" onClick={back}
              className="rounded-lg py-1 text-sm text-label hover:text-ink focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
              <span aria-hidden="true">‹ </span>Go Back
            </button>
            {step < steps.length - 1 && (
              <button type="button" onClick={next}
                className="rounded-lg py-1 text-sm text-cta hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
                Skip<span aria-hidden="true"> ›</span>
              </button>
            )}
          </div>
          {step === 1 && (
            <Section title="Create First Wallet">
              <NewWallet wizard onDone={next} />
            </Section>
          )}
          {step === 2 && (
            <Section title="Create First Recipient/Beneficiary">
              <NewBeneficiary wizard onDone={next} />
            </Section>
          )}
          {step === 3 && (
            <Section title="Create First Split Rule">
              <RuleForm linked="" submitLabel="Complete Setup & Launch Dashboard"
                onDone={(s) => (s && s.tone === 'warn' ? setSaid(s) : onClose())} />
            </Section>
          )}
        </>
      )}
    </Modal>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-labelledby="setup-step" className="pt-2">
      <h3 id="setup-step" className="px-6 pb-3 text-lg text-ink">{title}</h3>
      {children}
    </section>
  )
}

// Income is the Figma's "Salary Income Source". PaySplit stores only the
// payday (FR-08): the salary amount comes from each payment that arrives,
// so the Figma's employer and amount fields are left out.
function Income({ onNext }: { onNext: () => void }) {
  const queryClient = useQueryClient()
  const { data: schedule } = useSalarySchedule()
  const [picked, setPicked] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const day = picked ?? (schedule?.day ? String(schedule.day) : '')

  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (!day) {
      setError('Choose the day your salary usually arrives, or skip for now')
      return
    }
    setBusy(true)
    setError(null)
    try {
      queryClient.setQueryData(['salary-schedule'], await setSalaryDay(Number(day)))
      onNext()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <form noValidate onSubmit={save} aria-labelledby="income-title">
      <div className="px-6">
        <h3 id="income-title" className="pb-3 text-lg text-ink">Salary Income Source</h3>
        {error && <Alert>{error}</Alert>}
        <SelectField label="Expected Payday Day of Month" name="setupPayday" value={day} data-autofocus
          onChange={(e) => setPicked(e.target.value)}>
          <option value="">Choose…</option>
          {Array.from({ length: 31 }, (_, i) => i + 1).map((d) => <option key={d} value={d}>{ordinal(d)}</option>)}
        </SelectField>
        <p className="-mt-2 text-sm text-label">We use it to tell you if a salary is late. The amount comes from each payment that arrives.</p>
      </div>
      <div className="mt-2 grid grid-cols-2 gap-3 border-t border-line px-6 pb-6 pt-6">
        <button type="button" onClick={onNext} disabled={busy}
          className="h-[60px] rounded-xl border border-field bg-white font-medium text-field-label hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
          Skip
        </button>
        <button type="submit" disabled={busy} className={authButton}>{busy ? 'Saving…' : 'Next'}</button>
      </div>
    </form>
  )
}
