import { describe, expect, it } from 'vitest'
import { safeNext } from './useMe'

describe('safeNext', () => {
  it('keeps a same-site path', () => {
    expect(safeNext('/transactions?page=2')).toBe('/transactions?page=2')
  })
  it('refuses another site', () => {
    expect(safeNext('https://evil.com')).toBeNull()
    expect(safeNext('//evil.com')).toBeNull()
  })
  it('refuses a backslash path the browser would treat as another site', () => {
    expect(safeNext('/\\evil.com')).toBeNull()
  })
  it('refuses nothing at all', () => {
    expect(safeNext(null)).toBeNull()
    expect(safeNext('')).toBeNull()
  })
})
