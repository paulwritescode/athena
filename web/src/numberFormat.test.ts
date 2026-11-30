import { describe, expect, it } from 'vitest'
import { currencyGlyph, formatMoney, formatNumber, formatQuantity } from './numberFormat'

const n = '\u00a0'
describe('number format', () => {
  it('groups thousands with a no-break space', () => {
    expect(formatNumber('10000')).toBe(`10${n}000`)
    expect(formatNumber(1234567)).toBe(`1${n}234${n}567`)
    expect(formatNumber('999')).toBe('999')
  })
  it('keeps decimals and signs', () => {
    expect(formatNumber('10000.00')).toBe(`10${n}000.00`)
    expect(formatNumber('-1500.5')).toBe(`-1${n}500.5`)
    expect(formatNumber('0.000001')).toBe('0.000001')
    expect(formatNumber('12345678901234567890.12')).toBe(`12${n}345${n}678${n}901${n}234${n}567${n}890.12`)
  })
  it('leaves empty and non-numbers alone', () => {
    expect(formatNumber('')).toBe('')
    expect(formatNumber(null)).toBe('')
    expect(formatNumber('abc')).toBe('abc')
  })
  it('names the glyph for money', () => {
    expect(currencyGlyph('usd')).toBe('$')
    expect(currencyGlyph('EUR')).toBe('\u20ac')
    expect(currencyGlyph('GBP')).toBe('\u00a3')
    expect(currencyGlyph('KES')).toBe('KSh')
    expect(currencyGlyph('UGX')).toBe('UGX')
    expect(formatMoney('10000.00', 'KES')).toEqual({ glyph: 'KSh', text: `10${n}000.00` })
    expect(formatMoney('5', undefined)).toEqual({ glyph: '', text: '5' })
  })
  it('adds the unit to a quantity', () => {
    expect(formatQuantity('1200', 'kg')).toBe(`1${n}200${n}kg`)
    expect(formatQuantity('3')).toBe('3')
    expect(formatQuantity('', 'kg')).toBe('')
  })
})
