import { useQuery } from '@tanstack/react-query'
import type { BeneficiaryCategory } from './beneficiaries'
import { api } from './client'
import type { Execution, Rule } from './splits'
import type { Wallet } from './wallets'

// The admin read side (FR-29 to FR-31) and pay-in runs (FR-32). Every
// route is admin-only on the server; account numbers arrive masked.

// Mirrors reportingapp.StatsView.
export type Stats = {
  totalUsers: number
  verifiedUsers: number
  unverifiedUsers: number
  pendingUsers: number // started verification, not finished (inside unverified)
  salaryPaidKobo: number
  salaryPaid: string
  testSalaryPaidKobo: number // the admin's simulated pay-ins, inside salaryPaid
  testSalaryPaid: string
}

export type KycStatus =
  | 'not_started' | 'in_progress' | 'action_required' | 'pending_review' | 'approved' | 'rejected' | 'reverification_required'

export const kycLabel: Record<KycStatus, string> = {
  not_started: 'Not started',
  in_progress: 'In progress',
  action_required: 'Action required',
  pending_review: 'Pending review',
  approved: 'Approved',
  rejected: 'Rejected',
  reverification_required: 'Re-verification required',
}

// Mirrors reportingapp.AdminUserRow.
export type AdminUserRow = {
  id: string
  name: string
  email: string
  kycStatus: KycStatus
  closed: boolean // the customer closed the account (FR-25); never eligible
  eligible: boolean // a pay-in can be sent: verified and with a salary account
  ineligibleReason: string
  createdAt: string
  country: string // ISO code from verification ('' before then)
  idType: '' | 'bvn' | 'nin'
  salaryAccount: { bankName: string; accountNumber: string } | null // number masked
  totalPaidKobo: number // every salary payment, test pay-ins included
  totalPaid: string
  salaryDay: number // expected payday, 0 when not set
  lastSalaryKobo: number // PaySplit stores no expected amount: this is the latest salary
  lastSalary: string // '' when none yet
  paidThisMonth: boolean // a salary arrived in the current Lagos month
}

export const countryName: Record<string, string> = { NG: 'Nigeria' }

export type Page<T> = { items: T[]; page: number; pages: number; total: number }

// Mirrors reportingapp.SalaryRow.
export type SalaryRow = {
  id: string
  userId: string
  customer: string
  email: string
  amountKobo: number
  amount: string
  providerReference: string
  paidAt: string
  splitStatus: SplitStatus
  test: boolean // an admin's simulated pay-in
}
export type SplitStatus = 'successful' | 'partial' | 'pending' | 'failed' | 'not_split'
export const splitStatusLabel: Record<SplitStatus, string> = {
  successful: 'Split successful',
  partial: 'Partially split',
  pending: 'Split pending',
  failed: 'Split failed',
  not_split: 'Not split',
}

// Mirrors reportingapp.AdminUserView.
export type AdminUser = Omit<AdminUserRow, 'salaryAccount'> & {
  phone: string
  salaryAccount: { bankName: string; accountNumber: string; accountName: string } | null
  idLast4: string // all PaySplit keeps of the BVN or NIN
  identityPassedAt: string | null
  selfiePassedAt: string | null
  balanceKobo: number
  balance: string
  payments: SalaryRow[]
}

// The admin's view of a beneficiary: the server masks the account number.
export type AdminBeneficiary = {
  id: string
  bankName: string
  accountNumber: string
  accountName: string
  nickname: string
  category: BeneficiaryCategory
}

// Mirrors reportingapp.PayInRunView.
export type PayInRun = {
  id: string
  admin: string
  userId: string
  customer: string
  amountKobo: number
  amount: string
  reference: string
  outcome: 'credited' | 'duplicate' | 'ignored' | 'unknown_account'
  createdAt: string
  salaryConfirmed: boolean
  split: RunSplit | null // null until the automatic split has run
}
export type RunSplit = {
  status: 'successful' | 'partial' | 'pending' | 'failed'
  base: string
  allocated: string
  remaining: string
  lines: {
    priority: number
    destination: string
    requested: string
    allocated: string
    outcome: string
    reason: string
    transferStatus: string
  }[]
}

const userPath = (id: string) => `/admin/users/${encodeURIComponent(id)}`
const query = (params: Record<string, string | number | undefined>) => {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v) q.set(k, String(v))
  const s = q.toString()
  return s ? `?${s}` : ''
}

