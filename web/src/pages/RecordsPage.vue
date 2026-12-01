<script lang="ts">
// Plain View words for the books-entry UI (G6.10), kept here so the one
// test file covers them without mounting the page. The aliased import is
// the same ConnectError the setup block imports: the two blocks compile
// into one module, so the name cannot repeat.
import { ConnectError as ConnectFailure } from '@connectrpc/connect'
import type { ContextFact } from '@/components/records/RecordContext.vue'
import { fieldTypeIcon as contextTypeIcon, fieldTypeTint as contextTypeTint } from '@/components/records/recordContextIcons'
import { recordFieldText as contextFieldText } from '@/components/records/recordColumns'
import type { Record as PlainRecord } from '../gen/athena/v1/records_pb'
import type { Field as PlainField } from '../types'
import { Hash as HashIcon } from '@/icons'
import { formatMoney, formatNumber, formatQuantity } from '@/numberFormat'

/** Plain words for one posting attempt outcome. Unknown outcomes read as a capitalized word, never raw alone. */
export function postingOutcomeLabel(outcome: string): string {
  switch (outcome) {
    case 'posted': return 'Recorded'
    case 'replayed': return 'Already recorded'
    case 'conflict': return 'Conflict'
    case 'rejected': return 'Blocked'
    case 'error': return 'Failed'
    default: return outcome ? outcome.charAt(0).toUpperCase() + outcome.slice(1) : 'Attempt'
  }
}

// A zero or empty leg amount shows as a dash, so the other column carries
// the row. Amounts are decimal strings from the server, shown exactly.
const zeroAmount = /^-?0+(\.0+)?$/

/** The amount text for one leg, or '' when the cell shows a dash. */
export function ledgerAmount(value: string): string {
  const trimmed = value.trim()
  return trimmed === '' || zeroAmount.test(trimmed) ? '' : trimmed
}

// The reason after the server's "cannot post: " prefix, capitalized, or
// null when the text is not a posting refusal (see postingError in
// internal/server/lifecycle.go).
function postingReason(text: string): string | null {
  const at = text.indexOf('cannot post: ')
  if (at < 0) return null
  const reason = text.slice(at + 'cannot post: '.length).trim()
  if (!reason) return ''
  const sentence = reason.charAt(0).toUpperCase() + reason.slice(1)
  return /[.!?]$/.test(sentence) ? sentence : `${sentence}.`
}

/**
 * The plain sentence a toast shows when the books entry blocks a submit
 * or cancel, or null when the failure is not a posting failure (which
 * keeps its own error path).
 */
export function postingBlockedMessage(err: unknown, action: 'submit' | 'cancel'): string | null {
  if (!(err instanceof ConnectFailure)) return null
  if (err.rawMessage.includes('changed since it was previewed')) {
    return 'The books entry changed since you previewed it. Review the new preview and submit again.'
  }
  const reason = postingReason(err.rawMessage)
  if (reason === null) return null
  const lead = action === 'submit' ? 'Not submitted: the books entry was blocked.' : 'Not cancelled: the reversal was blocked.'
  return reason ? `${lead} ${reason}` : lead
}

/** The plain sentence the preview dialog shows when the books entry is blocked, or null for other failures. */
export function postingPreviewBlocked(err: unknown): string | null {
  if (!(err instanceof ConnectFailure)) return null
  const reason = postingReason(err.rawMessage)
  if (reason === null) return null
  return reason ? `The books entry is blocked. ${reason}` : 'The books entry is blocked.'
}
// One Properties row: numbers group with a # icon, money shows its currency
// glyph (the field's, else a Currency field on the record), quantities their unit.
export function contextFact(field: PlainField, record: PlainRecord, linkLabels: Record<string, string>): ContextFact {
  const text = contextFieldText(field, record, linkLabels)
  const base = { label: field.label, icon: contextTypeIcon(field.type), tint: contextTypeTint(field.type), long: field.type === 'Long text' }
  if (text === '') return { ...base, text }
  const linked = record.values[field.name]?.kind
  if (field.type === 'Link' && field.target_record_type && linked?.case === 'stringValue' && linked.value) {
    return { ...base, text, link: { typeKey: field.target_record_type, id: linked.value } }
  }
  if (field.type === 'Number') return { ...base, text: formatNumber(text), icon: HashIcon }
  if (field.type === 'Money') {
    const own = record.values['currency']?.kind
    const currency = field.currency || (own?.case === 'stringValue' ? own.value : '')
    const money = formatMoney(text, currency)
    return { ...base, text: money.text, glyph: money.glyph || undefined }
  }
  if (field.type === 'Quantity') return { ...base, text: formatQuantity(text, field.uom) }
  return { ...base, text }
}
</script>
<script setup lang="ts">
import ScopeFilterChip from '@/components/shell/ScopeFilterChip.vue'
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { create } from '@bufbuild/protobuf'
import { Code, ConnectError } from '@connectrpc/connect'
import { ledgerClient, listClient, recordClient, stockClient } from '../api'
import { createStockBalances } from '../stockBalances'
import { keyMatchesRoute } from '../composables/useRecordTypes'
import { docstates, fieldEditable, isCalculated, validateField, validateImageValue, validateManualName, type ImageFieldValue } from '../fieldRules'
import { itemSpanClass, planSections, type PlannedSection } from '../forms/layout'
import { gloss } from '../copy/glossary'
import { forgetLabels, labelWithState, resolveRecords } from '../lookup'
import { publishLocal, subscribeChanges, type ChangeNotice } from '../changeFeed'
import { formDiffers, remoteVerdict } from '@/components/records/editProtection'
import { tidyActivity, type ActivityInput, type ActivityWords } from '@/components/records/activityText'
import { formatWhen, formatWhenFull, newestFirst, relativeTime } from '../times'
import { FieldValueSchema, type ActivityEvent, type FieldChange, type FieldState, type Record as RecordMessage, type RecordEvent, type RecordVersion, type FieldValue } from '../gen/athena/v1/records_pb'
import type { LedgerRow, OpenItem, PostingGroupStatus, PostingLogEntry, PostingPlan, PostingPlanLine } from '../gen/athena/v1/ledger_pb'
import { allocateDecimal, deriveSettlementSide, formatUnits, isZeroAmount, parseDecimalUnits, settleBlockedMessage, sumAmounts, trimAmount } from '../settle'
import type { Field, RecordType } from '../types'
import type { SavedList } from '../gen/athena/v1/lists_pb'
import { Badge } from '@/components/ui/badge'
import ActionButton from '@/components/ActionButton.vue'
import ConditionBuilder from '@/components/conditions/ConditionBuilder.vue'
import { builderFieldsFor, compileTree, isEmptyTree, parseConditionTree, type BuilderField, type ConditionTree, type TreeField } from '@/conditions'
import type { ActionItem } from '@/components/actions'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import DataTable, { type TableFilter } from '@/components/DataTable.vue'
import DetailSheet from '@/components/DetailSheet.vue'
import PullToRefresh from '@/components/PullToRefresh.vue'
import ResponsiveDialog from '@/components/ResponsiveDialog.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { buildRecordColumns, combineRecordFilter, humanFields, looksLikeId, pageHasStock, recordFieldText, recordImageValue } from '@/components/records/recordColumns'
import TableMetrics, { type MetricItem } from '@/components/records/TableMetrics.vue'
import ChildRecords from '@/components/records/ChildRecords.vue'
import { enumMetricSources, type MetricSource } from '@/components/records/tableMetrics'
import { fieldTypeIcon, fieldTypeTint } from '@/components/records/recordContextIcons'
import { recordTypeIconFor, recordTypeTint } from '@/pages/registry'
import RecordContext, { type ContextImage, type ContextLine } from '@/components/records/RecordContext.vue'
import { buildContextChart, type ContextChart } from '@/components/records/contextChart'
import PaymentFacts from '@/components/records/PaymentFacts.vue'
import RecordActions from '@/components/records/RecordActions.vue'
import ContextPanel from '@/components/shell/ContextPanel.vue'
import { useShownRecord } from '@/composables/useShownRecord'
import { useContextColumn } from '@/composables/useContextColumn'
import { useCompanies } from '@/composables/useCompanies'
import { useSavedLists } from '@/composables/useSavedLists'
import { loadPageSize, savePageSize } from '@/tablePrefs'
import WorkspaceImage from '@/components/WorkspaceImage.vue'
import ArtPlaceholder from '../forms/ArtPlaceholder.vue'
import CheckboxField from '@/components/fields/CheckboxField.vue'
import DateField from '@/components/fields/DateField.vue'
import ImageField from '@/components/fields/ImageField.vue'
import LinkField from '@/components/fields/LinkField.vue'
import LongTextField from '@/components/fields/LongTextField.vue'
import NumberField from '@/components/fields/NumberField.vue'
import SelectField from '@/components/fields/SelectField.vue'
import TextField from '@/components/fields/TextField.vue'
import { Marker, MarkerContent, MarkerIcon } from '@/components/ui/marker'
import { BookOpen, CalendarPlus, CircleAlert, Clock, Fingerprint, Hash, Layers, Pencil, Plus, Trash2, User } from '@/icons'
import { toast } from 'vue-sonner'
import { scopePrefill, useViewScope } from '@/composables/useViewScope'
// A write to this Record Type: forget its remembered labels and recount the quick metrics.
let metricsStale = false
function afterWrite(recordTypeKey: string) {
  forgetLabels(recordTypeKey)
  metricsStale = true
  emit('written', recordTypeKey)
}

// The template reads the shared books-entry words through these aliases.
const outcomeLabel = postingOutcomeLabel
const amountText = ledgerAmount

// recordType is null when no saved Record Type exists yet. recordId comes from the page
// URL: '' for the table, 'new' for the create form, or an record ID.
// recordTypeKey is the key the address names; writes send it, and a record
// type that does not match it never saves.
const viewScope = useViewScope()
const props = withDefaults(defineProps<{ recordType: RecordType | null; recordTypeKey: string; recordId: string; recordTypes?: RecordType[]; username?: string; canBuild?: boolean; canLedger?: boolean; canWriteLedger?: boolean; canStock?: boolean; fixedFilter?: string; prefill?: Record<string, string>; newDisabledReason?: string | null }>(), { username: '', canBuild: false, canLedger: false, canWriteLedger: false, canStock: false, fixedFilter: '', prefill: () => ({}), newDisabledReason: null })
// written: a write to a Record Type landed (the record hub refreshes its figures).
const emit = defineEmits<{ back: []; 'update:recordId': [id: string]; written: [recordTypeKey: string] }>()

const records = ref<RecordMessage[]>([])
const loading = ref(false)
const loadError = ref('')
// Server keyset paging: the API returns opaque forward tokens with no
// total, so the desk remembers the token that opened each page to walk
// back. Page size persists per user under the table id.
const page = ref(1)
const hasNext = ref(false)
const pageTokens = ref<string[]>([''])
const tableId = computed(() => props.recordType ? `records:${props.recordType.name}` : '')
const pageSize = ref(25)
watch(tableId, (id) => { pageSize.value = id ? loadPageSize(id, props.username) : 25 }, { immediate: true })
const serverPaging = computed(() => ({ page: page.value, total: totalRecords.value, hasNext: hasNext.value }))
const selectedIds = ref<string[]>([])
// Revisions seen on loaded pages, for bulk deletes of rows still in view;
// anything older is fetched before it is deleted.
const knownRevisions = new Map<string, bigint>()
const editing = ref<RecordMessage | 'new' | null>(null)
const texts = reactive<Record<string, string>>({})
const checks = reactive<Record<string, boolean>>({})
const images = reactive<Record<string, ImageFieldValue | null>>({})
const errors = reactive<Record<string, string>>({})
const touched = new Set<string>()
const busy = ref(false)
// The owning record of a new child record.
const parentId = ref('')
// A manual document name, for Record Types that allow one.
const manualName = ref('')
const history = ref<RecordEvent[]>([])
const versions = ref<RecordVersion[]>([])
const activity = ref<ActivityEvent[]>([])
// What the server's expression rules say about each field for the values
// entered so far (PreviewRecord). The server calculates and checks again on save.
const states = reactive<Record<string, FieldState>>({})
const filterText = ref('')
const appliedQuery = ref('')
const appliedFilter = ref('')
const statusSelected = ref<string[]>([])
// Advanced filter (F4): a builder-built tree compiled to the expression the
// F2 seam ANDs with the Status choices. Saved lists apply one click by
// loading their stored tree here.
const advancedOpen = ref(false)
const advancedDraft = ref<ConditionTree | null>(null)
const advancedTree = ref<ConditionTree | null>(null)
const advancedExpr = ref('')
const advancedError = ref('')
const savedLists = ref<SavedList[]>([])
// Rows that can open to show related rows: child Record Types that name this
// one as their parent, or a tree Record Type's own branches.
const childTypes = computed<RecordType[]>(() => {
  const type = props.recordType
  if (!type) return []
  const children = (props.recordTypes ?? []).filter((item) => item.kind === 'child' && item.parent_record_type === type.name)
  return type.tree ? [type, ...children] : children
})
const totalRecords = ref<number | null>(null)
const metricCounts = ref<Record<string, number | null>>({})
let metricsRequest = 0
const appliedListId = ref('')
const recordBuilderFields = computed<BuilderField[]>(() => builderFieldsFor(props.recordType?.fields ?? []))
const recordBuilderVars = computed<Record<string, TreeField>>(() => {
  const vars: Record<string, TreeField> = {}
  for (const f of recordBuilderFields.value) vars[f.name] = { kind: f.kind, currency: f.currency, scale: f.scale }
  return vars
})

function cloneTree(tree: ConditionTree | null): ConditionTree | null {
  return tree ? (JSON.parse(JSON.stringify(tree)) as ConditionTree) : null
}

