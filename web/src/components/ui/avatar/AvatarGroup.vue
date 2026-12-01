<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from 'cn'

const props = defineProps<{
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    data-slot="avatar-group"
    :class="cn(
      'group/avatar-group flex -space-x-2 *:data-[slot=avatar]:outline-2 *:data-[slot=avatar]:outline-solid *:data-[slot=avatar]:outline-background',
      props.class,
    )"
  >
    <slot />
  </div>
</template>
