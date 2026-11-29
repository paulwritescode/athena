<script setup lang="ts">
// The selected row's summary in the right context column, drawn as a floating
// card: a header that names the list and steps through rows, the record's
// title and status, detail rows with a type icon, images as figures, then
// plain-sentence activity. Optional fields with no value are left out until
// they have one. "Open record" is the one primary action and stays at the
// bottom while the body scrolls.
import { computed, ref, type Component } from 'vue'
import { toast } from 'vue-sonner'
import ActionButton from '@/components/ActionButton.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import WorkspaceImage from '@/components/WorkspaceImage.vue'
import { Copy, ChevronDown, ChevronUp, X } from '@/icons'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

export type ContextFact = { label: string; text: string; icon: Component }
export type ContextImage = { path: string; alt: string; label: string }
export type ContextLine = { key: string; text: string; when: string; today: boolean; changes: string[] }

const props = defineProps<{
  listLabel: string
  listIcon: Component
  title: string
  status?: { key: string; label: string } | null
  // "Updated 10:45 PM by Amina": one muted line under the title.
  meta?: string
  facts: ContextFact[]
  images: ContextImage[]
  activity: ContextLine[]
  activityNote?: string
  canOpen: boolean
  position?: string
  canPrev: boolean
  canNext: boolean
}>()
defineEmits<{ open: []; close: []; prev: []; next: [] }>()

