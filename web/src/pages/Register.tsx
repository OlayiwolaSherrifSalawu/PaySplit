import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useNavigate } from 'react-router'
import { ApiError, errorText } from '../api/client'
import { register as registerUser, type RegisterInput } from '../api/auth'
import { Alert, AuthLayout, Field, SubmitButton, TextLink } from '../components/ui'
import { confirmProblem, emailProblem, passwordProblem, passwordRules, required } from '../auth/validation'

export default function Register() {
  const navigate = useNavigate()
  const [serverError, setServerError] = useState<string | null>(null)
  const { register, handleSubmit, setError, formState } = useForm<RegisterInput>({
    defaultValues: { firstName: '', lastName: '', email: '', password: '', confirmPassword: '' },
  })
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
        <Field label="First name" autoComplete="given-name" error={errors.firstName?.message}
          {...register('firstName', { validate: required('Enter your first name') })} />
        <Field label="Last name" autoComplete="family-name" error={errors.lastName?.message}
          {...register('lastName', { validate: required('Enter your last name') })} />
        <Field label="Email address" type="email" autoComplete="email" error={errors.email?.message}
          {...register('email', { validate: emailProblem })} />
        <Field label="Password" type="password" autoComplete="new-password" error={errors.password?.message}
          hint={<ul className="list-disc pl-5">{passwordRules.map((r) => <li key={r}>{r}</li>)}</ul>}
          {...register('password', { validate: passwordProblem })} />
        <Field label="Confirm password" type="password" autoComplete="new-password" error={errors.confirmPassword?.message}
          {...register('confirmPassword', { validate: (v, all) => confirmProblem(v, all.password) })} />
        <SubmitButton busy={isSubmitting}>Create account</SubmitButton>
      </form>
      <p className="mt-6 text-sm text-slate-600">
        Already have an account? <TextLink to="/login">Sign in</TextLink>
      </p>
    </AuthLayout>
  )
}
