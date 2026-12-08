<template>
  <section
    class="shrink-0 bg-white border-t border-zinc-200 flex flex-col"
    :class="!resizing && 'transition-[height] duration-150'"
    :style="{ height: open ? `${expanded ? Math.max(380, height) : height}px` : '32px' }"
    aria-label="底部诊断面板"
  >
    <!-- Header Bar -->
    <div class="h-8 px-3 border-b border-zinc-200 bg-[#FAFAFA] flex items-center justify-between gap-3 shrink-0 select-none">
      <div class="flex items-center gap-1 h-full">
        <button
          v-for="tab in tabs"
          :key="tab.key"
          type="button"
          class="relative h-full px-2.5 inline-flex items-center gap-1.5 text-xs font-medium transition-colors cursor-pointer border-0 bg-transparent border-b-2"
          :class="
            activeTab === tab.key && open
              ? 'text-zinc-900 font-semibold border-zinc-900'
              : 'text-zinc-500 border-transparent hover:text-zinc-900'
          "
          @click="handleTabClick(tab.key)"
        >
          <span>{{ tab.label }}</span>
          <span
            v-if="tab.count !== undefined"
            class="px-1.5 py-0 rounded-[4px] text-[10.5px] font-mono tabular-nums"
            :class="
              tab.key === 'problems' && tab.count > 0
                ? 'bg-amber-100 text-amber-800'
                : 'bg-zinc-200/80 text-zinc-700'
            "
          >
            {{ tab.count }}
          </span>
        </button>
      </div>

      <div class="flex items-center gap-1.5">
        <UiSegmented
          v-if="open && activeTab === 'events' && activePod"
          v-model="eventScope"
          :options="[
            { label: '当前 Pod', value: 'pod' },
            { label: '集群事件', value: 'cluster' }
          ]"
        />

        <button
          v-if="open"
          type="button"
          class="w-6 h-6 rounded-[4px] text-zinc-500 hover:bg-zinc-200/70 hover:text-zinc-900 inline-flex items-center justify-center cursor-pointer border-0 bg-transparent"
          :title="expanded ? '恢复标准高度' : '放大面板'"
          @click="expanded = !expanded"
        >
          <Minimize2 v-if="expanded" class="w-3.5 h-3.5" />
          <Maximize2 v-else class="w-3.5 h-3.5" />
        </button>

        <button
          type="button"
          class="w-6 h-6 rounded-[4px] text-zinc-500 hover:bg-zinc-200/70 hover:text-zinc-900 inline-flex items-center justify-center cursor-pointer border-0 bg-transparent"
          :title="open ? '折叠底部面板 (Ctrl+J)' : '展开底部面板 (Ctrl+J)'"
          @click="$emit('update:open', !open)"
        >
          <ChevronDown v-if="open" class="w-3.5 h-3.5" />
          <ChevronUp v-else class="w-3.5 h-3.5" />
        </button>
      </div>
    </div>

    <!-- Body -->
    <div v-if="open" class="flex-1 min-h-0 flex flex-col overflow-hidden bg-white">
      <!-- Tab 1: Problems -->
      <div v-if="activeTab === 'problems'" class="flex-1 min-h-0 overflow-auto p-2">
        <div v-if="problems.length === 0" class="py-8 text-center text-xs text-zinc-500">
          当前集群无异常 Pod、NotReady 节点或 Warning 问题。
        </div>
        <div v-else class="divide-y divide-zinc-100">
          <button
            v-for="item in visibleProblems"
            :key="item.id"
            type="button"
            class="w-full px-3 py-2 flex items-center justify-between gap-3 text-left text-xs hover:bg-zinc-50 transition-colors cursor-pointer border-0 bg-transparent rounded-[4px]"
            @click="$emit('select-problem', item)"
          >
            <div class="flex items-center gap-2.5 min-w-0">
              <span
                class="w-2 h-2 rounded-full shrink-0"
                :class="item.severity === 'error' ? 'bg-rose-500' : 'bg-amber-500'"
              />
              <span class="font-mono text-[11px] px-1.5 py-0.5 rounded-[4px] bg-zinc-100 text-zinc-700 shrink-0">
                {{ item.kind }}
              </span>
              <span class="font-mono font-semibold text-zinc-900 truncate">{{ item.name }}</span>
              <span v-if="item.namespace" class="font-mono text-[11px] text-zinc-400 shrink-0">
                ns/{{ item.namespace }}
              </span>
              <span class="text-zinc-600 truncate">{{ item.message }}</span>
            </div>
            <AgeText v-if="item.timestamp" :timestamp="item.timestamp" class="shrink-0" />
          </button>
          <div
            v-if="problems.length > visibleProblems.length"
            class="px-3 py-2 flex items-center justify-between text-[11px] text-zinc-500 bg-[#FAFAFA]"
          >
            <span class="tabular-nums">已显示 {{ visibleProblems.length }} / {{ problems.length }} 项问题</span>
            <button
              type="button"
              class="text-zinc-800 font-medium hover:underline border-0 bg-transparent p-0 cursor-pointer"
              @click="problemsLimit += 50"
            >
              加载更多 (+50)
            </button>
          </div>
        </div>
      </div>

      <!-- Tab 2: Events -->
      <div v-else-if="activeTab === 'events'" class="flex-1 min-h-0 overflow-auto p-2">
        <div v-if="eventsLoading && displayedEvents.length === 0" class="p-3">
          <UiSkeleton variant="text" :rows="4" />
        </div>
        <div v-else-if="displayedEvents.length === 0" class="py-8 text-center text-xs text-zinc-500">
          {{ eventScope === 'pod' && activePod ? `Pod ${activePod.podName} 暂无近期事件` : '当前集群暂无事件记录' }}
        </div>
        <div v-else>
          <table class="w-full text-left border-collapse text-xs">
            <thead>
              <tr class="border-b border-zinc-200 text-zinc-500 bg-[#FAFAFA]">
                <th class="px-3 py-1.5 font-semibold w-24">级别</th>
                <th class="px-3 py-1.5 font-semibold w-36">原因</th>
                <th class="px-3 py-1.5 font-semibold w-48">对象</th>
                <th class="px-3 py-1.5 font-semibold">消息</th>
                <th class="px-3 py-1.5 font-semibold w-16 text-right">次数</th>
                <th class="px-3 py-1.5 font-semibold w-20 text-right">时间</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-zinc-100">
              <tr
                v-for="(ev, idx) in visibleDisplayedEvents"
                :key="`${ev.reason}-${ev.lastTimestamp}-${idx}`"
                class="hover:bg-zinc-50"
              >
                <td class="px-3 py-1.5">
                  <span class="inline-flex items-center gap-1.5 font-medium">
                    <span
                      class="w-1.5 h-1.5 rounded-full"
                      :class="String(ev.type).toLowerCase() === 'warning' ? 'bg-amber-500' : 'bg-sky-500'"
                    />
                    {{ ev.type || 'Normal' }}
                  </span>
                </td>
                <td class="px-3 py-1.5 font-mono text-zinc-800">{{ ev.reason || '-' }}</td>
                <td class="px-3 py-1.5 font-mono text-zinc-600 truncate max-w-[190px]">
                  {{ ev.involvedObject?.kind ? `${ev.involvedObject.kind}/${ev.involvedObject.name}` : '-' }}
                </td>
                <td class="px-3 py-1.5 text-zinc-700 break-words">{{ ev.message || '-' }}</td>
                <td class="px-3 py-1.5 text-right font-mono tabular-nums text-zinc-500">{{ ev.count || 1 }}</td>
                <td class="px-3 py-1.5 text-right">
                  <AgeText :timestamp="ev.lastTimestamp || ev.firstTimestamp" />
                </td>
              </tr>
            </tbody>
          </table>
          <div
            v-if="displayedEvents.length > visibleDisplayedEvents.length"
            class="px-3 py-2 flex items-center justify-between text-[11px] text-zinc-500 bg-[#FAFAFA] border-t border-zinc-200"
          >
            <span class="tabular-nums">已显示 {{ visibleDisplayedEvents.length }} / {{ displayedEvents.length }} 条事件</span>
            <button
              type="button"
              class="text-zinc-800 font-medium hover:underline border-0 bg-transparent p-0 cursor-pointer"
              @click="eventsLimit += 50"
            >
              加载更多 (+50)
            </button>
          </div>
        </div>
      </div>

      <!-- Tab 3: Logs -->
      <div v-else class="p-2 flex-1 min-h-0 flex flex-col overflow-hidden">
        <LogViewer
          v-if="activePod && clusterId"
          :cluster-id="clusterId"
          :namespace="activePod.namespace"
          :pod-name="activePod.podName"
          :containers="activePod.containers"
          fill-height
        />
        <div v-else class="h-full flex flex-col items-center justify-center text-center text-xs text-zinc-500 py-8">
          <p class="m-0 font-medium text-zinc-700">未选定 Pod 实例</p>
          <p class="mt-1 mb-0 text-zinc-400">请在左侧资源导航树或概览列表中选择一个 Pod 以在此实时查看日志。</p>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ChevronDown, ChevronUp, Maximize2, Minimize2 } from 'lucide-vue-next'
