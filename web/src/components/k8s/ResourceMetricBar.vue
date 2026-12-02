<template>
  <UiTooltip :content="tooltipText">
    <div class="w-full min-w-[140px]">
      <div class="flex items-center justify-between gap-2 text-[11.5px] mb-1">
        <span class="font-medium text-slate-600 truncate">{{ label }}</span>
        <span class="font-semibold text-slate-800 tabular-nums shrink-0">
          {{ formatVal(usage) }}{{ unit }}
          <span class="text-slate-400 font-normal">
            / {{ limit > 0 ? `${formatVal(limit)}${unit}` : '无上限' }}
          </span>
        </span>
      </div>

      <!-- Three-segment bar: Limit track -> Request marker -> Usage fill -->
      <div class="relative h-2 w-full rounded-full bg-slate-100 overflow-hidden border border-slate-200/70">
        <!-- Request range tint -->
        <div
          v-if="requestPct > 0"
          class="absolute inset-y-0 left-0 bg-blue-100/80"
          :style="{ width: `${requestPct}%` }"
        />
        <!-- Actual Usage bar -->
        <div
          class="relative z-10 h-full rounded-full transition-all duration-300"
          :class="usageToneClass"
          :style="{ width: `${usagePct}%` }"
        />
        <!-- Request threshold hairline marker -->
        <div
          v-if="requestPct > 0 && requestPct < 100"
          class="absolute inset-y-0 w-0.5 bg-slate-500/70 z-20"
          :style="{ left: `${requestPct}%` }"
        />
      </div>
    </div>
  </UiTooltip>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import UiTooltip from '@/components/ui/UiTooltip.vue'

const props = withDefaults(
  defineProps<{
    label: string
    unit?: string
    usage: number
    request?: number
    limit?: number
    capacity?: number
  }>(),
  {
    unit: '',
    request: 0,
    limit: 0,
    capacity: 0
  }
)

const denominator = computed(() => {
  const candidates = [props.limit, props.capacity, props.request, props.usage].filter((v) => v > 0)
  return candidates.length > 0 ? Math.max(...candidates) : 1
})

const usagePct = computed(() => Math.min(100, Math.max(0, (props.usage / denominator.value) * 100)))
const requestPct = computed(() =>
  props.request > 0 ? Math.min(100, Math.max(0, (props.request / denominator.value) * 100)) : 0
)

const usageToneClass = computed(() => {
  if (usagePct.value >= 85) return 'bg-rose-500'
  if (usagePct.value >= 70) return 'bg-amber-500'
  return 'bg-blue-600'
})

const formatVal = (n: number): string => {
  if (!Number.isFinite(n)) return '0'
  return n >= 100 ? Math.round(n).toString() : Number(n.toFixed(2)).toString()
}

const tooltipText = computed(() => {
  return `${props.label} · Usage: ${formatVal(props.usage)}${props.unit} | Request: ${formatVal(props.request)}${props.unit} | Limit: ${props.limit > 0 ? `${formatVal(props.limit)}${props.unit}` : '未限制'}`
})
</script>
