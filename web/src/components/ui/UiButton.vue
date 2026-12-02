<template>
  <button
    :type="type"
    :disabled="disabled || loading"
    :class="buttonClass"
  >
    <Loader2 v-if="loading" class="w-4 h-4 animate-spin shrink-0" />
    <slot />
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { cva, type VariantProps } from 'class-variance-authority'
import { Loader2 } from 'lucide-vue-next'
import { cn } from '@/lib/utils'

const buttonVariants = cva(
  'inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-lg text-[13.5px] font-medium transition-all duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-500/30 disabled:pointer-events-none disabled:opacity-50 cursor-pointer select-none',
  {
    variants: {
      variant: {
        primary: 'bg-blue-600 text-white shadow-[0_1px_2px_rgba(37,99,235,0.28)] hover:bg-blue-700 active:bg-blue-800',
        default: 'bg-slate-900 text-white shadow-[0_1px_2px_rgba(15,23,42,0.18)] hover:bg-slate-800',
        secondary: 'bg-slate-100 text-slate-700 hover:bg-slate-200/80 hover:text-slate-900',
        outline: 'bg-white text-slate-700 border border-slate-200 shadow-[0_1px_2px_rgba(15,23,42,0.03)] hover:bg-slate-50 hover:border-slate-300 hover:text-slate-900',
        ghost: 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
        soft: 'bg-blue-50 text-blue-700 border border-blue-200/70 hover:bg-blue-100/80',
        destructive: 'bg-rose-600 text-white shadow-xs hover:bg-rose-700'
      },
      size: {
        sm: 'h-8 px-3 text-xs rounded-md',
        md: 'h-9 px-3.5',
        lg: 'h-10 px-4 text-sm',
        icon: 'h-8 w-8 p-0'
      }
    },
    defaultVariants: {
      variant: 'outline',
      size: 'md'
    }
  }
)

type ButtonVariantProps = VariantProps<typeof buttonVariants>

const props = withDefaults(
  defineProps<{
    variant?: ButtonVariantProps['variant']
    size?: ButtonVariantProps['size']
    type?: 'button' | 'submit' | 'reset'
    disabled?: boolean
    loading?: boolean
    class?: string
  }>(),
  {
    variant: 'outline',
    size: 'md',
    type: 'button',
    disabled: false,
    loading: false,
    class: ''
  }
)

const buttonClass = computed(() =>
  cn(buttonVariants({ variant: props.variant, size: props.size }), props.class)
)
</script>
