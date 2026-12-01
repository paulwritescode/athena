<script setup lang="ts">
// A sidebar group caption: the group name, how many items it holds, and the
// collapse chevron. Hidden in the icon rail, where groups have no heading.
import { ChevronDown } from '@/icons'
defineProps<{ label: string; count?: number; open: boolean }>()
</script>
<template>
  <button
    class="text-sidebar-foreground/60 hover:text-sidebar-foreground focus-visible:outline-ring group/caption flex h-7 w-full shrink-0 items-center gap-2 rounded-control px-3 text-xs font-medium outline-hidden transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid group-data-[collapsible=icon]:hidden"
    :aria-expanded="open"
  >
    <span class="truncate text-xs">{{ label }}</span>
    <span v-if="count !== undefined" class="text-sidebar-foreground/45 text-xs tabular-nums">{{ count }}</span>
    <ChevronDown :class="['ml-auto size-3.5 shrink-0 opacity-0 transition-[transform,opacity] group-hover/caption:opacity-100 group-focus-visible/caption:opacity-100', open ? undefined : '-rotate-90 opacity-100']" aria-hidden="true" />
  </button>
</template>
