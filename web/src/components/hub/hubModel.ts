// What a record hub shows, worked out from Record Type attributes and never
// from names: the types reached from the hub's record (the secondary sidebar),
// the one-hop tabs of a record that is not the scope type, the links a new
// related record can start from, the summary strip and the sentence after a
// write. Pure, so the suite pins every choice.
import { groupTypesByLabel, needsSubCaptions, orderBySub, subGroupOf } from '@/components/record-types/groupLabels'
import { dueText, paymentPlan, rawValue, remainingText, type PaymentPlan } from '@/components/records/paymentFacts'
import { addDecimalStrings } from '@/decimals'
import type { SavedList } from '@/gen/athena/v1/lists_pb'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import { currencyGlyph, formatNumber } from '@/numberFormat'
import type { Field, RecordType } from '@/types'

export type HubItem = { key: string; typeName: string; label: string; sub: string; count: string | null; type: RecordType; list: SavedList | null }
export type HubSection = { key: string; label: string; items: HubItem[]; captions: boolean }

function countText(type: RecordType): string | null {
  if (type.count_hidden || !type.record_count) return null
  return type.record_count > 999 ? '999+' : String(type.record_count)
}

function hubItem(type: RecordType): HubItem {
  return { key: `hub:${type.name}`, typeName: type.name, label: type.label, sub: subGroupOf(type), count: countText(type), type, list: null }
}

