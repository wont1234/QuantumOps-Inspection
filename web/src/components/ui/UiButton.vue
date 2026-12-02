<template>
  <button
    :type="type"
    :disabled="isDisabled"
    :title="effectiveTitle"
    :class="buttonClass"
    @click="handleClick"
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
import { isReadonlyUser } from '@/utils/readonly'

const buttonVariants = cva(
  'motion-press inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-lg text-[13.5px] font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-500/30 disabled:pointer-events-none disabled:opacity-50 cursor-pointer select-none',
  {
    variants: {
      variant: {
        primary: 'bg-blue-600 text-white shadow-[var(--shadow-xs)] hover:bg-blue-700 hover:shadow-[var(--shadow-sm)] active:bg-blue-800',
        default: 'bg-slate-900 text-white shadow-[var(--shadow-xs)] hover:bg-slate-800 hover:shadow-[var(--shadow-sm)]',
        secondary: 'bg-slate-100 text-slate-700 hover:bg-slate-200/80 hover:text-slate-900',
        outline: 'bg-white text-slate-700 border border-slate-200 shadow-[var(--shadow-xs)] hover:bg-slate-50 hover:border-slate-300 hover:text-slate-900 hover:shadow-[var(--shadow-sm)]',
        ghost: 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
        soft: 'bg-blue-50 text-blue-700 border border-blue-200/70 hover:bg-blue-100/80',
        destructive: 'bg-rose-600 text-white shadow-[var(--shadow-xs)] hover:bg-rose-700 hover:shadow-[var(--shadow-sm)]'
      },
      size: {
        sm: 'h-8 px-3 text-xs rounded-lg',
        md: 'h-9 px-3.5 rounded-lg',
        lg: 'h-10 px-4 text-sm rounded-lg',
        icon: 'h-8 w-8 p-0 rounded-lg'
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
    readonly?: boolean
    readonlyReason?: string
    title?: string
    class?: string
  }>(),
  {
    variant: 'outline',
    size: 'md',
    type: 'button',
    disabled: false,
    loading: false,
    readonly: false,
    readonlyReason: '当前账号为只读权限，无法执行写操作',
    title: '',
    class: ''
  }
)

const emit = defineEmits<{
  (e: 'click', event: MouseEvent): void
}>()

const isReadonlyBlocked = computed(() => props.readonly || (props.variant === 'destructive' && isReadonlyUser()))
const isDisabled = computed(() => props.disabled || props.loading || isReadonlyBlocked.value)

const effectiveTitle = computed(() => {
  if (isReadonlyBlocked.value) return props.readonlyReason
  return props.title || undefined
})

const buttonClass = computed(() =>
  cn(
    buttonVariants({ variant: props.variant, size: props.size }),
    isReadonlyBlocked.value && 'opshub-readonly-disabled',
    props.class
  )
)

const handleClick = (event: MouseEvent) => {
  if (isDisabled.value) {
    event.preventDefault()
    event.stopPropagation()
    return
  }
  emit('click', event)
}
</script>