const sidebarLists = useSavedLists()
// A list picked in the sidebar applies once this Record Type's lists have
// loaded; a pick that belongs to another Record Type is dropped.
function applyRequestedList() {
  const id = sidebarLists.requestedListId.value
  if (!id) return
  const list = savedLists.value.find((item) => item.id === id)
  if (list) applyList(list)
  sidebarLists.clearRequest()
}
watch(sidebarLists.requestedListId, (id) => { if (id && savedLists.value.length > 0) applyRequestedList() })
async function loadSavedLists() {
  const type = props.recordType
  savedLists.value = []
  appliedListId.value = ''
  if (!type) return
  try {
    const res = await listClient.listLists({ recordTypeKey: type.name, pageSize: 50 })
    savedLists.value = res.lists.filter((list) => parseConditionTree(list.conditionTree) !== null)
    applyRequestedList()
  } catch {
    // The chips stay hidden; the lists still work on the Reports page.
    savedLists.value = []
  }
}

// Quick metrics: each saved list (else each choice of the first small choice
// field) with how many Records it holds, counted by the server.
const metricSources = computed<MetricSource[]>(() => {
  const lists = savedLists.value.map((list): MetricSource => ({ key: list.id, label: list.name, tree: parseConditionTree(list.conditionTree), listId: list.id }))
  return lists.length > 0 ? lists : enumMetricSources(props.recordType?.fields ?? [])
})
const metricItems = computed<MetricItem[]>(() => [
  { key: '', label: 'All', count: metricCounts.value[''] ?? null },
  ...metricSources.value.map((source) => ({ key: source.key, label: source.label, count: metricCounts.value[source.key] ?? null })),
])
function metricExpression(source: MetricSource): string {
  try {
    return source.tree ? compileTree(source.tree, recordBuilderVars.value) : ''
  } catch {
    return ''
  }
}
async function loadMetrics() {
  const type = props.recordType
  const request = ++metricsRequest
  if (!type) { metricCounts.value = {}; return }
  const sources = metricSources.value.slice(0, 8)
  const ask = (filter: string) => recordClient.listRecords({ recordTypeKey: type.name, pageSize: 1, filter, includeTotal: true }).then((res) => Number(res.total)).catch(() => null)
  const counts = await Promise.all([ask(''), ...sources.map((source) => ask(metricExpression(source)))])
  if (request !== metricsRequest) return
  metricCounts.value = Object.fromEntries([['', counts[0] ?? null], ...sources.map((source, index) => [source.key, counts[index + 1] ?? null])])
}
// Recount when the list of metrics changes (a new Record Type, or its lists arrived).
watch(() => metricSources.value.map((source) => source.key).join('|') + '@' + (props.recordType?.name ?? ''), () => { void loadMetrics() }, { immediate: true })
function pickMetric(key: string) {
  if (key === '') { clearAdvanced(); return }
  const source = metricSources.value.find((item) => item.key === key)
  if (!source?.tree) return
  advancedDraft.value = cloneTree(source.tree)
  advancedError.value = ''
  applyTree(source.tree, key)
}
function openAdvanced() {
  advancedDraft.value = cloneTree(advancedTree.value)
  advancedError.value = ''
  advancedOpen.value = true
}

function applyTree(tree: ConditionTree | null, listId: string) {
  if (isEmptyTree(tree)) {
    advancedTree.value = null
    advancedExpr.value = ''
    appliedListId.value = ''
    advancedOpen.value = false
    return
  }
  try {
    advancedExpr.value = compileTree(tree as ConditionTree, recordBuilderVars.value)
  } catch (err) {
    advancedError.value = err instanceof Error ? err.message : 'That filter does not compile.'
    return
  }
  advancedTree.value = cloneTree(tree)
  appliedListId.value = listId
  advancedOpen.value = false
}

function applyAdvanced() {
  applyTree(advancedDraft.value, '')
}

function clearAdvanced() {
  advancedTree.value = null
  advancedExpr.value = ''
  appliedListId.value = ''
  advancedOpen.value = false
}

function applyList(list: SavedList) {
  const tree = parseConditionTree(list.conditionTree)
  if (!tree) return
  advancedDraft.value = cloneTree(tree)
  advancedError.value = ''
  applyTree(tree, list.id)
}
let previewTimer: ReturnType<typeof setTimeout> | undefined
let previewRequest = 0
let lastPreview = ''
const when = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })
const formRef = ref<HTMLFormElement | null>(null)
// Each list request gets a number so a slow response for a previous Record Type is ignored.
let listRequest = 0

function message(err: unknown) {
  return err instanceof ConnectError ? err.rawMessage : 'Something went wrong.'
}

async function load(reset = true) {
  const recordType = props.recordType
  if (!recordType) { records.value = []; pageTokens.value = ['']; page.value = 1; hasNext.value = false; return }
  if (reset) { page.value = 1; pageTokens.value = [''] }
  newIds.value = new Set()
  const request = ++listRequest
  loading.value = true
  loadError.value = ''
  try {
    const res = await recordClient.listRecords({ recordTypeKey: recordType.name, pageSize: pageSize.value, pageToken: pageTokens.value[page.value - 1] ?? '', filter: appliedFilter.value, query: appliedQuery.value, includeTotal: true })
    if (request !== listRequest) return
    records.value = res.records
    for (const item of res.records) knownRevisions.set(item.id, item.revision)
    hasNext.value = res.nextPageToken !== ''
    totalRecords.value = Number(res.total)
    if (res.nextPageToken && page.value === pageTokens.value.length) pageTokens.value.push(res.nextPageToken)
  } catch (err) {
    if (request !== listRequest) return
    loadError.value = message(err)
    // A filter error shows inline only: the search applies while typing,
    // and a toast per half-written expression would nag.
    if (!appliedFilter.value) toast.error(`Could not load records: ${loadError.value}`, { action: { label: 'Retry', onClick: () => { void load(false) } } })
  } finally {
    if (request === listRequest) {
      loading.value = false
      if (metricsStale) { metricsStale = false; void loadMetrics() }
    }
  }
}

// Live changes (ADR-0041, Proposed): another person's save reaches this page as
// a notice with no values. The page asks again for what it shows, patches rows
// in place by revision, counts new rows without moving the list, and never
// overwrites a form the user has typed in.
const newIds = ref(new Set<string>())
const changedIds = ref(new Set<string>())
const remoteChange = ref<RecordMessage | null>(null)
let changedTimer: ReturnType<typeof setTimeout> | undefined
function rowClass(row: RecordMessage): string | undefined { return changedIds.value.has(row.id) ? 'row-changed' : undefined }
function flashRows(ids: string[]) {
  if (ids.length === 0) return
  changedIds.value = new Set(ids)
  clearTimeout(changedTimer)
  changedTimer = setTimeout(() => { changedIds.value = new Set() }, 1700)
}
async function refreshPage(remote: ChangeNotice[], ownCreated: boolean) {
  const type = props.recordType
  if (!type || loading.value) return
  const request = ++listRequest
  let res
  try {
    res = await recordClient.listRecords({ recordTypeKey: type.name, pageSize: pageSize.value, pageToken: pageTokens.value[page.value - 1] ?? '', filter: appliedFilter.value, query: appliedQuery.value, includeTotal: true })
  } catch {
    return
  }
  if (request !== listRequest) return
  const fresh = new Map(res.records.map((row) => [row.id, row]))
  const named = new Set(remote.map((notice) => notice.id))
  const flashed: string[] = []
  const next: RecordMessage[] = []
  for (const row of records.value) {
    const now = fresh.get(row.id)
    // A row the server no longer returns and a notice named is deleted or filtered out; any other stays.
    if (!now) { if (!named.has(row.id)) next.push(row); continue }
    if (now.revision >= row.revision) {
      if (now.revision > row.revision) flashed.push(now.id)
      knownRevisions.set(now.id, now.revision)
      next.push(now)
    } else next.push(row)
  }
  records.value = next
  totalRecords.value = Number(res.total)
  hasNext.value = res.nextPageToken !== ''
  if (ownCreated) {
    const shown = new Set(next.map((row) => row.id))
    const added = res.records.filter((row) => !shown.has(row.id)).map((row) => row.id)
    if (added.length > 0) newIds.value = new Set([...newIds.value, ...added])
  }
  flashRows(flashed)
}
function showNewRecords() { void load(true) }
async function onRemoteEdit(current: RecordMessage, incomingRevision: bigint) {
  const type = props.recordType
  if (!type) return
  const verdict = remoteVerdict({ current, incomingRevision, busy: busy.value, dirty: formDiffers(type.fields, current, texts, checks) })
  if (verdict === 'ignore') return
  try {
    const res = await recordClient.getRecord({ recordTypeKey: type.name, id: current.id })
    const latest = res.record
    if (!latest || editing.value !== current || latest.revision <= current.revision) return
    if (verdict === 'replace') open(latest)
    else remoteChange.value = latest
  } catch {
    // The record may be deleted; the next save reports it.
  }
}
function reloadRemote() {
  const latest = remoteChange.value
  if (latest) open(latest)
}
// Keep mine: the next save is made against the newer revision and replaces it.
function keepMine() {
  const latest = remoteChange.value
  remoteChange.value = null
  if (latest && editing.value !== null && editing.value !== 'new') editing.value = latest
}
function onChanges(notices: ChangeNotice[]) {
  const type = props.recordType
  if (!type) return
  // This page patches and reloads after its own saves, so only others' notices act here.
  const remote = notices.filter((notice) => notice.source !== 'local')
  if (remote.length === 0) return
  const own = remote.filter((notice) => notice.typeKey === type.name || notice.typeKey === '*')
  if (own.length > 0) void loadMetrics()
  void refreshPage(remote, own.some((notice) => notice.kind === 'created'))
  const id = contextId.value
  if (id) {
    if (own.some((notice) => notice.id === id || notice.typeKey === '*')) void loadContextHistory(id, true)
    void loadContextChart(id, true)
  }
  const current = editing.value
  if (current && current !== 'new') {
    const hit = own.filter((notice) => notice.id === current.id).reduce<bigint>((best, notice) => (notice.revision > best ? notice.revision : best), 0n)
    if (hit > 0n) void onRemoteEdit(current, hit)
  }
}
let unsubscribe: (() => void) | null = null
function subscribeToType() {
  unsubscribe?.()
  unsubscribe = null
  const type = props.recordType
  if (!type) return
  const linking = (props.recordTypes ?? []).filter((item) => item.fields.some((field) => field.type === 'Link' && field.target_record_type === type.name)).map((item) => item.name)
  unsubscribe = subscribeChanges([...new Set([type.name, ...childTypes.value.map((item) => item.name), ...linking])], onChanges)
}
watch(() => props.recordType?.name, subscribeToType, { immediate: true })
onBeforeUnmount(() => { unsubscribe?.(); clearTimeout(changedTimer) })
function prevPage() {
  if (page.value <= 1) return
  page.value -= 1
  void load(false)
}

function nextPage() {
  if (!hasNext.value) return
  page.value += 1
  void load(false)
}

function changePageSize(size: number) {
  pageSize.value = size
  if (tableId.value) savePageSize(tableId.value, props.username, size)
  void load(true)
}

// A string key: a reload of the Record Types (a live count change) gives a new
// object with the same name and must not reset the list.
watch(() => `${props.recordType?.name ?? ''}|${props.fixedFilter}`, () => {
  filterText.value = ''
  appliedQuery.value = ''
  appliedFilter.value = props.fixedFilter
  statusSelected.value = []
  advancedTree.value = null
  advancedExpr.value = ''
  selectedIds.value = []
  knownRevisions.clear()
  void loadSavedLists()
  void load(true)
}, { immediate: true })

// The search box sends free text as the list query; the table already waits
// for a pause in typing, so it applies at once here. The expression
// override stays separate: the Status choices and the Advanced filter
// (F4). One watcher over the halves lists once per burst, and applying
// skips when nothing changed.
function currentExpression(): string {
  const own = combineRecordFilter(advancedExpr.value, statusSelected.value.map(Number).filter((state) => Number.isInteger(state)))
  // A hub fixes one part of the filter (the related rows of its record); the person's own filter narrows it.
  return props.fixedFilter ? (own ? `(${props.fixedFilter}) && (${own})` : props.fixedFilter) : own
}
function applyListFilter() {
  const expression = currentExpression()
  if (filterText.value === appliedQuery.value && expression === appliedFilter.value) return
  appliedQuery.value = filterText.value
  appliedFilter.value = expression
  void load(true)
}
watch([filterText, statusSelected, advancedExpr], applyListFilter)
function onFiltersChanged(next: TableFilter[]) {
  statusSelected.value = next.find((filter) => filter.id === 'status')?.selected ?? []
  applyListFilter()
}

// Opening an record changes the URL; the watcher below fills the form, so a
// page refresh lands on the same record.
function openRecord(record: RecordMessage | 'new') {
  emit('update:recordId', record === 'new' ? 'new' : record.id)
}

function close() {
  emit('update:recordId', '')
}
// A Record action created another Record (a payment): the Record it ran on has
// new totals, so reload the list behind it and, on the record page, the form.
async function onActionDone() {
  const type = props.recordType
  if (!type) return
  afterWrite(type.name)
  void load(false)
  if (editing.value !== null && editing.value !== 'new') {
    try {
      const res = await recordClient.getRecord({ recordTypeKey: type.name, id: editing.value.id })
      if (res.record) open(res.record)
    } catch (err) {
      toast.error(message(err))
    }
  }
}

watch(() => [props.recordId, props.recordType?.name] as const, async ([id]) => {
  const recordType = props.recordType
  if (!id || !recordType) { editing.value = null; return }
  if (id === 'new') { open('new'); return }
  if (editing.value !== null && editing.value !== 'new' && editing.value.id === id) return
  const known = records.value.find((item) => item.id === id)
  if (known) { open(known); return }
  try {
    const res = await recordClient.getRecord({ recordTypeKey: recordType.name, id })
    if (res.record && props.recordId === id) open(res.record)
  } catch (err) {
    toast.error(message(err))
    close()
  }
}, { immediate: true })

