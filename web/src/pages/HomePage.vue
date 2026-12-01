<script setup lang="ts">
// Home: what the Workspace holds at a glance, as a bento grid. The biggest
// lists as figures, a bar chart of records by list, donuts for the choice
// fields that split the most records, the saved lists with their counts, and
// the lists opened last. Every tile opens what it shows. Counts come from the
// server (ListRecords with a total); nothing here is made up.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { subscribeChanges } from '@/changeFeed'
import { recordClient } from '@/api'
import ChartFor from '@/components/charts/ChartFor.vue'
import { pickChart } from '@/components/charts/chartPicker'
import type { LinePoint } from '@/components/charts/LineChart.vue'
import type { Slice } from '@/components/charts/chartColors'
import EmptyState from '@/components/EmptyState.vue'
import StatFacts from '@/components/StatFacts.vue'
import ScopeFilterChip from '@/components/shell/ScopeFilterChip.vue'
import { loadRecentTypes } from '@/components/shell/recentRecordTypes'
import { useSavedLists } from '@/composables/useSavedLists'
import { LayoutGrid, ListFilter } from '@/icons'
import { recordTypeIconFor, recordTypeTintVar } from '@/pages/registry'
import type { SavedList } from '@/gen/athena/v1/lists_pb'
import type { RecordType } from '@/types'
import { choiceCharts, greeting, homeLists, rankedByRecords, statFactText, statFacts, totalRecords, type ChoiceChart } from './homeData'
import { changeText, toSeries, trendCandidates, worthDrawing, type Grain, type SeriesPoint } from './trends'

const props = defineProps<{ recordTypes: RecordType[]; username: string; displayName?: string }>()
const emit = defineEmits<{ openType: [name: string]; openList: [list: SavedList] }>()

const lists = useSavedLists()
onMounted(() => { void lists.load() })

const top = computed(() => rankedByRecords(props.recordTypes, 4))
const bars = computed<Slice[]>(() => rankedByRecords(props.recordTypes, 8).map((type) => ({ key: type.name, label: type.label, value: type.record_count ?? 0 })))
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
  // A split that is not at least two real parts has no chart worth showing.
  donuts.value = result
    .map((donut) => ({ ...donut, slices: donut.slices.filter((slice) => slice.value > 0) }))
    .filter((donut) => pickChart({ shape: 'categories', items: donut.slices, additive: true }).kind === 'donut')
  donutsState.value = 'ready'
}
watch(() => props.recordTypes.map((type) => `${type.name}:${type.record_count ?? 0}`).join('|'), () => { void loadDonuts() }, { immediate: true })

// Tile facts: up to two small lines under a count, from the server's own
// counts. A fact that fails or is zero is left out.
const facts = ref<Record<string, string[]>>({})
async function count(typeName: string, filter: string): Promise<number> {
  const res = await recordClient.listRecords({ recordTypeKey: typeName, pageSize: 1, filter, includeTotal: true })
  return Number(res.total)
}
async function loadFacts() {
  const entries = await Promise.all(top.value.map(async (type) => {
    const lines = await Promise.all(statFacts(type).map(async (plan) => {
      try {
        if (plan.kind === 'top-choice') {
          const counts = await Promise.all((plan.field.values ?? []).map(async (choice) => ({ label: choice.label, value: await count(type.name, `doc.${plan.field.name} == '${choice.value}'`) })))
          const best = counts.reduce((a, b) => (b.value > a.value ? b : a), counts[0]!)
          return statFactText(plan, best.value, best.label)
        }
        return statFactText(plan, await count(type.name, plan.filter))
      } catch {
        return null
      }
    }))
    return [type.name, lines.filter((line): line is string => line !== null)] as const
  }))
  facts.value = Object.fromEntries(entries)
}
watch(() => top.value.map((type) => `${type.name}:${type.record_count ?? 0}`).join('|'), () => { void loadFacts() }, { immediate: true })
// Line charts: the date fields that carry the most meaning, over the last year.
// Home asks for daily points, picks the grain that fits (days, weeks, months),
// and shows a chart only when it has a shape: three points and some movement.
type Trend = { key: string; title: string; caption: string; grain: Grain; points: SeriesPoint[]; latest: string; change: string; summary: string; money: boolean; typeName: string }
const trends = ref<Trend[]>([])
const trendsState = ref<'loading' | 'ready'>('loading')
function moneyText(text: string, currency: string | undefined): string {
  const amount = Number(text).toLocaleString('en-US', { maximumFractionDigits: 2 })
  return currency ? `${currency} ${amount}` : amount
}
async function loadTrends() {
  const candidates = trendCandidates(props.recordTypes, 5)
  trendsState.value = 'loading'
  const from = new Date(Date.now() - 365 * 86400000).toISOString().slice(0, 10)
  const found = await Promise.all(candidates.map(async (candidate): Promise<Trend | null> => {
    try {
      const res = await recordClient.aggregateRecords({ recordTypeKey: candidate.type.name, groupField: candidate.dateField.name, bucket: 'day', measureField: candidate.measure?.name ?? '', from })
      const { grain, points } = toSeries(res.points.map((point) => ({ bucket: point.bucket, value: point.value })))
      if (!worthDrawing(points)) return null
      const money = candidate.measure?.type === 'Money'
      const measureLabel = candidate.measure ? candidate.measure.label.toLowerCase() : 'records'
      const last = points[points.length - 1]!
      const latest = candidate.measure ? moneyText(last.text, money ? candidate.measure.currency : candidate.measure.uom) : `${last.value.toLocaleString('en-US')} records`
      const title = `${candidate.type.label}: ${measureLabel} by ${grain}`
      return {
        key: `${candidate.type.name}:${candidate.dateField.name}`, title, caption: `By ${candidate.dateField.label.toLowerCase()}`, grain, points, latest,
        change: changeText(points, grain), money, typeName: candidate.type.name,
        summary: `${title}: ${points.length} points from ${points[0]!.label} to ${last.label}, latest ${latest}`,
      }
    } catch {
      return null
    }
  }))
  trends.value = found.filter((trend): trend is Trend => trend !== null).slice(0, 2)
  trendsState.value = 'ready'
}
watch(() => props.recordTypes.map((type) => `${type.name}:${type.record_count ?? 0}`).join('|'), () => { void loadTrends() }, { immediate: true })
function linePoints(trend: Trend): LinePoint[] {
  return trend.points.map((point) => ({ key: point.key, label: point.label, value: point.value, text: trend.money ? moneyText(point.text, undefined) : point.value.toLocaleString('en-US') }))
}

