import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { customer, mockApi } from '../test/mockApi'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function renderAt(path: string) {
  window.history.pushState({}, '', path)
  render(<App />)
  return userEvent.setup()
}

const signedIn = { 'GET /api/auth/me': { status: 200, body: { user: customer } } }
const rent = {
  id: 'w1', name: 'Rent', category: 'rent', description: 'For the landlord', targetKobo: 10000000, target: '100,000.00',
  balanceKobo: 3500000, balance: '35,000.00', progressPercent: 35,
}
const mum = {
  id: 'b1', bankCode: '044', bankName: 'Access Bank', accountNumber: '0123456789', accountName: 'Ahamad Musa', nickname: 'Mum',
  category: 'family', narration: 'Upkeep', createdAt: '2026-12-01T09:00:00Z',
}
const rule = {
  id: 'r1', name: 'Rent first', destinationCategory: 'rent', destinationType: 'wallet', destinationId: 'w1', destinationLabel: 'Rent',
  destinationActive: true, amountType: 'fixed', amountKobo: 3000000, amount: '30,000.00', percentBps: 0, percent: '', priority: 1,
  status: 'active', createdAt: '2026-12-01T09:00:00Z',
}
const allocation = {
  id: 't1', reference: 'split:e1:r1', type: 'wallet_allocation', description: 'Split to Rent', source: 'Salary account',
  destination: 'Rent', direction: 'out', amountKobo: 3000000, amount: '30,000.00', status: 'successful',
  createdAt: '2026-12-05T09:00:00Z', attempts: 0, retrying: false,
}
const transfer = {
  ...allocation, id: 't2', reference: 'PS-1', type: 'transfer', description: 'Transfer to Mum', destination: 'Mum · Access Bank · ****6789',
  amountKobo: 1000000, amount: '10,000.00',
}

describe('Destination pages', () => {
  it('wallet page shows totals, target progress and linked rule', async () => {
    const calls = mockApi({
      ...signedIn,
      'GET /api/wallets/w1': { status: 200, body: rent },
      'GET /api/wallets/w1/activity': { status: 200, body: { allocatedKobo: 4000000, allocated: '40,000.00', movedBackKobo: 500000, movedBack: '5,000.00' } },
      'GET /api/split-rules': { status: 200, body: { rules: [rule] } },
      'GET /api/transactions': { status: 200, body: { items: [allocation], nextCursor: '' } },
    })
    renderAt('/wallets/w1')
    expect(await screen.findByRole('heading', { name: 'Rent', level: 1 })).toBeInTheDocument()
    const totals = await screen.findByRole('list', { name: 'Wallet totals' })
    expect(within(totals).getByText('₦35,000.00')).toBeInTheDocument()
    expect(await within(totals).findByText('₦40,000.00')).toBeInTheDocument()
    expect(within(totals).getByText('₦5,000.00')).toBeInTheDocument()
    expect(screen.getByRole('progressbar', { name: 'Rent progress towards target' })).toHaveAttribute('value', '35')
    expect(screen.getByText('35% of ₦100,000.00')).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'View or edit rule' })).toHaveAttribute('href', '/splits/rules/r1')
    expect(await screen.findByRole('link', { name: /Split to Rent/ })).toHaveAttribute('href', '/transactions/t1')
    expect(screen.getByRole('link', { name: 'See all' })).toHaveAttribute('href', '/transactions?walletId=w1')
    expect(calls.find((c) => c.path === '/api/transactions')!.url).toContain('walletId=w1')
  })

  it('beneficiary page offers create rule when none exists', async () => {
    mockApi({
      ...signedIn,
      'GET /api/beneficiaries/b1': { status: 200, body: mum },
      'GET /api/beneficiaries/b1/activity': { status: 200, body: { sentKobo: 1000000, sent: '10,000.00', pendingKobo: 0, pending: '0.00' } },
      'GET /api/split-rules': { status: 200, body: { rules: [rule] } },
      'GET /api/transactions': { status: 200, body: { items: [transfer], nextCursor: '' } },
    })
    const user = renderAt('/beneficiaries/b1')
    expect(await screen.findByRole('heading', { name: 'Mum', level: 1 })).toBeInTheDocument()
    expect(screen.getByText('******6789')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Show account number for Mum' }))
    expect(screen.getByText('0123456789')).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'Create split rule' })).toHaveAttribute('href', '/splits?destination=beneficiary:b1')
    expect(await screen.findByText('₦10,000.00 sent')).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'Receipt for Transfer to Mum' })).toHaveAttribute('href', '/api/transactions/t2/receipt.pdf')
    expect(screen.queryByText(/Balance/)).not.toBeInTheDocument()
  })

  it('transactions page starts filtered by the wallet in the link', async () => {
    const calls = mockApi({
      ...signedIn,
      'GET /api/wallets': { status: 200, body: { wallets: [rent] } },
      'GET /api/beneficiaries': { status: 200, body: { beneficiaries: [] } },
      'GET /api/transactions': { status: 200, body: { items: [], nextCursor: '' } },
    })
    renderAt('/transactions?walletId=w1')
    await screen.findByText('No transactions match these filters.')
    expect(calls.find((c) => c.path === '/api/transactions')!.url).toContain('walletId=w1')
  })
})
