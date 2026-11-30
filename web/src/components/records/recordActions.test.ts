import { create } from '@bufbuild/protobuf'
import { describe, expect, it } from 'vitest'
import { RecordSchema } from '@/gen/athena/v1/records_pb'
import type { RecordAction, RecordType } from '@/types'
import { actionDeniedReason, actionFormFields, actionInitialValue } from './recordActions'
const record = create(RecordSchema, { id: 'r1', values: { remaining: { kind: { case: 'stringValue', value: '250.50' } } } })
const target = (access?: RecordType['access']): RecordType => ({
  name: 'receipt', label: 'Receipt', description: '', kind: 'document', revision: 1, ...(access ? { access } : {}),
  fields: [
    { name: 'direction', label: 'Direction', type: 'Enum', required: true },
    { name: 'amount', label: 'Amount', type: 'Money', required: true },
    { name: 'paid_on', label: 'Paid on', type: 'Date', required: false },
    { name: 'photo', label: 'Photo', type: 'Image', required: false },
  ],
})
const action: RecordAction = {
  key: 'pay', label: 'Receive payment', creates_record_type: 'receipt', link_field: 'invoice', submit: true,
  fields: [
    { target_field: 'direction', label: 'Direction', default_expression: '"received"', fixed: true },
    { target_field: 'amount', label: 'Amount', default_expression: 'doc.remaining' },
    { target_field: 'paid_on', label: 'Paid on', default_expression: 'today()' },
    { target_field: 'photo', label: 'Photo' },
    { target_field: 'gone', label: 'Gone' },
  ],
}
describe('record actions', () => {
  it('prefills from the record, a quoted text or today', () => {
    expect(actionInitialValue('doc.remaining', record)).toBe('250.50')
    expect(actionInitialValue('"cash"', record)).toBe('cash')
    expect(actionInitialValue('today()', record, new Date(2026, 0, 5))).toBe('2026-01-05')
    expect(actionInitialValue('doc.remaining - 1', record)).toBe('')
    expect(actionInitialValue(undefined, record)).toBe('')
  })
  it('asks only for fields that are not fixed and can be typed', () => {
    const fields = actionFormFields(action, target(), record, new Date(2026, 0, 5))
    expect(fields.map((item) => [item.field.name, item.initial])).toEqual([['amount', '250.50'], ['paid_on', '2026-01-05']])
  })
  it('says why the caller cannot run it', () => {
    expect(actionDeniedReason(action, undefined)).not.toBe('')
    expect(actionDeniedReason(action, target({ actions: ['read'], permission_level: 0 }))).toContain('create')
    expect(actionDeniedReason(action, target({ actions: ['read', 'create'], permission_level: 0 }))).toContain('submit')
    expect(actionDeniedReason(action, target({ actions: ['read', 'create', 'submit'], permission_level: 0 }))).toBe('')
  })
})
