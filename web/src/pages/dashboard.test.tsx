import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import App from '../App'
import { customer, mockApi } from '../test/mockApi'

function renderAt(path: string) {
  window.history.pushState({}, '', path)
  render(<App />)
  return userEvent.setup()
}

const kyc = (over: Record<string, unknown> = {}) => ({
  status: 'not_started', nextStep: 'profile', country: '', phoneMasked: '', idType: '', idMasked: '',
  attemptsLeft: 3, lastFailure: '', ...over,
})
const zero = { month: '2026-12', salaryReceivedKobo: 0, salaryReceived: '0.00', allocatedKobo: 0, allocated: '0.00',
  walletTotalKobo: 0, walletTotal: '0.00', unallocatedKobo: 0, unallocated: '0.00', activeRules: 0, canRunSplit: false }
const pendingAccount = { status: 'pending', bankName: '', accountNumber: '', accountName: '', balanceKobo: 0, balance: '0.00', recentPayments: [] }
const rule = { id: 'r1', name: 'Rent', destinationCategory: 'rent', destinationType: 'wallet', destinationId: 'w1',
  destinationLabel: 'Rent', destinationActive: true, amountKind: 'fixed', amountKobo: 1000000, amount: '10,000.00',
  priority: 1, status: 'active', createdAt: '2026-12-01T09:00:00Z' }

// A customer who has only signed up: nothing set up, nothing received.
const newCustomer = {
  'GET /api/auth/me': { status: 200, body: { user: customer } },
  'GET /api/kyc': { status: 200, body: kyc() },
  'GET /api/salary-schedule': { status: 200, body: { day: 0, nextExpectedDate: '' } },
  'GET /api/salary-account': { status: 200, body: pendingAccount },
  'GET /api/dashboard': { status: 200, body: zero },
  'GET /api/dashboard/cash-flow': { status: 200, body: { months: [] } },
  'GET /api/transactions': { status: 200, body: { items: [], nextCursor: '' } },
  'GET /api/wallets': { status: 200, body: { wallets: [] } },
  'GET /api/beneficiaries': { status: 200, body: { beneficiaries: [] } },
  'GET /api/split-rules': { status: 200, body: { rules: [] } },
  'GET /api/notifications': { status: 200, body: { items: [], unread: 0 } },
}

