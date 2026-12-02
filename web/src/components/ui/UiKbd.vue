<template>
  <kbd
    :class="cn(
      'inline-flex items-center justify-center rounded border border-slate-200/90 bg-slate-100/90 px-1.5 py-0.5 font-mono text-[11px] font-medium leading-none text-slate-500',
      props.class
    )"
  >
    <slot />
  </kbd>
</template>

<script setup lang="ts">
import { cn } from '@/lib/utils'

const props = defineProps<{
  class?: string
}>()
</script>
