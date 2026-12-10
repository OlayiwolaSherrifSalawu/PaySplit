import { useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useQueryClient } from '@tanstack/react-query'
import { failureMessage, submitIdentity, type IdType, type KycView } from '../../api/kyc'
import { Segmented } from '../../components/AppShell'
import { Alert, Field, SubmitButton } from '../../components/ui'
import { KycFrame } from './KycFrame'
import { required } from '../../auth/validation'
import { handleStepError } from './stepError'

type Form = { idType: IdType; number: string; dob: string }

// How to find each number, as the Figma's hint under the field. Both
// codes are the official USSD lookups (NIBSS for BVN, NIMC for NIN).
const lookup: Record<IdType, string> = {
  bvn: 'Dial *565*0# on your registered mobile number to check your BVN.',
  nin: 'Dial *346# on your registered mobile number to get your NIN.',
}

// IdentityStep is the Figma "Select Verification Region" step (FR-04):
// the region, then BVN or NIN, then the number.
//
// Differences from the design, on purpose:
// - "International ID" (passport or driver's licence upload) is shown but
//   can't be chosen: PaySplit verifies Nigerian BVN and NIN only, so an
//   upload would go nowhere.
// - The date of birth is asked for: the identity provider checks the
//   number against it, so verification can't work without it.
export default function IdentityStep({ kyc, onVerified }: {
  kyc: KycView
  onVerified: (idNumber: string) => void
}) {
  const queryClient = useQueryClient()
  const [serverError, setServerError] = useState<string | null>(null)
  const { register, handleSubmit, setError, setValue, control, formState } = useForm<Form>({ mode: 'onTouched', defaultValues: { idType: 'bvn', number: '', dob: '' } })
  const idType = useWatch({ control, name: 'idType' })
  const numberValue = useWatch({ control, name: 'number' })
  const digits = numberValue.replace(/\D/g, '').length
  const { errors, isSubmitting } = formState
  const failure = failureMessage(kyc)
  const idName = idType === 'bvn' ? 'BVN' : 'NIN'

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
    <KycFrame step={2} title="Select Verification Region" subtitle="Provide government identification credentials corresponding to your country."
      note="We check your details against the national record. We don’t store your date of birth or full ID number.">
      {failure && <Alert>{failure}</Alert>}
      {serverError && <Alert>{serverError}</Alert>}
      <form noValidate onSubmit={handleSubmit(onSubmit)} className="flex flex-1 flex-col">
        <fieldset>
          <legend className="sr-only">Verification region</legend>
          <div className="grid gap-3 sm:grid-cols-2">
            <Region title="Nigeria Identity" hint="BVN + NIN" checked />
            <Region title="International ID" hint="Passport / Driver’s License" />
          </div>
          <p className="mt-2 text-xs text-label">International ID: not available yet. PaySplit verifies Nigerian BVN or NIN only.</p>
        </fieldset>

        <p aria-hidden="true" className="mb-1.5 mt-5 text-sm font-medium text-field-label">
          Select Identity Verification Method <span aria-hidden="true">*</span>
        </p>
        <div className="mb-2">
          <Segmented label="Select Identity Verification Method" value={idType}
            onChange={(v) => setValue('idType', v, { shouldValidate: false })}
            options={[{ value: 'bvn', label: 'Bank Verification Number (BVN)' }, { value: 'nin', label: 'National ID (NIN)' }]} />
        </div>
        <Field label={`Your ${idName}`} labelHidden inputMode="numeric" autoComplete="off" maxLength={11} placeholder="e.g. 22234918239"
          hint={<>{lookup[idType]} It goes over an encrypted connection to our verification provider; PaySplit never stores or logs the full number, only its last 4 digits.{digits > 0 && digits < 11 && <> ({digits} of 11 digits)</>}</>}
          error={errors.number?.message}
          {...register('number', { validate: (v) => (/^\d{11}$/.test(v.trim()) ? true : `Enter the 11 digits of your ${idName}`) })} />
        <Field label="Date of birth" type="date" autoComplete="bday" error={errors.dob?.message}
          {...register('dob', { validate: required('Enter your date of birth') })} />
        <div className="mt-auto pt-8">
          <SubmitButton busy={isSubmitting} busyText="Checking your details…">Verify {idName}</SubmitButton>
        </div>
      </form>
    </KycFrame>
  )
}

// Region is one Figma region card: a real radio, drawn as the card. Only
// Nigeria can be chosen today.
function Region({ title, hint, checked = false }: { title: string; hint: string; checked?: boolean }) {
  const disabled = !checked
  return (
    <label className={`relative flex items-start justify-between gap-3 rounded-xl border bg-white p-3 ${
      checked ? 'border-ink' : 'border-line'} ${disabled ? 'cursor-not-allowed' : 'cursor-pointer'} has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-brand-500`}>
      <span className={disabled ? 'opacity-60' : ''}>
        <span className="block text-sm text-ink">{title}</span>
        <span className="block text-sm text-muted">{hint}</span>
      </span>
      <input type="radio" name="region" checked={checked} disabled={disabled} readOnly
        className="peer sr-only" />
      <span aria-hidden="true" className={`mt-0.5 grid size-6 shrink-0 place-items-center rounded-full border ${checked ? 'border-ink' : 'border-line'}`}>
        {checked && <span className="size-3 rounded-full bg-ink" />}
      </span>
    </label>
  )
}