export const useStats = () => useQuery({ queryKey: ['admin', 'stats'], queryFn: () => api<Stats>('GET', '/admin/stats') })

export type KycFilter = '' | 'verified' | 'unverified'
export const useAdminUsers = (q: string, kyc: KycFilter, page: number) =>
  useQuery({
    queryKey: ['admin', 'users', q, kyc, page],
    queryFn: () => api<Page<AdminUserRow>>('GET', `/admin/users${query({ q, kyc, page })}`),
    placeholderData: (prev) => prev,
  })

export const adminTransactionsPath = (id: string) => `${userPath(id)}/transactions`

export const useAdminUser = (id: string) => useQuery({ queryKey: ['admin', 'user', id], queryFn: () => api<AdminUser>('GET', userPath(id)) })

export const useAdminWallets = (id: string) =>
  useQuery({ queryKey: ['admin', 'user', id, 'wallets'], queryFn: async () => (await api<{ wallets: Wallet[] }>('GET', `${userPath(id)}/wallets`)).wallets })

export const useAdminBeneficiaries = (id: string) =>
  useQuery({
    queryKey: ['admin', 'user', id, 'beneficiaries'],
    queryFn: async () => (await api<{ beneficiaries: AdminBeneficiary[] }>('GET', `${userPath(id)}/beneficiaries`)).beneficiaries,
  })

export const useAdminRules = (id: string) =>
  useQuery({ queryKey: ['admin', 'user', id, 'rules'], queryFn: async () => (await api<{ rules: Rule[] }>('GET', `${userPath(id)}/split-rules`)).rules })

export const useAdminSplits = (id: string) =>
  useQuery({
    queryKey: ['admin', 'user', id, 'splits'],
    queryFn: async () => (await api<{ executions: Execution[] }>('GET', `${userPath(id)}/splits`)).executions,
  })

export type SalaryFilters = { q?: string; from?: string; to?: string; splitStatus?: string; page?: number }
export const useSalaryPayments = (f: SalaryFilters) =>
  useQuery({ queryKey: ['admin', 'salary-payments', f], queryFn: () => api<Page<SalaryRow>>('GET', `/admin/salary-payments${query(f)}`) })

export const usePayInRuns = () =>
  useQuery({ queryKey: ['admin', 'pay-ins'], queryFn: async () => (await api<{ runs: PayInRun[] }>('GET', '/admin/pay-ins')).runs })

// usePayInRun polls every 2 s while the run is still settling (salary not
// confirmed or split not run yet), and stops after 30 s.
export const usePayInRun = (id: string, startedAt: number) =>
  useQuery({
    queryKey: ['admin', 'pay-ins', id],
    queryFn: () => api<PayInRun>('GET', `/admin/pay-ins/${encodeURIComponent(id)}`),
    refetchInterval: (q) => (q.state.data?.split || Date.now() - startedAt > 30_000 ? false : 2_000),
  })

export type PayInResult = { id: string; outcome: PayInRun['outcome']; reference: string }

// FR-05: ask a customer to verify again, or leave a rejection as it was.
export const reverify = (id: string) => api('POST', `${userPath(id)}/kyc/reverify`)
export const declineReview = (id: string) => api('POST', `${userPath(id)}/kyc/decline-review`)

// Simulated salary pay-in (FR-32): the server signs a provider-shaped
// webhook, runs it through the real webhook path and records the run.
export const payIn = (userId: string, amount: string) => api<PayInResult>('POST', '/admin/pay-ins', { userId, amount })

// runState says where a pay-in has got to, never further than it has.
export function runState(r: Pick<PayInRun, 'outcome' | 'salaryConfirmed' | 'split'>): { text: string; tone: 'slate' | 'green' | 'amber' | 'red' } {
  if (r.outcome !== 'credited') return { text: `Not credited (${r.outcome.replace('_', ' ')})`, tone: 'red' }
  if (!r.salaryConfirmed) return { text: 'Waiting for salary', tone: 'amber' }
  if (!r.split) return { text: 'Waiting for split', tone: 'amber' }
  return r.split.status === 'successful' ? { text: 'Split successful', tone: 'green' } : { text: `Split ${r.split.status}`, tone: 'amber' }
}

// kycTone is the badge colour for a KYC status.
export const kycTone = (s: string) =>
  s === 'approved' ? 'green' : s === 'rejected' ? 'red' : s === 'action_required' || s === 'reverification_required' ? 'amber' : 'slate'
