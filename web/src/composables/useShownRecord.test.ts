// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import ContextPanel from '@/components/shell/ContextPanel.vue'
import { resetContextColumn, useContextColumn } from './useContextColumn'
import { useShownRecord } from './useShownRecord'
// The column's media query is read when its module loads, so the stub is hoisted above the imports.
vi.hoisted(() => {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    value: (query: string) => ({ matches: true, media: query, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {}, onchange: null, dispatchEvent: () => false }),
  })
})
type Row = { id: string; name: string }
const flush = async () => { await nextTick(); await Promise.resolve(); await nextTick() }
describe('useShownRecord', () => {
  beforeEach(() => resetContextColumn())
  afterEach(() => resetContextColumn())
  it('keeps the same panel node while the selected record changes', async () => {
    const host = document.createElement('div')
    document.body.appendChild(host)
    useContextColumn().setHost(host)
    const selected = ref('a')
    const rows = ref<Row[]>([{ id: 'a', name: 'Alpha' }, { id: 'b', name: 'Beta' }])
    const fetchOne = async (id: string): Promise<Row | null> => (id === 'z' ? { id, name: 'Zulu' } : null)
    const Harness = defineComponent({
      setup() {
        const { record } = useShownRecord(selected, rows, fetchOne)
        return () => (record.value ? h(ContextPanel, { title: 'Things' }, () => h('p', { 'data-name': '' }, record.value!.name)) : null)
      },
    })
    const app = createApp(Harness)
    const mountEl = document.createElement('div')
    document.body.appendChild(mountEl)
    app.mount(mountEl)
    await flush()
    const panel = host.querySelector('[data-context-panel]')
    expect(panel).not.toBeNull()
    expect(host.querySelector('[data-name]')!.textContent).toBe('Alpha')
    selected.value = 'b'
    await flush()
    expect(host.querySelector('[data-context-panel]')).toBe(panel)
    expect(host.querySelector('[data-name]')!.textContent).toBe('Beta')
    // A reload that empties the page keeps the panel and its content.
    rows.value = []
    await flush()
    expect(host.querySelector('[data-context-panel]')).toBe(panel)
    expect(host.querySelector('[data-name]')!.textContent).toBe('Beta')
    // An id off the page is fetched; the old content stays until it arrives.
    selected.value = 'z'
    await flush()
    expect(host.querySelector('[data-context-panel]')).toBe(panel)
    expect(host.querySelector('[data-name]')!.textContent).toBe('Zulu')
    // An id that does not exist clears the choice and closes the panel.
    selected.value = 'missing'
    await flush()
    expect(selected.value).toBe('')
    app.unmount()
    mountEl.remove()
    host.remove()
  })
})
