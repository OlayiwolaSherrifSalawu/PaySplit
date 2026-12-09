import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useQueryClient } from '@tanstack/react-query'
import { saveProfile } from '../../api/kyc'
import { Alert, labelClass, SelectField, SubmitButton } from '../../components/ui'
import { KycFrame } from './KycFrame'
import { required } from '../../auth/validation'
import { handleStepError } from './stepError'

type Form = { country: string; phone: string }

// Only Nigeria is wired to a verification provider. The others are listed
// so people can see where PaySplit is going, but can't be chosen yet.
const comingSoon = ['Ghana', 'Kenya', 'United Kingdom']

export default function ProfileStep() {
  const queryClient = useQueryClient()
  const [serverError, setServerError] = useState<string | null>(null)
  const { register, handleSubmit, setError, formState } = useForm<Form>({ defaultValues: { country: 'NG', phone: '' } })
  const { errors, isSubmitting } = formState

  const onSubmit = async ({ country, phone }: Form) => {
    setServerError(null)
    // The box shows +234 in front, so "803 456 7890" is a full number too.
    const full = /^\s*[+0]/.test(phone) ? phone : `+234${phone.trimStart()}`
    try {
      queryClient.setQueryData(['kyc'], await saveProfile(country, full))
    } catch (err) {
      setServerError(handleStepError(err, setError, queryClient, ['country', 'phone']))
    }
  }

  const phoneError = errors.phone?.message
  return (
    <KycFrame step={1} title="Profile Basics" subtitle="Select your operating region and add the mobile number for your account."
      note="We’ll use this number for verification and messages about your account.">
      <form noValidate onSubmit={handleSubmit(onSubmit)} className="flex flex-1 flex-col">
        {serverError && <Alert>{serverError}</Alert>}
        <SelectField label="Country" error={errors.country?.message} {...register('country')}>
          <option value="NG">Nigeria</option>
          {comingSoon.map((c) => (
            <option key={c} disabled>{c} (coming soon)</option>
          ))}
        </SelectField>
        <div className="mb-4">
          <label htmlFor="phone" className={labelClass}>Mobile Phone Number</label>
          <div className="flex h-[60px] overflow-hidden rounded-xl border border-field bg-white shadow-[0px_1px_2px_0px_#1018280d] focus-within:border-brand-500 focus-within:ring-4 focus-within:ring-brand-500/20 has-aria-invalid:border-red-600">
            <span className="flex items-center border-r border-field px-3 text-base text-label">+234</span>
            <input id="phone" type="tel" autoComplete="tel-national" inputMode="tel" placeholder="803 456 7890"
              aria-invalid={phoneError ? true : undefined} aria-describedby={phoneError ? 'phone-error' : undefined}
              className="min-w-0 flex-1 px-3 text-base text-ink placeholder:text-placeholder focus:outline-none"
              {...register('phone', { validate: required('Enter your phone number') })} />
          </div>
          {phoneError && <p id="phone-error" className="mt-1 text-sm text-loss">{phoneError}</p>}
        </div>
        <div className="mt-auto pt-8">
          <SubmitButton busy={isSubmitting} busyText="Saving…">Continue</SubmitButton>
        </div>
      </form>
    </KycFrame>
  )
}
