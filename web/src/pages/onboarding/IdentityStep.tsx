import { useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useQueryClient } from '@tanstack/react-query'
import { failureMessage, submitIdentity, type IdType, type KycView } from '../../api/kyc'
import { Alert, Field, SelectField, SubmitButton } from '../../components/ui'
import { KycFrame } from './KycFrame'
import { required } from '../../auth/validation'
import { handleStepError } from './stepError'

type Form = { idType: IdType; number: string; dob: string }

export default function IdentityStep({ kyc, onVerified }: {
  kyc: KycView
  onVerified: (idNumber: string) => void
}) {
  const queryClient = useQueryClient()
  const [serverError, setServerError] = useState<string | null>(null)
  const { register, handleSubmit, setError, control, formState } = useForm<Form>({ mode: 'onTouched', defaultValues: { idType: 'nin', number: '', dob: '' } })
  const numberValue = useWatch({ control, name: 'number' })
  const digits = numberValue.replace(/\D/g, '').length
  const { errors, isSubmitting } = formState
  const failure = failureMessage(kyc)

  const onSubmit = async ({ idType, number, dob }: Form) => {
    setServerError(null)
    try {
      const next = await submitIdentity(idType, number.trim(), dob)
      if (next.nextStep === 'selfie') onVerified(number.trim())
      queryClient.setQueryData(['kyc'], next)
    } catch (err) {
      setServerError(handleStepError(err, setError, queryClient, ['idType', 'number', 'dob']))
    }
  }

  return (
    <KycFrame step={2} title="Identity Verification" subtitle="Enter your NIN or BVN and date of birth. Your name must match the one you signed up with."
      note="We check your details against the national record. We don’t store your date of birth or full ID number.">
      {failure && <Alert>{failure}</Alert>}
      {serverError && <Alert>{serverError}</Alert>}
      <form noValidate onSubmit={handleSubmit(onSubmit)} className="flex flex-1 flex-col">
        <SelectField label="ID type" error={errors.idType?.message} {...register('idType')}>
          <option value="nin">NIN (National Identification Number)</option>
          <option value="bvn">BVN (Bank Verification Number)</option>
        </SelectField>
        <Field label="ID number" inputMode="numeric" autoComplete="off" maxLength={11} hint={digits === 0 ? '11 digits' : `${digits} of 11 digits`}
          error={errors.number?.message}
          {...register('number', { validate: (v) => (/^\d{11}$/.test(v.trim()) ? true : 'Enter the 11 digits of your ID') })} />
        <Field label="Date of birth" type="date" autoComplete="bday" error={errors.dob?.message}
          {...register('dob', { validate: required('Enter your date of birth') })} />
        <div className="mt-auto pt-8">
          <SubmitButton busy={isSubmitting} busyText="Checking your details…">Verify</SubmitButton>
        </div>
      </form>
    </KycFrame>
  )
}