// Saved lists with their counts.
const listCounts = ref<Record<string, number | null>>({})
const shownLists = computed(() => lists.lists.value.filter((list) => props.recordTypes.some((type) => type.name === list.recordTypeKey)).slice(0, 6))
// Lists marked to show on Home lead the grid as count tiles, like the biggest lists.
const homeTiles = computed(() => homeLists(lists.lists.value, props.recordTypes, 4))
const countedLists = computed(() => [...new Map([...shownLists.value, ...homeTiles.value].map((list) => [list.id, list])).values()])
async function loadListCounts(items: SavedList[]) {
  const entries = await Promise.all(items.map(async (list) => {
    try {
      const res = await recordClient.listRecords({ recordTypeKey: list.recordTypeKey, pageSize: 1, filter: list.conditionExpr, includeTotal: true })
      return [list.id, Number(res.total)] as const
    } catch {
      return [list.id, null] as const
    }
  }))
  listCounts.value = Object.fromEntries(entries)
}
watch(countedLists, (items) => { void loadListCounts(items) }, { immediate: true })
// Another person's save changes the figures here: ask again for the tiles and
// charts (counts come from the server, never from the notice).
const unsubscribe = subscribeChanges('*', (notices) => {
  if (notices.every((notice) => notice.source === 'local')) return
  void loadDonuts()
  void loadFacts()
  void loadTrends()
  void loadListCounts(countedLists.value)
})
onBeforeUnmount(unsubscribe)
function typeLabel(key: string): string {
  return props.recordTypes.find((type) => type.name === key)?.label ?? key
}
const tile = 'bg-card rounded-card border p-4 '
// Count tiles share one fixed height: label, figure and one reserved fact line.
const countTile = 'h-32 min-w-0 overflow-hidden'
</script>
<template>
  <section class="page-content view-page" aria-label="Home">
    <div class="view-head">
      <div>
        <h1>{{ greeting(new Date()) }}{{ displayName ? `, ${displayName.split(' ')[0]}` : '' }}</h1>
        <p class="lead">{{ today.format(new Date()) }}. <template v-if="total > 0">{{ total.toLocaleString('en-US') }} records across {{ typeCount }} lists.</template><template v-else>Nothing has been recorded yet.</template></p>
        <ScopeFilterChip class="mt-2" />
      </div>
    </div>

    <EmptyState v-if="recordTypes.length === 0" :icon="LayoutGrid" title="Nothing to show yet" body="When there are lists you can read, their figures and charts appear here." />
    <div v-else class="grid grid-cols-12 gap-3">
      <button
        v-for="list in homeTiles"
        :key="list.id"
        type="button"
        :class="[tile, countTile, 'focus-visible:outline-ring hover:bg-accent/40 col-span-6 flex flex-col gap-3 text-left outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid xl:col-span-3']"
        :aria-label="`${list.name}: ${listCounts[list.id] ?? 'counting'}`"
        @click="emit('openList', list)"
      >
        <span class="flex items-center gap-2 text-xs font-medium">
          <ListFilter class="size-3.5" style="color: var(--tint-rose)" aria-hidden="true" />
          <span class="text-muted-foreground truncate">{{ list.name }}</span>
        </span>
        <span class="text-3xl font-semibold tabular-nums">{{ listCounts[list.id] ?? '—' }}</span>
        <span class="text-muted-foreground -mt-1 block h-4 truncate text-xs leading-4">{{ typeLabel(list.recordTypeKey) }}</span>
      </button>
      <button
        v-for="type in top"
        :key="type.name"
        type="button"
        :class="[tile, countTile, 'focus-visible:outline-ring hover:bg-accent/40 col-span-6 flex flex-col gap-3 text-left outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid xl:col-span-3']"
        @click="emit('openType', type.name)"
      >
        <span class="flex items-center gap-2 text-xs font-medium">
          <component :is="recordTypeIconFor(type)" class="size-3.5" :style="{ color: recordTypeTintVar(type) }" aria-hidden="true" />
          <span class="text-muted-foreground truncate">{{ type.label }}</span>
        </span>
        <span class="text-3xl font-semibold tabular-nums">{{ (type.record_count ?? 0).toLocaleString('en-US') }}</span>
        <StatFacts :facts="facts[type.name] ?? []" />
      </button>

      <section
        v-for="trend in trends"
        :key="trend.key"
        :class="[tile, trends.length === 1 ? 'col-span-12' : 'col-span-12 xl:col-span-6']"
        :aria-label="trend.title"
      >
        <div class="mb-2 flex items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="text-sm font-medium" role="heading" aria-level="2">{{ trend.title }}</p>
            <p class="text-muted-foreground text-xs">{{ trend.caption }}</p>
          </div>
          <div class="text-right">
            <p class="text-lg leading-tight font-semibold tabular-nums">{{ trend.latest }}</p>
            <p v-if="trend.change" class="text-muted-foreground text-xs">{{ trend.change }}</p>
          </div>
        </div>
        <ChartFor :data="{ shape: 'series', points: linePoints(trend) }" :summary="trend.summary" />
      </section>

      <section :class="[tile, 'col-span-12 xl:col-span-7']" aria-label="Records by list">
        <p class="mb-1 text-sm font-medium" role="heading" aria-level="2">Records by list</p>
        <p class="text-muted-foreground mb-3 text-xs">The lists that hold the most.</p>
        <ChartFor :data="{ shape: 'categories', items: bars, additive: false }" summary="Records by list" @pick="(key: string) => emit('openType', key)" />
      </section>

      <section v-if="donutsState === 'loading' || donuts.length > 0" :class="[tile, 'col-span-12 xl:col-span-5']" :aria-label="donuts[0] ? `${donuts[0].chart.type.label} by ${donuts[0].chart.field.label}` : 'Breakdown'">
        <template v-if="donuts[0]">
          <p class="mb-1 text-sm font-medium" role="heading" aria-level="2">{{ donuts[0].chart.type.label }} by {{ donuts[0].chart.field.label.toLowerCase() }}</p>
          <p class="text-muted-foreground mb-3 text-xs">How the {{ donuts[0].chart.type.label.toLowerCase() }} records split.</p>
          <ChartFor :data="{ shape: 'categories', items: donuts[0].slices, additive: true }" :summary="donuts[0].chart.type.label" @pick="emit('openType', donuts[0]!.chart.type.name)" />
        </template>
        <p v-else class="text-muted-foreground text-xs">Counting…</p>
      </section>

      <section v-if="donuts[1]" :class="[tile, 'col-span-12 xl:col-span-4']" :aria-label="`${donuts[1].chart.type.label} by ${donuts[1].chart.field.label}`">
        <p class="mb-1 text-sm font-medium" role="heading" aria-level="2">{{ donuts[1].chart.type.label }} by {{ donuts[1].chart.field.label.toLowerCase() }}</p>
        <p class="text-muted-foreground mb-3 text-xs">How the {{ donuts[1].chart.type.label.toLowerCase() }} records split.</p>
        <ChartFor :data="{ shape: 'categories', items: donuts[1].slices, additive: true }" :summary="donuts[1].chart.type.label" @pick="emit('openType', donuts[1]!.chart.type.name)" />
      </section>

      <section :class="[tile, donuts[1] ? 'xl:col-span-4' : 'xl:col-span-6', 'col-span-12']" aria-label="Saved lists">
        <p class="mb-1 text-sm font-medium" role="heading" aria-level="2">Saved lists</p>
        <p class="text-muted-foreground mb-3 text-xs">Questions already asked, with today's answer.</p>
        <ul v-if="shownLists.length > 0" class="space-y-0.5">
          <li v-for="list in shownLists" :key="list.id">
            <button type="button" class="hover:bg-accent focus-visible:outline-ring flex w-full items-center gap-2 rounded-control px-1.5 py-1.5 text-left text-xs outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid" @click="emit('openList', list)">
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
            <button type="button" class="hover:bg-accent focus-visible:outline-ring flex w-full items-center gap-2 rounded-control px-1.5 py-1.5 text-left text-xs outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid" @click="emit('openType', type.name)">
              <component :is="recordTypeIconFor(type)" class="size-3.5 shrink-0" :style="{ color: recordTypeTintVar(type) }" aria-hidden="true" />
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
