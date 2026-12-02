<template>
  <div class="relative border-b border-slate-200 overflow-x-auto no-scrollbar">
    <div ref="trackRef" class="relative inline-flex items-center gap-1 min-w-full">
      <button
        v-for="tab in items"
        :key="tab.key"
        :ref="(el) => setTabRef(tab.key, el)"
        type="button"
        :disabled="tab.disabled"
        class="relative inline-flex items-center gap-1.5 px-3 py-2 text-[12.5px] font-medium whitespace-nowrap transition-colors cursor-pointer disabled:opacity-45 disabled:cursor-not-allowed border-0 bg-transparent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
        :class="
          tab.key === modelValue
            ? 'text-zinc-900 font-semibold'
            : 'text-zinc-500 hover:text-zinc-900'
        "
        @click="!tab.disabled && selectTab(tab.key)"
      >
        <component v-if="tab.icon" :is="tab.icon" class="w-3.5 h-3.5 shrink-0" />
        <span>{{ tab.label }}</span>
        <span
          v-if="tab.badge !== undefined"
          class="inline-flex items-center justify-center min-w-[18px] h-4 px-1.5 rounded-[4px] text-[11px] font-semibold tabular-nums"
          :class="
            tab.key === modelValue
              ? 'bg-zinc-900 text-white'
              : 'bg-zinc-100 text-zinc-600'
          "
        >
          {{ tab.badge }}
        </span>
      </button>

      <!-- Spring-animated 2px indicator bar -->
      <span
        class="pointer-events-none absolute bottom-0 h-[2px] bg-zinc-900 transition-all"
        :style="{
          left: `${indicator.left}px`,
          width: `${indicator.width}px`,
          transitionDuration: 'var(--dur-slow)',
          transitionTimingFunction: 'var(--ease-spring)'
        }"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { nextTick, onMounted, reactive, ref, watch, type ComponentPublicInstance } from 'vue'
import type { Component } from 'vue'

export interface UiTabItem {
  key: string
  label: string
  badge?: string | number
  icon?: Component
  disabled?: boolean
}

const props = defineProps<{
  modelValue: string
  items: UiTabItem[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', key: string): void
  (e: 'change', key: string): void
}>()

const trackRef = ref<HTMLElement>()
const tabElements = new Map<string, HTMLElement>()
const indicator = reactive({ left: 0, width: 0 })

const setTabRef = (key: string, el: Element | ComponentPublicInstance | null) => {
  if (el instanceof HTMLElement) {
    tabElements.set(key, el)
  } else {
    tabElements.delete(key)
  }
}

const updateIndicator = async () => {
  await nextTick()
  const target = tabElements.get(props.modelValue)
  if (!target) return
  indicator.left = target.offsetLeft
  indicator.width = target.offsetWidth
}

const selectTab = (key: string) => {
  emit('update:modelValue', key)
  emit('change', key)
}

watch(() => props.modelValue, () => {
  void updateIndicator()
})

watch(() => props.items, () => {
  void updateIndicator()
}, { deep: true })

onMounted(() => {
  void updateIndicator()
})
</script>

<style scoped>
.no-scrollbar {
  scrollbar-width: none;
  -ms-overflow-style: none;
}
.no-scrollbar::-webkit-scrollbar {
  display: none;
}
</style>
