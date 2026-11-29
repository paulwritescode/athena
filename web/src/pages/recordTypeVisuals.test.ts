import { describe, expect, it } from 'vitest'
import { FileText, IdCard, Layers, ListOrdered, ReceiptText, PackageCheck, Banknote, Users, UtensilsCrossed, MapPin, Boxes, CalendarDays, MailCheck, Handshake } from '@/icons'
import { recordTypeVisual } from './recordTypeVisuals'
import type { RecordType } from '@/types'

const type = (name: string, label: string, kind: RecordType['kind'] = 'master') => ({ name, label, kind })

describe('Record Type icons', () => {
  it('gives invoicing its own icons', () => {
    expect(recordTypeVisual(type('sales_invoice', 'Sales invoice', 'document'))).toMatchObject({ icon: ReceiptText, tint: 'green' })
    expect(recordTypeVisual(type('purchase_invoice', 'Purchase invoice', 'document')).icon).toBe(ReceiptText)
    expect(recordTypeVisual(type('payment', 'Payment', 'document'))).toMatchObject({ icon: Banknote, tint: 'green' })
    expect(recordTypeVisual(type('goods_receipt', 'Goods receipt', 'document'))).toMatchObject({ icon: PackageCheck, tint: 'teal' })
  })
  it('recognises people, food, places, stock and events by their words', () => {
    expect(recordTypeVisual(type('guest', 'Guest')).icon).toBe(Users)
    expect(recordTypeVisual(type('dish', 'Dish')).icon).toBe(UtensilsCrossed)
    expect(recordTypeVisual(type('venue', 'Venue')).icon).toBe(MapPin)
    expect(recordTypeVisual(type('stock_issue', 'Stock issue to event', 'document')).icon).toBe(Boxes)
    expect(recordTypeVisual(type('event', 'Event')).icon).toBe(CalendarDays)
    expect(recordTypeVisual(type('rsvp', 'RSVP', 'document')).icon).toBe(MailCheck)
    expect(recordTypeVisual(type('vendor', 'Vendor')).icon).toBe(Handshake)
  })
  it('matches plurals and labels as well as keys', () => {
    expect(recordTypeVisual(type('x1', 'Sales invoices', 'document')).icon).toBe(ReceiptText)
    expect(recordTypeVisual(type('x2', 'Our guests')).icon).toBe(Users)
  })
  it('puts lines under a document in the ordered-list icon and falls back to the kind', () => {
    expect(recordTypeVisual(type('seat_line', 'Seat line', 'child')).icon).toBe(ListOrdered)
    expect(recordTypeVisual(type('thing', 'Thing', 'master')).icon).toBe(IdCard)
    expect(recordTypeVisual(type('thing', 'Thing', 'document')).icon).toBe(FileText)
    expect(recordTypeVisual(type('thing', 'Thing', 'child')).icon).toBe(Layers)
  })
})
