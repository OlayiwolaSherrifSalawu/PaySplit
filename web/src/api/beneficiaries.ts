import { useQuery } from '@tanstack/react-query'
import { api } from './client'

export type Bank = { code: string; name: string }

// Mirrors destinationsapp.BeneficiaryView.
export type Beneficiary = {
  id: string
  bankCode: string
  bankName: string
  accountNumber: string
  accountName: string
  nickname: string // the customer's own name for them; '' means use accountName
  category: BeneficiaryCategory
  narration: string
  createdAt: string
}

// The PRD's fixed list (FR-12), in display order. The server checks it too.
export const beneficiaryCategories = {
  family: 'Family', personal: 'Personal', rent: 'Rent', utilities: 'Utilities',
  education: 'Education', bills: 'Bills', other: 'Other',
} as const
export type BeneficiaryCategory = keyof typeof beneficiaryCategories

export const displayName = (b: Pick<Beneficiary, 'nickname' | 'accountName'>) => b.nickname || b.accountName

// Account numbers are masked by default (FR-12): only the last 4 digits show.
export const maskAccount = (n: string) => (n.length > 4 ? '******' + n.slice(-4) : '****')

export const useBanks = () =>
  useQuery({ queryKey: ['banks'], queryFn: async () => (await api<{ banks: Bank[] }>('GET', '/banks')).banks, staleTime: 3_600_000 })

export const useBeneficiaries = () =>
  useQuery({
    queryKey: ['beneficiaries'],
    queryFn: async () => (await api<{ beneficiaries: Beneficiary[] }>('GET', '/beneficiaries')).beneficiaries,
  })

export const resolveAccount = (bankCode: string, accountNumber: string) =>
  api<{ accountName: string }>('POST', '/beneficiaries/resolve', { bankCode, accountNumber })

export type BeneficiaryInput = { bankCode: string; accountNumber: string; nickname: string; category: string; narration: string }

// No accountName: the server looks it up again and saves the bank's answer.
export const addBeneficiary = (input: BeneficiaryInput) => api<Beneficiary>('POST', '/beneficiaries', input)

// Bank and account number can't change: a different account is a new
// beneficiary, so the bank lookup runs for it.
export const updateBeneficiary = (id: string, details: { nickname: string; category: string; narration: string }) =>
  api<Beneficiary>('PATCH', `/beneficiaries/${encodeURIComponent(id)}`, details)

export const deleteBeneficiary = (id: string) => api<void>('DELETE', `/beneficiaries/${encodeURIComponent(id)}`)

const beneficiaryPath = (id: string) => `/beneficiaries/${encodeURIComponent(id)}`

export const useBeneficiary = (id: string) =>
  useQuery({ queryKey: ['beneficiaries', id], queryFn: () => api<Beneficiary>('GET', beneficiaryPath(id)) })

// Mirrors reportingapp.BeneficiaryActivity (FR-13). Failed and reversed
// transfers came back to the salary account, so they count in neither.
export type BeneficiaryActivity = { sentKobo: number; sent: string; pendingKobo: number; pending: string }
export const useBeneficiaryActivity = (id: string) =>
  useQuery({ queryKey: ['beneficiaries', id, 'activity'], queryFn: () => api<BeneficiaryActivity>('GET', `${beneficiaryPath(id)}/activity`) })
