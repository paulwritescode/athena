// Record columns for the Records table: one TanStack definition per field,
// a Status badge for submittable Record Types, and the primary column (the
// label field, else the first field) as a PrimaryCell with the update time
// below. Link cells show the linked Record's label, never its ID; Image
// cells show the server thumbnail with the alt text as its tooltip. Pure
// except for the cell renderers, so the suite pins the text and shape.
import { h } from 'vue'
import PrimaryCell from '@/components/PrimaryCell.vue'
import RecordHoverCard from '@/components/records/RecordHoverCard.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import WorkspaceImage from '@/components/WorkspaceImage.vue'
import type { ImageFieldValue } from '@/fieldRules'
import type { DataTableColumn } from '@/components/dataTableFeatures'
import type { DataTableColumnMeta } from '@/components/DataTable.vue'
import { gloss } from '@/copy/glossary'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import type { Field } from '@/types'

const stateKeys = ['draft', 'submitted', 'cancelled'] as const
export const stateLabels = stateKeys.map((key) => gloss(key).label)

// Starting widths in pixels by field type; people can drag any column wider.
const defaultWidths: Record<string, number> = {
  'Long text': 320, Email: 240, Text: 200, Select: 160, Link: 200, Phone: 160,
  Date: 140, Number: 130, Currency: 130, Money: 150, Quantity: 150, Enum: 160, Checkbox: 110, Image: 120,
}
const alignRight = new Set(['Number', 'Currency', 'Money', 'Quantity'])

// People read names, not identifiers. A Record ID (a UUID) is never shown as a
// value: Link cells that can only resolve to one show nothing, and a column
// that holds nothing else drops out of the table (it stays reachable from the
// record itself).
const idPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
export function looksLikeId(text: string): boolean {
  return idPattern.test(text.trim())
}
export function recordFieldText(field: Field, record: RecordMessage, linkLabels: Record<string, string>): string {
  const kind = record.values[field.name]?.kind
  if (kind?.case === 'boolValue') return kind.value ? 'Yes' : 'No'
  if (kind?.case === 'imageValue') return kind.value.altText
  if (kind?.case !== 'stringValue') return ''
  if (field.type === 'Enum') return field.values?.find((choice) => choice.value === kind.value)?.label ?? kind.value
  if (field.type === 'Link') {
    const label = linkLabels[kind.value] ?? ''
    return looksLikeId(label) ? '' : label
  }
  return kind.value
}

/**
 * The fields worth a column on this page: a Link field whose every linked
 * Record resolved to an ID (it has no human label) is left out. Fields still
 * resolving stay in, so columns do not flicker while labels load.
 */
export function humanFields(fields: Field[], records: RecordMessage[], linkLabels: Record<string, string>): Field[] {
  return fields.filter((field) => {
    if (field.type !== 'Link') return true
    const ids = records.flatMap((record) => {
      const kind = record.values[field.name]?.kind
      return kind?.case === 'stringValue' && kind.value !== '' ? [kind.value] : []
    })
    if (ids.length === 0) return true
    const resolved = ids.filter((id) => linkLabels[id] !== undefined)
    if (resolved.length < ids.length) return true
    return !resolved.every((id) => looksLikeId(linkLabels[id] ?? ''))
  })
}
/** The image value behind a cell, or null when the field holds none. */
export function recordImageValue(field: Field, record: RecordMessage): ImageFieldValue | null {
  const kind = record.values[field.name]?.kind
  return kind?.case === 'imageValue' ? { path: kind.value.path, hash: kind.value.hash, altText: kind.value.altText } : null
}

export function recordFieldHeader(field: Field): string {
  if (field.type === 'Money' && field.currency) return `${field.label} (${field.currency})`
  if (field.type === 'Quantity' && field.uom) return `${field.label} (${field.uom})`
  return field.label
}

// The Status filter and the search box combine into one server filter: the
// user's expression and the chosen states, each parenthesized. Empty in,
// empty out.
export function combineRecordFilter(userFilter: string, docstates: number[]): string {
  const parts: string[] = []
  const expression = userFilter.trim()
  if (expression) parts.push(`(${expression})`)
  const states = [...new Set(docstates)].sort()
  if (states.length === 1) parts.push(`(doc.docstate == ${states[0]})`)
  else if (states.length > 1) parts.push(`(${states.map((state) => `doc.docstate == ${state}`).join(' || ')})`)
  return parts.join(' && ')
}

export type StockBalance = { onHand: string; available: string; bins?: number }

// stockCellText reads one stock total for a row, empty when the Record
// holds no stock or its balances are still loading.
export function stockCellText(balances: Record<string, StockBalance> | undefined, record: RecordMessage, key: 'onHand' | 'available'): string {
  return balances?.[record.id]?.[key] ?? ''
}

