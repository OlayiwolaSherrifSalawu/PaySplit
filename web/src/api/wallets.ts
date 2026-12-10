import { useQuery } from '@tanstack/react-query'
import { api } from './client'

// Mirrors destinationsapp.WalletView.
export type Wallet = {
  id: string
  name: string
  category: WalletCategory
  description: string
  targetKobo: number | null
  target: string
  balanceKobo: number
  balance: string
  progressPercent: number
  createdAt: string
}

export const useWallets = () =>
  useQuery({ queryKey: ['wallets'], queryFn: async () => (await api<{ wallets: Wallet[] }>('GET', '/wallets')).wallets })

// The PRD's fixed list (FR-09), in display order. The server checks it too.
export const walletCategories = {
  savings: 'Savings', emergency: 'Emergency', rent: 'Rent', bills: 'Bills',
  education: 'Education', travel: 'Travel', investment: 'Investment', other: 'Other',
} as const
export type WalletCategory = keyof typeof walletCategories

export type WalletInput = { name: string; category: string; target: string; description: string }

export const createWallet = (input: WalletInput) => api<Wallet>('POST', '/wallets', input)
export const archiveWallet = (id: string) => api<void>('DELETE', `/wallets/${encodeURIComponent(id)}`)
// Moves money from a wallet back to the salary account (needs verification).
// requestId is made once per reviewed move and reused on a retry, so the
// server moves the money at most once (FR-11).
export const withdrawWallet = (id: string, amount: string, requestId: string) =>
  api<Wallet>('POST', `/wallets/${encodeURIComponent(id)}/withdraw`, { amount, requestId })

const walletPath = (id: string) => `/wallets/${encodeURIComponent(id)}`

export const useWallet = (id: string) => useQuery({ queryKey: ['wallets', id], queryFn: () => api<Wallet>('GET', walletPath(id)) })

// Mirrors reportingapp.WalletActivity: lifetime totals (FR-10).
export type WalletActivity = { allocatedKobo: number; allocated: string; movedBackKobo: number; movedBack: string }
export const useWalletActivity = (id: string) =>
  useQuery({ queryKey: ['wallets', id, 'activity'], queryFn: () => api<WalletActivity>('GET', `${walletPath(id)}/activity`) })

export const updateWallet = (id: string, input: WalletInput) => api<Wallet>('PATCH', walletPath(id), input)
