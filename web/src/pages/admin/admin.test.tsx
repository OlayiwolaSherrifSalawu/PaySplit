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

const admin = { ...customer, id: 'a1', role: 'admin', email: 'ops@paysplit.dev' }
const signedIn = { 'GET /api/auth/me': { status: 200, body: { user: admin } } }
const ada = {
  id: 'u1', name: 'Ada Obi', email: 'ada@x.com', kycStatus: 'approved', closed: false, eligible: true, ineligibleReason: '', createdAt: '2026-12-01T09:00:00Z',
}
const bayo = {
  ...ada, id: 'u2', name: 'Bayo Ade', email: 'bayo@x.com', kycStatus: 'in_progress', eligible: false,
  ineligibleReason: 'Identity verification not finished',
}
const detail = (u: typeof ada) => ({
  ...u, phone: '+2348012345678', balanceKobo: 500000, balance: '5,000.00', payments: [],
  salaryAccount: u.eligible ? { bankName: 'Wema Bank', accountNumber: '******7890', accountName: 'PaySplit/Ada Obi' } : null,
})
const rule = {
  id: 'r1', name: 'Rent first', destinationCategory: 'rent', destinationType: 'wallet', destinationId: 'w1', destinationLabel: 'Rent',
  destinationActive: true, amountKind: 'fixed', amountKobo: 3000000, amount: '30,000.00', percent: '', priority: 1, status: 'active',
}
const userRoutes = (u: typeof ada, extra: object = {}) => ({
  [`GET /api/admin/users/${u.id}`]: { status: 200, body: detail(u) },
  [`GET /api/admin/users/${u.id}/wallets`]: { status: 200, body: { wallets: [] } },
  [`GET /api/admin/users/${u.id}/beneficiaries`]: { status: 200, body: { beneficiaries: [] } },
  [`GET /api/admin/users/${u.id}/split-rules`]: { status: 200, body: { rules: [] } },
  [`GET /api/admin/users/${u.id}/splits`]: { status: 200, body: { executions: [] } },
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
  it('lists users and marks ineligible ones with the reason', async () => {
    const calls = mockApi({ ...signedIn, 'GET /api/admin/users': { status: 200, body: { items: [ada, bayo], page: 1, pages: 1, total: 2 } } })
    const user = renderAt('/admin/users')
    const list = await screen.findByRole('list', { name: 'Customers' })
    const bayoRow = (await within(list).findByText('Bayo Ade')).closest('li')!
    expect(bayoRow).toHaveTextContent('Not eligible: Identity verification not finished')
    expect(bayoRow).toHaveTextContent('In progress')
    expect(within(list).getByText('Ada Obi').closest('li')!).toHaveTextContent('Eligible for pay-in')
    expect(within(list).getByRole('link', { name: 'Ada Obi' })).toHaveAttribute('href', '/admin/users/u1')
    await user.type(screen.getByLabelText('Search by name or email'), 'bayo')
    await user.click(screen.getByRole('button', { name: 'Search' }))
    await vi.waitFor(() => expect(calls.some((c) => c.url.includes('q=bayo'))).toBe(true))
  })

  it('a closed account is marked Closed and gets no pay-in', async () => {
    const cleo = { ...ada, id: 'u3', name: 'Cleo Eze', closed: true, eligible: false, ineligibleReason: 'Account closed' }
    mockApi({ ...signedIn, 'GET /api/admin/users': { status: 200, body: { items: [cleo], page: 1, pages: 1, total: 1 } } })
    renderAt('/admin/users')
    const list = await screen.findByRole('list', { name: 'Customers' })
    const row = (await within(list).findByText('Cleo Eze')).closest('li')!
    expect(within(row).getByText('Closed')).toBeInTheDocument()
    expect(row).toHaveTextContent('Not eligible: Account closed')
  })

  it('pay-in panel is absent for an ineligible user', async () => {
    mockApi({ ...signedIn, ...userRoutes(bayo) })
    renderAt('/admin/users/u2')
    expect(await screen.findByRole('heading', { name: 'Bayo Ade', level: 1 })).toBeInTheDocument()
    expect(screen.getByText('Not eligible: Identity verification not finished')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Send salary' })).not.toBeInTheDocument()
  })

  it('pay-in posts userId and opens the run page', async () => {
    const calls = mockApi({
      ...signedIn,
      ...userRoutes(ada, {
        'GET /api/admin/users/u1/split-rules': { status: 200, body: { rules: [rule, { ...rule, id: 'r2', name: 'Holiday', status: 'draft' }] } },
      }),
      'POST /api/admin/pay-ins': { status: 200, body: { id: 'p1', outcome: 'credited', reference: 'SIM-1' } },
      'GET /api/admin/pay-ins/p1': { status: 200, body: run },
    })
    const user = renderAt('/admin/users/u1')
    const panel = await screen.findByRole('region', { name: 'Send a test salary' })
    const willRun = await within(panel).findByRole('list', { name: 'Rules that will run' })
    expect(willRun).toHaveTextContent('Rent first')
    expect(willRun).not.toHaveTextContent('Holiday')
    await user.type(within(panel).getByLabelText('Amount (₦)'), '100000')
    await user.click(within(panel).getByRole('button', { name: 'Send salary' }))
    expect(await screen.findByRole('heading', { name: 'Pay-in to Ada Obi', level: 1 })).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ userId: 'u1', amount: '100000' })
    const table = await screen.findByRole('table', { name: 'Split by rule' })
    expect(within(table).getByText('Rent')).toBeInTheDocument()
    expect(screen.getByText('Split successful')).toBeInTheDocument()
  })

  it('run page says waiting until the salary is confirmed', async () => {
    mockApi({ ...signedIn, 'GET /api/admin/pay-ins/p2': { status: 200, body: { ...run, id: 'p2', salaryConfirmed: false, split: null } } })
    renderAt('/admin/pay-ins/p2')
    expect(await screen.findByText('Waiting for the provider to confirm the salary…')).toBeInTheDocument()
    expect(screen.queryByText('Split successful')).not.toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
  })

  it('user detail shows masked account numbers', async () => {
    mockApi({
      ...signedIn,
      ...userRoutes(ada, {
        'GET /api/admin/users/u1/beneficiaries': { status: 200, body: { beneficiaries: [
          { id: 'b1', bankName: 'GTBank', accountNumber: '******4321', accountName: 'Bola Ade', nickname: '', category: 'family' },
        ] } },
      }),
    })
    renderAt('/admin/users/u1')
    expect(await screen.findByText(/\*{6}7890/)).toBeInTheDocument()
    expect(await screen.findByText(/\*{6}4321/)).toBeInTheDocument()
    expect(screen.getByText('₦5,000.00')).toBeInTheDocument()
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
})
