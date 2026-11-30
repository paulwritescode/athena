<script setup lang="ts">
// The seam between the sidebar and the canvas, as a handle. Hovering it shows a
// grip and a label ("Collapse sidebar"); one click collapses or expands; a drag
// toward the sidebar collapses it and a drag away opens it. The top bar's panel
// button and Ctrl or Cmd+B do the same.
import { ref } from 'vue'
import { GripVertical } from '@/icons'

const props = defineProps<{ expanded: boolean }>()
const emit = defineEmits<{ toggle: [] }>()
const DRAG_PX = 40
let startX = 0
let dragged = false
const dragging = ref(false)
function down(event: PointerEvent) {
  startX = event.clientX
  dragged = false
  dragging.value = true
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
}
function move(event: PointerEvent) {
  if (!dragging.value || dragged) return
  const dx = event.clientX - startX
  // Dragging toward the sidebar closes it; away from it opens it.
  if ((props.expanded && dx < -DRAG_PX) || (!props.expanded && dx > DRAG_PX)) {
    dragged = true
    emit('toggle')
  }
}
function up(event: PointerEvent) {
  dragging.value = false
  const target = event.currentTarget as HTMLElement
  if (target.hasPointerCapture(event.pointerId)) target.releasePointerCapture(event.pointerId)
}
function click() {
  // A drag already toggled; a plain click toggles once.
  if (dragged) { dragged = false; return }
  emit('toggle')
}
</script>
<template>
  <button
    type="button"
    data-sidebar-edge
    :aria-label="expanded ? 'Collapse sidebar' : 'Expand sidebar'"
    :tabindex="-1"
    class="group/edge absolute inset-y-0 right-0 z-20 hidden w-4 translate-x-1/2 touch-none cursor-col-resize items-center justify-center outline-none min-[640px]:flex"
    @pointerdown="down"
    @pointermove="move"
    @pointerup="up"
    @pointercancel="up"
    @click="click"
  >
    <span class="absolute inset-y-0 left-1/2 w-px -translate-x-1/2 bg-transparent transition-colors duration-(--duration-base) group-hover/edge:bg-foreground/15" aria-hidden="true" />
    <span class="bg-card text-muted-foreground pointer-events-none relative flex h-8 w-3.5 items-center justify-center rounded-full border opacity-0 shadow-sm transition-opacity duration-(--duration-base) group-hover/edge:opacity-100" aria-hidden="true">
      <GripVertical class="size-3" />
    </span>
    <span class="bg-foreground text-background pointer-events-none absolute top-1/2 left-5 -translate-y-1/2 translate-x-1 rounded-md px-2 py-1 text-xs whitespace-nowrap opacity-0 transition-[opacity,transform] delay-300 duration-(--duration-base) ease-(--ease-out) group-hover/edge:translate-x-0 group-hover/edge:opacity-100" aria-hidden="true">
      {{ expanded ? 'Collapse sidebar' : 'Expand sidebar' }}
      <span class="text-background/60 ml-1">Drag or click</span>
    </span>
  </button>
</template>
