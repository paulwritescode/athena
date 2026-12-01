<script setup lang="ts">
// The rows under a row: a Record Type's child lines (Event > its schedule items)
// or, for a tree Record Type, the branch below it. Loaded when the row opens,
// shown as a compact table of the child type's human fields (no IDs). Linked
// records show their names. Read only: opening a child happens on its own list.
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { subscribeChanges } from '@/changeFeed'
import { toast } from 'vue-sonner'
import { recordClient } from '@/api'
import RecordHoverCard from '@/components/records/RecordHoverCard.vue'
import { recordTypeIconFor, recordTypeTintVar } from '@/pages/registry'
import { recordFieldText, humanFields, recordFieldHeader } from '@/components/records/recordColumns'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import { labelWithState, resolveRecords } from '@/lookup'
import type { Field, RecordType } from '@/types'

const props = defineProps<{ parentId: string; types: RecordType[]; selfTree: boolean }>()
type Section = { type: RecordType; fields: Field[]; rows: RecordMessage[]; labels: Record<string, string>; total: number; state: 'loading' | 'ready' | 'error'; all: boolean }
const sections = ref<Section[]>(props.types.map((type) => ({ type, fields: [], rows: [], labels: {}, total: 0, state: 'loading', all: false })))
const SHOWN = 10
const SHOWN_ALL = 50
const numeric = new Set(['Number', 'Currency', 'Money', 'Quantity'])

async function load(section: Section) {
  try {
    const res = await recordClient.listRecords({ recordTypeKey: section.type.name, parentId: props.parentId, pageSize: section.all ? SHOWN_ALL : SHOWN, includeTotal: true })
    const labels: Record<string, string> = {}
    for (const field of section.type.fields) {
      if (field.type !== 'Link' || !field.target_record_type) continue
      const ids = res.records.flatMap((record) => { const kind = record.values[field.name]?.kind; return kind?.case === 'stringValue' && kind.value ? [kind.value] : [] })
      if (ids.length === 0) continue
      const found = await resolveRecords(field.target_record_type, ids)
      for (const [id, item] of found) labels[id] = labelWithState(item)
    }
    section.rows = res.records
    section.labels = labels
    section.total = Number(res.total)
    section.fields = humanFields(section.type.fields, res.records, labels).filter((field) => field.type !== 'Image').slice(0, 5)
    section.state = 'ready'
  } catch (err) {
    section.state = 'error'
    toast.error(`Could not load ${section.type.label.toLowerCase()}: ${err instanceof Error ? err.message : 'try again'}`)
  }
}
function linkId(field: Field, row: RecordMessage): string {
  const kind = row.values[field.name]?.kind
  return field.type === 'Link' && field.target_record_type && kind?.case === 'stringValue' ? kind.value : ''
}
onMounted(() => { for (const section of sections.value) void load(section) })
// A save to one of these lists reloads that section only.
const unsubscribe = subscribeChanges(props.types.map((type) => type.name), (notices) => {
  const touched = new Set(notices.map((notice) => notice.typeKey))
  for (const section of sections.value) if (touched.has(section.type.name) || touched.has('*')) void load(section)
})
onBeforeUnmount(unsubscribe)
</script>
<template>
  <div class="flex flex-col gap-3 px-4 py-3" data-child-records>
    <section v-for="section in sections" :key="section.type.name" :aria-label="section.type.label">
      <h4 class="mb-1.5 flex items-center gap-1.5 text-xs font-medium">
        <component :is="recordTypeIconFor(section.type)" class="size-3.5" :style="{ color: recordTypeTintVar(section.type) }" aria-hidden="true" />
        <span>{{ selfTree ? `${section.type.label} under this one` : section.type.label }}</span>
        <span v-if="section.state === 'ready'" class="text-muted-foreground font-normal tabular-nums">{{ section.total }}</span>
      </h4>
      <p v-if="section.state === 'loading'" class="text-muted-foreground text-xs">Loading…</p>
      <p v-else-if="section.state === 'error'" class="text-muted-foreground text-xs">Could not load these.</p>
      <p v-else-if="section.rows.length === 0" class="text-muted-foreground text-xs">Nothing here yet.</p>
      <div v-else class="bg-card overflow-x-auto rounded-control border">
        <table class="w-full text-xs">
          <thead>
            <tr class="text-muted-foreground border-b">
              <th v-for="field in section.fields" :key="field.name" class="px-3 py-1.5 font-medium whitespace-nowrap" :class="numeric.has(field.type) ? 'text-right' : 'text-left'">{{ recordFieldHeader(field) }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in section.rows" :key="row.id" class="border-b last:border-b-0">
              <td v-for="field in section.fields" :key="field.name" class="max-w-64 truncate px-3 py-1.5" :class="numeric.has(field.type) ? 'text-right tabular-nums' : 'text-left'" :title="recordFieldText(field, row, section.labels)">
                <RecordHoverCard v-if="linkId(field, row)" :record-type-key="field.target_record_type!" :record-id="linkId(field, row)" :text="recordFieldText(field, row, section.labels)" />
                <template v-else>{{ recordFieldText(field, row, section.labels) }}</template>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="section.state === 'ready' && section.total > section.rows.length" class="text-muted-foreground mt-1 text-xs">Showing {{ section.rows.length }} of {{ section.total }}.<template v-if="!section.all"> <button type="button" class="underline underline-offset-2" @click="section.all = true; load(section)">Show all</button></template><template v-else> Open the full list for the rest.</template></p>
    </section>
  </div>
</template>
