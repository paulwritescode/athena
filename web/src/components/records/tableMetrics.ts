// Quick metrics above a Records table: how many records there are and how many
// fall in each saved list ("Guests with no diet concerns 50"). A Record Type
// with no saved lists falls back to its first choice field, one metric per
// choice. Pure, so the suite pins the choice rules.
import type { ConditionTree } from '@/conditions'
import type { Field } from '@/types'

export type MetricSource = { key: string; label: string; tree: ConditionTree | null; listId: string }

const MAX_CHOICES = 6

/** One metric per choice of the first stored Enum field with two to six choices. A live field is worked out on read and cannot be counted by a filter. */
export function enumMetricSources(fields: Field[]): MetricSource[] {
  const field = fields.find((item) => item.type === 'Enum' && !item.live && (item.values?.length ?? 0) >= 2 && (item.values?.length ?? 0) <= MAX_CHOICES)
  if (!field) return []
  return (field.values ?? []).map((choice) => ({
    key: `enum:${field.name}:${choice.value}`,
    label: choice.label,
    listId: '',
    tree: { root: { all: true, conditions: [{ field: `doc.${field.name}`, op: 'is', values: [choice.value] }] } },
  }))
}

/** "1,204" for big counts, "—" while a count is still loading. */
export function metricCount(count: number | null): string {
  return count === null ? '—' : count.toLocaleString('en-US')
}
