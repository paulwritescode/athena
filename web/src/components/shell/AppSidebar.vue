// AppSidebar is desk navigation at 640 px and up: full sidebar at >=1024,
// icon rail from 640 to 1023 (the Sidebar collapses itself from the open
// state App.vue drives). Build lists registry pages in §15 groups; View
// lists Home, the saved Record Types grouped by Pack, then the stubs.
// Headed groups collapse; the open state is remembered per user.
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch, type Component } from 'vue'
import { onKeyStroke } from '@vueuse/core'
import { FocusScope } from 'reka-ui'
import WorkspaceMark from '@/components/WorkspaceMark.vue'
import { identity } from '@/identity'
import { House, ListFilter, Search } from '@/icons'
import ModeSwitch from '@/components/shell/ModeSwitch.vue'
import { useViewScope } from '@/composables/useViewScope'
import SidebarCaption from '@/components/shell/SidebarCaption.vue'
import SidebarEdge from '@/components/shell/SidebarEdge.vue'
import { groupTypesByLabel, needsSubCaptions, orderBySub, subGroupOf } from '@/components/record-types/groupLabels'
import { loadRecentTypes, pushRecentType, saveRecentTypes } from '@/components/shell/recentRecordTypes'
import PreviewAsGroup from '@/components/shell/PreviewAsGroup.vue'
import type { PreviewState } from '@/composables/usePreview'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { Sidebar, SidebarContent, SidebarGroup, SidebarHeader, SidebarGroupContent, SidebarMenu, SidebarMenuBadge, SidebarMenuButton, SidebarMenuItem } from '@/components/ui/sidebar'
import { isEntryVisible, loadCollapsedGroups, pageEntry, visibleBuildEntries, recordTypeIconFor, recordTypeTintVar, saveCollapsedGroups, visibleBuildGroups, visibleViewStubs, type PageEntry } from '@/pages/registry'
import type { SavedList } from '@/gen/athena/v1/lists_pb'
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
  // Every saved list the person can read, across Record Types.
  savedLists: SavedList[]
}>()
const emit = defineEmits<{ home: []; navigate: [page: Page]; setMode: ['build' | 'view']; recordType: [name: string]; toggle: []; openPalette: []; savedList: [list: SavedList]; previewSelect: [name: string]; previewExit: []; previewRetry: [] }>()

// Access, Settings and Setup live in the user menu, not here.
const userMenuPages = new Set<Page>(['access', 'settings', 'setup'])
const buildGroups = computed(() => visibleBuildGroups(props.canBuild, props.permissions)
  .map((group) => ({ ...group, entries: group.entries.filter((entry) => !userMenuPages.has(entry.key)) }))
  .filter((group) => group.entries.length > 0))
// Build groups carry a quiet tint of their own: define blue, operate teal, administer violet.
function groupTint(key: string): string {
  return key === 'operate' ? 'var(--tint-teal)' : key === 'administer' ? 'var(--tint-violet)' : 'var(--tint-blue)'
}
const ungroupedBuild = computed(() => buildGroups.value.find((group) => group.key === null)?.entries ?? [])
const headedBuildGroups = computed(() =>
  buildGroups.value.filter((group): group is { key: string; label: string; entries: typeof group.entries } => group.key !== null),
)
// View stubs in §15 order: Work queue, Reports when visible, Count.
// People without the build permission never see Build or its words. The pages
// their other permissions open (Ledger, Access, Files, Rules) are listed
// under "Manage" in the same sidebar, in everyday places.
const manageEntries = computed(() => props.canBuild ? [] : visibleBuildEntries(false, props.permissions).filter((entry) => entry.key !== 'reports' && entry.key !== 'overview' && !userMenuPages.has(entry.key)))
const viewStubEntries = computed(() => {
  const stubs = [...visibleViewStubs()]
  const reports = pageEntry('reports')
  if (reports && isEntryVisible(reports, props.canBuild, props.permissions)) stubs.splice(1, 0, reports)
  return stubs
})

