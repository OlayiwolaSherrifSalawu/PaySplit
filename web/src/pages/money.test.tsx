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
const approved = {
  'GET /api/kyc': { status: 200, body: { status: 'approved', nextStep: 'done', country: 'NG', phoneMasked: '', idType: 'nin', idMasked: '*******6789', attemptsLeft: 3, lastFailure: '' } },
  'GET /api/salary-schedule': { status: 200, body: { day: 0, nextExpectedDate: '' } },
}

describe('Salary account', () => {
  it('shows the account number, balance and recent payments once ready', async () => {
    mockApi({
      ...signedIn, ...approved,
      'GET /api/salary-account': { status: 200, body: {
        status: 'ready', bankName: 'Wema bank', accountNumber: '0010867116', accountName: 'John Musa',
        balanceKobo: 35000050, balance: '350,000.50',
        recentPayments: [{ reference: 'SIM-1', amountKobo: 35000050, amount: '350,000.50', paidAt: '2026-12-08T09:00:00Z' }],
      } },
    })
    renderAt('/dashboard')
    const card = await screen.findByRole('region', { name: 'Salary account' })
    expect(await within(card).findByText('₦350,000.50')).toBeInTheDocument()
    expect(within(card).getByText('0010867116')).toBeInTheDocument()
    expect(within(card).getByText('Wema bank')).toBeInTheDocument()
    expect(within(card).getByText('+₦350,000.50')).toBeInTheDocument()
  })

  it('says it is being set up while pending', async () => {
    mockApi({
      ...signedIn, ...approved,
      'GET /api/salary-account': { status: 200, body: { status: 'pending', bankName: '', accountNumber: '', accountName: '', balanceKobo: 0, balance: '0.00', recentPayments: [] } },
    })
    renderAt('/dashboard')
    expect(await screen.findByText('Salary account: being set up')).toBeInTheDocument()
  })
})

describe('Wallets', () => {
  it('creates a wallet and shows progress towards its target', async () => {
    let wallets: unknown[] = []
    const calls = mockApi({
      ...signedIn,
      'GET /api/wallets': () => ({ status: 200, body: { wallets } }),
      'POST /api/wallets': () => {
        wallets = [{ id: 'w1', name: 'Rent', targetKobo: 50000000, target: '500,000.00', balanceKobo: 12500000, balance: '125,000.00', progressPercent: 25 }]
        return { status: 201, body: wallets[0] }
      },
    })
    const user = renderAt('/wallets')
    expect(await screen.findByText(/No wallets yet/)).toBeInTheDocument()
    await user.type(screen.getByLabelText('Name'), 'Rent')
    await user.type(screen.getByLabelText('Target (₦, optional)'), '500000')
    await user.click(screen.getByRole('button', { name: 'Create wallet' }))
    expect(await screen.findByText('25% of ₦500,000.00')).toBeInTheDocument()
    expect(screen.getByRole('progressbar', { name: 'Rent progress towards target' })).toHaveAttribute('value', '25')
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ name: 'Rent', target: '500000' })
  })

  it('catches a bad target before sending', async () => {
    const calls = mockApi({ ...signedIn, 'GET /api/wallets': { status: 200, body: { wallets: [] } } })
    const user = renderAt('/wallets')
    await user.type(await screen.findByLabelText('Name'), 'Rent')
    await user.type(screen.getByLabelText('Target (₦, optional)'), '1.234')
    await user.click(screen.getByRole('button', { name: 'Create wallet' }))
    expect(await screen.findByText('Enter a target like 500000 or 500000.50, or leave it empty')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
  })

  it('explains why a funded wallet cannot be archived', async () => {
    mockApi({
      ...signedIn,
      'GET /api/wallets': { status: 200, body: { wallets: [{ id: 'w1', name: 'Rent', targetKobo: null, target: '', balanceKobo: 100, balance: '1.00', progressPercent: 0 }] } },
      'DELETE /api/wallets/w1': { status: 409, body: { error: 'wallet_not_empty', message: 'Move the money out of this wallet before archiving it.' } },
    })
    const user = renderAt('/wallets')
    await user.click(await screen.findByRole('button', { name: 'Archive Rent' }))
    expect(await screen.findByText('Move the money out of this wallet before archiving it.')).toBeInTheDocument()
  })
})

