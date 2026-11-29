// AppSidebar is desk navigation at 640 px and up: full sidebar at >=1024,
// icon rail from 640 to 1023 (the Sidebar collapses itself from the open
// state App.vue drives). Build lists registry pages in §15 groups; View
// lists Home, the saved Record Types grouped by Pack, then the stubs.
// Headed groups collapse; the open state is remembered per user.
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { onKeyStroke } from '@vueuse/core'
import { FocusScope } from 'reka-ui'
import WorkspaceMark from '@/components/WorkspaceMark.vue'
import { identity } from '@/identity'
import { House, PanelLeftClose, PanelLeftOpen, Search } from '@/icons'
import SidebarCaption from '@/components/shell/SidebarCaption.vue'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { loadRecentTypes, pushRecentType, saveRecentTypes } from '@/components/shell/recentRecordTypes'
import PreviewAsGroup from '@/components/shell/PreviewAsGroup.vue'
import type { PreviewState } from '@/composables/usePreview'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { Sidebar, SidebarContent, SidebarFooter, SidebarGroup, SidebarHeader, SidebarGroupContent, SidebarMenu, SidebarMenuBadge, SidebarMenuButton, SidebarMenuItem } from '@/components/ui/sidebar'
import { isEntryVisible, loadCollapsedGroups, pageEntry, recordTypeGroups, recordTypeIconFor, saveCollapsedGroups, visibleBuildGroups, visibleViewStubs, type PageEntry } from '@/pages/registry'
import type { Page, RecordType } from '@/types'

const props = defineProps<{
  expanded: boolean
  // Tablet with the rail expanded: the sidebar overlays content instead of
  // pushing it, with a dim layer, a focus trap and Esc/outside/nav dismissal.
  overlay: boolean
  mode: 'build' | 'view'
  activePage: Page
  canBuild: boolean
  permissions: string[]
  recordTypes: RecordType[]
  viewRecordTypes: RecordType[]
  // The selected Record Type while View shows Records, else null.
  activeRecordType: string | null
  workspaceName: string
  username: string
  preview: PreviewState
  previewAllowed: boolean
  previewDeniedReason: string
}>()
const emit = defineEmits<{ home: []; navigate: [page: Page]; recordType: [name: string]; toggle: []; openPalette: []; previewSelect: [name: string]; previewExit: []; previewRetry: [] }>()

const buildGroups = computed(() => visibleBuildGroups(props.canBuild, props.permissions))
const ungroupedBuild = computed(() => buildGroups.value.find((group) => group.key === null)?.entries ?? [])
const headedBuildGroups = computed(() =>
  buildGroups.value.filter((group): group is { key: string; label: string; entries: typeof group.entries } => group.key !== null),
)
const rtGroups = computed(() => recordTypeGroups(props.viewRecordTypes))
// View stubs in §15 order: Work queue, Reports when visible, Count.
const viewStubEntries = computed(() => {
  const stubs = [...visibleViewStubs()]
  const reports = pageEntry('reports')
  if (reports && isEntryVisible(reports, props.canBuild, props.permissions)) stubs.splice(1, 0, reports)
  return stubs
})

const collapsed = ref(loadCollapsedGroups(props.username))
watch(() => props.username, (name) => {
  collapsed.value = loadCollapsedGroups(name)
})

// The rail shows every icon; collapse only applies expanded.
function groupOpen(key: string): boolean {
  return !props.expanded || !collapsed.value.has(key)
}

function setGroupOpen(key: string, open: boolean) {
  const next = new Set(collapsed.value)
  if (open) next.delete(key)
  else next.add(key)
  collapsed.value = next
  saveCollapsedGroups(props.username, next)
}

// Recent: the Record Types opened last, per user. A route-driven open (a link,
// a notification, the palette) counts the same as a click here.
const recent = ref(loadRecentTypes(props.username))
watch(() => props.username, (name) => { recent.value = loadRecentTypes(name) })
watch(() => props.activeRecordType, (name) => {
  if (!name) return
  recent.value = pushRecentType(recent.value, name)
  saveRecentTypes(props.username, recent.value)
}, { immediate: true })
const recentTypes = computed(() => recent.value
  .map((name) => props.viewRecordTypes.find((type) => type.name === name))
  .filter((type): type is RecordType => type !== undefined)
  .slice(0, 3))
