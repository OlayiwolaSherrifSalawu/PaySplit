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
