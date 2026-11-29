import { describe, expect, it } from 'vitest'
import { existingLabels, groupByLabel } from './groupLabels'
import type { RecordType } from '@/types'

const type = (name: string, group_label?: string) => ({ name, label: name, group_label }) as unknown as RecordType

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
})
