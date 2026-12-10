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
  id: 'r1', name: 'Rent', destinationCategory: 'rent', destinationType: 'wallet', destinationId: 'w1', destinationLabel: 'Rent', destinationActive: true,
  amountKind: 'percent', percentBps: 3000, percent: '30', priority: 1, status: 'draft',
}
const empty = { 'GET /api/splits': { status: 200, body: { executions: [] } } }
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

// The rules page follows the Figma (node 6057:29667): an allocation panel,
// the "All Salary Rules" table, and a "Create Split Rule" modal.
async function openCreate(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('button', { name: 'Add New Rule' }))
  return screen.findByRole('dialog', { name: 'Create Split Rule' })
}

async function fillRent(user: ReturnType<typeof userEvent.setup>, dialog: HTMLElement) {
  await user.type(within(dialog).getByLabelText('Rule Name'), 'Rent')
  await user.selectOptions(within(dialog).getByLabelText('Priority'), '1')
  await user.click(within(dialog).getByRole('radio', { name: /Move to Wallet/ }))
  await user.selectOptions(within(dialog).getByLabelText('Select Wallet'), await within(dialog).findByRole('option', { name: 'Rent (balance ₦0.00)' }))
  await user.click(within(dialog).getByRole('button', { name: 'Percentage (%)' }))
  await user.type(within(dialog).getByLabelText('Percentage of each salary (%)'), '30')
}

const rentBody = { name: 'Rent', destinationType: 'wallet', destinationId: 'w1', amountKind: 'percent', amount: '', percent: '30', priority: 1 }

