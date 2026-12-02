<template>
  <Teleport to="body">
    <div
      class="pointer-events-none fixed top-4 right-4 z-4000 flex flex-col gap-2 w-full max-w-[360px]"
      aria-live="polite"
    >
      <TransitionGroup name="list-stagger">
        <div
          v-for="item in toasts"
          :key="item.id"
          class="mat-glass pointer-events-auto flex items-start gap-2.5 rounded-xl px-3.5 py-3 shadow-[var(--shadow-lg)]"
        >
          <Loader2
            v-if="item.status === 'pending'"
            class="w-4 h-4 text-blue-600 animate-spin shrink-0 mt-0.5"
          />
          <CheckCircle2
            v-else-if="item.status === 'success'"
            class="w-4 h-4 text-emerald-600 shrink-0 mt-0.5"
          />
          <AlertCircle
            v-else-if="item.status === 'error'"
            class="w-4 h-4 text-rose-600 shrink-0 mt-0.5"
          />
          <Info v-else class="w-4 h-4 text-sky-600 shrink-0 mt-0.5" />

          <div class="flex-1 min-w-0">
            <div class="text-[13px] font-semibold text-slate-900 leading-snug">
              {{ item.title }}
            </div>
            <div v-if="item.description" class="text-xs text-slate-600 mt-0.5 leading-relaxed">
              {{ item.description }}
            </div>
          </div>

          <button
            type="button"
            class="p-0.5 rounded text-slate-400 hover:text-slate-700 hover:bg-slate-200/50 cursor-pointer border-0 bg-transparent shrink-0"
            @click="removeToast(item.id)"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { AlertCircle, CheckCircle2, Info, Loader2, X } from 'lucide-vue-next'
import { useToast } from '@/composables/useToast'

const { toasts, removeToast } = useToast()
</script>