// pageHasStock is true when at least one Record on the page holds a bin, so
// a list of a Record Type that is not stocked never shows empty stock columns.
export function pageHasStock(balances: Record<string, StockBalance> | undefined, records: RecordMessage[]): boolean {
  return records.some((record) => (balances?.[record.id]?.bins ?? 0) > 0)
}

export type RecordColumnsInput = {
  fields: Field[]
  submittable: boolean
  linkLabels: Record<string, string>
  primaryField?: string
  updatedLine: (record: RecordMessage) => string
  stockBalances?: Record<string, StockBalance>
}

export function buildRecordColumns(input: RecordColumnsInput): DataTableColumn<RecordMessage>[] {
  const primary = input.fields.some((field) => field.name === input.primaryField)
    ? (input.primaryField as string)
    : (input.fields[0]?.name ?? '')
  const columns: DataTableColumn<RecordMessage>[] = []
  if (input.submittable) {
    columns.push({
      id: 'docstate',
      header: 'Status',
      accessorFn: (record) => stateLabels[record.docstate] ?? '',
      cell: ({ row }) => h(StatusBadge, { status: stateKeys[row.original.docstate] ?? '', label: stateLabels[row.original.docstate] ?? '' }),
      meta: { label: 'Status', priority: 1 },
      size: 130,
      minSize: 80,
      maxSize: 300,
      enableSorting: false,
    })
  }
  let keyFigure = ''
  for (const field of input.fields) {
    if (!keyFigure && field.name !== primary && (alignRight.has(field.type) || field.type === 'Date')) keyFigure = field.name
  }
  for (const field of input.fields) {
    const header = recordFieldHeader(field)
    const meta: DataTableColumnMeta = {
      label: field.label,
      numeric: alignRight.has(field.type),
      total: alignRight.has(field.type),
      center: field.type === 'Checkbox',
      ...(field.name === primary ? { priority: 0 } : field.name === keyFigure ? { priority: 2 } : {}),
    }
    if (field.name === primary) {
      columns.push({
        id: field.name,
        header,
        accessorFn: (record) => recordFieldText(field, record, input.linkLabels),
        cell: ({ row }) => {
          const image = field.type === 'Image' ? recordImageValue(field, row.original) : null
          return h(PrimaryCell, {
            title: recordFieldText(field, row.original, input.linkLabels) || 'Untitled',
            subtitle: input.updatedLine(row.original),
            ...(image ? { image: image.path, imageAlt: image.altText } : {}),
          })
        },
        meta,
        size: defaultWidths[field.type] ?? 180,
        minSize: 80,
        maxSize: 900,
        enableSorting: false,
      })
    } else if (field.type === 'Image') {
      columns.push({
        id: field.name,
        header,
        accessorFn: (record) => recordFieldText(field, record, input.linkLabels),
        cell: ({ row }) => {
          const image = recordImageValue(field, row.original)
          if (!image) return h('span')
          return h(WorkspaceImage, { path: image.path, thumbnail: true, alt: image.altText, title: image.altText, class: 'table-thumbnail' })
        },
        meta,
        size: defaultWidths[field.type] ?? 180,
        minSize: 80,
        maxSize: 900,
        enableSorting: false,
      })
    } else {
      columns.push({
        id: field.name,
        header,
        accessorFn: (record) => recordFieldText(field, record, input.linkLabels),
        cell: ({ row }) => {
          const text = recordFieldText(field, row.original, input.linkLabels)
          const linked = row.original.values[field.name]?.kind
          if (text && field.type === 'Link' && field.target_record_type && linked?.case === 'stringValue' && linked.value) {
            return h(RecordHoverCard, { recordTypeKey: field.target_record_type, recordId: linked.value, text })
          }
          return h('span', { title: text || undefined }, text)
        },
        meta,
        size: defaultWidths[field.type] ?? 180,
        minSize: 80,
        maxSize: 900,
        enableSorting: false,
      })
    }
  }
  if (input.stockBalances) {
    const balances = input.stockBalances
    columns.push({
      id: 'stock-on-hand',
      header: 'On hand',
      accessorFn: (record) => stockCellText(balances, record, 'onHand'),
      meta: { label: 'On hand', numeric: true },
      size: 120,
      minSize: 80,
      maxSize: 300,
      enableSorting: false,
    })
    columns.push({
      id: 'stock-available',
      header: 'Available',
      accessorFn: (record) => stockCellText(balances, record, 'available'),
      meta: { label: 'Available', numeric: true },
      size: 120,
      minSize: 80,
      maxSize: 300,
      enableSorting: false,
    })
  }
  return columns
}
