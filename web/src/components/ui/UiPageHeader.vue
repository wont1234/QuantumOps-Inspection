<template>
  <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between bg-white border border-slate-200/90 rounded-xl px-5 py-4 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
    <div class="flex items-start sm:items-center gap-3.5 min-w-0">
      <div
        v-if="$slots.icon"
        class="w-10 h-10 rounded-xl bg-blue-50 border border-blue-100 text-blue-600 flex items-center justify-center shrink-0"
      >
        <slot name="icon" />
      </div>
      <div class="min-w-0">
        <div class="flex items-center gap-2.5 flex-wrap">
          <h1 class="text-lg font-semibold tracking-tight text-slate-900 m-0 leading-snug">
            {{ title }}
          </h1>
          <slot name="meta" />
        </div>
        <p v-if="subtitle" class="text-[13px] text-slate-500 mt-0.5 mb-0 truncate">
          {{ subtitle }}
        </p>
      </div>
    </div>

    <div v-if="$slots.actions" class="flex items-center gap-2 shrink-0 flex-wrap">
      <slot name="actions" />
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  title: string
  subtitle?: string
}>()
</script>
