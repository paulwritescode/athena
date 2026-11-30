<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue'
import { useContextColumn } from '@/composables/useContextColumn'

// A page's claim on the right context column. Content shows only where the
// column fits (1280 px and up); narrower screens keep the page's own sheet or
// drawer. The panel is one floating column, true white, whose sections are
// divided by hairlines, and it enters with a short fade and slide (docs/design/athena-context-column.md,
// Motion). The title names the panel for assistive tech.
const props = defineProps<{ title: string; wide?: boolean }>()
const column = useContextColumn()
let release: (() => void) | null = null
watch(column.available, (ok) => {
  if (ok && !release) release = column.claim(props.wide)
  if (!ok && release) { release(); release = null }
}, { immediate: true })
onBeforeUnmount(() => { release?.(); release = null })
</script>
<template>
  <Teleport v-if="column.available.value && column.host.value" :to="column.host.value">
    <Transition name="context-panel" appear>
      <section
        data-context-panel
        :aria-label="props.title"
        class="bg-card flex min-h-0 flex-1 flex-col overflow-hidden rounded-2xl border shadow-(--context-card-shadow)"
      >
        <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
          <slot />
        </div>
      </section>
    </Transition>
  </Teleport>
</template>
