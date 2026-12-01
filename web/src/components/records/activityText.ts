// Plain words for the Activity list in the context column. A line never prints
// a long value: each side of a change is clipped to about 40 characters with
// whitespace collapsed, a long text reads "edited Notes", edits of the same
// field by the same person within a minute become one line, and the list shows
// five lines. The whole change stays one click away as the full diff.
export const ACTIVITY_LIMIT = 5
export const CLIP_AT = 40
export const MERGE_WINDOW_MS = 60_000
export type ActivityChange = { field: string; oldValue?: string; newValue?: string; masked: boolean }
export type ActivityInput = { action: string; actor: string; at: string; changes: ActivityChange[]; changedFields: string[] }
export type ActivityKind = 'created' | 'changed' | 'submitted' | 'cancelled' | 'deleted' | 'other'
export type ActivityLine = {
  kind: ActivityKind
  actor: string
  text: string
  /** The newest time the line covers. */
  at: string
  /** The whole change, one entry per field, for the expanded view. */
  full: string[]
  /** True when the sentence leaves out a value, so the expanded view adds something. */
  clipped: boolean
}
export type ActivityWords = {
  labelOf: (field: string) => string
  /** Shows a stored value for a field, such as a status number as its word. */
  valueOf: (field: string, value: string) => string
  verbs: Record<string, string>
}
/** Whitespace collapsed to single spaces. */
export function collapse(text: string): string {
  return text.replace(/\s+/g, ' ').trim()
}
/** The text on one line, cut with an ellipsis past `max` characters. */
export function clip(text: string, max = CLIP_AT): string {
  const flat = collapse(text)
  return flat.length > max ? `${flat.slice(0, max - 1).trimEnd()}…` : flat
}
const short = (value: string) => (collapse(value) === '' ? 'empty' : clip(value))
function fullLine(change: ActivityChange, words: ActivityWords): string {
  const name = words.labelOf(change.field)
  if (change.masked) return `${name}: hidden at your permission level`
  if (change.oldValue === undefined && change.newValue === undefined) return name
  const side = (value: string | undefined) => (value === undefined || value === '' ? 'empty' : words.valueOf(change.field, value))
  return `${name}: ${side(change.oldValue)} → ${side(change.newValue)}`
}
function sentence(event: ActivityInput, words: ActivityWords): { text: string; clipped: boolean } {
  const fields = event.changedFields.map((key) => words.labelOf(key))
  const only = event.changes.length === 1 ? event.changes[0]! : null
  if (only && !only.masked && only.oldValue !== undefined) {
    const before = words.valueOf(only.field, only.oldValue)
    const after = words.valueOf(only.field, only.newValue ?? '')
    const name = words.labelOf(only.field)
    if (collapse(before).length > CLIP_AT || collapse(after).length > CLIP_AT) return { text: `edited ${name}`, clipped: true }
    return { text: `changed ${name} from ${short(before)} to ${short(after)}`, clipped: false }
  }
  if (fields.length > 1) return { text: `changed ${fields.length} fields`, clipped: false }
  if (fields.length === 1) return { text: `changed ${fields[0]}`, clipped: false }
  return { text: 'changed this record', clipped: false }
}
const sameFields = (a: ActivityInput, b: ActivityInput) => {
  const left = [...a.changedFields].sort().join('|')
  return left !== '' && left === [...b.changedFields].sort().join('|')
}
/**
 * Lines for events listed newest first. Adjacent edits of the same fields by
 * the same person within 60 seconds merge, keeping the oldest "from" and the
 * newest "to".
 */
export function tidyActivity(events: ActivityInput[], words: ActivityWords): ActivityLine[] {
  const merged: ActivityInput[] = []
  for (const event of events) {
    const last = merged[merged.length - 1]
    if (last && event.action === 'updated' && last.action === 'updated' && event.actor === last.actor && sameFields(event, last)
      && Math.abs(Date.parse(last.at) - Date.parse(event.at)) <= MERGE_WINDOW_MS) {
      // `event` is the older one: its "from" starts the merged change.
      const older = new Map(event.changes.map((change) => [change.field, change]))
      merged[merged.length - 1] = { ...last, changes: last.changes.map((change) => (older.has(change.field) && !change.masked ? { ...change, oldValue: older.get(change.field)!.oldValue } : change)) }
      continue
    }
    merged.push(event)
  }
  return merged.map((event) => {
    const full = event.changes.map((change) => fullLine(change, words))
    if (event.action === 'updated') {
      const { text, clipped } = sentence(event, words)
      return { kind: 'changed', actor: event.actor, text, at: event.at, full, clipped }
    }
    const kind: ActivityKind = event.action === 'created' || event.action === 'deleted' || event.action === 'submitted' || event.action === 'cancelled' ? event.action : 'other'
    return { kind, actor: event.actor, text: words.verbs[event.action] ?? event.action, at: event.at, full, clipped: false }
  })
}
