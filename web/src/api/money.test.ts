import { describe, expect, it } from 'vitest'
import { nairaPreview } from './money'

describe('nairaPreview', () => {
  it('formats what was typed with commas and two decimals, using the text not floats', () => {
    expect(nairaPreview('20000')).toBe('₦20,000.00')
    expect(nairaPreview('1500000.5')).toBe('₦1,500,000.50')
    expect(nairaPreview('9999999999999.99')).toBe('₦9,999,999,999,999.99')
    expect(nairaPreview('0.13')).toBe('₦0.13')
  })

  it('says nothing for empty or invalid input', () => {
    expect(nairaPreview('')).toBeNull()
    expect(nairaPreview('20,000')).toBeNull()
    expect(nairaPreview('1.234')).toBeNull()
  })
})
