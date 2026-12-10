import { useQuery } from '@tanstack/react-query'
import { api } from './client'

// Money arrives from the server as integer kobo (for logic) plus a
// formatted naira string (for display). The browser never does money
// arithmetic with floats; it only shows the server's strings.

// Mirrors paymentsapp.AccountView.
export type SalaryAccount = {
  status: 'pending' | 'ready' | 'failed' // failed: the provider couldn't make it
  bankName: string
  accountNumber: string
  accountName: string
  balanceKobo: number
  balance: string
  recentPayments: { reference: string; amountKobo: number; amount: string; paidAt: string }[]
}

export const useSalaryAccount = (enabled = true) =>
  useQuery({ queryKey: ['salary-account'], queryFn: () => api<SalaryAccount>('GET', '/salary-account'), enabled })

export const retrySalaryAccount = () => api<SalaryAccount>('POST', '/salary-account/retry')

// Same rule as the server's money.ParseNaira: digits, at most 2 decimals.
// Only used to catch typos early; the server re-checks.
export const nairaPattern = /^[0-9]{1,13}(\.[0-9]{1,2})?$/

// nairaPreview shows what a typed amount means ("1500000.5" → ₦1,500,000.50)
// while the person types. It works on the text, never a float, and is only
// for display: the server parses the typed text itself.
export function nairaPreview(typed: string): string | null {
  const t = typed.trim()
  if (!nairaPattern.test(t)) return null
  const [whole, frac = ''] = t.split('.')
  const digits = whole.replace(/^0+(?=\d)/, '')
  return `₦${digits.replace(/\B(?=(\d{3})+(?!\d))/g, ',')}.${frac.padEnd(2, '0')}`
}

const dateFmt = new Intl.DateTimeFormat('en-NG', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'Africa/Lagos' })
export const formatPaidAt = (iso: string) => dateFmt.format(new Date(iso))

// formatKobo turns integer kobo into "40,000.00" with integer maths only,
// for the few figures the browser adds up itself (a chart month's total).
export function formatKobo(kobo: number): string {
  const sign = kobo < 0 ? '-' : ''
  const abs = Math.abs(Math.trunc(kobo))
  const naira = Math.floor(abs / 100).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return `${sign}${naira}.${String(abs % 100).padStart(2, '0')}`
}

// compactKobo is a short axis label: ₦999, ₦65k, ₦1.5m.
export function compactKobo(kobo: number): string {
  const naira = Math.round(kobo / 100)
  if (naira >= 1_000_000) return `₦${+(naira / 1_000_000).toFixed(1)}m`
  if (naira >= 1_000) return `₦${+(naira / 1_000).toFixed(1)}k`
  return `₦${naira}`
}

// wholeNaira shows a headline figure as the Figma does: "190,000" when
// there are no kobo, "1,000.13" when there are. Nothing is rounded.
export const wholeNaira = (s: string) => (s.endsWith('.00') ? s.slice(0, -3) : s)

// ordinal: 1 → "1st", 22 → "22nd", 28 → "28th".
export function ordinal(n: number) {
  const tail = n % 100 >= 11 && n % 100 <= 13 ? 'th' : ({ 1: 'st', 2: 'nd', 3: 'rd' } as Record<number, string>)[n % 10] ?? 'th'
  return `${n}${tail}`
}

// nextPayday is the next date a salary is expected on day-of-month day,
// today included, in Lagos time; a short month uses its last day, as the
// server does. "Dec 28".
export function nextPayday(day: number, now = new Date()): string {
  const [y, m, d] = now.toLocaleDateString('en-CA', { timeZone: 'Africa/Lagos' }).split('-').map(Number)
  const on = (year: number, month: number) => Math.min(day, new Date(Date.UTC(year, month, 0)).getUTCDate())
  let year = y, month = m
  if (on(year, month) < d) {
    month += 1
    if (month > 12) { month = 1; year += 1 }
  }
  return new Date(Date.UTC(year, month - 1, on(year, month))).toLocaleDateString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' })
}