// Activity: plain sentences, today first, then earlier days. Four lines show;
// the rest sit behind one button. A line with field changes opens to show them.
const SHOWN = 4
const showAll = ref(false)
const visible = computed(() => (showAll.value ? props.activity : props.activity.slice(0, SHOWN)))
const hidden = computed(() => Math.max(0, props.activity.length - SHOWN))
const groups = computed(() => [
  { label: 'Today', lines: visible.value.filter((line) => line.today) },
  { label: 'Earlier', lines: visible.value.filter((line) => !line.today) },
].filter((group) => group.lines.length > 0))

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success('Copied')
  } catch {
    toast.error('Could not copy. Select the text and copy it by hand.')
  }
}
const iconButton = 'text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-ring flex size-7 items-center justify-center rounded-lg outline-none transition-colors focus-visible:ring-2 disabled:pointer-events-none disabled:opacity-40'
</script>
<template>
  <div class="flex min-h-0 flex-1 flex-col" data-record-context>
    <header class="flex h-11 shrink-0 items-center gap-2 border-b px-3">
      <component :is="listIcon" class="text-muted-foreground size-4 shrink-0" aria-hidden="true" />
      <span class="min-w-0 flex-1 truncate text-sm font-medium">{{ listLabel }}</span>
      <span v-if="position" class="text-muted-foreground text-xs tabular-nums">{{ position }}</span>
      <Tooltip>
        <TooltipTrigger as-child>
          <button :class="iconButton" :disabled="!canPrev" aria-label="Previous record" @click="$emit('prev')"><ChevronUp class="size-4" aria-hidden="true" /></button>
        </TooltipTrigger>
        <TooltipContent>Previous record</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger as-child>
          <button :class="iconButton" :disabled="!canNext" aria-label="Next record" @click="$emit('next')"><ChevronDown class="size-4" aria-hidden="true" /></button>
        </TooltipTrigger>
        <TooltipContent>Next record</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger as-child>
          <button :class="iconButton" aria-label="Close details" @click="$emit('close')"><X class="size-4" aria-hidden="true" /></button>
        </TooltipTrigger>
        <TooltipContent>Close details</TooltipContent>
      </Tooltip>
    </header>

    <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
      <div class="flex flex-col gap-2 px-4 pt-5 pb-4">
        <h3 class="text-lg leading-snug font-semibold [overflow-wrap:anywhere]">{{ title }}</h3>
        <div v-if="status || meta" class="flex flex-wrap items-center gap-x-3 gap-y-1">
          <StatusBadge v-if="status" :status="status.key" :label="status.label" />
          <span v-if="meta" class="text-muted-foreground text-xs">{{ meta }}</span>
        </div>
      </div>

      <section class="border-t px-4 py-4" aria-label="Details">
        <h4 class="text-muted-foreground mb-2 text-xs font-medium">Details</h4>
        <dl v-if="facts.length > 0" class="-mx-2 flex flex-col">
          <div v-for="fact in facts" :key="fact.label" class="group/fact hover:bg-muted/60 flex items-start gap-3 rounded-lg px-2 py-1.5 text-sm transition-colors">
            <component :is="fact.icon" class="text-muted-foreground mt-0.5 size-4 shrink-0" aria-hidden="true" />
            <div class="grid min-w-0 flex-1 grid-cols-[minmax(0,6.5rem)_minmax(0,1fr)] gap-x-3">
              <dt class="text-muted-foreground">{{ fact.label }}</dt>
              <dd class="[overflow-wrap:anywhere]">{{ fact.text }}</dd>
            </div>
            <button
              class="text-muted-foreground hover:text-foreground focus-visible:ring-ring -mr-1 mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-md opacity-0 transition-opacity outline-none group-hover/fact:opacity-100 focus-visible:opacity-100 focus-visible:ring-2"
              :aria-label="`Copy ${fact.label}`"
              @click="copy(fact.text)"
            ><Copy class="size-3.5" aria-hidden="true" /></button>
          </div>
        </dl>
        <p v-else class="text-muted-foreground text-sm">Nothing else is filled in yet.</p>
      </section>

      <section v-if="images.length > 0" class="border-t px-4 py-4" aria-label="Images">
        <h4 class="text-muted-foreground mb-2 text-xs font-medium">{{ images.length > 1 ? `Images · ${images.length}` : 'Image' }}</h4>
        <div class="grid gap-3">
          <figure v-for="image in images" :key="image.path" class="flex flex-col gap-1.5">
            <WorkspaceImage :path="image.path" :alt="image.alt" contain class="bg-muted aspect-[4/3] w-full rounded-xl border" />
            <figcaption class="text-muted-foreground text-xs">{{ image.alt || image.label }}</figcaption>
          </figure>
        </div>
      </section>

      <section v-if="activity.length > 0 || activityNote" class="border-t px-4 py-4" aria-label="Activity">
        <h4 class="text-muted-foreground mb-2 text-xs font-medium">Activity</h4>
        <p v-if="activityNote" class="text-muted-foreground text-sm">{{ activityNote }}</p>
        <div v-else class="flex flex-col gap-4">
          <div v-for="group in groups" :key="group.label">
            <p class="text-muted-foreground mb-1.5 text-xs">{{ group.label }}</p>
            <ol class="border-border relative flex flex-col gap-3 border-l pl-4 text-sm">
              <li v-for="line in group.lines" :key="line.key" class="relative">
                <span class="bg-border absolute top-1.5 -left-[1.3125rem] size-1.5 rounded-full" aria-hidden="true" />
                <details v-if="line.changes.length > 0">
                  <summary class="cursor-pointer list-none [&::-webkit-details-marker]:hidden">
                    <span>{{ line.text }}</span>
                    <span class="text-muted-foreground block text-xs">{{ line.when }}</span>
                  </summary>
                  <ul class="text-muted-foreground mt-1.5 flex flex-col gap-0.5 text-xs">
                    <li v-for="change in line.changes" :key="change" class="[overflow-wrap:anywhere]">{{ change }}</li>
                  </ul>
                </details>
                <template v-else>
                  <span>{{ line.text }}</span>
                  <span class="text-muted-foreground block text-xs">{{ line.when }}</span>
                </template>
              </li>
            </ol>
          </div>
          <ActionButton v-if="!showAll && hidden > 0" kind="quiet" density="row" :label="`Show ${hidden} earlier`" @press="showAll = true" />
        </div>
      </section>
    </div>

    <footer v-if="canOpen" class="shrink-0 border-t p-3">
      <ActionButton kind="primary" density="row" class="w-full" label="Open record" icon="arrow-right" @press="$emit('open')" />
    </footer>
  </div>
</template>
