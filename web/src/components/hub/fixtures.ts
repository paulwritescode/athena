// Two domains with the same shapes, for tests only: an event business (the
// sample pack) and a workshop. The hub and the hover card must treat both the
// same, because they read attributes (links, rollups, kinds, labels) and no names.
import type { Field, RecordType } from '@/types'
const f = (name: string, type: string, over: Partial<Field> = {}): Field => ({ name, label: name[0]!.toUpperCase() + name.slice(1), type, required: false, ...over })
const t = (name: string, label: string, over: Partial<RecordType> = {}): RecordType => ({ name, label, description: '', kind: 'master', fields: [], revision: 1, ...over })
const link = (name: string, target: string) => f(name, 'Link', { target_record_type: target })
const money = (name: string, over: Partial<Field> = {}) => f(name, 'Money', { currency: 'USD', ...over })
/** A document with a total, a rollup of its payments (capped by the total) and live days and status. */
function billed(name: string, label: string, over: Partial<RecordType>, source: string, links: Field[]): RecordType {
  return t(name, label, {
    kind: 'document',
    ...over,
    fields: [
      ...links,
      money('total'),
      money('paid', { rollup: { source_record_type: source, link_field: name, measure_field: 'amount', cap_field: 'total' } }),
      f('days_to_due', 'Number', { live: true }),
      f('status', 'Enum', { live: true }),
    ],
  })
}
export type Domain = {
  name: string
  scope: string
  types: RecordType[]
  /** Scoped type names, in sidebar order. */
  sidebar: string[]
  /** Group labels, in sidebar order. */
  labels: string[]
  billed: string
  /** A scoped type that links to the scope type through one field. */
  linked: string
  /** A type with no path to the scope type. */
  shared: string
  /** The type that links to the billed type, and so has a parent link to prefill. */
  payment: string
}
export const eventDomain: Domain = {
  name: 'event business',
  scope: 'client',
  billed: 'sales_invoice',
  linked: 'event',
  shared: 'supplier',
  payment: 'payment',
  sidebar: ['sales_invoice', 'payment', 'event', 'guest'],
  labels: ['Money', 'Planning'],
  types: [
    t('client', 'Client', { scope_reach: 'self' }),
    t('event', 'Event', { scope_reach: 'scoped', group_label: 'Planning', fields: [link('client', 'client')], record_count: 4 }),
    t('guest', 'Guest', { scope_reach: 'scoped', group_label: 'Planning', fields: [link('event', 'event')], record_count: 120 }),
    billed('sales_invoice', 'Sales invoice', { scope_reach: 'scoped', group_label: 'Money', record_count: 6 }, 'payment', [link('client', 'client')]),
    t('payment', 'Payment', { scope_reach: 'scoped', group_label: 'Money', kind: 'document', fields: [link('sales_invoice', 'sales_invoice'), link('client', 'client'), money('amount')], record_count: 9 }),
    t('supplier', 'Supplier', { scope_reach: 'shared' }),
  ],
}
export const workshopDomain: Domain = {
  name: 'workshop',
  scope: 'customer',
  billed: 'bill',
  linked: 'job',
  shared: 'catalog',
  payment: 'payment',
  sidebar: ['bill', 'payment', 'bill_line', 'job', 'part'],
  labels: ['Money', 'Workshop'],
  types: [
    t('customer', 'Customer', { scope_reach: 'self' }),
    t('job', 'Job', { scope_reach: 'scoped', group_label: 'Workshop', fields: [link('customer', 'customer')], record_count: 2 }),
    t('part', 'Part', { scope_reach: 'scoped', group_label: 'Workshop', fields: [link('job', 'job')], record_count: 1 }),
    billed('bill', 'Bill', { scope_reach: 'scoped', group_label: 'Money', record_count: 1 }, 'payment', [link('customer', 'customer')]),
    t('bill_line', 'Bill line', { scope_reach: 'scoped', kind: 'child', parent_record_type: 'bill', fields: [f('what', 'Text')] }),
    t('payment', 'Payment', { scope_reach: 'scoped', group_label: 'Money', kind: 'document', fields: [link('bill', 'bill'), link('customer', 'customer'), money('amount')], record_count: 1 }),
    t('catalog', 'Catalog', { scope_reach: 'shared' }),
  ],
}
export const domains: Domain[] = [eventDomain, workshopDomain]
