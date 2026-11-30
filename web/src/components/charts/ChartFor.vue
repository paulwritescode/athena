<script setup lang="ts">
// Draws the chart the picker chooses for the data it is given (chartPicker.ts).
// Callers describe the data; they never name a chart. A figure with nothing
// worth drawing shows as text, and no data shows the empty line.
import { computed } from 'vue'
import BarList from './BarList.vue'
import DonutChart from './DonutChart.vue'
import GroupedBars from './GroupedBars.vue'
import Histogram from './Histogram.vue'
import LineChart from './LineChart.vue'
import ProgressBar from './ProgressBar.vue'
import Sparkline from './Sparkline.vue'
import { pickChart, toBarItems, topWithOther, type ChartData } from './chartPicker'

const props = withDefaults(defineProps<{
  data: ChartData
  summary: string
  /** The figure shown when the picker answers "number" (and as the donut centre). */
  figure?: string
  height?: number
  /** Formats a ranked row or slice value. */
  valueText?: (value: number) => string
  emptyText?: string
}>(), { figure: '', height: 132, valueText: undefined, emptyText: 'Nothing to chart yet.' })
const emit = defineEmits<{ pick: [key: string] }>()

const choice = computed(() => pickChart(props.data))
const kind = computed(() => choice.value.kind)
const withText = (items: { key: string; label: string; value: number }[]) => items.map((item) => ({ ...item, text: props.valueText?.(item.value) }))
const slices = computed(() => (props.data.shape === 'categories' ? withText(topWithOther(props.data.items, 5)) : []))
const bars = computed(() => (props.data.shape === 'categories' ? toBarItems(topWithOther(props.data.items, 7), props.valueText) : []))
const centre = computed(() => (props.data.shape === 'categories' ? props.data.centerText : undefined) ?? (props.figure || undefined))
const points = computed(() => (props.data.shape === 'series' || props.data.shape === 'trend' ? props.data.points : []))
const percent = computed(() => (props.data.shape === 'progress' ? (props.data.part / props.data.whole) * 100 : 0))
</script>
<template>
  <LineChart v-if="kind === 'line' || kind === 'area'" :points="points" :summary="summary" :height="height" />
  <DonutChart v-else-if="kind === 'donut'" :slices="slices" :center-label="summary" :center-text="centre" @pick="(key: string) => emit('pick', key)" />
  <BarList v-else-if="kind === 'bars'" :items="bars" class="-mx-1.5" @pick="(key: string) => emit('pick', key)" />
  <GroupedBars v-else-if="kind === 'grouped' && data.shape === 'measures'" :labels="data.labels" :first="data.first" :second="data.second" :summary="summary" />
  <ProgressBar v-else-if="kind === 'progress'" :percent="percent" :label="summary" :summary="summary" />
  <Sparkline v-else-if="kind === 'sparkline'" :points="points" :summary="summary" />
  <Histogram v-else-if="kind === 'histogram' && data.shape === 'distribution'" :values="data.values" :summary="summary" />
  <p v-else-if="kind === 'number' && figure" class="text-2xl font-semibold tabular-nums" :aria-label="summary">{{ figure }}</p>
  <p v-else class="text-muted-foreground text-xs">{{ emptyText }}</p>
</template>
