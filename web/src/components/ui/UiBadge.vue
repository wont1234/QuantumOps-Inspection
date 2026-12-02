<template>
  <span :class="badgeClass">
    <Loader2 v-if="spinning" class="w-3 h-3 motion-spin-slow shrink-0" />
    <span v-else-if="dot" class="relative flex h-2 w-2 shrink-0">
      <span
        v-if="pulse"
        class="motion-pulse absolute inline-flex h-full w-full rounded-full opacity-75"
        :class="dotColorClass"
      />
      <span class="relative inline-flex rounded-full h-2 w-2" :class="dotColorClass" />
    </span>
    <slot />
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { cva, type VariantProps } from 'class-variance-authority'
import { Loader2 } from 'lucide-vue-next'
import { cn } from '@/lib/utils'

const badgeVariants = cva(
  'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium leading-5 whitespace-nowrap',
  {
    variants: {
      variant: {
        neutral: 'bg-slate-50 text-slate-600 border-slate-200',
        primary: 'bg-blue-50 text-blue-700 border-blue-200/80',
        success: 'bg-emerald-50 text-emerald-700 border-emerald-200/80',
        warning: 'bg-amber-50 text-amber-700 border-amber-200/80',
        danger: 'bg-rose-50 text-rose-700 border-rose-200/80',
        info: 'bg-sky-50 text-sky-700 border-sky-200/80'
      }
    },
    defaultVariants: {
      variant: 'neutral'
    }
  }
)

type BadgeVariant = VariantProps<typeof badgeVariants>['variant']

const props = withDefaults(
  defineProps<{
    variant?: BadgeVariant
    dot?: boolean
    pulse?: boolean
    spinning?: boolean
    class?: string
  }>(),
  {
    variant: 'neutral',
    dot: false,
    pulse: false,
    spinning: false,
    class: ''
  }
)

const dotColorMap: Record<NonNullable<BadgeVariant>, string> = {
  neutral: 'bg-slate-400',
  primary: 'bg-blue-500',
  success: 'bg-emerald-500',
  warning: 'bg-amber-500',
  danger: 'bg-rose-500',
  info: 'bg-sky-500'
}

const dotColorClass = computed(() => dotColorMap[props.variant || 'neutral'])
const badgeClass = computed(() => cn(badgeVariants({ variant: props.variant }), props.class))
</script>
