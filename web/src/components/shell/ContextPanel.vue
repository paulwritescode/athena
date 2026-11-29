<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue'
import { useContextColumn } from '@/composables/useContextColumn'

// A page's claim on the right context column. Content shows only where the
// column fits (1280 px and up); narrower screens keep the page's own sheet or
// drawer. The title names the panel for assistive tech; the content draws its
// own header inside the card.
const props = defineProps<{ title: string }>()
const column = useContextColumn()
let release: (() => void) | null = null
watch(column.available, (ok) => {
  if (ok && !release) release = column.claim()
  if (!ok && release) { release(); release = null }
}, { immediate: true })
onBeforeUnmount(() => { release?.(); release = null })
</script>
<template>
  <Teleport v-if="column.available.value && column.host.value" :to="column.host.value">
    <section
      data-context-panel
      :aria-label="props.title"
      class="bg-card flex h-full flex-col overflow-hidden rounded-2xl border shadow-[0_1px_2px_var(--app-shadow),0_8px_24px_-12px_var(--app-shadow)]"
    >
      <slot />
    </section>
  </Teleport>
</template>
