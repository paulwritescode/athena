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
    class="sticky top-14 hidden h-[calc(100svh-3.5rem)] w-[calc(var(--context-column-width)+var(--space-3))] shrink-0 self-start py-3 pr-3"
    :class="column.open.value ? 'min-[1280px]:block' : undefined"
  />
</template>
