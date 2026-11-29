// Sidebar labels: the free-text group a Record Type carries. Sorting and
// grouping live here so the suite pins them.
import type { RecordType } from '@/types'

/** The labels already in use, sorted, one spelling each (first one seen wins). */
export function existingLabels(types: RecordType[]): string[] {
  const seen = new Map<string, string>()
  for (const type of types) {
    const label = (type.group_label ?? '').trim()
    if (label && !seen.has(label.toLowerCase())) seen.set(label.toLowerCase(), label)
  }
  return [...seen.values()].sort((a, b) => a.localeCompare(b))
}

export type LabelGroup<T extends { group_label?: string }> = { label: string; items: T[] }

/** Splits items into labelled groups (sorted by label) and the unlabelled rest. */
export function groupByLabel<T extends { group_label?: string }>(items: T[]): { groups: LabelGroup<T>[]; rest: T[] } {
  const groups = new Map<string, LabelGroup<T>>()
  const rest: T[] = []
  for (const item of items) {
    const label = (item.group_label ?? '').trim()
    if (!label) { rest.push(item); continue }
    const key = label.toLowerCase()
    const group = groups.get(key)
    if (group) group.items.push(item)
    else groups.set(key, { label, items: [item] })
  }
  return { groups: [...groups.values()].sort((a, b) => a.label.localeCompare(b.label)), rest }
}
