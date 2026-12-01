<script setup lang="ts">
// Money collected against a Record, for the context column: its status, when
// it falls due, how much is paid and left as a two-slice donut, and the few
// most recent payments. Everything is chosen by field attributes (see
// paymentFacts.ts), so any Record Type with a capped rollup gets it.
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { subscribeChanges } from '@/changeFeed'
import { recordClient } from '@/api'
import ChartFor from '@/components/charts/ChartFor.vue'
import ContextCard from '@/components/shell/ContextCard.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import { formatMoney } from '@/numberFormat'
import { pickDateField } from '@/pages/trends'
import type { Field, RecordType } from '@/types'
import { recordFieldText } from './recordColumns'
import { dueText, paidPercent, paymentPlan, rawValue, remainingText } from './paymentFacts'
const props = defineProps<{ recordType: RecordType; record: RecordMessage; recordTypes: RecordType[] }>()
const plan = computed(() => paymentPlan(props.recordType))
const currency = computed(() => {
  const own = props.record.values['currency']?.kind
  return plan.value?.total.currency || (own?.case === 'stringValue' ? own.value : '')
})
function money(text: string): string {
  const { glyph, text: grouped } = formatMoney(text, currency.value)
  return glyph ? `${glyph}\u00a0${grouped}` : grouped
}
const totalRaw = computed(() => (plan.value ? rawValue(props.record, plan.value.total) : ''))
const paidRaw = computed(() => (plan.value ? rawValue(props.record, plan.value.paid) || '0' : '0'))
const remaining = computed(() => remainingText(totalRaw.value, paidRaw.value))
const percent = computed(() => paidPercent(totalRaw.value, paidRaw.value))
const statusValue = computed(() => (plan.value ? rawValue(props.record, plan.value.status) : ''))
const statusLabel = computed(() => (plan.value?.status ? recordFieldText(plan.value.status, props.record, {}) : ''))
const due = computed(() => (plan.value?.days ? dueText(rawValue(props.record, plan.value.days), statusValue.value) : ''))
const summary = computed(() => `${money(paidRaw.value)} paid of ${money(totalRaw.value)}`)
// Paid and remaining as parts of the total; the picker shows a plain figure when one part is nothing.
const split = computed(() => ({
  shape: 'categories' as const,
  additive: true,
  centerText: `${Math.round(percent.value)}%`,
  items: [
    { key: 'paid', label: plan.value?.paid.label ?? 'Paid', value: Number(paidRaw.value) },
    { key: 'remaining', label: 'Remaining', value: Number(remaining.value || 0) },
  ],
}))
const figure = computed(() => `${Math.round(percent.value)}% ${plan.value?.paid.label.toLowerCase() ?? 'paid'}`)
type Line = { id: string; amount: string; detail: string }
const payments = ref<Line[]>([])
const more = ref(0)
const state = ref<'loading' | 'ready' | 'error'>('loading')
let request = 0
const source = computed(() => props.recordTypes.find((type) => type.name === plan.value?.sourceType))
function lineDetail(type: RecordType, row: RecordMessage): string {
  const date: Field | null = pickDateField(type.fields)
  const choices = type.fields.filter((field) => field.type === 'Enum' && (field.values?.length ?? 0) > 2)
  const parts = [date ? recordFieldText(date, row, {}) : '', ...choices.map((field) => recordFieldText(field, row, {}))]
  return parts.filter((part) => part !== '').join(' · ')
}
// Reloads when the invoice changes: a payment bumps its revision.
async function loadPayments(id: string) {
  const current = plan.value
  const type = source.value
  if (!current || !type) { state.value = 'ready'; payments.value = []; return }
  const mine = ++request
  try {
    const res = await recordClient.listRecords({ recordTypeKey: type.name, pageSize: 5, includeTotal: true, filter: `doc.${current.linkField} == '${id}' && doc.docstate == 1` })
    if (mine !== request) return
    const measure = type.fields.find((field) => field.name === current.measureField)
    payments.value = res.records.map((row) => ({ id: row.id, amount: measure ? money(rawValue(row, measure)) : '', detail: lineDetail(type, row) }))
    more.value = Math.max(0, Number(res.total) - res.records.length)
    state.value = 'ready'
  } catch {
    if (mine === request) state.value = 'error'
  }
}
watch(() => [props.record.id, props.record.revision] as const, ([id]) => { void loadPayments(id) }, { immediate: true })
// A payment saved elsewhere changes this list and its totals.
const unsubscribe = subscribeChanges(plan.value ? [plan.value.sourceType] : [], () => { void loadPayments(props.record.id) })
onBeforeUnmount(unsubscribe)
</script>
<template>
  <ContextCard v-if="plan && totalRaw !== ''" title="Payments" :collapsible="false" data-payment-facts>
    <template #action>
      <StatusBadge v-if="statusValue" class="mr-1.5" :status="statusValue" :label="statusLabel" />
    </template>
    <div class="flex flex-col gap-2">
      <p v-if="due" class="text-xs" :class="statusValue === 'overdue' ? 'text-destructive font-medium' : 'text-muted-foreground'">{{ due }}</p>
      <ChartFor :data="split" :summary="summary" :figure="figure" :value-text="(value: number) => money(String(value))" />
      <dl class="grid grid-cols-[1fr_auto] gap-x-3 gap-y-0.5 text-xs">
        <dt class="text-muted-foreground">{{ plan.total.label }}</dt>
        <dd class="text-right tabular-nums">{{ money(totalRaw) }}</dd>
      </dl>
      <ul v-if="payments.length > 0" class="border-t pt-1.5 flex flex-col gap-1" aria-label="Recent payments">
        <li v-for="line in payments" :key="line.id" class="flex items-baseline justify-between gap-2 text-xs">
          <span class="text-muted-foreground min-w-0 truncate">{{ line.detail || 'Payment' }}</span>
          <span class="tabular-nums">{{ line.amount }}</span>
        </li>
        <li v-if="more > 0" class="text-muted-foreground text-xs">and {{ more }} more</li>
      </ul>
      <p v-else-if="state === 'ready'" class="text-muted-foreground border-t pt-1.5 text-xs">No payments yet.</p>
      <p v-else-if="state === 'error'" class="text-muted-foreground border-t pt-1.5 text-xs">Payments could not be loaded.</p>
    </div>
  </ContextCard>
</template>
