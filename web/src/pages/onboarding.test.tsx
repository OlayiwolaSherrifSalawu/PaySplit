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
    expect(await screen.findByRole('heading', { name: 'Select Verification Region' })).toBeInTheDocument()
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
    await user.type(await screen.findByLabelText('Mobile Phone Number'), '0123')
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    expect(await screen.findByText('Enter a valid Nigerian mobile number')).toBeInTheDocument()
    expect(calls.find((c) => c.path === '/api/kyc/profile')?.body).toEqual({ country: 'NG', phone: '0123' })
  })

  it('shows the KYC page with the steps and the current one marked', async () => {
    mockApi({ ...signedIn, 'GET /api/kyc': { status: 200, body: view({ status: 'in_progress', nextStep: 'identity' }) } })
    renderAt('/onboarding')
    expect(await screen.findByRole('heading', { name: 'Complete KYC' })).toBeInTheDocument()
    const steps = screen.getByRole('list', { name: 'Verification steps' })
    expect(steps).toHaveTextContent(/Profile Basics.*done/)
    expect(screen.getByText('Identity Verification', { selector: 'li *' }).closest('li')).toHaveAttribute('aria-current', 'step')
    expect(screen.getByRole('link', { name: 'Do this later' })).toHaveAttribute('href', '/dashboard')
  })

  it('adds +234 to a phone number typed without its leading 0', async () => {
    const calls = mockApi({
      ...signedIn,
      'GET /api/kyc': { status: 200, body: view() },
      'PUT /api/kyc/profile': { status: 200, body: view({ status: 'in_progress', nextStep: 'identity' }) },
    })
    const user = renderAt('/onboarding')
    await user.type(await screen.findByLabelText('Mobile Phone Number'), '803 456 7890')
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await waitFor(() => expect(calls.find((c) => c.path === '/api/kyc/profile')?.body).toEqual({ country: 'NG', phone: '+234803 456 7890' }))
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
    await user.type(await screen.findByLabelText('Your BVN'), '70123456789')
    await user.type(screen.getByLabelText('Date of birth'), '1982-01-01')
    await user.click(screen.getByRole('button', { name: 'Verify BVN' }))
    expect(await screen.findByText("Your name doesn't match the record for this ID. 2 attempts left.")).toBeInTheDocument()
  })

  it('an ID already used by another account says so', async () => {
    mockApi({
      ...signedIn,
      'GET /api/kyc': { status: 200, body: view({ status: 'action_required', nextStep: 'identity', attemptsLeft: 2, lastFailure: 'id_in_use' }) },
    })
    renderAt('/onboarding')
    expect(await screen.findByText(
      'This ID is already linked to another PaySplit account. If that isn\'t you, contact PaySplit support. 2 attempts left.',
    )).toBeInTheDocument()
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
    expect(await screen.findByRole('heading', { name: 'Biometric Liveness Verification' })).toBeInTheDocument()
    expect(document.querySelector('input[type=file]')).toBeNull()
    // After a reload the ID number isn't known, so the step asks for it again.
    expect(screen.getByLabelText('ID number')).toBeInTheDocument()
  })

  // Review fix: a server error on a field that isn't an input on this screen
  // (image, or the remembered ID number) must show as a message and leave the
  // form usable. Before, it was set as a form-field error that nothing could
  // clear, so "Use this photo" silently did nothing until a reload.
  it('selfie server error leaves the form usable', async () => {
    const track = { stop: vi.fn() }
    vi.stubGlobal('navigator', { ...navigator, mediaDevices: { getUserMedia: vi.fn().mockResolvedValue({ getTracks: () => [track] }) } })
    vi.spyOn(HTMLVideoElement.prototype, 'videoWidth', 'get').mockReturnValue(640)
    vi.spyOn(HTMLVideoElement.prototype, 'videoHeight', 'get').mockReturnValue(480)
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage: vi.fn() } as never)
    vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockReturnValue('data:image/jpeg;base64,/9j/AAAA')
    const calls = mockApi({
      ...signedIn,
      'GET /api/kyc': { status: 200, body: view({ status: 'in_progress', nextStep: 'selfie', idType: 'nin' }) },
      'POST /api/kyc/selfie': {
        status: 400,
        body: { error: 'validation_failed', message: 'Please fix the highlighted fields.', fields: { image: 'The photo must be a JPEG' } },
      },
    })
    const user = renderAt('/onboarding')
    await user.type(await screen.findByLabelText('ID number'), '70123456789')
    await user.click(screen.getByRole('button', { name: 'Turn on camera' }))
    await user.click(await screen.findByRole('button', { name: 'Take shot' }))
    expect(track.stop).toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Use this photo' }))
    expect(await screen.findByText('The photo must be a JPEG')).toBeInTheDocument()
    expect(calls.filter((c) => c.path === '/api/kyc/selfie')[0].body).toEqual({ idType: 'nin', number: '70123456789', image: '/9j/AAAA' })
    await user.click(screen.getByRole('button', { name: 'Use this photo' }))
    await waitFor(() => expect(calls.filter((c) => c.path === '/api/kyc/selfie')).toHaveLength(2))
  })

  it('identity is the Figma region step: Nigeria with BVN or NIN; international IDs not yet', async () => {
    const calls = mockApi({
      ...signedIn,
      'GET /api/kyc': { status: 200, body: view({ status: 'in_progress', nextStep: 'identity' }) },
      'POST /api/kyc/identity': { status: 200, body: view({ status: 'in_progress', nextStep: 'selfie', idType: 'nin', idMasked: '*******6789' }) },
    })
    const user = renderAt('/onboarding')
    expect(await screen.findByRole('heading', { name: 'Select Verification Region' })).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: /Nigeria Identity/ })).toBeChecked()
    expect(screen.getByRole('radio', { name: /International ID/ })).toBeDisabled()
    expect(screen.getByText(/International ID: not available yet/)).toBeInTheDocument()
    const method = screen.getByRole('group', { name: 'Select Identity Verification Method' })
    expect(within(method).getByRole('button', { name: 'Bank Verification Number (BVN)' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByText(/\*565\*0#/)).toBeInTheDocument()
    await user.click(within(method).getByRole('button', { name: 'National ID (NIN)' }))
    expect(screen.getByText(/\*346#/)).toBeInTheDocument()
    await user.type(screen.getByLabelText('Your NIN'), '70123456789')
    await user.type(screen.getByLabelText('Date of birth'), '1982-01-01')
    await user.click(screen.getByRole('button', { name: 'Verify NIN' }))
    await waitFor(() => expect(calls.find((c) => c.path === '/api/kyc/identity')?.body).toEqual({ idType: 'nin', number: '70123456789', dob: '1982-01-01' }))
    expect(await screen.findByRole('heading', { name: 'Biometric Liveness Verification' })).toBeInTheDocument()
    const steps = screen.getByRole('list', { name: 'Verification steps' })
    expect(within(steps).getAllByRole('listitem').map((li) => li.textContent)).toEqual([
      'Profile Basics (done)', 'Identity Verification (done)', 'Biometrics Liveness', 'Verification Result',
    ])
  })

  it('a passed selfie shows Identity Approved and leads to the setup checklist', async () => {
    const track = { stop: vi.fn() }
    vi.stubGlobal('navigator', { ...navigator, mediaDevices: { getUserMedia: vi.fn().mockResolvedValue({ getTracks: () => [track] }) } })
    vi.spyOn(HTMLVideoElement.prototype, 'videoWidth', 'get').mockReturnValue(640)
    vi.spyOn(HTMLVideoElement.prototype, 'videoHeight', 'get').mockReturnValue(480)
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage: vi.fn() } as never)
    vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockReturnValue('data:image/jpeg;base64,/9j/AAAA')
    mockApi({
      ...signedIn,
      'GET /api/kyc': { status: 200, body: view({ status: 'in_progress', nextStep: 'selfie', idType: 'nin' }) },
      'POST /api/kyc/selfie': { status: 200, body: view({ status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******6789' }) },
    })
    const user = renderAt('/onboarding')
    await user.type(await screen.findByLabelText('ID number'), '70123456789')
    await user.click(screen.getByRole('button', { name: 'Turn on camera' }))
    expect(await screen.findByText('Position your face inside the oval')).toBeInTheDocument()
    await user.click(await screen.findByRole('button', { name: 'Take shot' }))
    await user.click(screen.getByRole('button', { name: 'Use this photo' }))
    const dialog = await screen.findByRole('dialog', { name: 'Identity Approved' })
    expect(within(dialog).getByText('Your NIN and liveness check have been authenticated by the provider.')).toBeInTheDocument()
    expect(within(dialog).getByRole('link', { name: 'Continue to Setup Checklist' })).toHaveAttribute('href', '/dashboard?setup=1')
  })

  it('shows the rejected message when attempts run out', async () => {
    mockApi({ ...signedIn, 'GET /api/kyc': { status: 200, body: view({ status: 'rejected', nextStep: 'support', attemptsLeft: 0 }) } })
    renderAt('/onboarding')
    expect(await screen.findByRole('heading', { name: "We couldn't verify you" })).toBeInTheDocument()
  })

  it('a rejected customer can ask for a review', async () => {
    const calls = mockApi({
      ...signedIn,
      'GET /api/kyc': { status: 200, body: view({ status: 'rejected', nextStep: 'support', attemptsLeft: 0 }) },
      'POST /api/kyc/review': { status: 200, body: view({ status: 'pending_review', nextStep: 'wait' }) },
    })
    const user = renderAt('/onboarding')
    await user.click(await screen.findByRole('button', { name: 'Ask for a review' }))
    expect(await screen.findByRole('heading', { name: 'Your verification is under review' })).toBeInTheDocument()
    expect(calls.filter((c) => c.method === 'POST')).toHaveLength(1)
  })
})

describe('Dashboard cards', () => {
  it('dashboard shows salary account being set up when approved', async () => {
    mockApi({
      ...signedIn,
      ...unsetSalary,
      'GET /api/kyc': { status: 200, body: view({ status: 'approved', nextStep: 'done', idType: 'nin', idMasked: '*******6789' }) },
      'GET /api/salary-account': { status: 200, body: { status: 'pending', bankName: '', accountNumber: '', accountName: '', balanceKobo: 0, balance: '0.00', recentPayments: [] } },
    })
    renderAt('/dashboard')
    expect(await screen.findByText('Salary account: being set up')).toBeInTheDocument()
  })

  it('salary day saves and shows the next date', async () => {
    const calls = mockApi({
      ...signedIn,
      ...unsetSalary,
      'GET /api/kyc': { status: 200, body: view() },
      'PUT /api/salary-schedule': { status: 200, body: { day: 31, nextExpectedDate: '2026-12-31' } },
    })
    const user = renderAt('/settings')
    await user.selectOptions(await screen.findByLabelText('Expected Payday Day of Month'), '31')
    await user.click(screen.getByRole('button', { name: 'Save salary day' }))
    expect(await screen.findByText('Next expected salary: Thu 31 Dec 2026 (estimate)')).toBeInTheDocument()
    expect(calls.find((c) => c.path === '/api/salary-schedule' && c.method === 'PUT')?.body).toEqual({ day: 31 })
  })
})