describe('Dashboard for a new customer', () => {
  it('shows the whole dashboard at zero, with empty states', async () => {
    mockApi(newCustomer)
    renderAt('/dashboard')
    const balance = await screen.findByRole('region', { name: 'Salary Account Balance' })
    expect(await within(balance).findByText('₦0.00')).toBeInTheDocument()
    expect(within(balance).getByText('Your account number comes after verification')).toBeInTheDocument()
    expect(await screen.findByText('No set rule')).toBeInTheDocument()
    expect(screen.getByText('No wallet created')).toBeInTheDocument()
    const wallets = screen.getByRole('region', { name: 'Wallets' })
    expect(await within(wallets).findByText('No wallet yet')).toBeInTheDocument()
    expect(within(wallets).getByRole('link', { name: 'Create Wallet' })).toHaveAttribute('href', '/wallets#new-wallet-form')
    const activity = screen.getByRole('region', { name: 'Recent Activity & Splits' })
    expect(await within(activity).findByText('No activity yet')).toBeInTheDocument()
    expect(within(activity).getByText('Activities will be displayed here.')).toBeInTheDocument()
    expect(screen.queryByText('Get set up')).toBeNull()
  })

  it('offers Export and Create Wallet in the banner before verification', async () => {
    mockApi(newCustomer)
    renderAt('/dashboard')
    const hero = await screen.findByRole('region', { name: 'Welcome' })
    expect(within(hero).getByRole('link', { name: /Create Wallet/ })).toHaveAttribute('href', '/wallets#new-wallet-form')
    expect(within(hero).getByRole('link', { name: /Export/ })).toBeInTheDocument()
  })

  it('opens the Complete Onboarding checklist from the banner', async () => {
    mockApi(newCustomer)
    const user = renderAt('/dashboard')
    const banner = await screen.findByRole('region', { name: 'Complete Onboarding' })
    expect(within(banner).getByText('Verify your account to unlock splitting and get a dedicated account number')).toBeInTheDocument()
    await user.click(within(banner).getByRole('button', { name: 'Complete Onboarding' }))
    const dialog = await screen.findByRole('dialog', { name: 'Complete Onboarding' })
    expect(within(dialog).getByRole('heading', { name: 'Complete your account setup' })).toBeInTheDocument()
    expect(within(dialog).getByText('33%')).toBeInTheDocument()
    const items = within(within(dialog).getByRole('list', { name: 'Setup steps' })).getAllByRole('listitem')
    expect(items.map((li) => li.querySelector('h3')?.textContent)).toEqual(['Signup Account', 'Complete KYC', 'Setup Checklist'])
    expect(within(items[0]).getByText('Done')).toBeInTheDocument()
    expect(within(items[1]).getByRole('link', { name: 'Start: Complete KYC' })).toHaveAttribute('href', '/onboarding')
    expect(within(items[2]).getByRole('link', { name: 'Start: Setup Checklist' })).toHaveAttribute('href', '/dashboard?setup=1')
  })

  it('offers a review when verification can no longer be done online', async () => {
    mockApi({ ...newCustomer, 'GET /api/kyc': { status: 200, body: kyc({ status: 'rejected', nextStep: 'support', attemptsLeft: 0 }) } })
    const user = renderAt('/dashboard')
    const banner = await screen.findByRole('region', { name: 'Complete Onboarding' })
    await user.click(within(banner).getByRole('button', { name: 'Complete Onboarding' }))
    const dialog = await screen.findByRole('dialog', { name: 'Complete Onboarding' })
    const items = within(dialog).getAllByRole('listitem')
    expect(within(items[1]).getByRole('link', { name: 'Ask for a review' })).toHaveAttribute('href', '/onboarding')
    expect(within(items[1]).getByText('We couldn’t verify you online. You can ask us to review it.')).toBeInTheDocument()
  })

  it('shows in review instead of Start while the provider is checking', async () => {
    mockApi({ ...newCustomer, 'GET /api/kyc': { status: 200, body: kyc({ status: 'pending_review', nextStep: 'wait' }) } })
    const user = renderAt('/dashboard')
    await user.click(within(await screen.findByRole('region', { name: 'Complete Onboarding' })).getByRole('button', { name: 'Complete Onboarding' }))
    const items = within(await screen.findByRole('dialog', { name: 'Complete Onboarding' })).getAllByRole('listitem')
    expect(within(items[1]).getByText('In review')).toBeInTheDocument()
  })

  it('greets a new customer with the next step in the banner', async () => {
    mockApi(newCustomer)
    renderAt('/dashboard')
    const hero = await screen.findByRole('region', { name: 'Welcome' })
    expect(await within(hero).findByText('Welcome to PaySplit. Your next step is to complete onboarding.')).toBeInTheDocument()
    expect(within(hero).getByRole('link', { name: /View/ })).toHaveAttribute('href', '/onboarding')
  })

  it('draws an empty chart without a scale or a tooltip when nothing has moved', async () => {
    const empty = ['2026-11', '2026-12'].map((month) => ({ month, label: month, toWalletsKobo: 0, toWallets: '0.00', toBeneficiariesKobo: 0, toBeneficiaries: '0.00' }))
    mockApi({ ...newCustomer, 'GET /api/dashboard/cash-flow': { status: 200, body: { months: empty } } })
    renderAt('/dashboard')
    const chart = await screen.findByRole('region', { name: 'Salary Allocation & Split Cash Flow' })
    await within(chart).findByRole('group', { name: 'Months' })
    expect(within(chart).queryByText('December 2026')).toBeNull()
    expect(within(chart).queryAllByText('-₦0')).toHaveLength(0)
  })

  it('says when the salary account could not be set up, and tries again', async () => {
    const calls = mockApi({
      ...newCustomer,
      'GET /api/kyc': { status: 200, body: kyc({ status: 'approved', nextStep: 'done' }) },
      'GET /api/salary-account': { status: 200, body: { ...pendingAccount, status: 'failed' } },
      'POST /api/salary-account/retry': { status: 200, body: pendingAccount },
    })
    const user = renderAt('/dashboard')
    const balance = await screen.findByRole('region', { name: 'Salary Account Balance' })
    expect(await within(balance).findByText("We couldn't set up your salary account")).toBeInTheDocument()
    await user.click(within(balance).getByRole('button', { name: 'Try again' }))
    expect(await within(balance).findByText('Salary account: being set up')).toBeInTheDocument()
    expect(calls.filter((c) => c.method === 'POST')).toHaveLength(1)
  })

  it('hides the banner once verified and set up', async () => {
    mockApi({
      ...newCustomer,
      'GET /api/kyc': { status: 200, body: kyc({ status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******6789' }) },
      'GET /api/salary-schedule': { status: 200, body: { day: 25, nextExpectedDate: '2026-12-25' } },
      'GET /api/split-rules': { status: 200, body: { rules: [rule] } },
    })
    renderAt('/dashboard')
    await screen.findByRole('region', { name: 'Salary Account Balance' })
    await screen.findByText('Salary account: being set up')
    expect(screen.queryByRole('region', { name: 'Complete Onboarding' })).toBeNull()
  })

  it('asks a verified customer to finish the setup checklist', async () => {
    mockApi({ ...newCustomer, 'GET /api/kyc': { status: 200, body: kyc({ status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******6789' }) } })
    const user = renderAt('/dashboard')
    const banner = await screen.findByRole('region', { name: 'Complete Onboarding' })
    expect(within(banner).getByText('Add your salary source and set your first rule to start splitting')).toBeInTheDocument()
    await user.click(within(banner).getByRole('button', { name: 'Complete Onboarding' }))
    const dialog = await screen.findByRole('dialog', { name: 'Complete Onboarding' })
    expect(within(dialog).getByText('67%')).toBeInTheDocument()
  })
})

describe('Profile menu', () => {
  it('shows the name, status and where salary will be paid, with Log Out and View Profile', async () => {
    mockApi(newCustomer)
    const user = renderAt('/dashboard')
    await user.click(await screen.findByRole('button', { name: /account menu/ }))
    const menu = await screen.findByRole('dialog', { name: 'Ada Obi' })
    expect(await within(menu).findByText('Not verified')).toBeInTheDocument()
    expect(within(menu).getByText('Your account number comes after verification')).toBeInTheDocument()
    expect(within(menu).getByRole('link', { name: 'View Profile' })).toHaveAttribute('href', '/settings')
    expect(within(menu).getByRole('button', { name: 'Log Out' })).toBeInTheDocument()
    await user.click(within(menu).getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog', { name: 'Ada Obi' })).toBeNull()
  })

  it('shows the salary account number, name and bank once the account is ready', async () => {
    mockApi({
      ...newCustomer,
      'GET /api/kyc': { status: 200, body: kyc({ status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******6789' }) },
      'GET /api/salary-account': { status: 200, body: { ...pendingAccount, status: 'ready', bankName: 'Wema bank', accountNumber: '0010867116', accountName: 'Ada Obi' } },
    })
    const user = renderAt('/dashboard')
    await user.click(await screen.findByRole('button', { name: /account menu/ }))
    const menu = await screen.findByRole('dialog', { name: 'Ada Obi' })
    expect(await within(menu).findByText('Verified')).toBeInTheDocument()
    expect(within(menu).getByText('0010867116')).toBeInTheDocument()
    expect(within(menu).getByRole('button', { name: 'Copy account number' })).toBeInTheDocument()
    expect(within(menu).getByText('Wema bank')).toBeInTheDocument()
    expect(within(menu).getAllByText('Ada Obi').length).toBeGreaterThan(1)
  })
})

describe('Setup checklist', () => {
  const wallet = { id: 'w1', name: 'Rent', category: 'rent', targetKobo: null, target: '', balanceKobo: 0, balance: '0.00', progressPercent: 0, description: '' }

  it('opens from ?setup=1 and saves the payday, then moves to wallets', async () => {
    const calls = mockApi({ ...newCustomer, 'PUT /api/salary-schedule': { status: 200, body: { day: 28, nextExpectedDate: '2026-12-28' } } })
    const user = renderAt('/dashboard?setup=1')
    const dialog = await screen.findByRole('dialog', { name: 'Configure your Salary Partitions' })
    const steps = within(dialog).getByRole('list', { name: 'Setup checklist steps' })
    expect(within(steps).getByText('Income').closest('li')).toHaveAttribute('aria-current', 'step')
    expect(within(dialog).getByRole('heading', { name: 'Salary Income Source' })).toBeInTheDocument()
    await user.selectOptions(within(dialog).getByLabelText('Expected Payday Day of Month'), '28')
    await user.click(within(dialog).getByRole('button', { name: 'Next' }))
    expect(await within(dialog).findByRole('heading', { name: 'Create First Wallet' })).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'PUT' && c.path === '/api/salary-schedule')?.body).toEqual({ day: 28 })
  })

  it('creates the first wallet, can skip the recipient, and ends on the first rule', async () => {
    const calls = mockApi({ ...newCustomer, 'POST /api/wallets': { status: 201, body: wallet } })
    const user = renderAt('/dashboard?setup=1')
    const dialog = await screen.findByRole('dialog', { name: 'Configure your Salary Partitions' })
    await user.click(within(dialog).getByRole('button', { name: 'Skip' }))
    await within(dialog).findByRole('heading', { name: 'Create First Wallet' })
    await user.type(within(dialog).getByLabelText('Name'), 'Rent')
    await user.selectOptions(within(dialog).getByLabelText('Category'), 'rent')
    await user.click(within(dialog).getByRole('button', { name: 'Next' }))
    expect(await within(dialog).findByRole('heading', { name: 'Create First Recipient/Beneficiary' })).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST' && c.path === '/api/wallets')?.body).toMatchObject({ name: 'Rent', category: 'rent' })
    await user.click(within(dialog).getByRole('button', { name: 'Skip' }))
    expect(await within(dialog).findByRole('heading', { name: 'Create First Split Rule' })).toBeInTheDocument()
    expect(within(dialog).getByRole('button', { name: 'Complete Setup & Launch Dashboard' })).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: 'Go Back' }))
    expect(await within(dialog).findByRole('heading', { name: 'Create First Recipient/Beneficiary' })).toBeInTheDocument()
  })

  it('refreshes the dashboard figures once the first rule is made', async () => {
    const calls = mockApi({
      ...newCustomer,
      'GET /api/wallets': { status: 200, body: { wallets: [wallet] } },
      'POST /api/split-rules': { status: 201, body: { ...rule, status: 'draft' } },
      'POST /api/split-rules/r1/activate': { status: 200, body: rule },
    })
    const user = renderAt('/dashboard?setup=1')
    const dialog = await screen.findByRole('dialog', { name: 'Configure your Salary Partitions' })
    for (const _ of [1, 2, 3]) await user.click(await within(dialog).findByRole('button', { name: 'Skip' }))
    await within(dialog).findByRole('heading', { name: 'Create First Split Rule' })
    await user.type(within(dialog).getByLabelText('Rule Name'), 'Rent')
    await user.selectOptions(within(dialog).getByLabelText('Priority'), '1')
    await user.click(within(dialog).getByRole('radio', { name: /Move to Wallet/ }))
    await user.selectOptions(within(dialog).getByLabelText('Select Wallet'), await within(dialog).findByRole('option', { name: 'Rent (balance ₦0.00)' }))
    await user.type(within(dialog).getByLabelText('Amount (₦)'), '10000')
    const before = calls.filter((c) => c.method === 'GET' && c.path === '/api/dashboard').length
    await user.click(within(dialog).getByRole('button', { name: 'Complete Setup & Launch Dashboard' }))
    await waitFor(() => expect(calls.filter((c) => c.method === 'GET' && c.path === '/api/dashboard').length).toBeGreaterThan(before))
  })

  it('closes and forgets ?setup', async () => {
    mockApi(newCustomer)
    const user = renderAt('/dashboard?setup=1')
    const dialog = await screen.findByRole('dialog', { name: 'Configure your Salary Partitions' })
    await user.click(within(dialog).getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(window.location.search).toBe('')
  })
})
