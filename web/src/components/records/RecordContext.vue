<script setup lang="ts">
// The selected row's summary in the right context column: what the clerk
// needs without leaving the table. Optional fields with no value are left
// out until they have one. "Open record" is the one primary action; the
// table stays where it is.
import ActionButton from '@/components/ActionButton.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import WorkspaceImage from '@/components/WorkspaceImage.vue'

export type ContextFact = { label: string; text: string }
export type ContextImage = { path: string; alt: string; label: string }
export type ContextLine = { key: string; text: string; who: string; when: string }

defineProps<{
  title: string
  status?: { key: string; label: string } | null
  facts: ContextFact[]
  images: ContextImage[]
  activity: ContextLine[]
  activityNote?: string
  canOpen: boolean
}>()
defineEmits<{ open: []; close: [] }>()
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
    <section v-if="activity.length > 0 || activityNote" class="flex flex-col gap-2" aria-label="Activity">
      <h4 class="text-muted-foreground text-xs font-medium">Activity</h4>
      <p v-if="activityNote" class="text-muted-foreground text-sm">{{ activityNote }}</p>
      <ol v-else class="flex flex-col gap-2 text-sm">
        <li v-for="line in activity" :key="line.key">
          <span>{{ line.text }}</span>
          <span class="text-muted-foreground block text-xs">{{ line.who }} · {{ line.when }}</span>
        </li>
      </ol>
    </section>
  </div>
</template>
