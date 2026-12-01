import { describe, expect, it } from 'vitest'
import {
  allocateDecimal,
  allocateUnits,
  deriveSettlementSide,
  formatUnits,
  isZeroAmount,
  parseDecimalUnits,
  settleBlockedMessage,
  sumAmounts,
  trimAmount,
} from './settle'

// The desk preview mirrors internal/types/allocate.go exactly; these cases
// track its Go vectors (TestAllocateExamples, TestAllocateSumsExactly).
describe('allocateUnits', () => {
  it('splits 100 three ways with the leftover on the head', () => {
    expect(allocateUnits(100n, [1n, 1n, 1n])).toEqual([34n, 33n, 33n])
  })

  it('mirrors negative totals', () => {
    expect(allocateUnits(-100n, [1n, 1n, 1n])).toEqual([-34n, -33n, -33n])
  })

  it('gives zero weights zero', () => {
    expect(allocateUnits(5n, [1n, 0n])).toEqual([5n, 0n])
  })

  it('refuses empty, all-zero and negative weights', () => {
    expect(() => allocateUnits(5n, [])).toThrow()
    expect(() => allocateUnits(5n, [0n, 0n])).toThrow()
    expect(() => allocateUnits(5n, [1n, -1n])).toThrow()
  })

  it('sums exactly over many splits', () => {
    const totals = [0n, 1n, 7n, 99n, 100n, 10000n, -3n]
    const weightSets: bigint[][] = [[1n], [1n, 1n], [2n, 1n], [100n, 60n, 40n], [3n, 0n, 2n]]
    for (const total of totals) {
      for (const weights of weightSets) {
        const parts = allocateUnits(total, weights)
        expect(parts.reduce((acc, part) => acc + part, 0n)).toBe(total)
      }
    }
  })
})

describe('allocateDecimal', () => {
  it('splits 10.00 three ways at ledger scale', () => {
    expect(allocateDecimal('10.00', [1n, 1n, 1n])).toEqual(['3.333334', '3.333333', '3.333333'])
  })

  it('rejects amounts past ledger scale', () => {
    expect(() => allocateDecimal('0.0000001', [1n])).toThrow()
  })
})

describe('decimal helpers', () => {
  it('parses and formats minor units', () => {
    expect(parseDecimalUnits('100.50', 6)).toBe(100500000n)
    expect(parseDecimalUnits('-3', 2)).toBe(-300n)
    expect(formatUnits(100500000n, 6)).toBe('100.500000')
    expect(formatUnits(-300n, 2)).toBe('-3.00')
    expect(() => parseDecimalUnits('ten', 2)).toThrow()
  })

  it('trims display amounts and spots zeros', () => {
    expect(trimAmount('100.000000')).toBe('100')
    expect(trimAmount('100.50')).toBe('100.5')
    expect(trimAmount('0.00')).toBe('0')
    expect(isZeroAmount('')).toBe(true)
    expect(isZeroAmount('0.000000')).toBe(true)
    expect(isZeroAmount('0.01')).toBe(false)
  })

  it('sums exactly', () => {
    expect(sumAmounts(['60.00', '40.00'])).toBe('100.000000')
    expect(sumAmounts([])).toBe('0.000000')
  })
})

describe('deriveSettlementSide', () => {
  it('settles the opposite side of unanimous legs', () => {
    expect(deriveSettlementSide([{ debit: '', credit: '100.00' }])).toBe('debit')
    expect(deriveSettlementSide([{ debit: '100.00', credit: '' }])).toBe('credit')
    expect(deriveSettlementSide([
      { debit: '', credit: '60.00' },
      { debit: '', credit: '40.00' },
    ])).toBe('debit')
  })

  it('refuses mixed and empty legs', () => {
    expect(deriveSettlementSide([
      { debit: '', credit: '60.00' },
      { debit: '40.00', credit: '' },
    ])).toBeNull()
    expect(deriveSettlementSide([])).toBeNull()
    expect(deriveSettlementSide([{ debit: '', credit: '' }])).toBeNull()
  })
})

describe('settleBlockedMessage', () => {
  it('maps settlement refusals to one plain sentence', () => {
    expect(settleBlockedMessage(new Error('failed_precondition: item X is already settled'))).toBe(
      'Could not settle: item X is already settled.',
    )
    expect(settleBlockedMessage(new Error('failed_precondition: period "fy" is soft-closed'))).toBe(
      'Could not settle: period "fy" is soft-closed.',
    )
  })

  it('leaves other failures to their own path', () => {
    expect(settleBlockedMessage(new Error('permission_denied: nope'))).toBeNull()
    expect(settleBlockedMessage(new Error('boom'))).toBeNull()
  })
})
