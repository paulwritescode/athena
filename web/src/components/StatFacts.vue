<script setup lang="ts">
// The one reserved line under a Home tile's count: facts such as "30 yes, 10
// plus one" on one line, comma separated. When they do not all fit, whole
// phrases go into groups that cross-fade every 4 s (120 ms opacity). Rotation
// pauses while the tile is hovered or focused; under reduced motion the groups
// swap without a fade. The tooltip and screen-reader text carry every fact.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { groupFacts } from '@/pages/homeData'
const props = defineProps<{ facts: string[] }>()
const FALLBACK_CHARS = 24
const CHAR_WIDTH = 6.6
const ROTATE_MS = 4000
const FADE_MS = 120
const root = ref<HTMLElement | null>(null)
const budget = ref(FALLBACK_CHARS)
const groups = computed(() => groupFacts(props.facts, (line) => line.length <= budget.value))
const index = ref(0)
const shown = ref(true)
const paused = ref(false)
const reduced = typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
const line = computed(() => (groups.value[index.value % Math.max(1, groups.value.length)] ?? []).join(', '))
const all = computed(() => props.facts.join(', '))
let timer: ReturnType<typeof setInterval> | undefined
let fade: ReturnType<typeof setTimeout> | undefined
function step() {
  if (paused.value || groups.value.length < 2) return
  const swap = () => { index.value = (index.value + 1) % groups.value.length; shown.value = true }
  if (reduced) { swap(); return }
  shown.value = false
  fade = setTimeout(swap, FADE_MS)
}
watch(groups, () => { index.value = 0; shown.value = true })
let observer: ResizeObserver | undefined
let tile: HTMLElement | null = null
const pause = () => { paused.value = true }
const resume = () => { paused.value = false }
onMounted(() => {
  const measure = () => {
    const width = root.value?.clientWidth ?? 0
    if (width > 0) budget.value = Math.max(8, Math.floor(width / CHAR_WIDTH))
  }
  measure()
  if (typeof ResizeObserver !== 'undefined' && root.value) {
    observer = new ResizeObserver(measure)
    observer.observe(root.value)
  }
  tile = root.value?.closest('button') ?? null
  for (const name of ['pointerenter', 'focusin']) tile?.addEventListener(name, pause)
  for (const name of ['pointerleave', 'focusout']) tile?.addEventListener(name, resume)
  timer = setInterval(step, ROTATE_MS)
})
onBeforeUnmount(() => {
  clearInterval(timer)
  clearTimeout(fade)
  observer?.disconnect()
  for (const name of ['pointerenter', 'focusin']) tile?.removeEventListener(name, pause)
  for (const name of ['pointerleave', 'focusout']) tile?.removeEventListener(name, resume)
})
</script>
<template>
  <span ref="root" class="text-muted-foreground -mt-1 block h-4 min-w-0 text-xs leading-4" :title="all" data-stat-facts>
    <span class="block truncate transition-opacity duration-(--duration-fast) motion-reduce:transition-none" :class="shown ? 'opacity-100' : 'opacity-0'" aria-hidden="true">{{ line || '\u00a0' }}</span>
    <span class="sr-only">{{ all }}</span>
  </span>
</template>
