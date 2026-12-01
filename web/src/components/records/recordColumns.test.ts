// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import PrimaryCell from '@/components/PrimaryCell.vue'
import WorkspaceImage from '@/components/WorkspaceImage.vue'
import { combineRecordFilter, humanFields, looksLikeId, recordFieldHeader, recordFieldText, buildRecordColumns, recordImageValue, stockCellText, pageHasStock } from './recordColumns'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import type { Field } from '@/types'

function field(partial: Partial<Field> & { name: string }): Field {
  return { label: partial.name, type: 'Text', required: false, ...partial }
}

function record(values: Record<string, string | boolean>): RecordMessage {
  return {
    values: Object.fromEntries(Object.entries(values).map(([key, value]) => [
      key,
      typeof value === 'boolean'
        ? { kind: { case: 'boolValue', value } }
        : { kind: { case: 'stringValue', value } },
    ])),
  } as unknown as RecordMessage
}

const photoValue = { path: 'images/item-photo.png', hash: 'a'.repeat(64), altText: 'A wooden stool' }

function imageRecord(): RecordMessage {
  return { values: { photo: { kind: { case: 'imageValue', value: photoValue } } } } as unknown as RecordMessage
}

describe('recordFieldText', () => {
  it('reads text and yes/no', () => {
    expect(recordFieldText(field({ name: 'title' }), record({ title: 'Linen' }), {})).toBe('Linen')
    expect(recordFieldText(field({ name: 'done', type: 'Checkbox' }), record({ done: true }), {})).toBe('Yes')
    expect(recordFieldText(field({ name: 'done', type: 'Checkbox' }), record({ done: false }), {})).toBe('No')
  })

  it('labels enum values and hides unknown links', () => {
    const color = field({ name: 'color', type: 'Enum', values: [{ value: 'r', label: 'Red' }] })
    expect(recordFieldText(color, record({ color: 'r' }), {})).toBe('Red')
    expect(recordFieldText(color, record({ color: 'zz' }), {})).toBe('zz')
    const owner = field({ name: 'owner', type: 'Link', target_record_type: 'customer' })
    expect(recordFieldText(owner, record({ owner: 'c1' }), { c1: 'Acme' })).toBe('Acme')
    expect(recordFieldText(owner, record({ owner: 'c9' }), {})).toBe('')
  })

  it('stays empty without a value', () => {
    expect(recordFieldText(field({ name: 'title' }), record({}), {})).toBe('')
  })

  it('reads the alt text of an image value', () => {
    const photo = field({ name: 'photo', type: 'Image' })
    expect(recordFieldText(photo, imageRecord(), {})).toBe('A wooden stool')
    expect(recordFieldText(photo, record({}), {})).toBe('')
  })
})

describe('recordImageValue', () => {
  const photo = field({ name: 'photo', type: 'Image' })

  it('reads the reference behind a cell', () => {
    expect(recordImageValue(photo, imageRecord())).toEqual(photoValue)
  })

  it('stays null without a value', () => {
    expect(recordImageValue(photo, record({}))).toBeNull()
  })
})

describe('recordFieldHeader', () => {
  it('carries the currency and unit', () => {
    expect(recordFieldHeader(field({ name: 'price', label: 'Price', type: 'Money', currency: 'USD' }))).toBe('Price (USD)')
    expect(recordFieldHeader(field({ name: 'qty', label: 'Qty', type: 'Quantity', uom: 'kg' }))).toBe('Qty (kg)')
    expect(recordFieldHeader(field({ name: 'title', label: 'Title' }))).toBe('Title')
  })
})

describe('combineRecordFilter', () => {
  it('passes each side through alone', () => {
    expect(combineRecordFilter('', [])).toBe('')
    expect(combineRecordFilter('doc.total > 1', [])).toBe('(doc.total > 1)')
    expect(combineRecordFilter('', [1])).toBe('(doc.docstate == 1)')
  })

  it('ands the search with the states', () => {
    expect(combineRecordFilter('doc.total > 1', [1])).toBe('(doc.total > 1) && (doc.docstate == 1)')
    expect(combineRecordFilter('', [0, 2])).toBe('(doc.docstate == 0 || doc.docstate == 2)')
    expect(combineRecordFilter('  ', [1, 1])).toBe('(doc.docstate == 1)')
  })
})