/** The types a scope Record reaches (the server marks them `scoped`), grouped by label and sub-group exactly as the primary sidebar groups them. Saved lists of those types sit under them, as in the primary sidebar. */
export function relatedTypes(types: RecordType[], lists: SavedList[] = []): HubSection[] {
  const scoped = types.filter((type) => type.scope_reach === 'scoped')
  const { groups, rest } = groupTypesByLabel(scoped)
  const listItems = (members: RecordType[]): HubItem[] => {
    const byName = new Map(members.map((type) => [type.name, type]))
    return lists
      .filter((list) => byName.has(list.recordTypeKey))
      .map((list): HubItem => ({ key: `hub:list:${list.id}`, typeName: list.recordTypeKey, label: list.name, sub: 'Reports', count: null, type: byName.get(list.recordTypeKey)!, list }))
  }
  const section = (key: string, label: string, members: RecordType[]): HubSection => {
    const saved = listItems(members)
    return {
      key,
      label,
      items: orderBySub([...members.map(hubItem), ...saved]),
      captions: needsSubCaptions([...members.map(subGroupOf), ...saved.map((item) => item.sub)]),
    }
  }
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
export type NewPlan =
  // Links straight to the hub's record: pre-filled, with a chooser when there are several.
  | { how: 'direct'; fields: Field[] }
  // Reaches the hub's record only through another scoped type: the link picker already lists that record's own, so New opens with nothing filled.
  | { how: 'path'; fields: Field[] }
  | { how: 'none'; reason: string }
/** How New starts from a hub: a direct link, a link to a type that itself reaches the record, or neither (a child line is added on its parent). */
export function newPlan(type: RecordType, hubTypeKey: string, types: RecordType[], hubLabel: string): NewPlan {
  const direct = creatableLinks(type, hubTypeKey)
  if (direct.length > 0) return { how: 'direct', fields: direct }
  if (type.kind === 'child') return { how: 'none', reason: 'Add these from the record they belong to' }
  const reaching = new Set(types.filter((item) => item.scope_reach === 'scoped').map((item) => item.name))
  const path = type.fields.filter((field) => field.type === 'Link' && !field.read_only && reaching.has(field.target_record_type ?? ''))
  return path.length > 0 ? { how: 'path', fields: path } : { how: 'none', reason: `No link to ${hubLabel.toLowerCase()}` }
}
/** The remembered link field if it is still offered, else the first. */
export function chosenLink(fields: Field[], remembered: string): Field | null {
  return fields.find((field) => field.name === remembered) ?? fields[0] ?? null
}
export function hubLinkStorageKey(origin: string, user: string, typeName: string): string {
  return `athena-hub-link:${origin}:${user}:${typeName}`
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

/** What is left takes the label of the field that works it out (a formula that reads both the total and the paid field), else it is named from those two. */
export function remainingLabel(plan: PaymentPlan, fields: Field[] = []): string {
  const reads = (formula: string, name: string) => new RegExp(`\\bdoc\\.${name}\\b`).test(formula)
  const left = fields.find((field) => !field.live && field.formula && reads(field.formula, plan.total.name) && reads(field.formula, plan.paid.name))
  return left?.label ?? `${plan.total.label} less ${plan.paid.label.toLowerCase()}`
}
/** The late count takes the label of the status choice for late rows, else the label of the days field it is counted from. */
export function lateLabel(plan: PaymentPlan): string {
  return plan.status?.values?.find((choice) => choice.value === 'overdue')?.label ?? (plan.days ?? plan.total).label
}
/** Billed, paid, remaining and (when the page was complete) overdue, labelled from the fields. */
export function summaryStrip(plan: PaymentPlan, totals: { total: string; paid: string }, overdue: number | null, fields: Field[] = []): StripFigure[] {
  const out: StripFigure[] = [
    { key: 'total', label: plan.total.label, text: moneyOf(plan.total, totals.total) },
    { key: 'paid', label: plan.paid.label, text: moneyOf(plan.paid, totals.paid) },
    { key: 'remaining', label: remainingLabel(plan, fields), text: moneyOf(plan.total, remainingText(totals.total, totals.paid)) },
  ]
  if (overdue !== null) out.push({ key: 'overdue', label: lateLabel(plan), text: String(overdue), tone: overdue > 0 ? 'warning' : 'default' })
  return out
}

/** The same figures for one record of the type that carries the plan. */
export function recordStrip(plan: PaymentPlan, record: RecordMessage, fields: Field[] = []): StripFigure[] {
  return summaryStrip(plan, { total: rawValue(record, plan.total), paid: rawValue(record, plan.paid) }, null, fields)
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
export function effectSentence(plan: PaymentPlan, before: { paid: string }, after: { total: string; paid: string }, fields: Field[] = []): string {
  const delta = addDecimalStrings(after.paid || '0', `-${(before.paid || '0').replace(/^-/, '')}`)
  if (!/^\d+(\.\d+)?$/.test(delta) || Number(delta) === 0) return ''
  const left = remainingText(after.total, after.paid)
  return `${plan.paid.label} ${moneyOf(plan.paid, delta)}.${left === '' ? '' : ` ${remainingLabel(plan, fields)} ${moneyOf(plan.total, left)}.`}`
}
export type DueRow = { id: string; text: string; left: string; late: boolean; days: number }
/** The unpaid rows nearest to or past their due date, latest-late first, with what is left on each. */
export function dueRows(plan: PaymentPlan, records: RecordMessage[], limit = 5): DueRow[] {
  const rows: DueRow[] = []
  for (const record of records) {
    const days = rawValue(record, plan.days)
    const text = dueText(days, rawValue(record, plan.status))
    if (text === '') continue
    const left = remainingText(rawValue(record, plan.total), rawValue(record, plan.paid))
    if (left === '' || Number(left) === 0) continue
    rows.push({ id: record.id, text, left: moneyOf(plan.total, left), late: Number(days) < 0, days: Number(days) })
  }
  return rows.sort((a, b) => a.days - b.days).slice(0, limit)
}
export type ActivityLine = { key: string; typeLabel: string; id: string; typeName: string; actor: string; at: string }
/** The newest writes across the given rows, newest first. */
export function recentLines(groups: { type: RecordType; records: RecordMessage[] }[], limit = 6): ActivityLine[] {
  return groups
    .flatMap(({ type, records }) => records.map((record) => ({ key: `${type.name}:${record.id}`, typeLabel: type.label, id: record.id, typeName: type.name, actor: record.modifiedBy || record.createdBy, at: record.updatedAt || record.createdAt })))
    .sort((a, b) => (a.at < b.at ? 1 : a.at > b.at ? -1 : 0))
    .slice(0, limit)
}
