<script setup lang="ts">
// A small line with no axes, for one figure and its recent movement. The
// figure itself is text beside it; the line is --chart-1.
import { computed } from 'vue'
import { monotonePath } from './lineMath'
import type { LinePoint } from './LineChart.vue'
const props = withDefaults(defineProps<{ points: LinePoint[]; summary: string; height?: number }>(), { height: 28 })
const W = 100
const d = computed(() => {
  const values = props.points.map((point) => point.value)
  const min = Math.min(...values)
  const span = Math.max(...values) - min || 1
  const pad = 2
  return monotonePath(values.map((value, index): [number, number] => [(index / Math.max(1, values.length - 1)) * W, props.height - pad - ((value - min) / span) * (props.height - 2 * pad)]))
})
</script>
<template>
  <svg :viewBox="`0 0 ${W} ${height}`" preserveAspectRatio="none" class="block w-full" :style="{ height: `${height}px` }" role="img" :aria-label="summary">
    <path :d="d" fill="none" stroke="var(--chart-1)" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" vector-effect="non-scaling-stroke" />
  </svg>
</template>
