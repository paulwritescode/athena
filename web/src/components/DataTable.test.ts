// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, nextTick, type Component } from 'vue'
import DataTable from './DataTable.vue'

Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: () => ({
    matches: false,
    media: '',
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: () => {},
    removeListener: () => {},
    dispatchEvent: () => false,
    onchange: null,
  }),
})

const mounted: { unmount: () => void; el: HTMLElement }[] = []

afterEach(() => {
  for (const m of mounted.splice(0)) {
    m.unmount()
    m.el.remove()
  }
  document.body.innerHTML = ''
})

async function mountTable(props: Record<string, unknown>): Promise<HTMLElement> {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const app = createApp(DataTable as Component, {
    columns: [{ accessorKey: 'name', header: 'Name' }],
    data: [],
    ...props,
  })
  app.mount(el)
  mounted.push({ unmount: () => app.unmount(), el })
  await nextTick()
  return el
}

describe('table search wiring', () => {
  it('derives the placeholder from the scope', async () => {
    const el = await mountTable({ searchScope: 'Diet concern' })
    expect(el.querySelector('input')?.getAttribute('placeholder')).toBe('Find diet concerns…')
  })

  it('prefers an explicit placeholder over the scope', async () => {
    const el = await mountTable({ searchScope: 'Diet concern', searchPlaceholder: 'Find things…' })
    expect(el.querySelector('input')?.getAttribute('placeholder')).toBe('Find things…')
  })

  it('shows no search box without a placeholder or scope', async () => {
    const el = await mountTable({})
    expect(el.querySelector('input')).toBeNull()
  })
})
describe('search suggestions', () => {
  it('offers matching cell values while typing and fills the query on pick', async () => {
    const el = await mountTable({
      data: [{ name: 'Chicken feed' }, { name: 'Cows' }, { name: 'Church' }],
      searchPlaceholder: 'Find things…',
      search: '',
    })
    const input = el.querySelector('input') as HTMLInputElement
    input.dispatchEvent(new Event('focus'))
    input.value = 'ch'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    const options = [...el.querySelectorAll('[role="option"]')].map((node) => node.textContent)
    expect(options).toEqual(['Chicken feed', 'Church'])
  })
})
describe('total row and keyboard', () => {
  const rows = [
    { id: 'a', name: 'Alpha', amount: '10.10' },
    { id: 'b', name: 'Beta', amount: '20.20' },
    { id: 'c', name: 'Gamma', amount: '0.01' },
  ]
  const columns = [
    { accessorKey: 'name', header: 'Name' },
    { accessorKey: 'amount', header: 'Amount', meta: { numeric: true, total: true } },
  ]
  it('sums the marked columns in exact decimals', async () => {
    const el = await mountTable({ columns, data: rows, getRowId: (row: { id: string }) => row.id })
    const total = el.querySelector('[data-total-row]')
    expect(total?.textContent).toContain('Total on this page')
    expect(total?.textContent).toContain('30.31')
  })
  it('shows no total row when no column asks for one', async () => {
    const el = await mountTable({ columns: [{ accessorKey: 'name', header: 'Name' }], data: rows, getRowId: (row: { id: string }) => row.id })
    expect(el.querySelector('[data-total-row]')).toBeNull()
  })
  it('moves focus between rows with the arrow keys', async () => {
    const el = await mountTable({ columns, data: rows, clickable: true, getRowId: (row: { id: string }) => row.id })
    const body = [...el.querySelectorAll<HTMLElement>('tbody > tr[data-row-id]')]
    expect(body).toHaveLength(3)
    body[0]!.focus()
    body[0]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    expect(document.activeElement).toBe(body[1])
    body[1]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'End', bubbles: true }))
    expect(document.activeElement).toBe(body[2])
    body[2]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }))
    expect(document.activeElement).toBe(body[1])
  })
})
describe('expandable rows', () => {
  const rows = [{ id: 'a', name: 'Alpha' }, { id: 'b', name: 'Beta' }]
  it('opens a row to show its related rows and closes it again', async () => {
    const el = document.createElement('div')
    document.body.appendChild(el)
    const app = createApp({
      components: { DataTable },
      template: `<DataTable :columns="[{ accessorKey: 'name', header: 'Name' }]" :data="rows" :get-row-id="(r) => r.id" expandable><template #expanded="{ row }"><p class="kids">Children of {{ row.name }}</p></template></DataTable>`,
      data: () => ({ rows }),
    })
    app.mount(el)
    mounted.push({ unmount: () => app.unmount(), el })
    await nextTick()
    expect(el.querySelector('.kids')).toBeNull()
    const toggle = el.querySelector<HTMLButtonElement>('tbody tr[data-row-id="a"] button[aria-expanded]')
    expect(toggle?.getAttribute('aria-expanded')).toBe('false')
    toggle!.click()
    await nextTick()
    expect(el.querySelector('.kids')?.textContent).toBe('Children of Alpha')
    expect(el.querySelectorAll('.kids')).toHaveLength(1)
    el.querySelector<HTMLButtonElement>('tbody tr[data-row-id="a"] button[aria-expanded]')!.click()
    await nextTick()
    expect(el.querySelector('.kids')).toBeNull()
  })
  it('shows no toggle unless the table is expandable', async () => {
    const el = await mountTable({ columns: [{ accessorKey: 'name', header: 'Name' }], data: rows, getRowId: (row: { id: string }) => row.id })
    expect(el.querySelector('tbody button[aria-expanded]')).toBeNull()
  })
})
describe('phone layout', () => {
  it('keeps one header row and every column value, ordered by priority, with the first column pinned', async () => {
    const original = Object.getOwnPropertyDescriptor(window, 'matchMedia')!
    Object.defineProperty(window, 'matchMedia', { configurable: true, value: (query: string) => ({ matches: query.includes('639'), media: query, addEventListener: () => {}, removeEventListener: () => {}, addListener: () => {}, removeListener: () => {}, dispatchEvent: () => false, onchange: null }) })
    try {
      const columns = [
        { accessorKey: 'note', header: 'Note' },
        { accessorKey: 'amount', header: 'Amount', meta: { numeric: true, priority: 2 } },
        { accessorKey: 'name', header: 'Name', meta: { priority: 0 } },
        { accessorKey: 'extra', header: 'Extra' },
      ]
      const data = [{ id: 'a', name: 'Alpha', amount: '10', note: 'n1', extra: 'x1' }, { id: 'b', name: 'Beta', amount: '20', note: 'n2', extra: 'x2' }]
      const el = await mountTable({ columns, data, getRowId: (row: { id: string }) => row.id })
      expect(el.querySelectorAll('thead tr')).toHaveLength(1)
      expect(el.querySelector('.datatable-stacked')).toBeNull()
      const headers = [...el.querySelectorAll('thead th:not(.datatable-rownum-cell)')].map((th) => th.textContent?.trim())
      expect(headers.slice(0, 4)).toEqual(['Name', 'Amount', 'Note', 'Extra'])
      const first = el.querySelector('tbody tr')!
      expect([...first.querySelectorAll('td[data-cell="data"]')].map((td) => td.textContent?.trim())).toEqual(['Alpha', '10', 'n1', 'x1'])
      expect(first.querySelector('td[data-pinned="true"]')?.textContent?.trim()).toBe('Alpha')
      expect(el.querySelector('th[data-pinned="true"]')?.textContent?.trim()).toBe('Name')
    } finally {
      Object.defineProperty(window, 'matchMedia', original)
    }
  })
})
