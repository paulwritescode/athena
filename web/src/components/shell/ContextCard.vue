<script setup lang="ts">
// One section of the context column: a hairline card on the canvas with a 32 px
// title row (title, a tiny chevron when it collapses, actions at the far right)
// and a body with 12 px side padding. See docs/design/athena-context-column.md.
import { ChevronDown } from '@/icons'

withDefaults(defineProps<{ title: string; collapsible?: boolean }>(), { collapsible: true })
const open = defineModel<boolean>('open', { default: true })
</script>
<template>
  <section class="bg-card rounded-lg border shadow-(--context-card-shadow)">
    <header class="flex h-8 items-center gap-1 pr-1.5 pl-3">
      <button
        v-if="collapsible"
        class="text-foreground/80 hover:text-foreground focus-visible:ring-ring -ml-1 flex h-6 items-center gap-1 rounded-md px-1 text-xs font-medium outline-none transition-colors focus-visible:ring-2"
        :aria-expanded="open"
        @click="open = !open"
      >
        {{ title }}
        <ChevronDown class="text-muted-foreground size-3 transition-transform duration-(--duration-base) ease-(--ease-out)" :class="open ? undefined : '-rotate-90'" aria-hidden="true" />
      </button>
      <h4 v-else class="text-foreground/80 text-xs font-medium">{{ title }}</h4>
      <div class="ml-auto flex items-center gap-1"><slot name="action" /></div>
    </header>
    <div class="grid transition-[grid-template-rows] duration-(--duration-base) ease-(--ease-out)" :class="open ? 'grid-rows-[1fr]' : 'grid-rows-[0fr]'">
      <div class="min-h-0 overflow-hidden" :inert="!open">
        <div class="px-3 pb-2.5"><slot /></div>
      </div>
    </div>
  </section>
</template>
