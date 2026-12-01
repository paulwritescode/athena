// One small icon per field type for the context column's detail rows, so a
// date, a number and a link read differently at a glance.
import type { Component } from 'vue'
import { CalendarDays, Check, FileText, Hash, IdCard, ListChecks, Send, Smartphone, Type } from '@/icons'

export function fieldTypeIcon(type: string): Component {
  switch (type) {
    case 'Number': case 'Currency': case 'Money': case 'Quantity': return Hash
    case 'Date': return CalendarDays
    case 'Link': return IdCard
    case 'Checkbox': return Check
    case 'Enum': case 'Select': return ListChecks
    case 'Long text': return FileText
    case 'Email': return Send
    case 'Phone': return Smartphone
    default: return Type
  }
}

// The quiet tint per field type, a class from the tint tokens in theme.css.
export function fieldTypeTint(type: string): string {
  switch (type) {
    case 'Number': case 'Currency': case 'Money': case 'Quantity': return 'text-tint-teal'
    case 'Date': return 'text-tint-amber'
    case 'Link': return 'text-tint-blue'
    case 'Checkbox': return 'text-tint-green'
    case 'Enum': case 'Select': return 'text-tint-violet'
    case 'Email': case 'Phone': return 'text-tint-rose'
    default: return 'text-muted-foreground'
  }
}
