// DetailSheet shows one object beside the work. From 1280 px it is a card in the
// right context column (docs/design/athena-context-column.md), so the list stays
// in view; wide sheets ask the column for more room. From 640 px up to that it is
// the right sheet of design-system section 16 (480 px, 640 px wide) with a dim
// overlay; on phones it is a vaul bottom drawer with swipe to close. Each has a
// header with title, status and close, a scrolling body and a footer for the
// section 14 action groups.
<script setup lang="ts">
import { computed, onUnmounted, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { X } from '@/icons'
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import ContextPanel from '@/components/shell/ContextPanel.vue'
import { useContextColumn } from '@/composables/useContextColumn'
import BottomDrawer from './BottomDrawer.vue'
import { claimOverlayTier, registerSheet } from './overlayPresence'
const props = defineProps<{ title: string; description?: string; wide?: boolean }>()
const open = defineModel<boolean>('open', { required: true })
// Phones get a bottom sheet; larger screens get the column or the right sheet.
const isPhone = useMediaQuery('(max-width: 639px)')
const column = useContextColumn()
const inColumn = computed(() => !isPhone.value && column.available.value)
// While open, toasts move beside the sheet (§17); the media query owns phones.
let releaseToasts: (() => void) | undefined
watch(open, (isOpen) => {
  releaseToasts?.()
  releaseToasts = undefined
  if (isOpen) releaseToasts = registerSheet(props.wide ?? false)
}, { immediate: true })
// The right-sheet half claims a stacking tier; the column has no overlay and
// the phone half is a BottomDrawer that claims itself. Watching the breakpoint
// too keeps the count right when a resize swaps halves mid-open.
let releaseTier: (() => void) | undefined
watch([open, isPhone, inColumn], ([isOpen, phone, columnMode]) => {
  releaseTier?.()
  releaseTier = undefined
  if (isOpen && !phone && !columnMode) releaseTier = claimOverlayTier().release
}, { immediate: true })
onUnmounted(() => {
  releaseToasts?.()
  releaseToasts = undefined
  releaseTier?.()
  releaseTier = undefined
})
</script>
<template>
  <ContextPanel v-if="open && inColumn" :title="title" :wide="wide">
    <section class="flex min-h-full flex-col" data-detail-sheet @keydown.esc="open = false">
      <header class="bg-card sticky top-0 z-10 flex items-start gap-2 border-b py-2 pr-1.5 pl-3">
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="text-sm font-semibold [overflow-wrap:anywhere]">{{ title }}</h3>
            <slot name="status" />
          </div>
          <slot name="subtitle" />
          <p v-if="description" class="text-muted-foreground mt-0.5 text-xs">{{ description }}</p>
        </div>
        <button class="text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-ring flex size-6 shrink-0 items-center justify-center rounded-control outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid" aria-label="Close" @click="open = false">
          <X class="size-3.5" aria-hidden="true" />
        </button>
      </header>
      <div class="overlay-stack flex-1 p-3">
        <slot />
      </div>
      <footer v-if="$slots.footer" class="bg-card sticky bottom-0 flex flex-wrap items-center justify-end gap-2 border-t p-3">
        <slot name="footer" />
      </footer>
    </section>
  </ContextPanel>
  <Sheet v-else-if="!isPhone" v-model:open="open">
    <SheetContent
      side="right"
      :class="[
        'px-4',
        'sm:max-w-[calc(100vw-2rem)]',
        // Same variant stack as the sheet base
        // (data-[side=right]:w-3/4, data-[side=right]:sm:max-w-sm) so the
        // merge keeps these widths.
        wide
          ? 'data-[side=right]:w-[640px] data-[side=right]:sm:max-w-[640px]'
          : 'data-[side=right]:w-[480px] data-[side=right]:sm:max-w-[480px]',
      ]"
    >
      <SheetHeader class="px-0 pr-10 text-left">
        <div class="flex flex-wrap items-center gap-2">
          <SheetTitle>{{ title }}</SheetTitle>
          <slot name="status" />
        </div>
        <slot name="subtitle" />
        <SheetDescription v-if="description">{{ description }}</SheetDescription>
      </SheetHeader>
      <div class="overlay-stack min-h-0 flex-1 overflow-y-auto py-4">
        <slot />
      </div>
      <SheetFooter v-if="$slots.footer" class="px-0">
        <slot name="footer" />
      </SheetFooter>
    </SheetContent>
  </Sheet>
  <BottomDrawer v-else v-model:open="open" :title="title" :description="description">
    <template #status>
      <slot name="status" />
    </template>
    <template #subtitle>
      <slot name="subtitle" />
    </template>
    <slot />
    <template v-if="$slots.footer" #footer>
      <slot name="footer" />
    </template>
  </BottomDrawer>
</template>
