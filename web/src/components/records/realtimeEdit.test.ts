import { create } from '@bufbuild/protobuf'
import { describe, expect, it } from 'vitest'
import { FieldValueSchema, RecordSchema } from '@/gen/athena/v1/records_pb'
import type { Field } from '@/types'
import { formDiffers, remoteVerdict } from './editProtection'
const fields: Field[] = [{ name: 'name', label: 'Name', type: 'Text', required: true }, { name: 'paid', label: 'Paid', type: 'Checkbox', required: false }]
const record = (revision: number) => create(RecordSchema, { id: 'a', revision: BigInt(revision), values: { name: create(FieldValueSchema, { kind: { case: 'stringValue', value: 'Acme' } }), paid: create(FieldValueSchema, { kind: { case: 'boolValue', value: false } }) } })
describe('edit protection', () => {
  it('sees an untouched form as the same as its record', () => {
    expect(formDiffers(fields, record(1), { name: 'Acme' }, { paid: false })).toBe(false)
    expect(formDiffers(fields, record(1), { name: ' Acme ' }, { paid: false })).toBe(false)
  })
  it('sees a changed text or checkbox', () => {
    expect(formDiffers(fields, record(1), { name: 'Acme Ltd' }, { paid: false })).toBe(true)
    expect(formDiffers(fields, record(1), { name: 'Acme' }, { paid: true })).toBe(true)
  })
  it('replaces an untouched form, asks when the user has typed, and ignores old or own saves', () => {
    const current = record(1)
    expect(remoteVerdict({ current, incomingRevision: 2n, busy: false, dirty: false })).toBe('replace')
    expect(remoteVerdict({ current, incomingRevision: 2n, busy: false, dirty: true })).toBe('ask')
    expect(remoteVerdict({ current, incomingRevision: 1n, busy: false, dirty: true })).toBe('ignore')
    expect(remoteVerdict({ current, incomingRevision: 2n, busy: true, dirty: true })).toBe('ignore')
  })
})