import type { EventInfo } from '@/api/kubernetes'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import AgeText from '@/components/k8s/AgeText.vue'
import LogViewer from '@/components/k8s/LogViewer.vue'
import type { BottomTabKey, ProblemItem } from './types'

const props = withDefaults(
  defineProps<{
    open: boolean
    activeTab: BottomTabKey
    clusterId: number | null
    problems: ProblemItem[]
    clusterEvents: EventInfo[]
    podEvents: EventInfo[]
    eventsLoading: boolean
    activePod: { namespace: string; podName: string; containers: string[] } | null
    height?: number
    resizing?: boolean
  }>(),
  {
    height: 236,
    resizing: false
  }
)

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  (e: 'update:activeTab', tab: BottomTabKey): void
  (e: 'select-problem', item: ProblemItem): void
}>()

const expanded = ref(false)
const eventScope = ref<'pod' | 'cluster'>(props.activePod ? 'pod' : 'cluster')
const problemsLimit = ref(50)
const eventsLimit = ref(50)

watch(
  () => props.activePod?.podName,
  (name) => {
    eventScope.value = name ? 'pod' : 'cluster'
    eventsLimit.value = 50
  }
)

watch(
  () => props.problems,
  () => {
    problemsLimit.value = 50
  }
)

const displayedEvents = computed(() => {
  if (eventScope.value === 'pod' && props.activePod) {
    return props.podEvents
  }
  return props.clusterEvents
})

const visibleProblems = computed(() => props.problems.slice(0, problemsLimit.value))
const visibleDisplayedEvents = computed(() => displayedEvents.value.slice(0, eventsLimit.value))

const tabs = computed<{ key: BottomTabKey; label: string; count?: number }[]>(() => [
  { key: 'problems', label: 'Problems', count: props.problems.length },
  { key: 'events', label: 'Events', count: displayedEvents.value.length },
  { key: 'logs', label: 'Logs' }
])

const handleTabClick = (key: BottomTabKey) => {
  if (!props.open) {
    emit('update:open', true)
  }
  emit('update:activeTab', key)
}
</script>
