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
  'motion-press inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-[6px] text-[13px] font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-1 disabled:pointer-events-none disabled:opacity-45 cursor-pointer select-none',
  {
    variants: {
      variant: {
        primary: 'bg-zinc-900 text-white shadow-[var(--shadow-xs)] hover:bg-zinc-800 active:bg-zinc-950',
        default: 'bg-zinc-900 text-white shadow-[var(--shadow-xs)] hover:bg-zinc-800',
        secondary: 'bg-zinc-100 text-zinc-700 hover:bg-zinc-200/80 hover:text-zinc-900',
        outline: 'bg-white text-zinc-700 border border-zinc-200 shadow-[var(--shadow-xs)] hover:bg-zinc-50 hover:border-zinc-300 hover:text-zinc-900',
        ghost: 'text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900',
        soft: 'bg-zinc-100 text-zinc-900 border border-zinc-200 hover:bg-zinc-200/70',
        destructive: 'bg-rose-600 text-white shadow-[var(--shadow-xs)] hover:bg-rose-700'
      },
      size: {
        sm: 'h-7 px-2.5 text-xs rounded-[6px]',
        md: 'h-8 px-3 rounded-[6px]',
        lg: 'h-9 px-4 text-[13.5px] rounded-[6px]',
        icon: 'h-7 w-7 p-0 rounded-[6px]'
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
