<template>
  <UiTooltip :content="absoluteLabel">
    <span class="font-mono text-xs text-slate-600 tabular-nums cursor-default">
      {{ relativeLabel }}
    </span>
  </UiTooltip>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import UiTooltip from '@/components/ui/UiTooltip.vue'

const props = defineProps<{
  timestamp?: string
  fallbackAge?: string
}>()

const parsedDate = computed(() => {
  if (!props.timestamp) return null
  const d = new Date(props.timestamp)
  return Number.isNaN(d.getTime()) ? null : d
})

const relativeLabel = computed(() => {
  if (!parsedDate.value) return props.fallbackAge || '-'
  const diffSec = Math.max(0, Math.floor((Date.now() - parsedDate.value.getTime()) / 1000))
  if (diffSec < 60) return `${diffSec}s`
  const diffMin = Math.floor(diffSec / 60)
  if (diffMin < 60) return `${diffMin}m`
  const diffHour = Math.floor(diffMin / 60)
  if (diffHour < 48) return `${diffHour}h`
  const diffDay = Math.floor(diffHour / 24)
  return `${diffDay}d`
})

const absoluteLabel = computed(() => {
  if (!parsedDate.value) return props.fallbackAge || '未知时间'
  return parsedDate.value.toLocaleString('zh-CN', { hour12: false })
})
</script>
