<script setup lang="ts">
// A line chart for one series over time: a smooth curve with a soft area under
// it, round axis ticks, and a crosshair with a value readout on hover or touch.
// The colour is a chart token; every value is also readable as text through the
// summary label and the latest figure the page shows beside it.
import { computed, ref, useId } from 'vue'
import { useElementSize } from '@vueuse/core'
import { monotonePath, nearestIndex, niceTicks } from './lineMath'

export type LinePoint = { key: string; label: string; value: number; text?: string }
const props = withDefaults(defineProps<{ points: LinePoint[]; summary: string; color?: string; height?: number; tickFormat?: (value: number) => string }>(), { color: 'var(--chart-1)', height: 168, tickFormat: undefined })
const gradient = useId()
const frame = ref<HTMLElement | null>(null)
const { width } = useElementSize(frame)
const left = 40
const right = 10
const top = 10
const bottom = 22
const plotWidth = computed(() => Math.max(60, width.value - left - right))
const plotHeight = computed(() => props.height - top - bottom)
const range = computed(() => {
  const values = props.points.map((point) => point.value)
  const max = Math.max(0, ...values)
  const min = Math.min(0, ...values)
  const ticks = niceTicks(min, max, 4)
  return { min: ticks[0]!, max: ticks[ticks.length - 1]!, ticks }
})
function yOf(value: number): number {
  const span = range.value.max - range.value.min || 1
  return top + plotHeight.value - ((value - range.value.min) / span) * plotHeight.value
}
const xs = computed(() => props.points.map((_, index) => left + (props.points.length === 1 ? plotWidth.value / 2 : (index / (props.points.length - 1)) * plotWidth.value)))
const coordinates = computed<[number, number][]>(() => props.points.map((point, index) => [xs.value[index]!, yOf(point.value)]))
const line = computed(() => monotonePath(coordinates.value))
const area = computed(() => {
  if (coordinates.value.length < 2) return ''
  const base = yOf(Math.max(range.value.min, 0))
  const last = coordinates.value[coordinates.value.length - 1]!
  const first = coordinates.value[0]!
  return `${line.value} L${last[0]},${base} L${first[0]},${base} Z`
})
// Axis labels: the first, the middle and the last point, so they never collide.
const axisLabels = computed(() => {
  const n = props.points.length
  const picks = n <= 2 ? [...props.points.keys()] : [0, Math.floor((n - 1) / 2), n - 1]
  return picks.map((index) => ({ index, x: xs.value[index]!, label: props.points[index]!.label, anchor: index === 0 ? 'start' : index === n - 1 ? 'end' : 'middle' }))
})
const hover = ref<number | null>(null)
function onMove(event: PointerEvent) {
  const box = frame.value?.getBoundingClientRect()
  if (!box || props.points.length === 0) return
  hover.value = nearestIndex(xs.value, event.clientX - box.left)
}
const shown = computed(() => (hover.value === null ? null : props.points[hover.value] ?? null))
const tipLeft = computed(() => (hover.value === null ? 0 : Math.min(Math.max(xs.value[hover.value]! - 56, 0), Math.max(0, width.value - 112))))
const ticksText = (value: number) => (props.tickFormat ? props.tickFormat(value) : value.toLocaleString('en-US', { maximumFractionDigits: 1, notation: Math.abs(value) >= 10000 ? 'compact' : 'standard' }))
</script>
<template>
  <div ref="frame" class="relative w-full select-none" :style="{ height: `${height}px` }" @pointermove="onMove" @pointerleave="hover = null">
    <svg v-if="width > 0" :width="width" :height="height" role="img" :aria-label="summary" class="block overflow-visible">
      <defs>
        <linearGradient :id="gradient" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" :stop-color="color" stop-opacity="0.22" />
          <stop offset="100%" :stop-color="color" stop-opacity="0" />
        </linearGradient>
      </defs>
      <g v-for="tick in range.ticks" :key="tick">
        <line :x1="left" :x2="left + plotWidth" :y1="yOf(tick)" :y2="yOf(tick)" stroke="var(--border)" :stroke-dasharray="tick === 0 ? undefined : '3 4'" />
        <text :x="left - 8" :y="yOf(tick)" text-anchor="end" dominant-baseline="central" class="fill-muted-foreground text-[11px] tabular-nums">{{ ticksText(tick) }}</text>
      </g>
      <path v-if="area" :d="area" :fill="`url(#${gradient})`" />
      <path :d="line" fill="none" :stroke="color" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round" />
      <text v-for="item in axisLabels" :key="item.index" :x="item.x" :y="height - 4" :text-anchor="item.anchor" class="fill-muted-foreground text-[11px]">{{ item.label }}</text>
      <template v-if="hover !== null">
        <line :x1="xs[hover]" :x2="xs[hover]" :y1="top" :y2="top + plotHeight" stroke="var(--foreground)" stroke-opacity="0.25" />
        <circle :cx="xs[hover]" :cy="yOf(points[hover]!.value)" r="4.5" fill="var(--card)" :stroke="color" stroke-width="2.25" />
      </template>
      <circle v-else-if="points.length > 0" :cx="xs[points.length - 1]" :cy="yOf(points[points.length - 1]!.value)" r="3.5" :fill="color" />
    </svg>
    <div v-if="shown" class="bg-foreground text-background pointer-events-none absolute top-0 rounded-control px-2 py-1 text-xs whitespace-nowrap" :style="{ left: `${tipLeft}px` }">
      <span class="opacity-70">{{ shown.label }}</span>
      <span class="ml-2 font-medium tabular-nums">{{ shown.text ?? shown.value.toLocaleString('en-US') }}</span>
    </div>
  </div>
</template>
