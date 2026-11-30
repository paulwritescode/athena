import { describe, expect, it } from 'vitest'
import { groupTypesByLabel } from '@/components/record-types/groupLabels'
import { paymentPlan } from '@/components/records/paymentFacts'
import type { Field, RecordType } from '@/types'
import { create } from '@bufbuild/protobuf'
import { RecordSchema } from '@/gen/athena/v1/records_pb'
import { scopeCandidates, countOverdue, creatableLinks, effectSentence, hubTypeNames, linkedTargets, linkFilter, linksTo, planType, relatedTypes, summaryStrip, sumPoints, tabTypes } from './hubModel'

const f = (over: Partial<Field> & { name: string }): Field => ({ label: over.name, type: 'Text', required: false, ...over })
const t = (name: string, over: Partial<RecordType> = {}): RecordType => ({ name, label: name.toUpperCase(), description: '', kind: 'master', fields: [], revision: 1, ...over })

const types: RecordType[] = [
  t('owner', { scope_reach: 'self' }),
  t('site', { scope_reach: 'scoped', group_label: 'Work', fields: [f({ name: 'owner', type: 'Link', target_record_type: 'owner' })], record_count: 3 }),
  t('bill', {
    scope_reach: 'scoped', group_label: 'Money', kind: 'document', record_count: 1200,
    fields: [
      f({ name: 'owner', type: 'Link', target_record_type: 'owner' }),
      f({ name: 'gross', label: 'Total', type: 'Money', currency: 'USD' }),
      f({ name: 'settled', label: 'Paid', type: 'Money', currency: 'USD', rollup: { source_record_type: 'receipt', link_field: 'bill', measure_field: 'amt', cap_field: 'gross' } }),
      f({ name: 'late', type: 'Number', live: true }),
      f({ name: 'standing', type: 'Enum', live: true }),
    ],
  }),
  t('bill_line', { scope_reach: 'scoped', group_label: 'Money', kind: 'child', parent_record_type: 'bill' }),
  t('catalog', { scope_reach: 'shared' }),
]

describe('hub model', () => {
  it('groups the scoped types like the primary sidebar and leaves shared ones out', () => {
    const sections = relatedTypes(types)
    expect(sections.map((s) => s.label)).toEqual(['Money', 'Work'])
    expect(sections[0]!.items.map((i) => i.typeName)).toEqual(['bill', 'bill_line'])
    expect(sections[0]!.captions).toBe(true)
    expect(sections[0]!.items[0]!.count).toBe('999+')
    expect([...hubTypeNames(types)].sort()).toEqual(['bill', 'bill_line', 'site'])
  })
  it('lists no type in both sidebars and orders groups like the primary one', () => {
    const names = hubTypeNames(types)
    const primary = types.filter((type) => !names.has(type.name))
    const inHub = relatedTypes(types).flatMap((section) => section.items.map((item) => item.typeName))
    expect(inHub.filter((name) => primary.some((type) => type.name === name))).toEqual([])
    expect(primary.map((type) => type.name)).toEqual(['owner', 'catalog'])
    const primaryOrder = groupTypesByLabel(types.filter((type) => type.scope_reach === 'scoped')).groups.map((group) => group.label)
    expect(relatedTypes(types).map((section) => section.label)).toEqual(primaryOrder)
  })
  it('finds links by attribute, one hop', () => {
    expect(linksTo(types[2]!, 'owner')).toBe(true)
    expect(linksTo(types[3]!, 'bill')).toBe(true)
    expect(linksTo(types[4]!, 'owner')).toBe(false)
    expect(linkedTargets(types).map((x) => x.name)).toEqual(['owner', 'bill'])
    expect(tabTypes(types, 'owner').map((x) => x.typeName)).toEqual(['site', 'bill'])
    expect(creatableLinks(types[2]!, 'owner').map((x) => x.name)).toEqual(['owner'])
    expect(creatableLinks(types[4]!, 'owner')).toEqual([])
  })
  it('offers only linked-to saved types as the scope and keeps the current one', () => {
    expect(scopeCandidates(types, '').map((x) => x.name)).toEqual(['owner', 'bill'])
    expect(scopeCandidates(types, 'catalog').map((x) => x.name)).toEqual(['owner', 'bill', 'catalog'])
  })
  it('builds a safe list filter', () => {
    expect(linkFilter('owner', 'abc-123')).toBe('doc.owner == "abc-123"')
    expect(linkFilter('owner', 'a" || true')).toBe('')
  })
  it('builds the strip and the effect sentence from field labels', () => {
    const found = planType(types)
    const plan = paymentPlan(types[2]!)!
    expect(found?.type.name).toBe('bill')
    expect(sumPoints([{ value: '10000' }, { value: '2500.50' }])).toBe('12500.5')
    const strip = summaryStrip(plan, { total: '10000', paid: '5000' }, 2)
    expect(strip.map((x) => [x.label, x.text])).toEqual([['Total', '$10\u00a0000'], ['Paid', '$5\u00a0000'], ['Remaining', '$5\u00a0000'], ['Overdue', '2']])
    expect(effectSentence(plan, { paid: '0' }, { total: '10000', paid: '5000' })).toBe('Paid $5\u00a0000. $5\u00a0000 remaining.')
    expect(effectSentence(plan, { paid: '5000' }, { total: '10000', paid: '5000' })).toBe('')
  })
  it('counts late unpaid rows only', () => {
    const plan = paymentPlan(types[2]!)!
    const row = (late: string, standing: string) => create(RecordSchema, { values: { late: { kind: { case: 'stringValue', value: late } }, standing: { kind: { case: 'stringValue', value: standing } } } })
    expect(countOverdue(plan, [row('-3', 'open'), row('-1', 'paid'), row('4', 'open')])).toBe(1)
  })
})
