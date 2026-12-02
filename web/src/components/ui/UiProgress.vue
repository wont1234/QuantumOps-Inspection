<template>
  <div class="w-full">
    <div
      class="w-full overflow-hidden rounded-full bg-slate-100"
      :class="heightClass"
      role="progressbar"
      :aria-valuenow="indeterminate ? undefined : clamped"
      aria-valuemin="0"
      aria-valuemax="100"
    >
      <div
        v-if="indeterminate"
        class="h-full w-1/3 rounded-full bg-blue-600 progress-indeterminate"
      />
      <div
        v-else
        class="h-full rounded-full transition-all duration-300"
        :class="toneClass"
        :style="{ width: `${clamped}%` }"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    value?: number
    indeterminate?: boolean
    tone?: 'primary' | 'success' | 'warning' | 'danger'
    size?: 'xs' | 'sm' | 'md'
  }>(),
  {
    value: 0,
    indeterminate: false,
    tone: 'primary',
    size: 'sm'
  }
)

const clamped = computed(() => Math.min(100, Math.max(0, Number(props.value) || 0)))

const heightClass = computed(() => {
  if (props.size === 'xs') return 'h-0.5'
  if (props.size === 'md') return 'h-2'
  return 'h-1.5'
})

const toneClass = computed(() => {
  switch (props.tone) {
    case 'success':
      return 'bg-emerald-500'
    case 'warning':
      return 'bg-amber-500'
    case 'danger':
      return 'bg-rose-500'
    default:
      return 'bg-blue-600'
  }
})
</script>

<style scoped>
@keyframes progressSlide {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(350%);
  }
}

.progress-indeterminate {
  animation: progressSlide 1.2s var(--ease-standard, ease) infinite;
}

@media (prefers-reduced-motion: reduce) {
  .progress-indeterminate {
    animation: none;
    width: 100%;
    opacity: 0.6;
  }
}
</style>
