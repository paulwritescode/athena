<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from 'cn'

const props = defineProps<{
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <main
    data-slot="sidebar-inset"
    :class="cn(
      // The canvas is an inset card on the sidebar's chrome: 8 px from the window
      // edge, 12 px radius, a hairline, no shadow (docs/design/athena-desk-philosophy.md,
      // Surfaces). From 640 px it is exactly one viewport tall and scrolls inside.
      'bg-background relative flex w-full flex-1 flex-col min-[640px]:peer-data-[variant=inset]:m-2 min-[640px]:peer-data-[variant=inset]:ml-0 min-[640px]:peer-data-[variant=inset]:h-[calc(100svh-1rem)] min-[640px]:peer-data-[variant=inset]:overflow-hidden min-[640px]:peer-data-[variant=inset]:rounded-card min-[640px]:peer-data-[variant=inset]:border min-[640px]:peer-data-[variant=inset]:border-sidebar-border min-[640px]:peer-data-[variant=inset]:peer-data-[state=collapsed]:ml-2',
      props.class,
    )"
  >
    <slot />
  </main>
</template>