describe('Split rules', () => {
  it('creates a rule in the modal and activates it, after showing the whole rule', async () => {
    let rules: unknown[] = []
    const calls = mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': () => ({ status: 200, body: { rules } }),
      'POST /api/split-rules': () => {
        rules = [rentRule]
        return { status: 201, body: rentRule }
      },
      'POST /api/split-rules/r1/activate': () => {
        rules = [{ ...rentRule, status: 'active' }]
        return { status: 200, body: rules[0] }
      },
    })
    const user = renderAt('/splits')
    expect(await screen.findByText(/No split rules yet/)).toBeInTheDocument()
    const dialog = await openCreate(user)
    expect(within(dialog).getByLabelText('Rule Name')).toHaveFocus()
    await fillRent(user, dialog)
    expect(within(dialog).getByText('Rent gets 30% of each salary, as priority 1 of 10.')).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: 'Activate Split Rule' }))
    expect(await screen.findByText('Rent is active. It runs on every salary from now on.')).toBeInTheDocument()
    expect(screen.queryByRole('dialog')).toBeNull()
    const posts = calls.filter((c) => c.method === 'POST')
    expect(posts.map((c) => c.path)).toEqual(['/api/split-rules', '/api/split-rules/r1/activate'])
    expect(posts[0].body).toEqual(rentBody)
    const table = await screen.findByRole('table', { name: 'All Salary Rules' })
    const row = within(table).getByRole('link', { name: 'Rent' }).closest('tr')!
    expect(within(row).getByText('30%')).toBeInTheDocument()
    expect(await within(row).findByText('Active')).toBeInTheDocument()
  })

  it('saves a draft without activating it', async () => {
    const calls = mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [] } },
      'POST /api/split-rules': { status: 201, body: rentRule },
    })
    const user = renderAt('/splits')
    const dialog = await openCreate(user)
    await fillRent(user, dialog)
    await user.click(within(dialog).getByRole('button', { name: 'Save as draft' }))
    expect(await screen.findByText('Rent saved as a draft. Activate it from the table when you’re ready.')).toBeInTheDocument()
    expect(calls.filter((c) => c.method === 'POST').map((c) => c.path)).toEqual(['/api/split-rules'])
  })

  it('keeps the rule as a draft and says why when activation is refused', async () => {
    mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [] } },
      'POST /api/split-rules': { status: 201, body: rentRule },
      'POST /api/split-rules/r1/activate': { status: 403, body: { error: 'kyc_required', message: 'Verify your identity to use this feature.', nextStep: 'identity' } },
    })
    const user = renderAt('/splits')
    const dialog = await openCreate(user)
    await fillRent(user, dialog)
    await user.click(within(dialog).getByRole('button', { name: 'Activate Split Rule' }))
    expect(await screen.findByText('Rent was saved as a draft. Verify your identity to use this feature.')).toBeInTheDocument()
  })

  it('checks the form before sending anything', async () => {
    const calls = mockApi({ ...signedIn, ...destinations, ...empty, 'GET /api/split-rules': { status: 200, body: { rules: [] } } })
    const user = renderAt('/splits')
    const dialog = await openCreate(user)
    await user.click(within(dialog).getByRole('button', { name: 'Activate Split Rule' }))
    expect(within(dialog).getByText('Give the rule a name')).toBeInTheDocument()
    expect(within(dialog).getByText('Choose a destination type')).toBeInTheDocument()
    await user.click(within(dialog).getByRole('radio', { name: /Send to Beneficiary/ }))
    await user.type(within(dialog).getByLabelText('Amount (₦)'), '12.345')
    await user.click(within(dialog).getByRole('button', { name: 'Activate Split Rule' }))
    expect(within(dialog).getByText('Choose a beneficiary')).toBeInTheDocument()
    expect(within(dialog).getByText('Enter an amount like 20000 or 20000.50')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
  })

  it('opens the modal from the dashboard checklist link', async () => {
    mockApi({ ...signedIn, ...destinations, ...empty, 'GET /api/split-rules': { status: 200, body: { rules: [] } } })
    renderAt('/splits#new-rule-form')
    expect(await screen.findByRole('dialog', { name: 'Create Split Rule' })).toBeInTheDocument()
  })

  it('closes the modal on Escape and gives focus back to the button', async () => {
    mockApi({ ...signedIn, ...destinations, ...empty, 'GET /api/split-rules': { status: 200, body: { rules: [] } } })
    const user = renderAt('/splits')
    await openCreate(user)
    await user.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(screen.getByRole('button', { name: 'Add New Rule' })).toHaveFocus()
  })

  it('opens the modal with the destination chosen when it arrives from a wallet', async () => {
    mockApi({ ...signedIn, ...destinations, ...empty, 'GET /api/split-rules': { status: 200, body: { rules: [] } } })
    renderAt('/splits?destination=wallet:w1')
    const dialog = await screen.findByRole('dialog', { name: 'Create Split Rule' })
    expect(within(dialog).getByRole('radio', { name: /Move to Wallet/ })).toBeChecked()
    await within(dialog).findByRole('option', { name: 'Rent (balance ₦0.00)' })
    expect(within(dialog).getByLabelText('Select Wallet')).toHaveValue('w1')
  })

  it('tells an unverified customer why a rule cannot be activated', async () => {
    mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [rentRule] } },
      'POST /api/split-rules/r1/activate': { status: 403, body: { error: 'kyc_required', message: 'Verify your identity to use this feature.', nextStep: 'identity' } },
    })
    const user = renderAt('/splits')
    await user.click(await screen.findByRole('button', { name: 'Activate Rent' }))
    await user.click(await screen.findByRole('button', { name: 'Confirm activation' }))
    expect(await screen.findByText('Verify your identity to use this feature.')).toBeInTheDocument()
  })

  it('asks for confirmation before activating, showing the whole rule', async () => {
    const calls = mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [rentRule] } },
      'POST /api/split-rules/r1/activate': { status: 200, body: { ...rentRule, status: 'active' } },
    })
    const user = renderAt('/splits')
    await user.click(await screen.findByRole('button', { name: 'Activate Rent' }))
    const review = await screen.findByRole('group', { name: 'Activate rule?' })
    expect(within(review).getByText('Percentage: 30% of each salary')).toBeInTheDocument()
    expect(within(review).getByText('Wallet: Rent')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
    await user.click(within(review).getByRole('button', { name: 'Confirm activation' }))
    expect(calls.filter((c) => c.method === 'POST' && c.path === '/api/split-rules/r1/activate')).toHaveLength(1)
  })

  it('filters and searches the rule table', async () => {
    const paused = { ...rentRule, id: 'r2', name: 'Savings', destinationId: 'w2', destinationLabel: 'Savings', status: 'paused' }
    mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [rentRule, paused] } },
    })
    const user = renderAt('/splits')
    const tray = await screen.findByRole('region', { name: 'All Salary Rules' })
    expect(await within(tray).findByRole('link', { name: 'Savings' })).toBeInTheDocument()
    await user.click(within(tray).getByRole('button', { name: 'Paused' }))
    expect(within(tray).getByRole('button', { name: 'Paused' })).toHaveAttribute('aria-pressed', 'true')
    expect(within(tray).queryByRole('link', { name: 'Rent' })).toBeNull()
    expect(within(tray).getByRole('link', { name: 'Savings' })).toBeInTheDocument()
    await user.click(within(tray).getByRole('button', { name: 'All' }))
    await user.type(within(tray).getByRole('searchbox', { name: 'Search rules' }), 'ren')
    expect(within(tray).getByRole('link', { name: 'Rent' })).toBeInTheDocument()
    expect(within(tray).queryByRole('link', { name: 'Savings' })).toBeNull()
  })

  it('shows when each rule was created and what it received this month', async () => {
    const line = { ruleId: 'r1', destinationType: 'wallet', destinationLabel: 'Rent', requestedKobo: 3000000, requested: '30,000.00',
      allocatedKobo: 3000000, allocated: '30,000.00', outcome: 'allocated', reason: '', priority: 1, entryId: 'en1' }
    mockApi({
      ...signedIn, ...destinations,
      'GET /api/split-rules': { status: 200, body: { rules: [{ ...rentRule, status: 'active', createdAt: '2026-11-21T11:00:00Z' }] } },
      'GET /api/splits': { status: 200, body: { executions: [
        { id: 'e2', trigger: 'manual', status: 'successful', createdAt: new Date().toISOString(), baseKobo: 10000000, base: '100,000.00', availableKobo: 2000000,
          available: '20,000.00', allocatedKobo: 1500000, allocated: '15,000.00', walletsKobo: 1500000, wallets: '15,000.00', beneficiariesKobo: 0, beneficiaries: '0.00',
          remainingKobo: 500000, remaining: '5,000.00', lines: [{ ...line, allocatedKobo: 1500000, allocated: '15,000.00', entryId: 'en2' }] },
        { id: 'e1', trigger: 'auto', status: 'successful', createdAt: new Date().toISOString(), baseKobo: 10000000, base: '100,000.00', availableKobo: 10000000,
          available: '100,000.00', allocatedKobo: 3000000, allocated: '30,000.00', walletsKobo: 3000000, wallets: '30,000.00', beneficiariesKobo: 0, beneficiaries: '0.00',
          remainingKobo: 7000000, remaining: '70,000.00', lines: [line] },
        { id: 'e0', trigger: 'auto', status: 'successful', createdAt: '2025-01-05T10:00:00Z', baseKobo: 10000000, base: '100,000.00', availableKobo: 10000000,
          available: '100,000.00', allocatedKobo: 3000000, allocated: '30,000.00', walletsKobo: 3000000, wallets: '30,000.00', beneficiariesKobo: 0, beneficiaries: '0.00',
          remainingKobo: 7000000, remaining: '70,000.00', lines: [line] },
      ] } },
    })
    renderAt('/splits')
    const table = await screen.findByRole('table', { name: 'All Salary Rules' })
    const row = (await within(table).findByRole('link', { name: 'Rent' })).closest('tr')!
    expect(within(row).getByText('Nov 21, 2026 | 12:00PM')).toBeInTheDocument()
    expect(await within(row).findByText('₦45,000')).toBeInTheDocument()
  })

  it('shows how the last salary was allocated', async () => {
    const line = { ruleId: 'r1', destinationType: 'wallet', destinationLabel: 'Rent', requestedKobo: 3000000, requested: '30,000.00',
      allocatedKobo: 3000000, allocated: '30,000.00', outcome: 'allocated', reason: '', priority: 1, entryId: 'en1' }
    mockApi({
      ...signedIn, ...destinations,
      'GET /api/split-rules': { status: 200, body: { rules: [] } },
      'GET /api/splits': { status: 200, body: { executions: [
        { id: 'e1', trigger: 'auto', status: 'successful', createdAt: '2026-12-01T10:00:00Z', baseKobo: 10000000, base: '100,000.00', availableKobo: 10000000,
          available: '100,000.00', allocatedKobo: 4000000, allocated: '40,000.00', walletsKobo: 4000000, wallets: '40,000.00', beneficiariesKobo: 0, beneficiaries: '0.00',
          remainingKobo: 6000000, remaining: '60,000.00',
          lines: [line, { ...line, ruleId: 'r2', destinationLabel: 'Savings', allocatedKobo: 1000000, allocated: '10,000.00' }] },
      ] } },
    })
    renderAt('/splits')
    const summary = await screen.findByRole('region', { name: 'Salary allocation' })
    expect(await within(summary).findByText('Total Allocated')).toBeInTheDocument()
    expect(within(summary).getByText('Monthly Salary Baseline').nextSibling).toHaveTextContent('₦100,000')
    expect(within(summary).getByText('Total Allocated').nextSibling).toHaveTextContent('₦40,000')
    expect(within(summary).getByText('Spend Account Remainder').nextSibling).toHaveTextContent('₦60,000')
    expect(within(summary).getByText(/Allocation Progress:/)).toHaveTextContent('Allocation Progress: 40% of Salary')
    expect(within(summary).getByText('₦60,000 unallocated')).toBeInTheDocument()
    const legend = within(summary).getByRole('list', { name: 'Where the money went' })
    expect(within(legend).getByText('Savings')).toBeInTheDocument()
    expect(within(legend).getByText('Spend Balance')).toBeInTheDocument()
  })

  it('edits a rule in the modal with a PATCH', async () => {
    const calls = mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [rentRule] } },
      'PATCH /api/split-rules/r1': { status: 200, body: { ...rentRule, priority: 3 } },
    })
    const user = renderAt('/splits')
    await user.click(await screen.findByRole('button', { name: 'Edit Rent' }))
    const dialog = await screen.findByRole('dialog', { name: 'Edit Split Rule' })
    expect(within(dialog).getByRole('radio', { name: /Move to Wallet/ })).toBeDisabled()
    await user.selectOptions(within(dialog).getByLabelText('Priority'), '3')
    await user.click(within(dialog).getByRole('button', { name: 'Save changes' }))
    expect(calls.find((c) => c.method === 'PATCH')?.body).toEqual({ name: 'Rent', amountKind: 'percent', amount: '', percent: '30', priority: 3 })
    expect(await screen.findByText('Rent saved.')).toBeInTheDocument()
  })

  it('asks before deleting a rule, and Cancel deletes nothing', async () => {
    const calls = mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [rentRule] } },
      'DELETE /api/split-rules/r1': { status: 204 },
    })
    const user = renderAt('/splits')
    await user.click(await screen.findByRole('button', { name: 'Delete Rent' }))
    const ask = screen.getByRole('group', { name: 'Delete Rent?' })
    expect(within(ask).getByRole('button', { name: 'Yes, delete' })).toHaveFocus()
    await user.click(within(ask).getByRole('button', { name: 'Cancel' }))
    expect(calls.some((c) => c.method === 'DELETE')).toBe(false)
    expect(screen.getByRole('button', { name: 'Delete Rent' })).toHaveFocus()
    await user.click(screen.getByRole('button', { name: 'Delete Rent' }))
    await user.click(screen.getByRole('button', { name: 'Yes, delete' }))
    expect(calls.some((c) => c.method === 'DELETE' && c.path === '/api/split-rules/r1')).toBe(true)
  })

  it('tells an unverified customer what is locked and where to finish', async () => {
    mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [] } },
      'GET /api/kyc': { status: 200, body: { status: 'in_progress', nextStep: 'identity', country: 'NG', phoneMasked: '', idType: '', idMasked: '', attemptsLeft: 3, lastFailure: '' } },
    })
    renderAt('/splits')
    expect(await screen.findByText('Finish identity verification to activate rules, run splits and move money.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Continue verification' })).toHaveAttribute('href', '/onboarding')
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
    const posts = calls.filter((c) => c.method === 'POST' && c.path === '/api/splits/run')
    expect(posts).toHaveLength(1)
    expect(posts[0].body).toEqual({ requestId: expect.stringMatching(uuidPattern) })
  })
})

