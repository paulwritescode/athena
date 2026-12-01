// The chart under a record in the context column: what its lines add up to.
// Only a measure that adds up is charted (a line amount, else quantity times a
// unit price or cost, never a unit price alone), and the lines must add up to
// the parent's own total when it has one, otherwise no chart shows. Slices are
// named by the first human column of the line (a linked name, a label, a text),
// never a unit or an id. Pure, so the suite pins the choices.
import { pickChart, type ChartData } from '@/components/charts/chartPicker'
import { recordFieldText, looksLikeId } from '@/components/records/recordColumns'
import { addDecimalStrings } from '@/decimals'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import { currencyGlyph, formatNumber } from '@/numberFormat'
import { pickDateField } from '@/pages/trends'
import type { Field, RecordType } from '@/types'

/** What the context column draws: the picker's data plus the words around it. */
export type ContextChart = { title: string; total: string; data: ChartData; summary: string; valueText: (value: number) => string }

export type AddingMeasure = { kind: 'field'; field: Field } | { kind: 'product'; quantity: Field; unitValue: Field }

const numeric = new Set(['Money', 'Number', 'Currency', 'Quantity'])
const UNIT_WORDS = /unit|price|rate|cost|each|per_/i
const AMOUNT_WORDS = /amount|total|value/i
const QUANTITY_WORDS = /qty|quantity/i
const UNIT_VALUE_WORDS = /price|cost|rate/i
const PARENT_TOTAL_WORDS = /total|amount|grand/i
const NOT_A_TOTAL = /paid|remaining|balance|tax|discount|due/i
const NUMBER = /^-?\d+(\.\d+)?$/

function words(field: Field): string {
  return `${field.name} ${field.label}`
}

/** The measure of a line that adds up, or null when only a unit price is there. */
export function pickAddingMeasure(fields: Field[]): AddingMeasure | null {
  const candidates = fields.filter((field) => numeric.has(field.type))
  const amount = candidates.find((field) => AMOUNT_WORDS.test(words(field)) && !UNIT_WORDS.test(words(field)))
  if (amount) return { kind: 'field', field: amount }
  const quantity = candidates.find((field) => QUANTITY_WORDS.test(words(field)))
  const unitValue = candidates.find((field) => field !== quantity && UNIT_VALUE_WORDS.test(words(field)))
  return quantity && unitValue ? { kind: 'product', quantity, unitValue } : null
}

/** The field that holds a parent's own total, if it has one. */
export function parentTotalField(type: RecordType): Field | null {
  return type.fields.find((field) => numeric.has(field.type) && PARENT_TOTAL_WORDS.test(words(field)) && !NOT_A_TOTAL.test(words(field))) ?? null
}

/** One line's amount as a decimal string, or null when it has none. */
export function lineAmount(measure: AddingMeasure, row: RecordMessage): string | null {
  if (measure.kind === 'field') {
    const text = recordFieldText(measure.field, row, {})
    return NUMBER.test(text) ? text : null
  }
  const quantity = recordFieldText(measure.quantity, row, {})
  const unit = recordFieldText(measure.unitValue, row, {})
  if (!NUMBER.test(quantity) || !NUMBER.test(unit)) return null
  return String(Math.round(Number(quantity) * Number(unit) * 1e6) / 1e6)
}

/** The first column that names a line for a person: the label field, linked names, then text. */
export function lineLabelField(child: RecordType, rows: RecordMessage[], linkLabels: Record<string, string>): Field | null {
  const named = child.fields.find((field) => field.name === child.label_field)
  const ordered = [
    ...(named ? [named] : []),
    ...child.fields.filter((field) => field !== named && field.type === 'Link'),
    ...child.fields.filter((field) => field !== named && field.type === 'Text' && !/unit|uom/i.test(words(field))),
  ]
  return ordered.find((field) => rows.every((row) => {
    const text = recordFieldText(field, row, linkLabels)
    return text !== '' && !looksLikeId(text)
  })) ?? null
}

function asNumber(text: string): string {
  return Number(text).toLocaleString('en-US', { useGrouping: false, maximumFractionDigits: 6 })
}

export type ContextChartInput = {
  parent: RecordMessage
  parentType: RecordType
  child: RecordType
  rows: RecordMessage[]
  /** Labels of the records the child's Link fields point at. */
  linkLabels: Record<string, string>
  /** False when more lines exist than were loaded: the sum would be short, so no chart. */
  complete: boolean
}

export function buildContextChart(input: ContextChartInput): ContextChart | null {
  const { parent, parentType, child, rows, linkLabels } = input
  if (!input.complete || rows.length === 0) return null
  const measure = pickAddingMeasure(child.fields)
  if (!measure) return null
  const amounts = rows.map((row) => ({ row, amount: lineAmount(measure, row) }))
  if (amounts.some((entry) => entry.amount === null)) return null
  const lines = amounts as { row: RecordMessage; amount: string }[]
  const sum = lines.reduce((total, entry) => addDecimalStrings(total, entry.amount), '0')

  const parentField = parentTotalField(parentType)
  if (parentField) {
    const parentText = recordFieldText(parentField, parent, {})
    if (!NUMBER.test(parentText) || Math.abs(Number(parentText) - Number(sum)) >= 0.005) return null
  }

  const money = measure.kind === 'field' ? measure.field : measure.unitValue
  const glyph = money.type === 'Money' && money.currency ? currencyGlyph(money.currency) : ''
  const withGlyph = (text: string) => (glyph ? `${glyph}\u00a0${text}` : text)
  const valueText = (value: number) => withGlyph(formatNumber(asNumber(String(value))))
  const total = withGlyph(formatNumber(sum))
  const what = measure.kind === 'field' ? measure.field.label.toLowerCase() : `${measure.quantity.label.toLowerCase()} times ${measure.unitValue.label.toLowerCase()}`

  const dateField = pickDateField(child.fields)
  if (dateField) {
    const byDate = new Map<string, string>()
    for (const entry of lines) {
      const day = recordFieldText(dateField, entry.row, {})
      if (day) byDate.set(day, addDecimalStrings(byDate.get(day) ?? '0', entry.amount))
    }
    if (byDate.size >= 3) {
      let running = '0'
      const points = [...byDate.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([day, value]) => {
        running = addDecimalStrings(running, value)
        return { key: day, label: day.slice(5), value: Number(running), text: withGlyph(formatNumber(running)) }
      })
      const data: ChartData = { shape: 'series', points, cumulative: true }
      if (pickChart(data).kind !== 'area') return null
      const title = `${child.label} running total by ${dateField.label.toLowerCase()}`
      return { title, total, data, valueText, summary: `${title}, ${points.length} dates, total ${total}` }
    }
  }

  const labelField = lineLabelField(child, rows, linkLabels)
  const byName = new Map<string, number>()
  lines.forEach((entry, index) => {
    const name = (labelField ? recordFieldText(labelField, entry.row, linkLabels) : '') || `${child.label} ${index + 1}`
    byName.set(name, (byName.get(name) ?? 0) + Number(entry.amount))
  })
  const items = [...byName.entries()].map(([label, value]) => ({ key: label, label, value }))
  const data: ChartData = { shape: 'categories', items, additive: true, centerText: total }
  const kind = pickChart(data).kind
  if (kind !== 'donut' && kind !== 'bars') return null
  const title = `${child.label} by ${what}`
  return { title, total, data, valueText, summary: `${title}, total ${total}` }
}
