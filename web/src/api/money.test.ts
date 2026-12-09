import { describe, expect, it } from 'vitest'
import { compactKobo, formatKobo, nairaPreview, wholeNaira } from './money'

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

describe('formatKobo', () => {
  it('formats integer kobo exactly, with grouping and two decimals', () => {
    expect(formatKobo(0)).toBe('0.00')
    expect(formatKobo(5)).toBe('0.05')
    expect(formatKobo(4000000)).toBe('40,000.00')
    expect(formatKobo(123456789012)).toBe('1,234,567,890.12')
    expect(formatKobo(-150)).toBe('-1.50')
  })

  it('shortens for chart axes', () => {
    expect(compactKobo(0)).toBe('₦0')
    expect(compactKobo(6500000)).toBe('₦65k')
    expect(compactKobo(150000000)).toBe('₦1.5m')
    expect(compactKobo(99900)).toBe('₦999')
  })
})

describe('wholeNaira', () => {
  it('drops .00 from whole amounts and keeps real kobo', () => {
    expect(wholeNaira('190,000.00')).toBe('190,000')
    expect(wholeNaira('1,000.13')).toBe('1,000.13')
    expect(wholeNaira('0.00')).toBe('0')
  })
})
