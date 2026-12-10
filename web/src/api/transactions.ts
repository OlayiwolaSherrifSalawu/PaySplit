import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { api } from './client'

export type TxType = 'salary' | 'wallet_allocation' | 'transfer' | 'refund' | 'reversal' | 'withdrawal'
export type TxStatus = 'successful' | 'pending' | 'failed' | 'reversed'

// Mirrors reportingapp.TxView: one ledger entry in the customer's words.
export type Tx = {
  id: string
  reference: string
  type: TxType
  description: string
  source: string
  destination: string
  direction: 'in' | 'out' | 'internal'
  amountKobo: number
  amount: string
  status: TxStatus
  createdAt: string
  attempts: number
  retrying: boolean
}

// Mirrors reportingapp.TxDetail.
export type TxDetail = Tx & {
  providerReference: string
  failureReason: string
  nextStep: string
  fee: string
  executionId: string | null
  ruleId: string | null
  trigger: string
  receiptAvailable: boolean
  lastAttemptAt: string | null
}

export type TxPage = { items: Tx[]; nextCursor: string }
export type TxFilters = {
  scope?: string // 'wallets': anything in or out of any wallet
  type?: string; status?: string; walletId?: string; beneficiaryId?: string; from?: string; to?: string; q?: string
  limit?: string // rows per page; the server's default is 25
}

export const txTypeLabel: Record<TxType, string> = {
  salary: 'Salary received',
  wallet_allocation: 'Wallet allocation',
  transfer: 'Transfer',
  refund: 'Refund',
  reversal: 'Reversal',
  withdrawal: 'Wallet to salary',
}

export const txStatusLabel: Record<TxStatus, string> = {
  successful: 'Successful',
  pending: 'Processing',
  failed: 'Failed',
  reversed: 'Reversed',
}

// statusText adds the attempt number while a transfer is being retried
// (FR-22), so "Processing" doesn't look stuck.
export function statusText(t: Pick<Tx, 'status' | 'retrying' | 'attempts'>): string {
  return t.retrying ? `Processing (attempt ${t.attempts})` : txStatusLabel[t.status]
}

// signedAmount: money in gets +, money out gets −, a move between the
// customer's own accounts gets neither.
export function signedAmount(t: Pick<Tx, 'direction' | 'amount'>): string {
  return `${t.direction === 'in' ? '+' : t.direction === 'out' ? '−' : ''}₦${t.amount}`
}

function query(f: TxFilters, cursor: string): string {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(f)) if (v) q.set(k, v)
  if (cursor) q.set('cursor', cursor)
  const s = q.toString()
  return s ? `?${s}` : ''
}

// path is the list to read: the customer's own, or (for an admin) a
// customer's at /admin/users/{id}/transactions.
export const useTransactions = (f: TxFilters, path = '/transactions') =>
  useInfiniteQuery({
    queryKey: ['transactions', path, f],
    queryFn: ({ pageParam }) => api<TxPage>('GET', `${path}${query(f, pageParam)}`),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor || undefined,
  })

export const useTransaction = (id: string) =>
  useQuery({ queryKey: ['transactions', 'detail', id], queryFn: () => api<TxDetail>('GET', `/transactions/${encodeURIComponent(id)}`) })

// Downloads are plain GETs: the browser sends the session cookie and saves
// the file the server marks as an attachment.
export const receiptUrl = (id: string) => `/api/transactions/${encodeURIComponent(id)}/receipt.pdf`
export const statementUrl = (from: string, to: string, format: 'csv' | 'pdf') =>
  `/api/statements?${new URLSearchParams({ from, to, format }).toString()}`

// receiptFile fetches the receipt PDF as a File, for the share sheet.
export async function receiptFile(tx: Pick<Tx, 'id' | 'reference'>): Promise<File> {
  const res = await fetch(receiptUrl(tx.id), { credentials: 'same-origin' })
  if (!res.ok) throw new Error(`receipt ${res.status}`)
  const name = `paysplit-receipt-${tx.reference.replace(/[^A-Za-z0-9._-]+/g, '-')}.pdf`
  return new File([await res.arrayBuffer()], name, { type: 'application/pdf' })
}

// lagosDate is a date as YYYY-MM-DD on the Lagos calendar.
export const lagosDate = (d: Date) => d.toLocaleDateString('en-CA', { timeZone: 'Africa/Lagos' })

// "Nov 21, 2025 | 12:00PM", Lagos time, as in the Figma.
export function tableDate(iso: string) {
  const d = new Date(iso)
  const day = d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'Africa/Lagos' })
  const time = d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit', timeZone: 'Africa/Lagos' }).replace(' ', '')
  return `${day} | ${time}`
}
