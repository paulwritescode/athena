<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { useVModel } from '@vueuse/core'
import { cn } from 'cn'

const props = defineProps<{
  class?: HTMLAttributes['class']
  defaultValue?: string | number
  modelValue?: string | number
}>()

const emits = defineEmits<{
  (e: 'update:modelValue', payload: string | number): void
}>()

const modelValue = useVModel(props, 'modelValue', emits, {
  passive: true,
  defaultValue: props.defaultValue,
})
</script>

<template>
  <textarea
    v-model="modelValue"
    data-slot="textarea"
    :class="cn('bg-secondary border-border hover:border-border-strong focus-visible:border-border-strong focus-visible:outline-ring aria-invalid:outline-destructive aria-invalid:border-destructive dark:aria-invalid:border-destructive/50 resize-none rounded-control border px-3 py-3 text-base transition-[color,box-shadow,background-color] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-solid aria-invalid:outline-2 aria-invalid:outline-solid md:text-sm flex field-sizing-content min-h-16 w-full outline-none placeholder:text-placeholder disabled:cursor-not-allowed disabled:opacity-50', props.class)"
  />
</template>
