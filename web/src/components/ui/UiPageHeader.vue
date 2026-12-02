<template>
  <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between bg-white border border-zinc-200 rounded-[6px] px-4 py-3.5 shadow-[var(--shadow-xs)]">
    <div class="flex items-start sm:items-center gap-3 min-w-0">
      <div
        v-if="$slots.icon"
        class="w-9 h-9 rounded-[6px] bg-zinc-100 border border-zinc-200 text-zinc-800 flex items-center justify-center shrink-0"
      >
        <slot name="icon" />
      </div>
      <div class="min-w-0">
        <div class="flex items-center gap-2.5 flex-wrap">
          <h1 class="text-base font-semibold tracking-tight text-zinc-900 m-0 leading-snug">
            {{ title }}
          </h1>
          <slot name="meta" />
        </div>
        <p v-if="subtitle" class="text-xs text-zinc-500 mt-0.5 mb-0 truncate">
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
