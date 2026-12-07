import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { ApiError, errorText } from '../api/client'
import { resetPassword } from '../api/auth'
import { Alert, AuthLayout, Field, Notice, SubmitButton, TextLink } from '../components/ui'
import { confirmProblem, passwordProblem, passwordRules } from '../auth/validation'

type Form = { password: string; confirmPassword: string }

export default function ResetPassword({ admin = false }: { admin?: boolean }) {
  const [token] = useState(() => new URLSearchParams(window.location.search).get('token'))
  const [done, setDone] = useState<string | null>(null)
  const [serverError, setServerError] = useState<string | null>(null)
  const { register, handleSubmit, setError, formState } = useForm<Form>({ defaultValues: { password: '', confirmPassword: '' } })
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
        <Notice>{done}</Notice>
        <p className="text-sm"><TextLink to={signIn}>Go to sign in</TextLink></p>
      </AuthLayout>
    )
  }
  return (
    <AuthLayout title="Choose a new password">
      {!token && <Alert>This link is missing its token. Open the link from your email again.</Alert>}
      {serverError && <Alert>{serverError}</Alert>}
      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <Field label="New password" type="password" autoComplete="new-password" error={errors.password?.message}
          hint={<ul className="list-disc pl-5">{passwordRules.map((r) => <li key={r}>{r}</li>)}</ul>}
          {...register('password', { validate: passwordProblem })} />
        <Field label="Confirm new password" type="password" autoComplete="new-password" error={errors.confirmPassword?.message}
          {...register('confirmPassword', { validate: (v, all) => confirmProblem(v, all.password) })} />
        <SubmitButton busy={isSubmitting}>Change password</SubmitButton>
      </form>
    </AuthLayout>
  )
}