async function loadHistory(record: RecordMessage) {
  const recordType = props.recordType
  // Reading the history needs the audit action, so skip it rather than show an error.
  if (!recordType || !can('audit')) return
  try {
    const res = await recordClient.listRecordHistory({ recordTypeKey: recordType.name, id: record.id })
    if (editing.value !== 'new' && editing.value?.id === record.id) history.value = res.events
    if (!recordType.submittable) return
    const [versionRes, activityRes] = await Promise.all([
      recordClient.listRecordVersions({ recordTypeKey: recordType.name, id: record.id }),
      recordClient.listRecordActivity({ recordTypeKey: recordType.name, id: record.id }),
    ])
    if (editing.value !== 'new' && editing.value?.id === record.id) { versions.value = versionRes.versions; activity.value = activityRes.events }
  } catch (err) {
    toast.error(`Could not load history: ${message(err)}`)
  }
}

const labels = computed(() => new Map(props.recordType?.fields.map((field) => [field.name, field.label]) ?? []))

const historyActions: Record<string, string> = { created: 'Created', updated: 'Updated', deleted: 'Deleted', submitted: gloss('submitted').label, cancelled: gloss('cancelled').label, name_override: 'Name set by hand' }
function describe(event: RecordEvent) {
  const action = historyActions[event.action] ?? event.action
  const fields = event.changedFields.map((key) => labels.value.get(key) ?? key)
  return fields.length > 0 && event.action === 'updated' ? `${action} ${fields.join(', ')}` : action
}
// One line per field of an Audit Log row: the old and new value. Rows imported
// from before the Audit Log name the field only.
function describeChange(change: FieldChange): string {
  const name = labels.value.get(change.field) ?? (change.field === 'docstate' ? 'Status' : change.field === 'name' ? 'Name' : change.field)
  if (change.masked) return `${name}: hidden at your permission level`
  if (change.oldValue === undefined && change.newValue === undefined) return name
  const show = (value: string | undefined) => (value === undefined || value === '' ? 'empty' : change.field === 'docstate' ? stateLabels[Number(value)] ?? value : value)
  return `${name}: ${show(change.oldValue)} → ${show(change.newValue)}`
}

function clear(target: Record<string, unknown>) {
  for (const key of Object.keys(target)) delete target[key]
}

function open(record: RecordMessage | 'new') {
  if (!props.recordType) return
  editing.value = record
  remoteChange.value = null
  history.value = []
  versions.value = []
  activity.value = []
  clear(texts); clear(checks); clear(images); clear(errors); clear(states); touched.clear()
  lastPreview = ''
  parentId.value = record === 'new' ? '' : record.parentId
  manualName.value = ''
  for (const field of props.recordType.fields) {
    const kind = record === 'new' ? undefined : record.values[field.name]?.kind
    // A new record shows the default the server will fill in.
    if (field.type === 'Checkbox') checks[field.name] = kind?.case === 'boolValue' ? kind.value : record === 'new' && field.default === 'true'
    else if (field.type === 'Image') images[field.name] = kind?.case === 'imageValue' ? { path: kind.value.path, hash: kind.value.hash, altText: kind.value.altText } : null
    else texts[field.name] = kind?.case === 'stringValue' ? kind.value : record === 'new' ? field.default ?? '' : ''
  }
  // A new record made under a selected scope starts linked to it.
  if (record === 'new') {
    Object.assign(texts, scopePrefill(props.recordType, viewScope.scopeTypeKey.value, viewScope.selectedId.value, texts))
    // A hub's parent link wins over the scope link when both name a field.
    for (const [name, value] of Object.entries(props.prefill)) if (value && name in texts) texts[name] = value
  }
  previewOpen.value = false
  booksOpen.value = false
  if (record !== 'new') void loadHistory(record)
  void loadPostingStatus()
  schedulePreview(0)
  void evaluateVisibility()
}

// Read-only fields take only their default, and a set-once field is fixed
// after it has a value. The server enforces both.
function locked(field: Field): boolean {
  if (field.read_only || isCalculated(field) || states[field.name]?.readOnly) return true
  if (!fieldEditable(field, submittable.value, docstate.value)) return true
  if (!field.set_once || editing.value === null || editing.value === 'new') return false
  const kind = editing.value.values[field.name]?.kind
  if (field.type === 'Image') return kind?.case === 'imageValue'
  return kind?.case === 'stringValue' || kind?.case === 'boolValue'
}

// Document lifecycle: only the kernel moves a document between these states.
const submittable = computed(() => props.recordType?.submittable === true)
const docstate = computed(() => editing.value === null || editing.value === 'new' ? docstates.draft : editing.value.docstate)
const stateLabels = [gloss('draft').label, gloss('submitted').label, gloss('cancelled').label]
const stateLabel = computed(() => stateLabels[docstate.value] ?? '')
const editable = computed(() => !submittable.value || docstate.value !== docstates.cancelled)
const isExisting = computed(() => editing.value !== null && editing.value !== 'new')
const activityLabels: Record<string, string> = { submitted: gloss('submitted').label, cancelled: gloss('cancelled').label, amended: gloss('amended').label, amended_from: 'Created by amending', edited_after_submit: 'Edited after submit' }
function describeActivity(event: ActivityEvent) {
  const fields = event.changedFields.map((key) => labels.value.get(key) ?? key)
  const label = activityLabels[event.event] ?? event.event
  return fields.length > 0 ? `${label}: ${fields.join(', ')}` : label
}
const isChild = computed(() => props.recordType?.kind === 'child')
const isSetting = computed(() => props.recordType?.kind === 'setting')
const parentKey = computed(() => props.recordType?.parent_record_type ?? '')
const parentLabel = computed(() => props.recordTypes?.find((item) => item.name === parentKey.value)?.label ?? 'owning record')
// A Link field names its target by key; the picker shows the Record Type's label.
function targetLabel(field: Field): string {
  return props.recordTypes?.find((item) => item.name === field.target_record_type)?.label ?? field.target_record_type ?? 'linked record'
}
const allowsManualName = computed(() => props.recordType?.allow_manual_name === true && props.recordType.submittable === true)
// A Setting holds one record, so creating is offered only while it is empty.
// can reports whether the signed-in user's Grants allow an action here. The
// server checks again on every call; this only hides what would be refused.
function can(action: string): boolean {
  return props.recordType?.access?.actions.includes(action) ?? true
}
const canCreate = computed(() => can('create') && (!isSetting.value || (records.value.length === 0 && !loading.value && !loadError.value)))

// Link cells show the linked Record's label, never its ID. Labels load once
// per page of Records and fill in as they arrive. Stock columns total each
// Record's bins across companies and locations the same way. The columns
// appear once ListBins answers and a Record on the page holds a bin; cells
// show the total or 0 and never stay blank.
const linkLabels = ref<Record<string, string>>({})
const stockBalances = ref<Record<string, { onHand: string; available: string }>>({})
const loadStock = createStockBalances((req) => stockClient.listBins(req))
watch([records, () => props.canStock], async ([items, canStock]) => {
  if (!canStock || items.length === 0) return
  const totals = await loadStock(items.map((record) => record.id))
  if (totals) stockBalances.value = { ...stockBalances.value, ...totals }
}, { immediate: true })
watch(records, async (items) => {
  if (!props.recordType) return
  for (const field of props.recordType.fields) {
    if (field.type !== 'Link' || !field.target_record_type) continue
    const ids = items.flatMap((record) => { const kind = record.values[field.name]?.kind; return kind?.case === 'stringValue' ? [kind.value] : [] })
    if (ids.length === 0) continue
    try {
      const found = await resolveRecords(field.target_record_type, ids)
      linkLabels.value = { ...linkLabels.value, ...Object.fromEntries([...found].map(([id, item]) => [id, labelWithState(item)])) }
    } catch {
      // The cell stays empty; opening the Record shows the error toast if the lookup keeps failing.
    }
  }
}, { immediate: true })

// Right context column: from 1280 px a row click selects the row and shows its
// summary beside the table; narrower screens keep opening the record. The
// summary leaves out fields with no value.
const contextColumn = useContextColumn()
const contextId = ref('')
// The column's record holds the last one shown until the next resolves, and an
// id off the loaded page is fetched, so the column is never emptied or remounted.
const { record: contextRecord } = useShownRecord(contextId, records, async (id) => {
  const type = props.recordType
  if (!type) return null
  const res = await recordClient.getRecord({ recordTypeKey: type.name, id })
  return res.record ?? null
})
const contextHistory = ref<{ id: string; events: RecordEvent[]; state: 'loading' | 'ready' | 'denied' | 'error' }>({ id: '', events: [], state: 'ready' })
// Row click, the stepper and the keyboard all pick the record through here.
function setContext(id: string) { contextId.value = id }
function onRowClick(record: RecordMessage) {
  if (contextColumn.available.value) setContext(record.id)
  else openRecord(record)
}
function closeContext() { contextId.value = '' }
watch(() => props.recordType?.name, closeContext)
async function loadContextHistory(id: string, quiet = false) {
  const recordType = props.recordType
  if (!id || !recordType) return
  if (!can('audit')) { contextHistory.value = { id, events: [], state: 'denied' }; return }
  if (!quiet || contextHistory.value.id !== id) contextHistory.value = { id, events: [], state: 'loading' }
  try {
    const res = await recordClient.listRecordHistory({ recordTypeKey: recordType.name, id })
    if (contextId.value === id) contextHistory.value = { id, events: res.events, state: 'ready' }
  } catch {
    if (contextId.value === id) contextHistory.value = { id, events: [], state: 'error' }
  }
}
watch(contextId, (id) => { void loadContextHistory(id) })
// A chart for what sits under the selected record: its lines by what they add
// up to, or a running total over time when they carry dates. buildContextChart
// shows nothing unless the lines add up to the record's own total.
const contextChart = ref<ContextChart | null>(null)
let contextChartRequest = 0
// Runs once the shown record is the selected one, so the parent's total is at hand.
async function loadContextChart(id: string, keep = false) {
  if (!keep) contextChart.value = null
  const request = ++contextChartRequest
  const parentType = props.recordType
  if (!id || !parentType) return
  for (const child of childTypes.value.filter((type) => type.kind === 'child')) {
    try {
      const res = await recordClient.listRecords({ recordTypeKey: child.name, parentId: id, pageSize: 50 })
      if (request !== contextChartRequest) return
      // The lines name themselves by linked records (an item), which this page has not resolved.
      const labels: Record<string, string> = {}
      for (const field of child.fields) {
        if (field.type !== 'Link' || !field.target_record_type) continue
        const ids = res.records.flatMap((row) => { const kind = row.values[field.name]?.kind; return kind?.case === 'stringValue' ? [kind.value] : [] })
        if (ids.length === 0) continue
        const found = await resolveRecords(field.target_record_type, ids)
        for (const [linkId, item] of found) labels[linkId] = labelWithState(item)
      }
      if (request !== contextChartRequest) return
      const parent = contextRecord.value
      if (!parent || parent.id !== id) return
      const chart = buildContextChart({ parent, parentType, child, rows: res.records, linkLabels: labels, complete: res.nextPageToken === '' })
      if (chart) { contextChart.value = chart; return }
    } catch {
      // No chart; the record's own details still show.
    }
  }
}
watch(() => (contextRecord.value?.id === contextId.value ? contextId.value : ''), (id) => { void loadContextChart(id) })
const contextTitle = computed(() => {
  const record = contextRecord.value
  const type = props.recordType
  if (!record || !type) return ''
  // The label field first, then the first field that reads as a name: never an ID.
  const ordered = [...type.fields].sort((a, b) => Number(b.name === type.label_field) - Number(a.name === type.label_field))
  for (const field of ordered) {
    if (field.type === 'Image') continue
    const text = recordFieldText(field, record, linkLabels.value)
    if (text !== '' && !looksLikeId(text)) return text
  }
  return 'Untitled'
})
const contextFacts = computed<ContextFact[]>(() => {
  const record = contextRecord.value
  const type = props.recordType
  if (!record || !type) return []
  const primary = type.label_field || type.fields[0]?.name
  return type.fields
    .filter((field) => field.name !== primary && field.type !== 'Image')
    .map((field) => contextFact(field, record, linkLabels.value))
    .filter((fact) => fact.text !== '')
})
const contextImages = computed<ContextImage[]>(() => {
  const record = contextRecord.value
  const type = props.recordType
  if (!record || !type) return []
  return type.fields.flatMap((field) => {
    const image = field.type === 'Image' ? recordImageValue(field, record) : null
    return image ? [{ path: image.path, alt: image.altText, label: field.label }] : []
  })
})
const contextIndex = computed(() => records.value.findIndex((item) => item.id === contextId.value))
const contextPosition = computed(() => (contextIndex.value >= 0 ? `${contextIndex.value + 1} of ${records.value.length}` : ''))
function stepContext(by: number) {
  const next = records.value[contextIndex.value + by]
  if (next) setContext(next.id)
}
const contextMeta = computed(() => {
  const record = contextRecord.value
  if (!record) return ''
  return `Last edited ${relativeTime(record.updatedAt)}${record.modifiedBy ? ` by ${record.modifiedBy}` : ''}`
})
const contextMetaTitle = computed(() => (contextRecord.value ? formatWhenFull(contextRecord.value.updatedAt) : ''))
const contextStatus = computed(() => {
  const record = contextRecord.value
  if (!record || !submittable.value) return null
  return { key: ['draft', 'submitted', 'cancelled'][record.docstate] ?? '', label: stateLabels[record.docstate] ?? '' }
})
// One line per history row, tidied by activityText.ts: who, what they did in
// everyday words with short values, and how long ago. The whole change opens on click.
const sentenceVerbs: Record<string, string> = { created: 'created this record', deleted: 'deleted this record', name_override: 'set the name by hand', submitted: `${gloss('submitted').label.toLowerCase()} this record`, cancelled: `${gloss('cancelled').label.toLowerCase()} this record` }
const activityWords = computed<ActivityWords>(() => ({
  labelOf: (field) => labels.value.get(field) ?? (field === 'docstate' ? 'Status' : field === 'name' ? 'Name' : field),
  valueOf: (field, value) => (field === 'docstate' ? stateLabels[Number(value)] ?? value : value),
  verbs: sentenceVerbs,
}))
function activityLines(events: RecordEvent[]): ContextLine[] {
  const input: ActivityInput[] = events.map((event) => ({
    action: event.action,
    actor: event.actor,
    at: event.at,
    changedFields: [...event.changedFields],
    changes: event.changes.map((change) => ({ field: change.field, oldValue: change.oldValue, newValue: change.newValue, masked: change.masked })),
  }))
  return tidyActivity(input, activityWords.value).map((line) => ({ key: `${line.at}:${line.kind}:${line.text}`, kind: line.kind, actor: line.actor, text: line.text, when: relativeTime(line.at), whenFull: formatWhenFull(line.at), changes: line.full, long: line.clipped }))
}
const contextActivity = computed<ContextLine[]>(() => contextHistory.value.id === contextId.value
  ? activityLines(newestFirst(contextHistory.value.events))
  : [])
