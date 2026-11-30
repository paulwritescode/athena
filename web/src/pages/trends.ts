// Which line charts Home shows, and how a raw daily series becomes a readable
// one. Home asks the server for daily points over the last year, then picks the
// grain that fits (days, weeks or months), fills the gaps with zero, and keeps
// a chart only when it has a shape to show: at least three points and some
// change. Pure, so the suite pins the choices.
import { addDecimalStrings } from '@/decimals'
import { pickChart } from '@/components/charts/chartPicker'
import type { Field, RecordType } from '@/types'

export type Grain = 'day' | 'week' | 'month'
export type RawPoint = { bucket: string; value: string }
export type SeriesPoint = { key: string; label: string; value: number; text: string }

const MONEY_WORDS = ['total', 'amount', 'price', 'value', 'budget', 'cost', 'sum']
const DATE_WORDS = ['issue', 'invoice_date', 'order_date', 'posting', 'date', 'start', 'due']
const numeric = new Set(['Money', 'Number', 'Currency', 'Quantity'])

export type TrendCandidate = { type: RecordType; dateField: Field; measure: Field | null }

/** The date field that best says "when": issue and posting dates before due dates. */
export function pickDateField(fields: Field[]): Field | null {
  const dates = fields.filter((field) => field.type === 'Date')
  if (dates.length === 0) return null
  const rank = (field: Field) => {
    const key = `${field.name} ${field.label}`.toLowerCase()
    const at = DATE_WORDS.findIndex((word) => key.includes(word))
    return at === -1 ? DATE_WORDS.length : at
  }
  return [...dates].sort((a, b) => rank(a) - rank(b))[0] ?? null
}

/** A money or number field worth summing: totals and amounts, else the first money field. */
export function pickMeasure(fields: Field[]): Field | null {
  const candidates = fields.filter((field) => numeric.has(field.type))
  const named = candidates.find((field) => MONEY_WORDS.some((word) => `${field.name} ${field.label}`.toLowerCase().includes(word)))
  return named ?? candidates.find((field) => field.type === 'Money') ?? null
}

/** Record Types that carry dates, biggest first, each with what to sum (or count). */
export function trendCandidates(types: RecordType[], limit: number): TrendCandidate[] {
  return types
    .filter((type) => !type.count_hidden && (type.record_count ?? 0) > 0 && type.kind !== 'child')
    .map((type) => ({ type, dateField: pickDateField(type.fields), measure: pickMeasure(type.fields) }))
    .filter((candidate): candidate is TrendCandidate => candidate.dateField !== null)
    // Money first (a total over time says the most), then by how many records.
    .sort((a, b) => Number(b.measure?.type === 'Money') - Number(a.measure?.type === 'Money') || (b.type.record_count ?? 0) - (a.type.record_count ?? 0))
    .slice(0, limit)
}

function parse(day: string): Date {
  return new Date(`${day}T00:00:00Z`)
}
function iso(date: Date): string {
  return date.toISOString().slice(0, 10)
}
/** The grain that fits a span: days up to a month, weeks up to five months, then months. */
export function grainFor(firstDay: string, lastDay: string): Grain {
  const days = (parse(lastDay).getTime() - parse(firstDay).getTime()) / 86400000
  return days <= 31 ? 'day' : days <= 150 ? 'week' : 'month'
}
function startOf(day: string, grain: Grain): string {
  const date = parse(day)
  if (grain === 'month') return iso(new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), 1)))
  if (grain === 'week') {
    const offset = (date.getUTCDay() + 6) % 7
    return iso(new Date(date.getTime() - offset * 86400000))
  }
  return day
}
function next(day: string, grain: Grain): string {
  const date = parse(day)
  if (grain === 'month') return iso(new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth() + 1, 1)))
  return iso(new Date(date.getTime() + (grain === 'week' ? 7 : 1) * 86400000))
}
const monthName = new Intl.DateTimeFormat('en-GB', { month: 'short', year: 'numeric', timeZone: 'UTC' })
const dayName = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' })
export function bucketLabel(day: string, grain: Grain): string {
  return grain === 'month' ? monthName.format(parse(day)) : dayName.format(parse(day))
}

/**
 * Daily points to the grain that fits, gaps filled with zero. Sums stay exact:
 * the decimal strings add as decimals, and only the chart reads them as numbers.
 */
export function toSeries(points: RawPoint[], grainOverride?: Grain): { grain: Grain; points: SeriesPoint[] } {
  if (points.length === 0) return { grain: 'month', points: [] }
  const days = points.map((point) => point.bucket).sort()
  const grain = grainOverride ?? grainFor(days[0]!, days[days.length - 1]!)
  const sums = new Map<string, string>()
  for (const point of points) {
    const key = startOf(point.bucket, grain)
    sums.set(key, addDecimalStrings(sums.get(key) ?? '0', point.value))
  }
  const keys = [...sums.keys()].sort()
  const out: SeriesPoint[] = []
  for (let key = keys[0]!; key <= keys[keys.length - 1]!; key = next(key, grain)) {
    const text = sums.get(key) ?? '0'
    out.push({ key, label: bucketLabel(key, grain), value: Number(text), text })
  }
  return { grain, points: out }
}

/** A series is worth drawing when the chart picker answers with a line. */
export function worthDrawing(points: SeriesPoint[]): boolean {
  return pickChart({ shape: 'series', points: points.map((point) => ({ key: point.key, label: point.label, value: point.value })) }).kind === 'line'
}
/** "Up 12% on the month before", or "" when there is nothing to compare. */
export function changeText(points: SeriesPoint[], grain: Grain): string {
  if (points.length < 2) return ''
  const last = points[points.length - 1]!.value
  const before = points[points.length - 2]!.value
  if (before === 0) return last > 0 ? 'New this period' : ''
  const change = Math.round(((last - before) / Math.abs(before)) * 100)
  if (change === 0) return `Level with the ${grain} before`
  return `${change > 0 ? 'Up' : 'Down'} ${Math.abs(change)}% on the ${grain} before`
}
