import { useQuery } from '@tanstack/react-query'
import { api } from './client'

// Mirrors paymentsapp.SalaryView. day 0 = not set yet.
// awaiting: this cycle's expected date (awaitingDate) has passed with no
// salary since it.
export type SalarySchedule = { day: number; nextExpectedDate: string; awaiting?: boolean; awaitingDate?: string }

export const salarySchedule = () => api<SalarySchedule>('GET', '/salary-schedule')
export const setSalaryDay = (day: number) => api<SalarySchedule>('PUT', '/salary-schedule', { day })

export function useSalarySchedule() {
  return useQuery({ queryKey: ['salary-schedule'], queryFn: salarySchedule })
}

const days = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

// formatDate turns the server's "2026-12-31" into "Thu 31 Dec 2026".
// It reads the parts as a calendar date (UTC), so the viewer's time zone
// can never shift it to the day before.
export function formatDate(iso: string): string {
  const [y, m, d] = iso.split('-').map(Number)
  const date = new Date(Date.UTC(y, m - 1, d))
  return `${days[date.getUTCDay()]} ${d} ${months[m - 1]} ${y}`
}
