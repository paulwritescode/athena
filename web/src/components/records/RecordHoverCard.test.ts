// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref, type App } from 'vue'
import { Code, ConnectError } from '@connectrpc/connect'

const summaryOf = vi.fn()
const peek = vi.fn((..._args: unknown[]): undefined => undefined)
vi.mock('@/lookup', () => ({ getRecordSummary: (...a: unknown[]) => summaryOf(...a), peekRecordSummary: (...a: unknown[]) => peek(...a) }))
vi.mock('@/composables/useViewScope', () => ({ useViewScope: () => ({ scopeTypeKey: ref('owner') }) }))

import RecordHoverCard from './RecordHoverCard.vue'

const reply = { record: { id: 'a', values: { name: { kind: { case: 'stringValue', value: 'Acme' } } }, docstate: 0 }, related: [] }
const types = ref([{ name: 'owner', label: 'Owner', description: '', kind: 'master', fields: [{ name: 'name', label: 'Name', type: 'Text', required: false }], revision: 1, label_field: 'name' }])
const open = vi.fn()
type Mounted = { app: App; el: HTMLElement }
const wrappers: Mounted[] = []
const flushPromises = async () => { await nextTick(); await Promise.resolve(); await nextTick() }

function card(typeKey = 'owner', id = 'a') {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const app = createApp({ render: () => h(RecordHoverCard, { recordTypeKey: typeKey, recordId: id, text: 'Acme' }, { default: () => h('a', { href: '#' }, 'Acme') }) })
  app.provide('athena-record-types', types)
  app.provide('openRecordKey', open)
  app.mount(el)
  const w = { app, el }
  wrappers.push(w)
  return w
}
const enter = (w: Mounted) => w.el.querySelector('a')!.dispatchEvent(new MouseEvent('pointerenter', { bubbles: true }))
const leave = (w: Mounted) => w.el.querySelector('a')!.parentElement!.dispatchEvent(new FocusEvent('blur'))
const shown = () => document.querySelector('[data-record-card]')

describe('RecordHoverCard', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    summaryOf.mockReset()
    summaryOf.mockResolvedValue(reply)
    open.mockReset()
    window.matchMedia = ((query: string) => ({ matches: false, media: query, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} })) as never
  })
  afterEach(() => {
    wrappers.splice(0).forEach((w) => { w.app.unmount(); w.el.remove() })
    document.body.innerHTML = ''
    vi.useRealTimers()
  })

  it('opens after 300 ms and closes after 150 ms', async () => {
    const w = card()
    enter(w)
    await vi.advanceTimersByTimeAsync(299)
    expect(shown()).toBeNull()
    await vi.advanceTimersByTimeAsync(2)
    await flushPromises()
    expect(shown()).not.toBeNull()
    expect(document.body.textContent).toContain('Acme')
    leave(w)
    await vi.advanceTimersByTimeAsync(140)
    expect(shown()).not.toBeNull()
    await vi.advanceTimersByTimeAsync(20)
    await flushPromises()
    expect(shown()).toBeNull()
  })

  it('marks the trigger as hoverable with a pointer and a dotted underline', () => {
    const w = card()
    const trigger = w.el.querySelector('a')!.parentElement!
    expect(trigger.className).toContain('cursor-pointer')
    expect(trigger.className).toContain('decoration-dotted')
    expect(trigger.className).toContain('decoration-ink-muted')
    expect(trigger.className).toContain('hover:decoration-solid')
    expect(trigger.className).toContain('hover:bg-hover')
    expect(trigger.className).toContain('motion-reduce:transition-none')
  })
  it('keeps the default cursor and no underline when there is no record to open', () => {
    const w = card('owner', '')
    const wrap = w.el.querySelector('a')!.parentElement!
    expect(wrap.className).not.toContain('cursor-pointer')
    expect(wrap.className).not.toContain('underline')
  })
  it('closes on Escape', async () => {
    const w = card()
    enter(w)
    await vi.advanceTimersByTimeAsync(400)
    await flushPromises()
    expect(shown()).not.toBeNull()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await vi.advanceTimersByTimeAsync(10)
    await flushPromises()
    expect(shown()).toBeNull()
  })

  it('prefetches on pointer enter so the card shows without a second request', async () => {
    const w = card()
    enter(w)
    await vi.advanceTimersByTimeAsync(400)
    await flushPromises()
    expect(summaryOf).toHaveBeenCalled()
    expect(summaryOf.mock.calls.every((call) => call[0] === 'owner' && call[1] === 'a')).toBe(true)
  })

  it('keeps one card open at a time', async () => {
    const first = card('owner', 'a')
    const second = card('owner', 'b')
    enter(first)
    await vi.advanceTimersByTimeAsync(400)
    enter(second)
    await vi.advanceTimersByTimeAsync(400)
    await flushPromises()
    expect(document.querySelectorAll('[data-record-card]').length).toBe(1)
  })

  it('opens one card when the same record shows in two rows', async () => {
    const first = card('owner', 'a')
    card('owner', 'a')
    enter(first)
    await vi.advanceTimersByTimeAsync(400)
    await flushPromises()
    expect(document.querySelectorAll('[data-record-card]').length).toBe(1)
  })

  it('says so when the caller has no access and disables Open', async () => {
    summaryOf.mockRejectedValue(new ConnectError('no', Code.PermissionDenied))
    const w = card()
    enter(w)
    await vi.advanceTimersByTimeAsync(400)
    await flushPromises()
    expect(shown()?.getAttribute('data-phase')).toBe('denied')
    expect(shown()?.querySelector('button')?.hasAttribute('disabled')).toBe(true)
  })

  it('calls the injected open with the record and Open hub for the scope type', async () => {
    const w = card()
    enter(w)
    await vi.advanceTimersByTimeAsync(400)
    await flushPromises()
    const button = shown()!.querySelector('button')!
    expect(button.textContent).toContain('Open hub')
    button.click()
    expect(open).toHaveBeenCalledWith('owner', 'a')
  })

  it('offers an info button instead of hover on a touch screen', async () => {
    window.matchMedia = ((query: string) => ({ matches: query.includes('coarse'), media: query, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} })) as never
    const w = card()
    const button = w.el.querySelector('button[aria-label="Details of Acme"]') as HTMLButtonElement
    expect(button).not.toBeNull()
    button.click()
    await vi.advanceTimersByTimeAsync(10)
    await flushPromises()
    expect(shown()).not.toBeNull()
  })

  it('shows a plain slot with no card when the record id is empty', () => {
    const w = card('owner', '')
    enter(w)
    expect(shown()).toBeNull()
  })
})
