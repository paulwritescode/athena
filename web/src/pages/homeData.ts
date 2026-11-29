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
