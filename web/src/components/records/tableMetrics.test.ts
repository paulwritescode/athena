import { describe, expect, it } from 'vitest'
import { enumMetricSources, metricCount } from './tableMetrics'
import type { Field } from '@/types'

const field = (partial: Partial<Field> & { name: string }): Field => ({ label: partial.name, type: 'Text', required: false, ...partial })

describe('table metrics', () => {
  it('builds one metric per choice of the first small Enum field', () => {
    const fields = [
      field({ name: 'name' }),
      field({ name: 'response', type: 'Enum', values: [{ value: 'yes', label: 'Yes' }, { value: 'no', label: 'No' }, { value: 'maybe', label: 'Maybe' }] }),
      field({ name: 'diet', type: 'Enum', values: [{ value: 'a', label: 'A' }, { value: 'b', label: 'B' }] }),
    ]
    const sources = enumMetricSources(fields)
    expect(sources.map((item) => item.label)).toEqual(['Yes', 'No', 'Maybe'])
    expect(sources[0]?.key).toBe('enum:response:yes')
    expect(sources[0]?.tree?.root.conditions?.[0]).toEqual({ field: 'doc.response', op: 'is', values: ['yes'] })
  })

  it('skips Enum fields that are too small or too large', () => {
    const many = Array.from({ length: 7 }, (_, i) => ({ value: `v${i}`, label: `V${i}` }))
    expect(enumMetricSources([field({ name: 'one', type: 'Enum', values: [{ value: 'a', label: 'A' }] })])).toEqual([])
    expect(enumMetricSources([field({ name: 'big', type: 'Enum', values: many })])).toEqual([])
    expect(enumMetricSources([field({ name: 'name' })])).toEqual([])
    expect(enumMetricSources([field({ name: 'state', type: 'Enum', live: true, values: [{ value: 'a', label: 'A' }, { value: 'b', label: 'B' }] })])).toEqual([])
  })

  it('formats counts', () => {
    expect(metricCount(null)).toBe('—')
    expect(metricCount(1204)).toBe('1,204')
    expect(metricCount(0)).toBe('0')
  })
})
