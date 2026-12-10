import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../../App'
import { customer, mockApi } from '../../test/mockApi'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function renderAt(path: string) {
  window.history.pushState({}, '', path)
  render(<App />)
  return userEvent.setup()
}

const admin = { ...customer, id: 'a1', role: 'admin', email: 'ops@paysplit.dev', firstName: 'Marcus', lastName: 'Vance', createdAt: '2025-01-15T09:00:00Z' }
const signedIn = { 'GET /api/auth/me': { status: 200, body: { user: admin } } }
const ada = {
  id: 'u1', name: 'Ada Obi', email: 'ada@x.com', kycStatus: 'approved', closed: false, eligible: true, ineligibleReason: '', createdAt: '2026-12-01T09:00:00Z',
  country: 'NG', idType: 'nin', salaryAccount: { bankName: 'Wema Bank', accountNumber: '******7890' } as { bankName: string; accountNumber: string } | null,
  totalPaidKobo: 125000000, totalPaid: '1,250,000.00', salaryDay: 28, lastSalaryKobo: 25000000, lastSalary: '250,000.00', paidThisMonth: false,
}
const bayo = {
  ...ada, id: 'u2', name: 'Bayo Ade', email: 'bayo@x.com', kycStatus: 'in_progress', eligible: false,
  ineligibleReason: 'Identity verification not finished', country: '', idType: '', salaryAccount: null,
  totalPaidKobo: 0, totalPaid: '0.00', salaryDay: 0, lastSalaryKobo: 0, lastSalary: '',
}
const stats = {
  totalUsers: 3, verifiedUsers: 2, unverifiedUsers: 1, pendingUsers: 1, salaryPaidKobo: 0, salaryPaid: '0.00', testSalaryPaidKobo: 0, testSalaryPaid: '0.00',
}
const list = (...items: object[]) => ({
  ...signedIn,
  'GET /api/admin/stats': { status: 200, body: stats },
  'GET /api/admin/users': { status: 200, body: { items, page: 1, pages: 1, total: items.length } },
})
const detail = (u: typeof ada) => ({
  ...u, phone: '+2348012345678', balanceKobo: 500000, balance: '5,000.00', payments: [], idLast4: u.idType ? '6789' : '',
  identityPassedAt: u.idType ? '2026-12-01T10:00:00Z' : null, selfiePassedAt: u.idType ? '2026-12-01T10:05:00Z' : null,
  salaryAccount: u.salaryAccount && { ...u.salaryAccount, accountName: 'PaySplit/Ada Obi' },
})
const rule = {
  id: 'r1', name: 'Rent first', destinationCategory: 'rent', destinationType: 'wallet', destinationId: 'w1', destinationLabel: 'Rent',
  destinationActive: true, amountKind: 'fixed', amountKobo: 3000000, amount: '30,000.00', percent: '', priority: 1, status: 'active',
  createdAt: '2026-12-01T09:00:00Z',
}
const userRoutes = (u: typeof ada, extra: object = {}) => ({
  [`GET /api/admin/users/${u.id}`]: { status: 200, body: detail(u) },
  [`GET /api/admin/users/${u.id}/wallets`]: { status: 200, body: { wallets: [] } },
  [`GET /api/admin/users/${u.id}/beneficiaries`]: { status: 200, body: { beneficiaries: [] } },
  [`GET /api/admin/users/${u.id}/split-rules`]: { status: 200, body: { rules: [] } },
  [`GET /api/admin/users/${u.id}/splits`]: { status: 200, body: { executions: [] } },
  [`GET /api/admin/users/${u.id}/transactions`]: { status: 200, body: { items: [], nextCursor: '' } },
  ...extra,
})
const run = {
  id: 'p1', admin: 'ops@paysplit.dev', userId: 'u1', customer: 'Ada Obi', amountKobo: 10000000, amount: '100,000.00', reference: 'SIM-1',
  outcome: 'credited', createdAt: '2026-12-08T10:00:00Z', salaryConfirmed: true,
  split: {
    status: 'successful', base: '100,000.00', allocated: '30,000.00', remaining: '70,000.00',
    lines: [{ priority: 1, destination: 'Rent', requested: '30,000.00', allocated: '30,000.00', outcome: 'allocated', reason: '', transferStatus: '' }],
  },
}

