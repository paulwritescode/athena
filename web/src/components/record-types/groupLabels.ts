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
export type SubGroup = 'Records' | 'Documents' | 'Lines' | 'Reports'
const SUB_ORDER: SubGroup[] = ['Records', 'Documents', 'Lines', 'Reports']
/** The kind of thing a Record Type is, for the captions inside a label group. */
export function subGroupOf(type: Pick<RecordType, 'kind'>): SubGroup {
  return type.kind === 'document' ? 'Documents' : type.kind === 'child' ? 'Lines' : 'Records'
}
/** Stable sort of sidebar items into Records, Documents, Lines, Reports runs. */
export function orderBySub<T extends { sub: string }>(items: T[]): T[] {
  const rank = (item: T) => SUB_ORDER.indexOf(item.sub as SubGroup)
  return items.map((item, i) => ({ item, i })).sort((a, b) => rank(a.item) - rank(b.item) || a.i - b.i).map(({ item }) => item)
}
/** Whether a group holds two or more kinds, so captions are worth showing. */
export function needsSubCaptions(subs: string[]): boolean {
  return new Set(subs).size > 1
}
// Managing labels (the Labels page). A label is only the group_label text on
// Record Types, so every change is a list of Record Types to save with the
// new text. The plans are pure; the page saves them one by one.
export const MAX_LABEL_LENGTH = 40
/** Mirrors validateGroupLabel in internal/server/naming.go: 40 characters at most, no control characters. Returns the trimmed name, or a reason. */
export function validateLabel(name: string): { ok: true; value: string } | { ok: false; error: string } {
  const value = name.trim()
  if (value === '') return { ok: false, error: 'Give the label a name.' }
  if ([...value].length > MAX_LABEL_LENGTH) return { ok: false, error: `A label is at most ${MAX_LABEL_LENGTH} characters.` }
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f-\u009f]/.test(value)) return { ok: false, error: 'A label is plain text without control characters.' }
  return { ok: true, value }
}
export type LabelRow = { label: string; types: RecordType[] }
/** Every label in use with the Record Types that carry it, sorted by label. Child lines count only when they carry the label themselves. */
export function labelCounts(types: RecordType[]): LabelRow[] {
  return groupByLabel(types).groups.map((group) => ({ label: group.label, types: group.items }))
}
export type LabelPlan = { ok: true; save: RecordType[] } | { ok: false; error: string }
const same = (a: string | undefined, b: string) => (a ?? '').trim().toLowerCase() === b.trim().toLowerCase()
const withLabel = (type: RecordType, label: string): RecordType => ({ ...type, group_label: label })
function exists(types: RecordType[], label: string): boolean {
  return types.some((type) => same(type.group_label, label))
}
/** New label on the picked Record Types. Needs at least one, and a name no label uses yet (ignoring case). */
export function planCreate(types: RecordType[], name: string, typeKeys: string[]): LabelPlan {
  const checked = validateLabel(name)
  if (!checked.ok) return checked
  if (exists(types, checked.value)) return { ok: false, error: `A label called ${checked.value} already exists.` }
  const save = types.filter((type) => typeKeys.includes(type.name)).map((type) => withLabel(type, checked.value))
  if (save.length === 0) return { ok: false, error: 'Pick at least one Record Type for the label.' }
  return { ok: true, save }
}
/** Renames a label on every Record Type that carries it. Changing only the capitals is fine; taking another label's name is not. */
export function planRename(types: RecordType[], from: string, to: string): LabelPlan {
  const checked = validateLabel(to)
  if (!checked.ok) return checked
  if (!same(from, checked.value) && exists(types, checked.value)) return { ok: false, error: `A label called ${checked.value} already exists.` }
  const save = types.filter((type) => same(type.group_label, from) && (type.group_label ?? '').trim() !== checked.value).map((type) => withLabel(type, checked.value))
  if (save.length === 0) return { ok: false, error: 'Nothing to change.' }
  return { ok: true, save }
}
/** Clears the label from every Record Type that carries it. The types stay. */
export function planDelete(types: RecordType[], label: string): LabelPlan {
  const save = types.filter((type) => same(type.group_label, label)).map((type) => withLabel(type, ''))
  return save.length === 0 ? { ok: false, error: 'No Record Type carries this label.' } : { ok: true, save }
}
/** Makes exactly the given Record Types carry the label: adds it where missing, clears it where it was and is no longer picked. Only changed types return. */
export function planAssign(types: RecordType[], label: string, keys: string[]): LabelPlan {
  const checked = validateLabel(label)
  if (!checked.ok) return checked
  const save: RecordType[] = []
  for (const type of types) {
    const has = same(type.group_label, checked.value)
    const wants = keys.includes(type.name)
    if (wants && (!has || (type.group_label ?? '').trim() !== checked.value)) save.push(withLabel(type, checked.value))
    else if (!wants && has) save.push(withLabel(type, ''))
  }
  return save.length === 0 ? { ok: false, error: 'Nothing to change.' } : { ok: true, save }
}
