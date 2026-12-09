import { useQuery } from '@tanstack/react-query'
import { api } from './client'

// Mirrors reportingapp.DashboardView: this Lagos month's figures (FR-21).
export type Dashboard = {
  month: string
  salaryReceivedKobo: number
  salaryReceived: string
  allocatedKobo: number
  allocated: string
  walletTotalKobo: number
  walletTotal: string
  unallocatedKobo: number
  unallocated: string
  activeRules: number
  canRunSplit: boolean
}

export const useDashboard = () => useQuery({ queryKey: ['dashboard'], queryFn: () => api<Dashboard>('GET', '/dashboard') })

// Mirrors reportingapp.MonthFlow: one month of the cash-flow chart.
export type MonthFlow = {
  month: string // "2026-12"
  label: string // "Dec 26"
  toWalletsKobo: number
  toWallets: string
  toBeneficiariesKobo: number // paid by the bank
  toBeneficiaries: string
}

export const useCashFlow = (months: number) =>
  useQuery({ queryKey: ['cash-flow', months], queryFn: () => api<{ months: MonthFlow[] }>('GET', `/dashboard/cash-flow?months=${months}`) })