describe('Admin', () => {
  it('Manage Users shows the figures and one row per employee', async () => {
    const paid = { ...ada, id: 'u3', name: 'Cleo Eze', paidThisMonth: true }
    mockApi(list(ada, bayo, paid))
    renderAt('/admin/users')
    expect(await screen.findByRole('heading', { name: 'Users', level: 1 })).toBeInTheDocument()
    const figures = await screen.findByRole('list', { name: 'User figures' })
    expect(await within(figures).findByText('67% verification rate')).toBeInTheDocument()
    expect(within(figures).getByRole('button', { name: /Pending Verification/ })).toHaveTextContent('1')

    const table = await screen.findByRole('table', { name: 'All Employees' })
    const adaRow = (await within(table).findByRole('link', { name: 'Ada Obi' })).closest('tr')!
    expect(within(table).getByRole('link', { name: 'Ada Obi' })).toHaveAttribute('href', '/admin/users/u1')
    for (const text of ['Nigeria', 'Verified', 'NIN + selfie', 'Wema Bank', '******7890', '₦1,250,000', '28th', '₦250,000']) {
      expect(adaRow).toHaveTextContent(text)
    }
    expect(within(adaRow).getByRole('button', { name: 'Pay salary to Ada Obi' })).toBeInTheDocument()
    expect(within(adaRow).getByRole('link', { name: 'View Ada Obi' })).toHaveAttribute('href', '/admin/users/u1')

    const bayoRow = within(table).getByRole('link', { name: 'Bayo Ade' }).closest('tr')!
    expect(bayoRow).toHaveTextContent('In progress')
    expect(bayoRow).toHaveTextContent('Identity verification not finished')
    expect(bayoRow).toHaveTextContent('Not set up')
    expect(within(bayoRow).queryByRole('button', { name: /Pay salary/ })).not.toBeInTheDocument()

    const cleoRow = within(table).getByRole('link', { name: 'Cleo Eze' }).closest('tr')!
    expect(cleoRow).toHaveTextContent('Paid')
    expect(within(cleoRow).queryByRole('button', { name: /Pay salary/ })).not.toBeInTheDocument()
  })

  it('searches and filters by verification on the server', async () => {
    const calls = mockApi(list(ada, bayo))
    const user = renderAt('/admin/users')
    await screen.findByRole('table', { name: 'All Employees' })
    await user.type(screen.getByLabelText('Search employees'), 'bayo')
    await vi.waitFor(() => expect(calls.some((c) => c.path === '/api/admin/users' && c.url.includes('q=bayo'))).toBe(true))
    await user.click(within(screen.getByRole('group', { name: 'Show' })).getByRole('button', { name: 'Unverified' }))
    await vi.waitFor(() => expect(calls.some((c) => c.url.includes('kyc=unverified'))).toBe(true))
    await user.click(screen.getByRole('button', { name: /Verified Users/ }))
    await vi.waitFor(() => expect(calls.some((c) => c.url.includes('kyc=verified'))).toBe(true))
  })

  it('a closed account is marked Closed and gets no pay-in', async () => {
    const cleo = { ...ada, id: 'u3', name: 'Cleo Eze', closed: true, eligible: false, ineligibleReason: 'Account closed' }
    mockApi(list(cleo))
    renderAt('/admin/users')
    const row = (await screen.findByRole('link', { name: 'Cleo Eze' })).closest('tr')!
    expect(within(row).getByText('Closed')).toBeInTheDocument()
    expect(row).toHaveTextContent('Account closed')
    expect(within(row).queryByRole('button', { name: /Pay salary/ })).not.toBeInTheDocument()
  })

  it('Pay salary opens a modal that posts userId and opens the run page', async () => {
    const calls = mockApi({
      ...list(ada),
      'GET /api/admin/users/u1/split-rules': { status: 200, body: { rules: [rule, { ...rule, id: 'r2', name: 'Holiday', status: 'draft' }] } },
      'POST /api/admin/pay-ins': { status: 200, body: { id: 'p1', outcome: 'credited', reference: 'SIM-1' } },
      'GET /api/admin/pay-ins/p1': { status: 200, body: run },
    })
    const user = renderAt('/admin/users')
    await user.click(await screen.findByRole('button', { name: 'Pay salary to Ada Obi' }))
    const dialog = await screen.findByRole('dialog', { name: 'Pay salary' })
    const willRun = await within(dialog).findByRole('list', { name: 'Rules that will run' })
    expect(willRun).toHaveTextContent('Rent first')
    expect(willRun).not.toHaveTextContent('Holiday')
    await user.type(within(dialog).getByLabelText('Amount (₦)'), '100000')
    await user.click(within(dialog).getByRole('button', { name: 'Send salary' }))
    expect(await screen.findByRole('heading', { name: 'Pay-in to Ada Obi', level: 1 })).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ userId: 'u1', amount: '100000' })
    const table = await screen.findByRole('table', { name: 'Split by rule' })
    expect(within(table).getByText('Rent')).toBeInTheDocument()
    expect(screen.getByText('Split successful')).toBeInTheDocument()
  })

  it('asks a customer to verify again, after confirming', async () => {
    const calls = mockApi({ ...userRoutes(ada), 'POST /api/admin/users/u1/kyc/reverify': { status: 200, body: {} }, ...signedIn })
    const user = renderAt('/admin/users/u1?tab=profile')
    await user.click(await screen.findByRole('button', { name: 'Ask to verify again' }))
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
    await user.click(screen.getByRole('button', { name: 'Yes, ask to verify again' }))
    expect(await screen.findByRole('button', { name: 'Ask to verify again' })).toBeInTheDocument()
    expect(calls.filter((c) => c.method === 'POST').map((c) => c.path)).toEqual(['/api/admin/users/u1/kyc/reverify'])
  })

  it('a review can be declined', async () => {
    const calls = mockApi({ ...userRoutes({ ...ada, kycStatus: 'pending_review', eligible: false }), 'POST /api/admin/users/u1/kyc/decline-review': { status: 200, body: {} }, ...signedIn })
    const user = renderAt('/admin/users/u1?tab=profile')
    await user.click(await screen.findByRole('button', { name: 'Decline review' }))
    await user.click(screen.getByRole('button', { name: 'Yes, decline' }))
    await screen.findByRole('button', { name: 'Decline review' })
    expect(calls.filter((c) => c.method === 'POST').map((c) => c.path)).toEqual(['/api/admin/users/u1/kyc/decline-review'])
  })

  it('an unfinished verification has no review actions', async () => {
    mockApi({ ...userRoutes(bayo), ...signedIn })
    renderAt('/admin/users/u2?tab=profile')
    await screen.findByText('KYC Verification Checklist:')
    expect(screen.queryByRole('button', { name: 'Ask to verify again' })).not.toBeInTheDocument()
  })

  it('user detail: header, figures and the tabs', async () => {
    mockApi({
      ...signedIn,
      ...userRoutes(ada, {
        'GET /api/admin/users/u1/split-rules': { status: 200, body: { rules: [rule] } },
        'GET /api/admin/users/u1/wallets': { status: 200, body: { wallets: [{
          id: 'w1', name: 'Rent', category: 'rent', description: '', balanceKobo: 3000000, balance: '30,000.00', targetKobo: null, target: '',
          progressPercent: 0, createdAt: '2026-12-01T09:00:00Z',
        }] } },
        'GET /api/admin/users/u1/beneficiaries': { status: 200, body: { beneficiaries: [
          { id: 'b1', bankName: 'GTBank', accountNumber: '******4321', accountName: 'Bola Ade', nickname: '', category: 'family' },
        ] } },
        'GET /api/admin/users/u1/transactions': { status: 200, body: { items: [{
          id: 't1', reference: 'salary:1', type: 'salary', description: 'Salary from Employer', direction: 'in', amountKobo: 25000000,
          amount: '250,000.00', status: 'successful', createdAt: '2026-12-02T09:00:00Z', retrying: false, attempts: 0,
        }], nextCursor: '' } },
      }),
    })
    const user = renderAt('/admin/users/u1')
    expect(await screen.findByRole('heading', { name: 'Ada Obi', level: 2 })).toBeInTheDocument()
    expect(screen.getByText('Country: Nigeria')).toBeInTheDocument()
    expect(within(screen.getByRole('navigation', { name: 'Breadcrumb' })).getByRole('link', { name: 'Manage Users' })).toHaveAttribute('href', '/admin/users')
    const figures = screen.getByRole('list', { name: 'Customer figures' })
    expect(await within(figures).findByText('Cumulative balance: ₦30,000')).toBeInTheDocument()
    expect(within(figures).getByText('Across 1 category')).toBeInTheDocument()
    expect(within(figures).getByText('28th of month')).toBeInTheDocument()

    // Transactions is the first tab: the customer's own list, read-only.
    const tx = await screen.findByRole('table', { name: 'Financial Activity' })
    expect(await within(tx).findByText('Salary from Employer')).toBeInTheDocument()
    expect(within(tx).queryByRole('link')).not.toBeInTheDocument()

    await user.click(screen.getByRole('tab', { name: 'Split' }))
    const rules = await screen.findByRole('table', { name: 'All Split Rules' })
    expect(rules).toHaveTextContent('Rent first')
    expect(rules).toHaveTextContent('₦30,000')

    await user.click(screen.getByRole('tab', { name: 'Wallets' }))
    expect(await screen.findByRole('list', { name: 'Ada Obi’s wallets' })).toHaveTextContent('Rent')

    await user.click(screen.getByRole('tab', { name: 'Beneficiary' }))
    const bens = await screen.findByRole('table', { name: 'All Beneficiaries' })
    expect(bens).toHaveTextContent('******4321')
    expect(bens).toHaveTextContent('No active rule')

    await user.click(screen.getByRole('tab', { name: 'Profile & Verification' }))
    expect(await screen.findByText('******7890')).toBeInTheDocument()
    expect(screen.getByText('₦5,000.00')).toBeInTheDocument()
    expect(screen.getByText('NIN ******6789')).toBeInTheDocument()
    const checklist = screen.getByRole('list', { name: 'KYC Verification Checklist' })
    expect(within(checklist).getAllByText('Approved')).toHaveLength(2)
  })

  it('an ineligible user has no Pay salary and says why', async () => {
    mockApi({ ...signedIn, ...userRoutes(bayo) })
    renderAt('/admin/users/u2')
    expect(await screen.findByRole('heading', { name: 'Bayo Ade', level: 2 })).toBeInTheDocument()
    expect(screen.getByText('Not eligible: Identity verification not finished')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Pay salary/ })).not.toBeInTheDocument()
    await userEvent.setup().click(screen.getByRole('tab', { name: 'Profile & Verification' }))
    expect(await screen.findByText('Salary account not set up yet.')).toBeInTheDocument()
    expect(within(screen.getByRole('list', { name: 'KYC Verification Checklist' })).getAllByText('Not done')).toHaveLength(2)
  })

  it('run page says waiting until the salary is confirmed', async () => {
    mockApi({ ...signedIn, 'GET /api/admin/pay-ins/p2': { status: 200, body: { ...run, id: 'p2', salaryConfirmed: false, split: null } } })
    renderAt('/admin/pay-ins/p2')
    expect(await screen.findByText('Waiting for the provider to confirm the salary…')).toBeInTheDocument()
    expect(screen.queryByText('Split successful')).not.toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
  })

  it('salary payments mark test pay-ins', async () => {
    mockApi({
      ...signedIn,
      'GET /api/admin/salary-payments': { status: 200, body: { items: [{
        id: 's1', userId: 'u1', customer: 'Ada Obi', email: 'ada@x.com', amountKobo: 10000000, amount: '100,000.00',
        providerReference: 'SIM-1', paidAt: '2026-12-08T10:00:00Z', splitStatus: 'not_split', test: true,
      }], page: 1, pages: 1, total: 1 } },
    })
    renderAt('/admin/salary-payments')
    const row = (await screen.findByText('Ada Obi')).closest('tr')!
    expect(row).toHaveTextContent('Test')
    expect(row).toHaveTextContent('Not split')
  })

  it('the nav is Overview, Manage Users and Settings, and Overview links to salary payments', async () => {
    mockApi({ ...signedIn, 'GET /api/admin/stats': { status: 200, body: stats }, 'GET /api/admin/pay-ins': { status: 200, body: { runs: [] } } })
    renderAt('/admin')
    const nav = await screen.findByRole('navigation', { name: 'Admin' })
    expect(within(nav).getAllByRole('link').map((l) => l.textContent)).toEqual(['Overview', 'Manage Users', 'Settings'])
    expect(await screen.findByRole('link', { name: /All salary payments/ })).toHaveAttribute('href', '/admin/salary-payments')
  })

  it('settings shows the admin card with Sign Out, then the forms', async () => {
    mockApi(signedIn)
    renderAt('/admin/settings')
    const card = await screen.findByRole('region', { name: 'Marcus Vance' })
    expect(card).toHaveTextContent('Admin')
    expect(card).toHaveTextContent('ops@paysplit.dev')
    expect(card).toHaveTextContent('2025-01-15')
    expect(within(card).getByRole('button', { name: 'Sign Out' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Personal details' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Security' })).toBeInTheDocument()
  })

  it('admin sign-in is the Figma plain page and lands on Overview', async () => {
    let me: object = { status: 401, body: { error: 'unauthenticated', message: 'Please sign in.' } }
    const calls = mockApi({
      'GET /api/auth/me': () => me as { status: number; body: unknown },
      'POST /api/admin/auth/login': () => { me = signedIn['GET /api/auth/me']; return { status: 200, body: { user: admin } } },
      'GET /api/admin/stats': { status: 200, body: stats },
      'GET /api/admin/pay-ins': { status: 200, body: { runs: [] } },
    })
    const user = renderAt('/admin/login')
    expect(await screen.findByRole('heading', { name: 'Welcome back!', level: 1 })).toBeInTheDocument()
    expect(screen.getByRole('banner')).toHaveTextContent('Admin')
    expect(screen.getByRole('contentinfo')).toHaveTextContent(/PaySplit \d{4}/)
    expect(screen.queryByRole('link', { name: /Close/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Create One' })).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Forgot password' })).toHaveAttribute('href', '/admin/forgot-password')
    await user.type(screen.getByLabelText('Email'), 'ops@paysplit.dev')
    await user.type(screen.getByLabelText('Password'), 'UiAdmin2026!')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    expect(await screen.findByRole('heading', { name: 'Overview', level: 1 })).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.path).toBe('/api/admin/auth/login')
  })
})
