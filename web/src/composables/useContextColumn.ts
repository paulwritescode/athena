import { computed, ref } from 'vue'
import { useMediaQuery } from '@vueuse/core'

// The right context column (docs/design/athena-desk-philosophy.md). The shell
// owns one host element; a page declares what belongs in it with
// ContextPanel. The column exists only while at least one panel is mounted,
// and only from 1280 px: below that the page keeps its own sheet or drawer.
// State is module-level so the shell and any page see the same column.
const host = ref<HTMLElement | null>(null)
const panels = ref(0)
const wideClaims = ref(0)
const wideQuery = useMediaQuery('(min-width: 1280px)')

export const contextColumnWidth = 'var(--context-column-width)'

export function useContextColumn() {
  return {
    host,
    // True when the viewport can hold the column beside the work.
    wide: wideQuery,
    // A panel can render into the column right now.
    available: computed(() => wideQuery.value && host.value !== null),
    // The column takes space only while a page has something to show.
    open: computed(() => wideQuery.value && panels.value > 0),
    // A wide panel (a table beside a form) asks for a roomier column.
    widened: computed(() => wideClaims.value > 0),
    setHost(el: HTMLElement | null) { host.value = el },
    claim(wide = false) {
      panels.value += 1
      if (wide) wideClaims.value += 1
      let done = false
      return () => {
        if (done) return
        done = true
        panels.value = Math.max(0, panels.value - 1)
        if (wide) wideClaims.value = Math.max(0, wideClaims.value - 1)
      }
    },
  }
}

// Test seam: restore the module state between tests.
export function resetContextColumn() {
  host.value = null
  panels.value = 0
  wideClaims.value = 0
}
