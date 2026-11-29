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

/**
 * The label a Record Type sits under in navigation: its own, else (for child
 * lines) the label of the Record Type that owns it, else none. Labels are the
 * only grouping; nothing else sorts the sidebar.
 */
export function effectiveLabel(type: RecordType, byName: Map<string, RecordType>): string {
  const own = (type.group_label ?? '').trim()
  if (own) return own
  if (type.kind === 'child') {
    const parent = byName.get(type.parent_record_type ?? '')
    if (parent) return (parent.group_label ?? '').trim()
  }
  return ''
}

/** Record Types split by their effective label (groups sorted by label) and the unlabelled rest. */
export function groupTypesByLabel(types: RecordType[]): { groups: { label: string; types: RecordType[] }[]; rest: RecordType[] } {
  const byName = new Map(types.map((type) => [type.name, type]))
  const labelled = types.map((type) => ({ type, group_label: effectiveLabel(type, byName) }))
  const { groups, rest } = groupByLabel(labelled)
  return { groups: groups.map((group) => ({ label: group.label, types: group.items.map((item) => item.type) })), rest: rest.map((item) => item.type) }
}
