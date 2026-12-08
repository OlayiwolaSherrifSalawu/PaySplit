import { api } from './client'

export type PayInResult = { outcome: 'credited' | 'duplicate' | 'ignored' | 'unknown_account'; reference: string }

// Simulated salary pay-in (FR-32): the server signs a provider-shaped
// webhook and runs it through the real webhook path.
export const payIn = (email: string, amount: string) => api<PayInResult>('POST', '/admin/pay-ins', { email, amount })
