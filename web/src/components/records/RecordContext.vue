<script setup lang="ts">
// The selected row's summary in the right context column: what the clerk
// needs without leaving the table. Optional fields with no value are left
// out until they have one. "Open record" is the one primary action; the
// table stays where it is.
import { computed, ref } from 'vue'
import ActionButton from '@/components/ActionButton.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import WorkspaceImage from '@/components/WorkspaceImage.vue'

export type ContextFact = { label: string; text: string }
export type ContextImage = { path: string; alt: string; label: string }
export type ContextLine = { key: string; text: string; when: string; today: boolean; changes: string[] }

const props = defineProps<{
  title: string
  status?: { key: string; label: string } | null
  facts: ContextFact[]
  images: ContextImage[]
  activity: ContextLine[]
  activityNote?: string
  canOpen: boolean
}>()
defineEmits<{ open: []; close: [] }>()
// Activity: plain sentences, today first, then earlier days. Four lines show;
// the rest sit behind one button. A line with field changes opens to show them.
const SHOWN = 4
const showAll = ref(false)
const visible = computed(() => (showAll.value ? props.activity : props.activity.slice(0, SHOWN)))
const hidden = computed(() => Math.max(0, props.activity.length - SHOWN))
const today = computed(() => visible.value.filter((line) => line.today))
const earlier = computed(() => visible.value.filter((line) => !line.today))
</script>
<template>
  <div class="flex flex-col gap-6" data-record-context>
    <div class="flex flex-col gap-2">
      <div class="flex items-start justify-between gap-2">
        <h3 class="min-w-0 text-base font-semibold [overflow-wrap:anywhere]">{{ title }}</h3>
        <ActionButton kind="quiet" density="row" icon-only label="Close details" icon="x" @press="$emit('close')" />
      </div>
      <div v-if="status"><StatusBadge :status="status.key" :label="status.label" /></div>
      <ActionButton v-if="canOpen" kind="primary" density="row" label="Open record" icon="arrow-right" @press="$emit('open')" />
    </div>
    <dl v-if="facts.length > 0" class="grid grid-cols-[minmax(0,7rem)_minmax(0,1fr)] gap-x-3 gap-y-2 text-sm">
      <template v-for="fact in facts" :key="fact.label">
        <dt class="text-muted-foreground">{{ fact.label }}</dt>
        <dd class="[overflow-wrap:anywhere]">{{ fact.text }}</dd>
      </template>
    </dl>
    <p v-else class="text-muted-foreground text-sm">Nothing else is filled in yet.</p>
    <figure v-for="image in images" :key="image.path" class="flex flex-col gap-1">
      <WorkspaceImage :path="image.path" :alt="image.alt" contain class="bg-muted aspect-[4/3] w-full rounded-lg border" />
      <figcaption class="text-muted-foreground text-xs">{{ image.alt || image.label }}</figcaption>
    </figure>
    <section v-if="activity.length > 0 || activityNote" class="flex flex-col gap-3" aria-label="Activity">
      <h4 class="text-muted-foreground text-xs font-medium">Activity</h4>
      <p v-if="activityNote" class="text-muted-foreground text-sm">{{ activityNote }}</p>
      <template v-else>
        <div v-for="group in [{ label: 'Today', lines: today }, { label: 'Earlier', lines: earlier }]" :key="group.label">
          <template v-if="group.lines.length > 0">
            <p class="text-muted-foreground mb-1 text-xs">{{ group.label }}</p>
            <ol class="flex flex-col gap-2 text-sm">
              <li v-for="line in group.lines" :key="line.key">
                <details v-if="line.changes.length > 0" class="group/line">
                  <summary class="cursor-pointer list-none [&::-webkit-details-marker]:hidden">
                    <span>{{ line.text }}</span>
                    <span class="text-muted-foreground block text-xs">{{ line.when }}</span>
                  </summary>
                  <ul class="text-muted-foreground mt-1 flex flex-col gap-0.5 border-l pl-3 text-xs">
                    <li v-for="change in line.changes" :key="change" class="[overflow-wrap:anywhere]">{{ change }}</li>
                  </ul>
                </details>
                <template v-else>
                  <span>{{ line.text }}</span>
                  <span class="text-muted-foreground block text-xs">{{ line.when }}</span>
                </template>
              </li>
            </ol>
          </template>
        </div>
        <ActionButton v-if="!showAll && hidden > 0" kind="quiet" density="row" :label="`Show ${hidden} earlier`" @press="showAll = true" />
      </template>
    </section>
  </div>
</template>
