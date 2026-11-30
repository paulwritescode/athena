import { describe, expect, it, vi } from 'vitest'
import { backoffMs, createChangeFeed, type ChangeNotice, type FeedDeps } from './changeFeed'
vi.mock('./api', () => ({ realtimeClient: {}, recordClient: {} }))
type Wire = { seq: bigint; recordTypeKey: string; recordId: string; revision: bigint; kind: string; source: string }
const change = (seq: number, type: string, id: string, revision: number): Wire => ({ seq: BigInt(seq), recordTypeKey: type, recordId: id, revision: BigInt(revision), kind: 'updated', source: 'api' })
const batch = (changes: Wire[], next?: number) => ({ changes, headSeq: 0n, nextSeq: BigInt(next ?? changes[changes.length - 1]?.seq ?? 0) })
const tick = (ms = 20) => new Promise((resolve) => setTimeout(resolve, ms))
// A stream that yields the given batches and then either ends or waits to be aborted.
function streamOf(batches: ReturnType<typeof batch>[], then: 'end' | 'wait' | 'throw') {
  return async function* (_after: bigint, signal: AbortSignal) {
    for (const item of batches) yield item
    if (then === 'throw') throw new Error('down')
    if (then === 'wait') await new Promise<void>((resolve) => signal.addEventListener('abort', () => resolve(), { once: true }))
  }
}
function harness(over: Partial<FeedDeps> = {}) {
  const sleeps: number[] = []
  const visibility: Array<() => void> = []
  let hidden = false
  const session: Array<(kind: string) => void> = []
  const invalidated: string[][] = []
  const deps: FeedDeps = {
    watch: streamOf([], 'wait'),
    list: async () => ({ ...batch([]), more: false }),
    sleep: async (ms) => { sleeps.push(ms); await tick(1) },
    random: () => 0,
    hidden: () => hidden,
    onVisibility: (listener) => { visibility.push(listener); return () => { visibility.splice(visibility.indexOf(listener), 1) } },
    onSession: (listener) => { session.push(listener); return () => { session.splice(session.indexOf(listener), 1) } },
    invalidate: (types) => { invalidated.push(types) },
    debounceMs: 5,
    pollMs: 30_000,
    ...over,
  }
  return {
    deps, sleeps, invalidated,
    setHidden(value: boolean) { hidden = value; visibility.slice().forEach((listener) => listener()) },
    sessionMessage(kind: string) { session.slice().forEach((listener) => listener(kind)) },
  }
}
describe('backoffMs', () => {
  it('doubles from 1 s to a 30 s ceiling with up to 20% jitter', () => {
    expect([1, 2, 3, 4, 5, 6, 7, 20].map((n) => backoffMs(n, () => 0))).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000, 30000])
    expect(backoffMs(1, () => 1)).toBe(1200)
    expect(backoffMs(9, () => 1)).toBe(36000)
  })
})
describe('changeFeed', () => {
  it('delivers a notice only to subscribers of its type, after the debounce, and invalidates caches once', async () => {
    const h = harness({ watch: streamOf([batch([change(1, 'order', 'a', 2), change(2, 'item', 'b', 1)])], 'wait') })
    const feed = createChangeFeed(h.deps)
    const orders: ChangeNotice[][] = []
    const stock: ChangeNotice[][] = []
    const everything: ChangeNotice[][] = []
    feed.subscribe(['order'], (n) => orders.push(n))
    feed.subscribe(['stock'], (n) => stock.push(n))
    feed.subscribe('*', (n) => everything.push(n))
    feed.start()
    await tick()
    expect(orders).toHaveLength(1)
    expect(orders[0]!.map((n) => n.id)).toEqual(['a'])
    expect(stock).toEqual([])
    expect(everything[0]).toHaveLength(2)
    expect(h.invalidated).toEqual([['order', 'item']])
    feed.stop()
  })
  it('drops a repeated type, id and revision but not a newer revision', async () => {
    const h = harness({ watch: streamOf([batch([change(1, 'order', 'a', 2)]), batch([change(2, 'order', 'a', 2)]), batch([change(3, 'order', 'a', 3)])], 'wait') })
    const feed = createChangeFeed(h.deps)
    const seen: bigint[] = []
    feed.subscribe(['order'], (n) => n.forEach((x) => seen.push(x.revision)))
    feed.start()
    await tick(40)
    expect(seen).toEqual([2n, 3n])
    feed.stop()
  })
  it('treats the echo of an own save as already seen', async () => {
    const h = harness({ watch: streamOf([], 'wait') })
    const feed = createChangeFeed(h.deps)
    const seen: string[] = []
    feed.subscribe(['order'], (n) => n.forEach((x) => seen.push(`${x.source}:${x.revision}`)))
    feed.publishLocal({ typeKey: 'order', id: 'a', revision: 4n, kind: 'updated' })
    feed.publishLocal({ typeKey: 'order', id: 'a', revision: 4n, kind: 'updated', source: 'api' })
    await tick()
    expect(seen).toEqual(['local:4'])
  })
  it('resumes from the last seq after the stream drops, and backs off', async () => {
    const afters: bigint[] = []
    let calls = 0
    const h = harness({
      watch: (after, signal) => {
        afters.push(after)
        calls += 1
        return calls === 1 ? streamOf([batch([change(7, 'order', 'a', 1)], 9)], 'throw')(after, signal) : streamOf([], 'wait')(after, signal)
      },
    })
    const feed = createChangeFeed(h.deps)
    feed.start()
    await tick(40)
    expect(afters).toEqual([0n, 9n])
    expect(h.sleeps[0]).toBe(1000)
    feed.stop()
  })
  it('polls listChanges after three failures and keeps the poll interval', async () => {
    const polled: bigint[] = []
    const h = harness({
      watch: streamOf([], 'throw'),
      list: async (after) => { polled.push(after); return { ...batch([change(5, 'order', 'z', 1)]), more: false } },
    })
    const feed = createChangeFeed(h.deps)
    const seen: string[] = []
    feed.subscribe(['order'], (n) => n.forEach((x) => seen.push(x.id)))
    feed.start()
    await tick(60)
    feed.stop()
    expect(h.sleeps.slice(0, 3)).toEqual([1000, 2000, 30_000])
    expect(polled[0]).toBe(0n)
    expect(seen).toEqual(['z'])
  })
  it('closes the stream when hidden, resumes from the last seq on return', async () => {
    const afters: bigint[] = []
    const aborted: boolean[] = []
    const h = harness({
      watch: (after, signal) => {
        afters.push(after)
        signal.addEventListener('abort', () => aborted.push(true), { once: true })
        return streamOf(afters.length === 1 ? [batch([change(3, 'order', 'a', 1)])] : [], 'wait')(after, signal)
      },
    })
    const feed = createChangeFeed(h.deps)
    feed.start()
    await tick()
    h.setHidden(true)
    await tick()
    expect(aborted).toEqual([true])
    expect(afters).toEqual([0n])
    h.setHidden(false)
    await tick()
    expect(afters).toEqual([0n, 3n])
    feed.stop()
  })
  it('stops on sign-out and a Workspace switch and forgets its position', async () => {
    for (const kind of ['signed-out', 'workspace-changed']) {
      const h = harness({ watch: streamOf([batch([change(4, 'order', 'a', 1)])], 'wait') })
      const feed = createChangeFeed(h.deps)
      feed.start()
      await tick()
      expect(feed.isRunning()).toBe(true)
      h.sessionMessage(kind)
      expect(feed.isRunning()).toBe(false)
      expect(feed.lastSeq()).toBe(0n)
    }
  })
  it('reopens the stream after a permission change', async () => {
    const afters: bigint[] = []
    const h = harness({ watch: (after, signal) => { afters.push(after); return streamOf([], 'wait')(after, signal) } })
    const feed = createChangeFeed(h.deps)
    feed.start()
    await tick()
    h.sessionMessage('permissions-changed')
    await tick()
    expect(afters).toHaveLength(2)
    expect(feed.isRunning()).toBe(true)
    feed.stop()
  })
})
