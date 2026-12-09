import { render, screen, waitFor, within } from '@testing-library/react'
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
  'GET /api/wallets': { status: 200, body: { wallets: [{ id: 'w1', name: 'Rent', category: 'rent', description: '', targetKobo: null, target: '', balanceKobo: 2500000, balance: '25,000.00', progressPercent: 0 }] } },
  'GET /api/beneficiaries': { status: 200, body: { beneficiaries: [] } },
}
const base = { reference: 'PS-1', source: 'Salary account', createdAt: '2026-12-05T09:00:00Z', attempts: 0, retrying: false }
const salary = { ...base, id: 't0', reference: 'salary:test:1', type: 'salary', description: 'Salary received', source: 'Employer payment', destination: 'Salary account', direction: 'in', amountKobo: 10000000, amount: '100,000.00', status: 'successful' }
const pending = { ...base, id: 't1', type: 'transfer', description: 'Transfer to Ahamad Musa', destination: 'Ahamad Musa · Access Bank · ****7890', direction: 'out', amountKobo: 1000000, amount: '10,000.00', status: 'pending', attempts: 1 }
const retrying = { ...pending, id: 't2', attempts: 2, retrying: true }
const detail = (tx: object, extra: object = {}) => ({
  ...tx, providerReference: '', failureReason: '', nextStep: '', feeKobo: 0, fee: '0.00', executionId: null, ruleId: null, trigger: '',
  receiptAvailable: false, lastAttemptAt: null, ...extra,
})

describe('Transactions', () => {
  it('lists transactions with Processing for pending transfers', async () => {
    mockApi({ ...signedIn, ...destinations, 'GET /api/transactions': { status: 200, body: { items: [pending, salary], nextCursor: '' } } })
    renderAt('/transactions')
    const table = await screen.findByRole('table', { name: 'Transaction & Splits History' })
    const row = await within(table).findByRole('row', { name: /Transfer to Ahamad Musa/ })
    expect(within(row).getByRole('link', { name: 'Transfer to Ahamad Musa' })).toHaveAttribute('href', '/transactions/t1')
    expect(within(row).getByText('PS-1')).toBeInTheDocument()
    expect(within(row).getByText('Processing')).toBeInTheDocument()
    expect(within(row).getByText('−₦10,000.00')).toBeInTheDocument()
    expect(within(table).getByText('+₦100,000.00')).toBeInTheDocument()
  })

  it('pending transfer with attempts shows Processing (attempt 2)', async () => {
    mockApi({ ...signedIn, ...destinations, 'GET /api/transactions': { status: 200, body: { items: [retrying], nextCursor: '' } } })
    renderAt('/transactions')
    expect(await screen.findByText('Processing (attempt 2)')).toBeInTheDocument()
  })

  it('filters by status and sends status=failed', async () => {
    const calls = mockApi({ ...signedIn, ...destinations, 'GET /api/transactions': { status: 200, body: { items: [], nextCursor: '' } } })
    const user = renderAt('/transactions')
    await user.click(await screen.findByRole('button', { name: 'Filters' }))
    await user.selectOptions(screen.getByLabelText('Status'), 'failed')
    await user.selectOptions(screen.getByLabelText('Wallet or beneficiary'), 'wallet:w1')
    await user.type(screen.getByLabelText('Search Transaction & Splits History'), 'rent')
    await waitFor(() => expect(calls.filter((c) => c.path === '/api/transactions').at(-1)!.url).toContain('q=rent'))
    expect(calls.filter((c) => c.path === '/api/transactions').every((c) => !c.url.includes('status='))).toBe(true)
    await user.click(screen.getByRole('button', { name: 'Apply filters' }))
    expect(await screen.findByText('No transactions match these filters.')).toBeInTheDocument()
    const last = calls.filter((c) => c.path === '/api/transactions').at(-1)!
    expect(last.url).toContain('status=failed')
    expect(last.url).toContain('walletId=w1')
    expect(last.url).toContain('q=rent')
  })

  it('pages with the cursor', async () => {
    const calls = mockApi({
      ...signedIn, ...destinations,
      'GET /api/transactions': () => calls.filter((c) => c.path === '/api/transactions').length === 1
        ? { status: 200, body: { items: [pending], nextCursor: 'c2' } }
        : { status: 200, body: { items: [salary], nextCursor: '' } },
    })
    const user = renderAt('/transactions')
    expect(await screen.findByRole('button', { name: 'Previous page' })).toBeDisabled()
    await user.click(await screen.findByRole('button', { name: 'Next page' }))
    expect(await screen.findByText('+₦100,000.00')).toBeInTheDocument()
    expect(screen.queryByText('−₦10,000.00')).toBeNull()
    expect(calls.filter((c) => c.path === '/api/transactions').at(-1)!.url).toContain('cursor=c2')
    expect(screen.getByRole('button', { name: 'Next page' })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: 'Previous page' }))
    expect(await screen.findByText('−₦10,000.00')).toBeInTheDocument()
  })

  it('offers statement downloads for the chosen period', async () => {
    mockApi({ ...signedIn, ...destinations, 'GET /api/transactions': { status: 200, body: { items: [], nextCursor: '' } } })
    const user = renderAt('/transactions')
    const open = await screen.findByRole('button', { name: 'Export Statement CSV' })
    expect(open).toHaveAttribute('aria-expanded', 'false')
    await user.click(open)
    const section = await screen.findByRole('region', { name: 'Download statement' })
    await user.clear(within(section).getByLabelText('From'))
    await user.type(within(section).getByLabelText('From'), '2026-11-01')
    await user.clear(within(section).getByLabelText('To'))
    await user.type(within(section).getByLabelText('To'), '2026-11-30')
    expect(within(section).getByRole('link', { name: 'Download CSV' })).toHaveAttribute('href', '/api/statements?from=2026-11-01&to=2026-11-30&format=csv')
    expect(within(section).getByRole('link', { name: 'Download PDF' })).toHaveAttribute('href', '/api/statements?from=2026-11-01&to=2026-11-30&format=pdf')
  })
})

