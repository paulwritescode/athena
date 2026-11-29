import { describe, expect, it } from 'vitest'
import { effectiveLabel, existingLabels, groupByLabel, groupTypesByLabel } from './groupLabels'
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
