// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { create } from '@bufbuild/protobuf'
import { FieldValueSchema, RecordSchema } from '@/gen/athena/v1/records_pb'
import { contextFact } from '@/pages/RecordsPage.vue'
import { buildRecordColumns } from './recordColumns'
import RecordHoverCard from './RecordHoverCard.vue'
import type { Field } from '@/types'

const link: Field = { name: 'owner', label: 'Owner', type: 'Link', required: false, target_record_type: 'party' }
const record = create(RecordSchema, { id: 'r', values: { owner: create(FieldValueSchema, { kind: { case: 'stringValue', value: 'p1' } }) } })

describe('link values carry a hover card', () => {
  it('marks a context fact that links to a record', () => {
    expect(contextFact(link, record, { p1: 'Acme' }).link).toEqual({ typeKey: 'party', id: 'p1' })
  })

  it('leaves a fact without a resolved label plain', () => {
    expect(contextFact(link, record, {}).link).toBeUndefined()
  })

  it('renders a link cell through the card', () => {
    const columns = buildRecordColumns({ fields: [{ name: 'name', label: 'Name', type: 'Text', required: false }, link], submittable: false, linkLabels: { p1: 'Acme' }, primaryField: 'name', updatedLine: () => '' })
    const cell = columns.find((column) => column.id === 'owner')!.cell as (ctx: unknown) => { type: unknown; props: Record<string, unknown> }
    const node = cell({ row: { original: record } })
    expect(node.type).toBe(RecordHoverCard)
    expect(node.props).toMatchObject({ recordTypeKey: 'party', recordId: 'p1', text: 'Acme' })
  })
})
