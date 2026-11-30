// What a record hub shows, worked out from Record Type attributes and never
// from names: the types reached from the hub's record (the secondary sidebar),
// the one-hop tabs of a record that is not the scope type, the links a new
// related record can start from, the summary strip and the sentence after a
// write. Pure, so the suite pins every choice.
import { groupTypesByLabel, needsSubCaptions, orderBySub, subGroupOf } from '@/components/record-types/groupLabels'
import { paymentPlan, rawValue, remainingText, type PaymentPlan } from '@/components/records/paymentFacts'
import { addDecimalStrings } from '@/decimals'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import { currencyGlyph, formatNumber } from '@/numberFormat'
import type { Field, RecordType } from '@/types'

export type HubItem = { key: string; typeName: string; label: string; sub: string; count: string | null; type: RecordType }
export type HubSection = { key: string; label: string; items: HubItem[]; captions: boolean }

function countText(type: RecordType): string | null {
  if (type.count_hidden || !type.record_count) return null
  return type.record_count > 999 ? '999+' : String(type.record_count)
}

function hubItem(type: RecordType): HubItem {
  return { key: `hub:${type.name}`, typeName: type.name, label: type.label, sub: subGroupOf(type), count: countText(type), type }
}

/** The types a scope Record reaches (the server marks them `scoped`), grouped by label and sub-group exactly as the primary sidebar groups them. */
export function relatedTypes(types: RecordType[]): HubSection[] {
  const scoped = types.filter((type) => type.scope_reach === 'scoped')
  const { groups, rest } = groupTypesByLabel(scoped)
  const section = (key: string, label: string, members: RecordType[]): HubSection => ({
    key,
    label,
    items: orderBySub(members.map(hubItem)),
    captions: needsSubCaptions(members.map(subGroupOf)),
  })
  const out = groups.map((group) => section(`label:${group.label.toLowerCase()}`, group.label, group.types))
  if (rest.length > 0) out.push(section('records', groups.length > 0 ? 'Other' : 'Records', rest))
  return out
}

/** The types the secondary sidebar lists, so the primary one can leave them out. */
export function hubTypeNames(types: RecordType[]): Set<string> {
  return new Set(types.filter((type) => type.scope_reach === 'scoped').map((type) => type.name))
}

/** Whether a type has a Link field that points at the given type, or is a child line of it. */
export function linksTo(type: RecordType, targetKey: string): boolean {
  if (type.name === targetKey) return false
  if (type.kind === 'child' && type.parent_record_type === targetKey) return true
  return type.fields.some((field) => field.type === 'Link' && field.target_record_type === targetKey)
}

/** Record Types that other types link to: the only sensible scope types. */
export function linkedTargets(types: RecordType[]): RecordType[] {
  return types.filter((target) => types.some((type) => linksTo(type, target.name)))
}

/** The types Settings offers as the scope: saved, not a child line, linked to by another type. The current choice always stays. */
export function scopeCandidates(types: RecordType[], current: string): RecordType[] {
  const linked = new Set(linkedTargets(types.filter((type) => type.revision > 0)).map((type) => type.name))
  return types.filter((type) => type.revision > 0 && type.kind !== 'child' && (linked.has(type.name) || type.name === current))
}

export type HubTab = { typeName: string; label: string; type: RecordType; linkFields: Field[] }

/** One hop back: the types that link to this one, each with the fields that do. A child line counts through its parent. */
export function tabTypes(types: RecordType[], typeKey: string): HubTab[] {
  const out: HubTab[] = []
  for (const type of types) {
    if (!linksTo(type, typeKey)) continue
    const linkFields = type.fields.filter((field) => field.type === 'Link' && field.target_record_type === typeKey)
    out.push({ typeName: type.name, label: type.label, type, linkFields })
  }
  return out
}

/** The Link fields a new record of this type can take the hub's record in. */
export function creatableLinks(type: RecordType, hubTypeKey: string): Field[] {
  return type.fields.filter((field) => field.type === 'Link' && field.target_record_type === hubTypeKey && !field.read_only)
}

/** The list filter that keeps one Link field equal to the hub's record. The id is a UUID; anything else is refused. */
export function linkFilter(field: string, id: string): string {
  return /^[A-Za-z0-9-]+$/.test(id) && /^[a-z][a-z0-9_]*$/.test(field) ? `doc.${field} == "${id}"` : ''
}

export type StripFigure = { key: string; label: string; text: string; tone?: 'default' | 'warning' }

function moneyOf(field: Field, value: string): string {
  const text = formatNumber(value)
  if (field.type !== 'Money' || !field.currency) return text
  const glyph = currencyGlyph(field.currency)
  return glyph.length > 1 ? `${glyph} ${text}` : `${glyph}${text}`
}

/** Sums the points of an AggregateRecords series exactly. */
export function sumPoints(points: { value: string }[]): string {
  return points.reduce((sum, point) => addDecimalStrings(sum, point.value || '0'), '0')
}

/** Billed, paid, remaining and (when the page was complete) overdue, labelled from the fields. */
export function summaryStrip(plan: PaymentPlan, totals: { total: string; paid: string }, overdue: number | null): StripFigure[] {
  const out: StripFigure[] = [
    { key: 'total', label: plan.total.label, text: moneyOf(plan.total, totals.total) },
    { key: 'paid', label: plan.paid.label, text: moneyOf(plan.paid, totals.paid) },
    { key: 'remaining', label: 'Remaining', text: moneyOf(plan.total, remainingText(totals.total, totals.paid)) },
  ]
  if (overdue !== null) out.push({ key: 'overdue', label: 'Overdue', text: String(overdue), tone: overdue > 0 ? 'warning' : 'default' })
  return out
}

/** The same figures for one record of the type that carries the plan. */
export function recordStrip(plan: PaymentPlan, record: RecordMessage): StripFigure[] {
  return summaryStrip(plan, { total: rawValue(record, plan.total), paid: rawValue(record, plan.paid) }, null)
}

/** How many rows are late and unpaid, read from the live days and status fields. */
export function countOverdue(plan: PaymentPlan, records: RecordMessage[]): number {
  return records.filter((record) => {
    const days = rawValue(record, plan.days)
    return /^-\d+$/.test(days) && rawValue(record, plan.status) !== 'paid'
  }).length
}

/** The first type in the list that carries a payment plan. */
export function planType(types: RecordType[]): { type: RecordType; plan: PaymentPlan } | null {
  for (const type of types) {
    const plan = paymentPlan(type)
    if (plan) return { type, plan }
  }
  return null
}

/** "Paid 5 000. 5 000 remaining." from the rollup's label and the amounts before and after. Empty when nothing was added. */
export function effectSentence(plan: PaymentPlan, before: { paid: string }, after: { total: string; paid: string }): string {
  const delta = addDecimalStrings(after.paid || '0', `-${(before.paid || '0').replace(/^-/, '')}`)
  if (!/^\d+(\.\d+)?$/.test(delta) || Number(delta) === 0) return ''
  const left = remainingText(after.total, after.paid)
  return `${plan.paid.label} ${moneyOf(plan.paid, delta)}.${left === '' ? '' : ` ${moneyOf(plan.total, left)} remaining.`}`
}
