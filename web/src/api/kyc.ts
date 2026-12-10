import { useQuery } from '@tanstack/react-query'
import { api } from './client'

// Mirrors kycapp.View in backend/internal/kyc/app/service.go.
export type KycStatus =
  | 'not_started' | 'in_progress' | 'action_required' | 'pending_review'
  | 'approved' | 'rejected' | 'reverification_required'
export type NextStep = 'profile' | 'identity' | 'selfie' | 'done' | 'support' | 'wait'
export type IdType = 'nin' | 'bvn'

export type KycView = {
  status: KycStatus
  nextStep: NextStep
  country: string
  phoneMasked: string
  idType: IdType | ''
  idMasked: string
  attemptsLeft: number
  lastFailure: string
}

export const kycStatus = () => api<KycView>('GET', '/kyc')
export const saveProfile = (country: string, phone: string) => api<KycView>('PUT', '/kyc/profile', { country, phone })
export const submitIdentity = (idType: IdType, number: string, dob: string) =>
  api<KycView>('POST', '/kyc/identity', { idType, number, dob })
// image: base64 JPEG without the "data:image/jpeg;base64," prefix.
export const submitSelfie = (idType: IdType, number: string, image: string) =>
  api<KycView>('POST', '/kyc/selfie', { idType, number, image })

// A rejected customer asks a person to look again (FR-05).
export const requestReview = () => api<KycView>('POST', '/kyc/review')

// useKyc is the one cache of the customer's KYC state. Every KYC mutation
// returns the new view, and callers put it straight into this cache
// (queryClient.setQueryData(['kyc'], view)) instead of refetching.
export function useKyc() {
  return useQuery({ queryKey: ['kyc'], queryFn: kycStatus })
}

export const statusLabel: Record<KycStatus, string> = {
  not_started: 'Not started',
  in_progress: 'In progress',
  action_required: 'Action required',
  pending_review: 'Under review',
  approved: 'Verified',
  rejected: 'Rejected',
  reverification_required: 'Re-verification required',
}

const failureText: Record<string, string> = {
  not_found: "We couldn't find a record for this ID. Check the number.",
  name_mismatch: "Your name doesn't match the record for this ID.",
  dob_mismatch: "Your date of birth doesn't match the record for this ID.",
  not_live: "We couldn't confirm a live person in the photo. Face the camera in good light and try again.",
  face_mismatch: "Your face doesn't match the photo on this ID.",
  id_in_use: "This ID is already linked to another PaySplit account. If that isn't you, contact PaySplit support.",
}

// failureMessage explains the last failed attempt and how many are left.
export function failureMessage(v: KycView): string | null {
  if (!v.lastFailure) return null
  const reason = failureText[v.lastFailure] ?? "We couldn't verify these details."
  const left = v.attemptsLeft === 1 ? '1 attempt left.' : `${v.attemptsLeft} attempts left.`
  return `${reason} ${left}`
}
