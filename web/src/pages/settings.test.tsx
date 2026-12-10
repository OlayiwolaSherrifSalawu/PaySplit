import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { customer, loggedOut, mockApi } from '../test/mockApi'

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
const kyc = (status: string) => ({ 'GET /api/kyc': { status: 200, body: { status, nextStep: status === 'approved' ? 'done' : 'identity', country: 'NG', phone: '', idType: '', idLast4: '', failureReason: '', attemptsLeft: 3 } } })
const unsetSalary = { 'GET /api/salary-schedule': { status: 200, body: { day: 0, nextExpectedDate: '' } } }
const prefs = (salaryEmail = true) => ({
  channels: ['email'],
  events: [
    { event: 'salary_received', label: 'Salary received', required: false, channels: { email: salaryEmail } },
    { event: 'split_summary', label: 'Split summary', required: false, channels: { email: true } },
    { event: 'transfer_failed', label: 'Failed transfers (always on)', required: true, channels: { email: true } },
  ],
})

describe('Settings', () => {
  it('settings changes the password and shows confirmation', async () => {
    const calls = mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'POST /api/auth/me/password': { status: 200, body: { message: 'Password changed. Other devices have been signed out.' } },
    })
    const user = renderAt('/settings')
    const form = await screen.findByRole('region', { name: 'Security' })
    await user.click(within(form).getByRole('button', { name: 'Change password' }))
    await user.type(within(form).getByLabelText('Current password'), 'Salary2026')
    await user.type(within(form).getByLabelText('New password'), 'Payday2027')
    await user.type(within(form).getByLabelText('Confirm new password'), 'Payday2027')
    await user.click(within(form).getByRole('button', { name: 'Save new password' }))
    expect(await within(form).findByText('Password changed. Other devices have been signed out.')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ currentPassword: 'Salary2026', newPassword: 'Payday2027', confirmPassword: 'Payday2027' })
    expect(within(form).getByLabelText('Current password')).toHaveValue('')
  })

  it('a wrong current password shows on its field', async () => {
    mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'POST /api/auth/me/password': { status: 400, body: { error: 'validation_failed', message: 'Please fix the highlighted fields.', fields: { currentPassword: "That isn't your current password" } } },
    })
    const user = renderAt('/settings')
    const form = await screen.findByRole('region', { name: 'Security' })
    await user.click(within(form).getByRole('button', { name: 'Change password' }))
    await user.type(within(form).getByLabelText('Current password'), 'nope')
    await user.type(within(form).getByLabelText('New password'), 'Payday2027')
    await user.type(within(form).getByLabelText('Confirm new password'), 'Payday2027')
    await user.click(within(form).getByRole('button', { name: 'Save new password' }))
    expect(await within(form).findByText("That isn't your current password")).toBeInTheDocument()
  })

  it('profile saves names and verification links to onboarding', async () => {
    const calls = mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'PATCH /api/auth/me': { status: 200, body: { user: { ...customer, firstName: 'Adaeze' } } },
    })
    const user = renderAt('/settings')
    const profile = await screen.findByRole('region', { name: 'Personal details' })
    const first = within(profile).getByLabelText('First name')
    await user.clear(first)
    await user.type(first, 'Adaeze')
    await user.click(within(profile).getByRole('button', { name: 'Save profile' }))
    expect(await within(profile).findByText('Profile saved.')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'PATCH')?.body).toEqual({ firstName: 'Adaeze', lastName: 'Obi', phone: '' })
    expect(within(profile).queryByLabelText('Phone')).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Continue verification' })).toHaveAttribute('href', '/onboarding')
  })

  it('shows the salary account and wallets beside the forms', async () => {
    mockApi({
      ...signedIn, ...kyc('approved'), ...unsetSalary,
      'GET /api/salary-account': { status: 200, body: { status: 'ready', bankName: 'Wema Bank', accountNumber: '9361544530', accountName: 'Adaeze Obi', balanceKobo: 0, balance: '0.00' } },
      'GET /api/wallets': { status: 200, body: { wallets: [{ id: 'w1', name: 'Rent', category: 'rent', description: '', targetKobo: null, target: '', balanceKobo: 22000000, balance: '220,000.00', progressPercent: 0, createdAt: '2026-12-01T10:00:00Z' }] } },
    })
    renderAt('/settings')
    const account = await screen.findByRole('region', { name: 'Account Details' })
    expect(await within(account).findByText('9361544530')).toBeInTheDocument()
    expect(within(account).getByText('Wema Bank')).toBeInTheDocument()
    expect(within(account).getByRole('button', { name: 'Copy account number' })).toBeInTheDocument()
    const wallets = screen.getByRole('region', { name: 'Wallets' })
    expect(await within(wallets).findByRole('link', { name: /Rent/ })).toHaveAttribute('href', '/wallets/w1')
    expect(within(wallets).getByText('₦220,000')).toBeInTheDocument()
  })

  it('admin settings include a phone', async () => {
    mockApi({ 'GET /api/auth/me': { status: 200, body: { user: { ...customer, role: 'admin', phone: '' } } } })
    renderAt('/admin/settings')
    const profile = await screen.findByRole('region', { name: 'Personal details' })
    expect(within(profile).getByLabelText('Phone (optional)')).toBeInTheDocument()
    expect(screen.getByRole('region', { name: 'Security' })).toBeInTheDocument()
  })

  it('close account asks for password and explains', async () => {
    const blocked = { status: 400, body: { error: 'validation_failed', message: 'Please fix the highlighted fields.', fields: { account: 'Move the money out of your wallets and salary account first' } } }
    const calls = mockApi({ ...signedIn, ...kyc('approved'), ...unsetSalary, 'GET /api/salary-account': { status: 200, body: { status: 'pending' } }, 'POST /api/auth/me/close': blocked })
    const user = renderAt('/settings')
    const zone = await screen.findByRole('region', { name: 'Close account' })
    expect(within(zone).getByText(/We keep your payment and transaction records/)).toBeInTheDocument()
    expect(within(zone).queryByLabelText('Password')).not.toBeInTheDocument()
    await user.click(within(zone).getByRole('button', { name: 'Close my account' }))

    const submit = within(zone).getByRole('button', { name: 'Close account' })
    await user.type(within(zone).getByLabelText('Password'), 'Salary2026')
    expect(submit).toBeDisabled() // until they confirm
    await user.click(within(zone).getByLabelText(/I understand/))
    await user.click(submit)
    expect(await within(zone).findByText('Move the money out of your wallets and salary account first')).toBeInTheDocument()
    expect(calls.find((c) => c.path === '/api/auth/me/close')?.body).toEqual({ password: 'Salary2026' })

    mockApi({ ...loggedOut, 'POST /api/auth/me/close': { status: 204 } }) // the session is gone once it closes
    await user.click(submit)
    await waitFor(() => expect(window.location.pathname).toBe('/login'))
  })

  it('toggles salary received email off with a PUT', async () => {
    const calls = mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'GET /api/notification-preferences': { status: 200, body: prefs() },
      'PUT /api/notification-preferences': { status: 200, body: prefs(false) },
    })
    const user = renderAt('/settings')
    const section = await screen.findByRole('region', { name: 'Notifications' })
    const box = await within(section).findByRole('checkbox', { name: 'Salary received by email' })
    expect(box).toBeChecked()
    await user.click(box)
    await waitFor(() => expect(box).not.toBeChecked())
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ event: 'salary_received', channel: 'email', enabled: false })
  })

  it('failed transfers row is locked on', async () => {
    mockApi({ ...signedIn, ...kyc('in_progress'), ...unsetSalary, 'GET /api/notification-preferences': { status: 200, body: prefs() } })
    renderAt('/settings')
    const section = await screen.findByRole('region', { name: 'Notifications' })
    const box = await within(section).findByRole('checkbox', { name: 'Failed transfers (always on) by email' })
    expect(box).toBeChecked()
    expect(box).toBeDisabled()
    expect(within(section).getByText("Always on: you need to know when money doesn't arrive.")).toBeInTheDocument()
  })

  it('a failed toggle puts the old value back', async () => {
    mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'GET /api/notification-preferences': { status: 200, body: prefs() },
      'PUT /api/notification-preferences': { status: 500, body: { error: 'internal_error', message: 'Something went wrong. Please try again.' } },
    })
    const user = renderAt('/settings')
    const section = await screen.findByRole('region', { name: 'Notifications' })
    const box = await within(section).findByRole('checkbox', { name: 'Salary received by email' })
    await user.click(box)
    expect(await within(section).findByText('Something went wrong. Please try again.')).toBeInTheDocument()
    expect(box).toBeChecked()
  })

  it('push toggle hidden when push is disabled', async () => {
    mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'GET /api/notification-preferences': { status: 200, body: prefs() },
      'GET /api/push/key': { status: 404, body: { error: 'push_disabled', message: "Browser notifications aren't available here." } },
    })
    renderAt('/settings')
    const section = await screen.findByRole('region', { name: 'Notifications' })
    await within(section).findByRole('checkbox', { name: 'Salary received by email' })
    expect(within(section).queryByRole('switch', { name: 'Browser notifications' })).not.toBeInTheDocument()
  })

  it('push toggle shows when push is on and the browser supports it', async () => {
    vi.stubGlobal('PushManager', function PushManager() {})
    Object.defineProperty(navigator, 'serviceWorker', { configurable: true, value: { getRegistration: async () => undefined } })
    mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'GET /api/notification-preferences': { status: 200, body: prefs() },
      'GET /api/push/key': { status: 200, body: { publicKey: 'BPublic' } },
    })
    renderAt('/settings')
    const section = await screen.findByRole('region', { name: 'Notifications' })
    const toggle = await within(section).findByRole('switch', { name: 'Browser notifications' })
    expect(toggle).toHaveAttribute('aria-checked', 'false')
    Reflect.deleteProperty(navigator, 'serviceWorker')
  })

  // A shared browser: the next person to sign in mustn't get this
  // customer's money notices.
  function stubSubscription() {
    const unsubscribe = vi.fn(async () => true)
    const sub = { endpoint: 'https://fcm.googleapis.com/fcm/send/abc', unsubscribe }
    vi.stubGlobal('PushManager', function PushManager() {})
    Object.defineProperty(navigator, 'serviceWorker', { configurable: true, value: { getRegistration: async () => ({ pushManager: { getSubscription: async () => sub } }) } })
    return unsubscribe
  }

  it('sign out removes this browser from push before ending the session', async () => {
    const unsubscribe = stubSubscription()
    const calls = mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'DELETE /api/push/subscriptions': { status: 204 },
      'POST /api/auth/logout': { status: 204 },
    })
    const user = renderAt('/settings')
    await user.click(await screen.findByRole('button', { name: /account menu/ })) // Sign out lives in the profile menu
    await user.click(screen.getByRole('button', { name: 'Sign out' }))
    await waitFor(() => expect(window.location.pathname).toBe('/login'))
    const del = calls.findIndex((c) => c.method === 'DELETE' && c.path === '/api/push/subscriptions')
    const out = calls.findIndex((c) => c.path === '/api/auth/logout')
    expect(del).toBeGreaterThanOrEqual(0)
    expect(calls[del].body).toEqual({ endpoint: 'https://fcm.googleapis.com/fcm/send/abc' })
    expect(del).toBeLessThan(out)
    expect(unsubscribe).toHaveBeenCalled()
    Reflect.deleteProperty(navigator, 'serviceWorker')
  })

  it('closing the account unsubscribes this browser from push', async () => {
    const unsubscribe = stubSubscription()
    mockApi({ ...signedIn, ...kyc('approved'), ...unsetSalary, 'GET /api/salary-account': { status: 200, body: { status: 'pending' } }, 'POST /api/auth/me/close': { status: 204 } })
    const user = renderAt('/settings')
    const zone = await screen.findByRole('region', { name: 'Close account' })
    await user.click(within(zone).getByRole('button', { name: 'Close my account' }))
    await user.type(within(zone).getByLabelText('Password'), 'Salary2026')
    await user.click(within(zone).getByLabelText(/I understand/))
    await user.click(within(zone).getByRole('button', { name: 'Close account' }))
    await waitFor(() => expect(window.location.pathname).toBe('/login'))
    expect(unsubscribe).toHaveBeenCalled()
    Reflect.deleteProperty(navigator, 'serviceWorker')
  })
})
