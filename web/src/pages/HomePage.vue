<script setup lang="ts">
// Home: what the Workspace holds at a glance, as a bento grid. The biggest
// lists as figures, a bar chart of records by list, donuts for the choice
// fields that split the most records, the saved lists with their counts, and
// the lists opened last. Every tile opens what it shows. Counts come from the
// server (ListRecords with a total); nothing here is made up.
import { computed, onMounted, ref, watch } from 'vue'
import { recordClient } from '@/api'
import BarList, { type BarItem } from '@/components/charts/BarList.vue'
import DonutChart from '@/components/charts/DonutChart.vue'
import type { Slice } from '@/components/charts/chartColors'
import EmptyState from '@/components/EmptyState.vue'
import { loadRecentTypes } from '@/components/shell/recentRecordTypes'
import { useSavedLists } from '@/composables/useSavedLists'
import { LayoutGrid, ListFilter } from '@/icons'
import { recordTypeIconFor, recordTypeTintVar } from '@/pages/registry'
import type { SavedList } from '@/gen/athena/v1/lists_pb'
import type { RecordType } from '@/types'
import { choiceCharts, greeting, rankedByRecords, totalRecords, type ChoiceChart } from './homeData'

const props = defineProps<{ recordTypes: RecordType[]; username: string; displayName?: string }>()
const emit = defineEmits<{ openType: [name: string]; openList: [list: SavedList] }>()

const lists = useSavedLists()
onMounted(() => { void lists.load() })

const top = computed(() => rankedByRecords(props.recordTypes, 4))
const bars = computed<BarItem[]>(() => rankedByRecords(props.recordTypes, 8).map((type) => ({ key: type.name, label: type.label, value: type.record_count ?? 0 })))
const total = computed(() => totalRecords(props.recordTypes))
const typeCount = computed(() => props.recordTypes.length)
const recent = computed(() => loadRecentTypes(props.username).map((name) => props.recordTypes.find((type) => type.name === name)).filter((type): type is RecordType => type !== undefined).slice(0, 5))
const today = new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' })

// Donuts: one count per choice, asked of the server.
type Donut = { chart: ChoiceChart; slices: Slice[] }
const donuts = ref<Donut[]>([])
const donutsState = ref<'loading' | 'ready'>('loading')
async function loadDonuts() {
  const charts = choiceCharts(props.recordTypes, 2)
  donutsState.value = 'loading'
  const result = await Promise.all(charts.map(async (chart) => {
    const slices = await Promise.all((chart.field.values ?? []).map(async (choice) => {
      try {
        const res = await recordClient.listRecords({ recordTypeKey: chart.type.name, pageSize: 1, filter: `doc.${chart.field.name} == '${choice.value}'`, includeTotal: true })
        return { key: choice.value, label: choice.label, value: Number(res.total) }
      } catch {
        return { key: choice.value, label: choice.label, value: 0 }
      }
    }))
    return { chart, slices }
  }))
  donuts.value = result
    .map((donut) => ({ ...donut, slices: donut.slices.filter((slice) => slice.value > 0) }))
    .filter((donut) => donut.slices.length > 0)
  donutsState.value = 'ready'
}
watch(() => props.recordTypes.map((type) => `${type.name}:${type.record_count ?? 0}`).join('|'), () => { void loadDonuts() }, { immediate: true })

