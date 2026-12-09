import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { customer, loggedOut, mockApi } from '../test/mockApi'

afterEach(() => vi.unstubAllGlobals())

// Render the real app at a URL, the way a browser would arrive there.
function renderAt(path: string) {
  window.history.pushState({}, '', path)
  render(<App />)
  return userEvent.setup()
}

const fill = async (user: ReturnType<typeof userEvent.setup>, label: RegExp | string, value: string) =>
  user.type(screen.getByLabelText(label), value)

describe('Register', () => {
  it('shows every required-field message on an empty submit', async () => {
    mockApi(loggedOut)
    const user = renderAt('/register')
    await user.click(await screen.findByRole('button', { name: 'Confirm' }))
    for (const msg of ['Enter your first name', 'Enter your last name', 'Enter your email address', 'Enter a password', 'Confirm your password']) {
      expect(await screen.findByText(msg)).toBeInTheDocument()
    }
  })

  it('always shows the password rules and enforces them', async () => {
    mockApi(loggedOut)
    const user = renderAt('/register')
    expect(await screen.findByText(/At least 8 characters/)).toBeInTheDocument()
    await fill(user, 'Password', 'abcdefgh')
    await fill(user, 'Confirm password', 'abcdefgh-different')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    expect(await screen.findByText('Include at least one letter and one digit')).toBeInTheDocument()
    expect(screen.getByText('Passwords do not match')).toBeInTheDocument()
  })

  it('submits valid input and goes to the check-email page', async () => {
    const calls = mockApi({ ...loggedOut, 'POST /api/auth/register': { status: 202, body: { message: 'sent' } } })
    const user = renderAt('/register')
    await fill(user, 'First Name', 'Ada')
    await fill(user, 'Last Name', 'Obi')
    await fill(user, 'Email', 'ada@x.com')
    await fill(user, 'Password', 'Salary2026')
    await fill(user, 'Confirm password', 'Salary2026')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    expect(await screen.findByRole('heading', { name: 'Check your email' })).toBeInTheDocument()
    expect(calls.find((c) => c.path === '/api/auth/register')?.body).toEqual({
      firstName: 'Ada', lastName: 'Obi', email: 'ada@x.com', password: 'Salary2026', confirmPassword: 'Salary2026',
    })
  })

  it('ticks each password rule as it is met', async () => {
    mockApi(loggedOut)
    const user = renderAt('/register')
    await screen.findByText(/At least 8 characters/)
    await fill(user, 'Password', 'abc')
    expect(screen.getByText(/At least 8 characters/)).toHaveTextContent('not yet')
    await fill(user, 'Password', 'defgh1')
    expect(screen.getByText(/At least 8 characters/)).toHaveTextContent('done')
    expect(screen.getByText(/one letter and one digit/)).toHaveTextContent('done')
  })

  it('shows and hides the password', async () => {
    mockApi(loggedOut)
    const user = renderAt('/register')
    const input = await screen.findByLabelText('Password')
    expect(input).toHaveAttribute('type', 'password')
    await user.click(screen.getByRole('button', { name: 'Show password' }))
    expect(input).toHaveAttribute('type', 'text')
    await user.click(screen.getByRole('button', { name: 'Hide password' }))
    expect(input).toHaveAttribute('type', 'password')
  })

  it('suggests the likely email when the domain has a typo', async () => {
    mockApi(loggedOut)
    const user = renderAt('/register')
    await fill(user, 'Email', 'ada@gmial.com')
    await user.click(await screen.findByRole('button', { name: 'ada@gmail.com' }))
    expect(screen.getByLabelText('Email')).toHaveValue('ada@gmail.com')
    expect(screen.queryByText(/Did you mean/)).toBeNull()
  })

  it('lets people resend the email from the check-email page, then waits', async () => {
    const calls = mockApi({
      ...loggedOut,
      'POST /api/auth/register': { status: 202, body: { message: 'sent' } },
      'POST /api/auth/resend-verification': { status: 200, body: { message: 'If that account needs verifying, we sent a new link.' } },
    })
    const user = renderAt('/register')
    await fill(user, 'First Name', 'Ada')
    await fill(user, 'Last Name', 'Obi')
    await fill(user, 'Email', 'ada@x.com')
    await fill(user, 'Password', 'Salary2026')
    await fill(user, 'Confirm password', 'Salary2026')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    await user.click(await screen.findByRole('button', { name: 'Resend email' }))
    expect(await screen.findByText('If that account needs verifying, we sent a new link.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Resend email in \d+s/ })).toBeDisabled()
    expect(calls.find((c) => c.path === '/api/auth/resend-verification')?.body).toEqual({ email: 'ada@x.com' })
  })

  it('shows a server field error under the right input', async () => {
    mockApi({
      ...loggedOut,
      'POST /api/auth/register': { status: 400, body: { error: 'validation_failed', message: 'Please fix the highlighted fields.', fields: { email: 'enter a valid email address' } } },
    })
    const user = renderAt('/register')
    await fill(user, 'First Name', 'Ada')
    await fill(user, 'Last Name', 'Obi')
    await fill(user, 'Email', 'ada@x.com')
    await fill(user, 'Password', 'Salary2026')
    await fill(user, 'Confirm password', 'Salary2026')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    const email = screen.getByLabelText('Email')
    await waitFor(() => expect(email).toHaveAccessibleDescription('enter a valid email address'))
    expect(email).toHaveAttribute('aria-invalid', 'true')
  })
})

describe('Login', () => {
  it('shows a generic error on wrong credentials', async () => {
    mockApi({ ...loggedOut, 'POST /api/auth/login': { status: 401, body: { error: 'invalid_credentials', message: 'Incorrect email or password.' } } })
    const user = renderAt('/login')
    await fill(user, 'Email', 'ada@x.com')
    await fill(user, 'Password', 'Wrong2026')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Incorrect email or password.')
  })

  it('offers to resend the verification email when the email is unverified', async () => {
    const calls = mockApi({
      ...loggedOut,
      'POST /api/auth/login': { status: 403, body: { error: 'email_not_verified', message: 'Verify your email before signing in.' } },
      'POST /api/auth/resend-verification': { status: 202, body: { message: "If that account needs verifying, we've sent a new link." } },
    })
    const user = renderAt('/login')
    await fill(user, 'Email', 'ada@x.com')
    await fill(user, 'Password', 'Salary2026')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    await user.click(await screen.findByRole('button', { name: 'Resend verification email' }))
    expect(await screen.findByText(/we've sent a new link/)).toBeInTheDocument()
    expect(calls.find((c) => c.path === '/api/auth/resend-verification')?.body).toEqual({ email: 'ada@x.com' })
  })

  it('tells the user how long to wait when rate limited', async () => {
    mockApi({ ...loggedOut, 'POST /api/auth/login': { status: 429, body: { error: 'rate_limited', message: 'Too many attempts.', retryAfterSeconds: 900 } } })
    const user = renderAt('/login')
    await fill(user, 'Email', 'ada@x.com')
    await fill(user, 'Password', 'Salary2026')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Try again in 900 seconds')
  })

  it('sends "Remember me" with the sign-in, off unless ticked', async () => {
    const calls = mockApi({ ...loggedOut, 'POST /api/auth/login': { status: 401, body: { error: 'invalid_credentials', message: 'Incorrect email or password.' } } })
    const user = renderAt('/login')
    await fill(user, 'Email', 'ada@x.com')
    await fill(user, 'Password', 'Salary2026')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    await screen.findByRole('alert')
    await user.click(screen.getByRole('checkbox', { name: 'Remember me for 7 days' }))
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    await waitFor(() => expect(calls.filter((c) => c.path === '/api/auth/login')).toHaveLength(2))
    const bodies = calls.filter((c) => c.path === '/api/auth/login').map((c) => c.body)
    expect(bodies).toEqual([
      { email: 'ada@x.com', password: 'Salary2026', remember: false },
      { email: 'ada@x.com', password: 'Salary2026', remember: true },
    ])
  })

  it('links to password reset and to sign-up, and closes back to the home page', async () => {
    mockApi(loggedOut)
    renderAt('/login')
    expect(await screen.findByRole('link', { name: 'Forgot password' })).toHaveAttribute('href', '/forgot-password')
    expect(screen.getByRole('link', { name: 'Create One' })).toHaveAttribute('href', '/register')
    expect(screen.getByRole('link', { name: 'Close and go to the home page' })).toHaveAttribute('href', '/')
  })

  it('lands on the dashboard after signing in', async () => {
    let signedIn = false
    mockApi({
      'GET /api/auth/me': () => (signedIn ? { status: 200, body: { user: customer } } : loggedOut['GET /api/auth/me']),
      'POST /api/auth/login': () => { signedIn = true; return { status: 200, body: { user: customer } } },
    })
    const user = renderAt('/login')
    await fill(user, 'Email', 'ada@x.com')
    await fill(user, 'Password', 'Salary2026')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    expect(await screen.findByRole('heading', { name: 'Welcome, Ada' })).toBeInTheDocument()
    expect(screen.getByText('Finish setting up your account')).toBeInTheDocument()
  })
})

describe('VerifyEmail', () => {
  it('posts the token once, shows success and removes the token from the URL', async () => {
    const calls = mockApi({ ...loggedOut, 'POST /api/auth/verify-email': { status: 200, body: { message: 'Email verified. You can now sign in.' } } })
    renderAt('/verify-email?token=tok123')
    expect(await screen.findByText('Email verified. You can now sign in.')).toBeInTheDocument()
    const posts = calls.filter((c) => c.path === '/api/auth/verify-email')
    expect(posts).toEqual([{ method: 'POST', path: '/api/auth/verify-email', url: '/api/auth/verify-email', body: { token: 'tok123' } }])
    expect(window.location.search).not.toContain('token')
  })

  it('explains an expired link', async () => {
    mockApi({
      ...loggedOut,
      'POST /api/auth/verify-email': { status: 400, body: { error: 'invalid_or_expired_token', message: 'This link is invalid or has expired. Request a new one.' } },
    })
    renderAt('/verify-email?token=old')
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid or has expired')
  })
})

describe('RequireAuth', () => {
  it('sends a signed-out visitor from /dashboard to the sign-in page', async () => {
    mockApi(loggedOut)
    renderAt('/dashboard')
    expect(await screen.findByRole('heading', { name: 'Welcome back!' })).toBeInTheDocument()
    expect(window.location.pathname).toBe('/login')
    expect(window.location.search).toBe('?next=%2Fdashboard')
  })

  it('sends a customer away from the admin area', async () => {
    mockApi({ 'GET /api/auth/me': { status: 200, body: { user: customer } } })
    renderAt('/admin')
    expect(await screen.findByRole('heading', { name: 'Welcome, Ada' })).toBeInTheDocument()
  })
})

describe('Landing page', () => {
  it('shows the Figma hero with Login and Get Started', async () => {
    mockApi(loggedOut)
    renderAt('/')
    expect(await screen.findByRole('heading', { level: 1, name: 'We automate salary partitions that ignite financial clarity.' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Login/ })).toHaveAttribute('href', '/login')
    expect(screen.getByRole('link', { name: /Get Started/ })).toHaveAttribute('href', '/register')
    expect(screen.getByRole('img', { name: 'The PaySplit dashboard on a laptop' })).toBeInTheDocument()
    expect(document.title).toBe('We automate salary partitions · PaySplit')
  })

  it('sends a signed-in customer to the dashboard', async () => {
    mockApi({ 'GET /api/auth/me': { status: 200, body: { user: customer } } })
    renderAt('/')
    await waitFor(() => expect(window.location.pathname).toBe('/dashboard'))
  })
})
