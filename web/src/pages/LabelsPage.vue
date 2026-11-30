// The Labels page (Build): every sidebar label with the Record Types under it.
// A label is the group_label text on Record Types, so each change saves the
// affected Record Types one after another and reports any that failed.
<script setup lang="ts">
import { computed, h, ref } from 'vue'
import { Code, ConnectError } from '@connectrpc/connect'
import { toast } from 'vue-sonner'
import ActionButton from '@/components/ActionButton.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import DataTable from '@/components/DataTable.vue'
import PageHeader from '@/components/PageHeader.vue'
import ResponsiveDialog from '@/components/ResponsiveDialog.vue'
import { labelCounts, planAssign, planCreate, planDelete, planRename, type LabelPlan, type LabelRow } from '@/components/record-types/groupLabels'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { saveRecordType } from '@/api'
import { icon } from '@/icons'
import type { RecordType } from '@/types'
const props = defineProps<{ recordTypes: RecordType[]; typesLoaded: boolean; typesLoadFailed: boolean }>()
const emit = defineEmits<{ reloadRecordTypes: [] }>()
type Mode = 'create' | 'rename' | 'manage'
const search = ref('')
const rows = computed(() => labelCounts(props.recordTypes))
const filtered = computed(() => {
  const needle = search.value.trim().toLowerCase()
  if (!needle) return rows.value
  return rows.value.filter((row) => `${row.label} ${row.types.map((type) => type.label).join(' ')}`.toLowerCase().includes(needle))
})
const formOpen = ref(false)
const mode = ref<Mode>('create')
const target = ref('')
const name = ref('')
const picked = ref<string[]>([])
const pickSearch = ref('')
const error = ref('')
const busy = ref(false)
const deleteOpen = ref(false)
const deleteRow = ref<LabelRow | null>(null)
const title = computed(() => (mode.value === 'create' ? 'New label' : mode.value === 'rename' ? `Rename ${target.value}` : `Manage ${target.value}`))
const showName = computed(() => mode.value !== 'manage')
const showPicks = computed(() => mode.value !== 'rename')
const pickable = computed(() => {
  const needle = pickSearch.value.trim().toLowerCase()
  return props.recordTypes.filter((type) => !needle || `${type.label} ${type.name}`.toLowerCase().includes(needle))
})
function openForm(next: Mode, row?: LabelRow) {
  mode.value = next
  target.value = row?.label ?? ''
  name.value = next === 'rename' ? (row?.label ?? '') : ''
  picked.value = row ? row.types.map((type) => type.name) : []
  pickSearch.value = ''
  error.value = ''
  formOpen.value = true
}
function togglePick(key: string) {
  picked.value = picked.value.includes(key) ? picked.value.filter((item) => item !== key) : [...picked.value, key]
}
function plan(): LabelPlan {
  if (mode.value === 'create') return planCreate(props.recordTypes, name.value, picked.value)
  if (mode.value === 'rename') return planRename(props.recordTypes, target.value, name.value)
  return planAssign(props.recordTypes, target.value, picked.value)
}
function why(err: unknown): string {
  if (err instanceof ConnectError) return err.code === Code.Aborted ? 'changed by someone else' : err.rawMessage
  return 'not saved'
}
// Saves each Record Type in turn so one conflict does not hide the rest.
// Returns whether every one saved, and always refreshes the list.
async function saveAll(save: RecordType[], done: string): Promise<boolean> {
  busy.value = true
  const failed: string[] = []
  let reason = ''
  let saved = 0
  for (const type of save) {
    try {
      await saveRecordType(type)
      saved += 1
    } catch (err) {
      failed.push(type.label || type.name)
      reason ||= why(err)
    }
  }
  busy.value = false
  emit('reloadRecordTypes')
  if (failed.length === 0) {
    toast.success(done)
    return true
  }
  toast.error(`${saved} of ${save.length} Record Types saved. Not saved: ${failed.join(', ')} (${reason}). Reload and try again.`)
  return false
}
async function submit() {
  const next = plan()
  if (!next.ok) {
    error.value = next.error
    return
  }
  const word = mode.value === 'create' ? 'created' : mode.value === 'rename' ? 'renamed' : 'updated'
  if (await saveAll(next.save, `Label ${name.value.trim() || target.value} ${word}.`)) formOpen.value = false
}
function askDelete(row: LabelRow) {
  deleteRow.value = row
  deleteOpen.value = true
}
async function confirmDelete() {
  const row = deleteRow.value
  if (!row) return
  const next = planDelete(props.recordTypes, row.label)
  if (!next.ok) return
  if (await saveAll(next.save, `Label ${row.label} deleted. The Record Types are kept.`)) deleteOpen.value = false
}
const deleteBody = computed(() => {
  const count = deleteRow.value?.types.length ?? 0
  return `This clears the label from ${count} Record Type${count === 1 ? '' : 's'}. The Record Types and their records are kept, and they move out of this group in the sidebar.`
})
function onRowAction(id: string, row: LabelRow) {
  if (id === 'rename') openForm('rename', row)
  else if (id === 'manage') openForm('manage', row)
  else askDelete(row)
}
const columns = [
  {
    id: 'label', header: 'Label', accessorFn: (row: LabelRow) => row.label, meta: { label: 'Label' },
    cell: ({ row }: { row: { original: LabelRow } }) => h('span', { class: 'flex items-center gap-2' }, [h(icon('tag'), { class: 'text-muted-foreground size-4 shrink-0', 'aria-hidden': true }), h('span', { class: 'font-medium' }, row.original.label)]),
  },
  {
    id: 'types', header: 'Record Types', accessorFn: (row: LabelRow) => row.types.length, meta: { label: 'Record Types' },
    cell: ({ row }: { row: { original: LabelRow } }) => h('span', { class: 'text-muted-foreground' }, `${row.original.types.length} · ${row.original.types.map((type) => type.label || type.name).join(', ')}`),
  },
]
</script>
<template>
  <section class="page-content builder-page">
    <PageHeader title="Labels" description="Labels group Record Types in the sidebar. Everything that shares a label sits under it.">
      <template #actions>
        <ActionButton kind="primary" label="New label" icon="plus" :disabled-reason="recordTypes.length === 0 ? 'Create a Record Type first.' : null" @press="openForm('create')" />
      </template>
    </PageHeader>
    <DataTable
      class="mt-4"
      :columns="columns"
      :data="filtered"
      table-id="labels"
      :get-row-id="(row) => row.label"
      :row-actions="() => [
        { id: 'rename', label: 'Rename', kind: 'quiet', icon: 'pencil' },
        { id: 'manage', label: 'Manage types', kind: 'quiet', icon: 'list-checks' },
        { id: 'delete', label: 'Delete', kind: 'destructive', icon: 'trash-2' },
      ]"
      v-model:search="search"
      search-placeholder="Find a label"
      :loading="!typesLoaded && !typesLoadFailed"
      :error="typesLoadFailed ? 'The list did not load. Try again.' : null"
      :filtered="search.trim() !== ''"
      :empty-icon="icon('tag')"
      empty-title="No labels yet"
      empty-body="Create a label and pick the Record Types it groups. They then sit together in the sidebar."
      @row-action="onRowAction"
      @retry="emit('reloadRecordTypes')"
    >
      <template #empty-action>
        <ActionButton kind="primary" label="New label" icon="plus" :disabled-reason="recordTypes.length === 0 ? 'Create a Record Type first.' : null" @press="openForm('create')" />
      </template>
    </DataTable>
    <ResponsiveDialog v-model:open="formOpen" :title="title" :description="mode === 'create' ? 'A label needs at least one Record Type, so pick the ones it groups.' : undefined" :dismissible="!busy">
      <form class="grid gap-4" @submit.prevent="submit">
        <div v-if="showName" class="grid gap-1.5">
          <Label for="label-name" class="text-sm font-medium">Name</Label>
          <Input id="label-name" v-model="name" maxlength="40" placeholder="Chickens, Cows, Front desk…" autocomplete="off" :disabled="busy" @update:model-value="error = ''" />
        </div>
        <div v-if="showPicks" class="grid gap-1.5">
          <Label for="label-pick-search" class="text-sm font-medium">Record Types</Label>
          <Input id="label-pick-search" v-model="pickSearch" type="search" placeholder="Find a Record Type" autocomplete="off" :disabled="busy" />
          <ul class="grid max-h-64 gap-0.5 overflow-y-auto">
            <li v-for="type in pickable" :key="type.name">
              <label class="hover:bg-muted flex cursor-pointer items-center gap-2.5 rounded-md px-2 py-2 text-sm">
                <Checkbox :model-value="picked.includes(type.name)" :disabled="busy" @update:model-value="togglePick(type.name)" />
                <span class="min-w-0 flex-1 truncate">{{ type.label || type.name }}</span>
                <span v-if="type.group_label && type.group_label.trim().toLowerCase() !== (mode === 'create' ? '' : target.toLowerCase())" class="text-muted-foreground text-xs">Now under {{ type.group_label }}</span>
              </label>
            </li>
            <li v-if="pickable.length === 0" class="text-muted-foreground px-2 py-2 text-sm">No Record Type matches.</li>
          </ul>
        </div>
        <p v-if="error" role="alert" class="text-destructive text-sm">{{ error }}</p>
        <button type="submit" class="hidden" tabindex="-1" aria-hidden="true" />
      </form>
      <template #footer>
        <ActionButton kind="secondary" label="Cancel" icon="x" :disabled-reason="busy ? 'Saving.' : null" @press="formOpen = false" />
        <ActionButton kind="primary" :label="mode === 'create' ? 'Create label' : 'Save'" icon="check" :busy="busy" @press="submit" />
      </template>
    </ResponsiveDialog>
    <ConfirmDialog v-model:open="deleteOpen" :title="`Delete ${deleteRow?.label ?? 'label'}?`" :body="deleteBody" confirm-label="Delete label" :busy="busy" @confirm="confirmDelete" />
  </section>
</template>
