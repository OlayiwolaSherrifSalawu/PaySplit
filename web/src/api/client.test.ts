import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from './client'
import { mockApi } from '../test/mockApi'

afterEach(() => vi.unstubAllGlobals())

describe('api client', () => {
  it('returns parsed JSON on success and sends JSON', async () => {
    const calls = mockApi({ 'POST /api/x': { status: 200, body: { ok: true } } })
    await expect(api('POST', '/x', { a: 1 })).resolves.toEqual({ ok: true })
    expect(calls[0]).toEqual({ method: 'POST', path: '/api/x', url: '/api/x', body: { a: 1 } })
  })

  it('throws ApiError with the server code, message and fields', async () => {
    mockApi({
      'POST /api/x': { status: 400, body: { error: 'validation_failed', message: 'Please fix the highlighted fields.', fields: { email: 'bad' } } },
    })
    const err = await api('POST', '/x', {}).catch((e) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 400, code: 'validation_failed', message: 'Please fix the highlighted fields.', fields: { email: 'bad' } })
  })

  it('carries retryAfterSeconds on 429', async () => {
    mockApi({ 'POST /api/x': { status: 429, body: { error: 'rate_limited', message: 'Too many attempts.', retryAfterSeconds: 42 } } })
    await expect(api('POST', '/x', {})).rejects.toMatchObject({ status: 429, retryAfterSeconds: 42 })
  })

  it('returns undefined for 204', async () => {
    mockApi({ 'POST /api/x': { status: 204 } })
    await expect(api('POST', '/x')).resolves.toBeUndefined()
  })
})
