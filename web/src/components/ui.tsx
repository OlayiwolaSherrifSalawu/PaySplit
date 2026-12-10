import { useState, type InputHTMLAttributes, type KeyboardEvent, type ReactNode, type Ref, type SelectHTMLAttributes } from 'react'
import { Link } from 'react-router'
import { LandingScene } from '../pages/Landing'
import modalLogo from '../assets/auth/logo.svg'
import closeIcon from '../assets/auth/close.svg'
import eyeIcon from '../assets/auth/eye.svg'
import divider from '../assets/auth/divider.svg'
import { passwordChecks } from '../auth/validation'
import { useTitle } from './hooks'
import { Brand } from './AppShell'

// AuthLayout is the Figma sign-in / sign-up overlay (nodes 6016:25416 and
// 6016:25789): a white card over the dimmed landing page, with the logo,
// a title and a line under it, and a close button back to the landing
// page. Pages put their fields in ModalBody and their buttons in
// ModalActions, which draws the divider the design has above them.
//
// plain is the Figma admin sign-in frame instead: a white page with the
// logo bar on top, the form in the middle and a footer line.
export function AuthLayout({ title, subtitle, plain = false, children }: { title: string; subtitle?: ReactNode; plain?: boolean; children: ReactNode }) {
  useTitle(title)
  if (plain) return <PlainLayout title={title} subtitle={subtitle}>{children}</PlainLayout>
  return (
    <div className="relative min-h-screen">
      <div className="fixed inset-0 overflow-hidden"><LandingScene backdrop /></div>
      <div aria-hidden="true" className="fixed inset-0 bg-[#424242]/85" />
      <main id="main" className="relative flex min-h-screen items-center justify-center px-4 py-8 sm:py-12">
        <div className="relative w-full max-w-[540px] overflow-hidden rounded-[20px] bg-white shadow-[0px_20px_24px_-4px_#1018281a,0px_8px_8px_-4px_#1018280a]">
          <header className="flex flex-col items-center gap-4 px-6 pb-5 pt-6 text-center">
            <img src={modalLogo} alt="" width={48} height={48} className="size-12" />
            <div className="flex flex-col gap-1">
              <h1 className="text-2xl font-medium leading-7 text-black">{title}</h1>
              {subtitle && <p className="text-sm text-subtle">{subtitle}</p>}
            </div>
          </header>
          <Link to="/" aria-label="Close and go to the home page"
            className="absolute right-4 top-4 rounded-lg p-2.5 hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
            <img src={closeIcon} alt="" width={24} height={24} className="size-6" />
          </Link>
          {children}
        </div>
      </main>
    </div>
  )
}

const year = new Date().getFullYear()

function PlainLayout({ title, subtitle, children }: { title: string; subtitle?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex min-h-screen flex-col bg-white">
      <header className="border-b border-line">
        <div className="mx-auto flex h-[72px] max-w-[1440px] items-center gap-2.5 px-4 sm:px-9">
          <Brand to="/admin/login" />
          <span className="rounded-md bg-brand-50 px-1.5 py-0.5 text-[11px] font-semibold uppercase tracking-wide text-brand-800">Admin</span>
        </div>
      </header>
      <main id="main" className="flex flex-1 items-center justify-center px-4 py-12">
        <div className="w-full max-w-[540px]">
          <div className="mb-6 flex flex-col gap-1 px-6 text-center">
            <h1 className="text-2xl font-medium leading-7 text-black">{title}</h1>
            {subtitle && <p className="text-sm text-subtle">{subtitle}</p>}
          </div>
          {children}
        </div>
      </main>
      <footer className="border-t border-line">
        <p className="mx-auto max-w-[1440px] px-4 py-6 text-sm text-ink sm:px-9">PaySplit {year}</p>
      </footer>
    </div>
  )
}

export function ModalBody({ children }: { children: ReactNode }) {
  return <div className="px-6">{children}</div>
}

export function ModalActions({ children }: { children: ReactNode }) {
  return (
    <div className="pt-8">
      <img src={divider} alt="" width={540} height={25} className="block h-[25px] w-full" />
      <div className="flex flex-col items-center gap-3 px-6 pb-6">{children}</div>
    </div>
  )
}

// ModalFooterText is the "Don't have an account? Create One" line.
export function ModalFooterText({ children }: { children: ReactNode }) {
  return <p className="text-center text-base text-[#6c6c6c]">{children}</p>
}

// inputClass is the Figma input: 60px tall, 12px corners, gray-300 border.
export const inputClass = 'h-[60px] w-full rounded-xl border border-field bg-white px-3.5 text-base text-ink shadow-[0px_1px_2px_0px_#1018280d] placeholder:text-placeholder focus:border-brand-500 focus:outline-none focus-visible:ring-4 focus-visible:ring-brand-500/20 aria-invalid:border-red-600'
export const labelClass = 'mb-1.5 block text-sm font-medium text-field-label'

type FieldProps = InputHTMLAttributes<HTMLInputElement> & {
  label: string
  name: string
  error?: string
  hint?: ReactNode
  labelHidden?: boolean // the label is for screen readers only (something visible already says it)
  ref?: Ref<HTMLInputElement>
}

