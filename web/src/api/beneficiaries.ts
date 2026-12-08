import { useQuery } from '@tanstack/react-query'
import { api } from './client'

export type Bank = { code: string; name: string }

// Mirrors destinationsapp.BeneficiaryView.
export type Beneficiary = { id: string; bankCode: string; bankName: string; accountNumber: string; accountName: string }

export const useBanks = () =>
  useQuery({ queryKey: ['banks'], queryFn: async () => (await api<{ banks: Bank[] }>('GET', '/banks')).banks, staleTime: 3_600_000 })

export const useBeneficiaries = () =>
  useQuery({
    queryKey: ['beneficiaries'],
    queryFn: async () => (await api<{ beneficiaries: Beneficiary[] }>('GET', '/beneficiaries')).beneficiaries,
  })

export const resolveAccount = (bankCode: string, accountNumber: string) =>
  api<{ accountName: string }>('POST', '/beneficiaries/resolve', { bankCode, accountNumber })

// No accountName: the server looks it up again and saves the bank's answer.
export const addBeneficiary = (bankCode: string, accountNumber: string) =>
  api<Beneficiary>('POST', '/beneficiaries', { bankCode, accountNumber })

export const deleteBeneficiary = (id: string) => api<void>('DELETE', `/beneficiaries/${encodeURIComponent(id)}`)
