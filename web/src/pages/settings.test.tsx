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

describe('Settings', () => {
  it('settings changes the password and shows confirmation', async () => {
    const calls = mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'POST /api/auth/me/password': { status: 200, body: { message: 'Password changed. Other devices have been signed out.' } },
    })
    const user = renderAt('/settings')
    const form = await screen.findByRole('region', { name: 'Password' })
    await user.type(within(form).getByLabelText('Current password'), 'Salary2026')
    await user.type(within(form).getByLabelText('New password'), 'Payday2027')
    await user.type(within(form).getByLabelText('Confirm new password'), 'Payday2027')
    await user.click(within(form).getByRole('button', { name: 'Change password' }))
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
    const form = await screen.findByRole('region', { name: 'Password' })
    await user.type(within(form).getByLabelText('Current password'), 'nope')
    await user.type(within(form).getByLabelText('New password'), 'Payday2027')
    await user.type(within(form).getByLabelText('Confirm new password'), 'Payday2027')
    await user.click(within(form).getByRole('button', { name: 'Change password' }))
    expect(await within(form).findByText("That isn't your current password")).toBeInTheDocument()
  })

  it('profile saves names and verification links to onboarding', async () => {
    const calls = mockApi({
      ...signedIn, ...kyc('in_progress'), ...unsetSalary,
      'PATCH /api/auth/me': { status: 200, body: { user: { ...customer, firstName: 'Adaeze' } } },
    })
    const user = renderAt('/settings')
    const profile = await screen.findByRole('region', { name: 'Profile' })
    const first = within(profile).getByLabelText('First name')
    await user.clear(first)
    await user.type(first, 'Adaeze')
    await user.click(within(profile).getByRole('button', { name: 'Save profile' }))
    expect(await within(profile).findByText('Profile saved.')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'PATCH')?.body).toEqual({ firstName: 'Adaeze', lastName: 'Obi', phone: '' })
    expect(within(profile).queryByLabelText('Phone')).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Continue verification' })).toHaveAttribute('href', '/onboarding')
  })

  it('admin settings include a phone', async () => {
    mockApi({ 'GET /api/auth/me': { status: 200, body: { user: { ...customer, role: 'admin', phone: '' } } } })
    renderAt('/admin/settings')
    const profile = await screen.findByRole('region', { name: 'Profile' })
    expect(within(profile).getByLabelText('Phone (optional)')).toBeInTheDocument()
    expect(screen.getByRole('region', { name: 'Password' })).toBeInTheDocument()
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
})
