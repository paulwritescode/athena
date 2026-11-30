import { describe, expect, it } from 'vitest'
import { createStockBalances } from './stockBalances'

const bin = (itemId: string, onHand: string, available: string) => ({ itemId, onHand, available })

describe('stock balances for a page of Records', () => {
  it('totals bins per item in one call and gives items without bins zero', async () => {
    const calls: string[][] = []
    const load = createStockBalances(async (req) => {
      calls.push(req.itemIds)
      return { bins: [bin('a', '10.000000', '8.000000'), bin('a', '2.5', '2.5'), bin('b', '1', '0')], nextPageToken: '' }
    })
    const totals = await load(['a', 'b', 'c'])
    expect(calls).toEqual([['a', 'b', 'c']])
    expect(totals).toEqual({
      a: { onHand: '12.5', available: '10.5', bins: 2 },
      b: { onHand: '1', available: '0', bins: 1 },
      c: { onHand: '0', available: '0', bins: 0 },
    })
  })

  it('follows page tokens', async () => {
    const tokens: string[] = []
    const load = createStockBalances(async (req) => {
      tokens.push(req.pageToken)
      return req.pageToken === ''
        ? { bins: [bin('a', '1', '1')], nextPageToken: 'next' }
        : { bins: [bin('a', '2', '1')], nextPageToken: '' }
    })
    expect(await load(['a'])).toEqual({ a: { onHand: '3', available: '2', bins: 2 } })
    expect(tokens).toEqual(['', 'next'])
  })

  it('resolves null when the lookup fails, so cells stay empty', async () => {
    const load = createStockBalances(async () => { throw new Error('unavailable') })
    expect(await load(['a'])).toBeNull()
  })

  it('drops a stale answer that arrives after a newer load', async () => {
    const releases: (() => void)[] = []
    const load = createStockBalances((req) => new Promise((resolve) => {
      releases.push(() => resolve({ bins: [bin(req.itemIds[0], '1', '1')], nextPageToken: '' }))
    }))
    const first = load(['page1'])
    const second = load(['page2'])
    releases[1]()
    releases[0]()
    expect(await first).toBeNull()
    expect(await second).toEqual({ page2: { onHand: '1', available: '1', bins: 1 } })
  })
})
