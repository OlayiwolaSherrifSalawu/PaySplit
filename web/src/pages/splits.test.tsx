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
const destinations = {
  'GET /api/wallets': { status: 200, body: { wallets: [{ id: 'w1', name: 'Rent', targetKobo: null, target: '', balanceKobo: 0, balance: '0.00', progressPercent: 0 }] } },
  'GET /api/beneficiaries': { status: 200, body: { beneficiaries: [{ id: 'b1', bankCode: '044', bankName: 'Access Bank', accountNumber: '1234567890', accountName: 'Ahamad Musa' }] } },
}
const rentRule = {
  id: 'r1', destinationType: 'wallet', destinationId: 'w1', destinationLabel: 'Rent', destinationActive: true,
  amountKind: 'percent', percentBps: 3000, percent: '30', priority: 1, status: 'draft',
}
const empty = { 'GET /api/splits': { status: 200, body: { executions: [] } } }

describe('Split rules', () => {
  it('creates a draft percentage rule for a wallet', async () => {
    let rules: unknown[] = []
    const calls = mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': () => ({ status: 200, body: { rules } }),
      'POST /api/split-rules': () => {
        rules = [rentRule]
        return { status: 201, body: rentRule }
      },
    })
    const user = renderAt('/splits')
    expect(await screen.findByText(/No split rules yet/)).toBeInTheDocument()
    await user.selectOptions(await screen.findByLabelText('Send to'), await screen.findByRole('option', { name: 'Wallet: Rent' }))
    await user.click(screen.getByRole('radio', { name: 'Percentage of salary' }))
    await user.type(screen.getByLabelText('Percentage (%)'), '30')
    await user.clear(screen.getByLabelText('Priority'))
    await user.type(screen.getByLabelText('Priority'), '1')
    await user.click(screen.getByRole('button', { name: 'Add rule' }))
    const list = await screen.findByRole('region', { name: 'Your rules' })
    expect(await within(list).findByText('30% of each salary')).toBeInTheDocument()
    expect(within(list).getByText('Draft')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
      destinationType: 'wallet', destinationId: 'w1', amountKind: 'percent', amount: '', percent: '30', priority: 1,
    })
  })

  it('tells an unverified customer why a rule cannot be activated', async () => {
    mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [rentRule] } },
      'POST /api/split-rules/r1/activate': { status: 403, body: { error: 'kyc_required', message: 'Verify your identity to use this feature.', nextStep: 'identity' } },
    })
    const user = renderAt('/splits')
    await user.click(await screen.findByRole('button', { name: 'Activate Rent' }))
    expect(await screen.findByText('Verify your identity to use this feature.')).toBeInTheDocument()
  })
})

describe('Run now', () => {
  it('previews the split, then runs it on confirm', async () => {
    const line = { destinationType: 'wallet', destinationLabel: 'Rent', requestedKobo: 3000000, requested: '30,000.00', allocatedKobo: 3000000, allocated: '30,000.00', outcome: 'allocated' }
    const skipped = { destinationType: 'wallet', destinationLabel: 'Savings', requestedKobo: 9000000, requested: '90,000.00', allocatedKobo: 0, allocated: '0.00', outcome: 'skipped_insufficient_funds' }
    const calls = mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [{ ...rentRule, status: 'active' }] } },
      'GET /api/splits/preview': { status: 200, body: { availableKobo: 10000000, available: '100,000.00', allocatedKobo: 3000000, allocated: '30,000.00', lines: [line, skipped] } },
      'POST /api/splits/run': { status: 200, body: { id: 'e1', trigger: 'manual', status: 'partial', createdAt: '2026-12-08T10:00:00Z', availableKobo: 10000000, allocatedKobo: 3000000, allocated: '30,000.00', lines: [line, skipped] } },
    })
    const user = renderAt('/splits')
    await user.click(await screen.findByRole('button', { name: 'Preview split' }))
    const run = await screen.findByRole('region', { name: 'Run now' })
    expect(await within(run).findByText('Skipped: not enough money (needed ₦90,000.00)')).toBeInTheDocument()
    expect(within(run).getByText(/₦30,000.00 of ₦100,000.00 will move/)).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
    await user.click(within(run).getByRole('button', { name: 'Run split now' }))
    expect(await within(run).findByText('Split done: Partially completed. ₦30,000.00 moved.')).toBeInTheDocument()
    expect(calls.filter((c) => c.method === 'POST' && c.path === '/api/splits/run')).toHaveLength(1)
  })
})

describe('Split history', () => {
  it('shows each run with its lines and live transfer status', async () => {
    mockApi({
      ...signedIn, ...destinations,
      'GET /api/split-rules': { status: 200, body: { rules: [] } },
      'GET /api/splits': { status: 200, body: { executions: [{
        id: 'e1', trigger: 'auto', status: 'pending', createdAt: '2026-12-08T10:00:00Z', availableKobo: 10000000, allocatedKobo: 5000000, allocated: '50,000.00',
        lines: [{ destinationType: 'beneficiary', destinationLabel: 'Ahamad Musa · Access Bank', requestedKobo: 5000000, requested: '50,000.00', allocatedKobo: 5000000, allocated: '50,000.00', outcome: 'allocated', transferStatus: 'pending' }],
      }] } },
    })
    renderAt('/splits')
    const history = await screen.findByRole('region', { name: 'Split history' })
    expect(await within(history).findByText('Automatic · Pending')).toBeInTheDocument()
    expect(within(history).getByText('₦50,000.00 sending')).toBeInTheDocument()
  })
})

describe('Wallet withdraw', () => {
  it('moves money back to the salary account', async () => {
    const calls = mockApi({
      ...signedIn,
      'GET /api/wallets': { status: 200, body: { wallets: [{ id: 'w1', name: 'Rent', targetKobo: null, target: '', balanceKobo: 500000, balance: '5,000.00', progressPercent: 0 }] } },
      'POST /api/wallets/w1/withdraw': { status: 200, body: { id: 'w1', name: 'Rent', targetKobo: null, target: '', balanceKobo: 400000, balance: '4,000.00', progressPercent: 0 } },
    })
    const user = renderAt('/wallets')
    await user.type(await screen.findByLabelText('Amount to move to salary (₦)'), '1000')
    await user.click(screen.getByRole('button', { name: 'Move to salary' }))
    expect(await screen.findByText('₦1000 moved to your salary account.')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ amount: '1000' })
  })
})