const contextActivityNote = computed(() => {
  if (!contextId.value || contextHistory.value.id !== contextId.value) return ''
  if (contextHistory.value.state === 'loading') return 'Loading activity…'
  if (contextHistory.value.state === 'error') return 'Activity could not be loaded.'
  return ''
})
const tableColumns = computed(() => props.recordType
  ? buildRecordColumns({
    fields: humanFields(props.recordType.fields, records.value, linkLabels.value),
    submittable: submittable.value,
    linkLabels: linkLabels.value,
    primaryField: props.recordType.label_field,
    updatedLine: () => '',
    stockBalances: props.canStock && pageHasStock(stockBalances.value, records.value) ? stockBalances.value : undefined,
  })
  : [])
const recordFilters = computed<TableFilter[]>(() => submittable.value
  ? [{ id: 'status', label: 'Status', options: [{ value: '0', label: gloss('draft').label }, { value: '1', label: gloss('submitted').label }, { value: '2', label: gloss('cancelled').label }], selected: statusSelected.value }]
  : [])

const bulkDeleting = ref(false)
const confirmingBulkDelete = ref(false)
const bulkActions = computed<ActionItem[]>(() => [
  { id: 'delete', label: 'Delete', kind: 'destructive', icon: 'trash-2', busy: bulkDeleting.value },
])
const pendingDelete = ref<RecordMessage | null>(null)
const confirmingSingleDelete = computed({
  get: () => pendingDelete.value !== null,
  set: (open: boolean) => { if (!open) pendingDelete.value = null },
})

function rowActions(target: RecordMessage): ActionItem[] {
  const settled = submittable.value && target.docstate !== docstates.draft
  return [
    { id: 'open', label: 'Open', kind: 'quiet', icon: 'eye' },
    {
      id: 'delete',
      label: 'Delete',
      kind: 'destructive',
      icon: 'trash-2',
      disabledReason: isSetting.value ? 'A setting is edited, not deleted.' : settled ? 'Only a draft can be deleted.' : null,
    },
  ]
}

function onRowAction(id: string, target: RecordMessage) {
  if (id === 'open') openRecord(target)
  else if (id === 'delete') pendingDelete.value = target
}

function onBulkAction(id: string) {
  if (id === 'delete') confirmingBulkDelete.value = true
}

// After a delete the page reloads; a page left empty steps back first.
function reloadAfterDelete() {
  if (records.value.length <= 1 && page.value > 1) page.value -= 1
  void load(false)
}

async function deleteOne(target: RecordMessage) {
  const recordType = props.recordType
  if (!recordType) return
  busy.value = true
  try {
    await recordClient.deleteRecord({ recordTypeKey: recordType.name, id: target.id, expectedRevision: target.revision })
    selectedIds.value = selectedIds.value.filter((id) => id !== target.id)
    knownRevisions.delete(target.id)
    afterWrite(recordType.name)
    toast.success('Record deleted.')
    reloadAfterDelete()
  } catch (err) {
    reportWriteError(err)
  } finally {
    pendingDelete.value = null
    busy.value = false
  }
}

async function deleteSelected() {
  const recordType = props.recordType
  const ids = [...selectedIds.value]
  if (!recordType || ids.length === 0) return
  bulkDeleting.value = true
  let done = 0
  let failed = 0
  for (const id of ids) {
    try {
      let revision = knownRevisions.get(id)
      if (revision === undefined) {
        const res = await recordClient.getRecord({ recordTypeKey: recordType.name, id })
        revision = res.record?.revision
      }
      if (revision === undefined) throw new Error('Record not found.')
      await recordClient.deleteRecord({ recordTypeKey: recordType.name, id, expectedRevision: revision })
      knownRevisions.delete(id)
      done += 1
    } catch {
      failed += 1
    }
  }
  bulkDeleting.value = false
  confirmingBulkDelete.value = false
  selectedIds.value = []
  afterWrite(recordType.name)
  if (failed === 0) toast.success(done === 1 ? 'Record deleted.' : `${done} records deleted.`)
  else if (done === 0) toast.error(failed === 1 ? 'Could not delete the record.' : `Could not delete ${failed} records.`)
  else toast.error(`Deleted ${done} of ${done + failed} records; the rest could not be deleted.`)
  void load(true)
}

function fieldLabel(field: Field): string {
  if (field.type === 'Money' && field.currency) return `${field.label} (${field.currency})`
  if (field.type === 'Quantity' && field.uom) return `${field.label} (${field.uom})`
  return field.label
}

// A field may be required by its required_if rule as well as by its own flag.
function effective(field: Field): Field {
  return states[field.name]?.required && !field.required ? { ...field, required: true } : field
}
// The form renders the layout's sections (B9); without a layout every field
// renders in definition order in one column.
const plannedSections = computed<PlannedSection[]>(() => planSections(props.recordType?.layout, props.recordType?.fields ?? []))
// Section visibility runs against the record being edited. New records and
// failures show the section: visibility only hides, so it must never hide on
// a doubt. Draft values do not re-evaluate it; saving re-opens the record
// and runs it again.
const hiddenSections = reactive<Record<number, boolean>>({})
let visibilityRequest = 0
const visibleSections = computed(() => plannedSections.value.filter((_, index) => !hiddenSections[index]))
async function evaluateVisibility() {
  const recordType = props.recordType
  const current = editing.value
  const request = ++visibilityRequest
  clear(hiddenSections)
  if (!recordType || !current || current === 'new') return
  await Promise.all(plannedSections.value.map(async (section, index) => {
    if (!section.visibility.trim()) return
    try {
      const res = await recordClient.evaluateExpression({ recordTypeKey: recordType.name, expression: section.visibility, id: current.id })
      if (request !== visibilityRequest || editing.value !== current) return
      if (res.evaluated && !res.isNull && res.value === 'false') hiddenSections[index] = true
    } catch {
      // A section that cannot be judged stays visible.
    }
  }))
}
// The template reads the shared span rule through this alias.
const spanClass = itemSpanClass
const hasExpressions = computed(() => props.recordType?.fields.some((field) => field.formula || field.required_if || field.read_only_if || field.validate || field.depends_on) ?? false)
function schedulePreview(delay = 250) {
  clearTimeout(previewTimer)
  if (!hasExpressions.value || !editing.value) return
  previewTimer = setTimeout(() => { void preview() }, delay)
}
async function preview() {
  const recordType = props.recordType
  const current = editing.value
  if (!recordType || !current) return
  const values = Object.fromEntries(recordType.fields.filter((field) => !isCalculated(field)).map((field) => [field.name, toValue(field)]))
  const id = current === 'new' ? '' : current.id
  const payload = JSON.stringify([id, Object.entries(values).map(([key, value]) => [key, value.kind.value])])
  if (payload === lastPreview) return
  lastPreview = payload
  const request = ++previewRequest
  try {
    const res = await recordClient.previewRecord({ recordTypeKey: recordType.name, id, values })
    if (request !== previewRequest || editing.value !== current) return
    for (const [key, value] of Object.entries(res.computed)) texts[key] = value.kind.case === 'stringValue' ? value.kind.value : ''
    clear(states)
    for (const state of res.states) states[state.key] = state
  } catch {
    // The preview is a hint; the server still checks every save.
  }
}
watch([texts, checks, images], () => schedulePreview(), { deep: true })
function check(field: Field) {
  const problem = field.type === 'Image'
    ? validateImageValue(effective(field), images[field.name] ?? null)
    : validateField(effective(field), texts[field.name] ?? '')
  if (problem) errors[field.name] = problem
  else delete errors[field.name]
}

function onBlur(field: Field) {
  touched.add(field.name)
  check(field)
}

function onInput(field: Field) {
  if (touched.has(field.name) || errors[field.name]) check(field)
}

async function focusFirstError() {
  await nextTick()
  formRef.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
}

// Server validation messages start with the field label; show them under that field.
function placeServerError(err: unknown): boolean {
  if (!(err instanceof ConnectError) || err.code !== Code.InvalidArgument || !props.recordType) return false
  if (isChild.value && /owner|owns it|parent/i.test(err.rawMessage)) {
    errors.parent_id = `${err.rawMessage.charAt(0).toUpperCase()}${err.rawMessage.slice(1)}.`
    void focusFirstError()
    return true
  }
  if (/name/i.test(err.rawMessage) && allowsManualName.value && editing.value === 'new' && !props.recordType.fields.some((item) => err.rawMessage.startsWith(item.label))) {
    errors.manual_name = `${err.rawMessage.charAt(0).toUpperCase()}${err.rawMessage.slice(1)}.`
    void focusFirstError()
    return true
  }
  const field = props.recordType.fields.find((item) => err.rawMessage.startsWith(item.label))
  if (!field) return false
  errors[field.name] = `${err.rawMessage.charAt(0).toUpperCase()}${err.rawMessage.slice(1)}.`
  void focusFirstError()
  return true
}

function reportWriteError(err: unknown) {
  if (placeServerError(err)) return
  if (err instanceof ConnectError && err.code === Code.Aborted) toast.error(message(err), { action: { label: 'Reload', onClick: () => { void reloadRecord() } } })
  else toast.error(message(err))
}

function toValue(field: Field): FieldValue {
  if (field.type === 'Checkbox') return create(FieldValueSchema, { kind: { case: 'boolValue', value: checks[field.name] ?? false } })
  if (field.type === 'Image') {
    const image = images[field.name] ?? null
    return create(FieldValueSchema, image ? { kind: { case: 'imageValue', value: { path: image.path, hash: image.hash, altText: image.altText } } } : { kind: { case: 'nullValue', value: true } })
  }
  const text = (texts[field.name] ?? '').trim()
  return create(FieldValueSchema, text ? { kind: { case: 'stringValue', value: text } } : { kind: { case: 'nullValue', value: true } })
}

async function submit() {
  const recordType = props.recordType
  if (!editing.value || !recordType || !keyMatchesRoute(recordType.name, props.recordTypeKey)) return
  for (const field of recordType.fields) { touched.add(field.name); if (!locked(field) && !states[field.name]?.hidden) check(field) }
  if (editing.value === 'new' && isChild.value && !parentId.value.trim()) errors.parent_id = `Choose the ${parentLabel.value} this belongs to.`
  if (editing.value === 'new' && allowsManualName.value) {
    const problem = validateManualName(manualName.value)
    if (problem) errors.manual_name = problem
  }
  if (Object.keys(errors).length > 0) { await focusFirstError(); return }
  busy.value = true
  const values = Object.fromEntries(recordType.fields.filter((field) => !locked(field) && !states[field.name]?.hidden).map((field) => [field.name, toValue(field)]))
  try {
    if (editing.value === 'new') {
      const created = await recordClient.createRecord({ recordTypeKey: props.recordTypeKey, values, parentId: isChild.value ? parentId.value.trim() : '', name: allowsManualName.value ? manualName.value.trim() : '' })
      if (created.record) publishLocal({ typeKey: recordType.name, id: created.record.id, revision: created.record.revision, kind: 'created' })
      afterWrite(recordType.name)
      toast.success('Record created.')
      void load(true)
      close()
    } else {
      const current = editing.value
      const res = await recordClient.updateRecord({ recordTypeKey: props.recordTypeKey, id: current.id, expectedRevision: current.revision, values })
      const updated = res.record
      if (updated) {
        open(updated)
        records.value = records.value.map((row) => (row.id === updated.id && updated.revision >= row.revision ? updated : row))
        knownRevisions.set(updated.id, updated.revision)
        publishLocal({ typeKey: recordType.name, id: updated.id, revision: updated.revision, kind: 'updated' })
      }
      afterWrite(recordType.name)
      toast.success('Record saved.')
      void load(false)
    }
  } catch (err) {
    reportWriteError(err)
  } finally {
    busy.value = false
  }
}

type Transition = 'submit' | 'cancel' | 'amend'
const transitionText: Record<Transition, string> = { submit: 'Document submitted.', cancel: 'Document cancelled.', amend: 'Amended draft created.' }
const confirmingSubmit = ref(false)
const confirmingCancel = ref(false)
const confirmingDelete = ref(false)
async function runTransition(action: Transition, approvedHash = '') {
  const recordType = props.recordType
  if (!editing.value || editing.value === 'new' || !recordType) return
  const current = editing.value
  // A submit from the preview dialog carries the approved plan hash, so a
  // plan that changed underneath is refused for review (R6.15).
  const request = { recordTypeKey: recordType.name, id: current.id, expectedRevision: current.revision, ...(action === 'submit' && approvedHash ? { postingPreviewHash: approvedHash } : {}) }
  busy.value = true
  try {
    const record = action === 'submit' ? (await recordClient.submitRecord(request)).record
      : action === 'cancel' ? (await recordClient.cancelRecord(request)).record
      : (await recordClient.amendRecord(request)).record
    if (record) {
      const fresh = record
      // An amend returns the new draft; the other two return the changed document.
      if (action === 'amend') {
        emit('update:recordId', fresh.id)
        void load(true)
      } else {
        open(fresh)
        void load(false)
      }
    }
    if (record) publishLocal({ typeKey: recordType.name, id: record.id, revision: record.revision, kind: action === 'submit' ? 'submitted' : action === 'cancel' ? 'cancelled' : 'created' })
    afterWrite(recordType.name)
    toast.success(transitionText[action])
  } catch (err) {
    // A blocked books entry reads as a plain sentence; anything else keeps
    // its own error path. A stale preview refreshes itself so the new plan
    // is ready to review.
    const blocked = action === 'amend' ? null : postingBlockedMessage(err, action)
    if (blocked) {
      toast.error(blocked)
      if (previewOpen.value && err instanceof ConnectError && err.rawMessage.includes('changed since it was previewed')) void loadPreview()
    } else reportWriteError(err)
  } finally {
    confirmingSubmit.value = false
    confirmingCancel.value = false
    busy.value = false
  }
}
async function reloadRecord() {
  const recordType = props.recordType
  if (!editing.value || editing.value === 'new' || !recordType) return
  try {
    const res = await recordClient.getRecord({ recordTypeKey: recordType.name, id: editing.value.id })
    if (res.record) {
      open(res.record)
      toast.info('Record reloaded with the latest changes.')
      void load(false)
    }
  } catch (err) {
    toast.error(message(err))
  }
}

