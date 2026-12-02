<template>
  <div class="relative inline-flex items-center rounded-[6px] bg-zinc-100 p-0.5 border border-zinc-200">
    <!-- Spring-sliding active pill -->
    <span
      class="pointer-events-none absolute top-0.5 bottom-0.5 rounded-[4px] bg-white shadow-[var(--shadow-xs)] transition-all"
      :style="{
        left: `${thumb.left}px`,
        width: `${thumb.width}px`,
        transitionDuration: 'var(--dur-slow)',
        transitionTimingFunction: 'var(--ease-spring)'
      }"
    />
    <button
      v-for="opt in options"
      :key="String(opt.value)"
      :ref="(el) => setBtnRef(String(opt.value), el)"
      type="button"
      class="relative z-10 inline-flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium rounded-[4px] transition-colors cursor-pointer border-0 bg-transparent whitespace-nowrap focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
      :class="opt.value === modelValue ? 'text-zinc-900 font-semibold' : 'text-zinc-500 hover:text-zinc-900'"
      @click="select(opt.value)"
    >
      <span>{{ opt.label }}</span>
      <span
        v-if="opt.count !== undefined"
        class="text-[11px] tabular-nums px-1.5 rounded-[4px]"
        :class="opt.value === modelValue ? 'bg-zinc-100 text-zinc-900' : 'bg-zinc-200/70 text-zinc-600'"
      >
        {{ opt.count }}
      </span>
    </button>
  </div>
</template>

<script setup lang="ts" generic="T extends string | number">
import { nextTick, onMounted, reactive, watch, type ComponentPublicInstance } from 'vue'

export interface UiSegmentOption<V = string> {
  label: string
  value: V
  count?: number
}

const props = defineProps<{
  modelValue: T
  options: UiSegmentOption<T>[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: T): void
}>()

const btnMap = new Map<string, HTMLElement>()
const thumb = reactive({ left: 4, width: 0 })

const setBtnRef = (key: string, el: Element | ComponentPublicInstance | null) => {
  if (el instanceof HTMLElement) {
    btnMap.set(key, el)
  } else {
    btnMap.delete(key)
  }
}

const syncThumb = async () => {
  await nextTick()
  const el = btnMap.get(String(props.modelValue))
  if (!el) return
  thumb.left = el.offsetLeft
  thumb.width = el.offsetWidth
}

const select = (value: T) => {
  emit('update:modelValue', value)
}

watch(() => props.modelValue, () => {
  void syncThumb()
})

watch(() => props.options, () => {
  void syncThumb()
}, { deep: true })

onMounted(() => {
  void syncThumb()
})
</script>
