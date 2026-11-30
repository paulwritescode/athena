// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
const summaryOf = vi.fn()
vi.mock('@/lookup', () => ({ getRecordSummary: (...a: unknown[]) => summaryOf(...a), peekRecordSummary: (): undefined => undefined }))
const scopeKey = ref('')
vi.mock('@/composables/useViewScope', () => ({ useViewScope: () => ({ scopeTypeKey: scopeKey }) }))
import { domains, type Domain } from '@/components/hub/fixtures'
import RecordHoverCard from './RecordHoverCard.vue'
const mounted: { app: App; el: HTMLElement }[] = []
const flush = async () => { for (let i = 0; i < 4; i++) { await nextTick(); await Promise.resolve() } }
beforeEach(() => {
  vi.useFakeTimers()
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} })) as never
})
afterEach(() => { mounted.splice(0).forEach((m) => { m.app.unmount(); m.el.remove() }); document.body.innerHTML = ''; vi.useRealTimers() })
async function hover(domain: Domain, typeKey: string, related: unknown[]) {
  summaryOf.mockReset().mockResolvedValue({ record: { id: 'a', values: {}, docstate: 0 }, related })
  scopeKey.value = domain.scope
  const open = vi.fn()
  const el = document.createElement('div')
  document.body.appendChild(el)
  const app = createApp({ render: () => h(RecordHoverCard, { recordTypeKey: typeKey, recordId: 'a', text: 'Named one' }, { default: () => h('a', { href: '#' }, 'Named one') }) })
  app.provide('athena-record-types', ref(domain.types))
  app.provide('openRecordKey', open)
  app.mount(el)
  mounted.push({ app, el })
  el.querySelector('a')!.dispatchEvent(new MouseEvent('pointerenter', { bubbles: true }))
  await vi.advanceTimersByTimeAsync(400)
  await flush()
  return { open, card: document.querySelector<HTMLElement>('[data-record-card]') }
}
describe.each(domains)('hover card on the $name', (domain) => {
  it('opens the hub from the scope type and words the footer from the related type label', async () => {
    const { card, open } = await hover(domain, domain.scope, [{ recordTypeKey: domain.billed, linkField: domain.scope, count: 3n, lastDate: '2026-01-02', byStatus: [], series: [] }])
    const type = domain.types.find((item) => item.name === domain.billed)!
    expect(card!.textContent).toContain('Open hub')
    expect(card!.textContent).toContain(`3 ${type.label.toLowerCase()}`)
    ;[...card!.querySelectorAll('button')].find((b) => b.textContent?.includes('Open hub'))!.click()
    expect(open).toHaveBeenCalledWith(domain.scope, 'a')
  })
  it('says plain Open for a type that is not the scope type', async () => {
    const { card } = await hover(domain, domain.linked, [])
    expect(card!.textContent).toContain('Open')
    expect(card!.textContent).not.toContain('Open hub')
  })
})
