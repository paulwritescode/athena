<script setup lang="ts">
// The selected row in the right context column, as a stack of cards (see
// docs/design/athena-context-column.md): a header card with the list, row
// stepper, title, status and the one primary action; Properties as label and
// value rows; Images; Activity as single 12 px lines with a relative time.
// Optional fields with no value are left out until they have one.
import { computed, ref, type Component } from 'vue'
import { toast } from 'vue-sonner'
import ChartFor from '@/components/charts/ChartFor.vue'
import type { ContextChart } from './contextChart'
import { ACTIVITY_LIMIT } from './activityText'
import ContextCard from '@/components/shell/ContextCard.vue'
import RecordHoverCard from '@/components/records/RecordHoverCard.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import WorkspaceImage from '@/components/WorkspaceImage.vue'
import { ArrowRight, ChevronDown, ChevronUp, CircleCheck, Copy, Pencil, Plus, Trash2, Undo2, X } from '@/icons'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

export type ContextFact = { label: string; text: string; icon: Component; tint?: string; long?: boolean; glyph?: string; link?: { typeKey: string; id: string } }
export type ContextImage = { path: string; alt: string; label: string }
export type ContextLineKind = 'created' | 'changed' | 'submitted' | 'cancelled' | 'deleted' | 'other'
export type ContextLine = { key: string; kind: ContextLineKind; actor: string; text: string; when: string; whenFull: string; changes: string[]; long?: boolean }

const props = defineProps<{
  listLabel: string
  listIcon: Component
  listTint?: string
  title: string
  status?: { key: string; label: string } | null
  // One muted line under the title: "Updated 7w ago by Amina".
  meta?: string
  metaTitle?: string
  facts: ContextFact[]
  images: ContextImage[]
  activity: ContextLine[]
  activityNote?: string
  chart?: ContextChart | null
  canOpen: boolean
  position?: string
  canPrev: boolean
  canNext: boolean
  // Changes with the record shown: only the content inside fades (120 ms), the column stays.
  swapKey?: string
}>()
defineEmits<{ open: []; close: []; prev: []; next: [] }>()