function countOf(type: RecordType): string | null {
  if (type.count_hidden || !type.record_count) return null
  return type.record_count > 999 ? '999+' : String(type.record_count)
}
const initial = computed(() => props.username.trim().charAt(0).toUpperCase() || '?')
const sidebarRef = useTemplateRef('sidebarRef')
watch(() => props.overlay, (open) => {
  if (!open) return
  void nextTick(() => {
    const root = sidebarRef.value?.$el as HTMLElement | undefined
    root?.querySelector('button')?.focus()
  })
})

onKeyStroke('Escape', () => {
  if (props.overlay) emit('toggle')
})

// The scope autofocuses its first control on mount; the rail must never
// steal focus on load. Opening the overlay focuses explicitly instead.
function guardAutofocus(event: Event) {
  if (!props.overlay) event.preventDefault()
}

function goHome() {
  if (props.overlay) emit('toggle')
  emit('home')
}

function go(page: Page) {
  if (props.overlay) emit('toggle')
  emit('navigate', page)
}

function goRecordType(name: string) {
  if (props.overlay) emit('toggle')
  emit('recordType', name)
}

function badge(entry: PageEntry): string | null {
  return entry.key === 'record-types' ? String(props.recordTypes.length) : null
}
</script>

<template>
  <div v-if="overlay" class="fixed inset-0 z-20 bg-black/30" aria-hidden="true" @click="emit('toggle')" />
  <FocusScope :trapped="overlay" :loop="overlay" as-child @mount-auto-focus="guardAutofocus">
    <Sidebar ref="sidebarRef" collapsible="icon" :class="overlay ? 'z-30' : undefined">
      <SidebarHeader class="gap-3 px-3 pt-3 pb-1 group-data-[collapsible=icon]:px-2">
        <button class="hover:bg-sidebar-accent focus-visible:ring-ring flex w-full items-center gap-2.5 rounded-xl p-1.5 text-left outline-none transition-colors focus-visible:ring-2 group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:p-1" aria-label="Athena home" @click="goHome()">
          <span class="bg-background flex size-8 shrink-0 items-center justify-center rounded-lg border"><WorkspaceMark :height="20" /></span>
          <span class="min-w-0 group-data-[collapsible=icon]:hidden">
            <span class="block truncate text-sm leading-tight font-semibold">{{ identity.displayName || workspaceName || 'Athena' }}</span>
            <span class="text-muted-foreground block truncate text-xs leading-tight">{{ identity.displayName && workspaceName && identity.displayName !== workspaceName ? workspaceName : mode === 'build' ? 'Build mode' : 'Workspace' }}</span>
          </span>
        </button>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton variant="outline" tooltip="Search" class="text-muted-foreground" @click="emit('openPalette')">
              <Search aria-hidden="true" />
              <span>Search</span>
              <kbd class="bg-muted text-muted-foreground ml-auto rounded border px-1 text-caption font-medium group-data-[collapsible=icon]:hidden">⌘K</kbd>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
    <SidebarContent>
      <template v-if="mode === 'build'">
        <SidebarGroup v-if="ungroupedBuild.length > 0">
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem v-for="entry in ungroupedBuild" :key="entry.key">
                <SidebarMenuButton :is-active="activePage === entry.key" :tooltip="entry.title" @click="go(entry.key)">
                  <component :is="entry.icon" aria-hidden="true" />
                  <span>{{ entry.title }}</span>
                  <SidebarMenuBadge v-if="badge(entry)">{{ badge(entry) }}</SidebarMenuBadge>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup v-for="group in headedBuildGroups" :key="group.key">
          <Collapsible :open="groupOpen(group.key)" @update:open="(open: boolean) => setGroupOpen(group.key, open)">
            <CollapsibleTrigger as-child>
              <SidebarCaption :label="group.label" :count="group.entries.length" :open="groupOpen(group.key)" />
            </CollapsibleTrigger>
            <!-- The caption sits --space-2 above its first item. -->
            <CollapsibleContent class="mt-2">
              <SidebarGroupContent>
                <SidebarMenu>
                  <SidebarMenuItem v-for="entry in group.entries" :key="entry.key">
                    <SidebarMenuButton :is-active="activePage === entry.key" :tooltip="entry.title" @click="go(entry.key)">
                      <component :is="entry.icon" aria-hidden="true" />
                      <span>{{ entry.title }}</span>
                      <SidebarMenuBadge v-if="badge(entry)">{{ badge(entry) }}</SidebarMenuBadge>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                </SidebarMenu>
              </SidebarGroupContent>
            </CollapsibleContent>
          </Collapsible>
        </SidebarGroup>
        <PreviewAsGroup
          :roles="preview.roles.value"
          :state="preview.rolesState.value"
          :allowed="previewAllowed"
          :denied-reason="previewDeniedReason"
          :active-name="preview.previewName.value"
          @select="emit('previewSelect', $event)"
          @exit="emit('previewExit')"
          @retry="emit('previewRetry')"
        />
      </template>
      <template v-else>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton tooltip="Home" @click="goHome()">
                  <House aria-hidden="true" />
                  <span>Home</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup v-if="recentTypes.length > 0" class="pt-0">
          <p class="text-sidebar-foreground/60 flex h-7 items-center px-3 text-xs font-medium group-data-[collapsible=icon]:hidden">Recent</p>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem v-for="recordType in recentTypes" :key="`recent:${recordType.name}`">
                <SidebarMenuButton :is-active="recordType.name === activeRecordType" :tooltip="recordType.label" @click="goRecordType(recordType.name)">
                  <component :is="recordTypeIconFor(recordType.kind)" aria-hidden="true" />
                  <span>{{ recordType.label }}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup v-if="rtGroups.length === 0">
          <SidebarGroupContent>
            <p class="text-muted-foreground px-2 py-1 text-xs">No saved Record Types.</p>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup v-for="group in rtGroups" :key="group.key">
          <Collapsible :open="groupOpen(group.key)" @update:open="(open: boolean) => setGroupOpen(group.key, open)">
            <CollapsibleTrigger as-child>
              <SidebarCaption :label="group.label" :count="group.types.length" :open="groupOpen(group.key)" />
            </CollapsibleTrigger>
            <!-- The caption sits --space-2 above its first item. -->
            <CollapsibleContent class="mt-2">
              <SidebarGroupContent>
                <SidebarMenu>
                  <SidebarMenuItem v-for="recordType in group.types" :key="recordType.name">
                    <SidebarMenuButton :is-active="recordType.name === activeRecordType" :tooltip="recordType.label" @click="goRecordType(recordType.name)">
                      <component :is="recordTypeIconFor(recordType.kind)" aria-hidden="true" />
                      <span>{{ recordType.label }}</span>
                      <SidebarMenuBadge v-if="countOf(recordType)" class="text-sidebar-foreground/50 font-normal">{{ countOf(recordType) }}</SidebarMenuBadge>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                </SidebarMenu>
              </SidebarGroupContent>
            </CollapsibleContent>
          </Collapsible>
        </SidebarGroup>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem v-for="entry in viewStubEntries" :key="entry.key">
                <SidebarMenuButton :is-active="activePage === entry.key" :tooltip="entry.title" @click="go(entry.key)">
                  <component :is="entry.icon" aria-hidden="true" />
                  <span>{{ entry.title }}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </template>
    </SidebarContent>
    <SidebarFooter class="border-sidebar-border border-t px-3 py-2 group-data-[collapsible=icon]:px-2">
      <div v-if="expanded" class="flex items-center gap-2 px-1">
        <Avatar size="sm"><AvatarFallback>{{ initial }}</AvatarFallback></Avatar>
        <span class="min-w-0 flex-1">
          <span class="block truncate text-sm leading-tight font-medium">{{ username }}</span>
          <span class="text-muted-foreground block truncate text-xs leading-tight">{{ mode === 'build' ? 'Building' : 'Working' }}</span>
        </span>
        <Tooltip>
          <TooltipTrigger as-child>
            <button class="text-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-ring flex size-8 shrink-0 items-center justify-center rounded-lg outline-none transition-colors focus-visible:ring-2" aria-label="Collapse sidebar" @click="emit('toggle')">
              <PanelLeftClose class="size-4" aria-hidden="true" />
            </button>
          </TooltipTrigger>
          <TooltipContent side="top">Collapse sidebar</TooltipContent>
        </Tooltip>
      </div>
      <SidebarMenu v-else>
        <SidebarMenuItem>
          <SidebarMenuButton tooltip="Expand sidebar" aria-label="Expand sidebar" @click="emit('toggle')">
            <PanelLeftOpen aria-hidden="true" />
            <span>Expand</span>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
    </SidebarFooter>
    </Sidebar>
  </FocusScope>
</template>
