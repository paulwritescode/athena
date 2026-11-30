import { describe, expect, it } from 'vitest'
import { histogramBins, pickChart, topWithOther, type ChartData } from './chartPicker'

const pts = (...values: number[]) => values.map((value, index) => ({ key: String(index), label: String(index), value }))
const slices = (...values: number[]) => values.map((value, index) => ({ key: `k${index}`, label: `K${index}`, value }))
const kind = (data: ChartData) => pickChart(data).kind

describe('pickChart series', () => {
  it('draws a line only for three or more points that move', () => {
    expect(kind({ shape: 'series', points: pts(1, 3, 2) })).toBe('line')
    expect(kind({ shape: 'series', points: pts(1, 3) })).toBe('number')
    expect(kind({ shape: 'series', points: pts(5, 5, 5) })).toBe('number')
  })
  it('draws a running total as an area', () => {
    expect(kind({ shape: 'series', points: pts(1, 3, 6), cumulative: true })).toBe('area')
    expect(kind({ shape: 'series', points: pts(1, 3), cumulative: true })).toBe('number')
  })
  it('draws nothing for no points or all zeros', () => {
    expect(kind({ shape: 'series', points: [] })).toBe('none')
    expect(kind({ shape: 'series', points: pts(0, 0, 0) })).toBe('none')
  })
})

describe('pickChart categories', () => {
  it('draws a donut for two to six parts of a whole', () => {
    expect(kind({ shape: 'categories', items: slices(3, 1), additive: true })).toBe('donut')
    expect(kind({ shape: 'categories', items: slices(1, 1, 1, 1, 1, 1), additive: true })).toBe('donut')
  })
  it('ranks many categories and anything that is not a whole', () => {
    expect(kind({ shape: 'categories', items: slices(1, 1, 1, 1, 1, 1, 1), additive: true })).toBe('bars')
    expect(kind({ shape: 'categories', items: slices(3, 1), additive: false })).toBe('bars')
    expect(kind({ shape: 'categories', items: slices(3, -1), additive: true })).toBe('bars')
  })
  it('shows a number for one category and nothing for zeros', () => {
    expect(kind({ shape: 'categories', items: slices(3, 0), additive: true })).toBe('number')
    expect(kind({ shape: 'categories', items: slices(0, 0), additive: true })).toBe('none')
    expect(kind({ shape: 'categories', items: [], additive: true })).toBe('none')
  })
})

describe('pickChart other shapes', () => {
  const measures = (a: number[], b: number[]): ChartData => ({ shape: 'measures', labels: a.map((_, i) => `L${i}`), first: { label: 'A', values: a }, second: { label: 'B', values: b } })
  it('groups two measures', () => {
    expect(kind(measures([1, 2], [2, 1]))).toBe('grouped')
    expect(kind(measures([0, 0], [0, 0]))).toBe('none')
    expect(kind(measures([1], [2]))).toBe('none')
  })
  it('shows progress only against a real whole', () => {
    expect(kind({ shape: 'progress', part: 40, whole: 100 })).toBe('progress')
    expect(kind({ shape: 'progress', part: 40, whole: 0 })).toBe('none')
  })
  it('uses a sparkline for a figure with a moving trend', () => {
    expect(kind({ shape: 'trend', points: pts(1, 2, 4) })).toBe('sparkline')
    expect(kind({ shape: 'trend', points: pts(1, 2) })).toBe('number')
    expect(kind({ shape: 'trend', points: [] })).toBe('none')
  })
  it('uses a histogram for many differing numbers', () => {
    expect(kind({ shape: 'distribution', values: [1, 2, 3, 4, 5, 6, 7, 8] })).toBe('histogram')
    expect(kind({ shape: 'distribution', values: [1, 2, 3] })).toBe('number')
    expect(kind({ shape: 'distribution', values: [4, 4, 4, 4, 4, 4, 4, 4] })).toBe('number')
    expect(kind({ shape: 'distribution', values: [] })).toBe('none')
  })
  it('shows a figure for few values', () => {
    expect(kind({ shape: 'few' })).toBe('number')
  })
})

describe('helpers', () => {
  it('keeps the top rows and folds the rest into Other last', () => {
    const out = topWithOther(slices(1, 9, 5, 3, 2, 8, 4), 5)
    expect(out.map((item) => item.value)).toEqual([9, 8, 5, 4, 3, 3])
    expect(out[5]).toMatchObject({ key: '__other', label: 'Other' })
    expect(topWithOther(slices(2, 1), 5)).toHaveLength(2)
  })
  it('bins values so every value lands once', () => {
    const bins = histogramBins([1, 2, 3, 4, 5, 6, 7, 8, 9, 10], 5)
    expect(bins.map((bin) => bin.count)).toEqual([2, 2, 2, 2, 2])
    expect(histogramBins([3, 3], 5)).toEqual([{ from: 3, to: 3, count: 2 }])
  })
})
