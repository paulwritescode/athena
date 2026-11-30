// The page of one Record that other Records belong to. It names the Record,
// shows the money figures of what belongs to it, and shows one related table
// at a time: chosen in the secondary sidebar for the scope type, or in tabs
// for any other type. New records made here start linked to this Record; a
// write refreshes the figures and says what changed. Nothing here names a
// Record Type: every choice comes from field attributes (hubModel.ts).
<script setup lang="ts">
import { computed, inject, onMounted, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { recordClient } from '@/api'
import ActionButton from '@/components/ActionButton.vue'
import { countOverdue, creatableLinks, effectSentence, linkFilter, planType, recordStrip, summaryStrip, sumPoints, tabTypes, type StripFigure } from '@/components/hub/hubModel'
import { paymentPlan, rawValue, type PaymentPlan } from '@/components/records/paymentFacts'
import { resolveRecords } from '@/lookup'
import RecordsPage from '@/pages/RecordsPage.vue'
import type { RecordType } from '@/types'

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
watch(() => [props.recordType.name, props.recordId] as const, async ([type, id]) => {
  title.value = ''
  try {
    const found = await resolveRecords(type, [id])
    if (props.recordId === id) title.value = found.get(id)?.label ?? ''
  } catch {
    // The heading stays on the type name.
  }
}, { immediate: true })

// Tabs on a type that is not the scope type: the types that link back to it.
const tabs = computed(() => (props.kind === 'tabs' ? tabTypes(props.recordTypes, props.recordType.name).filter((tab) => tab.linkFields.length > 0) : []))
const relatedType = computed(() => props.recordTypes.find((type) => type.name === props.related) ?? null)
const activeTab = computed(() => tabs.value.find((tab) => tab.typeName === props.related) ?? null)
// Nothing named in the address that this hub can show falls back to the record itself.
const showRelated = computed(() => relatedType.value !== null && (props.kind === 'scope' || activeTab.value !== null))

const relatedRecordId = ref('')
watch(() => props.related, () => { relatedRecordId.value = '' })

const fixedFilter = computed(() => {
  const tab = activeTab.value
  if (!tab) return ''
  return tab.linkFields.map((field) => linkFilter(field.name, props.recordId)).filter((piece) => piece !== '').join(' || ')
})
const prefill = computed<Record<string, string>>(() => {
  const first = activeTab.value?.linkFields[0]
  return first ? { [first.name]: props.recordId } : {}
})
const scopeLabel = computed(() => props.recordType.label)
const newDisabledReason = computed(() => {
  const type = relatedType.value
  if (!type || props.kind !== 'scope') return null
  return creatableLinks(type, props.recordType.name).length > 0 ? null : `No link to ${scopeLabel.value.toLowerCase()}`
})

// The figures. They count submitted records only, like the totals the server
// keeps in the rollup, so a draft or a cancelled one never moves them.
type Totals = { total: string; paid: string }
const strip = ref<StripFigure[]>([])
const stripPlan = ref<PaymentPlan | null>(null)
const totals = ref<Totals | null>(null)
const stripError = ref(false)
const lastChange = ref('')
let stripRequest = 0

async function sumOf(typeName: string, field: string, filter: string): Promise<string> {
  const res = await recordClient.aggregateRecords({ recordTypeKey: typeName, measureField: field, bucket: 'month', filter })
  return sumPoints(res.points)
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
      const [total, paid, list] = await Promise.all([
        sumOf(type.name, plan.total.name, filter),
        sumOf(type.name, plan.paid.name, filter),
        plan.days ? recordClient.listRecords({ recordTypeKey: type.name, pageSize: 200, filter }) : Promise.resolve(null),
      ])
      if (mine !== stripRequest) return
      // Only a complete page can be counted; a partial one would understate it.
      const overdue = list && plan.days && list.nextPageToken === '' ? countOverdue(plan, list.records) : null
      stripPlan.value = plan
      totals.value = { total, paid }
      strip.value = summaryStrip(plan, { total, paid }, overdue)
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
      strip.value = recordStrip(plan, res.record)
    }
    stripError.value = false
  } catch {
    // The page works without its figures; say so quietly.
    if (mine === stripRequest) stripError.value = true
  }
}
onMounted(() => { void loadStrip() })
watch(() => [props.recordId, props.kind] as const, () => { void loadStrip() })

// A write to this record or to anything listed here: the counts, the figures
// and, when money moved, one sentence that says by how much.
async function onWritten() {
  const before = totals.value
  emit('changed')
  await loadStrip()
  const plan = stripPlan.value
  const after = totals.value
  if (!plan || !before || !after) return
  const sentence = effectSentence(plan, before, after)
  if (!sentence) return
  lastChange.value = sentence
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
      <div v-for="figure in strip" :key="figure.key" class="bg-card flex min-w-0 flex-col gap-1 rounded-xl border p-3">
        <dt class="text-muted-foreground text-caption">{{ figure.label }}</dt>
        <dd :class="['truncate text-lg font-medium tabular-nums', figure.tone === 'warning' ? 'text-destructive' : undefined]">{{ figure.text }}</dd>
      </div>
    </dl>
    <p v-if="stripError" class="text-muted-foreground text-caption" role="status">The figures could not load.</p>
    <p v-if="lastChange" class="text-muted-foreground text-caption" role="status" data-hub-change>Just now: {{ lastChange }}</p>
    <nav v-if="tabs.length > 0" class="flex flex-wrap gap-1 border-b" aria-label="Related records">
      <button
        type="button"
        :aria-current="!showRelated ? 'page' : undefined"
        :class="['focus-visible:ring-ring -mb-px h-9 rounded-t-lg border-b-2 px-3 text-sm outline-none transition-colors focus-visible:ring-2', !showRelated ? 'border-primary font-medium' : 'text-muted-foreground hover:text-foreground border-transparent']"
        @click="emit('update:related', '')"
      >
        Details
      </button>
      <button
        v-for="tab in tabs"
        :key="tab.typeName"
        type="button"
        :aria-current="tab.typeName === related ? 'page' : undefined"
        :class="['focus-visible:ring-ring -mb-px h-9 rounded-t-lg border-b-2 px-3 text-sm outline-none transition-colors focus-visible:ring-2', tab.typeName === related ? 'border-primary font-medium' : 'text-muted-foreground hover:text-foreground border-transparent']"
        @click="emit('update:related', tab.typeName)"
      >
        {{ tab.label }}
      </button>
    </nav>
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
