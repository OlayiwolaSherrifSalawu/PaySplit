import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useQueryClient } from '@tanstack/react-query'
import { failureMessage, submitSelfie, type KycView } from '../../api/kyc'
import { Camera } from '../../components/Camera'
import { Alert, Field, SubmitButton } from '../../components/ui'
import { KycFrame } from './KycFrame'
import { handleStepError } from './stepError'

type Form = { number: string }

export default function SelfieStep({ kyc, idNumber, onPassed }: { kyc: KycView; idNumber?: string; onPassed: () => void }) {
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
      if (next.nextStep === 'done') onPassed()
      queryClient.setQueryData(['kyc'], next)
    } catch (err) {
      // Only inputs rendered on this screen may hold field errors: an error
      // on anything else (the image, a remembered number) could never be
      // cleared and would block every later submit, so it becomes a message.
      setServerError(handleStepError(err, setError, queryClient, idNumber ? [] : ['number']))
    }
  }

  return (
    <KycFrame step={3} title="Biometric Liveness Verification" subtitle="Ensure you are in good lighting. Look directly into the camera frame."
      note={`We compare a live photo of you with the photo on your ${idName} record. Take off glasses or a hat. The photo is checked and then discarded; we don’t store it.`}>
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
            <div className="mb-3 grid place-items-center rounded-2xl bg-[#f4f6f8] py-6">
              <img src={`data:image/jpeg;base64,${image}`} alt="Your selfie" className="size-64 -scale-x-100 rounded-full object-cover ring-4 ring-gain" />
            </div>
            <button type="button" onClick={() => setImage(null)}
              className="mb-3 h-[60px] w-full rounded-xl border border-field bg-white px-4 font-medium text-field-label shadow-[0px_1px_2px_0px_#1018280d] hover:bg-tray focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-600">
              Retake
            </button>
            <SubmitButton busy={isSubmitting} busyText="Checking your selfie…">Use this photo</SubmitButton>
          </>
        ) : (
          <Camera onCapture={setImage} />
        )}
      </form>
    </KycFrame>
  )
}
