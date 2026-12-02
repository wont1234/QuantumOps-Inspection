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
      class="rounded-lg object-contain shrink-0"
    />
    <span
      v-else
      :class="markSizeClass"
      class="inline-flex items-center justify-center shrink-0 rounded-xl shadow-[0_2px_8px_rgba(37,99,235,0.22)]"
      aria-hidden="true"
    >
      <svg viewBox="0 0 64 64" fill="none" class="w-full h-full">
        <defs>
          <linearGradient :id="gradBgId" x1="6" y1="6" x2="58" y2="58" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stop-color="#2563EB" />
            <stop offset="100%" stop-color="#4F46E5" />
          </linearGradient>
        </defs>
        <rect x="0" y="0" width="64" height="64" rx="16" :fill="`url(#${gradBgId})`" />
        <path d="M32 13L49 22.5L32 32L15 22.5L32 13Z" fill="#FFFFFF" />
        <path
          d="M15 32L32 41.5L49 32"
          stroke="#FFFFFF"
          stroke-opacity="0.88"
          stroke-width="3.8"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <path
          d="M19 41.5L32 49L45 41.5"
          stroke="#BFDBFE"
          stroke-opacity="0.94"
          stroke-width="3.4"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </svg>
    </span>

    <div v-if="!collapsed" class="min-w-0 flex flex-col">
      <div class="flex items-center gap-1.5">
        <span :class="titleSizeClass" class="font-bold tracking-tight text-slate-900 leading-none truncate">
          {{ systemStore.displayName }}
        </span>
      </div>
      <span
        v-if="showSubtitle"
        :class="subtitleSizeClass"
        class="text-slate-500 font-medium leading-tight mt-1 truncate"
      >
        {{ systemStore.displayDescription }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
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
const uid = useId()
const gradBgId = computed(() => `stratos-bg-${uid}`)

const markSizeClass = computed(() => {
  if (props.size === 'sm') return 'w-7 h-7'
  if (props.size === 'lg') return 'w-10 h-10'
  return 'w-8 h-8'
})

const titleSizeClass = computed(() => {
  if (props.size === 'sm') return 'text-[15px]'
  if (props.size === 'lg') return 'text-[22px]'
  return 'text-[17px]'
})

const subtitleSizeClass = computed(() => {
  if (props.size === 'lg') return 'text-[12.5px]'
  return 'text-[11px]'
})
</script>