describe('Run now with no new salary', () => {
  it('says the salary was already split, and offers no run', async () => {
    mockApi({
      ...signedIn, ...destinations, ...empty,
      'GET /api/split-rules': { status: 200, body: { rules: [{ ...rentRule, status: 'active' }] } },
      'GET /api/splits/preview': { status: 200, body: { availableKobo: 0, available: '0.00', allocatedKobo: 0, allocated: '0.00', lines: [] } },
    })
    const user = renderAt('/splits')
    await user.click(await screen.findByRole('button', { name: 'Preview split' }))
    const run = await screen.findByRole('region', { name: 'Run now' })
    expect(await within(run).findByText(/no new salary to split/)).toBeInTheDocument()
    expect(within(run).queryByRole('button', { name: 'Run split now' })).not.toBeInTheDocument()
  })
})

describe('Split history', () => {
  it('shows each run with its lines and live transfer status', async () => {
    mockApi({
      ...signedIn, ...destinations,
      'GET /api/split-rules': { status: 200, body: { rules: [] } },
      'GET /api/splits': { status: 200, body: { executions: [{
        id: 'e1', trigger: 'auto', status: 'pending', createdAt: '2026-12-08T10:00:00Z', baseKobo: 10000000, base: '100,000.00', availableKobo: 10000000, available: '100,000.00',
        allocatedKobo: 5000000, allocated: '50,000.00', walletsKobo: 0, wallets: '0.00', beneficiariesKobo: 5000000, beneficiaries: '50,000.00', remainingKobo: 5000000, remaining: '50,000.00',
        lines: [{ destinationType: 'beneficiary', destinationLabel: 'Ahamad Musa · Access Bank', requestedKobo: 5000000, requested: '50,000.00', allocatedKobo: 5000000, allocated: '50,000.00', outcome: 'allocated', transferStatus: 'pending' }],
      }] } },
    })
    renderAt('/splits')
    const history = await screen.findByRole('region', { name: 'Split history' })
    expect(await within(history).findByText('Automatic · Pending')).toBeInTheDocument()
    expect(within(history).getByText('₦50,000.00 requested → ₦50,000.00 moved · Sending')).toBeInTheDocument()
  })
})