// Field links its label, error and hint to the input (htmlFor / aria-describedby),
// so screen readers announce the error when the input is focused.
export function Field({ label, name, error, hint, labelHidden = false, ref, ...input }: FieldProps) {
  const errorId = `${name}-error`
  const hintId = `${name}-hint`
  const describedBy = [error ? errorId : null, hint ? hintId : null].filter(Boolean).join(' ') || undefined
  return (
    <div className="mb-4">
      <label htmlFor={name} className={labelHidden ? 'sr-only' : labelClass}>
        {label}
      </label>
      <input
        id={name}
        name={name}
        ref={ref}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className={inputClass}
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

type PasswordFieldProps = FieldProps & { checklistFor?: string }

// PasswordField adds what people expect from a password box: Show/Hide, a
// Caps Lock warning, and (on new passwords) a checklist that ticks as each
// rule is met, so problems show while typing rather than after submitting.
export function PasswordField({ label, name, error, hint, ref, checklistFor, ...input }: PasswordFieldProps) {
  const [shown, setShown] = useState(false)
  const [caps, setCaps] = useState(false)
  const errorId = `${name}-error`
  const hintId = `${name}-hint`
  const capsId = `${name}-caps`
  const checksId = `${name}-checks`
  const describedBy = [error ? errorId : null, hint ? hintId : null, checklistFor !== undefined ? checksId : null, caps ? capsId : null]
    .filter(Boolean).join(' ') || undefined
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => setCaps(e.getModifierState?.('CapsLock') ?? false)
  return (
    <div className="mb-4">
      <div className="flex items-baseline justify-between gap-2">
        <label htmlFor={name} className={labelClass}>{label}</label>
        {hint && <div id={hintId} className="text-sm">{hint}</div>}
      </div>
      <div className="relative">
        <input
          id={name}
          name={name}
          ref={ref}
          type={shown ? 'text' : 'password'}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          onKeyDown={onKey}
          onKeyUp={onKey}
          className={`${inputClass} pr-14`}
          {...input}
        />
        {/* The Figma eye icon; a line is drawn through it while the
            password is showing, so the icon says what a press will do. */}
        <button type="button" onClick={() => setShown(!shown)} aria-pressed={shown} aria-controls={name}
          aria-label={shown ? `Hide ${label.toLowerCase()}` : `Show ${label.toLowerCase()}`}
          className="absolute inset-y-2 right-2 grid w-10 place-items-center rounded-lg hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
          <span className="relative size-6">
            <img src={eyeIcon} alt="" width={24} height={24} className="size-6" />
            {shown && <span aria-hidden="true" className="absolute left-1/2 top-1/2 h-[1.5px] w-7 -translate-x-1/2 -translate-y-1/2 -rotate-45 rounded bg-[#464646]" />}
          </span>
        </button>
      </div>
      {caps && <p id={capsId} className="mt-1 text-sm text-amber-800">Caps Lock is on</p>}
      {error && <p id={errorId} className="mt-1 text-sm text-loss">{error}</p>}
      {checklistFor !== undefined && (
        <ul id={checksId} aria-live="polite" className="mt-2 space-y-1 text-sm">
          {passwordChecks.map((c) => {
            const ok = c.ok(checklistFor)
            return (
              <li key={c.label} className={`flex items-center gap-2 ${ok ? 'text-gain' : 'text-label'}`}>
                <span aria-hidden="true" className={`grid size-4 place-items-center rounded-full text-[10px] ${ok ? 'bg-gain text-white' : 'border border-line'}`}>{ok ? '✓' : ''}</span>
                {c.label}<span className="sr-only">{ok ? ': done' : ': not yet'}</span>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}

// authButton is SubmitButton's look for a link, like "Sign in" after a reset.
// It's the Figma "Confirm" button: 60px tall, the Figma blue, white text.
export const authButton = 'flex h-[60px] w-full items-center justify-center rounded-xl bg-cta px-[18px] text-base font-medium text-white shadow-[0px_1px_2px_0px_#1018280d] hover:bg-cta-hover focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2 disabled:opacity-60'

export function SubmitButton({ busy, busyText = 'Please wait…', children }: { busy: boolean; busyText?: string; children: ReactNode }) {
  return (
    <button type="submit" disabled={busy} className={authButton}>
      {busy ? busyText : children}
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
    <Link to={to} className="font-medium text-cta underline-offset-2 hover:underline">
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
      <label htmlFor={name} className={labelClass}>
        {label}
      </label>
      <div className="relative">
        <select
          id={name}
          name={name}
          ref={ref}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? errorId : undefined}
          className={`${inputClass} appearance-none pr-12`}
          {...select}
        >
          {children}
        </select>
        {/* The Figma chevron in place of the browser's own arrow. */}
        <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" className="pointer-events-none absolute right-4 top-1/2 size-6 -translate-y-1/2">
          <path d="M6 9l6 6 6-6" fill="none" stroke="#464646" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </div>
      {error && (
        <p id={errorId} className="mt-1 text-sm text-loss">
          {error}
        </p>
      )}
    </div>
  )
}
