import { describe, expect, it } from 'vitest'
import { addDecimalStrings } from './decimals'

describe('addDecimalStrings', () => {
  it('adds ledger amounts exactly', () => {
    expect(addDecimalStrings('90.000000', '10.000000')).toBe('100')
    expect(addDecimalStrings('0.1', '0.2')).toBe('0.3')
    expect(addDecimalStrings('1.255555', '2.000005')).toBe('3.25556')
  })

  it('handles negatives and zero', () => {
    expect(addDecimalStrings('-1.5', '1.5')).toBe('0')
    expect(addDecimalStrings('0', '0.000000')).toBe('0')
    expect(addDecimalStrings('-2', '1')).toBe('-1')
  })
})