describe('Split history breakdown', () => {
  it('history shows totals, requested vs moved, and links lines to transactions', async () => {
    const line = { destinationType: 'wallet', destinationLabel: 'Rent', requestedKobo: 3000000, requested: '30,000.00', allocatedKobo: 3000000,
      allocated: '30,000.00', outcome: 'allocated', reason: '', priority: 1, entryId: 'en1' }
    mockApi({
      ...signedIn, ...destinations,
      'GET /api/split-rules': { status: 200, body: { rules: [] } },
      'GET /api/splits': { status: 200, body: { executions: [{
        id: 'e1', trigger: 'manual', status: 'partial', createdAt: '2026-12-08T10:00:00Z', baseKobo: 10000000, base: '100,000.00',
        availableKobo: 10000000, available: '100,000.00', allocatedKobo: 4000000, allocated: '40,000.00',
        walletsKobo: 3000000, wallets: '30,000.00', beneficiariesKobo: 1000000, beneficiaries: '10,000.00', remainingKobo: 6000000, remaining: '60,000.00',
        lines: [
          line,
          { ...line, destinationType: 'beneficiary', destinationLabel: 'Mum · Access Bank', requestedKobo: 1000000, requested: '10,000.00', allocatedKobo: 1000000,
            allocated: '10,000.00', priority: 2, entryId: 'en2', transferStatus: 'success' },
          { ...line, destinationLabel: 'Car', requestedKobo: 99999900, requested: '999,999.00', allocatedKobo: 0, allocated: '0.00',
            outcome: 'skipped_insufficient_funds', reason: 'Not enough left in salary', priority: 3, entryId: null },
        ],
      }] } },
    })
    renderAt('/splits')
    const history = await screen.findByRole('region', { name: 'Split history' })
    const totals = await within(history).findByRole('list', { name: 'Totals' })
    expect(within(totals).getByText('Available to split').nextSibling).toHaveTextContent('₦100,000.00')
    expect(within(totals).getByText('To wallets').nextSibling).toHaveTextContent('₦30,000.00')
    expect(within(totals).getByText('To beneficiaries').nextSibling).toHaveTextContent('₦10,000.00')
    expect(within(totals).getByText('Left in salary').nextSibling).toHaveTextContent('₦60,000.00')
    const rent = within(history).getByRole('link', { name: /#1 Rent/ })
    expect(rent).toHaveAttribute('href', '/transactions/en1')
    expect(rent).toHaveTextContent('₦30,000.00 requested → ₦30,000.00 moved')
    expect(within(history).getByRole('link', { name: /#2 Mum/ })).toHaveTextContent('Sent')
    const car = within(history).getByText(/#3 Car/).closest('li')!
    expect(car).toHaveTextContent('₦999,999.00 requested → ₦0.00 moved · Not enough left in salary')
    expect(within(car).queryByRole('link')).toBeNull()
  })
})

describe('Wallet withdraw', () => {
  const wallet = { id: 'w1', name: 'Rent', category: 'rent', description: '', targetKobo: null, target: '', balanceKobo: 500000, balance: '5,000.00', progressPercent: 0, createdAt: '2026-12-01T10:00:00Z' }
  const wallets = {
    'GET /api/wallets/w1': { status: 200, body: wallet },
    'GET /api/wallets/w1/activity': { status: 200, body: { allocatedKobo: 500000, allocated: '5,000.00', movedBackKobo: 0, movedBack: '0.00' } },
    'GET /api/split-rules': { status: 200, body: { rules: [] } },
    'GET /api/transactions': { status: 200, body: { items: [], nextCursor: '' } },
  }
  const moved = { status: 200, body: { id: 'w1', name: 'Rent', targetKobo: null, target: '', balanceKobo: 400000, balance: '4,000.00', progressPercent: 0 } }

  it('withdraw shows a review with the fee before moving', async () => {
    const calls = mockApi({ ...signedIn, ...wallets, 'POST /api/wallets/w1/withdraw': moved })
    const user = renderAt('/wallets/w1')
    await user.type(await screen.findByLabelText('Amount to move to salary (₦)'), '1000')
    await user.click(screen.getByRole('button', { name: 'Move to salary' }))
    const review = await screen.findByRole('group', { name: 'Review move' })
    expect(within(review).getByText('Move ₦1000 from Rent to your salary account. Fee: ₦0.00')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
    await user.click(within(review).getByRole('button', { name: 'Confirm move' }))
    expect(await screen.findByText('₦1000 moved to your salary account.')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ amount: '1000', requestId: expect.stringMatching(uuidPattern) })
  })

  it('reuses the request ID when a failed move is retried', async () => {
    let attempts = 0
    const calls = mockApi({
      ...signedIn, ...wallets,
      'POST /api/wallets/w1/withdraw': () => (++attempts === 1 ? { status: 500, body: { error: 'internal_error', message: 'Something went wrong. Please try again.' } } : moved),
    })
    const user = renderAt('/wallets/w1')
    await user.type(await screen.findByLabelText('Amount to move to salary (₦)'), '1000')
    await user.click(screen.getByRole('button', { name: 'Move to salary' }))
    await user.click(await screen.findByRole('button', { name: 'Confirm move' }))
    expect(await screen.findByText('Something went wrong. Please try again.')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Confirm move' }))
    expect(await screen.findByText('₦1000 moved to your salary account.')).toBeInTheDocument()
    const posts = calls.filter((c) => c.method === 'POST')
    expect(posts).toHaveLength(2)
    expect((posts[1].body as { requestId: string }).requestId).toBe((posts[0].body as { requestId: string }).requestId)
  })
})

describe('Rule page', () => {
  it('shows the configuration and why a run was skipped', async () => {
    mockApi({
      ...signedIn,
      'GET /api/split-rules/r1': { status: 200, body: { ...rentRule, status: 'active' } },
      'GET /api/split-rules/r1/history': { status: 200, body: { runs: [
        { executionId: 'e2', createdAt: '2026-12-05T09:00:00Z', trigger: 'auto', requestedKobo: 9000000, requested: '90,000.00',
          allocatedKobo: 0, allocated: '0.00', availableBeforeKobo: 4000000, availableBefore: '40,000.00',
          outcome: 'skipped_insufficient_funds', reason: 'Not enough left in salary', entryId: null },
        { executionId: 'e1', createdAt: '2026-11-05T09:00:00Z', trigger: 'manual', requestedKobo: 3000000, requested: '30,000.00',
          allocatedKobo: 3000000, allocated: '30,000.00', availableBeforeKobo: 10000000, availableBefore: '100,000.00',
          outcome: 'allocated', reason: '', entryId: 'j1' },
      ] } },
    })
    renderAt('/splits/rules/r1')
    expect(await screen.findByRole('heading', { name: 'Rent' })).toBeInTheDocument()
    expect(screen.getByText('Wallet: Rent')).toBeInTheDocument()
    expect(screen.getByText('Percentage: 30% of each salary')).toBeInTheDocument()
    const runs = await screen.findByRole('region', { name: 'Run history' })
    expect(await within(runs).findByText('Skipped: needed ₦90,000.00, ₦40,000.00 was left')).toBeInTheDocument()
    expect(within(runs).getByText('₦30,000.00 allocated')).toBeInTheDocument()
  })

  it('says when a rule is not found', async () => {
    mockApi({ ...signedIn })
    renderAt('/splits/rules/nope')
    expect(await screen.findByText("We couldn't find that rule.")).toBeInTheDocument()
  })
})
