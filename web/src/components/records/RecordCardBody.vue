<script setup lang="ts">
// What a record hover card says: a header with the record type, the name,
// the status and Open, up to five facts, one small chart and one footer line.
// It loads its own summary when it mounts, so a closed card costs nothing, and
// it marks everything inside as "in a card" so no second card opens from it.
import { computed, inject, onBeforeUnmount, provide, ref, watch } from 'vue'
import { Code, ConnectError } from '@connectrpc/connect'
import ChartFor from '@/components/charts/ChartFor.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import { Skeleton } from '@/components/ui/skeleton'
import { ArrowRight } from '@/icons'
import { getRecordSummary } from '@/lookup'
import { recordTypeIconFor, recordTypeTintVar } from '@/pages/registry'
import { useViewScope } from '@/composables/useViewScope'
import type { GetRecordSummaryResponse } from '@/gen/athena/v1/records_pb'
import type { RecordType } from '@/types'
import { summaryFacts, summaryFooter, summaryTitle } from './recordSummary'

const props = defineProps<{ recordTypeKey: string; recordId: string; text: string }>()
const emit = defineEmits<{ open: [] }>()
provide('insideRecordCard', true)
const types = inject<{ value: RecordType[] }>('athena-record-types', { value: [] })
const scope = useViewScope()

type Phase = 'loading' | 'ready' | 'error' | 'denied' | 'missing'
const phase = ref<Phase>('loading')
const summary = ref<GetRecordSummaryResponse | null>(null)
let controller: AbortController | null = null

async function load() {
  controller?.abort()
  const mine = (controller = new AbortController())
  phase.value = 'loading'
  try {
    summary.value = await getRecordSummary(props.recordTypeKey, props.recordId, mine.signal)
    phase.value = 'ready'
  } catch (err) {
    if (mine.signal.aborted) return
    const code = ConnectError.from(err).code
    phase.value = code === Code.PermissionDenied ? 'denied' : code === Code.NotFound ? 'missing' : 'error'
  }
}
watch(() => [props.recordTypeKey, props.recordId], load, { immediate: true })
onBeforeUnmount(() => controller?.abort())

const type = computed(() => types.value.find((item) => item.name === props.recordTypeKey))
const title = computed(() => (type.value && summary.value?.record ? summaryTitle(type.value, summary.value.record) : '') || props.text)
const facts = computed(() => (type.value && summary.value?.record ? summaryFacts(type.value, summary.value.record) : []))
const footer = computed(() => summaryFooter(summary.value?.related ?? [], types.value))
const status = computed(() => {
  const state = summary.value?.record?.docstate
  if (!type.value?.submittable || state === undefined) return null
  const key = ['draft', 'submitted', 'cancelled'][state] ?? ''
  return key ? { key, label: key[0]!.toUpperCase() + key.slice(1) } : null
})
const openLabel = computed(() => (props.recordTypeKey === scope.scopeTypeKey.value ? 'Open hub' : 'Open'))
const canOpen = computed(() => phase.value === 'ready' || phase.value === 'error')
const openTitle = computed(() => (phase.value === 'denied' ? 'You do not have access to open this.' : phase.value === 'missing' ? 'This record is gone.' : ''))
</script>

<template>
  <div class="flex flex-col gap-3" data-record-card :data-phase="phase">
    <header class="flex items-start gap-2">
      <component :is="type ? recordTypeIconFor(type) : 'span'" v-if="type" class="mt-0.5 size-4 shrink-0" :style="{ color: recordTypeTintVar(type) }" aria-hidden="true" />
      <div class="flex min-w-0 flex-1 flex-col gap-0.5">
        <span class="text-muted-foreground truncate text-xs">{{ type?.label ?? recordTypeKey }}</span>
        <span class="text-foreground truncate text-[13px] font-medium">{{ title }}</span>
        <StatusBadge v-if="status" :status="status.key" :label="status.label" class="w-fit" />
      </div>
      <button
        type="button"
        class="text-foreground hover:bg-muted focus-visible:outline-ring flex h-6 shrink-0 items-center gap-1 rounded-control border px-2 outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid active:translate-y-px disabled:pointer-events-none disabled:opacity-50"
        :disabled="!canOpen"
        :title="openTitle || undefined"
        @click="emit('open')"
      >
        <span class="text-xs font-medium">{{ openLabel }}</span>
        <ArrowRight class="size-3.5" aria-hidden="true" />
      </button>
    </header>

    <div v-if="phase === 'loading'" class="flex flex-col gap-2" aria-busy="true">
      <Skeleton class="h-3 w-3/4" />
      <Skeleton class="h-3 w-1/2" />
      <Skeleton class="h-3 w-2/3" />
    </div>
    <p v-else-if="phase === 'denied'" class="text-muted-foreground text-xs">You do not have access to see more.</p>
    <p v-else-if="phase === 'missing'" class="text-muted-foreground text-xs">This record is no longer there.</p>
    <p v-else-if="phase === 'error'" class="text-muted-foreground text-xs">Could not load. Open instead.</p>
    <template v-else>
      <dl v-if="facts.length" class="flex flex-col gap-1">
        <div v-for="fact in facts" :key="fact.label" class="flex items-baseline justify-between gap-3">
          <dt class="text-muted-foreground shrink-0 text-xs">{{ fact.label }}</dt>
          <dd class="min-w-0 truncate text-right text-xs tabular-nums">
            <span v-if="fact.glyph" class="text-muted-foreground mr-0.5">{{ fact.glyph }}</span>{{ fact.text }}
          </dd>
        </div>
      </dl>
      <div v-if="footer?.chart" class="border-t pt-2">
        <ChartFor :data="footer.chart.data" :summary="footer.chart.summary" :height="72" />
      </div>
      <p v-if="footer" class="text-muted-foreground border-t pt-2 text-xs">{{ footer.text }}</p>
    </template>
  </div>
</template>
