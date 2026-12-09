import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useQueryClient } from '@tanstack/react-query'
import { saveProfile } from '../../api/kyc'
import { Alert, AuthLayout, StepLabel, Field, SelectField, SubmitButton } from '../../components/ui'
import { required } from '../../auth/validation'
import { handleStepError } from './stepError'

type Form = { country: string; phone: string }

// Only Nigeria is wired to a verification provider. The others are listed
// so people can see where PaySplit is going, but can't be chosen yet.
const comingSoon = ['Ghana', 'Kenya', 'United Kingdom']

export default function ProfileStep({ step }: { step: number }) {
  const queryClient = useQueryClient()
  const [serverError, setServerError] = useState<string | null>(null)
  const { register, handleSubmit, setError, formState } = useForm<Form>({ defaultValues: { country: 'NG', phone: '' } })
  const { errors, isSubmitting } = formState

  const onSubmit = async ({ country, phone }: Form) => {
    setServerError(null)
    try {
      queryClient.setQueryData(['kyc'], await saveProfile(country, phone))
    } catch (err) {
      setServerError(handleStepError(err, setError, queryClient, ['country', 'phone']))
    }
  }

  return (
    <AuthLayout title="Your country and phone">
      <StepLabel step={step} of={3} />
      {serverError && <Alert>{serverError}</Alert>}
      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <SelectField label="Country" error={errors.country?.message} {...register('country')}>
          <option value="NG">Nigeria</option>
          {comingSoon.map((c) => (
            <option key={c} disabled>{c} (coming soon)</option>
          ))}
        </SelectField>
        <Field label="Phone number" type="tel" autoComplete="tel" inputMode="tel" placeholder="0803 123 4567"
          error={errors.phone?.message} hint="A Nigerian mobile number. We'll use it for account alerts."
          {...register('phone', { validate: required('Enter your phone number') })} />
        <SubmitButton busy={isSubmitting} busyText="Saving…">Continue</SubmitButton>
      </form>
    </AuthLayout>
  )
}
