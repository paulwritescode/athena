// The view scope (ADR-0036, Proposed): the Workspace names one Record Type
// (the scope type) and each person picks one of its Records, or All. The pick
// is a view filter: api.ts sends it on every list, count, aggregate, picker,
// saved list and search call and the server applies it. The last pick is kept
// per user in this browser, like the table preferences.
import { computed, ref } from 'vue'
import { recordClient, setViewScopeRecordId, workspaceClient } from '@/api'
import type { RecordType } from '@/types'

export type ScopeChoice = { id: string; label: string }

/** The storage key for one person's last pick; the origin tells Workspaces apart. */
export function viewScopeKey(origin: string, username: string): string {
  return `athena-scope:${origin}:${username || 'shared'}`
}

type Reader = Pick<Storage, 'getItem'>
type Writer = Pick<Storage, 'setItem' | 'removeItem'>

function browserStore(): Storage | undefined {
  return typeof globalThis.localStorage === 'undefined' ? undefined : globalThis.localStorage
}

export function loadStoredScope(origin: string, username: string, storage?: Reader): string {
  const backend = storage ?? browserStore()
  if (!backend) return ''
  try {
    return backend.getItem(viewScopeKey(origin, username)) ?? ''
  } catch {
    return ''
  }
}

export function saveStoredScope(origin: string, username: string, id: string, storage?: Writer): void {
  const backend = storage ?? browserStore()
  if (!backend) return
  try {
    if (id) backend.setItem(viewScopeKey(origin, username), id)
    else backend.removeItem(viewScopeKey(origin, username))
  } catch {
    // Private browsing and quotas must never break the desk.
  }
}

/** How many recent picks the chip lists. */
export const RECENT_SCOPE_LIMIT = 3
/** The storage key for one person's recent picks (newest first). */
export function recentScopeKey(origin: string, username: string): string {
  return `athena-scope-recent:${origin}:${username || 'shared'}`
}
/** Puts id first, drops repeats and keeps at most RECENT_SCOPE_LIMIT. */
export function pushRecentScope(list: string[], id: string): string[] {
  if (!id) return list
  return [id, ...list.filter((entry) => entry !== id)].slice(0, RECENT_SCOPE_LIMIT)
}
export function loadRecentScope(origin: string, username: string, storage?: Reader): string[] {
  const backend = storage ?? browserStore()
  if (!backend) return []
  try {
    const parsed: unknown = JSON.parse(backend.getItem(recentScopeKey(origin, username)) ?? '[]')
    return Array.isArray(parsed) ? parsed.filter((entry): entry is string => typeof entry === 'string' && entry !== '').slice(0, RECENT_SCOPE_LIMIT) : []
  } catch {
    return []
  }
}
export function saveRecentScope(origin: string, username: string, list: string[], storage?: Pick<Storage, 'setItem' | 'removeItem'>): void {
  const backend = storage ?? browserStore()
  if (!backend) return
  try {
    if (list.length > 0) backend.setItem(recentScopeKey(origin, username), JSON.stringify(list))
    else backend.removeItem(recentScopeKey(origin, username))
  } catch {
    // Private browsing and quotas must never break the desk.
  }
}
/**
 * The scope link a new Record starts with: every Link field that points at the
 * scope type takes the selected Record. Fields that already hold a value stay.
 */
export function scopePrefill(recordType: Pick<RecordType, 'fields'>, scopeTypeKey: string, scopeRecordId: string, current: Record<string, string> = {}): Record<string, string> {
  if (!scopeTypeKey || !scopeRecordId) return {}
  const out: Record<string, string> = {}
  for (const field of recordType.fields) {
    if (field.type === 'Link' && field.target_record_type === scopeTypeKey && !current[field.name]) out[field.name] = scopeRecordId
  }
  return out
}

const scopeTypeKey = ref('')
const choices = ref<ScopeChoice[]>([])
const selectedId = ref('')
// Bumped on every change of the pick so pages that hold loaded data reload.
const epoch = ref(0)
let origin = ''
let user = ''

