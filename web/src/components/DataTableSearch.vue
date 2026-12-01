// Search input for the shared table (F2): the box shows every keystroke at
// once while the table hears about it after a pause; clearing applies at
// once. The caller owns the value (it shapes the query) through v-model.
<script setup lang="ts">
import { computed, onUnmounted, ref, useId, watch } from 'vue'
import { Search, X } from '@/icons'
import { Input } from '@/components/ui/input'
import { gloss } from '@/copy/glossary'
import { SEARCH_DEBOUNCE_MS, suggestValues } from './dataTableSearch'

const props = withDefaults(defineProps<{
  modelValue?: string
  placeholder?: string
  debounceMs?: number
  // Values on screen the box can complete: prefix matches first, then substring.
  suggestions?: string[]
}>(), { modelValue: '', placeholder: '', debounceMs: SEARCH_DEBOUNCE_MS, suggestions: () => [] })
const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const text = ref(props.modelValue)
let timer: ReturnType<typeof setTimeout> | undefined
onUnmounted(() => clearTimeout(timer))
// The caller's value wins (clearing elsewhere, switching lists): it cancels
// a pending burst and shows at once.
watch(() => props.modelValue, (value) => {
  clearTimeout(timer)
  text.value = value
})
const listId = useId()
const focused = ref(false)
const active = ref(-1)
const matches = computed(() => (focused.value ? suggestValues(props.suggestions, text.value) : []))
const open = computed(() => matches.value.length > 0)
function pick(value: string) {
  clearTimeout(timer)
  text.value = value
  active.value = -1
  emit('update:modelValue', value)
}
function onKeydown(event: KeyboardEvent) {
  if (!open.value) return
  const last = matches.value.length - 1
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    active.value = active.value >= last ? 0 : active.value + 1
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    active.value = active.value <= 0 ? last : active.value - 1
  } else if (event.key === 'Enter' && active.value >= 0) {
    event.preventDefault()
    pick(matches.value[active.value] ?? text.value)
  } else if (event.key === 'Escape') {
    focused.value = false
  }
}
function onInput(value: string | number) {
  text.value = String(value)
  active.value = -1
  focused.value = true
  clearTimeout(timer)
  timer = setTimeout(() => emit('update:modelValue', text.value), props.debounceMs)
}
function clear() {
  clearTimeout(timer)
  text.value = ''
  emit('update:modelValue', '')
}
</script>

<template>
  <div class="relative w-full min-w-40 flex-1 sm:max-w-[480px]">
    <Search class="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2" aria-hidden="true" />
    <Input
      :model-value="text"
      type="text"
      role="combobox"
      :aria-expanded="open"
      :aria-controls="listId"
      aria-autocomplete="list"
      :aria-activedescendant="active >= 0 ? `${listId}-${active}` : undefined"
      :placeholder="placeholder"
      :aria-label="placeholder"
      class="pr-8! pl-9!"
      @update:model-value="onInput"
      @focus="focused = true"
      @blur="focused = false"
      @keydown="onKeydown"
    />
    <ul v-if="open" :id="listId" role="listbox" class="bg-popover text-popover-foreground absolute top-full right-0 left-0 z-50 mt-1 grid gap-0.5 rounded-control border p-1">
      <li
        v-for="(match, index) in matches"
        :id="`${listId}-${index}`"
        :key="match"
        role="option"
        :aria-selected="index === active"
        class="hover:bg-muted aria-selected:bg-muted cursor-pointer truncate rounded-badge px-2 py-1.5 text-sm"
        @mousedown.prevent="pick(match)"
      >{{ match }}</li>
    </ul>
    <button
      v-if="text"
      type="button"
      :aria-label="gloss('clearSearch').label"
      class="text-muted-foreground hover:text-foreground absolute top-1/2 right-2 grid size-6 -translate-y-1/2 place-items-center rounded-pill outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid focus-visible:outline-ring"
      @click="clear"
    >
      <X class="size-3.5" aria-hidden="true" />
    </button>
  </div>
</template>
