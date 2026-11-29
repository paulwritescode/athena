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
