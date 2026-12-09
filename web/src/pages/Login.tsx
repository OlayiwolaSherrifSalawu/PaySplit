import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { adminLogin, login, resendVerification } from '../api/auth'
import { AuthLayout, Field, ModalActions, ModalBody, ModalFooterText, Notice, PasswordField, SubmitButton } from '../components/ui'
import { emailProblem, required } from '../auth/validation'
import { homeFor, safeNext, useMe } from '../auth/useMe'

type Form = { email: string; password: string; remember: boolean }

// One page, two doors: customers post to /auth/login, admins to
// /admin/auth/login. The server rejects anyone at the wrong door.
export default function Login({ admin = false }: { admin?: boolean }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [params] = useSearchParams()
  const { data: current } = useMe()
  const [serverError, setServerError] = useState<string | null>(null)
  const [unverifiedEmail, setUnverifiedEmail] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const { register, handleSubmit, formState } = useForm<Form>({ defaultValues: { email: '', password: '', remember: false } })
  const { errors, isSubmitting } = formState

  if (current && current.role === (admin ? 'admin' : 'customer')) return <Navigate to={homeFor(current)} replace />

  const onSubmit = async ({ email, password, remember }: Form) => {
    setServerError(null)
    setNotice(null)
    setUnverifiedEmail(null)
    try {
      const { user } = admin ? await adminLogin(email, password) : await login(email, password, remember)
      queryClient.setQueryData(['me'], user)
      navigate(safeNext(params.get('next')) ?? homeFor(user), { replace: true })
    } catch (err) {
      if (err instanceof ApiError && err.code === 'email_not_verified') setUnverifiedEmail(email)
      setServerError(errorText(err))
    }
  }

  const resend = async () => {
    if (!unverifiedEmail) return
    try {
      setNotice((await resendVerification(unverifiedEmail)).message)
      setServerError(null)
    } catch (err) {
      setServerError(errorText(err))
    }
  }

  const forgotTo = admin ? '/admin/forgot-password' : '/forgot-password'
  return (
    <AuthLayout title={admin ? 'Admin sign in' : 'Welcome back!'}
      subtitle={admin ? 'Sign in with your PaySplit admin account' : 'Please enter your details, to log in to your account'}>
      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <ModalBody>
          {serverError && (
            <div role="alert" className="mb-4 rounded-xl bg-loss-bg p-3 text-sm text-loss">
              <p>{serverError}</p>
              {unverifiedEmail && !notice && (
                <button type="button" onClick={resend}
                  className="mt-2 rounded-lg border border-[#f0c9c9] bg-white px-3 py-1.5 font-medium text-loss hover:bg-white/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-red-600">
                  Resend verification email
                </button>
              )}
            </div>
          )}
          {notice && <Notice>{notice}</Notice>}
          <Field label="Email" type="email" autoComplete="email" placeholder="Enter your email" error={errors.email?.message}
            {...register('email', { validate: emailProblem })} />
          <PasswordField label="Password" autoComplete="current-password" placeholder="******" error={errors.password?.message}
            {...register('password', { validate: required('Enter your password') })} />
          <div className="mt-5 flex items-center justify-between gap-4">
            {admin ? <span /> : (
              // Ticked, the browser keeps you signed in for the 7-day session;
              // unticked, you're signed out when the browser closes.
              <label className="flex items-center gap-2 text-sm font-medium text-field-label">
                <input type="checkbox" className="size-4 rounded border-field accent-cta" {...register('remember')} />
                Remember me for 7 days
              </label>
            )}
            <Link to={forgotTo} className="text-sm font-medium text-cta hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500">
              Forgot password
            </Link>
          </div>
        </ModalBody>
        <ModalActions>
          <SubmitButton busy={isSubmitting} busyText="Signing in…">Confirm</SubmitButton>
          {!admin && (
            <ModalFooterText>
              Don’t have an account?{' '}
              <Link to="/register" className="font-semibold text-cta underline hover:text-cta-hover">Create One</Link>
            </ModalFooterText>
          )}
        </ModalActions>
      </form>
    </AuthLayout>
  )
}
