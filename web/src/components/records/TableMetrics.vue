<script setup lang="ts">
// The strip above a Records table: one quiet pill per metric, name then its
// count. "All" clears the filter. The pill for what is applied reads as
// pressed. Counts stay "—" until the server answers. Neutral colours only;
// the accent belongs to the page's one primary action.
import { metricCount } from './tableMetrics'

export type MetricItem = { key: string; label: string; count: number | null }
defineProps<{ items: MetricItem[]; activeKey: string }>()
defineEmits<{ pick: [key: string] }>()
</script>
<template>
  <div v-if="items.length > 1" class="mb-2 flex flex-wrap items-center gap-1.5" role="group" aria-label="Quick counts">
    <button
      v-for="item in items"
      :key="item.key"
      type="button"
      class="focus-visible:outline-ring inline-flex h-7 items-center gap-1.5 rounded-pill border px-2.5 text-xs outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid"
      :class="item.key === activeKey ? 'bg-accent text-foreground border-foreground/20 font-medium' : 'text-muted-foreground hover:bg-accent hover:text-foreground'"
      :aria-pressed="item.key === activeKey"
      @click="$emit('pick', item.key)"
    >
      <span>{{ item.label }}</span>
      <span class="tabular-nums" :class="item.key === activeKey ? 'text-foreground' : 'text-foreground/70'">{{ metricCount(item.count) }}</span>
    </button>
  </div>
</template>
