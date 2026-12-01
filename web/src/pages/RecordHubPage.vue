// The page of one Record that other Records belong to. It names the Record,
// shows the money figures of what belongs to it, and shows one related table
// at a time: chosen in the secondary sidebar for the scope type, or in tabs
// for any other type. New records made here start linked to this Record; a
// write refreshes the figures and says what changed. Nothing here names a
// Record Type: every choice comes from field attributes (hubModel.ts).
<script setup lang="ts">
import { computed, inject, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { subscribeChanges } from '@/changeFeed'
import { toast } from 'vue-sonner'
import { recordClient } from '@/api'
import ActionButton from '@/components/ActionButton.vue'
import HubOverview from '@/components/hub/HubOverview.vue'
import { chosenLink, countOverdue, effectSentence, hubLinkStorageKey, linkFilter, newPlan, planType, recordStrip, summaryStrip, sumPoints, tabTypes, type StripFigure } from '@/components/hub/hubModel'
import { NativeSelect } from '@/components/ui/native-select'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import { paymentPlan, rawValue, type PaymentPlan } from '@/components/records/paymentFacts'
import { resolveRecords } from '@/lookup'
import RecordsPage from '@/pages/RecordsPage.vue'
import type { Field, RecordType } from '@/types'

const props = withDefaults(defineProps<{
  // The hub's Record Type and Record.
  recordType: RecordType
  recordId: string
  // Saved Record Types the person may open.
  recordTypes: RecordType[]
  // 'scope' for the Workspace's scope type (secondary sidebar), 'tabs' for any other.
  kind: 'scope' | 'tabs'
  related: string
  username?: string
  canBuild?: boolean
  canLedger?: boolean
  canWriteLedger?: boolean
  canStock?: boolean
}>(), { username: '', canBuild: false, canLedger: false, canWriteLedger: false, canStock: false })
const emit = defineEmits<{ 'update:recordId': [id: string]; 'update:related': [typeName: string]; back: []; changed: [] }>()

const toggleSidebar = inject<(() => void) | null>('toggleHubSidebar', null)

const title = ref('')
async function loadTitle(type: string, id: string) {
  try {
    const found = await resolveRecords(type, [id])
    if (props.recordId === id) title.value = found.get(id)?.label ?? ''
  } catch {
    // The heading stays on the type name.
  }
}
watch(() => [props.recordType.name, props.recordId] as const, ([type, id]) => { title.value = ''; void loadTitle(type, id) }, { immediate: true })

// Tabs on a type that is not the scope type: the types that link back to it.
const tabs = computed(() => (props.kind === 'tabs' ? tabTypes(props.recordTypes, props.recordType.name).filter((tab) => tab.linkFields.length > 0) : []))
const relatedType = computed(() => props.recordTypes.find((type) => type.name === props.related) ?? null)
const activeTab = computed(() => tabs.value.find((tab) => tab.typeName === props.related) ?? null)
// Nothing named in the address that this hub can show falls back to the record itself.
// A scope hub shows only the types its record reaches (a shared type typed into the address is not one of them).
const showRelated = computed(() => relatedType.value !== null && (props.kind === 'scope' ? relatedType.value.scope_reach === 'scoped' : activeTab.value !== null))

const relatedRecordId = ref('')
watch(() => props.related, () => { relatedRecordId.value = '' })

const fixedFilter = computed(() => {
  const tab = activeTab.value
  if (!tab) return ''
  return tab.linkFields.map((field) => linkFilter(field.name, props.recordId)).filter((piece) => piece !== '').join(' || ')
})
const scopeLabel = computed(() => props.recordType.label)
// How New starts here: the fields that link the new record to this one, a
// chooser when there are several (remembered per person and type), or a path
// through another type this record reaches.
const plan = computed(() => {
  const type = relatedType.value
  if (!type || !showRelated.value) return null
  if (props.kind === 'scope') return newPlan(type, props.recordType.name, props.recordTypes, scopeLabel.value)
  const fields = activeTab.value?.linkFields ?? []
  return fields.length > 0 ? ({ how: 'direct', fields } as const) : null
})
const linkChoices = computed(() => plan.value?.how === 'direct' ? plan.value.fields : [])
const remembered = ref('')
watch(() => [relatedType.value?.name, props.username] as const, ([name, user]) => {
  remembered.value = name ? (localStorage.getItem(hubLinkStorageKey(window.location.origin, user, name)) ?? '') : ''
}, { immediate: true })
const chosen = computed(() => chosenLink(linkChoices.value, remembered.value))
function chooseLink(name: string) {
  remembered.value = name
  const type = relatedType.value
  if (type) localStorage.setItem(hubLinkStorageKey(window.location.origin, props.username, type.name), name)
}
const prefill = computed<Record<string, string>>(() => (chosen.value ? { [chosen.value.name]: props.recordId } : {}))
const newDisabledReason = computed(() => (plan.value?.how === 'none' ? plan.value.reason : null))
// The figures. They count submitted records only, like the totals the server
// keeps in the rollup, so a draft or a cancelled one never moves them.
type Totals = { total: string; paid: string }
const strip = ref<StripFigure[]>([])
const stripPlan = ref<PaymentPlan | null>(null)
const stripFields = ref<Field[]>([])
const totals = ref<Totals | null>(null)
const stripError = ref(false)
const changes = ref<{ text: string; at: string }[]>([])
const series = ref<{ key: string; label: string; value: number }[]>([])
const planRows = ref<RecordMessage[]>([])
const sourceRows = ref<{ type: RecordType; records: RecordMessage[] }[]>([])
// The landing of a scope hub: the figures over time, what is due and what happened.
const overviewShown = computed(() => props.kind === 'scope' && !showRelated.value && stripPlan.value !== null && sourceRows.value.length > 0)
let stripRequest = 0

async function pointsOf(typeName: string, field: string, filter: string) {
  const res = await recordClient.aggregateRecords({ recordTypeKey: typeName, measureField: field, bucket: 'month', filter })
  return res.points
}

async function loadStrip() {
  const mine = ++stripRequest
  try {
    if (props.kind === 'scope') {
      const found = planType(props.recordTypes.filter((type) => type.scope_reach === 'scoped'))
      if (!found) {
        stripPlan.value = null
        totals.value = null
        strip.value = []
        return
      }
      const { type, plan } = found
      const filter = type.submittable ? 'doc.docstate == 1' : ''
      const source = props.recordTypes.find((item) => item.name === plan.sourceType)
      const [totalPoints, paidPoints, list, sourceList] = await Promise.all([
        pointsOf(type.name, plan.total.name, filter),
        pointsOf(type.name, plan.paid.name, filter),
        recordClient.listRecords({ recordTypeKey: type.name, pageSize: 200, filter }),
        source ? recordClient.listRecords({ recordTypeKey: source.name, pageSize: 10 }) : Promise.resolve(null),
      ])
      if (mine !== stripRequest) return
      const total = sumPoints(totalPoints)
      const paid = sumPoints(paidPoints)
      series.value = totalPoints.map((point) => ({ key: point.bucket, label: point.bucket, value: Number(point.value) }))
      planRows.value = list.records
      sourceRows.value = [{ type, records: list.records.slice(0, 10) }, ...(source && sourceList ? [{ type: source, records: sourceList.records }] : [])]
      // Only a complete page can be counted; a partial one would understate it.
      const overdue = plan.days && list.nextPageToken === '' ? countOverdue(plan, list.records) : null
      stripPlan.value = plan
      totals.value = { total, paid }
      strip.value = summaryStrip(plan, { total, paid }, overdue, type.fields)
      stripFields.value = type.fields
    } else {
      const plan = paymentPlan(props.recordType)
      if (!plan) {
        stripPlan.value = null
        totals.value = null
        strip.value = []
        return
      }
      const res = await recordClient.getRecord({ recordTypeKey: props.recordType.name, id: props.recordId })
      if (mine !== stripRequest || !res.record) return
      stripPlan.value = plan
      totals.value = { total: rawValue(res.record, plan.total), paid: rawValue(res.record, plan.paid) }
      strip.value = recordStrip(plan, res.record, props.recordType.fields)
      stripFields.value = props.recordType.fields
    }
    stripError.value = false
  } catch {
    // The page works without its figures; say so quietly.
    if (mine === stripRequest) stripError.value = true
  }
}
onMounted(() => { void loadStrip() })
watch(() => [props.recordId, props.kind] as const, () => { void loadStrip() })

// Another person's save to this record or to a type the figures read: ask again.
// Own saves arrive through onWritten, so notices from this tab are skipped.
let unsubscribe: (() => void) | null = null
function subscribeToHub() {
  unsubscribe?.()
  const reads = props.kind === 'scope' ? props.recordTypes.filter((type) => type.scope_reach === 'scoped').map((type) => type.name) : tabs.value.map((tab) => tab.typeName)
  unsubscribe = subscribeChanges([...new Set([props.recordType.name, ...reads])], (notices) => {
    const remote = notices.filter((notice) => notice.source !== 'local')
    if (remote.length === 0) return
    void loadStrip()
    if (remote.some((notice) => notice.typeKey === props.recordType.name || notice.typeKey === '*')) void loadTitle(props.recordType.name, props.recordId)
  })
}
watch(() => [props.recordType.name, props.kind, props.recordTypes.length] as const, subscribeToHub, { immediate: true })
onBeforeUnmount(() => unsubscribe?.())
// A write to this record or to anything listed here: the counts, the figures
// and, when money moved, one sentence that says by how much.
async function onWritten() {
  const before = totals.value
  emit('changed')
  await loadStrip()
  const plan = stripPlan.value
  const after = totals.value
  if (!plan || !before || !after) return
  const sentence = effectSentence(plan, before, after, stripFields.value)
  if (!sentence) return
  changes.value = [{ text: sentence, at: new Date().toISOString() }, ...changes.value].slice(0, 5)
  toast.success(sentence)
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-4" data-record-hub>
    <header class="flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <p class="text-muted-foreground text-caption">{{ recordType.label }}</p>
        <h1 class="truncate">{{ title || recordType.label }}</h1>
      </div>
      <ActionButton v-if="kind === 'scope' && toggleSidebar" class="hub-sections-toggle min-[1024px]:hidden" kind="secondary" density="row" label="Sections" icon="panel-left" @press="toggleSidebar()" />
    </header>
    <dl v-if="strip.length > 0" class="grid grid-cols-2 gap-3 sm:grid-cols-4" data-hub-strip>
      <div v-for="figure in strip" :key="figure.key" class="bg-card flex min-w-0 flex-col gap-1 rounded-card border p-3">
        <dt class="text-muted-foreground text-caption">{{ figure.label }}</dt>
        <dd :class="['truncate text-lg font-medium tabular-nums', figure.tone === 'warning' ? 'text-destructive' : undefined]">{{ figure.text }}</dd>
      </div>
    </dl>
    <p v-if="changes[0] && !overviewShown" class="text-muted-foreground text-caption" role="status" data-hub-change>Just now: {{ changes[0].text }}</p>
    <p v-if="stripError" class="text-muted-foreground text-caption" role="status">The figures could not load.</p>
    <nav v-if="tabs.length > 0" class="flex flex-wrap gap-1 border-b" aria-label="Related records">
      <button
        type="button"
        :aria-current="!showRelated ? 'page' : undefined"
        :class="['focus-visible:outline-ring -mb-px h-9 rounded-t-control border-b-2 px-3 text-sm outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid', !showRelated ? 'border-primary font-medium' : 'text-muted-foreground hover:text-foreground border-transparent']"
        @click="emit('update:related', '')"
      >
        Details
      </button>
      <button
        v-for="tab in tabs"
        :key="tab.typeName"
        type="button"
        :aria-current="tab.typeName === related ? 'page' : undefined"
        :class="['focus-visible:outline-ring -mb-px h-9 rounded-t-control border-b-2 px-3 text-sm outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid', tab.typeName === related ? 'border-primary font-medium' : 'text-muted-foreground hover:text-foreground border-transparent']"
        @click="emit('update:related', tab.typeName)"
      >
        {{ tab.label }}
      </button>
    </nav>
    <HubOverview v-if="overviewShown && stripPlan && sourceRows[0]" :plan="stripPlan" :plan-type="sourceRows[0].type" :series="series" :rows="planRows" :activity="sourceRows" :changes="changes" :record-types="recordTypes" />
    <label v-if="showRelated && linkChoices.length > 1" class="flex items-center gap-2 text-sm" data-hub-link-choice>
      <span class="text-muted-foreground shrink-0">New {{ relatedType?.label.toLowerCase() }} links to</span>
      <NativeSelect class="w-auto" :model-value="chosen?.name ?? ''" @update:model-value="chooseLink(String($event))">
        <option v-for="field in linkChoices" :key="field.name" :value="field.name">{{ field.label }}</option>
      </NativeSelect>
    </label>
    <RecordsPage
      v-if="showRelated && relatedType"
      :key="`related:${relatedType.name}:${recordId}`"
      v-model:record-id="relatedRecordId"
      :record-type="relatedType"
      :record-type-key="relatedType.name"
      :record-types="recordTypes"
      :username="username"
      :can-build="canBuild"
      :can-ledger="canLedger"
      :can-write-ledger="canWriteLedger"
      :can-stock="canStock"
      :fixed-filter="fixedFilter"
      :prefill="prefill"
      :new-disabled-reason="newDisabledReason"
      @written="onWritten"
    />
    <RecordsPage
      v-else
      :key="`record:${recordType.name}:${recordId}`"
      :record-id="recordId"
      :record-type="recordType"
      :record-type-key="recordType.name"
      :record-types="recordTypes"
      :username="username"
      :can-build="canBuild"
      :can-ledger="canLedger"
      :can-write-ledger="canWriteLedger"
      :can-stock="canStock"
      @update:record-id="emit('update:recordId', $event)"
      @written="onWritten"
      @back="emit('back')"
    />
  </div>
</template>
