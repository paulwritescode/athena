<script setup lang="ts">
// The hub's landing: the money over time, what is due next, and the newest
// writes with a line for what a write just changed. All of it comes from the
// payment plan's field attributes; no Record Type is named here.
import { computed, ref, watch } from 'vue'
import ChartFor from '@/components/charts/ChartFor.vue'
import { dueRows, recentLines } from '@/components/hub/hubModel'
import { dateText } from '@/components/records/recordSummary'
import type { PaymentPlan } from '@/components/records/paymentFacts'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import { resolveRecords } from '@/lookup'
import type { RecordType } from '@/types'
const props = defineProps<{
  plan: PaymentPlan
  planType: RecordType
  series: { key: string; label: string; value: number }[]
  rows: RecordMessage[]
  activity: { type: RecordType; records: RecordMessage[] }[]
  changes: { text: string; at: string }[]
  recordTypes: RecordType[]
}>()
const due = computed(() => dueRows(props.plan, props.rows))
const lines = computed(() => recentLines(props.activity))
const names = ref<Map<string, string>>(new Map())
watch([due, lines], async () => {
  const next = new Map<string, string>()
  const byType = new Map<string, Set<string>>()
  const want = (type: string, id: string) => byType.set(type, (byType.get(type) ?? new Set()).add(id))
  for (const row of due.value) want(props.planType.name, row.id)
  for (const line of lines.value) want(line.typeName, line.id)
  await Promise.all([...byType].map(async ([type, ids]) => {
    try {
      const found = await resolveRecords(type, [...ids])
      for (const [id, item] of found) next.set(`${type}:${id}`, item.label)
    } catch {
      // A row without a name shows its type label alone.
    }
  }))
  names.value = next
}, { immediate: true })
const nameOf = (type: string, id: string) => names.value.get(`${type}:${id}`) ?? ''
const day = (at: string) => dateText(at.slice(0, 10))
</script>
<template>
  <section class="grid min-w-0 gap-3 lg:grid-cols-2" data-hub-overview aria-label="Overview">
    <div :class="['bg-card flex min-w-0 flex-col gap-2 rounded-card border p-3', plan.days ? undefined : 'lg:col-span-2']">
      <h3>{{ plan.total.label }} by month</h3>
      <ChartFor :data="{ shape: 'series', points: series }" :summary="`${plan.total.label} by month`" :height="120" empty-text="Not enough months to draw yet." />
    </div>
    <div v-if="plan.days" class="bg-card flex min-w-0 flex-col gap-2 rounded-card border p-3" data-hub-due>
      <h3>{{ plan.days.label }}</h3>
      <p v-if="due.length === 0" class="text-muted-foreground text-xs">Nothing is waiting.</p>
      <ul v-else class="flex flex-col gap-1">
        <li v-for="row in due" :key="row.id" class="flex items-baseline justify-between gap-3 text-xs">
          <span class="min-w-0 truncate">{{ nameOf(planType.name, row.id) || planType.label }}</span>
          <span :class="['shrink-0 tabular-nums', row.late ? 'text-destructive' : 'text-muted-foreground']">{{ row.text }} · {{ row.left }}</span>
        </li>
      </ul>
    </div>
    <div class="bg-card flex min-w-0 flex-col gap-2 rounded-card border p-3 lg:col-span-2" data-hub-activity>
      <h3>Recent activity</h3>
      <p v-if="lines.length === 0 && changes.length === 0" class="text-muted-foreground text-xs">Nothing yet.</p>
      <ul v-else class="flex flex-col gap-1">
        <li v-for="change in changes" :key="change.at" class="text-xs" data-hub-change>Just now: {{ change.text }}</li>
        <li v-for="line in lines" :key="line.key" class="text-muted-foreground flex items-baseline justify-between gap-3 text-xs">
          <span class="min-w-0 truncate">{{ line.typeLabel }} {{ nameOf(line.typeName, line.id) }}<template v-if="line.actor"> by {{ line.actor }}</template></span>
          <span class="shrink-0 tabular-nums">{{ day(line.at) }}</span>
        </li>
      </ul>
    </div>
  </section>
</template>
