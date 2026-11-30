// Which chart fits the data. A caller describes the shape of what it has (a
// series over time, parts of a whole, ranked categories, two measures, a part
// against a whole, one figure with a trend, a spread of numbers) and the picker
// returns one chart kind with the reason. A chart that would mislead (one
// point, all zeros, a line through two dates) is never picked: the answer is a
// plain figure or nothing. Pure, so the suite pins every choice.
import type { BarItem } from './BarList.vue'
import type { Slice } from './chartColors'
import type { LinePoint } from './LineChart.vue'

export type ChartKind = 'line' | 'area' | 'donut' | 'bars' | 'grouped' | 'progress' | 'sparkline' | 'histogram' | 'number' | 'none'

export type MeasureSeries = { label: string; values: number[] }

export type ChartData =
  /** One measure over time. `cumulative` marks a running total, drawn as an area. */
  | { shape: 'series'; points: LinePoint[]; cumulative?: boolean }
  /** Named amounts. `additive` means they add up to one whole (a donut may show it). */
  | { shape: 'categories'; items: Slice[]; additive: boolean; centerText?: string }
  /** Two measures over the same categories. */
  | { shape: 'measures'; labels: string[]; first: MeasureSeries; second: MeasureSeries }
  | { shape: 'progress'; part: number; whole: number }
  /** One headline figure with its recent points. */
  | { shape: 'trend'; points: LinePoint[] }
  /** Many plain numbers, to show how they spread. */
  | { shape: 'distribution'; values: number[] }
  /** A figure or two with nothing to draw. */
  | { shape: 'few' }

export type ChartChoice = { kind: ChartKind; reason: string }

/** Most slices a donut carries before the rest go to a ranked list. */
export const DONUT_MAX = 6
/** Fewest real time points a line needs. */
export const LINE_MIN_POINTS = 3
/** Fewest numbers a histogram needs. */
export const HISTOGRAM_MIN_VALUES = 8

function moves(values: number[]): boolean {
  return Math.max(...values) !== Math.min(...values)
}

export function pickChart(data: ChartData): ChartChoice {
  switch (data.shape) {
    case 'series': {
      const values = data.points.map((point) => point.value)
      if (values.length === 0 || values.every((value) => value === 0)) return { kind: 'none', reason: 'Nothing recorded over time.' }
      if (values.length < LINE_MIN_POINTS) return { kind: 'number', reason: 'Fewer than three points: a line would draw a trend that is not there.' }
      if (!data.cumulative && !moves(values)) return { kind: 'number', reason: 'The value never changes.' }
      return data.cumulative
        ? { kind: 'area', reason: 'A running total over three or more dates.' }
        : { kind: 'line', reason: 'Three or more time points with movement.' }
    }
    case 'categories': {
      const parts = data.items.filter((item) => item.value !== 0)
      if (parts.length === 0) return { kind: 'none', reason: 'Every value is zero.' }
      if (parts.length === 1) return { kind: 'number', reason: 'One category: nothing to compare.' }
      const positive = parts.every((item) => item.value > 0)
      if (data.additive && positive && parts.length <= DONUT_MAX) return { kind: 'donut', reason: 'Two to six parts of one whole.' }
      return { kind: 'bars', reason: positive ? 'Many categories, ranked.' : 'Negative values cannot be parts of a whole.' }
    }
    case 'measures': {
      const any = [...data.first.values, ...data.second.values].some((value) => value !== 0)
      if (!any || data.labels.length < 2) return { kind: 'none', reason: 'Not enough to compare.' }
      return { kind: 'grouped', reason: 'Two measures over the same categories.' }
    }
    case 'progress':
      if (!(data.whole > 0) || data.part < 0) return { kind: 'none', reason: 'No whole to measure against.' }
      return { kind: 'progress', reason: 'A part against its whole.' }
    case 'trend': {
      const values = data.points.map((point) => point.value)
      if (values.length === 0) return { kind: 'none', reason: 'No figure yet.' }
      if (values.length < LINE_MIN_POINTS || !moves(values)) return { kind: 'number', reason: 'Too few points for a trend.' }
      return { kind: 'sparkline', reason: 'One figure with its recent movement.' }
    }
    case 'distribution': {
      if (data.values.length === 0) return { kind: 'none', reason: 'No values.' }
      if (data.values.length < HISTOGRAM_MIN_VALUES || !moves(data.values)) return { kind: 'number', reason: 'Too few or too alike to show a spread.' }
      return { kind: 'histogram', reason: 'Many numbers: how they spread.' }
    }
    case 'few':
      return { kind: 'number', reason: 'A figure with nothing to draw.' }
  }
}

/** Largest first; everything past `keep` folds into one "Other" row (which stays last). */
export function topWithOther(items: Slice[], keep: number, otherLabel = 'Other'): Slice[] {
  const sorted = items.filter((item) => item.value !== 0).sort((a, b) => b.value - a.value)
  if (sorted.length <= keep) return sorted
  const rest = sorted.slice(keep)
  return [...sorted.slice(0, keep), { key: '__other', label: otherLabel, value: rest.reduce((sum, item) => sum + item.value, 0) }]
}

/** Slices as ranked bar rows. */
export function toBarItems(items: Slice[], text?: (value: number) => string): BarItem[] {
  return items.map((item) => ({ key: item.key, label: item.label, value: item.value, text: text ? text(item.value) : undefined }))
}

export type HistogramBin = { from: number; to: number; count: number }

/** Equal-width bins over the values, the last bin closed on the right. */
export function histogramBins(values: number[], bins = 8): HistogramBin[] {
  if (values.length === 0) return []
  const min = Math.min(...values)
  const max = Math.max(...values)
  if (min === max) return [{ from: min, to: max, count: values.length }]
  const width = (max - min) / bins
  const out: HistogramBin[] = Array.from({ length: bins }, (_, index) => ({ from: min + index * width, to: min + (index + 1) * width, count: 0 }))
  for (const value of values) out[Math.min(bins - 1, Math.floor((value - min) / width))]!.count += 1
  return out
}