// Saved lists with their counts.
const listCounts = ref<Record<string, number | null>>({})
const shownLists = computed(() => lists.lists.value.filter((list) => props.recordTypes.some((type) => type.name === list.recordTypeKey)).slice(0, 6))
watch(shownLists, async (items) => {
  const entries = await Promise.all(items.map(async (list) => {
    try {
      const res = await recordClient.listRecords({ recordTypeKey: list.recordTypeKey, pageSize: 1, filter: list.conditionExpr, includeTotal: true })
      return [list.id, Number(res.total)] as const
    } catch {
      return [list.id, null] as const
    }
  }))
  listCounts.value = Object.fromEntries(entries)
}, { immediate: true })
function typeLabel(key: string): string {
  return props.recordTypes.find((type) => type.name === key)?.label ?? key
}
const tile = 'bg-card rounded-xl border p-4 shadow-(--context-card-shadow)'
</script>
<template>
  <section class="page-content view-page" aria-label="Home">
    <div class="view-head">
      <div>
        <h1>{{ greeting(new Date()) }}{{ displayName ? `, ${displayName.split(' ')[0]}` : '' }}</h1>
        <p class="lead">{{ today.format(new Date()) }}. <template v-if="total > 0">{{ total.toLocaleString('en-US') }} records across {{ typeCount }} lists.</template><template v-else>Nothing has been recorded yet.</template></p>
      </div>
    </div>

    <EmptyState v-if="recordTypes.length === 0" :icon="LayoutGrid" title="Nothing to show yet" body="When there are lists you can read, their figures and charts appear here." />
    <div v-else class="grid grid-cols-12 gap-3">
      <button
        v-for="type in top"
        :key="type.name"
        type="button"
        :class="[tile, 'focus-visible:ring-ring hover:bg-accent/40 col-span-6 flex flex-col gap-3 text-left outline-none transition-colors focus-visible:ring-2 xl:col-span-3']"
        @click="emit('openType', type.name)"
      >
        <span class="flex items-center gap-2 text-xs font-medium">
          <component :is="recordTypeIconFor(type.kind)" class="size-3.5" :style="{ color: recordTypeTintVar(type.kind) }" aria-hidden="true" />
          <span class="text-muted-foreground truncate">{{ type.label }}</span>
        </span>
        <span class="text-3xl font-semibold tabular-nums">{{ (type.record_count ?? 0).toLocaleString('en-US') }}</span>
      </button>

      <section :class="[tile, 'col-span-12 xl:col-span-7']" aria-label="Records by list">
        <p class="mb-1 text-sm font-medium" role="heading" aria-level="2">Records by list</p>
        <p class="text-muted-foreground mb-3 text-xs">The lists that hold the most.</p>
        <BarList :items="bars" @pick="(key: string) => emit('openType', key)" />
      </section>

      <section v-if="donutsState === 'loading' || donuts.length > 0" :class="[tile, 'col-span-12 xl:col-span-5']" :aria-label="donuts[0] ? `${donuts[0].chart.type.label} by ${donuts[0].chart.field.label}` : 'Breakdown'">
        <template v-if="donuts[0]">
          <p class="mb-1 text-sm font-medium" role="heading" aria-level="2">{{ donuts[0].chart.type.label }} by {{ donuts[0].chart.field.label.toLowerCase() }}</p>
          <p class="text-muted-foreground mb-3 text-xs">How the {{ donuts[0].chart.type.label.toLowerCase() }} records split.</p>
          <DonutChart :slices="donuts[0].slices" :center-label="donuts[0].chart.type.label" @pick="emit('openType', donuts[0]!.chart.type.name)" />
        </template>
        <p v-else class="text-muted-foreground text-xs">Counting…</p>
      </section>

      <section v-if="donuts[1]" :class="[tile, 'col-span-12 xl:col-span-4']" :aria-label="`${donuts[1].chart.type.label} by ${donuts[1].chart.field.label}`">
        <p class="mb-1 text-sm font-medium" role="heading" aria-level="2">{{ donuts[1].chart.type.label }} by {{ donuts[1].chart.field.label.toLowerCase() }}</p>
        <p class="text-muted-foreground mb-3 text-xs">How the {{ donuts[1].chart.type.label.toLowerCase() }} records split.</p>
        <DonutChart :slices="donuts[1].slices" :center-label="donuts[1].chart.type.label" @pick="emit('openType', donuts[1]!.chart.type.name)" />
      </section>

      <section :class="[tile, donuts[1] ? 'xl:col-span-4' : 'xl:col-span-6', 'col-span-12']" aria-label="Saved lists">
        <p class="mb-1 text-sm font-medium" role="heading" aria-level="2">Saved lists</p>
        <p class="text-muted-foreground mb-3 text-xs">Questions already asked, with today's answer.</p>
        <ul v-if="shownLists.length > 0" class="space-y-0.5">
          <li v-for="list in shownLists" :key="list.id">
            <button type="button" class="hover:bg-accent focus-visible:ring-ring flex w-full items-center gap-2 rounded-md px-1.5 py-1.5 text-left text-xs outline-none transition-colors focus-visible:ring-2" @click="emit('openList', list)">
              <ListFilter class="size-3.5 shrink-0" style="color: var(--tint-rose)" aria-hidden="true" />
              <span class="min-w-0 flex-1"><span class="block truncate">{{ list.name }}</span><span class="text-muted-foreground block truncate">{{ typeLabel(list.recordTypeKey) }}</span></span>
              <span class="tabular-nums">{{ listCounts[list.id] ?? '—' }}</span>
            </button>
          </li>
        </ul>
        <p v-else class="text-muted-foreground text-xs">No saved lists yet. A list saved on a records page shows up here.</p>
      </section>

      <section :class="[tile, donuts[1] ? 'xl:col-span-4' : 'xl:col-span-6', 'col-span-12']" aria-label="Recently opened">
        <p class="mb-1 text-sm font-medium" role="heading" aria-level="2">Recently opened</p>
        <p class="text-muted-foreground mb-3 text-xs">Pick up where you left off.</p>
        <ul v-if="recent.length > 0" class="space-y-0.5">
          <li v-for="type in recent" :key="type.name">
            <button type="button" class="hover:bg-accent focus-visible:ring-ring flex w-full items-center gap-2 rounded-md px-1.5 py-1.5 text-left text-xs outline-none transition-colors focus-visible:ring-2" @click="emit('openType', type.name)">
              <component :is="recordTypeIconFor(type.kind)" class="size-3.5 shrink-0" :style="{ color: recordTypeTintVar(type.kind) }" aria-hidden="true" />
              <span class="min-w-0 flex-1 truncate">{{ type.label }}</span>
              <span class="text-muted-foreground tabular-nums">{{ type.count_hidden ? '' : (type.record_count ?? 0) }}</span>
            </button>
          </li>
        </ul>
        <p v-else class="text-muted-foreground text-xs">Lists you open show up here.</p>
      </section>
    </div>
  </section>
</template>
