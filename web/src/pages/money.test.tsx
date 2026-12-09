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
    const user = renderAt('/dashboard')
    const card = await screen.findByRole('region', { name: 'Salary Account Balance' })
    expect(await within(card).findByText('₦350,000.50')).toBeInTheDocument()
    await user.click(within(card).getByRole('button', { name: 'View Account Details' }))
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
    await user.selectOptions(screen.getByLabelText('Category'), 'rent')
    await user.type(screen.getByLabelText('Target (₦, optional)'), '500000')
    await user.click(screen.getByRole('button', { name: 'Save wallet' }))
    expect(await screen.findByText('25% of ₦500,000.00')).toBeInTheDocument()
    expect(screen.getByRole('progressbar', { name: 'Rent progress towards target' })).toHaveAttribute('value', '25')
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ name: 'Rent', category: 'rent', target: '500000', description: '' })
  })

  it('catches a bad target before sending', async () => {
    const calls = mockApi({ ...signedIn, 'GET /api/wallets': { status: 200, body: { wallets: [] } } })
    const user = renderAt('/wallets')
    await user.type(await screen.findByLabelText('Name'), 'Rent')
    await user.type(screen.getByLabelText('Target (₦, optional)'), '1.234')
    await user.click(screen.getByRole('button', { name: 'Save wallet' }))
    expect(await screen.findByText('Enter a target like 500000 or 500000.50, or leave it empty')).toBeInTheDocument()
    expect(screen.getByText('Choose a category')).toBeInTheDocument()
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
    await user.click(screen.getByRole('button', { name: 'Yes, archive' }))
    expect(await screen.findByText('Move the money out of this wallet before archiving it.')).toBeInTheDocument()
  })
})

describe('Save and create split rule', () => {
  it('creates the wallet and opens Splits with it already chosen', async () => {
    let wallets: unknown[] = []
    mockApi({
      ...signedIn, ...approved,
      'GET /api/wallets': () => ({ status: 200, body: { wallets } }),
      'POST /api/wallets': () => {
        wallets = [{ id: 'w1', name: 'Rent', category: 'rent', description: '', targetKobo: null, target: '', balanceKobo: 0, balance: '0.00', progressPercent: 0 }]
        return { status: 201, body: wallets[0] }
      },
      'GET /api/beneficiaries': { status: 200, body: { beneficiaries: [] } },
      'GET /api/split-rules': { status: 200, body: { rules: [] } },
      'GET /api/splits': { status: 200, body: { executions: [] } },
    })
    const user = renderAt('/wallets')
    await user.type(await screen.findByLabelText('Name'), 'Rent')
    await user.selectOptions(screen.getByLabelText('Category'), 'rent')
    await user.click(screen.getByRole('button', { name: 'Save and create split rule' }))
    expect(await screen.findByRole('heading', { name: 'Split Rules', level: 1 })).toBeInTheDocument()
    const dialog = await screen.findByRole('dialog', { name: 'Create Split Rule' })
    expect(await within(dialog).findByRole('option', { name: 'Rent (balance ₦0.00)' })).toBeInTheDocument()
    expect(within(dialog).getByLabelText('Select Wallet')).toHaveValue('w1')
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
    await user.selectOptions(screen.getByLabelText('Category'), 'family')
    await user.type(screen.getByLabelText('Name (optional)'), 'Mum')
    await user.click(screen.getByRole('button', { name: 'Save beneficiary' }))
    expect(calls.find((c) => c.method === 'POST' && c.path === '/api/beneficiaries')?.body).toEqual(
      { bankCode: '044', accountNumber: '1234567890', nickname: 'Mum', category: 'family', narration: '' })
  })

  it('keeps the account number masked until Show is pressed', async () => {
    mockApi({
      ...signedIn,
      'GET /api/banks': { status: 200, body: { banks: [] } },
      'GET /api/beneficiaries': { status: 200, body: { beneficiaries: [{ id: 'b1', bankCode: '044', bankName: 'Access Bank',
        accountNumber: '1234567890', accountName: 'Ahamad Musa', nickname: 'Mum', category: 'family', narration: '', createdAt: '2026-12-01T10:00:00Z' }] } },
    })
    const user = renderAt('/beneficiaries')
    expect(await screen.findByText('******7890')).toBeInTheDocument()
    expect(screen.queryByText('1234567890')).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Show account number for Mum' }))
    expect(screen.getByText('1234567890')).toBeInTheDocument()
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

describe('Get set up checklist', () => {
  const lists = (rules: unknown[]) => ({
    'GET /api/wallets': { status: 200, body: { wallets: [{ id: 'w1', name: 'Rent', category: 'rent', targetKobo: null, target: '', balanceKobo: 0, balance: '0.00', progressPercent: 0 }] } },
    'GET /api/beneficiaries': { status: 200, body: { beneficiaries: [] } },
    'GET /api/split-rules': { status: 200, body: { rules } },
  })

  it('shows progress and points at the next step', async () => {
    mockApi({ ...signedIn, ...approved, ...lists([]) })
    renderAt('/dashboard')
    const setup = await screen.findByRole('region', { name: 'Get set up' })
    expect(within(setup).getByText('2 of 4 done')).toBeInTheDocument()
    expect(within(setup).getByRole('link', { name: /Start: Create a split rule/ })).toHaveAttribute('href', '/splits#new-rule-form')
    expect(within(setup).getByText('Verify your identity').closest('li')).toHaveTextContent('(done)')
  })

  it('disappears once every step is done', async () => {
    mockApi({ ...signedIn, ...approved, ...lists([{ id: 'r1', name: 'Rent', status: 'active' }]) })
    renderAt('/dashboard')
    await screen.findByRole('heading', { name: /, Ada!$/ })
    await new Promise((r) => setTimeout(r, 50))
    expect(screen.queryByRole('region', { name: 'Get set up' })).toBeNull()
  })
})
