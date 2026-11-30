// BottomNav is floating phone navigation below 640 px (§13.1): inset from the
// sides and bottom. View shows Home, then the sidebar's groups (each label, then
// the unlabelled Records), then the Work queue and Count; a group opens a drawer
// with the lists under it, or goes straight there when it holds one. Build shows
// registry pages. When there are more destinations than fit, the bar swipes
// sideways, with the next one peeking in. It hides while the keyboard is open.
<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, type Component } from 'vue'
import { Folder, House, Layers } from '@/icons'
import { useViewScope } from '@/composables/useViewScope'
import BottomDrawer from '@/components/BottomDrawer.vue'
import { groupTypesByLabel } from '@/components/record-types/groupLabels'
import { recordTypeIconFor, recordTypeTintVar, visibleViewStubs, type PageEntry } from '@/pages/registry'
import type { Page, RecordType } from '@/types'
type NavItem = { key: string; label: string; icon: Component; tint?: string; active: boolean; go: () => void }
const props = defineProps<{
  mode: 'build' | 'view'
  buildEntries: PageEntry[]
  viewRecordTypes: RecordType[]
  activePage: Page
  // The selected Record Type while View shows Records, else null.
  activeRecordType: string | null
  // While a record hub is open: the types it reaches, shown as their own groups
  // (the primary list already leaves them out) and opened inside the hub.
  hubTypes?: RecordType[]
  hubActiveType?: string
}>()
const emit = defineEmits<{ navigate: [page: Page]; recordType: [name: string]; hubType: [name: string] }>()
const viewScope = useViewScope()
const scopeOpen = ref(false)
const keyboardOpen = ref(false)
// The group whose drawer is open: its label and the lists under it.
const openGroup = ref<{ label: string; types: RecordType[]; hub: boolean } | null>(null)
const groupOpen = computed({ get: () => openGroup.value !== null, set: (open: boolean) => { if (!open) openGroup.value = null } })
function onViewportResize() {
  const viewport = window.visualViewport
  keyboardOpen.value = !!viewport && window.innerHeight - viewport.height > 150
}
onMounted(() => {
  window.visualViewport?.addEventListener('resize', onViewportResize)
  onViewportResize()
})
onUnmounted(() => {
  window.visualViewport?.removeEventListener('resize', onViewportResize)
})
function openType(hub: boolean, name: string) {
  if (hub) emit('hubType', name)
  else emit('recordType', name)
}
function groupItem(label: string, types: RecordType[], hub = false): NavItem {
  const only = types.length === 1 ? types[0] : undefined
  return {
    key: `group:${hub ? "hub:" : ""}${label}`,
    label,
    icon: only ? recordTypeIconFor(only) : Folder,
    active: hub ? types.some((type) => type.name === props.hubActiveType) : types.some((type) => type.name === props.activeRecordType),
    go: () => {
      if (only) openType(hub, only.name)
      else openGroup.value = { label, types, hub }
    },
  }
}
const items = computed<NavItem[]>(() => {
  if (props.mode === 'build') {
    return props.buildEntries.map((entry) => ({
      key: entry.key,
      label: entry.shortTitle,
      icon: entry.icon,
      active: props.activePage === entry.key,
      go: () => emit('navigate', entry.key),
    }))
  }
  const { groups, rest } = groupTypesByLabel(props.viewRecordTypes)
  const list: NavItem[] = [{ key: 'home', label: 'Home', icon: House, active: props.activePage === 'home', go: () => emit('navigate', 'home') }]
  // The view scope sits right after Home; its label shows the current pick.
  if (viewScope.scopeTypeKey.value) {
    list.push({ key: 'scope', label: viewScope.selected.value?.label ?? 'All', icon: Layers, active: false, go: () => { scopeOpen.value = true } })
  }
  // The hub's groups come first: they are what this record is about.
  const hub = groupTypesByLabel(props.hubTypes ?? [])
  for (const group of hub.groups) list.push(groupItem(group.label, group.types, true))
  if (hub.rest.length > 0) list.push(groupItem(hub.groups.length > 0 ? 'Other' : 'Records', hub.rest, true))
  for (const group of groups) list.push(groupItem(group.label, group.types))
  if (rest.length > 0) list.push(groupItem(groups.length > 0 ? 'Other' : 'Records', rest))
  for (const entry of visibleViewStubs()) {
    list.push({ key: entry.key, label: entry.shortTitle, icon: entry.icon, active: props.activePage === entry.key, go: () => emit('navigate', entry.key) })
  }
  return list
})
// Up to four destinations share the bar; more swipe, each a little under a
// quarter wide so the next one shows at the edge.
const swipes = computed(() => items.value.length > 4)
function pickScope(id: string) {
  scopeOpen.value = false
  viewScope.select(id)
}
function pick(type: RecordType) {
  const hub = openGroup.value?.hub ?? false
  openGroup.value = null
  openType(hub, type.name)
}
</script>
<template>
  <nav
    data-bottom-nav
    aria-label="Primary"
    :inert="keyboardOpen || undefined"
    :class="[
      'fixed inset-x-3 z-30 transition-[transform,opacity] duration-200 min-[640px]:hidden',
      keyboardOpen ? 'pointer-events-none translate-y-[130%] opacity-0' : undefined,
    ]"
    :style="{ bottom: 'calc(var(--space-3) + env(safe-area-inset-bottom, 0px))' }"
  >
    <div
      class="bg-card flex h-16 items-stretch gap-1 rounded-[calc(var(--radius)*2)] border px-2 py-1.5 shadow-xl"
      :class="swipes ? 'snap-x snap-mandatory overflow-x-auto overscroll-x-contain [scrollbar-width:none] [&::-webkit-scrollbar]:hidden' : undefined"
      data-bottom-nav-track
    >
      <button
        v-for="item in items"
        :key="item.key"
        class="flex min-w-0 flex-col items-center justify-center gap-0.5 rounded-xl px-1 text-caption leading-tight"
        :class="[swipes ? 'w-[calc((100%-1rem)/4.4)] shrink-0 snap-start' : 'flex-1', item.active ? 'text-primary font-medium' : 'text-muted-foreground']"
        :aria-current="item.active ? 'page' : undefined"
        @click="item.go()"
      >
        <component :is="item.icon" class="size-6" aria-hidden="true" />
        <span class="w-full truncate text-center leading-tight">{{ item.label }}</span>
      </button>
    </div>
  </nav>
  <BottomDrawer v-model:open="scopeOpen" title="View">
    <div class="drawer-menu" role="menu" aria-label="View scope">
      <button type="button" role="menuitemradio" :aria-checked="viewScope.selectedId.value === ''" @click="pickScope('')">
        <span>All</span>
      </button>
      <button v-for="choice in viewScope.choices.value" :key="choice.id" type="button" role="menuitemradio" :aria-checked="choice.id === viewScope.selectedId.value" @click="pickScope(choice.id)">
        <span>{{ choice.label }}</span>
      </button>
    </div>
  </BottomDrawer>
  <BottomDrawer v-model:open="groupOpen" :title="openGroup?.label ?? ''">
    <div class="drawer-menu" role="menu" :aria-label="openGroup?.label">
      <button
        v-for="type in openGroup?.types ?? []"
        :key="type.name"
        type="button"
        role="menuitem"
        :aria-current="type.name === activeRecordType ? 'page' : undefined"
        @click="pick(type)"
      >
        <component :is="recordTypeIconFor(type)" class="size-4" :style="{ color: recordTypeTintVar(type) }" aria-hidden="true" />
        <span>{{ type.label }}</span>
        <span v-if="!type.count_hidden && type.record_count" class="text-muted-foreground ml-auto text-xs tabular-nums">{{ type.record_count }}</span>
      </button>
    </div>
  </BottomDrawer>
</template>
