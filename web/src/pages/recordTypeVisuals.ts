// The icon and quiet tint a Record Type carries in navigation, tables and
// headers. A Record Type is recognised by the words in its key and label
// (invoice, guest, menu, stock, venue, ...); one that matches nothing falls back
// to the icon of its kind. First match wins, so specific rules come first.
import type { Component } from 'vue'
import {
  Armchair, Banknote, Boxes, Building2, CalendarClock, CalendarDays, CarFront, ChefHat, FileText, Handshake, IdCard, Landmark, Layers,
  ListOrdered, Mail, MailCheck, MapPin, Package, PackageCheck, Percent, Receipt, ReceiptText, ShoppingCart, SlidersHorizontal, Store, Tag,
  UserRound, Users, UtensilsCrossed, Wallet, Wheat,
} from '@/icons'
import type { RecordType } from '@/types'

type Domain = 'money' | 'people' | 'food' | 'stock' | 'events'
type Rule = { words: string[]; icon: Component; domain: Domain }

const rules: Rule[] = [
  { words: ['goods', 'receipt'], icon: PackageCheck, domain: 'stock' },
  { words: ['stock', 'issue'], icon: Boxes, domain: 'stock' },
  { words: ['invoice'], icon: ReceiptText, domain: 'money' },
  { words: ['credit', 'note'], icon: ReceiptText, domain: 'money' },
  { words: ['receipt'], icon: Receipt, domain: 'money' },
  { words: ['payment'], icon: Banknote, domain: 'money' },
  { words: ['order'], icon: ShoppingCart, domain: 'money' },
  { words: ['bill'], icon: Receipt, domain: 'money' },
  { words: ['expense'], icon: Receipt, domain: 'money' },
  { words: ['tax'], icon: Percent, domain: 'money' },
  { words: ['price'], icon: Tag, domain: 'money' },
  { words: ['budget'], icon: Wallet, domain: 'money' },
  { words: ['account'], icon: Landmark, domain: 'money' },
  { words: ['booking'], icon: CalendarClock, domain: 'events' },
  { words: ['rental'], icon: Armchair, domain: 'stock' },
  { words: ['caterer'], icon: ChefHat, domain: 'food' },
  { words: ['recipe'], icon: ChefHat, domain: 'food' },
  { words: ['dietary'], icon: Wheat, domain: 'food' },
  { words: ['ingredient'], icon: Wheat, domain: 'food' },
  { words: ['dish'], icon: UtensilsCrossed, domain: 'food' },
  { words: ['menu'], icon: UtensilsCrossed, domain: 'food' },
  { words: ['meal'], icon: UtensilsCrossed, domain: 'food' },
  { words: ['stock'], icon: Boxes, domain: 'stock' },
  { words: ['inventory'], icon: Boxes, domain: 'stock' },
  { words: ['warehouse'], icon: Boxes, domain: 'stock' },
  { words: ['product'], icon: Package, domain: 'stock' },
  { words: ['item'], icon: Package, domain: 'stock' },
  { words: ['rsvp'], icon: MailCheck, domain: 'events' },
  { words: ['invitation'], icon: Mail, domain: 'events' },
  { words: ['parking'], icon: CarFront, domain: 'events' },
  { words: ['seat'], icon: Armchair, domain: 'events' },
  { words: ['seating'], icon: Armchair, domain: 'events' },
  { words: ['schedule'], icon: CalendarClock, domain: 'events' },
  { words: ['event'], icon: CalendarDays, domain: 'events' },
  { words: ['venue'], icon: MapPin, domain: 'events' },
  { words: ['location'], icon: MapPin, domain: 'events' },
  { words: ['branch'], icon: MapPin, domain: 'events' },
  { words: ['room'], icon: MapPin, domain: 'events' },
  { words: ['supplier'], icon: Store, domain: 'people' },
  { words: ['vendor'], icon: Handshake, domain: 'people' },
  { words: ['client'], icon: Building2, domain: 'people' },
  { words: ['customer'], icon: Building2, domain: 'people' },
  { words: ['employee'], icon: UserRound, domain: 'people' },
  { words: ['staff'], icon: UserRound, domain: 'people' },
  { words: ['guest'], icon: Users, domain: 'people' },
  { words: ['attendee'], icon: Users, domain: 'people' },
  { words: ['member'], icon: Users, domain: 'people' },
  { words: ['student'], icon: Users, domain: 'people' },
  { words: ['contact'], icon: Users, domain: 'people' },
  { words: ['person'], icon: UserRound, domain: 'people' },
  { words: ['people'], icon: Users, domain: 'people' },
]

const domainTints: Record<Domain, string> = {
  money: 'green',
  people: 'blue',
  food: 'amber',
  stock: 'teal',
  events: 'violet',
}

// "Invoices" matches "invoice": a trailing s on a longer word is dropped.
function words(type: Pick<RecordType, 'name' | 'label'>): Set<string> {
  const raw = [...type.name.toLowerCase().split('_'), ...type.label.toLowerCase().split(/[^a-z0-9]+/)].filter(Boolean)
  return new Set(raw.flatMap((word) => (word.length > 3 && word.endsWith('s') ? [word, word.slice(0, -1)] : [word])))
}

const kindIcons: Record<RecordType['kind'], Component> = { master: IdCard, document: FileText, child: Layers, setting: SlidersHorizontal }
const kindTints: Record<RecordType['kind'], string> = { master: 'teal', document: 'blue', child: 'violet', setting: 'amber' }

type Visual = { icon: Component; tint: string }
/** The icon and tint name (teal, blue, ...) for a Record Type. */
export function recordTypeVisual(type: Pick<RecordType, 'name' | 'label' | 'kind'>): Visual {
  const present = words(type)
  // Lines under a document read as lines, apart from the document's own icon:
  // an ordered list, in the child's violet.
  if (type.kind === 'child' && present.has('line')) return { icon: ListOrdered, tint: kindTints.child }
  const rule = rules.find((candidate) => candidate.words.every((word) => present.has(word)))
  if (rule) return { icon: rule.icon, tint: domainTints[rule.domain] }
  return { icon: kindIcons[type.kind] ?? FileText, tint: kindTints[type.kind] ?? 'blue' }
}