// Set once the scope type and its Records have loaded; a deep link to a hub
// waits for it, so the stored pick cannot overwrite the hub's.
const loaded = ref(false)
// A record hub makes its Record the view scope while it is open. The pick the
// person had before is kept here and comes back when the hub closes; the
// stored per-user pick is never written by a hub.
const hubId = ref('')
let beforeHub = ''
const hubActive = computed(() => hubId.value !== '')
// An explicit pick made in the switcher while a hub is open: the Desk follows
// it ('' is All). The reader of this signal clears it.
const hubMove = ref<string | null>(null)
// The last picks of this person, newest first (kept in this browser). Only
// explicit picks count; a hub never writes here.
const recent = ref<string[]>([])
// The scope type's own label ("Event", "Customer"), set by the shell once the
// Record Types are known; the chip and the page chips say it, never "Scope".
const typeLabel = ref('')
// The chip's picker is open; the palette command and Ctrl/Cmd+Shift+K set it.
const pickerOpen = ref(false)
const selected = computed(() => choices.value.find((choice) => choice.id === selectedId.value) ?? null)
const recentChoices = computed(() => recent.value
  .map((id) => choices.value.find((choice) => choice.id === id))
  .filter((choice): choice is ScopeChoice => choice !== undefined))

function apply(id: string, remember: boolean) {
  selectedId.value = id
  setViewScopeRecordId(id)
  if (remember) {
    saveStoredScope(origin, user, id)
    recent.value = pushRecentScope(recent.value, id)
    saveRecentScope(origin, user, recent.value)
  }
  epoch.value += 1
}

/** Loads the scope type and its Records (again for the same person with no arguments), and restores the last pick when it still exists. */
async function load(username: string = user, host: string = origin || window.location.host): Promise<void> {
  origin = host
  user = username
  scopeTypeKey.value = ''
  choices.value = []
  try {
    const type = (await workspaceClient.getViewScope({})).recordTypeKey
    scopeTypeKey.value = type
    if (type) {
      // Lookups name the Records; the scope type itself is never filtered.
      const res = await recordClient.lookupRecords({ recordTypeKey: type, pageSize: 100 })
      choices.value = res.items.map((item) => ({ id: item.id, label: item.label }))
    }
  } catch {
    // The switcher stays hidden; the desk works unfiltered.
  }
  recent.value = loadRecentScope(origin, user).filter((id) => choices.value.some((choice) => choice.id === id))
  const stored = loadStoredScope(origin, user)
  const keep = stored !== '' && choices.value.some((choice) => choice.id === stored) ? stored : ''
  if (stored !== '' && keep === '') saveStoredScope(origin, user, '')
  hubId.value = ''
  beforeHub = ''
  apply(keep, false)
  loaded.value = true
}

function select(id: string) {
  if (id === selectedId.value) return
  // A pick in the hub is an explicit choice: the hub no longer restores over it.
  if (hubActive.value) {
    hubId.value = ''
    beforeHub = ''
    hubMove.value = id
  }
  apply(id, true)
}

/** Opens a hub: the Record becomes the view scope without being stored; the pick before it comes back on leave. */
function enterHub(id: string) {
  if (!id || hubId.value === id) return
  if (!hubActive.value) beforeHub = selectedId.value
  hubId.value = id
  if (selectedId.value !== id) apply(id, false)
}

/** Closes the hub and restores the pick from before it. */
function leaveHub() {
  if (!hubActive.value) return
  const back = beforeHub
  hubId.value = ''
  beforeHub = ''
  if (selectedId.value !== back) apply(back, false)
}

/** Clears state at sign-out so the next person starts on All. */
function clear() {
  scopeTypeKey.value = ''
  choices.value = []
  selectedId.value = ''
  hubId.value = ''
  beforeHub = ''
  loaded.value = false
  hubMove.value = null
  recent.value = []
  pickerOpen.value = false
  setViewScopeRecordId('')
}

export function useViewScope() {
  return { scopeTypeKey, choices, selectedId, selected, epoch, loaded, hubActive, hubId, hubMove, recent, recentChoices, typeLabel, pickerOpen, load, select, enterHub, leaveHub, clear }
}