describe('Beneficiaries', () => {
  it('checks the account name with the bank before saving, and never sends a name', async () => {
    const calls = mockApi({
      ...signedIn,
      'GET /api/banks': { status: 200, body: { banks: [{ code: '044', name: 'Access Bank' }] } },
      'GET /api/beneficiaries': { status: 200, body: { beneficiaries: [] } },
      'POST /api/beneficiaries/resolve': { status: 200, body: { accountName: 'Ahamad Musa' } },
      'POST /api/beneficiaries': { status: 201, body: { id: 'b1', bankCode: '044', bankName: 'Access Bank', accountNumber: '1234567890', accountName: 'Ahamad Musa' } },
    })
    const user = renderAt('/beneficiaries')
    await screen.findByRole('option', { name: 'Access Bank' })
    await user.selectOptions(screen.getByLabelText('Bank'), '044')
    await user.type(screen.getByLabelText('Account number'), '1234567890')
    expect(screen.queryByRole('button', { name: 'Save beneficiary' })).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Check account' }))
    expect(await screen.findByText('Ahamad Musa')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Save beneficiary' }))
    expect(calls.find((c) => c.method === 'POST' && c.path === '/api/beneficiaries')?.body).toEqual({ bankCode: '044', accountNumber: '1234567890' })
  })

  it('shows the bank saying the account does not exist', async () => {
    mockApi({
      ...signedIn,
      'GET /api/banks': { status: 200, body: { banks: [{ code: '058', name: 'GTBank' }] } },
      'GET /api/beneficiaries': { status: 200, body: { beneficiaries: [] } },
      'POST /api/beneficiaries/resolve': { status: 400, body: { error: 'validation_failed', message: 'Please fix the highlighted fields.', fields: { accountNumber: 'This bank has no account with that number' } } },
    })
    const user = renderAt('/beneficiaries')
    await screen.findByRole('option', { name: 'GTBank' })
    await user.selectOptions(screen.getByLabelText('Bank'), '058')
    await user.type(screen.getByLabelText('Account number'), '0000000000')
    await user.click(screen.getByRole('button', { name: 'Check account' }))
    expect(await screen.findByText('This bank has no account with that number')).toBeInTheDocument()
  })
})

describe('Admin pay-in', () => {
  const admin = { ...customer, role: 'admin', email: 'ops@paysplit.dev' }

  it('pays in and shows the reference', async () => {
    const calls = mockApi({
      'GET /api/auth/me': { status: 200, body: { user: admin } },
      'POST /api/admin/pay-ins': { status: 200, body: { outcome: 'credited', reference: 'SIM-abc' } },
    })
    const user = renderAt('/admin')
    await user.type(await screen.findByLabelText('Customer email'), 'john@x.com')
    await user.type(screen.getByLabelText('Amount (₦)'), '350000')
    await user.click(screen.getByRole('button', { name: 'Pay in salary' }))
    expect(await screen.findByText(/₦350000 paid in\. Reference SIM-abc/)).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ email: 'john@x.com', amount: '350000' })
  })

  it('explains that an unverified customer cannot be paid', async () => {
    mockApi({
      'GET /api/auth/me': { status: 200, body: { user: admin } },
      'POST /api/admin/pay-ins': { status: 403, body: { error: 'kyc_required', message: "This customer hasn't finished identity verification." } },
    })
    const user = renderAt('/admin')
    await user.type(await screen.findByLabelText('Customer email'), 'john@x.com')
    await user.type(screen.getByLabelText('Amount (₦)'), '1000')
    await user.click(screen.getByRole('button', { name: 'Pay in salary' }))
    expect(await screen.findByText("This customer hasn't finished identity verification.")).toBeInTheDocument()
  })
})
