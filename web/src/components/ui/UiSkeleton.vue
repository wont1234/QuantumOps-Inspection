<template>
  <div v-if="variant === 'table'" class="space-y-3 p-4 bg-white rounded-xl border border-slate-200">
    <div class="flex items-center justify-between gap-4 pb-3 border-b border-slate-100">
      <div class="motion-shimmer h-4 w-44 rounded-md" />
      <div class="motion-shimmer h-7 w-28 rounded-md" />
    </div>
    <div
      v-for="row in rows"
      :key="row"
      class="grid grid-cols-12 gap-3 items-center py-2"
    >
      <div class="col-span-3 motion-shimmer h-3.5 rounded" />
      <div class="col-span-2 motion-shimmer h-5 rounded-full" />
      <div class="col-span-2 motion-shimmer h-3.5 rounded" />
      <div class="col-span-3 motion-shimmer h-3 rounded" />
      <div class="col-span-2 motion-shimmer h-3.5 rounded" />
    </div>
  </div>

  <div v-else-if="variant === 'metric'" class="mat-surface-card p-5 space-y-3">
    <div class="flex items-center justify-between">
      <div class="motion-shimmer h-3.5 w-20 rounded" />
      <div class="motion-shimmer h-9 w-9 rounded-xl" />
    </div>
    <div class="motion-shimmer h-8 w-24 rounded-md" />
    <div class="motion-shimmer h-2 w-full rounded-full" />
  </div>

  <div v-else-if="variant === 'card'" class="mat-surface-card p-5 space-y-3">
    <div class="motion-shimmer h-4 w-1/3 rounded" />
    <div class="motion-shimmer h-3.5 w-2/3 rounded" />
    <div class="motion-shimmer h-28 w-full rounded-lg" />
  </div>

  <div v-else class="space-y-2">
    <div
      v-for="row in rows"
      :key="row"
      class="motion-shimmer h-3.5 rounded"
      :style="{ width: row % 2 === 0 ? '82%' : '100%' }"
    />
  </div>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    variant?: 'text' | 'card' | 'table' | 'metric'
    rows?: number
  }>(),
  {
    variant: 'text',
    rows: 5
  }
)
</script>
