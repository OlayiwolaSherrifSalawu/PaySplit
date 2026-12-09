import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { errorText } from '../api/client'
import { forgotPassword } from '../api/auth'
import { Alert, AuthLayout, Field, Notice, SubmitButton, TextLink } from '../components/ui'
import { emailProblem } from '../auth/validation'

export default function ForgotPassword({ admin = false }: { admin?: boolean }) {
  const [notice, setNotice] = useState<string | null>(null)
  const [serverError, setServerError] = useState<string | null>(null)
  const { register, handleSubmit, formState } = useForm<{ email: string }>({ defaultValues: { email: '' } })

  const onSubmit = async ({ email }: { email: string }) => {
    setServerError(null)
    try {
      // The reply is the same whether or not the account exists.
      setNotice((await forgotPassword(email)).message)
    } catch (err) {
      setServerError(errorText(err))
    }
  }

  return (
    <AuthLayout title="Reset your password">
      {serverError && <Alert>{serverError}</Alert>}
      {notice ? (
        <Notice>{notice}</Notice>
      ) : (
        <form noValidate onSubmit={handleSubmit(onSubmit)}>
          <p className="mb-4 text-sm text-label">Enter the email you signed up with and we'll send a link to choose a new password.</p>
          <Field label="Email address" type="email" autoComplete="email" error={formState.errors.email?.message}
            {...register('email', { validate: emailProblem })} />
          <SubmitButton busy={formState.isSubmitting} busyText="Sending…">Send reset link</SubmitButton>
        </form>
      )}
      <p className="mt-6 text-sm"><TextLink to={admin ? '/admin/login' : '/login'}>Back to sign in</TextLink></p>
    </AuthLayout>
  )
}
