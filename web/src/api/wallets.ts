import { useQuery } from '@tanstack/react-query'
import { api } from './client'

// Mirrors destinationsapp.WalletView.
export type Wallet = {
  id: string
  name: string
  targetKobo: number | null
  target: string
  balanceKobo: number
  balance: string
  progressPercent: number
}

export const useWallets = () =>
  useQuery({ queryKey: ['wallets'], queryFn: async () => (await api<{ wallets: Wallet[] }>('GET', '/wallets')).wallets })

export const createWallet = (name: string, target: string) => api<Wallet>('POST', '/wallets', { name, target })
export const archiveWallet = (id: string) => api<void>('DELETE', `/wallets/${encodeURIComponent(id)}`)
// Moves money from a wallet back to the salary account (needs verification).
export const withdrawWallet = (id: string, amount: string) =>
  api<Wallet>('POST', `/wallets/${encodeURIComponent(id)}/withdraw`, { amount })
