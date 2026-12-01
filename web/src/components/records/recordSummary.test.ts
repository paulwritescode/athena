// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { create } from '@bufbuild/protobuf'
import { FieldValueSchema, RecordSchema, RelatedSummarySchema, StatusCountSchema, AggregatePointSchema, type Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import type { Field, RecordType } from '@/types'
import { dateText, summaryFacts, summaryFooter, summaryTitle } from './recordSummary'

const f = (name: string, type: string, extra: Partial<Field> = {}): Field => ({ name, label: name[0]!.toUpperCase() + name.slice(1), type, required: false, ...extra })
const type = (fields: Field[], extra: Partial<RecordType> = {}): RecordType => ({ name: 'thing', label: 'Thing', description: '', kind: 'master', fields, revision: 1, ...extra })
const record = (values: Record<string, string>): RecordMessage =>
  create(RecordSchema, { id: 'x', values: Object.fromEntries(Object.entries(values).map(([k, v]) => [k, create(FieldValueSchema, { kind: { case: 'stringValue', value: v } })])) })

describe('summary facts', () => {
  const t = type([f('name', 'Text'), f('note', 'Text'), f('state', 'Enum', { values: [{ value: 'open', label: 'Open' }] }), f('total', 'Money', { currency: 'USD' }), f('due', 'Date'), f('mail', 'Email'), f('extra', 'Text'), f('more', 'Text')], { label_field: 'name' })
  const r = record({ name: 'Acme', note: 'n', state: 'open', total: '10000.50', due: '2026-11-25', mail: 'a@b.co', extra: 'e', more: 'm' })

  it('titles with the label field and leads with status money date contact', () => {
    expect(summaryTitle(t, r)).toBe('Acme')
    const facts = summaryFacts(t, r)
    expect(facts.map((x) => x.label)).toEqual(['State', 'Total', 'Due', 'Mail', 'Note'])
    expect(facts[0]!.text).toBe('Open')
    expect(facts[1]).toMatchObject({ glyph: '$', text: '10\u00a0000.50' })
    expect(facts[2]!.text).toBe('25 Nov 2026')
  })

  it('never shows empty values or ids', () => {
    const facts = summaryFacts(t, record({ name: 'Acme', note: '0194a1f0-7b1c-7a3e-9d2f-1c2b3d4e5f60', state: '' }))
    expect(facts).toEqual([])
  })
})

describe('summary footer', () => {
  const types = [type([], { name: 'order', label: 'Order' })]
  const item = (extra: object) => create(RelatedSummarySchema, { recordTypeKey: 'order', linkField: 'owner', count: 3n, lastDate: '2026-11-25', ...extra })
  const parts = [create(StatusCountSchema, { status: 'Open', count: 2n }), create(StatusCountSchema, { status: 'Done', count: 1n })]
  const series = ['2026-09-01', '2026-10-01', '2026-11-01'].map((bucket, i) => create(AggregatePointSchema, { bucket, value: String(i + 1) }))

  it('words the footer from the library label and last date', () => {
    expect(summaryFooter([item({})], types)?.text).toBe('3 order, last on 25 Nov 2026')
  })

  it('picks a donut for two statuses and a line for three moving points', () => {
    expect(summaryFooter([item({ byStatus: parts })], types)?.chart?.choice.kind).toBe('donut')
    expect(summaryFooter([item({ series })], types)?.chart?.choice.kind).toBe('line')
    expect(summaryFooter([item({})], types)?.chart).toBeNull()
  })

  it('has no footer when nothing links here', () => {
    expect(summaryFooter([item({ count: 0n })], types)).toBeNull()
    expect(summaryFooter([], types)).toBeNull()
  })

  it('formats dates', () => {
    expect(dateText('2026-01-02')).toBe('2 Jan 2026')
    expect(dateText('soon')).toBe('soon')
  })
})
