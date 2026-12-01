// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import { domains } from '@/components/hub/fixtures'
import { relatedTypes } from '@/components/hub/hubModel'
vi.mock('@/lookup', () => ({ resolveRecords: async (_type: string, ids: string[]) => new Map(ids.map((id) => [id, { id, label: 'Record One' }])) }))
import HubSidebar from './HubSidebar.vue'
const mounted: { app: App; el: HTMLElement }[] = []
afterEach(() => { mounted.splice(0).forEach((m) => { m.app.unmount(); m.el.remove() }) })
async function mountSidebar(domain: (typeof domains)[number], over: Record<string, unknown> = {}) {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const emitted: Record<string, unknown[][]> = {}
  const record = (name: string) => (...args: unknown[]) => { (emitted[name] ??= []).push(args) }
  const lists = [{ id: 'l1', name: 'Open ones', recordTypeKey: domain.billed }] as never[]
  const props = {
    sections: relatedTypes(domain.types, lists), recordTypeKey: domain.scope, recordId: 'r1', active: '', expanded: true, overlay: false, backLabel: 'All records',
    onPick: record('pick'), onSavedList: record('savedList'), onToggle: record('toggle'), onBack: record('back'), ...over,
  }
  const app = createApp({ render: () => h(HubSidebar, props) })
  app.mount(el)
  mounted.push({ app, el })
  await nextTick(); await nextTick()
  return { el, emitted }
}
const labels = (el: HTMLElement) => [...el.querySelectorAll('[data-hub-entry]')].map((b) => (b.textContent?.trim() ?? '').replace(/\d+\+?$/, ''))
describe.each(domains)('hub sidebar on the $name', (domain) => {
  it('shows the record name, Overview, each label group once and every reached type once', async () => {
    const { el } = await mountSidebar(domain)
    expect(el.querySelector('aside')?.textContent).toContain('Record One')
    const text = labels(el)
    expect(text[0]).toContain('All records')
    expect(text[1]).toContain('Overview')
    for (const label of domain.labels) expect(el.textContent).toContain(label)
    const typeLabels = domain.sidebar.map((name) => domain.types.find((type) => type.name === name)!.label)
    for (const label of typeLabels) expect(text.filter((entry) => entry === label)).toHaveLength(1)
    expect(text.some((entry) => entry.includes(domain.shared))).toBe(false)
    expect(text.some((entry) => entry.startsWith(domain.types.find((type) => type.name === domain.scope)!.label))).toBe(false)
  })
  it('puts the saved list under its type and emits it without a type pick', async () => {
    const { el, emitted } = await mountSidebar(domain)
    const entry = [...el.querySelectorAll<HTMLElement>('[data-hub-entry]')].find((b) => b.textContent?.includes('Open ones'))!
    entry.click()
    expect(emitted.savedList?.[0]?.[0]).toMatchObject({ id: 'l1' })
    expect(emitted.pick).toBeUndefined()
  })
  it('emits the type, Overview and back, and marks the active type', async () => {
    const { el, emitted } = await mountSidebar(domain, { active: domain.billed })
    const typeLabel = domain.types.find((type) => type.name === domain.billed)!.label
    const entries = [...el.querySelectorAll<HTMLElement>('[data-hub-entry]')]
    const entry = entries.find((b) => (b.textContent?.trim() ?? '').replace(/\d+\+?$/, '') === typeLabel)!
    expect(entry.getAttribute('aria-current')).toBe('page')
    entry.click()
    entries.find((b) => b.textContent?.includes('Overview'))!.click()
    entries[0]!.click()
    expect(emitted.pick?.map((a) => a[0])).toEqual([domain.billed, ''])
    expect(emitted.back).toHaveLength(1)
  })
  it('closes the tablet overlay on Escape and after a pick, and renders nothing when closed', async () => {
    const { el, emitted } = await mountSidebar(domain, { overlay: true })
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(emitted.toggle).toHaveLength(1)
    ;[...el.querySelectorAll<HTMLElement>('[data-hub-entry]')][2]!.click()
    expect(emitted.toggle).toHaveLength(2)
    const closed = await mountSidebar(domain, { overlay: true, expanded: false })
    expect(closed.el.querySelectorAll('[data-hub-entry]')).toHaveLength(0)
  })
})
