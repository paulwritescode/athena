// The words on the scope chip and the page chips, in one place so View mode
// says the scope type's own name ("Event: All") and never "Scope".
import { pluralScope } from '@/components/dataTableSearch'
export type ChipPhrases = {
  type: string
  value: string
  viewing: string
  all: string
  plural: string
  search: string
  none: string
  aria: string
  hint: string
}
export function chipPhrases(typeLabel: string, pickLabel: string, inHub: boolean): ChipPhrases {
  const type = typeLabel.trim() || 'Viewing'
  const lower = typeLabel.trim().toLowerCase() || 'records'
  const value = pickLabel || 'All'
  const many = pluralScope(typeLabel) || 'records'
  const lock = inHub ? ` You are on the page of ${pickLabel}. Choosing another opens its page.` : ''
  return {
    type,
    value,
    viewing: typeLabel.trim() ? `Viewing ${many}` : 'Viewing',
    all: `All ${many}`,
    plural: typeLabel.trim() || 'Records',
    search: `Find ${typeLabel.trim() ? `a ${lower}` : 'one'}`,
    none: 'No match.',
    aria: `${type}: ${value}. Change what you are viewing.${lock}`,
    hint: inHub ? `Showing ${pickLabel}'s page` : `Choose ${typeLabel.trim() ? `a ${lower}` : 'one'} to narrow what you see`,
  }
}
// The page chip: said only while one Record is chosen.
export function filterChipText(typeLabel: string, pickLabel: string, shared: boolean, total: number | null): string {
  if (!pickLabel) return ''
  if (shared) return `Not narrowed by ${pickLabel}: showing all${total === null ? '' : ` ${total.toLocaleString('en-US')}`}`
  return `Showing ${pickLabel} only`
}
