import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { Navigate, useNavigate, useSearchParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../api/client'
import { adminLogin, login, resendVerification } from '../api/auth'
import { Alert, AuthLayout, Field, Notice, SubmitButton, TextLink } from '../components/ui'
import { emailProblem, required } from '../auth/validation'
import { homeFor, safeNext, useMe } from '../auth/useMe'

type Form = { email: string; password: string }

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
  const { register, handleSubmit, formState } = useForm<Form>({ defaultValues: { email: '', password: '' } })
  const { errors, isSubmitting } = formState

  if (current && current.role === (admin ? 'admin' : 'customer')) return <Navigate to={homeFor(current)} replace />

  const onSubmit = async ({ email, password }: Form) => {
    setServerError(null)
    setNotice(null)
    setUnverifiedEmail(null)
    try {
      const { user } = await (admin ? adminLogin : login)(email, password)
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

  return (
    <AuthLayout title={admin ? 'Admin sign in' : 'Sign in'}>
      {serverError && <Alert>{serverError}</Alert>}
      {notice && <Notice>{notice}</Notice>}
      {unverifiedEmail && !notice && (
        <button type="button" onClick={resend} className="mb-4 text-sm font-medium text-emerald-700 underline">
          Resend verification email
        </button>
      )}
      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <Field label="Email address" type="email" autoComplete="email" error={errors.email?.message}
          {...register('email', { validate: emailProblem })} />
        <Field label="Password" type="password" autoComplete="current-password" error={errors.password?.message}
          {...register('password', { validate: required('Enter your password') })} />
        <SubmitButton busy={isSubmitting}>Sign in</SubmitButton>
      </form>
      <p className="mt-6 text-sm text-slate-600">
        <TextLink to={admin ? '/admin/forgot-password' : '/forgot-password'}>Forgot your password?</TextLink>
      </p>
      {!admin && (
        <p className="mt-2 text-sm text-slate-600">
          New to PaySplit? <TextLink to="/register">Create an account</TextLink>
        </p>
      )}
    </AuthLayout>
  )
}
