<script setup lang="ts">
// Horizontal bars with the name and the figure on every row: a quiet way to
// compare a handful of things. The bar is --chart-1; the figure is also text.
import { computed } from 'vue'

export type BarItem = { key: string; label: string; value: number; hint?: string; text?: string }
const props = defineProps<{ items: BarItem[] }>()
defineEmits<{ pick: [key: string] }>()
const max = computed(() => Math.max(1, ...props.items.map((item) => item.value)))
</script>
<template>
  <ul class="space-y-1">
    <li v-for="item in items" :key="item.key">
      <button type="button" class="hover:bg-accent focus-visible:outline-ring grid w-full grid-cols-[minmax(0,9rem)_minmax(0,1fr)_max-content] items-center gap-3 rounded-control px-1.5 py-1 text-left text-xs outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid" @click="$emit('pick', item.key)">
        <span class="truncate" :title="item.hint ?? item.label">{{ item.label }}</span>
        <span class="bg-muted h-2 overflow-hidden rounded-pill" aria-hidden="true">
          <span class="block h-full rounded-pill transition-[width] duration-(--duration-slow) ease-(--ease-out)" :style="{ width: `${Math.max(2, (item.value / max) * 100)}%`, background: 'var(--chart-1)' }" />
        </span>
        <span class="text-right tabular-nums">{{ item.text ?? item.value.toLocaleString('en-US') }}</span>
      </button>
    </li>
  </ul>
</template>
