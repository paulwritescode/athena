// Pure helpers for Record actions (ADR-0037): which fields the form asks for,
// what they start with, and which actions the caller may run. The server
// evaluates every expression on run; here only three simple shapes prefill the
// form (a field of this Record, a quoted text, today()), and anything else
// stays empty so the server fills it in.
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import type { Field, RecordAction, RecordType } from '@/types'
export type ActionFormField = { field: Field; label: string; initial: string }
function isoToday(now: Date): string {
  const month = String(now.getMonth() + 1).padStart(2, '0')
  const day = String(now.getDate()).padStart(2, '0')
  return `${now.getFullYear()}-${month}-${day}`
}
/** The starting text for one action field, or '' when the server should fill it. */
export function actionInitialValue(expression: string | undefined, record: RecordMessage, now: Date = new Date()): string {
  const text = (expression ?? '').trim()
  if (text === '') return ''
  if (text === 'today()') return isoToday(now)
  const quoted = /^"([^"\\]*)"$/.exec(text)
  if (quoted) return quoted[1]!
  const own = /^doc\.([a-z][a-z0-9_]*)$/.exec(text)
  if (own) {
    const kind = record.values[own[1]!]?.kind
    return kind?.case === 'stringValue' ? kind.value : ''
  }
  return ''
}
const askable = new Set(['Text', 'Long text', 'Number', 'Currency', 'Money', 'Quantity', 'Date', 'Enum'])
/** The fields the dialog shows: the action's own, not fixed, that exist on the created Record Type and can be typed. */
export function actionFormFields(action: RecordAction, target: RecordType | undefined, record: RecordMessage, now: Date = new Date()): ActionFormField[] {
  if (!target) return []
  const out: ActionFormField[] = []
  for (const item of action.fields) {
    if (item.fixed) continue
    const field = target.fields.find((candidate) => candidate.name === item.target_field)
    if (!field || !askable.has(field.type) || field.read_only) continue
    out.push({ field, label: item.label || field.label, initial: actionInitialValue(item.default_expression, record, now) })
  }
  return out
}
/** Why the caller cannot run the action on this Record Type at all, or '' when they can. */
export function actionDeniedReason(action: RecordAction, target: RecordType | undefined): string {
  if (!target) return 'You cannot see what this action creates.'
  const allowed = target.access?.actions ?? []
  if (target.access && !allowed.includes('create')) return `You are not allowed to create ${target.label.toLowerCase()} records.`
  if (target.access && action.submit && !allowed.includes('submit')) return `You are not allowed to submit ${target.label.toLowerCase()} records.`
  return ''
}
