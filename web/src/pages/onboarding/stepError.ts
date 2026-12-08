import type { FieldValues, Path, UseFormSetError } from 'react-hook-form'
import type { QueryClient } from '@tanstack/react-query'
import { ApiError, errorText } from '../../api/client'

// handleStepError puts server field errors under their inputs and returns a
// message for everything else. `known` must list only inputs that are
// registered AND rendered: react-hook-form re-validates (and so clears) only
// those, so an error on any other name would block every later submit. A wrong_step (409) means the page is out of
// date (e.g. another tab moved on), so it refetches the KYC state.
export function handleStepError<T extends FieldValues>(
  err: unknown, setError: UseFormSetError<T>, queryClient: QueryClient, known: Path<T>[],
): string | null {
  if (err instanceof ApiError && err.fields) {
    let rest: string | null = null
    for (const [field, message] of Object.entries(err.fields)) {
      if ((known as string[]).includes(field)) setError(field as Path<T>, { message })
      else rest = message
    }
    return rest
  }
  if (err instanceof ApiError && (err.code === 'wrong_step' || err.code === 'kyc_closed')) {
    void queryClient.invalidateQueries({ queryKey: ['kyc'] })
  }
  return errorText(err)
}
