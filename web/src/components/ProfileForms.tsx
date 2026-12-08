import { useState, type FormEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { changePassword, updateProfile, type User } from '../api/auth'
import { ApiError, errorText } from '../api/client'
import { card, primaryButton } from './AppShell'
import { Alert, Field } from './ui'

// Profile and password forms shared by customer and admin settings
// (FR-25, FR-33).

// ProfileForm edits names, and a phone for admins (a customer's phone is
// the one given in verification).
export function ProfileForm({ user, withPhone = false }: { user: User; withPhone?: boolean }) {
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
    <section aria-labelledby="profile" className={card}>
      <h2 id="profile" className="mb-4 text-lg font-semibold text-slate-900">Profile</h2>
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
          {done && <p role="status" className="text-sm text-emerald-800">Profile saved.</p>}
        </div>
      </form>
    </section>
  )
}

// PasswordForm changes the password; the server keeps this session and
// signs out every other one.
export function PasswordForm() {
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
    <section aria-labelledby="password" className={card}>
      <h2 id="password" className="mb-4 text-lg font-semibold text-slate-900">Password</h2>
      {error && <Alert>{error}</Alert>}
      <form noValidate onSubmit={submit} className="max-w-md">
        <Field label="Current password" name="currentPassword" type="password" autoComplete="current-password" value={current}
          error={fields.currentPassword} onChange={(e) => setCurrent(e.target.value)} />
        <Field label="New password" name="newPassword" type="password" autoComplete="new-password" value={next}
          error={fields.newPassword} hint="At least 8 characters, with a letter and a number" onChange={(e) => setNext(e.target.value)} />
        <Field label="Confirm new password" name="confirmPassword" type="password" autoComplete="new-password" value={confirm}
          error={fields.confirmPassword} onChange={(e) => setConfirm(e.target.value)} />
        <button type="submit" disabled={busy} className={primaryButton}>{busy ? 'Changing…' : 'Change password'}</button>
        {done && <p role="status" className="mt-3 text-sm text-emerald-800">{done}</p>}
      </form>
    </section>
  )
}
