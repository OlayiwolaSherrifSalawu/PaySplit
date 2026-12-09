import type { InputHTMLAttributes, ReactNode, Ref, SelectHTMLAttributes } from 'react'
import { Link } from 'react-router'
import { Brand } from './AppShell'

// AuthLayout is the signed-out frame: the dark Figma landing background
// with the form in a white card.
export function AuthLayout({ title, children }: { title: string; children: ReactNode }) {
  return (
    <main className="min-h-screen bg-[radial-gradient(ellipse_at_bottom_left,#0c3a5e_0%,#0b0f14_55%,#050607_100%)] px-4 py-8 sm:py-12">
      <div className="mx-auto flex w-full max-w-md flex-col">
        <div className="mb-8 flex justify-center"><Brand to="/" light /></div>
        <div className="rounded-3xl bg-white p-6 shadow-2xl sm:p-8">
          <h1 className="mb-6 text-2xl font-semibold tracking-tight text-ink">{title}</h1>
          {children}
        </div>
        <p className="mt-6 text-center text-sm text-white/60">Automatic salary splits, recorded to the kobo.</p>
      </div>
    </main>
  )
}

type FieldProps = InputHTMLAttributes<HTMLInputElement> & {
  label: string
  name: string
  error?: string
  hint?: ReactNode
  ref?: Ref<HTMLInputElement>
}

// Field links its label, error and hint to the input (htmlFor / aria-describedby),
// so screen readers announce the error when the input is focused.
export function Field({ label, name, error, hint, ref, ...input }: FieldProps) {
  const errorId = `${name}-error`
  const hintId = `${name}-hint`
  const describedBy = [error ? errorId : null, hint ? hintId : null].filter(Boolean).join(' ') || undefined
  return (
    <div className="mb-4">
      <label htmlFor={name} className="mb-1.5 block text-sm font-medium text-ink">
        {label}
      </label>
      <input
        id={name}
        name={name}
        ref={ref}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className="h-12 w-full rounded-xl border border-line bg-white px-3.5 text-ink placeholder:text-muted focus:border-brand-500 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/40 aria-invalid:border-red-600"
        {...input}
      />
      {error && (
        <p id={errorId} className="mt-1 text-sm text-loss">
          {error}
        </p>
      )}
      {hint && (
        <div id={hintId} className="mt-1 text-sm text-label">
          {hint}
        </div>
      )}
    </div>
  )
}

export function SubmitButton({ busy, children }: { busy: boolean; children: ReactNode }) {
  return (
    <button
      type="submit"
      disabled={busy}
      className="h-12 w-full rounded-xl bg-brand-700 px-4 font-medium text-white hover:bg-brand-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2 disabled:opacity-60"
    >
      {busy ? 'Please wait…' : children}
    </button>
  )
}

export function Alert({ children }: { children: ReactNode }) {
  return (
    <p role="alert" className="mb-4 rounded-xl bg-loss-bg p-3 text-sm text-loss">
      {children}
    </p>
  )
}

export function Notice({ children }: { children: ReactNode }) {
  return (
    <p role="status" className="mb-4 rounded-xl bg-gain-bg p-3 text-sm text-gain">
      {children}
    </p>
  )
}

export function TextLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="font-medium text-brand-700 underline-offset-2 hover:underline">
      {children}
    </Link>
  )
}

type SelectFieldProps = SelectHTMLAttributes<HTMLSelectElement> & {
  label: string
  name: string
  error?: string
  children: ReactNode
  ref?: Ref<HTMLSelectElement>
}

// SelectField is Field for a <select>: same label, error and ARIA wiring.
export function SelectField({ label, name, error, children, ref, ...select }: SelectFieldProps) {
  const errorId = `${name}-error`
  return (
    <div className="mb-4">
      <label htmlFor={name} className="mb-1.5 block text-sm font-medium text-ink">
        {label}
      </label>
      <select
        id={name}
        name={name}
        ref={ref}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? errorId : undefined}
        className="h-12 w-full rounded-xl border border-line bg-white px-3.5 text-ink focus:border-brand-500 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/40 aria-invalid:border-red-600"
        {...select}
      >
        {children}
      </select>
      {error && (
        <p id={errorId} className="mt-1 text-sm text-loss">
          {error}
        </p>
      )}
    </div>
  )
}

const stepNames = ['Country and phone', 'Identity', 'Selfie']

// StepLabel shows where the customer is in verification: the step count in
// words, and the steps as a list with the current one marked.
export function StepLabel({ step, of }: { step: number; of: number }) {
  return (
    <div className="mb-6">
      <p className="text-sm font-medium text-muted">Step {step} of {of}</p>
      <ol aria-label="Verification steps" className="mt-3 grid grid-cols-3 gap-2">
        {stepNames.slice(0, of).map((name, i) => {
          const n = i + 1
          const state = n < step ? 'done' : n === step ? 'current' : 'todo'
          return (
            <li key={name} aria-current={state === 'current' ? 'step' : undefined} className="min-w-0">
              <span aria-hidden="true" className={`block h-1.5 rounded-full ${state === 'todo' ? 'bg-line' : 'bg-brand-500'}`} />
              <span className={`mt-1.5 block truncate text-xs ${state === 'current' ? 'font-medium text-ink' : 'text-muted'}`}>
                {name}{state === 'done' && <span className="sr-only"> (done)</span>}
              </span>
            </li>
          )
        })}
      </ol>
    </div>
  )
}
