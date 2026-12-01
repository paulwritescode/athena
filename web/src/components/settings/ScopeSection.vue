// Settings → Scope (ADR-0036, Proposed): which Record Type the Desk switches
// between at the top of the sidebar, for example the party every other record
// belongs to. Empty turns the switcher off. Needs settings:workspace to change.
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ConnectError } from '@connectrpc/connect'
import { toast } from 'vue-sonner'
import { listRecordTypes, workspaceClient } from '../../api'
import { classify, describeFailure } from '../../apiErrors'
import { useViewScope } from '@/composables/useViewScope'
import ActionButton from '@/components/ActionButton.vue'
import { scopeCandidates } from '@/components/hub/hubModel'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import type { RecordType } from '@/types'

defineProps<{ canEdit: boolean }>()

const viewScope = useViewScope()
const types = ref<RecordType[]>([])
const loaded = ref(false)
const loadError = ref('')
const saving = ref(false)
const saved = ref('')
const chosen = ref('')

// A scope is a Record people pick and other types link to; the saved choice
// stays listed so it can be seen and cleared even if no type links to it now.
const candidates = computed(() => scopeCandidates(types.value, saved.value))
const dirty = computed(() => chosen.value !== saved.value)

async function refresh() {
  loadError.value = ''
  try {
    const [list, current] = await Promise.all([listRecordTypes(), workspaceClient.getViewScope({})])
    types.value = list
    saved.value = current.recordTypeKey
    chosen.value = current.recordTypeKey
    loaded.value = true
  } catch {
    loadError.value = 'Could not load the scope.'
  }
}

async function save() {
  saving.value = true
  try {
    const res = await workspaceClient.setViewScope({ recordTypeKey: chosen.value })
    saved.value = res.recordTypeKey
    chosen.value = res.recordTypeKey
    await viewScope.load()
    toast.success(res.recordTypeKey ? 'Scope saved.' : 'Scope turned off.')
  } catch (err) {
    toast.error(err instanceof ConnectError ? describeFailure(classify(err)) : 'Could not save the scope.')
  } finally {
    saving.value = false
  }
}

onMounted(() => { void refresh() })
</script>

<template>
  <div v-if="!loaded && !loadError" class="settings-loading" aria-label="Loading the scope">
    <div class="h-9 w-full animate-pulse rounded-control bg-muted" />
  </div>
  <div v-else-if="loadError" class="empty-state">
    <p>{{ loadError }}</p>
    <ActionButton kind="secondary" label="Try again" icon="refresh-ccw" @press="refresh" />
  </div>
  <div v-else class="space-y-4">
    <p v-if="!canEdit" class="muted-label">You need the workspace permission to change this.</p>
    <div class="space-y-1.5">
      <label for="scope-type" class="text-sm font-medium">Switch the desk by</label>
      <NativeSelect id="scope-type" v-model="chosen" :disabled="!canEdit">
        <NativeSelectOption value="">Nothing (no switcher or hubs)</NativeSelectOption>
        <NativeSelectOption v-for="type in candidates" :key="type.name" :value="type.name">{{ type.label }}</NativeSelectOption>
      </NativeSelect>
      <p class="muted-label">Pick one record of this type at the top of the sidebar and every list, total, chart, report and search shows only the records that belong to it, up to 3 links away. Records with no link to it show in every view and are marked Shared. Opening one of these records shows its own page with everything that belongs to it in a second sidebar. Turning the scope off removes the switcher and the second sidebar; those pages then show tabs. This changes what you see, not who may open what.</p>
    </div>
    <div v-if="canEdit" class="flex flex-wrap gap-2 pt-2">
      <ActionButton kind="primary" label="Save scope" icon="save" :busy="saving" :disabled-reason="!dirty ? 'No changes to save.' : null" @press="save" />
    </div>
  </div>
</template>
