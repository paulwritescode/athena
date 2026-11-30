import { describe, expect, it } from 'vitest'
import { choiceCharts, greeting, rankedByRecords, statFactText, statFacts, totalRecords } from './homeData'
import type { RecordType } from '@/types'

const type = (name: string, count: number, extra: Partial<RecordType> = {}): RecordType => ({ name, label: name, description: '', kind: 'master', fields: [], revision: 1, record_count: count, ...extra }) as RecordType
const choice = (n: number) => ({ name: 'status', label: 'Status', type: 'Enum', required: false, values: Array.from({ length: n }, (_, i) => ({ value: `v${i}`, label: `V${i}` })) })

describe('home data', () => {
  it('ranks Record Types by record count and skips empty or hidden ones', () => {
    const types = [type('a', 3), type('b', 9), type('c', 0), type('d', 5, { count_hidden: true })]
    expect(rankedByRecords(types, 5).map((t) => t.name)).toEqual(['b', 'a'])
    expect(rankedByRecords(types, 1).map((t) => t.name)).toEqual(['b'])
  })
  it('totals only what can be counted', () => {
    expect(totalRecords([type('a', 3), type('b', 9), type('d', 5, { count_hidden: true })])).toBe(12)
  })
  it('picks choice fields of two to six choices on the biggest types', () => {
    const types = [
      type('small', 2, { fields: [choice(3)] as never }),
      type('big', 50, { fields: [choice(4)] as never }),
      type('toomany', 40, { fields: [choice(7)] as never }),
      type('single', 30, { fields: [choice(1)] as never }),
    ]
    expect(choiceCharts(types, 2).map((c) => c.type.name)).toEqual(['big', 'small'])
  })
  it('greets by the hour', () => {
    expect(greeting(new Date(2026, 11, 1, 8))).toBe('Good morning')
    expect(greeting(new Date(2026, 11, 1, 14))).toBe('Good afternoon')
    expect(greeting(new Date(2026, 11, 1, 21))).toBe('Good evening')
  })
})

describe('stat facts', () => {
  const field = (name: string, kind: string, extra = {}) => ({ name, label: name, type: kind, required: false, ...extra }) as never
  it('plans at most two facts in order choice, number, checkbox', () => {
    const t = type('rsvp', 10, { fields: [field('answer', 'Enum', { values: [{ value: 'y', label: 'Yes' }, { value: 'n', label: 'No' }] }), field('guests', 'Number'), field('plus_one', 'Checkbox')] })
    expect(statFacts(t).map((p) => p.kind)).toEqual(['top-choice', 'positive'])
    expect(statFacts(type('x', 1, { fields: [field('guests', 'Number'), field('plus_one', 'Checkbox')] }))).toEqual([
      { kind: 'positive', field: expect.anything(), filter: 'doc.guests > dec("0")' },
      { kind: 'checked', field: expect.anything(), filter: 'doc.plus_one == true' },
    ])
    expect(statFacts(type('none', 1, { fields: [field('note', 'Text')] }))).toEqual([])
  })
  it('words the facts and skips empty ones', () => {
    const [choice] = statFacts(type('r', 1, { fields: [field('answer', 'Enum', { values: [{ value: 'y', label: 'Yes' }, { value: 'n', label: 'No' }] })] }))
    expect(statFactText(choice!, 72, 'Yes')).toBe('72 yes')
    expect(statFactText(choice!, 0, 'Yes')).toBeNull()
    const [checked] = statFacts(type('r', 1, { fields: [field('plus_one', 'Checkbox', { label: 'Plus one' })] }))
    expect(statFactText(checked!, 1200)).toBe('1,200 plus one')
    const [positive] = statFacts(type('r', 1, { fields: [field('amount', 'Number', { label: 'Amount' })] }))
    expect(statFactText(positive!, 5)).toBe('5 with amount')
  })
})
