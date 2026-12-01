<script setup lang="ts">
import { useContextColumn } from '@/composables/useContextColumn'

// The shell's third region. It is always mounted so panels have somewhere to
// teleport; it takes no space and is hidden from assistive tech until a page
// opens a panel in it. The panel is one floating column from top to bottom,
// inset from the edges: true white with a hairline, no shadow in light (a
// shadow in dark), a layer beside the work, not a wall.
const column = useContextColumn()
</script>
<template>
  <aside
    :ref="(el) => column.setHost(el as HTMLElement | null)"
    data-context-column
    aria-label="Details"
    :hidden="!column.open.value"
    :style="column.widened.value ? { '--context-column-width': '34rem' } : undefined"
    class="hidden min-h-0 w-(--context-column-width) shrink-0 flex-col gap-2 py-2 pr-2"
    :class="column.open.value ? 'min-[1280px]:flex' : undefined"
  />
</template>
