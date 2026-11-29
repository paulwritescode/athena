<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue'
import { useContextColumn } from '@/composables/useContextColumn'

// A page's claim on the right context column. Content shows only where the
// column fits (1280 px and up); `fallback` says nothing here because narrower
// screens keep the page's own sheet or drawer. Header words are the title the
// panel shows above its content.
defineProps<{ title: string; description?: string }>()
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
    <section data-context-panel class="flex flex-col gap-4 p-4">
      <header class="flex flex-col gap-1">
        <h2 class="text-sm font-semibold">{{ title }}</h2>
        <p v-if="description" class="text-muted-foreground text-xs">{{ description }}</p>
      </header>
      <slot />
    </section>
  </Teleport>
</template>
