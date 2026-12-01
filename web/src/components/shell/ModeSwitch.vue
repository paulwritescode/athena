// ModeSwitch flips the desk between Build and View. It sits in the sidebar
// header under the workspace name: two small segments on the same rounded-card
// family as the Search row and nav rows. In the icon rail it is one button
// that flips the mode, with a tooltip naming the mode it switches to.
<script setup lang="ts">
import { Eye, Hammer } from '@/icons'
import { SidebarMenuButton } from '@/components/ui/sidebar'
const mode = defineModel<'build' | 'view'>({ required: true })
const segments = [
  { value: 'build', label: 'Build', icon: Hammer },
  { value: 'view', label: 'View', icon: Eye },
] as const
</script>
<template>
  <div role="radiogroup" aria-label="Desk mode" class="bg-sidebar-accent/60 grid h-8 grid-cols-2 gap-0.5 rounded-card p-0.5 group-data-[collapsible=icon]:hidden">
    <button
      v-for="segment in segments"
      :key="segment.value"
      type="button"
      role="radio"
      :aria-checked="mode === segment.value"
      :aria-label="`${segment.label} mode`"
      class="text-muted-foreground hover:text-foreground focus-visible:outline-ring aria-checked:bg-background aria-checked:text-foreground flex items-center justify-center gap-1.5 rounded-control outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid aria-checked:font-medium"
      @click="mode = segment.value"
    >
      <component :is="segment.icon" class="size-3.5" aria-hidden="true" />
      <span class="text-xs">{{ segment.label }}</span>
    </button>
  </div>
  <SidebarMenuButton
    class="hidden group-data-[collapsible=icon]:flex"
    :tooltip="mode === 'build' ? 'Switch to View mode' : 'Switch to Build mode'"
    :aria-label="mode === 'build' ? 'Switch to View mode' : 'Switch to Build mode'"
    @click="mode = mode === 'build' ? 'view' : 'build'"
  >
    <component :is="mode === 'build' ? Hammer : Eye" aria-hidden="true" />
  </SidebarMenuButton>
</template>
