import { realtimeClient } from './api'
import { forgetLabels, forgetSummaries } from './lookup'
import { onSessionMessage } from './sessionChannel'
// The Desk's live link (ADR-0041, Proposed). The server names the Records that
// changed and never their values; a page that shows one asks again through its
// usual call. This module keeps one stream open per signed-in session, resumes
// it from the last seq, falls back to a slow poll when the stream keeps
// failing, and hands each page only the notices for the types it subscribed to.
export type ChangeNotice = { seq: bigint; typeKey: string; id: string; revision: bigint; kind: string; source: string }
export type ChangeBatch = { changes: ChangeNotice[]; nextSeq: bigint }
type WireChange = { seq: bigint; recordTypeKey: string; recordId: string; revision: bigint; kind: string; source: string }
type WireBatch = { changes: WireChange[]; nextSeq: bigint; headSeq: bigint }
export type FeedDeps = {
  watch: (afterSeq: bigint, signal: AbortSignal) => AsyncIterable<WireBatch>
  list: (afterSeq: bigint) => Promise<WireBatch & { more: boolean }>
  sleep: (ms: number, signal: AbortSignal) => Promise<void>
  random: () => number
  hidden: () => boolean
  onVisibility: (listener: () => void) => () => void
  onSession: (listener: (kind: string) => void) => () => void
  /** Called with the types that changed before any handler runs, to drop kept labels and summaries. */
  invalidate: (typeKeys: string[]) => void
  debounceMs: number
  pollMs: number
}
export type Handler = (notices: ChangeNotice[]) => void
const SEEN_LIMIT = 500
const FAILURES_BEFORE_POLL = 3
/** Backoff before the nth retry: 1 s doubling to 30 s, with up to 20% jitter. */
export function backoffMs(failures: number, random: () => number): number {
  const base = Math.min(30_000, 1000 * 2 ** Math.max(0, failures - 1))
  return Math.round(base * (1 + 0.2 * random()))
}
function toNotice(change: WireChange): ChangeNotice {
  return { seq: change.seq, typeKey: change.recordTypeKey, id: change.recordId, revision: change.revision, kind: change.kind, source: change.source }
}
export function createChangeFeed(deps: FeedDeps) {
  const subscribers = new Map<symbol, { types: Set<string> | '*'; handler: Handler }>()
  const seen = new Set<string>()
  let pending: ChangeNotice[] = []
  let timer: ReturnType<typeof setTimeout> | null = null
  let lastSeq = 0n
  let failures = 0
  let running = false
  let controller: AbortController | null = null
  let unlisten: Array<() => void> = []
  let generation = 0
  function flush() {
    timer = null
    const batch = pending
    pending = []
    if (batch.length === 0) return
    deps.invalidate([...new Set(batch.map((notice) => notice.typeKey))])
    for (const { types, handler } of subscribers.values()) {
      const mine = types === '*' ? batch : batch.filter((notice) => notice.typeKey === '*' || types.has(notice.typeKey))
      if (mine.length > 0) handler(mine)
    }
  }
  function enqueue(notices: ChangeNotice[]) {
    for (const notice of notices) {
      // A resync notice has no revision to compare, so it always passes.
      const key = `${notice.typeKey}:${notice.id}:${notice.revision}`
      if (notice.typeKey !== '*') {
        if (seen.has(key)) continue
        seen.add(key)
        if (seen.size > SEEN_LIMIT) seen.delete(seen.values().next().value as string)
      }
      pending.push(notice)
    }
    if (pending.length > 0 && timer === null) timer = setTimeout(flush, deps.debounceMs)
  }
  function take(batch: WireBatch) {
    if (batch.nextSeq > lastSeq) lastSeq = batch.nextSeq
    for (const change of batch.changes) if (change.seq > lastSeq) lastSeq = change.seq
    enqueue(batch.changes.map(toNotice))
  }
  async function untilVisible(signal: AbortSignal) {
    while (deps.hidden() && !signal.aborted) {
      await new Promise<void>((resolve) => {
        const off = deps.onVisibility(() => { off(); resolve() })
        signal.addEventListener('abort', () => { off(); resolve() }, { once: true })
      })
    }
  }
  async function poll(signal: AbortSignal) {
    for (let more = true; more && !signal.aborted;) {
      const res = await deps.list(lastSeq)
      take(res)
      more = res.more
    }
  }
  async function loop(mine: number, signal: AbortSignal) {
    while (!signal.aborted && mine === generation) {
      await untilVisible(signal)
      if (signal.aborted) return
      // Hiding the page closes the stream; coming back resumes from lastSeq.
      const attempt = new AbortController()
      const stop = () => attempt.abort()
      signal.addEventListener('abort', stop, { once: true })
      const offHidden = deps.onVisibility(() => { if (deps.hidden()) attempt.abort() })
      const resumed = lastSeq
      try {
        for await (const batch of deps.watch(lastSeq, attempt.signal)) {
          failures = 0
          take(batch)
        }
        if (!attempt.signal.aborted) failures += 1
      } catch {
        if (!attempt.signal.aborted) failures += 1
      } finally {
        offHidden()
        signal.removeEventListener('abort', stop)
      }
      if (signal.aborted) return
      if (attempt.signal.aborted) {
        // Hidden: wait, then tell pages to catch up when nothing was resumable.
        await untilVisible(signal)
        if (resumed === 0n && lastSeq === 0n) enqueue([{ seq: 0n, typeKey: '*', id: '', revision: 0n, kind: 'resync', source: '' }])
        continue
      }
      if (failures >= FAILURES_BEFORE_POLL) {
        await deps.sleep(deps.pollMs, signal)
        if (signal.aborted) return
        try { await poll(signal) } catch { /* the next cycle tries the stream again */ }
      } else {
        await deps.sleep(backoffMs(failures, deps.random), signal)
      }
    }
  }
  function stop() {
    generation += 1
    running = false
    controller?.abort()
    controller = null
    unlisten.forEach((off) => off())
    unlisten = []
    if (timer !== null) clearTimeout(timer)
    timer = null
    pending = []
    seen.clear()
    lastSeq = 0n
    failures = 0
  }
  function start() {
    if (running) return
    running = true
    controller = new AbortController()
    const mine = generation
    unlisten.push(deps.onSession((kind) => {
      if (kind === 'signed-out' || kind === 'workspace-changed') stop()
      else if (kind === 'permissions-changed') { stop(); start() }
    }))
    void loop(mine, controller.signal)
  }
  return {
    start,
    stop,
    isRunning: () => running,
    lastSeq: () => lastSeq,
    /** Subscribe to notices for these Record Type keys, or '*' for all. Returns the unsubscribe. */
    subscribe(types: string[] | '*', handler: Handler): () => void {
      const id = Symbol('subscriber')
      subscribers.set(id, { types: types === '*' ? '*' : new Set(types), handler })
      return () => { subscribers.delete(id) }
    },
    /** A write this tab made: pages learn at once, and the stream's echo is dropped as a duplicate. */
    publishLocal(notice: Omit<ChangeNotice, 'seq' | 'source'> & Partial<Pick<ChangeNotice, 'seq' | 'source'>>) {
      enqueue([{ seq: 0n, source: 'local', ...notice }])
    },
  }
}
const realSleep = (ms: number, signal: AbortSignal) => new Promise<void>((resolve) => {
  const id = setTimeout(resolve, ms)
  signal.addEventListener('abort', () => { clearTimeout(id); resolve() }, { once: true })
})
const feed = createChangeFeed({
  watch: (afterSeq, signal) => realtimeClient.watchChanges({ afterSeq }, { signal }),
  list: (afterSeq) => realtimeClient.listChanges({ afterSeq, limit: 200 }),
  sleep: realSleep,
  random: Math.random,
  hidden: () => typeof document !== 'undefined' && document.visibilityState === 'hidden',
  onVisibility: (listener) => {
    document.addEventListener('visibilitychange', listener)
    return () => document.removeEventListener('visibilitychange', listener)
  },
  onSession: (listener) => onSessionMessage((message) => listener(message.kind)),
  invalidate: (typeKeys) => { typeKeys.forEach(forgetLabels); forgetSummaries() },
  debounceMs: 150,
  pollMs: 30_000,
})
export const startChangeFeed = feed.start
export const stopChangeFeed = feed.stop
export const subscribeChanges = feed.subscribe
export const publishLocal = feed.publishLocal