describe('buildRecordColumns', () => {
  const fields = [field({ name: 'title' }), field({ name: 'amount', type: 'Number' }), field({ name: 'note' }), field({ name: 'extra' })]
  const base = { fields, submittable: false, linkLabels: {}, updatedLine: () => 'Today' }

  it('leads with status for submittable types', () => {
    const ids = buildRecordColumns({ ...base, submittable: true }).map((column) => column.id)
    expect(ids).toEqual(['docstate', 'title', 'amount', 'note', 'extra'])
  })

  it('orders phone columns by priority and drops none', () => {
    const columns = buildRecordColumns({ ...base, submittable: true })
    const priorities = columns.map((column) => (column.meta as { priority?: number } | undefined)?.priority)
    expect(priorities).toEqual([1, 0, 2, undefined, undefined])
    expect(columns).toHaveLength(5)
  })
  it('right-aligns numbers and centers checkboxes', () => {
    const columns = buildRecordColumns({ ...base, fields: [field({ name: 'amount', type: 'Number' }), field({ name: 'done', type: 'Checkbox' })] })
    const metas = columns.map((column) => column.meta as { numeric?: boolean; center?: boolean })
    expect(metas[0]?.numeric).toBe(true)
    expect(metas[1]?.center).toBe(true)
  })

  it('right-aligns money, leaves text dates and images left', () => {
    const columns = buildRecordColumns({ ...base, fields: [
      field({ name: 'price', type: 'Money' }),
      field({ name: 'title', type: 'Text' }),
      field({ name: 'due', type: 'Date' }),
      field({ name: 'photo', type: 'Image' }),
    ] })
    const metas = columns.map((column) => column.meta as { numeric?: boolean; center?: boolean })
    expect(metas[0]).toMatchObject({ numeric: true })
    for (const meta of metas.slice(1)) expect(meta).toMatchObject({ numeric: false, center: false })
  })

  it('heads every column with its field label', () => {
    const columns = buildRecordColumns({ ...base, fields: [
      field({ name: 'photo', label: 'Image', type: 'Image' }),
      field({ name: 'title', label: 'Title' }),
    ] })
    expect(columns.map((column) => column.header)).toEqual(['Image', 'Title'])
  })

  it('appends stock columns only with balances', () => {
    const plain = buildRecordColumns({ ...base, fields: [field({ name: 'title' })] })
    expect(plain.map((column) => column.id)).toEqual(['title'])
    const balances = { r1: { onHand: '90', available: '70' } }
    const stocked = buildRecordColumns({ ...base, fields: [field({ name: 'title' })], stockBalances: balances })
    expect(stocked.map((column) => column.id)).toEqual(['title', 'stock-on-hand', 'stock-available'])
    expect(stocked.map((column) => column.header)).toEqual(['title', 'On hand', 'Available'])
    const row = { id: 'r1' } as unknown as RecordMessage
    expect(stockCellText(balances, row, 'onHand')).toBe('90')
    expect(stockCellText(balances, row, 'available')).toBe('70')
    const missing = { id: 'r9' } as unknown as RecordMessage
    expect(stockCellText(balances, missing, 'onHand')).toBe('')
    expect(stockCellText(undefined, row, 'onHand')).toBe('')
  })

  it('shows stock columns only when a row on the page has a bin', () => {
    const rows = [{ id: 'r1' }, { id: 'r2' }] as unknown as RecordMessage[]
    expect(pageHasStock(undefined, rows)).toBe(false)
    expect(pageHasStock({}, rows)).toBe(false)
    expect(pageHasStock({ r1: { onHand: '0', available: '0', bins: 0 }, r2: { onHand: '0', available: '0', bins: 0 } }, rows)).toBe(false)
    expect(pageHasStock({ r2: { onHand: '4', available: '4', bins: 1 } }, rows)).toBe(true)
    expect(pageHasStock({ r9: { onHand: '4', available: '4', bins: 1 } }, rows)).toBe(false)
    expect(stockCellText({ r1: { onHand: '0', available: '0', bins: 0 } }, rows[0]!, 'onHand')).toBe('0')
  })
  it('picks the label field as primary, else the first field', () => {
    const render = (columns: ReturnType<typeof buildRecordColumns>, id: string) => {
      const column = columns.find((item) => item.id === id)
      const cell = column?.cell as unknown as (ctx: { row: { original: RecordMessage } }) => { type: unknown }
      return cell({ row: { original: record({ title: 'T', note: 'N' }) } }).type
    }
    const primary = buildRecordColumns({ ...base, primaryField: 'note' })
    expect(primary.map((column) => column.id)).toEqual(['title', 'amount', 'note', 'extra'])
    expect(render(primary, 'note')).toBe(PrimaryCell)
    expect(render(primary, 'title')).toBe('span')
    const missing = buildRecordColumns({ ...base, primaryField: 'gone' })
    expect(render(missing, 'title')).toBe(PrimaryCell)
  })

  it('never sorts: server pages arrive in API order', () => {
    for (const column of buildRecordColumns({ ...base, submittable: true })) {
      expect(column.enableSorting).toBe(false)
    }
  })

  it('renders image cells as thumbnails with the alt text behind them', () => {
    const columns = buildRecordColumns({ fields: [field({ name: 'title' }), field({ name: 'photo', type: 'Image' })], submittable: false, linkLabels: {}, updatedLine: () => 'Today' })
    const photo = columns.find((column) => column.id === 'photo')
    expect(photo?.size).toBe(120)
    const cell = photo?.cell as unknown as (ctx: { row: { original: RecordMessage } }) => { type: unknown; props: Record<string, unknown> }
    const filled = cell({ row: { original: imageRecord() } })
    expect(filled.type).toBe(WorkspaceImage)
    expect(filled.props).toMatchObject({ path: 'images/item-photo.png', thumbnail: true, alt: 'A wooden stool', title: 'A wooden stool' })
    const empty = cell({ row: { original: record({}) } })
    expect(empty.type).toBe('span')
  })

  it('tiles a primary image column with its thumbnail', () => {
    const columns = buildRecordColumns({ fields: [field({ name: 'photo', type: 'Image' })], submittable: false, linkLabels: {}, updatedLine: () => 'Today' })
    const cell = columns[0]?.cell as unknown as (ctx: { row: { original: RecordMessage } }) => { type: unknown; props: Record<string, unknown> }
    const filled = cell({ row: { original: imageRecord() } })
    expect(filled.type).toBe(PrimaryCell)
    expect(filled.props).toMatchObject({ title: 'A wooden stool', image: 'images/item-photo.png', imageAlt: 'A wooden stool' })
    const empty = cell({ row: { original: record({}) } })
    expect(empty.props).toMatchObject({ title: 'Untitled' })
    expect(empty.props).not.toHaveProperty('image')
  })
})

