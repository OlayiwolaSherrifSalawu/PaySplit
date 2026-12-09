import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { errorText } from '../api/client'
import { forgotPassword } from '../api/auth'
import { Alert, AuthLayout, Field, ModalActions, ModalBody, ModalFooterText, Notice, SubmitButton, TextLink } from '../components/ui'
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
    <AuthLayout title="Reset your password" subtitle="Enter the email you signed up with and we'll send a link to choose a new password.">
      {notice ? (
        <>
          <ModalBody><Notice>{notice}</Notice></ModalBody>
          <ModalActions><BackToSignIn admin={admin} /></ModalActions>
        </>
      ) : (
        <form noValidate onSubmit={handleSubmit(onSubmit)}>
          <ModalBody>
            {serverError && <Alert>{serverError}</Alert>}
            <Field label="Email" type="email" autoComplete="email" placeholder="Enter your email" error={formState.errors.email?.message}
              {...register('email', { validate: emailProblem })} />
          </ModalBody>
          <ModalActions>
            <SubmitButton busy={formState.isSubmitting} busyText="Sending…">Send reset link</SubmitButton>
            <BackToSignIn admin={admin} />
          </ModalActions>
        </form>
      )}
    </AuthLayout>
  )
}

function BackToSignIn({ admin }: { admin: boolean }) {
  return <ModalFooterText>Remembered it? <TextLink to={admin ? '/admin/login' : '/login'}>Back to sign in</TextLink></ModalFooterText>
}
