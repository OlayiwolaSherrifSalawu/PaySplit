import { useState, type FormEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router'
import { changePassword, closeAccount, updateProfile, type User } from '../api/auth'
import { ApiError, errorText } from '../api/client'
import { forgetPush } from '../api/push'
import { primaryButton, quietButton, SettingsSection } from './AppShell'
import { Alert, Field } from './ui'

// Profile and password forms shared by customer and admin settings
// (FR-25, FR-33).

// ProfileForm edits names, and a phone for admins (a customer's phone is
// the one given in verification).
export function ProfileForm({ user, withPhone = false, title = 'Profile' }: { user: User; withPhone?: boolean; title?: string }) {
  const queryClient = useQueryClient()
  const [first, setFirst] = useState(user.firstName)
  const [last, setLast] = useState(user.lastName)
  const [phone, setPhone] = useState(user.phone ?? '')
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState(false)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setFields({})
    setError(null)
    setDone(false)
    try {
      const res = await updateProfile(first, last, withPhone ? phone.trim() : '')
      queryClient.setQueryData(['me'], res.user)
      setDone(true)
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <SettingsSection id="profile" title={title}>
      {error && <Alert>{error}</Alert>}
      <form noValidate onSubmit={submit} className="sm:grid sm:grid-cols-2 sm:gap-x-4">
        <Field label="First name" name="firstName" autoComplete="given-name" value={first} maxLength={50} error={fields.firstName}
          onChange={(e) => setFirst(e.target.value)} />
        <Field label="Last name" name="lastName" autoComplete="family-name" value={last} maxLength={50} error={fields.lastName}
          onChange={(e) => setLast(e.target.value)} />
        <Field label="Email" name="email" value={user.email} disabled hint="Your email can't be changed here" />
        {withPhone && (
          <Field label="Phone (optional)" name="phone" type="tel" autoComplete="tel" value={phone} error={fields.phone}
            placeholder="+2348012345678" onChange={(e) => setPhone(e.target.value)} />
        )}
        <div className="flex flex-wrap items-center gap-3 sm:col-span-2">
          <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Saving…' : 'Save profile'}</button>
          {done && <p role="status" className="text-sm text-brand-800">Profile saved.</p>}
        </div>
      </form>
    </SettingsSection>
  )
}

// PasswordForm changes the password; the server keeps this session and
// signs out every other one.
export function PasswordForm() {
  const [open, setOpen] = useState(false)
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setFields({})
    setError(null)
    setDone(null)
    try {
      setDone((await changePassword(current, next, confirm)).message)
      setCurrent('')
      setNext('')
      setConfirm('')
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <SettingsSection id="security" title="Security">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <p className="text-base text-ink">Password</p>
          <p className="text-sm text-label">Changing it signs out your other devices.</p>
        </div>
        <button type="button" aria-expanded={open} aria-controls="password-form" onClick={() => setOpen(!open)}
          className="rounded-xl border border-cta px-4 py-2 text-sm font-medium text-cta hover:bg-brand-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
          Change password
        </button>
      </div>
      {done && <p role="status" className="mt-3 text-sm text-brand-800">{done}</p>}
      {open && (
        <form id="password-form" noValidate onSubmit={submit} className="mt-5 max-w-md border-t border-line pt-5">
          {error && <Alert>{error}</Alert>}
          <Field label="Current password" name="currentPassword" type="password" autoComplete="current-password" value={current}
            error={fields.currentPassword} onChange={(e) => setCurrent(e.target.value)} />
          <Field label="New password" name="newPassword" type="password" autoComplete="new-password" value={next}
            error={fields.newPassword} hint="At least 8 characters, with a letter and a number" onChange={(e) => setNext(e.target.value)} />
          <Field label="Confirm new password" name="confirmPassword" type="password" autoComplete="new-password" value={confirm}
            error={fields.confirmPassword} onChange={(e) => setConfirm(e.target.value)} />
          <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Saving…' : 'Save new password'}</button>
        </form>
      )}
    </SettingsSection>
  )
}

// CloseAccount is the danger zone (FR-25): it says what closing does
// before asking for anything, then wants the password and a confirmation.
export function CloseAccount() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [password, setPassword] = useState('')
  const [confirmed, setConfirmed] = useState(false)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setFields({})
    setError(null)
    try {
      await closeAccount(password)
      await forgetPush({ server: false }) // the session is gone; unsubscribe here only
      queryClient.setQueryData(['me'], null)
      navigate('/login', { replace: true })
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      else setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <SettingsSection id="close-account" title="Close account" danger>
      <ul className="list-disc space-y-1 pl-5 text-sm text-label">
        <li>You'll be signed out on every device and won't be able to sign in again.</li>
        <li>Only an empty account can close: move the money out of your wallets and salary account, and wait for transfers in progress to finish.</li>
        <li>We keep your payment and transaction records, as the law requires. Contact support if you want the account reopened.</li>
      </ul>
      {!open ? (
        <button type="button" onClick={() => setOpen(true)}
          className="mt-4 rounded-xl border border-[#f0c9c9] bg-white px-3 py-2 text-sm font-medium text-loss hover:bg-loss-bg focus:outline-none focus-visible:ring-2 focus-visible:ring-red-600">
          Close my account
        </button>
      ) : (
        <form noValidate onSubmit={submit} className="mt-4 max-w-md">
          {(error || fields.account) && <Alert>{fields.account ?? error}</Alert>}
          <Field label="Password" name="closePassword" type="password" autoComplete="current-password" value={password}
            error={fields.password} onChange={(e) => setPassword(e.target.value)} />
          <label className="mb-4 flex items-start gap-2 text-sm text-ink">
            <input type="checkbox" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} className="mt-0.5" />
            I understand I won't be able to sign in, and support must reopen the account.
          </label>
          <div className="flex gap-3">
            <button type="submit" disabled={busy || !confirmed}
              className="rounded-xl bg-loss px-4 py-2.5 text-sm font-medium text-white hover:bg-red-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-red-600 focus-visible:ring-offset-2 disabled:opacity-60">
              {busy ? 'Closing…' : 'Close account'}
            </button>
            <button type="button" onClick={() => setOpen(false)} className={quietButton}>Keep my account</button>
          </div>
        </form>
      )}
    </SettingsSection>
  )
}
