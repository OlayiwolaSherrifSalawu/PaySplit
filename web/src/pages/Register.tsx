import { useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useNavigate } from 'react-router'
import { ApiError, errorText } from '../api/client'
import { register as registerUser, type RegisterInput } from '../api/auth'
import { Alert, AuthLayout, Field, PasswordField, SubmitButton, TextLink } from '../components/ui'
import { confirmProblem, emailProblem, passwordProblem, required, suggestEmail } from '../auth/validation'

export default function Register() {
  const navigate = useNavigate()
  const [serverError, setServerError] = useState<string | null>(null)
  // Check each field when the person leaves it, then again as they fix it.
  const { register, handleSubmit, setError, setValue, control, formState } = useForm<RegisterInput>({
    mode: 'onTouched',
    defaultValues: { firstName: '', lastName: '', email: '', password: '', confirmPassword: '' },
  })
  const emailValue = useWatch({ control, name: 'email' })
  const passwordValue = useWatch({ control, name: 'password' })
  const suggestion = suggestEmail(emailValue)
  const { errors, isSubmitting } = formState

  const onSubmit = async (input: RegisterInput) => {
    setServerError(null)
    try {
      await registerUser(input)
      navigate('/check-email', { state: { email: input.email } })
    } catch (err) {
      // The server re-validates everything; show its messages under each field.
      if (err instanceof ApiError && err.fields) {
        for (const [field, message] of Object.entries(err.fields)) {
          setError(field as keyof RegisterInput, { type: 'server', message })
        }
      }
      setServerError(errorText(err))
    }
  }

  return (
    <AuthLayout title="Create your account">
      {serverError && <Alert>{serverError}</Alert>}
      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <div className="sm:grid sm:grid-cols-2 sm:gap-x-3">
          <Field label="First name" autoComplete="given-name" error={errors.firstName?.message}
            hint="As on your NIN or BVN"
            {...register('firstName', { validate: required('Enter your first name') })} />
          <Field label="Last name" autoComplete="family-name" error={errors.lastName?.message}
            {...register('lastName', { validate: required('Enter your last name') })} />
        </div>
        <Field label="Email address" type="email" autoComplete="email" error={errors.email?.message}
          {...register('email', { validate: emailProblem })} />
        {suggestion && (
          <p role="status" className="-mt-2 mb-4 text-sm text-label">
            Did you mean{' '}
            <button type="button" className="font-medium text-brand-700 underline underline-offset-2"
              onClick={() => setValue('email', suggestion, { shouldValidate: true })}>{suggestion}</button>?
          </p>
        )}
        <PasswordField label="Password" autoComplete="new-password" error={errors.password?.message}
          checklistFor={passwordValue}
          {...register('password', { validate: passwordProblem })} />
        <PasswordField label="Confirm password" autoComplete="new-password" error={errors.confirmPassword?.message}
          {...register('confirmPassword', { validate: (v, all) => confirmProblem(v, all.password) })} />
        <SubmitButton busy={isSubmitting} busyText="Creating account…">Create account</SubmitButton>
      </form>
      <div className="mt-6 rounded-2xl bg-tray p-4">
        <p className="text-sm font-medium text-ink">What happens next</p>
        <ol className="mt-2 space-y-1 text-sm text-label">
          <li>1. Confirm your email with the link we send.</li>
          <li>2. Verify your identity with your NIN or BVN and a selfie.</li>
          <li>3. Create wallets and split rules, and your salary splits itself.</li>
        </ol>
      </div>
      <p className="mt-6 text-sm text-label">
        Already have an account? <TextLink to="/login">Sign in</TextLink>
      </p>
    </AuthLayout>
  )
}
