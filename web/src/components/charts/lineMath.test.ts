import { describe, expect, it } from 'vitest'
import { monotonePath, nearestIndex, niceTicks } from './lineMath'

describe('line chart math', () => {
  it('picks round ticks that cover the data', () => {
    expect(niceTicks(0, 100)).toEqual([0, 25, 50, 75, 100])
    expect(niceTicks(0, 87)).toEqual([0, 25, 50, 75, 100])
    expect(niceTicks(3, 3)).toEqual([0, 3])
    expect(niceTicks(0, 0)).toEqual([0, 1])
    const ticks = niceTicks(1200, 9400)
    expect(ticks[0]).toBeLessThanOrEqual(1200)
    expect(ticks[ticks.length - 1]).toBeGreaterThanOrEqual(9400)
  })
  it('draws a curve that stays between neighbouring values', () => {
    const path = monotonePath([[0, 100], [10, 50], [20, 50], [30, 10]])
    expect(path.startsWith('M0,100')).toBe(true)
    // Every control point's y stays inside the data's range: no overshoot.
    const ys = [...path.matchAll(/[CM ]?(-?[\d.]+),(-?[\d.]+)/g)].map((m) => Number(m[2]))
    expect(Math.min(...ys)).toBeGreaterThanOrEqual(10)
    expect(Math.max(...ys)).toBeLessThanOrEqual(100)
    expect(monotonePath([])).toBe('')
    expect(monotonePath([[5, 5]])).toBe('M5,5')
  })
  it('finds the nearest point', () => {
    expect(nearestIndex([0, 10, 20, 30], 14)).toBe(1)
    expect(nearestIndex([0, 10, 20, 30], 26)).toBe(3)
  })
})