describe('Transaction detail', () => {
  it('shows next step and no receipt for a failed transfer', async () => {
    const failed = { ...pending, status: 'failed' }
    mockApi({ ...signedIn, 'GET /api/transactions/t1': { status: 200, body: detail(failed, {
      failureReason: 'Account closed', executionId: 'e1', trigger: 'manual',
      nextStep: 'The money is back in your salary account. It will be included in your next split, or you can run a split now.',
    }) } })
    renderAt('/transactions/t1')
    expect(await screen.findByRole('heading', { name: 'Transfer to Ahamad Musa' })).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent('The money is back in your salary account.')
    expect(screen.getByText('Account closed')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Download receipt' })).toBeNull()
    expect(screen.getByRole('link', { name: 'See the split run' })).toHaveAttribute('href', '/splits')
  })

  it('shows a receipt link for a successful transaction', async () => {
    mockApi({ ...signedIn, 'GET /api/transactions/t1': { status: 200, body: detail({ ...pending, status: 'successful' }, {
      receiptAvailable: true, providerReference: 'MFDS-1',
    }) } })
    renderAt('/transactions/t1')
    expect(await screen.findByRole('link', { name: 'Download receipt' })).toHaveAttribute('href', '/api/transactions/t1/receipt.pdf')
    expect(screen.getByText('MFDS-1')).toBeInTheDocument()
    expect(screen.getByText('₦0.00')).toBeInTheDocument()
    // Empty fields are left out.
    expect(screen.queryByText('Failure reason')).toBeNull()
  })

  it('says when a transaction is not found', async () => {
    mockApi({ ...signedIn })
    renderAt('/transactions/nope')
    expect(await screen.findByText("We couldn't find that transaction.")).toBeInTheDocument()
  })
})

describe('Dashboard', () => {
  it('dashboard shows this month figures and Run now when canRunSplit', async () => {
    mockApi({
      ...signedIn, ...destinations,
      'GET /api/kyc': { status: 200, body: { status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******8901' } },
      'GET /api/salary-account': { status: 200, body: { status: 'ready', bankName: 'Wema', accountNumber: '7012345678', accountName: 'Ada Obi', balanceKobo: 6500000, balance: '65,000.00', recentPayments: [] } },
      'GET /api/salary-schedule': { status: 200, body: { day: 25, nextExpectedDate: '2026-12-25' } },
      'GET /api/dashboard': { status: 200, body: {
        month: 'December 2026', salaryReceivedKobo: 10000000, salaryReceived: '100,000.00', allocatedKobo: 3000000, allocated: '30,000.00',
        walletTotalKobo: 2500000, walletTotal: '25,000.00', unallocatedKobo: 6500000, unallocated: '65,000.00', activeRules: 2, canRunSplit: true,
      } },
      'GET /api/splits': { status: 200, body: { executions: [] } },
      'GET /api/transactions': { status: 200, body: { items: [pending, salary], nextCursor: '' } },
    })
    renderAt('/dashboard')
    const month = await screen.findByRole('region', { name: 'This month (December 2026)' })
    const split = within(month).getByRole('link', { name: 'Split Allocation' })
    expect(split).toHaveAttribute('href', '/splits')
    expect(within(month).getByText('₦30,000')).toBeInTheDocument()
    expect(within(month).getByText('30% of salary')).toBeInTheDocument()
    expect(within(month).getByText('2 rules running')).toBeInTheDocument()
    expect(within(month).getByRole('link', { name: 'Total in Wallets' })).toHaveAttribute('href', '/wallets')
    expect(within(month).getByText('₦25,000')).toBeInTheDocument()
    expect(within(month).getByRole('link', { name: 'Expected Next Split Run' })).toHaveAttribute('href', '/settings')
    expect(within(month).getByText('Fri 25 Dec 2026')).toBeInTheDocument()
    expect(within(month).getByText('Ready')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Run a split now' })).toHaveAttribute('href', '/splits')
    const recent = await screen.findByRole('region', { name: 'Recent Activity & Splits' })
    expect(await within(recent).findByRole('link', { name: /Transfer to Ahamad Musa/ })).toHaveAttribute('href', '/transactions/t1')
    expect(within(recent).getByRole('link', { name: 'View Full Ledger' })).toHaveAttribute('href', '/transactions')
    const wallets = screen.getByRole('region', { name: 'Wallets' })
    expect(await within(wallets).findByText('₦25,000')).toBeInTheDocument()
  })

  it('filters recent activity to wallets or beneficiaries', async () => {
    const calls = mockApi({
      ...signedIn, ...destinations,
      'GET /api/kyc': { status: 200, body: { status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******8901' } },
      'GET /api/transactions': { status: 200, body: { items: [pending], nextCursor: '' } },
    })
    const user = renderAt('/dashboard')
    const recent = await screen.findByRole('region', { name: 'Recent Activity & Splits' })
    await user.click(within(recent).getByRole('button', { name: 'Beneficiaries' }))
    await waitFor(() => expect(calls.filter((c) => c.path === '/api/transactions').at(-1)!.url).toContain('type=transfer'))
    await user.click(within(recent).getByRole('button', { name: 'Wallets' }))
    await waitFor(() => expect(calls.filter((c) => c.path === '/api/transactions').at(-1)!.url).toContain('type=wallet_allocation'))
  })

  it('charts money to wallets and beneficiaries by month, and splits the partition ring', async () => {
    const flow = (month: string, label: string, w: number, b: number) => ({
      month, label, toWalletsKobo: w, toWallets: (w / 100).toLocaleString('en-NG', { minimumFractionDigits: 2 }),
      toBeneficiariesKobo: b, toBeneficiaries: (b / 100).toLocaleString('en-NG', { minimumFractionDigits: 2 }),
    })
    const user = (mockApi({
      ...signedIn, ...destinations,
      'GET /api/kyc': { status: 200, body: { status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******8901' } },
      'GET /api/dashboard': { status: 200, body: {
        month: 'December 2026', salaryReceivedKobo: 10000000, salaryReceived: '100,000.00', allocatedKobo: 4000000, allocated: '40,000.00',
        walletTotalKobo: 3000000, walletTotal: '30,000.00', unallocatedKobo: 6000000, unallocated: '60,000.00', activeRules: 2, canRunSplit: true,
      } },
      'GET /api/dashboard/cash-flow': { status: 200, body: { months: [flow('2026-11', 'Nov 26', 2000000, 500000), flow('2026-12', 'Dec 26', 3000000, 1000000)] } },
    }), renderAt('/dashboard'))
    const chart = await screen.findByRole('region', { name: 'Salary Allocation & Split Cash Flow' })
    const dec = await within(chart).findByRole('button', { name: 'Dec 26: ₦30,000.00 to wallets, ₦10,000.00 to beneficiaries' })
    expect(dec).toHaveAttribute('aria-pressed', 'true')
    expect(within(chart).getByText('₦40,000')).toBeInTheDocument()
    expect(within(chart).getByText((_, el) => el?.tagName === 'SPAN' && el.textContent === '+60% from last month')).toBeInTheDocument()
    await user.click(within(chart).getByRole('button', { name: /^Nov 26/ }))
    expect(within(chart).getByText('₦25,000')).toBeInTheDocument()

    const ring = screen.getByRole('region', { name: 'Salary Partition' })
    expect(within(ring).getByText('₦60,000')).toBeInTheDocument()
    expect(within(ring).getByText('60% left')).toBeInTheDocument()
    expect(within(ring).getByRole('link', { name: /₦30,000 Wallets/ })).toHaveAttribute('href', '/wallets')
    expect(within(ring).getByRole('link', { name: /₦10,000 Beneficiaries/ })).toHaveAttribute('href', '/beneficiaries')
  })

  it('hides and shows the balance', async () => {
    mockApi({
      ...signedIn, ...destinations,
      'GET /api/kyc': { status: 200, body: { status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******8901' } },
      'GET /api/salary-account': { status: 200, body: { status: 'ready', bankName: 'Wema', accountNumber: '7012345678', accountName: 'Ada Obi', balanceKobo: 6500000, balance: '65,000.00', recentPayments: [] } },
    })
    const user = renderAt('/dashboard')
    const acct = await screen.findByRole('region', { name: 'Salary Account Balance' })
    expect(await within(acct).findByText('₦65,000')).toBeInTheDocument()
    expect(within(acct).getByText('******5678 Ada Obi')).toBeInTheDocument()
    await user.click(within(acct).getByRole('button', { name: 'Hide balance' }))
    expect(within(acct).queryByText('₦65,000')).toBeNull()
    await user.click(within(acct).getByRole('button', { name: 'Show balance' }))
    expect(within(acct).getByText('₦65,000')).toBeInTheDocument()
  })

  it('copies the salary account number', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    mockApi({
      ...signedIn, ...destinations,
      'GET /api/kyc': { status: 200, body: { status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******8901' } },
      'GET /api/salary-account': { status: 200, body: { status: 'ready', bankName: 'Wema', accountNumber: '7012345678', accountName: 'Ada Obi', balanceKobo: 0, balance: '0.00', recentPayments: [] } },
    })
    const user = renderAt('/dashboard')
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    await user.click(await screen.findByRole('button', { name: 'View Account Details' }))
    await user.click(await screen.findByRole('button', { name: 'Copy account number' }))
    expect(writeText).toHaveBeenCalledWith('7012345678')
    expect(await screen.findByRole('button', { name: 'Copy account number' })).toHaveTextContent('Copied')
  })
})

describe('Share and salary awaited', () => {
  const approved = {
    ...signedIn, ...destinations,
    'GET /api/kyc': { status: 200, body: { status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******8901' } },
    'GET /api/salary-account': { status: 200, body: { status: 'ready', bankName: 'Wema', accountNumber: '7012345678', accountName: 'Ada Obi', balanceKobo: 0, balance: '0.00', recentPayments: [] } },
  }

  it('share falls back to copy', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    mockApi(approved)
    const user = renderAt('/dashboard')
    Object.defineProperty(navigator, 'share', { value: undefined, configurable: true })
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    await user.click(await screen.findByRole('button', { name: 'View Account Details' }))
    await user.click(await screen.findByRole('button', { name: 'Share account details' }))
    expect(writeText).toHaveBeenCalledWith('Pay my salary into: Wema, 7012345678, Ada Obi')
    expect(await screen.findByRole('button', { name: 'Share account details' })).toHaveTextContent('Copied')
  })

  it('shares with the system sheet when the browser can', async () => {
    const share = vi.fn().mockResolvedValue(undefined)
    mockApi(approved)
    const user = renderAt('/dashboard')
    Object.defineProperty(navigator, 'share', { value: share, configurable: true })
    await user.click(await screen.findByRole('button', { name: 'View Account Details' }))
    await user.click(await screen.findByRole('button', { name: 'Share account details' }))
    expect(share).toHaveBeenCalledWith({ title: 'My salary account', text: 'Pay my salary into: Wema, 7012345678, Ada Obi' })
    Object.defineProperty(navigator, 'share', { value: undefined, configurable: true })
  })

  it('dashboard says salary still awaited', async () => {
    mockApi({ ...approved, 'GET /api/salary-schedule': { status: 200, body: { day: 5, nextExpectedDate: '2027-01-05', awaiting: true, awaitingDate: '2026-12-05' } } })
    renderAt('/dashboard')
    expect(await screen.findByText('Salary expected Sat 5 Dec 2026 hasn’t arrived yet.')).toBeInTheDocument()
  })

  it('shares a receipt file when the browser can share files', async () => {
    const share = vi.fn().mockResolvedValue(undefined)
    mockApi({ ...signedIn, 'GET /api/transactions/t1': { status: 200, body: detail({ ...pending, status: 'successful' }, { receiptAvailable: true }) } })
    const user = renderAt('/transactions/t1')
    await screen.findByRole('link', { name: 'Download receipt' })
    // The receipt is fetched as a file, then handed to the share sheet.
    const pdf = new Response('%PDF-1.3', { status: 200, headers: { 'Content-Type': 'application/pdf' } })
    vi.stubGlobal('fetch', vi.fn(async () => pdf))
    Object.defineProperty(navigator, 'share', { value: share, configurable: true })
    Object.defineProperty(navigator, 'canShare', { value: () => true, configurable: true })
    await user.click(screen.getByRole('button', { name: 'Share receipt' }))
    expect(share).toHaveBeenCalledTimes(1)
    const files = share.mock.calls[0][0].files as File[]
    expect(files[0].name).toBe('paysplit-receipt-PS-1.pdf')
    Object.defineProperty(navigator, 'share', { value: undefined, configurable: true })
    Object.defineProperty(navigator, 'canShare', { value: undefined, configurable: true })
  })
})