describe('human-first columns', () => {
  const uuid = '01a22861-6291-73e8-9686-a894da252a60'
  const link = (name: string): Field => field({ name, type: 'Link', target_record_type: 'x' })
  const row = (values: Record<string, string>) => ({ values: Object.fromEntries(Object.entries(values).map(([key, value]) => [key, { kind: { case: 'stringValue', value } }])) }) as unknown as RecordMessage

  it('recognises record ids and nothing else', () => {
    expect(looksLikeId(uuid)).toBe(true)
    expect(looksLikeId(` ${uuid.toUpperCase()} `)).toBe(true)
    expect(looksLikeId('Wanjiru Kariuki')).toBe(false)
    expect(looksLikeId('')).toBe(false)
  })
  it('never shows an id as a Link value', () => {
    const f = link('invitation')
    expect(recordFieldText(f, row({ invitation: 'a' }), { a: uuid })).toBe('')
    expect(recordFieldText(f, row({ invitation: 'a' }), { a: 'Wanjiru' })).toBe('Wanjiru')
  })
  it('drops a Link column that only resolves to ids, once resolved', () => {
    const invitation = link('invitation')
    const guest = link('guest')
    const rows = [row({ invitation: 'a', guest: 'g1' }), row({ invitation: 'b', guest: 'g2' })]
    const labels = { a: uuid, b: uuid, g1: 'Wanjiru', g2: 'Juma' }
    expect(humanFields([invitation, guest], rows, labels).map((f) => f.name)).toEqual(['guest'])
    // Still resolving: nothing is dropped yet.
    expect(humanFields([invitation, guest], rows, { g1: 'Wanjiru', g2: 'Juma' }).map((f) => f.name)).toEqual(['invitation', 'guest'])
    // No rows, no judgement.
    expect(humanFields([invitation, guest], [], {}).map((f) => f.name)).toEqual(['invitation', 'guest'])
  })
})
