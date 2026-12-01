// HubSidebar is the secondary sidebar of a record hub: the same labelled
// groups, sub-captions, counts and icons as the primary sidebar, but only for
// the types the hub's Record reaches. It sits beside the page at 1024 px and
// up and overlays the page from 640 to 1023 px. Escape closes the overlay;
// Up and Down move between entries.
<script setup lang="ts">
import { onMounted, ref, useTemplateRef, watch } from 'vue'
import { onKeyStroke } from '@vueuse/core'
import SidebarCaption from '@/components/shell/SidebarCaption.vue'
import SidebarEdge from '@/components/shell/SidebarEdge.vue'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import type { HubItem, HubSection } from '@/components/hub/hubModel'
import { resolveRecords } from '@/lookup'
import { recordTypeIconFor, recordTypeTintVar } from '@/pages/registry'
import { ArrowLeft, LayoutGrid, ListFilter } from '@/icons'

const props = defineProps<{
  sections: HubSection[]
  // The hub's Record, named in the header.
  recordTypeKey: string
  recordId: string
  // The related type shown, or '' for the overview.
  active: string
  expanded: boolean
  overlay: boolean
  backLabel: string
}>()
const emit = defineEmits<{ pick: [typeName: string]; savedList: [list: NonNullable<HubItem['list']>]; toggle: []; back: [] }>()

const name = ref('')
watch(() => [props.recordTypeKey, props.recordId] as const, async ([type, id]) => {
  name.value = ''
  try {
    const found = await resolveRecords(type, [id])
    if (props.recordId === id) name.value = found.get(id)?.label ?? ''
  } catch {
    // The header falls back to the back control alone.
  }
}, { immediate: true })

const closed = ref<Set<string>>(new Set())
function setOpen(key: string, open: boolean) {
  const next = new Set(closed.value)
  if (open) next.delete(key)
  else next.add(key)
  closed.value = next
}

const root = useTemplateRef<HTMLElement>('root')
function entries(): HTMLElement[] {
  return [...(root.value?.querySelectorAll<HTMLElement>('[data-hub-entry]') ?? [])]
}
function moveFocus(step: 1 | -1) {
  const list = entries()
  if (list.length === 0) return
  const at = list.indexOf(document.activeElement as HTMLElement)
  list[(at + step + list.length) % list.length]?.focus()
}
function onArrow(event: KeyboardEvent, step: 1 | -1) {
  if (!root.value?.contains(document.activeElement)) return
  event.preventDefault()
  moveFocus(step)
}
onKeyStroke('ArrowDown', (event) => onArrow(event, 1))
onKeyStroke('ArrowUp', (event) => onArrow(event, -1))
onKeyStroke('Escape', () => { if (props.overlay && props.expanded) emit('toggle') })
onMounted(() => {
  if (props.overlay) entries()[0]?.focus()
})

function pick(typeName: string) {
  emit('pick', typeName)
  if (props.overlay) emit('toggle')
}
function pickItem(item: HubItem) {
  if (item.list) {
    emit('savedList', item.list)
    if (props.overlay) emit('toggle')
  } else {
    pick(item.typeName)
  }
}
</script>

<template>
  <div v-if="overlay && expanded" class="fixed inset-0 z-20 bg-black/30" aria-hidden="true" @click="emit('toggle')" />
  <aside
    ref="root"
    data-hub-sidebar
    aria-label="Sections of this record"
    :class="[
      'bg-sidebar text-sidebar-foreground relative flex shrink-0 flex-col border-r transition-[width] duration-(--duration-base) ease-(--ease-out) motion-reduce:transition-none',
      overlay ? 'fixed inset-y-0 left-12 z-30 shadow-popover' : 'min-h-0',
      expanded ? 'w-60' : overlay ? 'hidden' : 'w-3',
    ]"
  >
    <template v-if="expanded">
      <div class="flex flex-col gap-1 px-3 pt-3 pb-2">
        <button
          type="button"
          data-hub-entry
          class="text-muted-foreground hover:text-foreground focus-visible:outline-ring flex h-7 items-center gap-1.5 rounded-control px-1 text-xs outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid"
          @click="emit('back')"
        >
          <ArrowLeft class="size-3.5" aria-hidden="true" />
          <span class="truncate">{{ backLabel }}</span>
        </button>
        <p class="truncate px-1 text-sm font-semibold" :title="name">{{ name || ' ' }}</p>
      </div>
      <nav class="min-h-0 flex-1 overflow-y-auto px-2 pb-3" aria-label="Sections">
        <ul class="flex flex-col gap-0.5 pb-2">
          <li>
            <button
              type="button"
              data-hub-entry
              :aria-current="active === '' ? 'page' : undefined"
              :class="['hover:bg-sidebar-accent focus-visible:outline-ring flex h-9 w-full items-center gap-2 rounded-card px-3 text-left text-sm outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid', active === '' ? 'bg-sidebar-accent font-medium' : undefined]"
              :style="{ '--icon-tint': 'var(--tint-blue)' }"
              @click="pick('')"
            >
              <LayoutGrid class="size-4 shrink-0" style="color: var(--icon-tint)" aria-hidden="true" />
              <span class="truncate">Overview</span>
            </button>
          </li>
        </ul>
        <p v-if="sections.length === 0" class="text-muted-foreground px-3 py-1 text-xs">Nothing else belongs to this record yet.</p>
        <Collapsible v-for="section in sections" :key="section.key" :open="!closed.has(section.key)" class="pb-1" @update:open="(open: boolean) => setOpen(section.key, open)">
          <CollapsibleTrigger as-child>
            <SidebarCaption :label="section.label" :count="section.items.length" :open="!closed.has(section.key)" />
          </CollapsibleTrigger>
          <CollapsibleContent class="mt-2">
            <ul class="flex flex-col gap-0.5">
              <li v-for="(item, index) in section.items" :key="item.key">
                <p v-if="section.captions && (index === 0 || section.items[index - 1]?.sub !== item.sub)" class="text-sidebar-foreground/50 px-3 pt-2 pb-1 text-[11px] font-medium">{{ item.sub }}</p>
                <button
                  type="button"
                  data-hub-entry
                  :aria-current="!item.list && active === item.typeName ? 'page' : undefined"
                  :class="['hover:bg-sidebar-accent focus-visible:outline-ring flex h-9 w-full items-center gap-2 rounded-card px-3 text-left text-sm outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid', !item.list && active === item.typeName ? 'bg-sidebar-accent font-medium' : undefined]"
                  @click="pickItem(item)"
                >
                  <ListFilter v-if="item.list" class="size-4 shrink-0" style="color: var(--tint-rose)" aria-hidden="true" />
                  <component :is="recordTypeIconFor(item.type)" v-else class="size-4 shrink-0" :style="{ color: recordTypeTintVar(item.type) }" aria-hidden="true" />
                  <span class="min-w-0 flex-1 truncate">{{ item.label }}</span>
                  <span v-if="item.count" class="text-sidebar-foreground/50 text-xs tabular-nums">{{ item.count }}</span>
                </button>
              </li>
            </ul>
          </CollapsibleContent>
        </Collapsible>
      </nav>
    </template>
    <SidebarEdge v-if="!overlay" :expanded="expanded" @toggle="emit('toggle')" />
  </aside>
</template>
