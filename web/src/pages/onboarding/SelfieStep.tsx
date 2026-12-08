import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useQueryClient } from '@tanstack/react-query'
import { failureMessage, submitSelfie, type KycView } from '../../api/kyc'
import { Camera } from '../../components/Camera'
import { Alert, AuthLayout, StepLabel, Field, SubmitButton } from '../../components/ui'
import { handleStepError } from './stepError'

type Form = { number: string }

export default function SelfieStep({ step, kyc, idNumber }: { step: number; kyc: KycView; idNumber?: string }) {
  const queryClient = useQueryClient()
  const [image, setImage] = useState<string | null>(null)
  const [serverError, setServerError] = useState<string | null>(null)
  const { register, handleSubmit, setError, formState } = useForm<Form>({ defaultValues: { number: idNumber ?? '' } })
  const { errors, isSubmitting } = formState
  const failure = failureMessage(kyc)
  const idName = kyc.idType === 'bvn' ? 'BVN' : 'NIN'

  const onSubmit = async ({ number }: Form) => {
    if (!image || !kyc.idType) return
    setServerError(null)
    try {
      const next = await submitSelfie(kyc.idType, (idNumber ?? number).trim(), image)
      setImage(null) // a failed attempt needs a fresh photo
      queryClient.setQueryData(['kyc'], next)
    } catch (err) {
      // Only inputs rendered on this screen may hold field errors: an error
      // on anything else (the image, a remembered number) could never be
      // cleared and would block every later submit, so it becomes a message.
      setServerError(handleStepError(err, setError, queryClient, idNumber ? [] : ['number']))
    }
  }

  return (
    <AuthLayout title="Take a selfie">
      <StepLabel step={step} of={3} />
      <p className="mb-4 text-sm text-slate-600">
        We compare a live photo of you with the photo on your {idName} record. Face the camera in good light,
        without glasses or a hat. The photo is checked and then discarded; we don't store it.
      </p>
      {failure && <Alert>{failure}</Alert>}
      {serverError && <Alert>{serverError}</Alert>}
      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        {!idNumber && (
          <Field label="ID number" inputMode="numeric" autoComplete="off" maxLength={11}
            hint={`The same ${idName} you just verified${kyc.idMasked ? ` (${kyc.idMasked})` : ''}`}
            error={errors.number?.message}
            {...register('number', { validate: (v) => (/^\d{11}$/.test(v.trim()) ? true : 'Enter the 11 digits of your ID') })} />
        )}
        {image ? (
          <>
            <img src={`data:image/jpeg;base64,${image}`} alt="Your selfie" className="mb-3 w-full -scale-x-100 rounded-lg" />
            <button type="button" onClick={() => setImage(null)}
              className="mb-3 w-full rounded-md border border-slate-300 px-4 py-2 font-medium text-slate-800 hover:bg-slate-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600">
              Retake
            </button>
            <SubmitButton busy={isSubmitting}>Use this photo</SubmitButton>
          </>
        ) : (
          <Camera onCapture={setImage} />
        )}
      </form>
    </AuthLayout>
  )
}
