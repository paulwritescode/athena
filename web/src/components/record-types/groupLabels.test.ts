import { describe, expect, it } from 'vitest'
import { effectiveLabel, existingLabels, groupByLabel, groupTypesByLabel, labelCounts, needsSubCaptions, orderBySub, planAssign, planCreate, planDelete, planRename, subGroupOf, validateLabel } from './groupLabels'
import type { RecordType } from '@/types'

const type = (name: string, group_label?: string, extra: Partial<RecordType> = {}) => ({ name, label: name, group_label, ...extra }) as unknown as RecordType

describe('sidebar labels', () => {
  it('lists the labels in use once each, sorted, ignoring case and blanks', () => {
    const types = [type('a', 'Cows'), type('b', 'chickens'), type('c', ' Chickens '), type('d', ''), type('e')]
    expect(existingLabels(types)).toEqual(['chickens', 'Cows'])
  })
  it('groups items that share a label and keeps the rest apart', () => {
    const items = [type('hen', 'Chickens'), type('cow', 'Cows'), type('egg', 'chickens'), type('feed')]
    const { groups, rest } = groupByLabel(items)
    expect(groups.map((g) => [g.label, g.items.map((i) => i.name)])).toEqual([['Chickens', ['hen', 'egg']], ['Cows', ['cow']]])
    expect(rest.map((i) => i.name)).toEqual(['feed'])
  })
  it('lets a child line sit under its owner\'s label unless it has its own', () => {
    const owner = type('invoice', 'Billing')
    const line = type('invoice_line', undefined, { kind: 'child', parent_record_type: 'invoice' })
    const own = type('note', 'Notes', { kind: 'child', parent_record_type: 'invoice' })
    const byName = new Map([owner, line, own].map((t) => [t.name, t]))
    expect(effectiveLabel(line, byName)).toBe('Billing')
    expect(effectiveLabel(own, byName)).toBe('Notes')
    expect(effectiveLabel(type('loose'), byName)).toBe('')
  })
  it('groups Record Types by effective label only', () => {
    const types = [type('invoice', 'Billing'), type('invoice_line', undefined, { kind: 'child', parent_record_type: 'invoice' }), type('guest', 'Guests'), type('setting', undefined, { kind: 'setting' })]
    const { groups, rest } = groupTypesByLabel(types)
    expect(groups.map((g) => [g.label, g.types.map((t) => t.name)])).toEqual([['Billing', ['invoice', 'invoice_line']], ['Guests', ['guest']]])
    expect(rest.map((t) => t.name)).toEqual(['setting'])
  })
})

describe('sub groups under a label', () => {
  it('names the kind of each Record Type', () => {
    expect(['master', 'setting', 'document', 'child'].map((kind) => subGroupOf({ kind } as RecordType))).toEqual(['Records', 'Records', 'Documents', 'Lines'])
  })
  it('orders runs Records, Documents, Lines, Reports and keeps order inside a run', () => {
    const items = [{ sub: 'Reports', n: 1 }, { sub: 'Lines', n: 2 }, { sub: 'Records', n: 3 }, { sub: 'Documents', n: 4 }, { sub: 'Records', n: 5 }]
    expect(orderBySub(items).map((item) => item.n)).toEqual([3, 5, 4, 2, 1])
  })
  it('shows captions only when a group holds two or more kinds', () => {
    expect(needsSubCaptions(['Records', 'Records'])).toBe(false)
    expect(needsSubCaptions(['Records', 'Reports'])).toBe(true)
  })
})
describe('managing labels', () => {
  const types = [type('hen', 'Chickens'), type('egg', 'chickens'), type('cow', 'Cows'), type('feed')]
  it('validates like the server', () => {
    expect(validateLabel('  Chicken  ')).toEqual({ ok: true, value: 'Chicken' })
    expect(validateLabel('   ').ok).toBe(false)
    expect(validateLabel('a'.repeat(40)).ok).toBe(true)
    expect(validateLabel('a'.repeat(41)).ok).toBe(false)
    expect(validateLabel('bad\u0007').ok).toBe(false)
  })
  it('counts labels with their types', () => {
    expect(labelCounts(types).map((row) => [row.label, row.types.map((t) => t.name)])).toEqual([['Chickens', ['hen', 'egg']], ['Cows', ['cow']]])
  })
  it('creates on picked types and refuses duplicates and empty picks', () => {
    const plan = planCreate(types, ' Pigs ', ['feed'])
    expect(plan.ok && plan.save.map((t) => [t.name, t.group_label])).toEqual([['feed', 'Pigs']])
    expect(planCreate(types, 'COWS', ['feed']).ok).toBe(false)
    expect(planCreate(types, 'Pigs', []).ok).toBe(false)
    expect(planCreate(types, '', ['feed']).ok).toBe(false)
  })
  it('renames every carrier, allows a capitals-only change, refuses another label\'s name', () => {
    const plan = planRename(types, 'Chickens', 'Hens')
    expect(plan.ok && plan.save.map((t) => [t.name, t.group_label])).toEqual([['hen', 'Hens'], ['egg', 'Hens']])
    const caps = planRename(types, 'Cows', 'COWS')
    expect(caps.ok && caps.save.map((t) => t.group_label)).toEqual(['COWS'])
    expect(planRename(types, 'Cows', 'chickens').ok).toBe(false)
  })
  it('deletes by clearing the label and keeping the types', () => {
    const plan = planDelete(types, 'chickens')
    expect(plan.ok && plan.save.map((t) => [t.name, t.group_label])).toEqual([['hen', ''], ['egg', '']])
    expect(planDelete(types, 'Nothing').ok).toBe(false)
  })
  it('assigns by diff: adds, clears and skips unchanged', () => {
    const plan = planAssign(types, 'Chickens', ['hen', 'feed'])
    expect(plan.ok && plan.save.map((t) => [t.name, t.group_label])).toEqual([['egg', ''], ['feed', 'Chickens']])
    expect(planAssign(types, 'Cows', ['cow']).ok).toBe(false)
  })
})
