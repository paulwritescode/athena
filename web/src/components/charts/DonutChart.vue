<script setup lang="ts">
// A donut with its legend. The ring is SVG (stroke arcs) with a hairline gap in
// the card colour between slices. Every slice reads in text beside it (name,
// full amount, share), so colour never carries the meaning alone. Legend rows
// wrap: the name truncates (its title carries the whole name) and the amount
// never does. Hovering or focusing a legend row lights its slice and dims the
// rest; clicking a row emits pick.
import { computed, ref } from 'vue'
import { donutArcs, percent, sliceColors, type Slice } from './chartColors'
const props = defineProps<{ slices: Slice[]; centerLabel?: string; centerText?: string }>()
defineEmits<{ pick: [key: string] }>()
const RADIUS = 40
const C = 2 * Math.PI * RADIUS
const GAP = 1.4
const total = computed(() => props.slices.reduce((sum, slice) => sum + slice.value, 0))
const centre = computed(() => props.centerText ?? String(total.value))
// Long centre text (a currency glyph and a big amount) steps down to fit the ring.
const centreSize = computed(() => (centre.value.length > 12 ? 8 : centre.value.length > 8 ? 10 : 18))
const arcs = computed(() => donutArcs(props.slices, C))
const colours = computed(() => sliceColors(props.slices))
const active = ref<string | null>(null)
const amount = (slice: Slice) => String(slice.text ?? slice.value)
const describe = (slice: Slice) => `${slice.label}, ${amount(slice)}, ${percent(slice.value, total.value)}`
</script>
<template>
  <div class="flex flex-wrap items-center justify-center gap-x-4 gap-y-2" data-donut>
    <svg viewBox="0 0 100 100" class="size-28 shrink-0 -rotate-90" role="group" :aria-label="`${centerLabel ?? 'Total'} ${centre}`">
      <circle cx="50" cy="50" :r="RADIUS" fill="none" stroke="var(--muted)" stroke-width="12" />
      <circle
        v-for="(arc, index) in arcs"
        :key="arc.key"
        cx="50" cy="50" :r="RADIUS" fill="none" stroke-width="12"
        :stroke="colours[index]"
        :stroke-dasharray="`${arc.length} ${C}`"
        :stroke-dashoffset="-arc.offset"
        :opacity="active !== null && active !== arc.key ? 0.4 : 1"
        role="img"
        :aria-label="describe(slices[index]!)"
        data-donut-slice
        class="transition-[stroke-dasharray,opacity] duration-(--duration-base) ease-(--ease-out) motion-reduce:transition-none"
      ><title>{{ describe(slices[index]!) }}</title></circle>
      <template v-if="arcs.length > 1">
        <circle
          v-for="arc in arcs"
          :key="`gap-${arc.key}`"
          cx="50" cy="50" :r="RADIUS" fill="none" stroke-width="12" stroke="var(--card)"
          :stroke-dasharray="`${GAP} ${C}`"
          :stroke-dashoffset="-(arc.offset - GAP / 2)"
          aria-hidden="true"
        />
      </template>
      <g class="rotate-90 origin-center">
        <text x="50" y="50" text-anchor="middle" dominant-baseline="central" class="fill-foreground font-semibold tabular-nums" :style="{ fontSize: `${centreSize}px` }">{{ centre }}</text>
      </g>
    </svg>
    <ul class="min-w-64 flex-1 space-y-1">
      <li v-for="(slice, index) in slices" :key="slice.key">
        <button
          type="button"
          class="hover:bg-accent focus-visible:outline-ring flex w-full flex-wrap items-center gap-x-2 rounded-control px-1.5 py-1 text-left text-xs outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid"
          data-donut-row
          @click="$emit('pick', slice.key)"
          @pointerenter="active = slice.key"
          @pointerleave="active = null"
          @focus="active = slice.key"
          @blur="active = null"
        >
          <span class="size-2 shrink-0 rounded-pill" :style="{ background: colours[index] }" aria-hidden="true" />
          <span class="min-w-20 flex-1 truncate" :title="slice.label">{{ slice.label }}</span>
          <span class="ml-auto flex shrink-0 items-baseline gap-2">
            <span class="whitespace-nowrap tabular-nums" data-donut-amount>{{ amount(slice) }}</span>
            <span class="text-muted-foreground w-9 text-right tabular-nums">{{ percent(slice.value, total) }}</span>
          </span>
        </button>
      </li>
    </ul>
  </div>
</template>
