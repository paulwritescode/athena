// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
const aggregate = vi.fn()
const list = vi.fn()
const getRecord = vi.fn()
const success = vi.fn()
vi.mock('@/api', () => ({ recordClient: { aggregateRecords: (...a: unknown[]) => aggregate(...a), listRecords: (...a: unknown[]) => list(...a), getRecord: (...a: unknown[]) => getRecord(...a) } }))
vi.mock('vue-sonner', () => ({ toast: { success: (...a: unknown[]) => success(...a) } }))
vi.mock('@/lookup', () => ({ resolveRecords: async (_t: string, ids: string[]) => new Map(ids.map((id) => [id, { id, label: `Name ${id}` }])) }))
vi.mock('@/pages/RecordsPage.vue', async () => {
  const { defineComponent, h: hh } = await import('vue')
  return {
    default: defineComponent({
      props: ['recordTypeKey', 'prefill', 'fixedFilter', 'newDisabledReason', 'recordId'],
      emits: ['written', 'update:recordId', 'back'],
      setup: (p, { emit }) => () => hh('div', { 'data-stub-records': p.recordTypeKey, 'data-prefill': JSON.stringify(p.prefill ?? {}), 'data-reason': p.newDisabledReason ?? '', 'data-filter': p.fixedFilter ?? '' }, [hh('button', { 'data-written': '', onClick: () => emit('written') })]),
    }),
  }
})
import { create } from '@bufbuild/protobuf'
import { RecordSchema } from '@/gen/athena/v1/records_pb'
import { domains, type Domain } from '@/components/hub/fixtures'
import type { RecordType } from '@/types'
import RecordHubPage from './RecordHubPage.vue'
const mounted: { app: App; el: HTMLElement }[] = []
const flush = async () => { for (let i = 0; i < 6; i++) { await nextTick(); await Promise.resolve() } }
let paid = '0'
beforeEach(() => {
  paid = '0'
  success.mockReset()
  localStorage.clear()
  aggregate.mockReset().mockImplementation(async (req: { measureField: string }) => ({ points: [{ bucket: '2026-01-01', value: req.measureField === 'total' ? '100' : paid }, { bucket: '2026-02-01', value: '0' }, { bucket: '2026-03-01', value: '0' }] }))
  const value = (v: string) => ({ kind: { case: 'stringValue' as const, value: v } })
  list.mockReset().mockResolvedValue({ nextPageToken: '', records: [create(RecordSchema, { id: 'i1', updatedAt: '2026-03-02T10:00:00Z', modifiedBy: 'pat', values: { total: value('100'), paid: value('0'), days_to_due: value('-3'), status: value('open') } })] })
  getRecord.mockReset()
})
afterEach(() => { mounted.splice(0).forEach((m) => { m.app.unmount(); m.el.remove() }) })
async function mountHub(domain: Domain, props: Record<string, unknown> = {}, types: RecordType[] = domain.types) {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const app = createApp({ render: () => h(RecordHubPage, { recordType: types.find((t) => t.name === domain.scope)!, recordId: 'r1', recordTypes: types, kind: 'scope', related: '', username: 'pat', ...props }) })
  app.mount(el)
  mounted.push({ app, el })
  await flush()
  return el
}
const stub = (el: HTMLElement) => el.querySelector<HTMLElement>('[data-stub-records]')!
describe.each(domains)('record hub page on the $name', (domain) => {
  it('shows the strip with labels from the fields, and the overview below it', async () => {
    const el = await mountHub(domain)
    const strip = el.querySelector('[data-hub-strip]')!.textContent!
    expect(strip).toContain('Total')
    expect(strip).toContain('Paid')
    expect(strip).toContain('Total less paid')
    expect(strip).not.toContain('Remaining')
    const overview = el.querySelector('[data-hub-overview]')!
    expect(overview.textContent).toContain('Total by month')
    expect(overview.querySelector('[data-hub-due]')!.textContent).toContain('3 days overdue')
    expect(overview.querySelector('[data-hub-activity]')!.textContent).toContain('by pat')
    expect(stub(el).getAttribute('data-stub-records')).toBe(domain.scope)
  })
  it('opens a reached type with New pre-filled from its link to the record', async () => {
    const el = await mountHub(domain, { related: domain.billed })
    expect(stub(el).getAttribute('data-stub-records')).toBe(domain.billed)
    expect(JSON.parse(stub(el).getAttribute('data-prefill')!)).toEqual({ [domain.scope]: 'r1' })
    expect(stub(el).getAttribute('data-reason')).toBe('')
    expect(el.querySelector('[data-hub-overview]')).toBeNull()
  })
  it('falls back to the record for a type the record does not reach', async () => {
    const el = await mountHub(domain, { related: domain.shared })
    expect(stub(el).getAttribute('data-stub-records')).toBe(domain.scope)
  })
  it('lets New start through a path and says why a child line cannot start here', async () => {
    const viaPath = await mountHub(domain, { related: domain.linked === 'job' ? 'part' : 'guest' })
    expect(JSON.parse(stub(viaPath).getAttribute('data-prefill')!)).toEqual({})
    expect(stub(viaPath).getAttribute('data-reason')).toBe('')
    const child = domain.types.find((type) => type.kind === 'child')
    if (child) {
      const el = await mountHub(domain, { related: child.name })
      expect(stub(el).getAttribute('data-reason')).toBe('Add these from the record they belong to')
    }
  })
  it('says what a write changed in a toast and in the activity', async () => {
    const el = await mountHub(domain)
    paid = '40'
    el.querySelector<HTMLElement>('[data-written]')!.click()
    await flush()
    expect(success).toHaveBeenCalledWith(expect.stringMatching(/^Paid \$40\. Total less paid \$60\.$/))
    expect(el.querySelector('[data-hub-change]')!.textContent).toContain('Paid $40.')
  })
  it('offers a chooser when several fields link to the record and remembers the choice', async () => {
    const two: RecordType = { name: 'move', label: 'Move', description: '', kind: 'master', revision: 1, scope_reach: 'scoped', fields: [
      { name: 'origin', label: 'From', type: 'Link', required: false, target_record_type: domain.scope },
      { name: 'target', label: 'To', type: 'Link', required: false, target_record_type: domain.scope },
    ] }
    const types = [...domain.types, two]
    const el = await mountHub(domain, { related: 'move' }, types)
    expect(JSON.parse(stub(el).getAttribute('data-prefill')!)).toEqual({ origin: 'r1' })
    const select = el.querySelector<HTMLSelectElement>('[data-hub-link-choice] select')!
    select.value = 'target'
    select.dispatchEvent(new Event('change', { bubbles: true }))
    await flush()
    expect(JSON.parse(stub(el).getAttribute('data-prefill')!)).toEqual({ target: 'r1' })
    expect(localStorage.getItem(`athena-hub-link:${window.location.origin}:pat:move`)).toBe('target')
    const again = await mountHub(domain, { related: 'move' }, types)
    expect(JSON.parse(stub(again).getAttribute('data-prefill')!)).toEqual({ target: 'r1' })
  })
  it('filters tabs on a non-scope type by its link field', async () => {
    const billed = domain.types.find((type) => type.name === domain.billed)!
    const el = await mountHub(domain, { kind: 'tabs', recordType: billed, related: domain.payment })
    expect(stub(el).getAttribute('data-filter')).toBe(`doc.${domain.billed} == "r1"`)
    expect(JSON.parse(stub(el).getAttribute('data-prefill')!)).toEqual({ [domain.billed]: 'r1' })
  })
})