const lineIcons: Record<ContextLineKind, Component> = { created: Plus, changed: Pencil, submitted: CircleCheck, cancelled: Undo2, deleted: Trash2, other: Pencil }
const lineTints: Record<ContextLineKind, string> = { created: 'text-tint-green', changed: 'text-tint-blue', submitted: 'text-tint-green', cancelled: 'text-tint-amber', deleted: 'text-tint-rose', other: 'text-muted-foreground' }
// Five lines show; the full history is on the record ("See all").
const shown = computed(() => props.activity.slice(0, ACTIVITY_LIMIT))
const propertiesOpen = ref(true)
// The label column is as wide as the longest label (about 6 px a character at
// 12 px), between 6.5 and 11 rem, so labels never cut and value icons still
// line up in one rail.
const labelWidth = computed(() => `${Math.min(11, Math.max(6.5, Math.max(0, ...props.facts.map((fact) => fact.label.length)) * 0.52 + 0.6))}rem`)
const activityOpen = ref(true)

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success('Copied')
  } catch {
    toast.error('Could not copy. Select the text and copy it by hand.')
  }
}
const iconButton = 'text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-ring flex size-6 items-center justify-center rounded-control outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid disabled:pointer-events-none disabled:opacity-40'
</script>
<template>
  <div class="flex flex-col" data-record-context>
    <div :key="swapKey" class="context-fade flex flex-col">
    <!-- The record: the title bar carries where you are, the stepper and the one
         primary action in the same place on every record; under it the name,
         its state and its properties together. -->
    <section aria-label="Record">
      <header class="bg-card sticky top-0 z-10 flex h-9 items-center gap-1 pr-1.5 pl-3">
        <component :is="listIcon" class="size-3.5 shrink-0" :class="listTint ?? 'text-muted-foreground'" aria-hidden="true" />
        <span class="text-foreground/80 min-w-0 flex-1 truncate text-xs font-medium">{{ listLabel }}</span>
        <span v-if="position" class="text-muted-foreground mr-0.5 text-xs tabular-nums">{{ position }}</span>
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
        <Tooltip v-if="canOpen">
          <TooltipTrigger as-child>
            <button class="bg-primary text-primary-foreground hover:bg-primary/90 focus-visible:outline-ring ml-1 flex h-6 items-center gap-1 rounded-control px-2 text-xs font-medium outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid" aria-label="Open record" @click="$emit('open')">
              Open <ArrowRight class="size-3.5" aria-hidden="true" />
            </button>
          </TooltipTrigger>
          <TooltipContent>Open the full record</TooltipContent>
        </Tooltip>
        <Tooltip>
          <TooltipTrigger as-child>
            <button :class="iconButton" aria-label="Close details" @click="$emit('close')"><X class="size-3.5" aria-hidden="true" /></button>
          </TooltipTrigger>
          <TooltipContent>Close details</TooltipContent>
        </Tooltip>
      </header>
      <div class="flex flex-col gap-1.5 border-t px-3 pt-3 pb-2">
        <h3 class="text-[15px] leading-snug font-semibold [overflow-wrap:anywhere]">{{ title }}</h3>
        <div v-if="status"><StatusBadge :status="status.key" :label="status.label" /></div>
        <!-- The one slot for a Record's actions, the same place on every record. -->
        <slot name="actions" />
      </div>
      <div class="px-3 pb-2.5">
        <button
          class="text-foreground/80 hover:text-foreground focus-visible:outline-ring -ml-1 mb-0.5 flex h-6 items-center gap-1 rounded-control px-1 text-xs font-medium outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid"
          :aria-expanded="propertiesOpen"
          @click="propertiesOpen = !propertiesOpen"
        >
          Properties
          <ChevronDown class="text-muted-foreground size-3 transition-transform duration-(--duration-base) ease-(--ease-out)" :class="propertiesOpen ? undefined : '-rotate-90'" aria-hidden="true" />
        </button>
        <div class="grid transition-[grid-template-rows] duration-(--duration-base) ease-(--ease-out)" :class="propertiesOpen ? 'grid-rows-[1fr]' : 'grid-rows-[0fr]'">
          <div class="min-h-0 overflow-hidden" :inert="!propertiesOpen">
            <dl v-if="facts.length > 0" class="-mx-1.5 flex flex-col" :style="{ '--label-width': labelWidth }">
              <div v-for="fact in facts" :key="fact.label" class="group/fact hover:bg-muted/60 grid min-h-[30px] grid-cols-[var(--label-width)_minmax(0,1fr)_1.25rem] items-center gap-x-2 rounded-control px-1.5 py-0.5 text-xs transition-colors">
                <dt class="text-muted-foreground truncate whitespace-nowrap" :title="fact.label">{{ fact.label }}</dt>
                <dd class="flex min-w-0 gap-2" :class="fact.long ? 'items-start' : 'items-center'">
                  <span v-if="fact.glyph" class="text-muted-foreground flex size-3.5 shrink-0 items-center justify-center font-mono text-[10px] tabular-nums" aria-hidden="true">{{ fact.glyph }}</span>
                  <component :is="fact.icon" v-else class="size-3.5 shrink-0" :class="fact.tint ?? 'text-muted-foreground'" aria-hidden="true" />
                  <!-- One line, cut with an ellipsis and the whole text in the tooltip; only Long text may wrap, to three lines. -->
                  <RecordHoverCard v-if="fact.link" class="min-w-0 truncate" :record-type-key="fact.link.typeKey" :record-id="fact.link.id" :text="fact.text" />
                  <span v-else class="min-w-0" :class="fact.long ? 'line-clamp-3 whitespace-pre-wrap [overflow-wrap:anywhere]' : 'truncate'" :title="fact.text">{{ fact.text }}</span>
                </dd>
                <button
                  class="text-muted-foreground hover:text-foreground focus-visible:outline-ring flex size-5 items-center justify-center rounded-control opacity-0 transition-opacity outline-none group-hover/fact:opacity-100 focus-visible:opacity-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid"
                  :aria-label="`Copy ${fact.label}`"
                  @click="copy(fact.text)"
                ><Copy class="size-3" aria-hidden="true" /></button>
              </div>
            </dl>
            <p v-else class="text-muted-foreground px-0.5 py-1 text-xs">Nothing else is filled in yet.</p>
          </div>
        </div>
      </div>
    </section>

    <slot name="facts" />
    <ContextCard v-if="images.length > 0" :title="images.length > 1 ? `Images · ${images.length}` : 'Image'" :collapsible="false">
      <div class="grid gap-2.5">
        <figure v-for="image in images" :key="image.path" class="flex flex-col gap-1.5">
          <WorkspaceImage :path="image.path" :alt="image.alt" contain class="bg-muted aspect-[4/3] w-full rounded-control border" />
          <figcaption class="text-muted-foreground text-xs">{{ image.alt || image.label }}</figcaption>
        </figure>
      </div>
    </ContextCard>

    <ContextCard v-if="chart" :title="chart.title" :collapsible="false">
      <template #action><span class="text-foreground pr-1.5 text-xs font-medium tabular-nums">{{ chart.total }}</span></template>
      <ChartFor :data="chart.data" :summary="chart.summary" :value-text="chart.valueText" :height="132" />
    </ContextCard>

    <!-- Who last edited it belongs with what happened to it. -->
    <ContextCard v-if="meta || activity.length > 0 || activityNote" v-model:open="activityOpen" title="Activity">
      <template #action>
        <button v-if="canOpen && activity.length > 0" class="text-muted-foreground hover:text-foreground focus-visible:outline-ring rounded-control px-1.5 text-xs outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid" @click="$emit('open')">See all</button>
      </template>
      <p v-if="meta" class="text-muted-foreground mb-2 text-xs" :title="metaTitle">{{ meta }}</p>
      <p v-if="activityNote" class="text-muted-foreground text-xs">{{ activityNote }}</p>
      <ol v-else class="flex flex-col gap-1.5">
        <li v-for="line in shown" :key="line.key" class="flex items-start gap-2 text-xs leading-5">
          <component :is="lineIcons[line.kind]" class="mt-[3px] size-3.5 shrink-0" :class="lineTints[line.kind]" aria-hidden="true" />
          <details v-if="line.changes.length > 1 || (line.long && line.changes.length > 0)" class="min-w-0 flex-1">
            <summary class="cursor-pointer list-none [&::-webkit-details-marker]:hidden">
              <span class="text-foreground font-medium">{{ line.actor }}</span>
              <span class="text-muted-foreground">{{ ' ' }}{{ line.text }} · <span :title="line.whenFull">{{ line.when }}</span></span>
            </summary>
            <ul class="text-muted-foreground mt-1 flex flex-col gap-0.5">
              <li v-for="change in line.changes" :key="change" class="[overflow-wrap:anywhere]">{{ change }}</li>
            </ul>
          </details>
          <p v-else class="min-w-0 flex-1 [overflow-wrap:anywhere]">
            <span class="text-foreground font-medium">{{ line.actor }}</span>
            <span class="text-muted-foreground">{{ ' ' }}{{ line.text }} · <span :title="line.whenFull">{{ line.when }}</span></span>
          </p>
        </li>
      </ol>
    </ContextCard>
    </div>
  </div>
</template>
