<script setup lang="ts">
import { useContextColumn } from '@/composables/useContextColumn'

// The shell's third region. It is always mounted so panels have somewhere to
// teleport; it takes no space and is hidden from assistive tech until a page
// opens a panel in it. The panel itself is a floating card with a hairline and
// a soft shadow: a floating layer beside the work, not a wall.
const column = useContextColumn()
</script>
<template>
  <aside
    :ref="(el) => column.setHost(el as HTMLElement | null)"
    data-context-column
    aria-label="Details"
    :hidden="!column.open.value"
    :style="column.widened.value ? { '--context-column-width': '34rem' } : undefined"
    class="hidden min-h-0 w-(--context-column-width) shrink-0 overflow-y-auto overscroll-contain"
    :class="column.open.value ? 'min-[1280px]:block' : undefined"
  />
</template>
