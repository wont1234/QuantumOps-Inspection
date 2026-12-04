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

    <div v-else class="relative pl-6 space-y-3">
      <div class="absolute left-[11px] top-2 bottom-2 w-px bg-zinc-200" />

      <div class="space-y-3">
        <article
          v-for="(ev, idx) in visibleEvents"
          :key="`${ev.reason}-${ev.lastTimestamp}-${idx}`"
          class="relative rounded-[6px] border border-zinc-200 bg-white p-3.5 hover:border-zinc-300 transition-colors"
        >
          <!-- Timeline Marker -->
          <span
            class="absolute -left-[22px] top-4 w-4 h-4 rounded-full border-2 border-white flex items-center justify-center shadow-[var(--shadow-xs)]"
            :class="isWarning(ev.type) ? 'bg-amber-500' : 'bg-zinc-900'"
          />

          <div class="flex flex-wrap items-center justify-between gap-2 mb-1.5">
            <div class="flex items-center gap-2 flex-wrap">
              <UiBadge :variant="isWarning(ev.type) ? 'warning' : 'info'" dot>
                {{ ev.type || 'Normal' }}
              </UiBadge>
              <span class="text-xs font-semibold text-zinc-900">{{ ev.reason || 'Event' }}</span>
              <span
                v-if="ev.involvedObject?.kind"
                class="text-[11px] font-mono bg-zinc-100 text-zinc-700 px-1.5 py-0.5 rounded-[4px]"
              >
                {{ ev.involvedObject.kind }}/{{ ev.involvedObject.name }}
              </span>
              <span
                v-if="ev.count && ev.count > 1"
                class="text-[11px] font-mono font-semibold bg-zinc-100 text-zinc-700 px-1.5 py-0.5 rounded-[4px] tabular-nums"
              >
                ×{{ ev.count }}
              </span>
            </div>

            <AgeText :timestamp="ev.lastTimestamp || ev.firstTimestamp" />
          </div>

          <p class="text-[13px] text-zinc-700 leading-relaxed m-0 break-words">
            {{ ev.message || '-' }}
          </p>

          <div class="mt-2 flex items-center justify-between gap-2 text-[11.5px] text-zinc-400">
            <span>来源：{{ ev.source || '-' }}</span>
            <span v-if="ev.involvedObject?.namespace" class="font-mono">
              ns/{{ ev.involvedObject.namespace }}
            </span>
          </div>
        </article>
      </div>

      <div
        v-if="events.length > visibleLimit"
        class="pt-2 flex items-center justify-between gap-2 text-xs text-zinc-500"
      >
        <span class="tabular-nums">已显示 {{ visibleEvents.length }} / {{ events.length }} 条事件</span>
        <div class="flex items-center gap-2">
          <UiButton variant="outline" size="sm" @click="visibleLimit += 50">
            加载更多 (+50)
          </UiButton>
          <UiButton variant="ghost" size="sm" @click="visibleLimit = events.length">
            展开全部
          </UiButton>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { EventInfo } from '@/api/kubernetes'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiErrorState from '@/components/ui/UiErrorState.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import AgeText from './AgeText.vue'
import type { DataStateError } from './types'

const props = withDefaults(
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

const visibleLimit = ref(50)
const visibleEvents = computed(() => props.events.slice(0, visibleLimit.value))

watch(
  () => props.events,
  () => {
    visibleLimit.value = 50
  }
)

const isWarning = (type?: string) => String(type || '').toLowerCase() === 'warning'
</script>
