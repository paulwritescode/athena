<script setup lang="ts">
// The label a Record Type carries ("Chickens", "Cows"): type a new one or pick
// one the Workspace already uses. The sidebar groups Record Types by it.
import { computed, useId } from 'vue'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { existingLabels } from './groupLabels'
import type { RecordType } from '@/types'

const props = defineProps<{ recordTypes: RecordType[]; disabled?: boolean }>()
const model = defineModel<string>({ default: '' })
const id = useId()
const choices = computed(() => existingLabels(props.recordTypes))
</script>
<template>
  <div class="space-y-1.5">
    <Label :for="id" class="text-sm font-medium">Label <span class="text-muted-foreground font-normal">(optional)</span></Label>
    <Input :id="id" v-model="model" :list="`${id}-list`" maxlength="40" placeholder="Chickens, Cows, Front desk…" autocomplete="off" :disabled="disabled" />
    <datalist :id="`${id}-list`">
      <option v-for="choice in choices" :key="choice" :value="choice" />
    </datalist>
    <p class="text-muted-foreground text-xs">Groups it in the sidebar with everything that shares the label. Pick one you already use, or type a new one.</p>
  </div>
</template>
