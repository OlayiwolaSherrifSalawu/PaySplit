// The one place the frontend talks to the backend. Same origin, so the
// browser sends the HttpOnly session cookie automatically; JavaScript never
// sees it.

export class ApiError extends Error {
  status: number
  code: string
  fields?: Record<string, string>
  retryAfterSeconds?: number

  constructor(status: number, body: { error?: string; message?: string; fields?: Record<string, string>; retryAfterSeconds?: number }) {
    super(body.message ?? 'Something went wrong. Please try again.')
    this.status = status
    this.code = body.error ?? 'unknown_error'
    this.fields = body.fields
    this.retryAfterSeconds = body.retryAfterSeconds
  }
}

export async function api<T>(method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE', path: string, body?: unknown): Promise<T> {
  const res = await fetch(`/api${path}`, {
    method,
    credentials: 'same-origin',
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new ApiError(res.status, data)
  return data as T
}

// errorText turns any failure into one sentence for the user.
export function errorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === 'rate_limited' && err.retryAfterSeconds) {
      return `Too many attempts. Try again in ${err.retryAfterSeconds} seconds.`
    }
    return err.message
  }
  return "Couldn't reach PaySplit. Check your connection and try again."
}
