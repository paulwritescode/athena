// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { pickChart } from '@/components/charts/chartPicker'
import { buildContextChart, parentTotalField, pickAddingMeasure } from './contextChart'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import type { Field, RecordType } from '@/types'

function field(partial: Partial<Field> & { name: string }): Field {
  return { label: partial.name, type: 'Text', required: false, ...partial }
}
function record(id: string, values: Record<string, string>): RecordMessage {
  return { id, values: Object.fromEntries(Object.entries(values).map(([key, value]) => [key, { kind: { case: 'stringValue', value } }])) } as unknown as RecordMessage
}
function type(name: string, fields: Field[], extra: Partial<RecordType> = {}): RecordType {
  return { name, label: name, fields, ...extra } as unknown as RecordType
}

const receipt = type('goods_receipt', [field({ name: 'supplier' }), field({ name: 'total_amount', label: 'Total amount', type: 'Money', currency: 'KES' })])
const line = type('goods_receipt_line', [
  field({ name: 'item', label: 'Item', type: 'Link', target_record_type: 'item' }),
  field({ name: 'unit', label: 'Unit', type: 'Enum', values: [{ value: 'kg', label: 'kg' }] }),
  field({ name: 'quantity', label: 'Quantity', type: 'Quantity' }),
  field({ name: 'unit_cost', label: 'Unit cost', type: 'Money', currency: 'KES' }),
], { label: 'Goods receipt line', kind: 'child' })
const labels = { i1: 'Rice', i2: 'Beans', i3: 'Maize' }
const rows = [
  record('l1', { item: 'i1', unit: 'kg', quantity: '10', unit_cost: '100' }),
  record('l2', { item: 'i2', unit: 'kg', quantity: '5', unit_cost: '200' }),
  record('l3', { item: 'i3', unit: 'kg', quantity: '2', unit_cost: '500' }),
]
const base = { parentType: receipt, child: line, rows, linkLabels: labels, complete: true }

describe('pickAddingMeasure', () => {
  it('never charts a unit price alone', () => {
    expect(pickAddingMeasure([field({ name: 'unit_price', type: 'Money' })])).toBeNull()
  })
  it('multiplies quantity by a unit cost', () => {
    expect(pickAddingMeasure(line.fields)?.kind).toBe('product')
  })
  it('prefers a line amount', () => {
    const measure = pickAddingMeasure([field({ name: 'quantity', type: 'Number' }), field({ name: 'unit_price', type: 'Money' }), field({ name: 'line_amount', type: 'Money' })])
    expect(measure).toMatchObject({ kind: 'field', field: { name: 'line_amount' } })
  })
})

describe('buildContextChart', () => {
  it('names slices by item and shows a donut when the total matches the parent', () => {
    const chart = buildContextChart({ ...base, parent: record('p', { total_amount: '3000' }) })
    expect(chart?.data.shape).toBe('categories')
    if (chart?.data.shape !== 'categories') throw new Error('expected categories')
    expect(chart.data.items.map((item) => item.label).sort()).toEqual(['Beans', 'Maize', 'Rice'])
    expect(chart.total).toContain('3\u00a0000')
    expect(chart.total).toContain('KSh')
  })
  it('keeps a donut for eight items by grouping the tail into Other', () => {
    const many = Array.from({ length: 8 }, (_, i) => record(`m${i}`, { item: `x${i}`, unit: 'kg', quantity: '1', unit_cost: String(100 * (i + 1)) }))
    const names = Object.fromEntries(many.map((_, i) => [`x${i}`, `Item ${i}`]))
    const chart = buildContextChart({ ...base, rows: many, linkLabels: names, parent: record('p', { total_amount: '3600' }) })
    expect(chart).not.toBeNull()
    expect(pickChart(chart!.data).kind).toBe('donut')
  })
  it('shows no chart when the lines do not add up to the parent total', () => {
    expect(buildContextChart({ ...base, parent: record('p', { total_amount: '9999' }) })).toBeNull()
    expect(buildContextChart({ ...base, parent: record('p', {}) })).toBeNull()
  })
  it('shows no chart when lines are missing from the page', () => {
    expect(buildContextChart({ ...base, complete: false, parent: record('p', { total_amount: '3000' }) })).toBeNull()
  })
  it('never labels a slice with the unit or an id', () => {
    const chart = buildContextChart({ ...base, linkLabels: {}, parent: record('p', { total_amount: '3000' }) })
    if (chart?.data.shape !== 'categories') throw new Error('expected categories')
    expect(chart.data.items.map((item) => item.label)).toEqual(['Goods receipt line 1', 'Goods receipt line 2', 'Goods receipt line 3'])
  })
  it('draws a running total area for three or more dates', () => {
    const dated = type('payment_line', [field({ name: 'amount', type: 'Money', currency: 'KES' }), field({ name: 'paid_on', label: 'Paid on', type: 'Date' })], { label: 'Payment line', kind: 'child' })
    const parentType = type('p', [])
    const lines = [record('a', { amount: '10', paid_on: '2026-01-01' }), record('b', { amount: '20', paid_on: '2026-01-02' }), record('c', { amount: '5', paid_on: '2026-01-03' })]
    const chart = buildContextChart({ parent: record('p', {}), parentType, child: dated, rows: lines, linkLabels: {}, complete: true })
    expect(chart?.data).toMatchObject({ shape: 'series', cumulative: true })
    if (chart?.data.shape !== 'series') throw new Error('expected series')
    expect(chart.data.points.map((point) => point.value)).toEqual([10, 30, 35])
  })
  it('finds the parent total but not paid or balance fields', () => {
    expect(parentTotalField(type('i', [field({ name: 'paid_amount', type: 'Money' }), field({ name: 'total_amount', type: 'Money' })]))?.name).toBe('total_amount')
  })
})
