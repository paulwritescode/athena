<script setup lang="ts">
// The location line in the top bar: where you are, always, not only when a
// record is open. Parents are muted and clickable; the last crumb is the
// foreground colour and carries its icon in the quiet tint of what it is (the accent token when it has none), so
// the line follows the Workspace preset. 13 px, 14 px icons, chevron
// separators at half strength (docs/design/athena-desk-philosophy.md, Breadcrumb).
import type { Component } from 'vue'
import { ChevronRight } from '@/icons'

export type Crumb = { label: string; icon?: Component; tint?: string; onClick?: () => void }
defineProps<{ crumbs: Crumb[] }>()
</script>
<template>
  <nav aria-label="Breadcrumb" class="min-w-0">
    <ol class="flex min-w-0 items-center gap-1 text-[13px] leading-5">
      <template v-for="(crumb, index) in crumbs" :key="`${index}:${crumb.label}`">
        <li v-if="index > 0" aria-hidden="true" class="text-muted-foreground/50 flex shrink-0 items-center"><ChevronRight class="size-3.5" /></li>
        <li class="flex min-w-0 items-center" :class="index === crumbs.length - 1 ? 'shrink' : 'shrink-0'">
          <component
            :is="index < crumbs.length - 1 && crumb.onClick ? 'button' : 'span'"
            :type="index < crumbs.length - 1 && crumb.onClick ? 'button' : undefined"
            class="flex min-w-0 items-center gap-1.5 rounded-control px-1.5 py-0.5 outline-none"
            :class="index === crumbs.length - 1
              ? 'text-foreground font-medium'
              : crumb.onClick ? 'text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-ring transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid' : 'text-muted-foreground'"
            :aria-current="index === crumbs.length - 1 ? 'page' : undefined"
            @click="index < crumbs.length - 1 ? crumb.onClick?.() : undefined"
          >
            <component :is="crumb.icon" v-if="crumb.icon" class="size-3.5 shrink-0" :class="crumb.tint ?? (index === crumbs.length - 1 ? 'text-primary/80' : '')" aria-hidden="true" />
            <span class="truncate">{{ crumb.label }}</span>
          </component>
        </li>
      </template>
    </ol>
  </nav>
</template>
