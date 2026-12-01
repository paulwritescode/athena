import { describe, expect, it } from 'vitest'
import { changeText, grainFor, pickDateField, pickMeasure, toSeries, trendCandidates, worthDrawing } from './trends'
import type { Field, RecordType } from '@/types'

const f = (name: string, type: string): Field => ({ name, label: name.replace('_', ' '), type, required: false }) as Field
const type = (name: string, count: number, fields: Field[], extra: Partial<RecordType> = {}) => ({ name, label: name, description: '', kind: 'document', fields, revision: 1, record_count: count, ...extra }) as RecordType

describe('trend choices', () => {
  it('prefers an issue date to a due date, and a total to other numbers', () => {
    expect(pickDateField([f('due_date', 'Date'), f('issue_date', 'Date')])?.name).toBe('issue_date')
    expect(pickDateField([f('name', 'Text')])).toBeNull()
    expect(pickMeasure([f('weight', 'Number'), f('total_amount', 'Money')])?.name).toBe('total_amount')
    // Without a total, amount or money field there is nothing worth summing: count instead.
    expect(pickMeasure([f('weight', 'Number'), f('cost_center', 'Text')])).toBeNull()
    expect(pickMeasure([f('weight', 'Number'), f('fee', 'Money')])?.name).toBe('fee')
  })
  it('ranks money first, skips child lines and types without dates', () => {
    const types = [
      type('guest', 120, [f('responded_on', 'Date')]),
      type('invoice', 4, [f('issue_date', 'Date'), f('total', 'Money')]),
      type('line', 99, [f('on', 'Date')], { kind: 'child' }),
      type('note', 50, [f('text', 'Text')]),
    ]
    expect(trendCandidates(types, 5).map((c) => c.type.name)).toEqual(['invoice', 'guest'])
  })
})

describe('series', () => {
  it('chooses a grain by span', () => {
    expect(grainFor('2026-10-01', '2026-10-20')).toBe('day')
    expect(grainFor('2026-08-01', '2026-11-01')).toBe('week')
    expect(grainFor('2026-01-01', '2026-12-01')).toBe('month')
  })
  it('sums daily points into months, exactly, and fills the gap with zero', () => {
    const { grain, points } = toSeries([
      { bucket: '2026-01-05', value: '0.10' },
      { bucket: '2026-01-20', value: '0.20' },
      { bucket: '2026-07-02', value: '5' },
    ])
    expect(grain).toBe('month')
    expect(points.map((p) => [p.key, p.text])).toEqual([['2026-01-01', '0.3'], ['2026-02-01', '0'], ['2026-03-01', '0'], ['2026-04-01', '0'], ['2026-05-01', '0'], ['2026-06-01', '0'], ['2026-07-01', '5']])
    expect(points[0]!.label).toBe('Jan 2026')
  })
  it('starts a week on Monday', () => {
    const { points } = toSeries([{ bucket: '2026-11-04', value: '1' }, { bucket: '2026-11-18', value: '2' }], 'week')
    expect(points.map((p) => p.key)).toEqual(['2026-11-02', '2026-11-09', '2026-11-16'])
  })
  it('only draws a series with a shape', () => {
    expect(worthDrawing([])).toBe(false)
    const flat = [1, 1, 1].map((value, i) => ({ key: String(i), label: '', value, text: String(value) }))
    expect(worthDrawing(flat)).toBe(false)
    expect(worthDrawing([...flat.slice(0, 2), { key: 'x', label: '', value: 3, text: '3' }])).toBe(true)
  })
  it('says how the latest point compares with the one before', () => {
    const mk = (values: number[]) => values.map((value, i) => ({ key: String(i), label: '', value, text: String(value) }))
    expect(changeText(mk([100, 112]), 'month')).toBe('Up 12% on the month before')
    expect(changeText(mk([100, 50]), 'week')).toBe('Down 50% on the week before')
    expect(changeText(mk([0, 5]), 'month')).toBe('New this period')
    expect(changeText(mk([5]), 'month')).toBe('')
  })
})
