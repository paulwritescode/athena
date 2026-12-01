<script setup lang="ts">
// How many numbers fall in each range: touching columns in --chart-1, with the
// smallest and largest value under the ends and the count as a tooltip.
import { computed } from 'vue'
import { histogramBins } from './chartPicker'
const props = withDefaults(defineProps<{ values: number[]; summary: string; bins?: number }>(), { bins: 8 })
const bins = computed(() => histogramBins(props.values, props.bins))
const peak = computed(() => Math.max(1, ...bins.value.map((bin) => bin.count)))
const fmt = (value: number) => value.toLocaleString('en-US', { maximumFractionDigits: 1 })
</script>
<template>
  <figure class="space-y-1" role="img" :aria-label="summary">
    <div class="flex h-24 items-end gap-px">
      <span
        v-for="(bin, index) in bins"
        :key="index"
        class="min-w-0 flex-1 rounded-t-badge transition-[height] duration-(--duration-slow) ease-(--ease-out) motion-reduce:transition-none"
        :style="{ height: `${Math.max(bin.count === 0 ? 0 : 4, (bin.count / peak) * 100)}%`, background: 'var(--chart-1)' }"
        :title="`${fmt(bin.from)} to ${fmt(bin.to)}: ${bin.count}`"
      />
    </div>
    <div class="text-muted-foreground flex justify-between text-[11px] tabular-nums">
      <span>{{ fmt(bins[0]?.from ?? 0) }}</span>
      <span>{{ fmt(bins[bins.length - 1]?.to ?? 0) }}</span>
    </div>
  </figure>
</template>
