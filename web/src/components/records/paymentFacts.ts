// What a Record shows about money collected against it (ADR-0037), chosen by
// field attributes and never by names: a rollup field is the amount paid so
// far, its cap field is the total, a live Number is the days to the due date
// and a live Enum is the status. A Record Type without a rollup shows nothing.
import { addDecimalStrings } from '@/decimals'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import type { Field, RecordType } from '@/types'
export type PaymentPlan = {
  paid: Field
  total: Field
  days: Field | null
  status: Field | null
  sourceType: string
  linkField: string
  measureField: string
}
export function paymentPlan(type: RecordType): PaymentPlan | null {
  const paid = type.fields.find((field) => field.rollup?.cap_field && type.fields.some((item) => item.name === field.rollup?.cap_field))
  const rollup = paid?.rollup
  if (!paid || !rollup) return null
  const total = type.fields.find((field) => field.name === rollup.cap_field)
  if (!total) return null
  return {
    paid,
    total,
    days: type.fields.find((field) => field.live && field.type === 'Number') ?? null,
    status: type.fields.find((field) => field.live && field.type === 'Enum') ?? null,
    sourceType: rollup.source_record_type,
    linkField: rollup.link_field,
    measureField: rollup.measure_field,
  }
}
/** The stored text of one field, '' when empty. */
export function rawValue(record: RecordMessage, field: Field | null): string {
  const kind = field ? record.values[field.name]?.kind : undefined
  return kind?.case === 'stringValue' ? kind.value : ''
}
const plain = /^-?\d+(\.\d+)?$/
/** Total minus paid as an exact decimal string, never below zero; '' when either is missing. */
export function remainingText(total: string, paid: string): string {
  if (!plain.test(total)) return ''
  const left = addDecimalStrings(total, `-${plain.test(paid) ? paid.replace(/^-/, '') : '0'}`)
  return left.startsWith('-') ? '0' : left
}
/** The share paid, 0 to 100, for the bar. Display only. */
export function paidPercent(total: string, paid: string): number {
  const t = Number(total)
  const p = Number(paid)
  if (!plain.test(total) || !Number.isFinite(t) || t <= 0 || !Number.isFinite(p) || p <= 0) return 0
  return Math.min(100, Math.round((p / t) * 100))
}
/** "Due in 5 days", "Due today", "3 days overdue". Empty when there is no due date or nothing is owed. */
export function dueText(days: string, status: string): string {
  if (status === 'paid' || !/^-?\d+$/.test(days)) return ''
  const n = Number(days)
  if (n === 0) return 'Due today'
  if (n > 0) return `Due in ${n} ${n === 1 ? 'day' : 'days'}`
  const late = -n
  return `${late} ${late === 1 ? 'day' : 'days'} overdue`
}