async function remove() {
  const recordType = props.recordType
  if (!editing.value || editing.value === 'new' || !recordType) return
  const current = editing.value
  busy.value = true
  try {
    await recordClient.deleteRecord({ recordTypeKey: recordType.name, id: current.id, expectedRevision: current.revision })
    knownRevisions.delete(current.id)
    selectedIds.value = selectedIds.value.filter((id) => id !== current.id)
    publishLocal({ typeKey: recordType.name, id: current.id, revision: current.revision + 1n, kind: 'deleted' })
    afterWrite(recordType.name)
    toast.success('Record deleted.')
    reloadAfterDelete()
    close()
  } catch (err) {
    reportWriteError(err)
  } finally {
    confirmingDelete.value = false
    busy.value = false
  }
}

function inputType(field: Field) {
  return field.type === 'Email' ? 'email' : field.type === 'Phone' ? 'tel' : 'text'
}

// A calculated field shows the server's formula error until it validates.
function calculatedError(field: Field): string | undefined {
  return states[field.name]?.error && isCalculated(field) ? states[field.name]?.error : undefined
}

// Books entries (G6.10): what submitting recorded for a submittable
// document. The buttons stay hidden without ledger:read; the server checks
// that Grant and the document read Grant on every call.
const canSeePosting = computed(() => props.canLedger === true && submittable.value)
// One page of lines or attempts; the server default is 50.
const postingPageSize = 50

// Posting status: one row per posted group, loaded with the document so
// the badge beside the lifecycle state is there when the page settles. A
// failure hides the badge; the sheet shows the error with a retry.
const postingGroups = ref<PostingGroupStatus[]>([])
const postingStatusState = ref<'idle' | 'loading' | 'ready' | 'error'>('idle')
let statusRequest = 0
async function loadPostingStatus() {
  const recordType = props.recordType
  const current = editing.value
  if (!recordType || !current || current === 'new' || !canSeePosting.value || docstate.value === docstates.draft) {
    postingGroups.value = []
    postingStatusState.value = 'idle'
    return
  }
  const request = ++statusRequest
  postingStatusState.value = 'loading'
  try {
    const res = await ledgerClient.getPostingStatus({ recordTypeKey: recordType.name, id: current.id })
    if (request !== statusRequest) return
    postingGroups.value = res.groups
    postingStatusState.value = 'ready'
  } catch {
    if (request !== statusRequest) return
    postingGroups.value = []
    postingStatusState.value = 'error'
  }
}
// The badge beside the lifecycle state. A document whose submit groups all
// unwound reads Reversed; anything recorded reads Recorded in the books.
const booksBadge = computed<null | { status: string; label: string }>(() => {
  if (postingStatusState.value !== 'ready') return null
  const submits = postingGroups.value.filter((group) => group.event === 'submit')
  if (submits.length === 0) return null
  return submits.every((group) => group.reversed)
    ? { status: 'reversed', label: 'Reversed' }
    : { status: 'submitted', label: gloss('posted').label }
})
function groupTitle(group: PostingGroupStatus): string {
  const event = group.event === 'cancel' ? 'Reversal' : gloss('submitted').label
  const parts = [`Version ${group.revision}`, event]
  if (group.book) parts.push(`Book ${group.book}`)
  return parts.join(' · ')
}
function groupDetail(group: PostingGroupStatus): string {
  const lines = group.rowCount === BigInt(1) ? '1 line' : `${group.rowCount} lines`
  return `${lines} · ${when.format(new Date(group.postedAt))}`
}

// Preview: what submitting this draft would record (R6.14). The hash goes
// back with the submit, so a plan that changed underneath is refused for
// review instead of recording unseen lines (R6.15).
const previewOpen = ref(false)
const previewPlans = ref<PostingPlan[]>([])
const previewHash = ref('')
const previewState = ref<'idle' | 'loading' | 'ready' | 'error' | 'denied'>('idle')
const previewError = ref('')
async function openPreview() {
  previewOpen.value = true
  await loadPreview()
}
async function loadPreview() {
  const recordType = props.recordType
  const current = editing.value
  if (!recordType || !current || current === 'new') return
  previewState.value = 'loading'
  previewError.value = ''
  try {
    const res = await ledgerClient.previewPosting({ recordTypeKey: recordType.name, id: current.id })
    previewPlans.value = res.plans
    previewHash.value = res.planHash
    previewState.value = 'ready'
  } catch (err) {
    previewPlans.value = []
    previewHash.value = ''
    if (err instanceof ConnectError && err.code === Code.PermissionDenied) {
      previewState.value = 'denied'
    } else {
      previewState.value = 'error'
      previewError.value = postingPreviewBlocked(err) ?? message(err)
    }
  }
}
// One caption under a leg's account: dimensions, foreign amount and
// quantity, whichever the leg carries.
function legDetail(line: PostingPlanLine | LedgerRow): string {
  const parts: string[] = []
  const dimensions = Object.entries(line.dimensions ?? {}).map(([key, value]) => `${key}: ${value}`).join(' · ')
  if (dimensions) parts.push(dimensions)
  if (line.txnCurrency) {
    const txn = amountText(line.txnDebit) || amountText(line.txnCredit)
    if (txn) parts.push(`${txn} ${line.txnCurrency}`)
  }
  if (line.quantity) parts.push(line.quantityUom ? `Qty ${line.quantity} ${line.quantityUom}` : `Qty ${line.quantity}`)
  return parts.join(' · ')
}

// The Books entries sheet: posted lines and attempts for a submitted or
// cancelled document. Both lists page with a Show more button.
const booksOpen = ref(false)
const ledgerRows = ref<LedgerRow[]>([])
const ledgerNext = ref('')
const ledgerState = ref<'idle' | 'loading' | 'ready' | 'error' | 'denied'>('idle')
const ledgerError = ref('')
const ledgerMore = ref(false)
const logEntries = ref<PostingLogEntry[]>([])
const logNext = ref('')
const logState = ref<'idle' | 'loading' | 'ready' | 'error' | 'denied'>('idle')
const logError = ref('')
const logMore = ref(false)
async function openBooks() {
  booksOpen.value = true
  await Promise.all([loadLedgerRows(true), loadPostingLog(true)])
}
function denied(err: unknown): boolean {
  return err instanceof ConnectError && err.code === Code.PermissionDenied
}
async function loadLedgerRows(first: boolean) {
  const recordType = props.recordType
  const current = editing.value
  if (!recordType || !current || current === 'new') return
  if (first) {
    ledgerState.value = 'loading'
    ledgerRows.value = []
    ledgerNext.value = ''
  } else {
    ledgerMore.value = true
  }
  ledgerError.value = ''
  try {
    const res = await ledgerClient.listLedgerRows({ recordTypeKey: recordType.name, id: current.id, pageSize: postingPageSize, pageToken: first ? '' : ledgerNext.value })
    ledgerRows.value = first ? res.rows : [...ledgerRows.value, ...res.rows]
    ledgerNext.value = res.nextPageToken
    ledgerState.value = 'ready'
  } catch (err) {
    if (denied(err)) ledgerState.value = 'denied'
    else {
      ledgerState.value = 'error'
      ledgerError.value = message(err)
    }
  } finally {
    ledgerMore.value = false
  }
}
async function loadPostingLog(first: boolean) {
  const recordType = props.recordType
  const current = editing.value
  if (!recordType || !current || current === 'new') return
  if (first) {
    logState.value = 'loading'
    logEntries.value = []
    logNext.value = ''
  } else {
    logMore.value = true
  }
  logError.value = ''
  try {
    const res = await ledgerClient.listPostingLog({ recordTypeKey: recordType.name, id: current.id, pageSize: postingPageSize, pageToken: first ? '' : logNext.value })
    logEntries.value = first ? res.entries : [...logEntries.value, ...res.entries]
    logNext.value = res.nextPageToken
    logState.value = 'ready'
  } catch (err) {
    if (denied(err)) logState.value = 'denied'
    else {
      logState.value = 'error'
      logError.value = message(err)
    }
  } finally {
    logMore.value = false
  }
}
// Nothing recorded anywhere: one quiet empty state instead of three.
const booksEmpty = computed(() => postingStatusState.value === 'ready'
  && ledgerState.value === 'ready' && logState.value === 'ready'
  && postingGroups.value.length === 0 && ledgerRows.value.length === 0 && logEntries.value.length === 0)
function attemptTitle(entry: PostingLogEntry): string {
  const event = entry.event === 'cancel' ? gloss('cancelled').label : gloss('submitted').label
  const parts = [outcomeLabel(entry.outcome), `Version ${entry.revision}`, event]
  if (entry.book) parts.push(`Book ${entry.book}`)
  return parts.join(' · ')
}
function attemptDetail(entry: PostingLogEntry): string {
  const said = entry.message ? `${entry.message} · ` : ''
  return `${said}${entry.actor} · ${when.format(new Date(entry.createdAt))}`
}

