// ScopeChip is the one control for the view scope (ADR-0036 amended by
// ADR-0040, both Proposed). From 640 px it is a labelled pill in the header
// left of the bell, "{Label}: All" or the chosen Record, that opens a popover
// with search, the last three picks and All. Below 640 px it is a 40 px
// "Viewing" strip under the header that opens a bottom sheet. While a record
// hub is open the chip stays usable and shows a lock cue: the hub is that
// Record's page, and picking another Record opens its hub, All goes to the
// list. It renders nothing when the Workspace has no scope type.
<script setup lang="ts">
import { computed } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { Check, ChevronsUpDown, Layers, Lock } from '@/icons'
import BottomDrawer from '@/components/BottomDrawer.vue'
import { useViewScope } from '@/composables/useViewScope'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { chipPhrases } from './scopeChipText'
const scope = useViewScope()
const wide = useMediaQuery('(min-width: 640px)')
const open = scope.pickerOpen
const text = computed(() => chipPhrases(scope.typeLabel.value, scope.selected.value?.label ?? '', scope.hubActive.value))
const others = computed(() => {
  const recent = new Set(scope.recentChoices.value.map((choice) => choice.id))
  return scope.choices.value.filter((choice) => !recent.has(choice.id))
})
function pick(id: string) {
  open.value = false
  scope.select(id)
}
</script>
<template>
  <template v-if="scope.scopeTypeKey.value">
    <Popover v-if="wide" v-model:open="open">
      <PopoverTrigger as-child>
        <button
          type="button"
          data-scope-chip
          class="hover:bg-accent focus-visible:outline-ring flex h-8 max-w-64 shrink-0 items-center gap-1.5 rounded-pill border border-(--control-edge) px-3 outline-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid"
          :aria-label="text.aria"
          :title="text.hint"
        >
          <component :is="scope.hubActive.value ? Lock : Layers" class="text-muted-foreground size-3.5 shrink-0" aria-hidden="true" />
          <span class="min-w-0 truncate text-xs"><span class="text-muted-foreground">{{ text.type }}:</span> <span class="font-medium">{{ text.value }}</span></span>
          <ChevronsUpDown class="text-muted-foreground size-3.5 shrink-0" aria-hidden="true" />
        </button>
      </PopoverTrigger>
      <PopoverContent align="end" class="w-72 p-0">
        <Command>
          <CommandInput :placeholder="text.search" />
          <CommandList>
            <CommandEmpty>{{ text.none }}</CommandEmpty>
            <CommandGroup>
              <CommandItem value="all everything" @select="pick('')">
                <span class="min-w-0 flex-1 truncate">{{ text.all }}</span>
                <Check v-if="scope.selectedId.value === ''" class="size-4" aria-hidden="true" />
              </CommandItem>
            </CommandGroup>
            <CommandGroup v-if="scope.recentChoices.value.length > 0" heading="Recent">
              <CommandItem v-for="choice in scope.recentChoices.value" :key="choice.id" :value="`recent ${choice.label} ${choice.id}`" @select="pick(choice.id)">
                <span class="min-w-0 flex-1 truncate">{{ choice.label }}</span>
                <Check v-if="choice.id === scope.selectedId.value" class="size-4" aria-hidden="true" />
              </CommandItem>
            </CommandGroup>
            <CommandGroup v-if="others.length > 0" :heading="text.plural">
              <CommandItem v-for="choice in others" :key="choice.id" :value="`${choice.label} ${choice.id}`" @select="pick(choice.id)">
                <span class="min-w-0 flex-1 truncate">{{ choice.label }}</span>
                <Check v-if="choice.id === scope.selectedId.value" class="size-4" aria-hidden="true" />
              </CommandItem>
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
    <template v-else>
      <button
        type="button"
        data-scope-strip
        class="bg-background focus-visible:outline-ring flex h-10 w-full shrink-0 items-center gap-2 border-b px-3 text-left outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid"
        :aria-label="text.aria"
        @click="open = true"
      >
        <component :is="scope.hubActive.value ? Lock : Layers" class="text-muted-foreground size-4 shrink-0" aria-hidden="true" />
        <span class="text-muted-foreground shrink-0 text-xs">{{ text.viewing }}</span>
        <span class="min-w-0 flex-1 truncate text-xs font-medium">{{ text.value }}</span>
        <ChevronsUpDown class="text-muted-foreground size-4 shrink-0" aria-hidden="true" />
      </button>
      <BottomDrawer v-model:open="open" :title="text.viewing">
        <div class="drawer-menu" role="menu" :aria-label="text.viewing">
          <button type="button" role="menuitemradio" :aria-checked="scope.selectedId.value === ''" @click="pick('')">
            <span>{{ text.all }}</span>
          </button>
          <button v-for="choice in [...scope.recentChoices.value, ...others]" :key="choice.id" type="button" role="menuitemradio" :aria-checked="choice.id === scope.selectedId.value" @click="pick(choice.id)">
            <span>{{ choice.label }}</span>
          </button>
        </div>
      </BottomDrawer>
    </template>
  </template>
</template>
