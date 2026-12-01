// ScopeFilterChip tells a page whether the chosen view scope narrows it. It
// shows only while a Record is chosen: "Showing {label} only" when the page's
// list reaches it, "Not narrowed by {label}: showing all N" when it does not.
// Pressing it opens the header chip's picker.
<script setup lang="ts">
import { computed } from 'vue'
import { Layers } from '@/icons'
import { useViewScope } from '@/composables/useViewScope'
import { filterChipText } from './scopeChipText'
const props = defineProps<{ shared?: boolean; total?: number | null }>()
const scope = useViewScope()
const text = computed(() => filterChipText(scope.typeLabel.value, scope.selected.value?.label ?? '', props.shared === true, props.total ?? null))
</script>
<template>
  <button
    v-if="text"
    type="button"
    data-scope-filter
    class="text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-ring inline-flex h-7 max-w-full items-center gap-1.5 rounded-pill border px-2.5 outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid"
    :aria-label="`${text}. Change what you are viewing.`"
    @click="scope.pickerOpen.value = true"
  >
    <Layers class="size-3.5 shrink-0" aria-hidden="true" />
    <span class="min-w-0 truncate text-xs">{{ text }}</span>
  </button>
</template>
