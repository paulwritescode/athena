// ScopeSwitcher picks the view scope (ADR-0036, Proposed) in the sidebar
// header: All, or one Record of the Workspace's scope type. It renders nothing
// when the Workspace has no scope type. In the icon rail it is one icon with a
// tooltip naming the current pick; the phone form is a drawer in BottomNav.
<script setup lang="ts">
import { computed } from 'vue'
import { Layers } from '@/icons'
import { useViewScope } from '@/composables/useViewScope'
import { SidebarMenu, SidebarMenuButton, SidebarMenuItem } from '@/components/ui/sidebar'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

const props = defineProps<{ typeLabel: string }>()
const scope = useViewScope()
const ALL = 'all'
const model = computed({
  get: () => scope.selectedId.value || ALL,
  set: (value: string) => scope.select(value === ALL ? '' : value),
})
const current = computed(() => scope.selected.value?.label ?? 'All')
// The icon rail has no room for a list: each press moves to the next Record,
// then back to All.
function cycle() {
  const ids = ['', ...scope.choices.value.map((choice) => choice.id)]
  const at = ids.indexOf(scope.selectedId.value)
  scope.select(ids[(at + 1) % ids.length] ?? '')
}
const caption = computed(() => `Viewing ${props.typeLabel.toLowerCase() || 'scope'}`)
</script>

<template>
  <div v-if="scope.scopeTypeKey.value" class="group-data-[collapsible=icon]:hidden">
    <Select v-model="model">
      <SelectTrigger class="bg-sidebar-accent/60 h-8 w-full rounded-xl border-0 text-xs" :aria-label="caption" data-scope-switcher>
        <Layers class="text-muted-foreground size-3.5 shrink-0" aria-hidden="true" />
        <SelectValue class="min-w-0 truncate">{{ current }}</SelectValue>
      </SelectTrigger>
      <SelectContent>
        <SelectItem :value="ALL">All {{ typeLabel.toLowerCase() || 'records' }}</SelectItem>
        <SelectItem v-for="choice in scope.choices.value" :key="choice.id" :value="choice.id">{{ choice.label }}</SelectItem>
      </SelectContent>
    </Select>
  </div>
  <SidebarMenu v-if="scope.scopeTypeKey.value" class="hidden group-data-[collapsible=icon]:flex">
    <SidebarMenuItem>
      <SidebarMenuButton :tooltip="`${caption}: ${current}`" :aria-label="`${caption}: ${current}`" @click="cycle">
        <Layers aria-hidden="true" />
      </SidebarMenuButton>
    </SidebarMenuItem>
  </SidebarMenu>
</template>
