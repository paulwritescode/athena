// A record open for editing is never overwritten by someone else's save. When
// the notice for it arrives, the page compares the form with the record it was
// opened from: untouched means the new version simply replaces it, edited means
// the user chooses to reload or keep their own text.
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import type { Field } from '@/types'
export type RemoteVerdict = 'ignore' | 'replace' | 'ask'
/** True when any field in the form differs from the record it was opened from. */
export function formDiffers(fields: Field[], record: RecordMessage, texts: Record<string, string>, checks: Record<string, boolean>): boolean {
  return fields.some((field) => {
    const kind = record.values[field.name]?.kind
    if (field.type === 'Checkbox') return (checks[field.name] ?? false) !== (kind?.case === 'boolValue' ? kind.value : false)
    if (field.type === 'Image') return false
    const stored = kind?.case === 'stringValue' ? kind.value : ''
    return (texts[field.name] ?? '').trim() !== stored.trim()
  })
}
/**
 * What to do when `incoming` arrives for the record open as `current`.
 * A save of our own (busy) or an older revision is ignored.
 */
export function remoteVerdict(opts: { current: RecordMessage; incomingRevision: bigint; busy: boolean; dirty: boolean }): RemoteVerdict {
  if (opts.busy || opts.incomingRevision <= opts.current.revision) return 'ignore'
  return opts.dirty ? 'ask' : 'replace'
}
