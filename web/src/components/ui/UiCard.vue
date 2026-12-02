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
    glass?: boolean
    class?: string
  }>(),
  {
    padding: 'md',
    hoverable: false,
    glass: false,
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
    props.glass ? 'mat-glass rounded-xl' : 'mat-surface-card',
    props.hoverable && 'mat-surface-card-hover motion-lift',
    paddingMap[props.padding],
    props.class
  )
)
</script>