const viewScope = useViewScope()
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
// View groups say what each thing is: Records are what people work with,
// Saved lists are questions already asked of a Record Type, Related records
// are the lines that belong to another record, Settings hold one record each.
type SidebarItem = { sub: string; key: string; label: string; hint: string; count: string | null; shared: boolean; icon: Component; tint: string; typeName: string; active: boolean; list: SavedList | null }
type SidebarSection = { key: string; label: string; items: SidebarItem[]; captions: boolean }
function typeItem(type: RecordType, partOfHint = ''): SidebarItem {
  // With a Record chosen in the header chip, a type that no Link reaches is not
  // narrowed by it: its count stays the whole count and is shown muted.
  const shared = viewScope.selectedId.value !== '' && type.scope_reach === 'shared'
  return { sub: subGroupOf(type), key: `type:${type.name}`, label: type.label, hint: partOfHint, count: countOf(type), shared, icon: recordTypeIconFor(type), tint: recordTypeTintVar(type), typeName: type.name, active: type.name === props.activeRecordType, list: null }
}
// The sidebar's groups are the labels people gave their Record Types, and
// nothing else: each label holds its Record Types (child lines under their
// owner's label) and the saved lists of those types. Whatever has no label
// sits under "Records", or "Other" once labels exist.
const viewSections = computed<SidebarSection[]>(() => {
  const types = props.viewRecordTypes
  const byName = new Map(types.map((type) => [type.name, type]))
  const { groups, rest } = groupTypesByLabel(types)
  const partOf = (type: RecordType) => { const parent = byName.get(type.parent_record_type ?? '')?.label; return type.kind === 'child' && parent ? `Part of ${parent}` : '' }
  const listItems = (members: RecordType[]): SidebarItem[] => {
    const names = new Set(members.map((type) => type.name))
    return props.savedLists
      .filter((list) => names.has(list.recordTypeKey))
      .map((list): SidebarItem => ({ sub: 'Reports', key: `list:${list.id}`, label: list.name, hint: byName.get(list.recordTypeKey)?.label ?? '', count: null, shared: false, icon: ListFilter, tint: 'var(--tint-rose)', typeName: list.recordTypeKey, active: false, list }))
  }
  const section = (key: string, label: string, members: RecordType[]): SidebarSection => ({
    key,
    label,
    items: orderBySub([...members.map((type) => typeItem(type, partOf(type))), ...listItems(members)]),
    captions: needsSubCaptions([...members.map(subGroupOf), ...listItems(members).map(() => 'Reports')]),
  })
  const sections = groups.map((group) => section(`label:${group.label.toLowerCase()}`, group.label, group.types))
  if (rest.length > 0) sections.push(section('records', groups.length > 0 ? 'Other' : 'Records', rest))
  return sections
})
function pickItem(item: SidebarItem) {
  if (item.list) {
    if (props.overlay) emit('toggle')
    emit('savedList', item.list)
  } else {
    goRecordType(item.typeName)
  }
}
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
    <Sidebar ref="sidebarRef" variant="inset" collapsible="icon" :class="overlay ? 'z-30' : undefined">
      <SidebarHeader class="gap-3 px-3 pt-3 pb-1 group-data-[collapsible=icon]:px-2">
        <button class="hover:bg-sidebar-accent focus-visible:outline-ring flex w-full items-center gap-2.5 rounded-card p-1.5 text-left outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:p-1" aria-label="Athena home" @click="goHome()">
          <span class="flex size-8 shrink-0 items-center justify-center"><WorkspaceMark :height="24" /></span>
          <span class="min-w-0 group-data-[collapsible=icon]:hidden">
            <span class="block truncate text-sm leading-tight font-semibold">{{ identity.displayName || workspaceName || 'Athena' }}</span>
            <span class="text-muted-foreground block truncate text-xs leading-tight">{{ identity.displayName && workspaceName && identity.displayName !== workspaceName ? workspaceName : mode === 'build' && canBuild ? 'Build mode' : 'Workspace' }}</span>
          </span>
        </button>
        <ModeSwitch v-if="canBuild" :model-value="mode" @update:model-value="(next) => emit('setMode', next)" />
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
        <SidebarGroup v-if="!canBuild" class="pb-0">
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton tooltip="Back to your records" @click="goHome()">
                  <House aria-hidden="true" />
                  <span>Back to records</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup v-if="ungroupedBuild.length > 0">
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem v-for="entry in ungroupedBuild" :key="entry.key">
                <SidebarMenuButton :is-active="activePage === entry.key" :tooltip="entry.title" :style="{ '--icon-tint': 'var(--tint-blue)' }" @click="go(entry.key)">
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
                    <SidebarMenuButton :is-active="activePage === entry.key" :tooltip="entry.title" :style="{ '--icon-tint': groupTint(group.key) }" @click="go(entry.key)">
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
          v-if="canBuild"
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
                <SidebarMenuButton :is-active="activePage === 'home'" tooltip="Home" :style="{ '--icon-tint': 'var(--tint-blue)' }" @click="goHome()">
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
                <SidebarMenuButton :is-active="recordType.name === activeRecordType" :tooltip="recordType.label" :style="{ '--icon-tint': recordTypeTintVar(recordType) }" @click="goRecordType(recordType.name)">
                  <component :is="recordTypeIconFor(recordType)" aria-hidden="true" />
                  <span>{{ recordType.label }}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup v-if="viewSections.length === 0">
          <SidebarGroupContent>
            <p class="text-muted-foreground px-2 py-1 text-xs">Nothing shared with you yet.</p>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup v-for="section in viewSections" :key="section.key">
          <Collapsible :open="groupOpen(section.key)" @update:open="(open: boolean) => setGroupOpen(section.key, open)">
            <CollapsibleTrigger as-child>
              <SidebarCaption :label="section.label" :count="section.items.length" :open="groupOpen(section.key)" />
            </CollapsibleTrigger>
            <!-- The caption sits --space-2 above its first item. -->
            <CollapsibleContent class="mt-2">
              <SidebarGroupContent>
                <SidebarMenu>
                  <SidebarMenuItem v-for="(item, index) in section.items" :key="item.key">
                    <p v-if="section.captions && (index === 0 || section.items[index - 1]?.sub !== item.sub)" class="text-sidebar-foreground/50 px-3 pt-2 pb-1 text-[11px] font-medium group-data-[collapsible=icon]:hidden">{{ item.sub }}</p>
                    <SidebarMenuButton :is-active="item.active" :tooltip="item.hint ? `${item.label} · ${item.hint}` : item.label" :class="item.hint ? 'h-auto py-1.5' : undefined" :style="{ '--icon-tint': item.tint }" @click="pickItem(item)">
                      <component :is="item.icon" aria-hidden="true" />
                      <span class="flex min-w-0 flex-col">
                        <span class="truncate">{{ item.label }}</span>
                        <span v-if="item.hint" class="text-sidebar-foreground/55 truncate text-xs leading-tight font-normal">{{ item.hint }}</span>
                      </span>
                      <SidebarMenuBadge v-if="item.count" :class="item.shared ? 'text-sidebar-foreground/35 font-normal' : 'text-sidebar-foreground/50 font-normal'" :aria-label="item.shared ? `${item.count} in all, not narrowed by your choice` : undefined">{{ item.count }}</SidebarMenuBadge>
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
                <SidebarMenuButton :is-active="activePage === entry.key" :tooltip="entry.title" :style="{ '--icon-tint': 'var(--tint-rose)' }" @click="go(entry.key)">
                  <component :is="entry.icon" aria-hidden="true" />
                  <span>{{ entry.title }}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup v-if="manageEntries.length > 0" class="pt-0">
          <p class="text-sidebar-foreground/60 flex h-7 items-center px-3 text-xs font-medium group-data-[collapsible=icon]:hidden">Manage</p>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem v-for="entry in manageEntries" :key="entry.key">
                <SidebarMenuButton :is-active="activePage === entry.key" :tooltip="entry.title" :style="{ '--icon-tint': 'var(--tint-violet)' }" @click="go(entry.key)">
                  <component :is="entry.icon" aria-hidden="true" />
                  <span>{{ entry.title }}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </template>
    </SidebarContent>
    <SidebarEdge :expanded="expanded" @toggle="emit('toggle')" />
    </Sidebar>
  </FocusScope>
</template>
