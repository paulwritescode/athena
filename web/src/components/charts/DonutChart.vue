<script setup lang="ts">
// A donut with its legend. The ring is SVG (stroke arcs); every slice also
// reads in text beside it (name, count, share), so colour never carries the
// meaning alone. Clicking a legend row emits pick.
import { computed } from 'vue'
import { donutArcs, percent, sliceColor, type Slice } from './chartColors'

const props = defineProps<{ slices: Slice[]; centerLabel?: string; centerText?: string }>()
defineEmits<{ pick: [key: string] }>()
const RADIUS = 40
const C = 2 * Math.PI * RADIUS
const total = computed(() => props.slices.reduce((sum, slice) => sum + slice.value, 0))
const centre = computed(() => props.centerText ?? String(total.value))
// Long centre text (a currency glyph and a big amount) steps down to fit the ring.
const centreSize = computed(() => (centre.value.length > 12 ? 9 : centre.value.length > 8 ? 12 : 18))
const arcs = computed(() => donutArcs(props.slices, C))
</script>
<template>
  <div class="flex items-center gap-4">
    <svg viewBox="0 0 100 100" class="size-28 shrink-0 -rotate-90" role="img" :aria-label="`${centerLabel ?? 'Total'} ${centre}`">
      <circle cx="50" cy="50" :r="RADIUS" fill="none" stroke="var(--muted)" stroke-width="12" />
      <circle
        v-for="(arc, index) in arcs"
        :key="arc.key"
        cx="50" cy="50" :r="RADIUS" fill="none" stroke-width="12"
        :stroke="sliceColor(index)"
        :stroke-dasharray="`${Math.max(0, arc.length - 0.8)} ${C}`"
        :stroke-dashoffset="-arc.offset"
        class="transition-[stroke-dasharray] duration-(--duration-slow) ease-(--ease-out) motion-reduce:transition-none"
      />
      <g class="rotate-90 origin-center">
        <text x="50" y="50" text-anchor="middle" dominant-baseline="central" class="fill-foreground font-semibold tabular-nums" :style="{ fontSize: `${centreSize}px` }">{{ centre }}</text>
      </g>
    </svg>
    <ul class="min-w-0 flex-1 space-y-1">
      <li v-for="(slice, index) in slices" :key="slice.key">
        <button type="button" class="hover:bg-accent focus-visible:ring-ring flex w-full items-center gap-2 rounded-md px-1.5 py-1 text-left text-xs outline-none transition-colors focus-visible:ring-2" @click="$emit('pick', slice.key)">
          <span class="size-2 shrink-0 rounded-full" :style="{ background: sliceColor(index) }" aria-hidden="true" />
          <span class="min-w-0 flex-1 truncate">{{ slice.label }}</span>
          <span class="tabular-nums">{{ slice.text ?? slice.value }}</span>
          <span class="text-muted-foreground w-9 text-right tabular-nums">{{ percent(slice.value, total) }}</span>
        </button>
      </li>
    </ul>
  </div>
</template>
