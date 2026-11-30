import { describe, expect, it } from 'vitest'
import { groupTypesByLabel } from '@/components/record-types/groupLabels'
import { paymentPlan } from '@/components/records/paymentFacts'
import type { Field, RecordType } from '@/types'
import { create } from '@bufbuild/protobuf'
import { RecordSchema } from '@/gen/athena/v1/records_pb'
import { lateLabel, remainingLabel, chosenLink, dueRows, newPlan, recentLines, scopeCandidates, countOverdue, creatableLinks, effectSentence, hubTypeNames, linkedTargets, linkFilter, linksTo, planType, relatedTypes, summaryStrip, sumPoints, tabTypes } from './hubModel'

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
    expect(strip.map((x) => [x.label, x.text])).toEqual([['Total', '$10\u00a0000'], ['Paid', '$5\u00a0000'], ['Total less paid', '$5\u00a0000'], ['late', '2']])
    expect(effectSentence(plan, { paid: '0' }, { total: '10000', paid: '5000' })).toBe('Paid $5\u00a0000. Total less paid $5\u00a0000.')
    expect(effectSentence(plan, { paid: '5000' }, { total: '10000', paid: '5000' })).toBe('')
  })
  it('counts late unpaid rows only', () => {
    const plan = paymentPlan(types[2]!)!
    const row = (late: string, standing: string) => create(RecordSchema, { values: { late: { kind: { case: 'stringValue', value: late } }, standing: { kind: { case: 'stringValue', value: standing } } } })
    expect(countOverdue(plan, [row('-3', 'open'), row('-1', 'paid'), row('4', 'open')])).toBe(1)
  })
  it('plans New: direct links, a path through a reached type, or a reason', () => {
    expect(newPlan(types[2]!, 'owner', types, 'Owner')).toMatchObject({ how: 'direct' })
    const reached = [...types, t('visit', { scope_reach: 'scoped', fields: [f({ name: 'site', type: 'Link', target_record_type: 'site' })] })]
    expect(newPlan(reached[5]!, 'owner', reached, 'Owner')).toMatchObject({ how: 'path', fields: [{ name: 'site' }] })
    expect(newPlan(types[3]!, 'owner', types, 'Owner')).toEqual({ how: 'none', reason: 'Add these from the record they belong to' })
    expect(newPlan(types[4]!, 'owner', types, 'Owner')).toEqual({ how: 'none', reason: 'No link to owner' })
  })
  it('keeps a remembered link while it is offered', () => {
    const fields = [f({ name: 'a' }), f({ name: 'b' })]
    expect(chosenLink(fields, 'b')?.name).toBe('b')
    expect(chosenLink(fields, 'gone')?.name).toBe('a')
    expect(chosenLink([], 'a')).toBeNull()
  })
  it('puts saved lists under their type', () => {
    const list = { id: 'l1', name: 'Open', recordTypeKey: 'bill' } as never
    const items = relatedTypes(types, [list])[0]!.items
    expect(items.map((i) => [i.label, i.sub, i.list?.id ?? null])).toEqual([['BILL', 'Documents', null], ['BILL_LINE', 'Lines', null], ['Open', 'Reports', 'l1']])
  })
  it('lists due rows and recent writes', () => {
    const plan = paymentPlan(types[2]!)!
    const row = (id: string, late: string, standing: string, gross: string, settled: string, at: string) => create(RecordSchema, { id, updatedAt: at, values: { late: { kind: { case: 'stringValue', value: late } }, standing: { kind: { case: 'stringValue', value: standing } }, gross: { kind: { case: 'stringValue', value: gross } }, settled: { kind: { case: 'stringValue', value: settled } } } })
    const rows = [row('a', '5', 'open', '100', '0', '2026-01-02'), row('b', '-2', 'open', '100', '40', '2026-01-03'), row('c', '-9', 'paid', '100', '100', '2026-01-01')]
    expect(dueRows(plan, rows).map((r) => [r.id, r.late, r.left])).toEqual([['b', true, '$60'], ['a', false, '$100']])
    expect(recentLines([{ type: types[2]!, records: rows }]).map((l) => l.id)).toEqual(['b', 'a', 'c'])
  })
  it('names what is left and the late count from the fields when they exist', () => {
    const plan = paymentPlan(types[2]!)!
    const left = f({ name: 'balance', label: 'Balance due', type: 'Money', formula: 'doc.gross - doc.settled' })
    expect(remainingLabel(plan, [...types[2]!.fields, left])).toBe('Balance due')
    expect(remainingLabel(plan, types[2]!.fields)).toBe('Total less paid')
    const withChoice = { ...plan, status: f({ name: 'standing', type: 'Enum', live: true, values: [{ value: 'overdue', label: 'Behind' }] }) }
    expect(lateLabel(withChoice)).toBe('Behind')
    expect(lateLabel(plan)).toBe('late')
    const strip = summaryStrip(withChoice, { total: '10', paid: '4' }, 1, [...types[2]!.fields, left])
    expect(strip.map((x) => x.label)).toEqual(['Total', 'Paid', 'Balance due', 'Behind'])
    expect(effectSentence(plan, { paid: '0' }, { total: '10', paid: '4' }, [left])).toBe('Paid $4. Balance due $6.')
  })
})
