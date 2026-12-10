import { lagosDate } from './transactions'
import { beneficiaryCategories } from './beneficiaries'
import { walletCategories } from './wallets'
import { useQuery } from '@tanstack/react-query'
import { api } from './client'

// Mirrors splittingapp.RuleView.
export type Rule = {
  id: string
  name: string
  destinationCategory: string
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
  createdAt: string
}

export type RuleInput = {
  name: string
  destinationType: string
  destinationId: string
  amountKind: string
  amount: string
  percent: string
  priority: number
}

// Mirrors splittingapp.LineView.
export type Line = {
  ruleId: string // the rule this line ran for
  priority: number // the rule's priority when the split ran
  destinationType: 'wallet' | 'beneficiary'
  destinationLabel: string
  requestedKobo: number
  requested: string
  allocatedKobo: number
  allocated: string
  outcome: 'allocated' | 'skipped_insufficient_funds' | 'skipped_nothing_to_allocate' | 'skipped_destination_unavailable'
  reason: string // why it was skipped; '' when allocated
  transferStatus?: 'pending' | 'success' | 'failed' | 'reversed'
  entryId: string | null // the transaction behind an allocated line
}

export type Preview = { availableKobo: number; available: string; allocatedKobo: number; allocated: string; lines: Line[] }

// Mirrors splittingapp.ExecutionView.
export type Execution = {
  id: string
  trigger: 'auto' | 'manual'
  status: 'successful' | 'partial' | 'pending' | 'failed'
  createdAt: string
  baseKobo: number
  base: string
  availableKobo: number
  available: string
  allocatedKobo: number
  allocated: string
  walletsKobo: number
  wallets: string
  beneficiariesKobo: number
  beneficiaries: string
  remainingKobo: number // available − allocated: what stayed in salary
  remaining: string
  lines: Line[]
}

export const useRules = () =>
  useQuery({ queryKey: ['split-rules'], queryFn: async () => (await api<{ rules: Rule[] }>('GET', '/split-rules')).rules })

export const useSplitHistory = () =>
  useQuery({ queryKey: ['splits'], queryFn: async () => (await api<{ executions: Execution[] }>('GET', '/splits')).executions })

const rulePath = (id: string) => `/split-rules/${encodeURIComponent(id)}`

export const createRule = (r: RuleInput) => api<Rule>('POST', '/split-rules', r)
// A rule's destination never changes; everything else can.
export type RuleUpdate = Omit<RuleInput, 'destinationType' | 'destinationId'>
export const updateRule = (id: string, r: RuleUpdate) => api<Rule>('PATCH', rulePath(id), r)

// Mirrors splittingapp.RuleRun: one execution of one rule.
export type RuleRun = {
  executionId: string
  createdAt: string
  trigger: 'auto' | 'manual'
  requestedKobo: number
  requested: string
  allocatedKobo: number
  allocated: string
  availableBeforeKobo: number
  availableBefore: string
  outcome: Line['outcome']
  reason: string
  transferStatus?: Line['transferStatus']
  entryId: string | null
}

export const useRule = (id: string) =>
  useQuery({ queryKey: ['split-rules', id], queryFn: () => api<Rule>('GET', rulePath(id)) })
export const useRuleHistory = (id: string) =>
  useQuery({ queryKey: ['split-rules', id, 'history'], queryFn: async () => (await api<{ runs: RuleRun[] }>('GET', `${rulePath(id)}/history`)).runs })

// MaxPriority mirrors splittingapp.MaxPriority (FR-15: 1 first, 10 last).
export const maxPriority = 10
export const activateRule = (id: string) => api<Rule>('POST', `${rulePath(id)}/activate`)
export const pauseRule = (id: string) => api<Rule>('POST', `${rulePath(id)}/pause`)
export const deleteRule = (id: string) => api<void>('DELETE', rulePath(id))
export const previewSplit = () => api<Preview>('GET', '/splits/preview')
// The request ID is made when the preview opens and resent on a retry, so a
// repeated click or a network retry returns the first run (FR-18).
export const runSplit = (requestId: string) => api<Execution>('POST', '/splits/run', { requestId })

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

// lineOutcome is a history line's result in a word or two: the skip
// reason, the transfer's progress, or Allocated for a wallet.
export function lineOutcome(l: Line): string {
  if (l.outcome !== 'allocated') return l.reason
  switch (l.transferStatus) {
    case 'pending':
      return 'Sending'
    case 'success':
      return 'Sent'
    case 'failed':
      return 'Failed, returned to salary'
    case 'reversed':
      return 'Reversed, returned to salary'
  }
  return 'Allocated'
}

// categoryLabel and amountText describe a rule in the customer's words.
export function categoryLabel(type: Rule['destinationType'], category: string): string {
  const labels: Record<string, string> = type === 'wallet' ? walletCategories : beneficiaryCategories
  return labels[category] ?? 'Other'
}

export function amountText(r: Rule) {
  return r.amountKind === 'percent' ? `${r.percent}% of each salary` : `₦${r.amount}`
}

// thisMonthByRule adds up what each rule actually moved this month (Lagos
// time): allocated lines, less transfers that failed or were reversed.
export function thisMonthByRule(runs: Execution[] | undefined): Map<string, number> {
  const month = lagosDate(new Date()).slice(0, 7)
  const sums = new Map<string, number>()
  for (const e of runs ?? []) {
    if (lagosDate(new Date(e.createdAt)).slice(0, 7) !== month) continue
    for (const l of e.lines) {
      if (l.outcome !== 'allocated' || l.transferStatus === 'failed' || l.transferStatus === 'reversed') continue
      sums.set(l.ruleId, (sums.get(l.ruleId) ?? 0) + l.allocatedKobo)
    }
  }
  return sums
}
