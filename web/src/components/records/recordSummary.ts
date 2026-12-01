// What a hover card says about one Record, chosen by field attributes and
// never by names: the label field is the title, then the status, the first
// money, the first date and the first contact-like field, never an id and
// never an empty value. The footer counts a related type that links here, and
// the chart goes through the picker. Pure, so the suite pins every choice.
import { pickChart, type ChartChoice, type ChartData } from '@/components/charts/chartPicker'
import { recordFieldText, looksLikeId } from '@/components/records/recordColumns'
import type { Record as RecordMessage, RelatedSummary } from '@/gen/athena/v1/records_pb'
import { currencyGlyph, formatNumber } from '@/numberFormat'
import type { Field, RecordType } from '@/types'

export type SummaryFact = { label: string; text: string; glyph?: string }
export type SummaryChart = { data: ChartData; choice: ChartChoice; title: string; summary: string }
export type SummaryFooter = { text: string; chart: SummaryChart | null }

/** Most facts a card shows. */
export const MAX_FACTS = 5
const contactTypes = new Set(['Email', 'Phone', 'URL'])
const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

/** "2026-11-25" as "25 Nov 2026"; anything else stays as it is. */
export function dateText(day: string): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(day)
  if (!match) return day
  return `${Number(match[3])} ${months[Number(match[2]) - 1] ?? ''} ${match[1]}`
}

/** The name the card is titled with: the label field, else the first readable text. */
export function summaryTitle(type: RecordType, record: RecordMessage): string {
  const ordered = [...type.fields].sort((a, b) => Number(b.name === type.label_field) - Number(a.name === type.label_field))
  for (const field of ordered) {
    if (field.type === 'Image' || field.type === 'Link') continue
    const text = recordFieldText(field, record, {})
    if (text !== '' && !looksLikeId(text)) return text
  }
  return record.name && !looksLikeId(record.name) ? record.name : ''
}

function fact(field: Field, record: RecordMessage, linkLabels: Record<string, string>): SummaryFact | null {
  const text = recordFieldText(field, record, linkLabels)
  if (text === '' || looksLikeId(text)) return null
  if (field.type === 'Money') {
    const own = record.values['currency']?.kind
    const currency = field.currency || (own?.case === 'stringValue' ? own.value : '')
    return { label: field.label, text: formatNumber(text), glyph: currency ? currencyGlyph(currency) : undefined }
  }
  if (field.type === 'Number') return { label: field.label, text: formatNumber(text) }
  if (field.type === 'Date') return { label: field.label, text: dateText(text) }
  return { label: field.label, text }
}

/**
 * Up to MAX_FACTS facts: the first Enum (the status), the first Money, the
 * first Date, the first contact-like field, then other readable fields in
 * order. The title field is left out because the card header shows it.
 */
export function summaryFacts(type: RecordType, record: RecordMessage, linkLabels: Record<string, string> = {}): SummaryFact[] {
  const title = summaryTitle(type, record)
  const fields = type.fields.filter((field) => field.type !== 'Image' && field.type !== 'Long text')
  const first = (test: (field: Field) => boolean) => fields.find((field) => test(field) && fact(field, record, linkLabels) !== null)
  const picked: Field[] = []
  for (const field of [
    first((f) => f.type === 'Enum'),
    first((f) => f.type === 'Money'),
    first((f) => f.type === 'Date'),
    first((f) => contactTypes.has(f.type)),
  ]) {
    if (field && !picked.includes(field)) picked.push(field)
  }
  for (const field of fields) if (!picked.includes(field)) picked.push(field)
  const out: SummaryFact[] = []
  for (const field of picked) {
    const one = fact(field, record, linkLabels)
    if (!one || one.text === title) continue
    out.push(one)
    if (out.length === MAX_FACTS) break
  }
  return out
}

function chartFor(related: RelatedSummary, type: RecordType | undefined): SummaryChart | null {
  const label = type?.label ?? related.recordTypeKey
  const slices = related.byStatus.map((slice) => ({ key: slice.status, label: slice.status, value: Number(slice.count) }))
  const byStatus = pickChart({ shape: 'categories', items: slices, additive: true })
  if (byStatus.kind === 'donut' && slices.length >= 2) {
    return { data: { shape: 'categories', items: slices, additive: true }, choice: byStatus, title: label, summary: `${label} by status` }
  }
  const points = related.series.map((point) => ({ key: point.bucket, label: point.bucket, value: Number(point.value) }))
  const line = pickChart({ shape: 'series', points })
  if (line.kind === 'line') return { data: { shape: 'series', points }, choice: line, title: label, summary: `${label} per month` }
  return null
}

/**
 * The footer for the related type with the most Records: "3 invoices, last on
 * 25 Nov 2026" with its chart, or null when nothing links here. The type label
 * comes from the library and is never typed.
 */
export function summaryFooter(related: RelatedSummary[], types: RecordType[]): SummaryFooter | null {
  const busiest = [...related].filter((item) => item.count > 0n).sort((a, b) => Number(b.count - a.count))[0]
  if (!busiest) return null
  const type = types.find((item) => item.name === busiest.recordTypeKey)
  const label = (type?.label ?? busiest.recordTypeKey).toLowerCase()
  const text = `${formatNumber(String(busiest.count))} ${label}${busiest.lastDate ? `, last on ${dateText(busiest.lastDate)}` : ''}`
  return { text, chart: chartFor(busiest, type) }
}