// Settle against invoices (G7.7 desk): match a submitted voucher's payment
// against open invoices, or settle standalone for unapplied cash. Company,
// book, control, currency, amount and side prefill from the voucher's
// posting; the party has no posting channel, so the picker asks for it.
// Amounts stay explicit: Split fills the automatic shares into the inputs so
// the user reviews the exact split before Apply.
interface SettleVoucher {
  recordTypeKey: string
  id: string
  revision: number
}
const settleOpen = ref(false)
const settleVoucher = ref<SettleVoucher | null>(null)
const settleCompany = ref('')
const settleBook = ref('')
const settleControl = ref('')
const settleControlHint = ref('')
const settleSide = ref<'' | 'debit' | 'credit'>('')
const settleCurrency = ref('')
const settleAmount = ref('')
const settleDate = ref('')
const settleReason = ref('')
const settlePartyType = ref('')
const settlePartyId = ref('')
const settleRateType = ref('')
const settleGainAccount = ref('')
const settleLossAccount = ref('')
const settleStandaloneType = ref('')
const settleStandaloneId = ref('')
const settleStandaloneRevision = ref('')
const settleItems = ref<OpenItem[]>([])
const settleItemsState = ref<'idle' | 'loading' | 'ready' | 'error'>('idle')
const settleItemsError = ref('')
const settlePicks = reactive<Record<string, { picked: boolean; amount: string }>>({})
const settleFormError = ref('')
const settleApplying = ref(false)
const settleLoadingContext = ref(false)
// Standalone settling needs a submitted document to settle against, so only
// document types offer it.
const canSettleStandalone = computed(() => props.canLedger && props.recordType?.submittable === true)
const settleTypeOptions = computed(() => (props.recordTypes ?? []).map((recordType) => ({ value: recordType.name, label: recordType.label })))
// One settlement covers one side; the list shows that side's lines only.
// Without a side yet, everything shows and the server validates.
const settleVisibleItems = computed(() => settleSide.value === '' ? settleItems.value : settleItems.value.filter((item) => item.side === settleSide.value))
// The settlement company starts as the Workspace's own, never a blank to type.
const settleCompanies = useCompanies()
function resetSettleForm() {
  settleCompany.value = settleCompanies.defaultName.value
  void settleCompanies.load().then(() => { if (!settleCompany.value) settleCompany.value = settleCompanies.defaultName.value })
  settleBook.value = ''
  settleControl.value = ''
  settleControlHint.value = ''
  settleSide.value = ''
  settleCurrency.value = ''
  settleAmount.value = ''
  settleReason.value = ''
  settlePartyType.value = ''
  settlePartyId.value = ''
  settleRateType.value = ''
  settleGainAccount.value = ''
  settleLossAccount.value = ''
  settleStandaloneType.value = ''
  settleStandaloneId.value = ''
  settleStandaloneRevision.value = ''
  settleItems.value = []
  settleItemsState.value = 'idle'
  settleItemsError.value = ''
  for (const key of Object.keys(settlePicks)) delete settlePicks[key]
  settleFormError.value = ''
}
async function openSettle(voucher: SettleVoucher | null) {
  settleVoucher.value = voucher
  resetSettleForm()
  settleDate.value = new Date().toISOString().slice(0, 10)
  settleOpen.value = true
  if (voucher) await prefillSettleContext(voucher)
}
function openSettleForRecord() {
  const recordType = props.recordType
  const current = editing.value
  if (!recordType || !current || current === 'new') return
  void openSettle({ recordTypeKey: recordType.name, id: current.id, revision: Number(current.revision) })
}
function settleSourceLabel(item: OpenItem): string {
  const label = props.recordTypes?.find((recordType) => recordType.name === item.sourceVoucherType)?.label ?? item.sourceVoucherType
  return `${label} ${item.sourceVoucherId.slice(0, 8)}… · line ${item.instalmentNo}`
}
async function prefillSettleContext(voucher: SettleVoucher) {
  settleLoadingContext.value = true
  try {
    const rowsRes = await ledgerClient.listLedgerRows({ recordTypeKey: voucher.recordTypeKey, id: voucher.id, pageSize: 200 })
    const rows = rowsRes.rows.filter((row) => !row.isReversal)
    if (rows.length === 0) {
      settleFormError.value = 'This record recorded nothing to settle against.'
      return
    }
    const companies = [...new Set(rows.map((row) => row.company))]
    if (companies.length === 1) settleCompany.value = companies[0]
    const books = [...new Set(rows.map((row) => row.book).filter((book) => book !== ''))]
    if (books.length === 1) settleBook.value = books[0]
    const accounts = await ledgerClient.listAccounts({ company: rows[0].company })
    const roles = new Map(accounts.accounts.map((account) => [account.name, account.controlRole]))
    const legs = rows.filter((row) => (roles.get(row.account) ?? '') !== '' && (!isZeroAmount(row.debitBase) || !isZeroAmount(row.creditBase)))
    if (legs.length === 0) {
      settleFormError.value = 'This record recorded nothing to settle against.'
      return
    }
    const names = [...new Set(legs.map((row) => row.account))]
    if (names.length === 1) settleControl.value = names[0]
    else settleControlHint.value = `Touched: ${names.join(', ')}`
    const side = deriveSettlementSide(legs.map((row) => ({ debit: row.debitBase, credit: row.creditBase })))
    if (side) settleSide.value = side
    const currencies = [...new Set(legs.map((row) => row.txnCurrency).filter((currency) => currency !== ''))]
    if (currencies.length === 1) settleCurrency.value = currencies[0]
    settleAmount.value = trimAmount(sumAmounts(legs.map((row) => !isZeroAmount(row.debitBase) ? row.debitBase : row.creditBase)))
  } catch (err) {
    settleFormError.value = message(err)
  } finally {
    settleLoadingContext.value = false
  }
}
async function loadSettleItems() {
  if (!settleCompany.value || !settleBook.value || !settlePartyType.value || !settlePartyId.value) return
  settleItemsState.value = 'loading'
  settleItemsError.value = ''
  try {
    const res = await ledgerClient.listOpenItems({ company: settleCompany.value, book: settleBook.value, partyType: settlePartyType.value, partyId: settlePartyId.value })
    settleItems.value = res.items
    for (const key of Object.keys(settlePicks)) delete settlePicks[key]
    for (const item of res.items) settlePicks[item.id] = { picked: true, amount: '' }
    settleItemsState.value = 'ready'
  } catch (err) {
    settleItems.value = []
    settleItemsState.value = 'error'
    settleItemsError.value = message(err)
  }
}
// Split fills the picked-but-empty lines with their proportional shares so
// the computed split sits in the inputs, editable, before Apply.
function splitSettleRemainder() {
  settleFormError.value = ''
  let payment: bigint
  try {
    payment = parseDecimalUnits(settleAmount.value, 6)
  } catch {
    settleFormError.value = 'Enter the payment amount first.'
    return
  }
  if (payment <= 0n) {
    settleFormError.value = 'Enter the payment amount first.'
    return
  }
  let explicit = 0n
  const auto: { id: string; weight: bigint }[] = []
  let picked = 0
  for (const item of settleVisibleItems.value) {
    const pick = settlePicks[item.id]
    if (!pick?.picked) continue
    picked++
    if (pick.amount.trim() === '') {
      auto.push({ id: item.id, weight: parseDecimalUnits(item.residualAmount, 6) })
      continue
    }
    try {
      explicit += parseDecimalUnits(pick.amount, 6)
    } catch {
      settleFormError.value = 'One entered amount is not a number.'
      return
    }
  }
  if (picked === 0) {
    settleFormError.value = 'Pick at least one line to split across.'
    return
  }
  if (auto.length === 0) return
  const remainder = payment - explicit
  if (remainder <= 0n) {
    settleFormError.value = 'The entered amounts already cover the payment.'
    return
  }
  let parts: string[]
  try {
    parts = allocateDecimal(trimAmount(formatUnits(remainder, 6)), auto.map((entry) => entry.weight))
  } catch {
    settleFormError.value = 'Nothing is left to split.'
    return
  }
  auto.forEach((entry, index) => {
    let part = parseDecimalUnits(parts[index], 6)
    if (part > entry.weight) part = entry.weight
    settlePicks[entry.id].amount = trimAmount(formatUnits(part, 6))
  })
}
function settleTargetVoucher(): SettleVoucher | null {
  if (settleVoucher.value) return settleVoucher.value
  if (!settleStandaloneType.value || !settleStandaloneId.value) {
    settleFormError.value = 'Pick the payment record to settle against.'
    return null
  }
  const revision = Number(settleStandaloneRevision.value)
  if (!Number.isInteger(revision) || revision < 1) {
    settleFormError.value = 'Enter the payment version number.'
    return null
  }
  return { recordTypeKey: settleStandaloneType.value, id: settleStandaloneId.value, revision }
}
async function applySettle() {
  settleFormError.value = ''
  const voucher = settleTargetVoucher()
  if (!voucher) return
  let payment: bigint
  try {
    payment = parseDecimalUnits(settleAmount.value, 6)
  } catch {
    settleFormError.value = 'Enter the payment amount first.'
    return
  }
  if (payment <= 0n) {
    settleFormError.value = 'Enter the payment amount first.'
    return
  }
  const items: { itemId: string; amount: string }[] = []
  for (const item of settleVisibleItems.value) {
    const pick = settlePicks[item.id]
    if (!pick?.picked) continue
    if (pick.amount.trim() === '') {
      settleFormError.value = 'Fill every picked line, or split the rest first.'
      return
    }
    let amount: bigint
    try {
      amount = parseDecimalUnits(pick.amount, 6)
    } catch {
      settleFormError.value = 'One entered amount is not a number.'
      return
    }
    if (amount <= 0n) {
      settleFormError.value = 'Amounts must be above zero.'
      return
    }
    if (amount > parseDecimalUnits(item.residualAmount, 6)) {
      settleFormError.value = 'One amount is more than is left to pay.'
      return
    }
    items.push({ itemId: item.id, amount: pick.amount.trim() })
  }
  if (items.length === 0) {
    settleFormError.value = 'Pick at least one line and enter its amount.'
    return
  }
  const fx = settleRateType.value.trim() === '' ? undefined : {
    rateType: settleRateType.value.trim(),
    rateSource: '',
    gainAccount: settleGainAccount.value.trim(),
    lossAccount: settleLossAccount.value.trim(),
  }
  settleApplying.value = true
  try {
    const res = await ledgerClient.applySettlement({
      company: settleCompany.value, book: settleBook.value, partyType: settlePartyType.value, partyId: settlePartyId.value,
      controlAccount: settleControl.value, side: settleSide.value,
      voucherType: voucher.recordTypeKey, voucherId: voucher.id, revision: BigInt(voucher.revision),
      postingDate: settleDate.value, paymentCurrency: settleCurrency.value,
      fx, closeReason: settleReason.value.trim(),
      lines: [{ lineNo: 1, amount: trimAmount(formatUnits(payment, 6)), items }],
    })
    const lines = res.applications.length === 1 ? '1 line' : `${res.applications.length} lines`
    const leftover = res.unapplied.length > 0 ? `, ${trimAmount(sumAmounts(res.unapplied.map((entry) => entry.amount)))} left over` : ''
    toast.success(`Settled ${lines}${leftover}.`)
    settleOpen.value = false
  } catch (err) {
    const blocked = settleBlockedMessage(err)
    if (blocked) toast.error(blocked)
    else reportWriteError(err)
  } finally {
    settleApplying.value = false
  }
}
</script>

