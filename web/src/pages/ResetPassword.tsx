import { useEffect, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { ApiError, errorText } from '../api/client'
import { resetPassword } from '../api/auth'
import { Alert, AuthLayout, authButton, ModalActions, ModalBody, Notice, PasswordField, SubmitButton } from '../components/ui'
import { Link } from 'react-router'
import { confirmProblem, passwordProblem } from '../auth/validation'

type Form = { password: string; confirmPassword: string }

export default function ResetPassword({ admin = false }: { admin?: boolean }) {
  const [token] = useState(() => new URLSearchParams(window.location.search).get('token'))
  const [done, setDone] = useState<string | null>(null)
  const [serverError, setServerError] = useState<string | null>(null)
  const { register, handleSubmit, setError, control, formState } = useForm<Form>({ mode: 'onTouched', defaultValues: { password: '', confirmPassword: '' } })
  const passwordValue = useWatch({ control, name: 'password' })
  const { errors, isSubmitting } = formState
  const signIn = admin ? '/admin/login' : '/login'

  // Keep the token in memory only; strip it from the address bar and history.
  useEffect(() => window.history.replaceState(null, '', window.location.pathname), [])

  const onSubmit = async ({ password, confirmPassword }: Form) => {
    setServerError(null)
    try {
      setDone((await resetPassword(token ?? '', password, confirmPassword)).message)
    } catch (err) {
      if (err instanceof ApiError && err.fields) {
        for (const [field, message] of Object.entries(err.fields)) setError(field as keyof Form, { type: 'server', message })
      }
      setServerError(errorText(err))
    }
  }

  if (done) {
    return (
      <AuthLayout title="Password changed">
        <ModalBody><Notice>{done}</Notice></ModalBody>
        <ModalActions><Link to={signIn} className={authButton}>Sign in</Link></ModalActions>
      </AuthLayout>
    )
  }
  return (
    <AuthLayout title="Choose a new password" subtitle="You'll use it the next time you sign in">
      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <ModalBody>
          {!token && <Alert>This link is missing its token. Open the link from your email again.</Alert>}
          {serverError && <Alert>{serverError}</Alert>}
          <PasswordField label="New password" autoComplete="new-password" error={errors.password?.message}
            checklistFor={passwordValue}
            {...register('password', { validate: passwordProblem })} />
          <PasswordField label="Confirm new password" autoComplete="new-password" error={errors.confirmPassword?.message}
            {...register('confirmPassword', { validate: (v, all) => confirmProblem(v, all.password) })} />
        </ModalBody>
        <ModalActions>
          <SubmitButton busy={isSubmitting} busyText="Changing password…">Change password</SubmitButton>
        </ModalActions>
      </form>
    </AuthLayout>
  )
}
