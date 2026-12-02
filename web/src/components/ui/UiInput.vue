<template>
  <div class="w-full">
    <div
      class="flex items-center gap-2 rounded-lg border bg-white px-3 transition-all duration-150"
      :class="[
        sizeClass,
        error
          ? 'border-rose-400 focus-within:ring-2 focus-within:ring-rose-500/15'
          : 'border-slate-200 hover:border-slate-300 focus-within:border-blue-600 focus-within:ring-3 focus-within:ring-blue-600/12',
        disabled && 'bg-slate-50 opacity-60 cursor-not-allowed'
      ]"
    >
      <span v-if="$slots.prefix" class="text-slate-400 inline-flex items-center shrink-0">
        <slot name="prefix" />
      </span>

      <input
        :value="modelValue"
        :type="type"
        :placeholder="placeholder"
        :disabled="disabled"
        :readonly="readonly"
        class="w-full min-w-0 bg-transparent text-slate-900 placeholder:text-slate-400 outline-none border-none text-[13.5px]"
        @input="handleInput"
        @keydown.enter="$emit('enter')"
      />

      <button
        v-if="clearable && modelValue && !disabled"
        type="button"
        class="text-slate-400 hover:text-slate-600 inline-flex items-center justify-center rounded p-0.5 hover:bg-slate-100 cursor-pointer border-0 bg-transparent shrink-0"
        title="清空"
        @click="handleClear"
      >
        <X class="w-3.5 h-3.5" />
      </button>

      <span v-if="$slots.suffix" class="text-slate-400 inline-flex items-center shrink-0">
        <slot name="suffix" />
      </span>
    </div>
    <p v-if="error" class="mt-1 mb-0 text-xs text-rose-600">{{ error }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { X } from 'lucide-vue-next'

const props = withDefaults(
  defineProps<{
    modelValue: string
    placeholder?: string
    type?: 'text' | 'password' | 'search' | 'number'
    size?: 'sm' | 'md' | 'lg'
    clearable?: boolean
    disabled?: boolean
    readonly?: boolean
    error?: string
  }>(),
  {
    placeholder: '',
    type: 'text',
    size: 'md',
    clearable: false,
    disabled: false,
    readonly: false,
    error: ''
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'clear'): void
  (e: 'enter'): void
}>()

const sizeClass = computed(() => {
  if (props.size === 'sm') return 'h-8'
  if (props.size === 'lg') return 'h-10'
  return 'h-9'
})

const handleInput = (event: Event) => {
  const target = event.target as HTMLInputElement
  emit('update:modelValue', target.value)
}

const handleClear = () => {
  emit('update:modelValue', '')
  emit('clear')
}
</script>
