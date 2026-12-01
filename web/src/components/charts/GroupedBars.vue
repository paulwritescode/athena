<script setup lang="ts">
// Two measures side by side over the same categories (planned against actual).
// Colours are --chart-1 and --chart-2; a legend names them and each column
// carries its figure as a tooltip, so colour is never the only carrier.
import { computed } from 'vue'
import type { MeasureSeries } from './chartPicker'
const props = defineProps<{ labels: string[]; first: MeasureSeries; second: MeasureSeries; summary: string }>()
const max = computed(() => Math.max(1, ...props.first.values, ...props.second.values))
const series = computed(() => [
  { ...props.first, color: 'var(--chart-1)' },
  { ...props.second, color: 'var(--chart-2)' },
])
</script>
<template>
  <figure class="space-y-2" role="img" :aria-label="summary">
    <ul class="text-muted-foreground flex gap-3 text-xs">
      <li v-for="item in series" :key="item.label" class="flex items-center gap-1.5">
        <span class="size-2 rounded-pill" :style="{ background: item.color }" aria-hidden="true" />{{ item.label }}
      </li>
    </ul>
    <div class="flex h-32 items-end gap-2">
      <div v-for="(label, index) in labels" :key="label + index" class="flex min-w-0 flex-1 flex-col items-center gap-1">
        <div class="flex h-28 w-full items-end justify-center gap-0.5">
          <span
            v-for="item in series"
            :key="item.label"
            class="w-1/3 max-w-4 rounded-t-badge transition-[height] duration-(--duration-slow) ease-(--ease-out) motion-reduce:transition-none"
            :style="{ height: `${Math.max(2, ((item.values[index] ?? 0) / max) * 100)}%`, background: item.color }"
            :title="`${item.label}: ${(item.values[index] ?? 0).toLocaleString('en-US')}`"
          />
        </div>
        <span class="text-muted-foreground w-full truncate text-center text-[11px]" :title="label">{{ label }}</span>
      </div>
    </div>
  </figure>
</template>
