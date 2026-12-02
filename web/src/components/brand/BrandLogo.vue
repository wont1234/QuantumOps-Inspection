<template>
  <div
    class="inline-flex items-center select-none"
    :class="collapsed ? 'justify-center' : 'gap-2.5'"
  >
    <img
      v-if="systemStore.systemLogo"
      :src="systemStore.systemLogo"
      :alt="systemStore.displayName"
      :class="markSizeClass"
      class="rounded-[6px] object-contain shrink-0"
    />
    <span
      v-else
      :class="markSizeClass"
      class="inline-flex items-center justify-center shrink-0 rounded-[6px]"
      aria-hidden="true"
    >
      <svg viewBox="0 0 32 32" fill="none" class="w-full h-full">
        <rect width="32" height="32" rx="7" fill="#18181B" />
        <path d="M8 11.8L18.8 7.5L24 11.1L13.2 15.4L8 11.8Z" fill="#FFFFFF" />
        <path d="M8 20.9L18.8 16.6L24 20.2L13.2 24.5L8 20.9Z" fill="#FFFFFF" fill-opacity="0.72" />
      </svg>
    </span>

    <div v-if="!collapsed" class="min-w-0 flex flex-col">
      <span :class="titleSizeClass" class="font-semibold tracking-tight text-zinc-900 leading-none truncate">
        {{ systemStore.displayName }}
      </span>
      <span
        v-if="showSubtitle"
        :class="subtitleSizeClass"
        class="text-zinc-500 font-medium leading-tight mt-1 truncate"
      >
        {{ systemStore.displayDescription }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useSystemStore } from '@/stores/system'

const props = withDefaults(
  defineProps<{
    collapsed?: boolean
    size?: 'sm' | 'md' | 'lg'
    showSubtitle?: boolean
  }>(),
  {
    collapsed: false,
    size: 'md',
    showSubtitle: false
  }
)

const systemStore = useSystemStore()

const markSizeClass = computed(() => {
  if (props.size === 'sm') return 'w-6 h-6'
  if (props.size === 'lg') return 'w-9 h-9'
  return 'w-7 h-7'
})

const titleSizeClass = computed(() => {
  if (props.size === 'sm') return 'text-[14px]'
  if (props.size === 'lg') return 'text-[20px]'
  return 'text-[15.5px]'
})

const subtitleSizeClass = computed(() => {
  if (props.size === 'lg') return 'text-[12px]'
  return 'text-[11px]'
})
</script>
