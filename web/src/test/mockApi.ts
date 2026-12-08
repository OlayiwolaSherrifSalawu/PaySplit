import { vi } from 'vitest'

type Reply = { status: number; body?: unknown }
// url is the full request URL, query string included.
export type Call = { method: string; path: string; url: string; body: unknown }

// mockApi replaces fetch with a tiny fake server: routes map "METHOD /path"
// to a reply (or a function of the request body). Every call is recorded.
export function mockApi(routes: Record<string, Reply | ((body: unknown) => Reply)>) {
  const calls: Call[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'
      const path = input.split('?')[0]
      const body = init?.body ? JSON.parse(init.body as string) : undefined
      calls.push({ method, path, url: input, body })
      const route = routes[`${method} ${path}`]
      const reply = typeof route === 'function' ? route(body) : (route ?? { status: 404, body: { error: 'not_found', message: 'No such API endpoint.' } })
      return new Response(reply.body === undefined ? null : JSON.stringify(reply.body), {
        status: reply.status,
        headers: { 'Content-Type': 'application/json' },
      })
    }),
  )
  return calls
}

export const loggedOut = { 'GET /api/auth/me': { status: 401, body: { error: 'unauthenticated', message: 'Please sign in.' } } }

export const customer = {
  id: 'u1', firstName: 'Ada', lastName: 'Obi', email: 'ada@x.com', role: 'customer', emailVerified: true,
}
