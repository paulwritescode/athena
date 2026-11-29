<script setup lang="ts">
// The selected row in the right context column, as a stack of cards (see
// docs/design/athena-context-column.md): a header card with the list, row
// stepper, title, status and the one primary action; Properties as label and
// value rows; Images; Activity as single 12 px lines with a relative time.
// Optional fields with no value are left out until they have one.
import { computed, ref, type Component } from 'vue'
import { toast } from 'vue-sonner'
import ActionButton from '@/components/ActionButton.vue'
import ContextCard from '@/components/shell/ContextCard.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import WorkspaceImage from '@/components/WorkspaceImage.vue'
import { ChevronDown, ChevronUp, CircleCheck, Copy, Pencil, Plus, Trash2, Undo2, X } from '@/icons'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

export type ContextFact = { label: string; text: string; icon: Component; long?: boolean }
export type ContextImage = { path: string; alt: string; label: string }
export type ContextLineKind = 'created' | 'changed' | 'submitted' | 'cancelled' | 'deleted' | 'other'
export type ContextLine = { key: string; kind: ContextLineKind; actor: string; text: string; when: string; whenFull: string; changes: string[] }

const props = defineProps<{
  listLabel: string
  listIcon: Component
  title: string
  status?: { key: string; label: string } | null
  // One muted line under the title: "Updated 7w ago by Amina".
  meta?: string
  metaTitle?: string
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

const lineIcons: Record<ContextLineKind, Component> = { created: Plus, changed: Pencil, submitted: CircleCheck, cancelled: Undo2, deleted: Trash2, other: Pencil }
// Five lines show; the full history is on the record ("See all").
const shown = computed(() => props.activity.slice(0, 5))
const propertiesOpen = ref(true)
const activityOpen = ref(true)

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success('Copied')
  } catch {
    toast.error('Could not copy. Select the text and copy it by hand.')
  }
}
const iconButton = 'text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-ring flex size-6 items-center justify-center rounded-md outline-none transition-colors focus-visible:ring-2 disabled:pointer-events-none disabled:opacity-40'
</script>
<template>
  <div class="flex flex-col gap-2" data-record-context>
    <section class="bg-card rounded-lg border shadow-(--context-card-shadow)" aria-label="Record">
      <header class="flex h-8 items-center gap-1.5 pr-1.5 pl-3">
        <component :is="listIcon" class="text-muted-foreground size-3.5 shrink-0" aria-hidden="true" />
        <span class="text-foreground/80 min-w-0 flex-1 truncate text-xs font-medium">{{ listLabel }}</span>
        <span v-if="position" class="text-muted-foreground mr-1 text-xs tabular-nums">{{ position }}</span>
        <Tooltip>
          <TooltipTrigger as-child>
            <button :class="iconButton" :disabled="!canPrev" aria-label="Previous record" @click="$emit('prev')"><ChevronUp class="size-3.5" aria-hidden="true" /></button>
          </TooltipTrigger>
          <TooltipContent>Previous record</TooltipContent>
        </Tooltip>
        <Tooltip>
          <TooltipTrigger as-child>
            <button :class="iconButton" :disabled="!canNext" aria-label="Next record" @click="$emit('next')"><ChevronDown class="size-3.5" aria-hidden="true" /></button>
          </TooltipTrigger>
          <TooltipContent>Next record</TooltipContent>
        </Tooltip>
        <Tooltip>
          <TooltipTrigger as-child>
            <button :class="iconButton" aria-label="Close details" @click="$emit('close')"><X class="size-3.5" aria-hidden="true" /></button>
          </TooltipTrigger>
          <TooltipContent>Close details</TooltipContent>
        </Tooltip>
      </header>
      <div class="flex flex-col gap-2 border-t px-3 py-3">
        <h3 class="text-[15px] leading-snug font-semibold [overflow-wrap:anywhere]">{{ title }}</h3>
        <div v-if="status || meta" class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <StatusBadge v-if="status" :status="status.key" :label="status.label" />
          <span v-if="meta" class="text-muted-foreground text-xs" :title="metaTitle">{{ meta }}</span>
        </div>
        <ActionButton v-if="canOpen" kind="primary" density="row" class="mt-1 w-fit self-start" label="Open record" icon="arrow-right" @press="$emit('open')" />
      </div>
    </section>

    <ContextCard v-model:open="propertiesOpen" title="Properties">
      <dl v-if="facts.length > 0" class="-mx-1.5 flex flex-col">
        <div v-for="fact in facts" :key="fact.label" class="group/fact hover:bg-muted/60 grid min-h-8 grid-cols-[7.5rem_minmax(0,1fr)_1.25rem] items-center gap-x-2 rounded-md px-1.5 py-1 text-xs transition-colors">
          <dt class="text-muted-foreground truncate whitespace-nowrap" :title="fact.label">{{ fact.label }}</dt>
          <dd class="flex min-w-0 gap-2" :class="fact.long ? 'items-start' : 'items-center'">
            <component :is="fact.icon" class="text-muted-foreground size-3.5 shrink-0" aria-hidden="true" />
            <!-- One line, cut with an ellipsis and the whole text in the tooltip; only Long text may wrap, to three lines. -->
            <span class="min-w-0" :class="fact.long ? 'line-clamp-3 whitespace-pre-wrap [overflow-wrap:anywhere]' : 'truncate'" :title="fact.text">{{ fact.text }}</span>
          </dd>
          <button
            class="text-muted-foreground hover:text-foreground focus-visible:ring-ring flex size-5 items-center justify-center rounded-md opacity-0 transition-opacity outline-none group-hover/fact:opacity-100 focus-visible:opacity-100 focus-visible:ring-2"
            :aria-label="`Copy ${fact.label}`"
            @click="copy(fact.text)"
          ><Copy class="size-3" aria-hidden="true" /></button>
        </div>
      </dl>
      <p v-else class="text-muted-foreground text-xs">Nothing else is filled in yet.</p>
    </ContextCard>

    <ContextCard v-if="images.length > 0" :title="images.length > 1 ? `Images · ${images.length}` : 'Image'" :collapsible="false">
      <div class="grid gap-3">
        <figure v-for="image in images" :key="image.path" class="flex flex-col gap-1.5">
          <WorkspaceImage :path="image.path" :alt="image.alt" contain class="bg-muted aspect-[4/3] w-full rounded-md border" />
          <figcaption class="text-muted-foreground text-xs">{{ image.alt || image.label }}</figcaption>
        </figure>
      </div>
    </ContextCard>

    <ContextCard v-if="activity.length > 0 || activityNote" v-model:open="activityOpen" title="Activity">
      <template #action>
        <button v-if="canOpen && activity.length > 0" class="text-muted-foreground hover:text-foreground focus-visible:ring-ring rounded-md px-1.5 text-xs outline-none transition-colors focus-visible:ring-2" @click="$emit('open')">See all</button>
      </template>
      <p v-if="activityNote" class="text-muted-foreground text-xs">{{ activityNote }}</p>
      <ol v-else class="flex flex-col gap-2">
        <li v-for="line in shown" :key="line.key" class="flex items-start gap-2 text-xs leading-5">
          <component :is="lineIcons[line.kind]" class="text-muted-foreground mt-[3px] size-3.5 shrink-0" aria-hidden="true" />
          <details v-if="line.changes.length > 1" class="min-w-0 flex-1">
            <summary class="cursor-pointer list-none [&::-webkit-details-marker]:hidden">
              <span class="text-foreground font-medium">{{ line.actor }}</span>
              <span class="text-muted-foreground">{{ ' ' }}{{ line.text }} · <span :title="line.whenFull">{{ line.when }}</span></span>
            </summary>
            <ul class="text-muted-foreground mt-1 flex flex-col gap-0.5">
              <li v-for="change in line.changes" :key="change" class="[overflow-wrap:anywhere]">{{ change }}</li>
            </ul>
          </details>
          <p v-else class="min-w-0 flex-1">
            <span class="text-foreground font-medium">{{ line.actor }}</span>
            <span class="text-muted-foreground">{{ ' ' }}{{ line.text }} · <span :title="line.whenFull">{{ line.when }}</span></span>
          </p>
        </li>
      </ol>
    </ContextCard>
  </div>
</template>
