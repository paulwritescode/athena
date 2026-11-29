import { describe, expect, it } from 'vitest'
import { donutArcs, percent, sliceColor } from './chartColors'

describe('chart helpers', () => {
  it('colours from the chart tokens, then grey', () => {
    expect(sliceColor(0)).toBe('var(--chart-1)')
    expect(sliceColor(4)).toBe('var(--chart-5)')
    expect(sliceColor(5)).toBe('var(--muted-foreground)')
  })
  it('rounds percentages and survives an empty chart', () => {
    expect(percent(1, 3)).toBe('33%')
    expect(percent(0, 0)).toBe('0%')
  })
  it('lays arcs end to end around the circle', () => {
    const arcs = donutArcs([{ key: 'a', label: 'A', value: 1 }, { key: 'b', label: 'B', value: 3 }, { key: 'c', label: 'C', value: 0 }], 100)
    expect(arcs.map((arc) => [arc.key, Math.round(arc.length), Math.round(arc.offset)])).toEqual([['a', 25, 0], ['b', 75, 25], ['c', 0, 100]])
    expect(donutArcs([{ key: 'a', label: 'A', value: 0 }], 100)).toEqual([])
  })
})
