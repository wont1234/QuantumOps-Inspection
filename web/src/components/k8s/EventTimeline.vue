<template>
  <div class="mat-surface-card p-5">
    <div v-if="loading && events.length === 0">
      <UiSkeleton variant="text" :rows="6" />
    </div>

    <UiErrorState
      v-else-if="error && events.length === 0"
      :kind="error.kind"
      :title="error.title"
      :message="error.message"
      @retry="$emit('retry')"
    />

    <UiEmpty
      v-else-if="events.length === 0"
      :mode="hasActiveFilters ? 'filtered' : 'empty'"
      title="暂无 Kubernetes 事件记录"
      @clear-filters="$emit('clear-filters')"
    />

    <div v-else class="relative pl-6 space-y-4">
      <div class="absolute left-[11px] top-2 bottom-2 w-px bg-slate-200" />

      <TransitionGroup name="list-stagger">
        <article
          v-for="(ev, idx) in events"
          :key="`${ev.reason}-${ev.lastTimestamp}-${idx}`"
          class="relative rounded-xl border border-slate-200/90 bg-white p-3.5 hover:border-slate-300 transition-colors"
        >
          <!-- Timeline Marker -->
          <span
            class="absolute -left-[22px] top-4 w-4 h-4 rounded-full border-2 border-white flex items-center justify-center shadow-[var(--shadow-xs)]"
            :class="isWarning(ev.type) ? 'bg-amber-500' : 'bg-blue-600'"
          />

          <div class="flex flex-wrap items-center justify-between gap-2 mb-1.5">
            <div class="flex items-center gap-2 flex-wrap">
              <UiBadge :variant="isWarning(ev.type) ? 'warning' : 'info'" dot>
                {{ ev.type || 'Normal' }}
              </UiBadge>
              <span class="text-xs font-semibold text-slate-900">{{ ev.reason || 'Event' }}</span>
              <span
                v-if="ev.involvedObject?.kind"
                class="text-[11px] font-mono bg-slate-100 text-slate-600 px-1.5 py-0.5 rounded"
              >
                {{ ev.involvedObject.kind }}/{{ ev.involvedObject.name }}
              </span>
              <span
                v-if="ev.count && ev.count > 1"
                class="text-[11px] font-mono font-semibold bg-slate-100 text-slate-700 px-1.5 py-0.5 rounded tabular-nums"
              >
                ×{{ ev.count }}
              </span>
            </div>

            <AgeText :timestamp="ev.lastTimestamp || ev.firstTimestamp" />
          </div>

          <p class="text-[13px] text-slate-700 leading-relaxed m-0 break-words">
            {{ ev.message || '-' }}
          </p>

          <div class="mt-2 flex items-center justify-between gap-2 text-[11.5px] text-slate-400">
            <span>来源：{{ ev.source || '-' }}</span>
            <span v-if="ev.involvedObject?.namespace" class="font-mono">
              ns/{{ ev.involvedObject.namespace }}
            </span>
          </div>
        </article>
      </TransitionGroup>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { EventInfo } from '@/api/kubernetes'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiErrorState from '@/components/ui/UiErrorState.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import AgeText from './AgeText.vue'
import type { DataStateError } from './types'

withDefaults(
  defineProps<{
    events: EventInfo[]
    loading?: boolean
    error?: DataStateError | null
    hasActiveFilters?: boolean
  }>(),
  {
    loading: false,
    error: null,
    hasActiveFilters: false
  }
)

defineEmits<{
  (e: 'retry'): void
  (e: 'clear-filters'): void
}>()

const isWarning = (type?: string) => String(type || '').toLowerCase() === 'warning'
</script>
