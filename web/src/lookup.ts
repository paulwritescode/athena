import { recordClient } from './api'
import type { GetRecordSummaryResponse, LookupItem } from './gen/athena/v1/records_pb'

// Pickers show a Record by its label and store its ID. Labels of Records a
// page has already seen are kept here, so a form or table never asks again for
// a label it holds. A write to a Record Type calls forgetLabels for it.
const labels = new Map<string, Map<string, LookupItem>>()

function bucket(recordTypeKey: string): Map<string, LookupItem> {
  let items = labels.get(recordTypeKey)
  if (!items) labels.set(recordTypeKey, (items = new Map()))
  return items
}

/** Drops the remembered labels of one Record Type after a write to it. */
export function forgetLabels(recordTypeKey: string): void {
  labels.delete(recordTypeKey)
  for (const key of [...summaries.keys()]) if (key.startsWith(`${recordTypeKey}:`)) summaries.delete(key)
}
/** Drops every kept summary: a summary shows figures of related types, so any notice can make one stale. */
export function forgetSummaries(): void {
  summaries.clear()
}
// Hover cards ask for a Record's summary. A summary is kept for SUMMARY_TTL_MS,
// concurrent asks for one Record share one request, and a write to the Record
// Type drops its summaries through forgetLabels. A summary of a related type
// can go stale for up to the TTL when that other type is written.
const SUMMARY_TTL_MS = 30_000
const summaries = new Map<string, { at: number; value: GetRecordSummaryResponse }>()
const inFlight = new Map<string, { promise: Promise<GetRecordSummaryResponse>; controller: AbortController; waiters: number }>()
const summaryKey = (recordTypeKey: string, id: string) => `${recordTypeKey}:${id}`
/** The kept summary of a Record when it is still fresh, else undefined. */
export function peekRecordSummary(recordTypeKey: string, id: string): GetRecordSummaryResponse | undefined {
  const kept = summaries.get(summaryKey(recordTypeKey, id))
  if (!kept) return undefined
  if (Date.now() - kept.at > SUMMARY_TTL_MS) {
    summaries.delete(summaryKey(recordTypeKey, id))
    return undefined
  }
  return kept.value
}
/**
 * The summary of one Record. A fresh kept summary answers without a request.
 * Aborting the signal ends the request only when no other caller waits on it.
 */
export function getRecordSummary(recordTypeKey: string, id: string, signal?: AbortSignal): Promise<GetRecordSummaryResponse> {
  const key = summaryKey(recordTypeKey, id)
  const kept = peekRecordSummary(recordTypeKey, id)
  if (kept) return Promise.resolve(kept)
  let pending = inFlight.get(key)
  if (!pending) {
    const controller = new AbortController()
    const promise = recordClient
      .getRecordSummary({ recordTypeKey, id }, { signal: controller.signal })
      .then((value) => {
        summaries.set(key, { at: Date.now(), value })
        return value
      })
      .finally(() => {
        if (inFlight.get(key)?.promise === promise) inFlight.delete(key)
      })
    pending = { promise, controller, waiters: 0 }
    inFlight.set(key, pending)
  }
  const entry = pending
  entry.waiters += 1
  signal?.addEventListener(
    'abort',
    () => {
      entry.waiters -= 1
      if (entry.waiters <= 0) {
        entry.controller.abort()
        if (inFlight.get(key) === entry) inFlight.delete(key)
      }
    },
    { once: true },
  )
  return entry.promise
}

/** One page of Records that can be chosen now, filtered by label text. */
export async function searchRecords(recordTypeKey: string, query: string, pageToken = ''): Promise<{ items: LookupItem[]; nextPageToken: string }> {
  const res = await recordClient.lookupRecords({ recordTypeKey, query, pageSize: 20, pageToken })
  const known = bucket(recordTypeKey)
  for (const item of res.items) known.set(item.id, item)
  return { items: res.items, nextPageToken: res.nextPageToken }
}

/**
 * Labels for the given IDs, whatever state the Records are in (a cancelled or
 * deleted Record keeps its label and carries a state). IDs the server does
 * not know are left out.
 */
export async function resolveRecords(recordTypeKey: string, ids: string[]): Promise<Map<string, LookupItem>> {
  const known = bucket(recordTypeKey)
  const missing = [...new Set(ids)].filter((id) => id && !known.has(id))
  for (let start = 0; start < missing.length; start += 50) {
    const res = await recordClient.lookupRecords({ recordTypeKey, ids: missing.slice(start, start + 50) })
    for (const item of res.items) known.set(item.id, item)
  }
  return new Map(ids.flatMap((id) => (known.has(id) ? [[id, known.get(id)!] as const] : [])))
}

/** The label with its state, such as "Acme (cancelled)". */
export function labelWithState(item: LookupItem): string {
  return item.state ? `${item.label} (${item.state})` : item.label
}
