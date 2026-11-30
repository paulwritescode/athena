<script setup lang="ts">
// A part of a whole as one bar (paid against the total). The fill takes the
// first chart token so it follows the Workspace accent; the track is muted.
// The meaning is also in words, so colour is never the only carrier.
const props = defineProps<{ percent: number; label: string; summary: string }>()
</script>
<template>
  <div
    class="bg-muted h-1.5 w-full overflow-hidden rounded-full"
    role="progressbar"
    :aria-label="props.label"
    :aria-valuenow="Math.round(props.percent)"
    aria-valuemin="0"
    aria-valuemax="100"
    :aria-valuetext="props.summary"
  >
    <div class="h-full rounded-full transition-[width] duration-(--duration-base) ease-(--ease-out)" :style="{ width: `${Math.max(0, Math.min(100, props.percent))}%`, background: 'var(--chart-1)' }" />
  </div>
</template>