<template>
  <section class="page-content view-page">
    <div v-if="!recordType" class="empty-builder">
      <h2>{{ canBuild ? 'Nothing to view yet' : 'You do not have access to any records yet' }}</h2>
      <!-- View hides all Build navigation: only builders get the way back. -->
      <template v-if="canBuild">
        <p>Define the first form in Build, then add its records here.</p>
        <ActionButton kind="secondary" label="Go to Build" icon="hammer" @press="emit('back')" />
      </template>
      <p v-else>You are signed in, but no role gives you access to records. Ask an administrator to assign you a role, then refresh this page.</p>
    </div>

    <template v-else-if="editing">
      <button type="button" class="back-link" @click="close">← {{ recordType.label }}</button>
      <div class="page-title-row">
        <div class="entry-status">
          <h1>{{ editing === 'new' ? 'New record' : 'Edit record' }}</h1>
          <Badge v-if="submittable && isExisting" :variant="docstate === 2 ? 'destructive' : docstate === 1 ? 'default' : 'secondary'">{{ stateLabel }}</Badge>
          <StatusBadge v-if="booksBadge" :status="booksBadge.status" :label="booksBadge.label" />
          <small v-if="submittable && isExisting && editing !== 'new' && editing.name !== editing.id" class="muted-label">{{ editing.name }}</small>
        </div>
        <RecordActions v-if="editing !== 'new' && recordType.actions?.length" :record-type="recordType" :record="editing" :record-types="recordTypes ?? []" @done="onActionDone" />
        <div v-if="submittable && editing !== 'new'" class="lifecycle-actions">
          <ActionButton v-if="docstate === 0 && canSeePosting" kind="secondary" label="Preview books entry" icon="eye" :busy="busy" @press="openPreview" />
          <ActionButton v-if="docstate === 0" kind="primary" label="Submit" icon="send" :busy="busy" @press="confirmingSubmit = true" />
          <ActionButton v-if="docstate !== 0 && canSeePosting" kind="secondary" label="Books entries" icon="book-open" @press="openBooks" />
          <ActionButton v-if="docstate === 1 && canLedger" kind="secondary" label="Settle against invoices" icon="list-checks" @press="openSettleForRecord" />
          <ActionButton v-if="docstate === 1" kind="destructive" label="Cancel document" icon="x" :busy="busy" @press="confirmingCancel = true" />
          <ActionButton v-if="docstate === 2 && recordType.amendable" kind="restore" label="Amend" icon="rotate-ccw" :busy="busy" @press="runTransition('amend')" />
          <ConfirmDialog
            v-model:open="confirmingSubmit"
            title="Submit this document?"
            body="After it is submitted only fields set to allow editing can change. Save any edits first."
            confirm-label="Submit document"
            cancel-label="Not yet"
            confirm-icon="send"
            :danger="false"
            :busy="busy"
            @confirm="runTransition('submit')"
          />
          <ConfirmDialog
            v-model:open="confirmingCancel"
            title="Cancel this document?"
            body="It stays visible as cancelled and cannot be edited. A document that a submitted document links to cannot be cancelled."
            confirm-label="Cancel document"
            cancel-label="Keep it"
            confirm-icon="x"
            :busy="busy"
            @confirm="runTransition('cancel')"
          />
        </div>
      </div>
      <ResponsiveDialog v-model:open="previewOpen" title="Preview the books entry" description="What submitting would record in the books. Nothing is recorded yet." wide>
        <div v-if="previewState === 'loading'" class="grid gap-2" aria-busy="true" aria-label="Loading preview">
          <Skeleton class="h-5 w-40 max-w-full" />
          <Skeleton class="h-16 w-full" />
          <Skeleton class="h-16 w-full" />
        </div>
        <div v-else-if="previewState === 'denied'" class="flex flex-col items-center gap-2 px-6 py-8 text-center">
          <CircleAlert class="size-5 text-muted-foreground" aria-hidden="true" />
          <p class="sheet-lead">You need permission to see the books.</p>
          <p class="muted-label">Ask an owner to grant it.</p>
        </div>
        <div v-else-if="previewState === 'error'" class="flex flex-col items-center gap-2 px-6 py-8 text-center">
          <CircleAlert class="size-5 text-destructive" aria-hidden="true" />
          <p>{{ previewError }}</p>
          <ActionButton kind="secondary" label="Try again" icon="refresh-ccw" @press="loadPreview" />
        </div>
        <div v-else-if="previewPlans.length === 0" class="px-1 py-4 text-center">
          <p class="sheet-lead">There is nothing to record for this document.</p>
          <p class="muted-label mt-1">Submitting it records no books entries.</p>
        </div>
        <div v-else class="grid gap-4">
          <div v-for="plan in previewPlans" :key="`${plan.book}:${plan.postingDate}`" class="grid gap-2">
            <p class="sheet-label"><span v-if="plan.book">Book {{ plan.book }} · </span>{{ plan.postingDate }}</p>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Account</TableHead>
                  <TableHead class="text-right">Debit</TableHead>
                  <TableHead class="text-right">Credit</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow v-for="(line, index) in plan.lines" :key="index">
                  <TableCell>
                    <div class="font-medium">{{ line.accountLabel || line.account }}</div>
                    <div v-if="line.accountLabel" class="muted-label font-mono">{{ line.account }}</div>
                    <div v-if="legDetail(line)" class="muted-label">{{ legDetail(line) }}</div>
                  </TableCell>
                  <TableCell class="text-right tabular-nums">{{ amountText(line.debitBase) || '—' }}</TableCell>
                  <TableCell class="text-right tabular-nums">{{ amountText(line.creditBase) || '—' }}</TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
        </div>
        <template #footer>
          <ActionButton kind="secondary" label="Close" icon="x" :busy="busy" @press="previewOpen = false" />
          <ActionButton v-if="previewState === 'ready' && previewPlans.length > 0" kind="primary" label="Submit document" icon="send" :busy="busy" @press="runTransition('submit', previewHash)" />
        </template>
      </ResponsiveDialog>
      <DetailSheet v-model:open="booksOpen" wide title="Books entries" description="What this document recorded in the books.">
        <template #status>
          <StatusBadge v-if="booksBadge" :status="booksBadge.status" :label="booksBadge.label" />
        </template>
        <div v-if="booksEmpty" class="px-1 py-4 text-center">
          <p class="sheet-lead">Nothing in the books yet.</p>
          <p class="muted-label mt-1">Submitting recorded no books entries for this document.</p>
        </div>
        <template v-else>
          <div>
            <p class="sheet-label">Status</p>
            <div v-if="postingStatusState === 'loading'" class="grid gap-2" aria-busy="true" aria-label="Loading status">
              <Skeleton class="h-12 w-full" />
            </div>
            <div v-else-if="postingStatusState === 'error'" class="flex flex-col items-start gap-2">
              <p class="muted-label">The status did not load.</p>
              <ActionButton kind="secondary" label="Try again" icon="refresh-ccw" @press="loadPostingStatus" />
            </div>
            <ol v-else-if="postingGroups.length > 0" class="entry-markers">
              <li v-for="group in postingGroups" :key="group.postingGroupId">
                <Marker variant="border"><MarkerIcon><BookOpen /></MarkerIcon><MarkerContent><span class="marker-label">{{ groupTitle(group) }}</span>{{ groupDetail(group) }}
                  <StatusBadge v-if="group.reversed" status="reversed" label="Reversed" />
                </MarkerContent></Marker>
              </li>
            </ol>
            <p v-else class="muted-label">Nothing recorded yet.</p>
          </div>
          <div>
            <p class="sheet-label">Lines</p>
            <div v-if="ledgerState === 'loading'" class="grid gap-2" aria-busy="true" aria-label="Loading lines">
              <Skeleton class="h-12 w-full" />
              <Skeleton class="h-12 w-full" />
            </div>
            <div v-else-if="ledgerState === 'denied'" class="flex flex-col items-center gap-2 px-6 py-8 text-center">
              <CircleAlert class="size-5 text-muted-foreground" aria-hidden="true" />
              <p class="sheet-lead">You need permission to see the books.</p>
              <p class="muted-label">Ask an owner to grant it.</p>
            </div>
            <div v-else-if="ledgerState === 'error'" class="flex flex-col items-center gap-2 px-6 py-8 text-center">
              <CircleAlert class="size-5 text-destructive" aria-hidden="true" />
              <p>{{ ledgerError }}</p>
              <ActionButton kind="secondary" label="Try again" icon="refresh-ccw" @press="loadLedgerRows(true)" />
            </div>
            <template v-else-if="ledgerRows.length > 0">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Account</TableHead>
                    <TableHead class="text-right">Debit</TableHead>
                    <TableHead class="text-right">Credit</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  <TableRow v-for="row in ledgerRows" :key="row.id">
                    <TableCell>
                      <div class="font-medium">{{ row.account }}</div>
                      <div class="muted-label">{{ row.postingDate }} · {{ row.period }}</div>
                      <div v-if="legDetail(row)" class="muted-label">{{ legDetail(row) }}</div>
                      <StatusBadge v-if="row.isReversal" status="reversed" label="Reversal" />
                    </TableCell>
                    <TableCell class="text-right tabular-nums">{{ amountText(row.debitBase) || '—' }}</TableCell>
                    <TableCell class="text-right tabular-nums">{{ amountText(row.creditBase) || '—' }}</TableCell>
                  </TableRow>
                </TableBody>
              </Table>
              <div v-if="ledgerNext" class="mt-2">
                <ActionButton kind="secondary" label="Show more lines" icon="chevron-down" :busy="ledgerMore" @press="loadLedgerRows(false)" />
              </div>
            </template>
            <p v-else class="muted-label">No lines recorded.</p>
          </div>
          <div>
            <p class="sheet-label">Attempts</p>
            <div v-if="logState === 'loading'" class="grid gap-2" aria-busy="true" aria-label="Loading attempts">
              <Skeleton class="h-12 w-full" />
              <Skeleton class="h-12 w-full" />
            </div>
            <div v-else-if="logState === 'denied'" class="flex flex-col items-center gap-2 px-6 py-8 text-center">
              <CircleAlert class="size-5 text-muted-foreground" aria-hidden="true" />
              <p class="sheet-lead">You need permission to see the books.</p>
              <p class="muted-label">Ask an owner to grant it.</p>
            </div>
            <div v-else-if="logState === 'error'" class="flex flex-col items-center gap-2 px-6 py-8 text-center">
              <CircleAlert class="size-5 text-destructive" aria-hidden="true" />
              <p>{{ logError }}</p>
              <ActionButton kind="secondary" label="Try again" icon="refresh-ccw" @press="loadPostingLog(true)" />
            </div>
            <template v-else-if="logEntries.length > 0">
              <ol class="entry-markers">
                <li v-for="entry in logEntries" :key="entry.id">
                  <Marker variant="border"><MarkerIcon><Clock /></MarkerIcon><MarkerContent><span class="marker-label">{{ attemptTitle(entry) }}</span>{{ attemptDetail(entry) }}</MarkerContent></Marker>
                </li>
              </ol>
              <div v-if="logNext" class="mt-2">
                <ActionButton kind="secondary" label="Show more attempts" icon="chevron-down" :busy="logMore" @press="loadPostingLog(false)" />
              </div>
            </template>
            <p v-else class="muted-label">No attempts recorded.</p>
          </div>
        </template>
      </DetailSheet>
      <div v-if="remoteChange" class="bg-muted text-foreground mb-3 flex flex-wrap items-center gap-2 rounded-control border px-3 py-2 text-xs" role="status" data-remote-change>
        <span class="min-w-0 flex-1">This record was changed by someone else. Your edits are still here.</span>
        <ActionButton kind="secondary" density="row" label="Reload" @press="reloadRemote" />
        <ActionButton kind="quiet" density="row" label="Keep mine" @press="keepMine" />
      </div>
      <form ref="formRef" class="entry-form" novalidate @submit.prevent="submit">
        <div class="entry-form-sections">
          <LinkField
            v-if="isChild"
            id="entry-parent-id"
            :label="`Belongs to (${parentLabel})`"
            :error="errors.parent_id"
            v-model="parentId"
            :record-type-key="parentKey"
            :target-label="parentLabel"
            :disabled="editing !== 'new'"
            @update:model-value="delete errors.parent_id"
          />
          <TextField
            v-if="allowsManualName && editing === 'new'"
            id="entry-manual-name"
            label="Name"
            optional
            placeholder="Leave empty to number it when submitted"
            autocomplete="off"
            :error="errors.manual_name"
            v-model="manualName"
            @update:model-value="delete errors.manual_name"
          />
          <section v-for="(section, sectionIndex) in visibleSections" :key="sectionIndex" class="layout-section" :aria-label="section.title || `Section ${sectionIndex + 1}`">
            <div v-if="section.title || section.description" class="layout-section-head">
              <h2 v-if="section.title">{{ section.title }}</h2>
              <p v-if="section.description" class="layout-section-description">{{ section.description }}</p>
            </div>
            <div class="layout-grid" :class="section.columns === 2 ? 'is-two' : 'is-one'">
              <template v-for="(item, itemIndex) in section.items" :key="itemIndex">
                <p v-if="item.kind === 'text'" class="layout-text is-wide">{{ item.text }}</p>
                <WorkspaceImage v-else-if="item.kind === 'image'" :path="item.path" alt="" class="is-wide layout-block-image" />
                <ArtPlaceholder v-else-if="item.kind === 'art'" class="is-wide" />
                <template v-else-if="item.kind === 'field' && !states[item.field.name]?.hidden">
                  <LinkField
                    v-if="item.field.type === 'Link' && item.field.target_record_type"
                    :id="`entry-${item.field.name}`"
                    :label="fieldLabel(item.field)"
                    :optional="!effective(item.field).required"
                    :help="item.helpText || undefined"
                    :error="errors[item.field.name] ?? calculatedError(item.field)"
                    v-model="texts[item.field.name]"
                    :record-type-key="item.field.target_record_type"
                    :target-label="targetLabel(item.field)"
                    :class="spanClass(section, item)"
                    :disabled="locked(item.field)"
                    @update:model-value="onInput(item.field)"
                    @blur="onBlur(item.field)"
                  />
                  <CheckboxField
                    v-else-if="item.field.type === 'Checkbox'"
                    :id="`entry-${item.field.name}`"
                    :label="fieldLabel(item.field)"
                    :optional="!effective(item.field).required"
                    :help="item.helpText || undefined"
                    :error="errors[item.field.name] ?? calculatedError(item.field)"
                    v-model="checks[item.field.name]"
                    :class="spanClass(section, item)"
                    :disabled="locked(item.field)"
                  />
                  <SelectField
                    v-else-if="item.field.type === 'Enum'"
                    :id="`entry-${item.field.name}`"
                    :label="fieldLabel(item.field)"
                    :optional="!effective(item.field).required"
                    :help="item.helpText || undefined"
                    :error="errors[item.field.name] ?? calculatedError(item.field)"
                    v-model="texts[item.field.name]"
                    :options="item.field.values ?? []"
                    :class="spanClass(section, item)"
                    :disabled="locked(item.field)"
                    @update:model-value="onInput(item.field)"
                    @blur="onBlur(item.field)"
                  />
                  <LongTextField
                    v-else-if="item.field.type === 'Long text'"
                    :id="`entry-${item.field.name}`"
                    :label="fieldLabel(item.field)"
                    :optional="!effective(item.field).required"
                    :help="item.helpText || undefined"
                    :error="errors[item.field.name] ?? calculatedError(item.field)"
                    v-model="texts[item.field.name]"
                    :class="spanClass(section, item)"
                    :disabled="locked(item.field)"
                    @update:model-value="onInput(item.field)"
                    @blur="onBlur(item.field)"
                  />
                  <DateField
                    v-else-if="item.field.type === 'Date'"
                    :id="`entry-${item.field.name}`"
                    :label="fieldLabel(item.field)"
                    :optional="!effective(item.field).required"
                    :help="item.helpText || undefined"
                    :error="errors[item.field.name] ?? calculatedError(item.field)"
                    v-model="texts[item.field.name]"
                    :class="spanClass(section, item)"
                    :disabled="locked(item.field)"
                    @update:model-value="onInput(item.field)"
                    @blur="onBlur(item.field)"
                  />
                  <NumberField
                    v-else-if="['Number', 'Currency', 'Money', 'Quantity'].includes(item.field.type)"
                    :id="`entry-${item.field.name}`"
                    :label="fieldLabel(item.field)"
                    :optional="!effective(item.field).required"
                    :help="item.helpText || undefined"
                    :error="errors[item.field.name] ?? calculatedError(item.field)"
                    v-model="texts[item.field.name]"
                    :class="spanClass(section, item)"
                    :disabled="locked(item.field)"
                    @update:model-value="onInput(item.field)"
                    @blur="onBlur(item.field)"
                  />
                  <ImageField
                    v-else-if="item.field.type === 'Image'"
                    :id="`entry-${item.field.name}`"
                    :label="fieldLabel(item.field)"
                    :optional="!effective(item.field).required"
                    :help="item.helpText || undefined"
                    :error="errors[item.field.name] ?? calculatedError(item.field)"
                    v-model="images[item.field.name]"
                    :record-type-key="recordType.name"
                    :field-name="item.field.name"
                    :class="spanClass(section, item)"
                    :disabled="locked(item.field)"
                    @update:model-value="onInput(item.field)"
                    @blur="onBlur(item.field)"
                  />
                  <TextField
                    v-else
                    :id="`entry-${item.field.name}`"
                    :label="fieldLabel(item.field)"
                    :optional="!effective(item.field).required"
                    :help="item.helpText || undefined"
                    :error="errors[item.field.name] ?? calculatedError(item.field)"
                    v-model="texts[item.field.name]"
                    :type="inputType(item.field)"
                    :class="spanClass(section, item)"
                    :disabled="locked(item.field)"
                    @update:model-value="onInput(item.field)"
                    @blur="onBlur(item.field)"
                  />
                </template>
              </template>
            </div>
          </section>
        </div>
        <div class="entry-form-footer">
          <ActionButton v-if="editing !== 'new' && !isSetting && (!submittable || docstate === 0)" kind="destructive" label="Delete" icon="trash-2" :busy="busy" @press="confirmingDelete = true" />
          <ConfirmDialog
            v-model:open="confirmingDelete"
            title="Delete this record?"
            :body="recordType.kind === 'master' ? 'It disappears from lists. The row is kept, so its history stays.' : 'This cannot be undone.'"
            confirm-label="Delete record"
            :busy="busy"
            @confirm="remove"
          />
          <div class="toolbar-actions"><ActionButton kind="secondary" label="Cancel" icon="x" :busy="busy" @press="close" /><ActionButton v-if="editable" type="submit" kind="primary" :label="editing === 'new' ? 'Create record' : 'Save'" :icon="editing === 'new' ? 'plus' : 'save'" :busy="busy" /></div>
        </div>
      </form>
      <section v-if="editing !== 'new'" class="entry-meta" aria-labelledby="entry-details-heading">
        <h2 id="entry-details-heading">Details</h2>
        <div class="entry-markers">
          <Marker variant="border"><MarkerIcon><CalendarPlus /></MarkerIcon><MarkerContent><span class="marker-label">Created</span><span :title="formatWhenFull(editing.createdAt)">{{ formatWhen(editing.createdAt) }}</span></MarkerContent></Marker>
          <Marker variant="border"><MarkerIcon><Clock /></MarkerIcon><MarkerContent><span class="marker-label">Last updated</span><span :title="formatWhenFull(editing.updatedAt)">{{ formatWhen(editing.updatedAt) }}</span></MarkerContent></Marker>
          <Marker variant="border"><MarkerIcon><Hash /></MarkerIcon><MarkerContent><span class="marker-label">Version</span>{{ editing.revision }}</MarkerContent></Marker>
          <Marker v-if="editing.createdBy" variant="border"><MarkerIcon><User /></MarkerIcon><MarkerContent><span class="marker-label">Created by</span>{{ editing.createdBy }}</MarkerContent></Marker>
          <Marker v-if="editing.owner" variant="border"><MarkerIcon><User /></MarkerIcon><MarkerContent><span class="marker-label">Owner</span>{{ editing.owner }}</MarkerContent></Marker>
          <Marker variant="border"><MarkerIcon><Layers /></MarkerIcon><MarkerContent><span class="marker-label">{{ gloss('formVersion').label }}</span>{{ editing.defVersion }}</MarkerContent></Marker>
          <Marker variant="border"><MarkerIcon><Fingerprint /></MarkerIcon><MarkerContent><span class="marker-label">Record ID</span><span class="is-mono">{{ editing.id }}</span></MarkerContent></Marker>
        </div>
        <template v-if="submittable">
          <h2>Activity</h2>
          <ol class="entry-markers">
            <li v-for="event in activity" :key="`${event.event}:${event.at}:${event.relatedId}`">
              <Marker variant="border"><MarkerIcon><Clock /></MarkerIcon><MarkerContent><span class="marker-label">{{ describeActivity(event) }}</span>{{ event.actor }} · {{ when.format(new Date(event.at)) }}</MarkerContent></Marker>
            </li>
          </ol>
          <h2>Versions</h2>
          <ol class="entry-markers">
            <li v-for="version in versions" :key="String(version.version)">
              <Marker variant="border"><MarkerIcon><Layers /></MarkerIcon><MarkerContent><span class="marker-label">Version {{ version.version }}: {{ version.event }}</span>{{ version.actor }} · {{ when.format(new Date(version.at)) }} · revision {{ version.revision }}</MarkerContent></Marker>
            </li>
          </ol>
        </template>
        <h2>{{ gloss('history').label }}</h2>
        <ol class="entry-markers">
          <li v-for="event in history" :key="`${event.revision}:${event.action}:${event.at}`">
            <Marker variant="border">
              <MarkerIcon><Plus v-if="event.action === 'created'" /><Trash2 v-else-if="event.action === 'deleted'" /><Pencil v-else /></MarkerIcon>
              <MarkerContent><span class="marker-label">{{ describe(event) }}</span>{{ event.actor }} · {{ when.format(new Date(event.at)) }} · revision {{ event.revision }}
                <ul v-if="event.changes.length > 0" class="audit-changes"><li v-for="change in event.changes" :key="change.field">{{ describeChange(change) }}</li></ul>
              </MarkerContent>
            </Marker>
          </li>
        </ol>
      </section>
    </template>

    <template v-else>
      <div class="view-head"><div><h1>{{ recordType.label }}</h1><p v-if="recordType.description" class="lead">{{ recordType.description }}</p><ScopeFilterChip class="mt-2" :shared="recordType.scope_reach !== 'scoped'" :total="totalRecords" /></div><ActionButton v-if="canCreate" kind="primary" label="New record" icon="plus" :disabled-reason="newDisabledReason" @press="openRecord('new')" /></div>
      <PullToRefresh :refreshing="loading" @refresh="load(false)">
        <TableMetrics :items="metricItems" :active-key="appliedListId" @pick="pickMetric" />
        <div class="mb-2 flex flex-wrap items-center gap-2">
          <ActionButton kind="secondary" density="row" label="Advanced filter" icon="list-filter" :counter="advancedExpr !== '' ? 1 : null" @press="openAdvanced" />
          <ActionButton v-if="advancedExpr !== ''" kind="quiet" density="row" label="Clear filter" icon="x" @press="clearAdvanced" />
        </div>
        <div v-if="newIds.size > 0" class="mb-2" data-new-records>
          <ActionButton kind="secondary" density="row" :label="`${newIds.size} new · Show`" icon="chevron-down" @press="showNewRecords" />
        </div>
        <DataTable
          :key="recordType.name"
          :columns="tableColumns"
          :data="records"
          :table-id="tableId"
          :username="username"
          :get-row-id="(record) => record.id"
          :row-class="rowClass"
          v-model:selected-ids="selectedIds"
          :bulk-actions="bulkActions"
          :row-actions="rowActions"
          v-model:search="filterText"
          :search-scope="recordType.label"
          :filters="recordFilters"
          :server-paging="serverPaging"
          :loading="loading"
          :error="loadError || null"
          :filtered="appliedFilter !== fixedFilter"
          clickable
          resizable
          :expandable="childTypes.length > 0"
          :width-key="`athena-entry-columns:${recordType.name}`"
          empty-title="No records yet"
          empty-body="Create the first record to see it here."
          :active-id="contextId"
          @row-click="onRowClick"
          @row-action="onRowAction"
          @bulk-action="onBulkAction"
          @update:filters="onFiltersChanged"
          @prev-page="prevPage"
          @next-page="nextPage"
          @update:page-size="changePageSize"
          @retry="load(false)"
        >
          <template #expanded="{ row }">
            <ChildRecords :key="row.id" :parent-id="row.id" :types="childTypes" :self-tree="recordType.tree === true && childTypes.length === 1" />
          </template>
          <template v-if="canCreate" #empty-action>
            <ActionButton kind="primary" label="Create the first record" icon="plus" :disabled-reason="newDisabledReason" @press="openRecord('new')" />
          </template>
          <template v-if="canSettleStandalone" #toolbar-actions>
            <ActionButton kind="secondary" density="row" :label="gloss('settle').label" icon="list-checks" @press="openSettle(null)" />
          </template>
        </DataTable>
      </PullToRefresh>
      <ContextPanel v-if="contextRecord" :title="recordType.label">
        <RecordContext
          :swap-key="contextRecord.id"
          :list-label="recordType.label"
          :list-icon="recordTypeIconFor(recordType)"
          :list-tint="recordTypeTint(recordType)"
          :title="contextTitle"
          :status="contextStatus"
          :meta="contextMeta"
          :meta-title="contextMetaTitle"
          :facts="contextFacts"
          :images="contextImages"
          :activity="contextActivity"
          :activity-note="contextActivityNote"
          :chart="contextChart"
          :can-open="true"
          :position="contextPosition"
          :can-prev="contextIndex > 0"
          :can-next="contextIndex >= 0 && contextIndex < records.length - 1"
          @open="openRecord(contextRecord)"
          @close="closeContext"
          @prev="stepContext(-1)"
          @next="stepContext(1)"
        >
          <template v-if="recordType.actions?.length" #actions>
            <RecordActions :record-type="recordType" :record="contextRecord" :record-types="recordTypes ?? []" density="row" @done="onActionDone" />
          </template>
          <template #facts>
            <PaymentFacts :record-type="recordType" :record="contextRecord" :record-types="recordTypes ?? []" />
          </template>
        </RecordContext>
      </ContextPanel>
      <ResponsiveDialog v-model:open="advancedOpen" title="Advanced filter" :wide="true">
        <p class="text-muted-foreground mb-2 text-sm">Show {{ recordType.label }} records matching the conditions. Saved lists apply one click from the chips above.</p>
        <ConditionBuilder v-model="advancedDraft" :fields="recordBuilderFields" />
        <p v-if="advancedError" class="text-destructive mt-2 text-sm" role="alert">{{ advancedError }}</p>
        <template #footer>
          <ActionButton kind="quiet" density="row" label="Clear" icon="x" @press="clearAdvanced" />
          <ActionButton kind="primary" density="row" label="Apply filter" icon="check" @press="applyAdvanced" />
        </template>
      </ResponsiveDialog>
      <ConfirmDialog
        v-model:open="confirmingBulkDelete"
        :title="selectedIds.length === 1 ? 'Delete this record?' : `Delete ${selectedIds.length} records?`"
        body="They disappear from lists at once. This cannot be undone."
        :confirm-label="selectedIds.length === 1 ? 'Delete record' : `Delete ${selectedIds.length} records`"
        :busy="bulkDeleting"
        @confirm="deleteSelected"
      />
      <ConfirmDialog
        v-model:open="confirmingSingleDelete"
        title="Delete this record?"
        :body="recordType.kind === 'master' ? 'It disappears from lists. The row is kept, so its history stays.' : 'This cannot be undone.'"
        confirm-label="Delete record"
        :busy="busy"
        @confirm="pendingDelete && deleteOne(pendingDelete)"
      />
    </template>
    <DetailSheet v-model:open="settleOpen" wide title="Settle against invoices">
      <div v-if="settleLoadingContext" class="grid gap-2" aria-busy="true" aria-label="Loading payment details">
        <Skeleton class="h-5 w-full" />
      </div>
      <div v-if="!settleVoucher" class="grid gap-2 [&_[data-slot=native-select-wrapper]]:w-full">
        <p class="sheet-label">Payment</p>
        <SelectField id="settle-voucher-type" label="Payment record" :options="settleTypeOptions" v-model="settleStandaloneType" />
        <LinkField v-if="settleStandaloneType" id="settle-voucher-id" label="Which payment" :record-type-key="settleStandaloneType" :target-label="settleStandaloneType" v-model="settleStandaloneId" />
        <TextField id="settle-voucher-revision" label="Payment version" placeholder="2" autocomplete="off" v-model="settleStandaloneRevision" />
      </div>
      <div class="grid gap-2">
        <p class="sheet-label">Payment details</p>
        <p v-if="settleSide === 'debit'" class="muted-label">Settling money owed to us.</p>
        <p v-else-if="settleSide === 'credit'" class="muted-label">Settling money we owe.</p>
        <p v-if="settleVoucher && settleCompany" class="text-sm">{{ settleCompanies.labelOf(settleCompany) }} · {{ settleBook }} · {{ settleCurrency }}</p>
        <details :open="!settleVoucher">
          <summary class="sheet-label cursor-pointer">Change details</summary>
          <div class="grid gap-2 pt-2 sm:grid-cols-2">
            <SelectField v-if="settleCompanies.companies.value.length > 0" id="settle-company" :label="gloss('company').label" :options="settleCompanies.companies.value" v-model="settleCompany" @update:model-value="loadSettleItems" />
            <TextField v-else id="settle-company" :label="gloss('company').label" autocomplete="off" v-model="settleCompany" @blur="loadSettleItems" />
            <TextField id="settle-book" :label="gloss('settleBook').label" autocomplete="off" v-model="settleBook" @blur="loadSettleItems" />
            <TextField id="settle-control" :label="gloss('settleAccount').label" :help="settleControlHint || undefined" autocomplete="off" v-model="settleControl" />
            <TextField id="settle-currency" label="Currency" autocomplete="off" v-model="settleCurrency" />
          </div>
        </details>
      </div>
      <div class="grid gap-2 [&_[data-slot=native-select-wrapper]]:w-full">
        <p class="sheet-label">Party</p>
        <SelectField id="settle-party-type" label="Party records" :options="settleTypeOptions" :model-value="settlePartyType" @update:model-value="settlePartyType = $event; settlePartyId = ''; settleItemsState = 'idle'; settleItems = []" />
        <LinkField v-if="settlePartyType" id="settle-party-id" label="Which party" :record-type-key="settlePartyType" :target-label="settlePartyType" :model-value="settlePartyId" @update:model-value="settlePartyId = $event; loadSettleItems()" />
      </div>
      <div>
        <p class="sheet-label">{{ gloss('openInvoices').label }}</p>
        <div v-if="settleItemsState === 'loading'" class="grid gap-2" aria-busy="true" aria-label="Loading open invoices">
          <Skeleton class="h-12 w-full" />
          <Skeleton class="h-12 w-full" />
        </div>
        <div v-else-if="settleItemsState === 'error'" class="flex flex-col items-center gap-2 px-6 py-8 text-center">
          <CircleAlert class="size-5 text-destructive" aria-hidden="true" />
          <p>{{ settleItemsError }}</p>
          <ActionButton kind="secondary" label="Try again" icon="refresh-ccw" @press="loadSettleItems" />
        </div>
        <template v-else-if="settleVisibleItems.length > 0">
          <ul class="grid gap-2" role="list">
            <li v-for="item in settleVisibleItems" :key="item.id" class="grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-3 gap-y-2 border-b pb-2">
              <Checkbox
                :model-value="settlePicks[item.id]?.picked ?? false"
                :aria-label="`Pick ${settleSourceLabel(item)}`"
                @update:model-value="settlePicks[item.id] = { picked: Boolean($event), amount: settlePicks[item.id]?.amount ?? '' }"
              />
              <div class="grid min-w-0 gap-2 sm:grid-cols-[minmax(0,1fr)_auto_9rem] sm:items-center">
                <div class="min-w-0">
                  <div class="truncate font-medium">{{ settleSourceLabel(item) }}</div>
                  <div class="muted-label">{{ item.dueDate || 'No due date' }} · {{ item.currency }}</div>
                </div>
                <div class="muted-label tabular-nums sm:text-right">{{ gloss('leftToPay').label }}: {{ trimAmount(item.residualAmount) }}</div>
                <Input
                  :id="`settle-amount-${item.id}`"
                  :aria-label="`Amount to settle on ${settleSourceLabel(item)}`"
                  placeholder="Auto"
                  autocomplete="off"
                  inputmode="decimal"
                  class="w-full text-right tabular-nums"
                  :model-value="settlePicks[item.id]?.amount ?? ''"
                  @update:model-value="settlePicks[item.id] = { picked: settlePicks[item.id]?.picked ?? true, amount: String($event) }"
                />
              </div>
            </li>
          </ul>
        </template>
        <p v-else class="muted-label">{{ settleItemsState === 'idle' ? 'Pick a party to list its open invoices.' : settleItems.length > 0 ? 'No open invoices on this side.' : 'No open invoices for this party.' }}</p>
      </div>
      <div class="grid gap-2">
        <p class="sheet-label">Payment</p>
        <div class="grid gap-2 sm:grid-cols-2">
          <NumberField id="settle-payment" label="Payment amount" autocomplete="off" v-model="settleAmount" />
          <DateField id="settle-date" label="Posting date" v-model="settleDate" />
        </div>
        <TextField id="settle-reason" label="Reason" optional help="Needed only for a closed period." autocomplete="off" v-model="settleReason" />
        <details>
          <summary class="sheet-label cursor-pointer">Foreign money</summary>
          <div class="grid gap-2 pt-2 sm:grid-cols-3">
            <TextField id="settle-rate-type" label="Rate type" placeholder="spot" autocomplete="off" v-model="settleRateType" />
            <TextField id="settle-gain" label="Gain account" autocomplete="off" v-model="settleGainAccount" />
            <TextField id="settle-loss" label="Loss account" autocomplete="off" v-model="settleLossAccount" />
          </div>
        </details>
      </div>
      <p v-if="settleFormError" role="alert" class="text-sm text-destructive">{{ settleFormError }}</p>
      <p v-if="!props.canWriteLedger" class="muted-label">Settling needs the books permission. Ask an owner to grant it.</p>
      <template #footer>
        <ActionButton kind="secondary" label="Split remainder" icon="check" @press="splitSettleRemainder" />
        <ActionButton kind="primary" :label="gloss('settle').label" icon="list-checks" :busy="settleApplying" :disabled-reason="props.canWriteLedger ? null : 'Settling needs the books permission.'" @press="applySettle" />
      </template>
    </DetailSheet>
  </section>
</template>
