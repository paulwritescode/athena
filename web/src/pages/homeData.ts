// What the Home page picks to show, from the Record Types the person can read.
// Pure, so the suite pins the choices: which lists lead, which choice fields
// get a donut, and the greeting by the hour.
import type { Field, RecordType } from '@/types'

/** Record Types with records the person may count, biggest first. */
export function rankedByRecords(types: RecordType[], limit: number): RecordType[] {
  return types
    .filter((type) => !type.count_hidden && (type.record_count ?? 0) > 0)
    .sort((a, b) => (b.record_count ?? 0) - (a.record_count ?? 0) || a.label.localeCompare(b.label))
    .slice(0, limit)
}

export type ChoiceChart = { type: RecordType; field: Field }

/**
 * Up to `limit` choice fields worth a donut: two to six choices, on the Record
 * Types that hold the most records, one field per type.
 */
export function choiceCharts(types: RecordType[], limit: number): ChoiceChart[] {
  const out: ChoiceChart[] = []
  for (const type of rankedByRecords(types, types.length)) {
    const field = type.fields.find((item) => item.type === 'Enum' && (item.values?.length ?? 0) >= 2 && (item.values?.length ?? 0) <= 6)
    if (field) out.push({ type, field })
    if (out.length >= limit) break
  }
  return out
}

/** Records the person can see in total: counts of every readable Record Type. */
export function totalRecords(types: RecordType[]): number {
  return types.filter((type) => !type.count_hidden).reduce((sum, type) => sum + (type.record_count ?? 0), 0)
}

export function greeting(now: Date): string {
  const hour = now.getHours()
  return hour < 12 ? 'Good morning' : hour < 18 ? 'Good afternoon' : 'Good evening'
}

/**
 * What a tile can say under its count. `top-choice` needs the count of each
 * choice (the largest wins), `positive` counts rows where a Number is above
 * zero, `checked` counts rows where a Checkbox is true.
 */
export type StatFactPlan =
  | { kind: 'top-choice'; field: Field }
  | { kind: 'positive'; field: Field; filter: string }
  | { kind: 'checked'; field: Field; filter: string }
/** Up to two facts for a Record Type, in the order: choice, number, checkbox. */
export function statFacts(type: RecordType): StatFactPlan[] {
  const plans: StatFactPlan[] = []
  const choice = type.fields.find((field) => field.type === 'Enum' && (field.values?.length ?? 0) >= 2 && (field.values?.length ?? 0) <= 6)
  if (choice) plans.push({ kind: 'top-choice', field: choice })
  const number = type.fields.find((field) => field.type === 'Number')
  if (number) plans.push({ kind: 'positive', field: number, filter: `doc.${number.name} > dec("0")` })
  const checkbox = type.fields.find((field) => field.type === 'Checkbox')
  if (checkbox) plans.push({ kind: 'checked', field: checkbox, filter: `doc.${checkbox.name} == true` })
  return plans.slice(0, 2)
}
/** The small line for a fact: "72 yes", "12 with plus one", "40 Confirmed". Null when there is nothing to say. */
export function statFactText(plan: StatFactPlan, count: number, choiceLabel = ''): string | null {
  if (!Number.isFinite(count) || count <= 0) return null
  const n = count.toLocaleString('en-US')
  if (plan.kind === 'top-choice') return choiceLabel === '' ? null : `${n} ${choiceLabel.toLowerCase()}`
  const label = plan.field.label.toLowerCase()
  return plan.kind === 'checked' ? `${n} ${label}` : `${n} with ${label}`
}

/** Saved lists marked to show on Home, for Record Types the person can read, at most `limit`. */
export function homeLists<T extends { showOnHome: boolean; recordTypeKey: string }>(lists: T[], types: RecordType[], limit: number): T[] {
  return lists.filter((list) => list.showOnHome && types.some((type) => type.name === list.recordTypeKey)).slice(0, limit)
}
/**
 * Packs fact phrases into groups that each fit one line, in order, joined by
 * ", ". `fits` says whether a joined line fits. A phrase never splits: one that
 * does not fit alone still becomes its own group (the line truncates it).
 */
export function groupFacts(phrases: string[], fits: (line: string) => boolean): string[][] {
  const groups: string[][] = []
  for (const phrase of phrases) {
    const last = groups[groups.length - 1]
    if (last && fits([...last, phrase].join(', '))) last.push(phrase)
    else groups.push([phrase])
  }
  return groups
}
