import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { customer, mockApi } from '../test/mockApi'

afterEach(() => vi.unstubAllGlobals())

function renderAt(path: string) {
  window.history.pushState({}, '', path)
  render(<App />)
  return userEvent.setup()
}

// Mirrors kycapp.View in backend/internal/kyc/app/service.go.
const view = (over: Record<string, unknown> = {}) => ({
  status: 'not_started', nextStep: 'profile', country: '', phoneMasked: '', idType: '', idMasked: '',
  attemptsLeft: 3, lastFailure: '', ...over,
})

const signedIn = { 'GET /api/auth/me': { status: 200, body: { user: customer } } }
const unsetSalary = { 'GET /api/salary-schedule': { status: 200, body: { day: 0, nextExpectedDate: '' } } }

describe('Onboarding', () => {
  it('resumes at nextStep', async () => {
    mockApi({ ...signedIn, 'GET /api/kyc': { status: 200, body: view({ status: 'in_progress', nextStep: 'identity' }) } })
    renderAt('/onboarding')
    expect(await screen.findByRole('heading', { name: 'Verify your identity' })).toBeInTheDocument()
  })

  it('profile step shows field errors from the server', async () => {
    const calls = mockApi({
      ...signedIn,
      'GET /api/kyc': { status: 200, body: view() },
      'PUT /api/kyc/profile': {
        status: 400,
        body: { error: 'validation_failed', message: 'Please fix the highlighted fields.', fields: { phone: 'Enter a valid Nigerian mobile number' } },
      },
    })
    const user = renderAt('/onboarding')
    await user.type(await screen.findByLabelText('Phone number'), '123')
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    expect(await screen.findByText('Enter a valid Nigerian mobile number')).toBeInTheDocument()
    expect(calls.find((c) => c.path === '/api/kyc/profile')?.body).toEqual({ country: 'NG', phone: '123' })
  })

  it('offers only Nigeria for now', async () => {
    mockApi({ ...signedIn, 'GET /api/kyc': { status: 200, body: view() } })
    renderAt('/onboarding')
    expect(await screen.findByRole('option', { name: 'Nigeria' })).toBeEnabled()
    expect(screen.getByRole('option', { name: 'Ghana (coming soon)' })).toBeDisabled()
  })

  it('identity mismatch shows the reason and attempts left', async () => {
    mockApi({
      ...signedIn,
      'GET /api/kyc': { status: 200, body: view({ status: 'in_progress', nextStep: 'identity' }) },
      'POST /api/kyc/identity': {
        status: 200,
        body: view({ status: 'action_required', nextStep: 'identity', attemptsLeft: 2, lastFailure: 'name_mismatch' }),
      },
    })
    const user = renderAt('/onboarding')
    await user.type(await screen.findByLabelText('ID number'), '70123456789')
    await user.type(screen.getByLabelText('Date of birth'), '1982-01-01')
    await user.click(screen.getByRole('button', { name: 'Verify' }))
    expect(await screen.findByText("Your name doesn't match the record for this ID. 2 attempts left.")).toBeInTheDocument()
  })

  it('camera denied shows how to allow it', async () => {
    vi.stubGlobal('navigator', {
      ...navigator,
      mediaDevices: { getUserMedia: vi.fn().mockRejectedValue(new DOMException('denied', 'NotAllowedError')) },
    })
    mockApi({ ...signedIn, 'GET /api/kyc': { status: 200, body: view({ status: 'in_progress', nextStep: 'selfie', idType: 'nin', idMasked: '*******6789' }) } })
    const user = renderAt('/onboarding')
    await user.click(await screen.findByRole('button', { name: 'Turn on camera' }))
    expect(await screen.findByText('Camera access is blocked. Allow it in your browser settings, then try again.')).toBeInTheDocument()
  })

  it('selfie step has no file upload', async () => {
    mockApi({ ...signedIn, 'GET /api/kyc': { status: 200, body: view({ status: 'in_progress', nextStep: 'selfie', idType: 'nin' }) } })
    renderAt('/onboarding')
    expect(await screen.findByRole('heading', { name: 'Take a selfie' })).toBeInTheDocument()
    expect(document.querySelector('input[type=file]')).toBeNull()
    // After a reload the ID number isn't known, so the step asks for it again.
    expect(screen.getByLabelText('ID number')).toBeInTheDocument()
  })

  it('shows the rejected message when attempts run out', async () => {
    mockApi({ ...signedIn, 'GET /api/kyc': { status: 200, body: view({ status: 'rejected', nextStep: 'support', attemptsLeft: 0 }) } })
    renderAt('/onboarding')
    expect(await screen.findByRole('heading', { name: "We couldn't verify you" })).toBeInTheDocument()
  })
})

describe('Dashboard cards', () => {
  it('dashboard shows salary account being set up when approved', async () => {
    mockApi({
      ...signedIn,
      ...unsetSalary,
      'GET /api/kyc': { status: 200, body: view({ status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******6789' }) },
    })
    renderAt('/dashboard')
    expect(await screen.findByText('Salary account: being set up')).toBeInTheDocument()
    expect(screen.getByText('Verified')).toBeInTheDocument()
    expect(screen.getByText(/\*{7}6789/)).toBeInTheDocument()
  })

  it('links an unverified customer to the next step', async () => {
    mockApi({ ...signedIn, ...unsetSalary, 'GET /api/kyc': { status: 200, body: view() } })
    renderAt('/dashboard')
    expect(await screen.findByRole('link', { name: 'Continue verification' })).toHaveAttribute('href', '/onboarding')
  })

  it('salary day saves and shows the next date', async () => {
    const calls = mockApi({
      ...signedIn,
      ...unsetSalary,
      'GET /api/kyc': { status: 200, body: view() },
      'PUT /api/salary-schedule': { status: 200, body: { day: 31, nextExpectedDate: '2026-12-31' } },
    })
    const user = renderAt('/dashboard')
    await user.selectOptions(await screen.findByLabelText('Salary day'), '31')
    await user.click(screen.getByRole('button', { name: 'Save salary day' }))
    expect(await screen.findByText('Next expected salary: Thu 31 Dec 2026 (estimate)')).toBeInTheDocument()
    expect(calls.find((c) => c.path === '/api/salary-schedule' && c.method === 'PUT')?.body).toEqual({ day: 31 })
  })
})
