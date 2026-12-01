<script setup lang="ts">
// The buttons a Record Type offers on one Record (ADR-0037), such as "Receive
// payment" on an invoice. One component in one fixed slot, in the record page
// header and in the context column's header card, so the action sits in the
// same place everywhere. A button shows only while its visible condition holds
// and is disabled with its reason while its disabled condition holds; the
// server evaluates both, and checks them again on run. The dialog asks for the
// few fields that are not fixed, starting from the Record's own values, and
// every result is a toast.
import { ConnectError } from '@connectrpc/connect'
import { computed, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { evaluateRecordCondition, runRecordAction } from '@/api'
import ActionButton from '@/components/ActionButton.vue'
import DateField from '@/components/fields/DateField.vue'
import NumberField from '@/components/fields/NumberField.vue'
import SelectField from '@/components/fields/SelectField.vue'
import TextField from '@/components/fields/TextField.vue'
import ResponsiveDialog from '@/components/ResponsiveDialog.vue'
import type { Record as RecordMessage } from '@/gen/athena/v1/records_pb'
import type { IconName } from '@/icons'
import type { RecordAction, RecordType } from '@/types'
import { actionDeniedReason, actionFormFields, type ActionFormField } from './recordActions'
const props = defineProps<{ recordType: RecordType; record: RecordMessage; recordTypes: RecordType[]; density?: 'section' | 'row' }>()
const emit = defineEmits<{ done: [record: RecordMessage | undefined] }>()
type Verdict = { visible: boolean; disabled: boolean }
// The last verdicts stay on screen while the next Record's are worked out, so
// the slot does not blink between records.
const verdicts = ref<Record<string, Verdict>>({})
let request = 0
watch(() => [props.recordType.name, props.record.id, props.record.revision, props.record.docstate] as const, async () => {
  const mine = ++request
  const actions = props.recordType.actions ?? []
  const next: Record<string, Verdict> = {}
  await Promise.all(actions.map(async (action) => {
    const [visible, disabled] = await Promise.all([
      action.visible_if ? evaluateRecordCondition(props.recordType.name, props.record.id, action.visible_if) : Promise.resolve(true),
      action.disabled_if ? evaluateRecordCondition(props.recordType.name, props.record.id, action.disabled_if) : Promise.resolve(false),
    ])
    next[action.key] = { visible: visible === true, disabled: disabled === true }
  }))
  if (mine === request) verdicts.value = next
}, { immediate: true })
const shown = computed(() => (props.recordType.actions ?? []).filter((action) => verdicts.value[action.key]?.visible))
function targetOf(action: RecordAction): RecordType | undefined {
  return props.recordTypes.find((type) => type.name === action.creates_record_type)
}
function reasonFor(action: RecordAction): string | null {
  const denied = actionDeniedReason(action, targetOf(action))
  if (denied) return denied
  if (verdicts.value[action.key]?.disabled) return action.disabled_reason || 'This is not available right now.'
  return null
}
const active = ref<RecordAction | null>(null)
const open = ref(false)
const form = ref<ActionFormField[]>([])
const values = ref<Record<string, string>>({})
const busy = ref(false)
const errorText = ref('')
let operationId = ''
function begin(action: RecordAction) {
  active.value = action
  form.value = actionFormFields(action, targetOf(action), props.record)
  values.value = Object.fromEntries(form.value.map((item) => [item.field.name, item.initial]))
  errorText.value = ''
  operationId = crypto.randomUUID()
  open.value = true
}
function message(err: unknown): string {
  return err instanceof ConnectError ? err.rawMessage : 'Something went wrong. Try again.'
}
async function run() {
  const action = active.value
  if (!action || busy.value) return
  busy.value = true
  errorText.value = ''
  try {
    const res = await runRecordAction(props.recordType.name, props.record.id, action.key, values.value, operationId)
    const target = targetOf(action)?.label.toLowerCase() ?? 'record'
    toast.success(res.replayed ? `That ${target} was already saved.` : `${action.label} done. The ${target} is saved.`)
    open.value = false
    emit('done', res.record)
  } catch (err) {
    errorText.value = message(err)
    toast.error(errorText.value)
  } finally {
    busy.value = false
  }
}
function options(item: ActionFormField) {
  return (item.field.values ?? []).map((choice) => ({ value: choice.value, label: choice.label }))
}
function inputId(item: ActionFormField) {
  return `record-action-${item.field.name}`
}
</script>
<template>
  <div v-if="shown.length > 0" class="flex flex-wrap items-center gap-2" data-record-actions>
    <ActionButton
      v-for="action in shown"
      :key="action.key"
      kind="secondary"
      :density="density ?? 'section'"
      :label="action.label"
      :icon="(action.icon || 'banknote') as IconName"
      :disabled-reason="reasonFor(action)"
      @press="begin(action)"
    />
  </div>
  <ResponsiveDialog v-model:open="open" :title="active?.label ?? ''" :description="active ? `Adds a ${targetOf(active)?.label.toLowerCase() ?? 'record'} linked to this record.` : ''" :dismissible="!busy">
    <form class="flex flex-col gap-3" @submit.prevent="run">
      <template v-for="item in form" :key="item.field.name">
        <DateField v-if="item.field.type === 'Date'" :id="inputId(item)" v-model="values[item.field.name]" :label="item.label" :optional="!item.field.required" :disabled="busy" />
        <SelectField v-else-if="item.field.type === 'Enum'" :id="inputId(item)" v-model="values[item.field.name]" :label="item.label" :optional="!item.field.required" :options="options(item)" :disabled="busy" />
        <NumberField v-else-if="['Number', 'Currency', 'Money', 'Quantity'].includes(item.field.type)" :id="inputId(item)" v-model="values[item.field.name]" :label="item.label" :optional="!item.field.required" :disabled="busy" />
        <TextField v-else :id="inputId(item)" v-model="values[item.field.name]" :label="item.label" :optional="!item.field.required" :disabled="busy" />
      </template>
      <p v-if="errorText" class="text-destructive text-sm" role="alert">{{ errorText }}</p>
      <button type="submit" class="sr-only" tabindex="-1">{{ active?.label }}</button>
    </form>
    <template #footer>
      <ActionButton kind="quiet" density="row" label="Cancel" icon="x" :disabled-reason="busy ? 'Saving' : null" @press="open = false" />
      <ActionButton kind="primary" density="row" :label="active?.label ?? 'Save'" icon="check" :busy="busy" @press="run" />
    </template>
  </ResponsiveDialog>
</template>
