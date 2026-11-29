<script setup lang="ts">
import { useContextColumn } from '@/composables/useContextColumn'

// The shell's third region. It is always mounted so panels have somewhere to
// teleport; it takes no space and is hidden from assistive tech until a page
// opens a panel in it.
const column = useContextColumn()
</script>
<template>
  <aside
    :ref="(el) => column.setHost(el as HTMLElement | null)"
    data-context-column
    aria-label="Details"
    :hidden="!column.open.value"
    class="bg-background sticky top-14 hidden h-[calc(100svh-3.5rem)] w-(--context-column-width) shrink-0 self-start overflow-y-auto overscroll-contain border-l"
    :class="column.open.value ? 'min-[1280px]:block' : undefined"
  />
</template>
