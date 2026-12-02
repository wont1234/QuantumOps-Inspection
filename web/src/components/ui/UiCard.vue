<template>
  <div :class="cardClass">
    <slot />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    padding?: 'none' | 'sm' | 'md' | 'lg'
    hoverable?: boolean
    class?: string
  }>(),
  {
    padding: 'md',
    hoverable: false,
    class: ''
  }
)

const paddingMap: Record<'none' | 'sm' | 'md' | 'lg', string> = {
  none: '',
  sm: 'p-4',
  md: 'p-5',
  lg: 'p-6'
}

const cardClass = computed(() =>
  cn(
    'bg-white border border-slate-200/90 rounded-xl shadow-[0_1px_2px_rgba(15,23,42,0.04)]',
    props.hoverable && 'transition-all duration-150 hover:border-slate-300 hover:shadow-[0_6px_18px_rgba(15,23,42,0.06)]',
    paddingMap[props.padding],
    props.class
  )
)
</script>
