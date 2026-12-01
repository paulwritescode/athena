import { describe, expect, it } from 'vitest'
import { dueText, paidPercent, paymentPlan, remainingText } from './paymentFacts'
import type { Field, RecordType } from '@/types'
const f = (over: Partial<Field> & { name: string }): Field => ({ label: over.name, type: 'Text', required: false, ...over })
const type = (fields: Field[]): RecordType => ({ name: 'doc', label: 'Doc', description: '', kind: 'document', fields, revision: 1 })
describe('paymentPlan', () => {
  it('finds the facts by attribute, not by name', () => {
    const plan = paymentPlan(type([
      f({ name: 'gross', type: 'Money' }),
      f({ name: 'settled', type: 'Money', rollup: { source_record_type: 'receipt', link_field: 'doc', measure_field: 'amt', cap_field: 'gross' } }),
      f({ name: 'late_by', type: 'Number', live: true }),
      f({ name: 'standing', type: 'Enum', live: true }),
    ]))
    expect(plan).toMatchObject({ sourceType: 'receipt', linkField: 'doc', measureField: 'amt' })
    expect(plan?.paid.name).toBe('settled')
    expect(plan?.total.name).toBe('gross')
    expect(plan?.days?.name).toBe('late_by')
    expect(plan?.status?.name).toBe('standing')
  })
  it('is null without a rollup that has a cap', () => {
    expect(paymentPlan(type([f({ name: 'a' })]))).toBeNull()
    expect(paymentPlan(type([f({ name: 'p', rollup: { source_record_type: 's', link_field: 'l', measure_field: 'm' } })]))).toBeNull()
  })
})
describe('amounts', () => {
  it('subtracts exactly and never goes below zero', () => {
    expect(remainingText('100.10', '40.05')).toBe('60.05')
    expect(remainingText('100', '0')).toBe('100')
    expect(remainingText('100', '130')).toBe('0')
    expect(remainingText('', '5')).toBe('')
  })
  it('gives the share paid for the bar', () => {
    expect(paidPercent('200', '50')).toBe(25)
    expect(paidPercent('200', '300')).toBe(100)
    expect(paidPercent('0', '5')).toBe(0)
    expect(paidPercent('200', '')).toBe(0)
  })
  it('says when payment is due', () => {
    expect(dueText('5', 'unpaid')).toBe('Due in 5 days')
    expect(dueText('1', 'part_paid')).toBe('Due in 1 day')
    expect(dueText('0', 'unpaid')).toBe('Due today')
    expect(dueText('-3', 'overdue')).toBe('3 days overdue')
    expect(dueText('-3', 'paid')).toBe('')
    expect(dueText('', 'unpaid')).toBe('')
  })
})
