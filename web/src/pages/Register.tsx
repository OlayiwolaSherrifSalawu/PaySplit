import { useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { Link, useNavigate } from 'react-router'
import { ApiError, errorText } from '../api/client'
import { register as registerUser, type RegisterInput } from '../api/auth'
import { Alert, AuthLayout, Field, ModalActions, ModalBody, ModalFooterText, PasswordField, SubmitButton } from '../components/ui'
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
    <AuthLayout title="Create an account" subtitle="Enter your email to create account">
      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <ModalBody>
          {serverError && <Alert>{serverError}</Alert>}
          <div className="grid grid-cols-1 gap-x-4 sm:grid-cols-2">
            <Field label="First Name" autoComplete="given-name" placeholder="Enter first name" error={errors.firstName?.message}
              hint="As on your NIN or BVN"
              {...register('firstName', { validate: required('Enter your first name') })} />
            <Field label="Last Name" autoComplete="family-name" placeholder="Enter last name" error={errors.lastName?.message}
              {...register('lastName', { validate: required('Enter your last name') })} />
          </div>
          {/* The design says "Email or phone number"; PaySplit signs up by
              email only, so the label says what we actually take. */}
          <Field label="Email" type="email" autoComplete="email" placeholder="Enter your email" error={errors.email?.message}
            {...register('email', { validate: emailProblem })} />
          {suggestion && (
            <p role="status" className="-mt-2 mb-4 text-sm text-label">
              Did you mean{' '}
              <button type="button" className="font-medium text-cta underline underline-offset-2"
                onClick={() => setValue('email', suggestion, { shouldValidate: true })}>{suggestion}</button>?
            </p>
          )}
          <PasswordField label="Password" autoComplete="new-password" placeholder="Create a password" error={errors.password?.message}
            checklistFor={passwordValue}
            {...register('password', { validate: passwordProblem })} />
          <PasswordField label="Confirm password" autoComplete="new-password" placeholder="Enter it again" error={errors.confirmPassword?.message}
            {...register('confirmPassword', { validate: (v, all) => confirmProblem(v, all.password) })} />
        </ModalBody>
        <ModalActions>
          <SubmitButton busy={isSubmitting} busyText="Creating account…">Confirm</SubmitButton>
          <ModalFooterText>
            Already have an account?{' '}
            <Link to="/login" className="font-semibold text-cta underline hover:text-cta-hover">Sign in</Link>
          </ModalFooterText>
        </ModalActions>
      </form>
    </AuthLayout>
  )
}
