<script lang="ts">
import { ref } from 'vue'
// Only one card is open across the page; the key is the instance that shows it.
const openKey = ref('')
</script>

<script setup lang="ts">
// The one place a record is named by a link: wrap the visible text and a
// hover or focus card shows the record at a glance (open after 300 ms, close
// after 150 ms, one card at a time, never inside another card). On a touch
// screen a small info button opens the same content in a popover. Open goes to
// the record through the injected openRecordKey.
import { computed, getCurrentInstance, inject } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { HoverCard, HoverCardContent, HoverCardTrigger } from '@/components/ui/hover-card'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Info } from '@/icons'
import { getRecordSummary, peekRecordSummary } from '@/lookup'
import RecordCardBody from './RecordCardBody.vue'

const props = defineProps<{ recordTypeKey: string; recordId: string; text: string }>()

const insideCard = inject<boolean>('insideRecordCard', false)
const openRecordKey = inject<(typeKey: string, id: string) => void>('openRecordKey', () => {})
// A hoverable name reads as hoverable: pointer, dotted underline at rest, solid
// underline and a quiet tint on hover (120 ms, none under reduced motion).
const triggerClass = 'min-w-0 cursor-pointer rounded-badge underline decoration-dotted decoration-1 decoration-ink-muted underline-offset-2 transition-colors duration-[120ms] hover:bg-hover hover:decoration-solid has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-solid has-[:focus-visible]:outline-ring motion-reduce:transition-none'
const coarse = useMediaQuery('(pointer: coarse)')
// Per instance, so one record shown in several rows still opens one card.
const uid = getCurrentInstance()?.uid ?? 0
const key = computed(() => `${props.recordTypeKey}:${props.recordId}#${uid}`)
const open = computed(() => openKey.value === key.value)

function setOpen(next: boolean) {
  if (next) openKey.value = key.value
  else if (openKey.value === key.value) openKey.value = ''
}
function prefetch() {
  if (!peekRecordSummary(props.recordTypeKey, props.recordId)) void getRecordSummary(props.recordTypeKey, props.recordId).catch(() => {})
}
function openRecord() {
  setOpen(false)
  openRecordKey(props.recordTypeKey, props.recordId)
}
</script>

<template>
  <span v-if="insideCard || !recordId" class="min-w-0"><slot>{{ text }}</slot></span>
  <span v-else-if="coarse" class="inline-flex min-w-0 items-center gap-1">
    <span :class="triggerClass"><slot>{{ text }}</slot></span>
    <Popover :open="open" @update:open="setOpen">
      <PopoverTrigger as-child>
        <button type="button" class="text-muted-foreground hover:text-foreground focus-visible:outline-ring relative flex size-6 shrink-0 cursor-pointer after:absolute after:-inset-2.5 after:content-[''] items-center justify-center rounded-control outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid" :aria-label="`Details of ${text}`" @click="prefetch">
          <Info class="size-3.5" aria-hidden="true" />
        </button>
      </PopoverTrigger>
      <PopoverContent class="w-80 gap-0 rounded-control p-3 duration-[120ms] motion-reduce:animate-none" align="start">
        <RecordCardBody :record-type-key="recordTypeKey" :record-id="recordId" :text="text" @open="openRecord" />
      </PopoverContent>
    </Popover>
  </span>
  <HoverCard v-else :open="open" :open-delay="300" :close-delay="150" @update:open="setOpen">
    <HoverCardTrigger as-child @pointerenter="prefetch" @focusin="prefetch">
      <span :class="triggerClass"><slot>{{ text }}</slot></span>
    </HoverCardTrigger>
    <HoverCardContent class="w-80 rounded-control p-3 duration-[120ms] motion-reduce:animate-none" align="start">
      <RecordCardBody :record-type-key="recordTypeKey" :record-id="recordId" :text="text" @open="openRecord" />
    </HoverCardContent>
  </HoverCard>
</template>
