import { useQuery } from '@tanstack/react-query'
import { api } from './client'

// Mirrors splittingapp.RuleView.
export type Rule = {
  id: string
  destinationType: 'wallet' | 'beneficiary'
  destinationId: string
  destinationLabel: string
  destinationActive: boolean
  amountKind: 'fixed' | 'percent'
  amountKobo?: number
  amount?: string
  percentBps?: number
  percent?: string
  priority: number
  status: 'draft' | 'active' | 'paused'
}

export type RuleInput = {
  destinationType: string
  destinationId: string
  amountKind: string
  amount: string
  percent: string
  priority: number
}

// Mirrors splittingapp.LineView.
export type Line = {
  destinationType: 'wallet' | 'beneficiary'
  destinationLabel: string
  requestedKobo: number
  requested: string
  allocatedKobo: number
  allocated: string
  outcome: 'allocated' | 'skipped_insufficient_funds' | 'skipped_nothing_to_allocate' | 'skipped_destination_unavailable'
  transferStatus?: 'pending' | 'success' | 'failed' | 'reversed'
}

export type Preview = { availableKobo: number; available: string; allocatedKobo: number; allocated: string; lines: Line[] }

// Mirrors splittingapp.ExecutionView.
export type Execution = {
  id: string
  trigger: 'auto' | 'manual'
  status: 'successful' | 'partial' | 'pending' | 'failed'
  createdAt: string
  availableKobo: number
  allocatedKobo: number
  allocated: string
  lines: Line[]
}

export const useRules = () =>
  useQuery({ queryKey: ['split-rules'], queryFn: async () => (await api<{ rules: Rule[] }>('GET', '/split-rules')).rules })

export const useSplitHistory = () =>
  useQuery({ queryKey: ['splits'], queryFn: async () => (await api<{ executions: Execution[] }>('GET', '/splits')).executions })

const rulePath = (id: string) => `/split-rules/${encodeURIComponent(id)}`

export const createRule = (r: RuleInput) => api<Rule>('POST', '/split-rules', r)
export const activateRule = (id: string) => api<Rule>('POST', `${rulePath(id)}/activate`)
export const pauseRule = (id: string) => api<Rule>('POST', `${rulePath(id)}/pause`)
export const deleteRule = (id: string) => api<void>('DELETE', rulePath(id))
export const previewSplit = () => api<Preview>('GET', '/splits/preview')
export const runSplit = () => api<Execution>('POST', '/splits/run')

export const statusLabel: Record<Execution['status'], string> = {
  successful: 'Successful',
  partial: 'Partially completed',
  pending: 'Pending',
  failed: 'Failed',
}

// lineText says what happened to one rule's money, in plain words.
export function lineText(l: Line): string {
  switch (l.outcome) {
    case 'skipped_insufficient_funds':
      return `Skipped: not enough money (needed ₦${l.requested})`
    case 'skipped_nothing_to_allocate':
      return 'Skipped: nothing to allocate'
    case 'skipped_destination_unavailable':
      return 'Skipped: wallet or beneficiary removed'
  }
  switch (l.transferStatus) {
    case 'pending':
      return `₦${l.allocated} sending`
    case 'success':
      return `₦${l.allocated} sent`
    case 'failed':
      return `₦${l.allocated} failed, returned to salary`
    case 'reversed':
      return `₦${l.allocated} reversed, returned to salary`
  }
  return `₦${l.allocated}`
}
