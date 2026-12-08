import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { customer, mockApi } from '../test/mockApi'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const items = [
  { id: 'n2', event: 'split_summary', title: 'Salary split', body: '₦80,000.00 was split across your rules.', readAt: null, createdAt: '2026-12-08T10:05:00Z' },
  { id: 'n1', event: 'salary_received', title: 'Salary received', body: '₦100,000.00 arrived in your salary account.', readAt: null, createdAt: '2026-12-08T10:00:00Z' },
]

describe('Notification centre', () => {
  it('bell shows unread count and marks read when opened', async () => {
    let read = false
    const calls = mockApi({
      'GET /api/auth/me': { status: 200, body: { user: customer } },
      'GET /api/kyc': { status: 200, body: { status: 'in_progress', nextStep: 'identity', country: 'NG', phone: '', idType: '', idLast4: '', failureReason: '', attemptsLeft: 3 } },
      'GET /api/salary-schedule': { status: 200, body: { day: 0, nextExpectedDate: '' } },
      'GET /api/notifications': () => ({ status: 200, body: { unread: read ? 0 : 2, items: items.map((n) => ({ ...n, readAt: read ? '2026-12-08T11:00:00Z' : null })) } }),
      'POST /api/notifications/read': () => { read = true; return { status: 204 } },
    })
    window.history.pushState({}, '', '/settings')
    render(<App />)
    const user = userEvent.setup()

    const bell = await screen.findByRole('button', { name: 'Notifications, 2 unread' })
    expect(bell).toHaveAttribute('aria-expanded', 'false')
    await user.click(bell)
    expect(bell).toHaveAttribute('aria-expanded', 'true')
    const panel = screen.getByRole('list', { name: 'Notifications' })
    expect(within(panel).getByText('Salary split')).toBeInTheDocument()
    expect(within(panel).getByText('₦100,000.00 arrived in your salary account.')).toBeInTheDocument()
    await waitFor(() => expect(calls.some((c) => c.method === 'POST' && c.path === '/api/notifications/read')).toBe(true))
    expect(await screen.findByRole('button', { name: 'Notifications, 0 unread' })).toBeInTheDocument()

    await user.keyboard('{Escape}')
    expect(screen.queryByRole('list', { name: 'Notifications' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^Notifications,/ })).toHaveFocus()
  })
})
