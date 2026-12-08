<template>
  <aside
    class="shrink-0 h-full bg-[#FAFAFA] border-r border-zinc-200 flex flex-col select-none"
    :style="{ width: `${width}px` }"
    aria-label="资源导航树"
  >
    <!-- Header -->
    <div class="h-9 px-3 border-b border-zinc-200 flex items-center justify-between gap-2 shrink-0">
      <span class="text-[11px] font-semibold uppercase tracking-wider text-zinc-500">
        Explorer · K8s
      </span>
      <div class="flex items-center gap-1">
        <button
          type="button"
          class="w-6 h-6 rounded-[4px] text-zinc-500 hover:bg-zinc-200/70 hover:text-zinc-900 inline-flex items-center justify-center cursor-pointer border-0 bg-transparent"
          title="刷新资源树"
          @click="$emit('refresh')"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
        </button>
        <button
          type="button"
          class="w-6 h-6 rounded-[4px] text-zinc-500 hover:bg-zinc-200/70 hover:text-zinc-900 inline-flex items-center justify-center cursor-pointer border-0 bg-transparent"
          title="收起导航树 (Ctrl+B)"
          @click="$emit('collapse')"
        >
          <PanelLeftClose class="w-3.5 h-3.5" />
        </button>
      </div>
    </div>

    <!-- Cluster Switcher + Filter -->
    <div class="p-2.5 border-b border-zinc-200 space-y-2 shrink-0 bg-white">
      <ClusterSwitcher
        :model-value="clusterId"
        :clusters="clusters"
        class="w-full"
        @update:model-value="$emit('update:clusterId', $event)"
      />
      <UiInput
        v-model="filterText"
        size="sm"
        placeholder="过滤命名空间 / 负载 / Pod / 节点..."
        clearable
      >
        <template #prefix>
          <Search class="w-3.5 h-3.5" />
        </template>
      </UiInput>
    </div>

    <!-- Tree Body -->
    <div class="flex-1 min-h-0 overflow-y-auto py-1.5 text-xs">
      <div v-if="loading && pods.length === 0 && nodes.length === 0" class="p-3">
        <UiSkeleton variant="text" :rows="8" />
      </div>

      <div v-else-if="error && pods.length === 0 && nodes.length === 0" class="p-3">
        <UiErrorState
          :kind="error.kind"
          :message="error.message"
          @retry="$emit('refresh')"
        />
      </div>

      <template v-else>
        <!-- Root Overview Entry -->
        <button
          type="button"
          class="relative w-full h-7 px-3 flex items-center justify-between gap-2 text-left cursor-pointer border-0 transition-colors"
          :class="
            activeKey === 'overview'
              ? 'bg-zinc-200/75 text-zinc-900 font-semibold'
              : 'bg-transparent text-zinc-700 hover:bg-zinc-200/45'
          "
          @click="$emit('open-overview')"
        >
          <span v-if="activeKey === 'overview'" class="absolute left-0 top-1 bottom-1 w-[2px] bg-zinc-900" />
          <span class="inline-flex items-center gap-2 truncate">
            <LayoutGrid class="w-3.5 h-3.5 text-zinc-500 shrink-0" />
            <span class="truncate">集群总览</span>
          </span>
        </button>

        <!-- Group: Namespaces -->
        <div class="mt-1">
          <button
            type="button"
            class="w-full h-7 px-2.5 flex items-center justify-between text-left text-[11.5px] font-semibold text-zinc-600 hover:bg-zinc-200/45 cursor-pointer border-0 bg-transparent"
            @click="expanded.namespaces = !expanded.namespaces"
          >
            <span class="inline-flex items-center gap-1.5">
              <ChevronRight
                class="w-3.5 h-3.5 text-zinc-400 transition-transform"
                :class="expanded.namespaces && 'rotate-90'"
              />
              <Layers class="w-3.5 h-3.5 text-zinc-500" />
              <span>命名空间</span>
            </span>
            <span class="font-mono text-[11px] text-zinc-400 tabular-nums">{{ filteredNamespaces.length }}</span>
          </button>

          <div v-if="expanded.namespaces" class="py-0.5">
            <button
              type="button"
              class="w-full h-7 pl-8 pr-3 flex items-center justify-between text-left cursor-pointer border-0 transition-colors"
              :class="
                selectedNamespace === ''
                  ? 'bg-zinc-200/70 text-zinc-900 font-semibold'
                  : 'bg-transparent text-zinc-600 hover:bg-zinc-200/40'
              "
              @click="$emit('select-namespace', '')"
            >
              <span>全部命名空间</span>
            </button>
            <button
              v-for="ns in filteredNamespaces"
              :key="ns.name"
              type="button"
              class="relative w-full h-7 pl-8 pr-3 flex items-center justify-between gap-2 text-left cursor-pointer border-0 transition-colors"
              :class="
                selectedNamespace === ns.name
                  ? 'bg-zinc-200/75 text-zinc-900 font-semibold'
                  : 'bg-transparent text-zinc-600 hover:bg-zinc-200/40'
              "
              @click="$emit('select-namespace', ns.name)"
            >
              <span v-if="selectedNamespace === ns.name" class="absolute left-0 top-1 bottom-1 w-[2px] bg-zinc-900" />
              <span class="font-mono text-[11.5px] truncate">{{ ns.name }}</span>
            </button>
          </div>
        </div>

        <!-- Group: Workloads -->
        <div class="mt-1">
          <button
            type="button"
            class="w-full h-7 px-2.5 flex items-center justify-between text-left text-[11.5px] font-semibold text-zinc-600 hover:bg-zinc-200/45 cursor-pointer border-0 bg-transparent"
            @click="expanded.workloads = !expanded.workloads"
          >
            <span class="inline-flex items-center gap-1.5">
              <ChevronRight
                class="w-3.5 h-3.5 text-zinc-400 transition-transform"
                :class="expanded.workloads && 'rotate-90'"
              />
              <Boxes class="w-3.5 h-3.5 text-zinc-500" />
              <span>工作负载</span>
            </span>
            <span class="font-mono text-[11px] text-zinc-400 tabular-nums">{{ filteredWorkloads.length }}</span>
          </button>

          <div v-if="expanded.workloads" class="py-0.5">
            <div v-if="filteredWorkloads.length === 0" class="pl-8 pr-3 py-1.5 text-[11px] text-zinc-400">
              暂无匹配工作负载
            </div>
            <button
              v-for="wk in visibleWorkloads"
              :key="`${wk.namespace}-${wk.type}-${wk.name}`"
              type="button"
              class="relative w-full h-7 pl-8 pr-3 flex items-center justify-between gap-2 text-left cursor-pointer border-0 transition-colors"
              :class="
                activeKey === `workload:${wk.namespace}:${wk.name}`
                  ? 'bg-zinc-200/75 text-zinc-900 font-semibold'
                  : 'bg-transparent text-zinc-700 hover:bg-zinc-200/40'
              "
              @click="$emit('select-workload', wk)"
            >
              <span
                v-if="activeKey === `workload:${wk.namespace}:${wk.name}`"
                class="absolute left-0 top-1 bottom-1 w-[2px] bg-zinc-900"
              />
              <span class="inline-flex items-center gap-1.5 min-w-0">
                <span class="w-1.5 h-1.5 rounded-full shrink-0" :class="statusDotClass(wk.status || 'Running')" />
                <span class="truncate font-mono text-[11.5px]">{{ wk.name }}</span>
              </span>
              <span class="text-[10px] text-zinc-400 font-mono shrink-0">{{ shortKind(wk.type) }}</span>
            </button>
            <div
              v-if="filteredWorkloads.length > visibleWorkloads.length"
              class="pl-8 pr-3 py-1.5 flex items-center justify-between gap-2 text-[11px] text-zinc-500"
            >
              <span class="tabular-nums">{{ visibleWorkloads.length }} / {{ filteredWorkloads.length }}</span>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="text-[11px] font-medium text-zinc-700 hover:text-zinc-950 hover:underline border-0 bg-transparent p-0 cursor-pointer"
                  @click="workloadVisibleLimit += 100"
                >
                  +100
                </button>
                <button
                  type="button"
                  class="text-[11px] text-zinc-500 hover:text-zinc-900 hover:underline border-0 bg-transparent p-0 cursor-pointer"
                  @click="workloadVisibleLimit = filteredWorkloads.length"
                >
                  全部
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Group: Pods -->
        <div class="mt-1">
          <button
            type="button"
            class="w-full h-7 px-2.5 flex items-center justify-between text-left text-[11.5px] font-semibold text-zinc-600 hover:bg-zinc-200/45 cursor-pointer border-0 bg-transparent"
            @click="expanded.pods = !expanded.pods"
          >
            <span class="inline-flex items-center gap-1.5">
              <ChevronRight
                class="w-3.5 h-3.5 text-zinc-400 transition-transform"
                :class="expanded.pods && 'rotate-90'"
              />
              <Box class="w-3.5 h-3.5 text-zinc-500" />
              <span>Pod 实例</span>
            </span>
            <span class="font-mono text-[11px] text-zinc-400 tabular-nums">{{ filteredPods.length }}</span>
          </button>

          <div v-if="expanded.pods" class="py-0.5">
            <div v-if="filteredPods.length === 0" class="pl-8 pr-3 py-1.5 text-[11px] text-zinc-400">
              暂无匹配 Pod
            </div>
            <button
              v-for="pod in visiblePods"
              :key="`${pod.namespace}-${pod.name}`"
              type="button"
              class="relative w-full h-7 pl-8 pr-3 flex items-center justify-between gap-2 text-left cursor-pointer border-0 transition-colors"
              :class="
                activeKey === `pod:${pod.namespace}:${pod.name}`
                  ? 'bg-zinc-200/75 text-zinc-900 font-semibold'
                  : 'bg-transparent text-zinc-700 hover:bg-zinc-200/40'
              "
              @click="$emit('select-pod', pod)"
            >
              <span
                v-if="activeKey === `pod:${pod.namespace}:${pod.name}`"
                class="absolute left-0 top-1 bottom-1 w-[2px] bg-zinc-900"
              />
              <span class="inline-flex items-center gap-1.5 min-w-0">
                <span class="w-1.5 h-1.5 rounded-full shrink-0" :class="statusDotClass(pod.status)" />
                <span class="truncate font-mono text-[11.5px]">{{ pod.name }}</span>
              </span>
              <span class="text-[10px] text-zinc-400 font-mono tabular-nums shrink-0">{{ pod.ready }}</span>
            </button>
            <div
              v-if="filteredPods.length > visiblePods.length"
              class="pl-8 pr-3 py-1.5 flex items-center justify-between gap-2 text-[11px] text-zinc-500 border-t border-zinc-200/60 mt-1"
            >
              <span class="tabular-nums">已显示 {{ visiblePods.length }} / {{ filteredPods.length }}</span>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="text-[11px] font-medium text-zinc-700 hover:text-zinc-950 hover:underline border-0 bg-transparent p-0 cursor-pointer"
                  @click="podVisibleLimit += 100"
                >
                  +100
                </button>
                <button
                  type="button"
                  class="text-[11px] text-zinc-500 hover:text-zinc-900 hover:underline border-0 bg-transparent p-0 cursor-pointer"
                  @click="podVisibleLimit = filteredPods.length"
                >
                  全部
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Group: Nodes -->
        <div class="mt-1">
          <button
            type="button"
            class="w-full h-7 px-2.5 flex items-center justify-between text-left text-[11.5px] font-semibold text-zinc-600 hover:bg-zinc-200/45 cursor-pointer border-0 bg-transparent"
            @click="expanded.nodes = !expanded.nodes"
          >
            <span class="inline-flex items-center gap-1.5">
              <ChevronRight
                class="w-3.5 h-3.5 text-zinc-400 transition-transform"
                :class="expanded.nodes && 'rotate-90'"
              />
              <Cpu class="w-3.5 h-3.5 text-zinc-500" />
              <span>集群节点</span>
            </span>
            <span class="font-mono text-[11px] text-zinc-400 tabular-nums">{{ filteredNodes.length }}</span>
          </button>

          <div v-if="expanded.nodes" class="py-0.5">
            <div v-if="filteredNodes.length === 0" class="pl-8 pr-3 py-1.5 text-[11px] text-zinc-400">
              暂无节点
            </div>
            <button
              v-for="node in visibleNodes"
              :key="node.name"
              type="button"
              class="relative w-full h-7 pl-8 pr-3 flex items-center justify-between gap-2 text-left cursor-pointer border-0 transition-colors"
              :class="
                activeKey === `node:${node.name}`
                  ? 'bg-zinc-200/75 text-zinc-900 font-semibold'
                  : 'bg-transparent text-zinc-700 hover:bg-zinc-200/40'
              "
              @click="$emit('select-node', node)"
            >
              <span
                v-if="activeKey === `node:${node.name}`"
                class="absolute left-0 top-1 bottom-1 w-[2px] bg-zinc-900"
              />
              <span class="inline-flex items-center gap-1.5 min-w-0">
                <span class="w-1.5 h-1.5 rounded-full shrink-0" :class="statusDotClass(node.status)" />
                <span class="truncate font-mono text-[11.5px]">{{ node.name }}</span>
              </span>
              <span class="text-[10px] text-zinc-400 font-mono tabular-nums shrink-0">{{ Math.round(node.cpuPercent ?? 0) }}%</span>
            </button>
            <div
              v-if="filteredNodes.length > visibleNodes.length"
              class="pl-8 pr-3 py-1.5 flex items-center justify-between gap-2 text-[11px] text-zinc-500 border-t border-zinc-200/60 mt-1"
            >
              <span class="tabular-nums">{{ visibleNodes.length }} / {{ filteredNodes.length }}</span>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="text-[11px] font-medium text-zinc-700 hover:text-zinc-950 hover:underline border-0 bg-transparent p-0 cursor-pointer"
                  @click="nodeVisibleLimit += 100"
                >
                  +100
                </button>
                <button
                  type="button"
                  class="text-[11px] text-zinc-500 hover:text-zinc-900 hover:underline border-0 bg-transparent p-0 cursor-pointer"
                  @click="nodeVisibleLimit = filteredNodes.length"
                >
                  全部
                </button>
              </div>
            </div>
          </div>
        </div>
      </template>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import {
  Box,
  Boxes,
  ChevronRight,
  Cpu,
  Layers,
  LayoutGrid,
  PanelLeftClose,
  RefreshCw,
  Search
} from 'lucide-vue-next'
import type { Cluster, NamespaceInfo, NodeInfo, PodInfo, WorkloadInfo } from '@/api/kubernetes'
import UiErrorState from '@/components/ui/UiErrorState.vue'
import UiInput from '@/components/ui/UiInput.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import ClusterSwitcher from '@/components/k8s/ClusterSwitcher.vue'
import type { DataStateError } from '@/components/k8s/types'

const props = withDefaults(
  defineProps<{
    clusters: Cluster[]
    clusterId: number | null
    namespaces: NamespaceInfo[]
    selectedNamespace: string
    workloads: WorkloadInfo[]
    pods: PodInfo[]
    nodes: NodeInfo[]
    activeKey: string
    loading: boolean
    error: DataStateError | null
    width?: number
  }>(),
  {
    width: 244
  }
)

defineEmits<{
  (e: 'update:clusterId', id: number | null): void
  (e: 'select-namespace', ns: string): void
  (e: 'open-overview'): void
  (e: 'select-workload', wk: WorkloadInfo): void
  (e: 'select-pod', pod: PodInfo): void
  (e: 'select-node', node: NodeInfo): void
  (e: 'refresh'): void
  (e: 'collapse'): void
}>()

const filterText = ref('')
const debouncedFilter = ref('')
let filterTimer: ReturnType<typeof setTimeout> | undefined

const workloadVisibleLimit = ref(60)
const podVisibleLimit = ref(80)
const nodeVisibleLimit = ref(80)

watch(filterText, (val) => {
  if (filterTimer) clearTimeout(filterTimer)
  filterTimer = setTimeout(() => {
    debouncedFilter.value = val
    workloadVisibleLimit.value = 60
    podVisibleLimit.value = 80
    nodeVisibleLimit.value = 80
  }, 150)
})

watch(
  () => [props.clusterId, props.selectedNamespace],
  () => {
    workloadVisibleLimit.value = 60
    podVisibleLimit.value = 80
    nodeVisibleLimit.value = 80
  }
)

onBeforeUnmount(() => {
  if (filterTimer) clearTimeout(filterTimer)
})

const expanded = reactive({
  namespaces: true,
  workloads: true,
  pods: true,
  nodes: true
})

const kw = computed(() => debouncedFilter.value.trim().toLowerCase())

const filteredNamespaces = computed(() => {
  if (!kw.value) return props.namespaces
  return props.namespaces.filter((ns) => ns.name.toLowerCase().includes(kw.value))
})

const filteredWorkloads = computed(() => {
  return props.workloads
    .filter((w) => !props.selectedNamespace || w.namespace === props.selectedNamespace)
    .filter((w) => !kw.value || w.name.toLowerCase().includes(kw.value) || w.type.toLowerCase().includes(kw.value))
})

const visibleWorkloads = computed(() => filteredWorkloads.value.slice(0, workloadVisibleLimit.value))

const filteredPods = computed(() => {
  return props.pods
    .filter((p) => !props.selectedNamespace || p.namespace === props.selectedNamespace)
    .filter((p) => !kw.value || p.name.toLowerCase().includes(kw.value) || (p.ip || '').includes(kw.value))
})

const visiblePods = computed(() => filteredPods.value.slice(0, podVisibleLimit.value))

const filteredNodes = computed(() => {
  if (!kw.value) return props.nodes
  return props.nodes.filter((n) => n.name.toLowerCase().includes(kw.value) || (n.internalIP || '').includes(kw.value))
})

const visibleNodes = computed(() => filteredNodes.value.slice(0, nodeVisibleLimit.value))

const shortKind = (type: string) => {
  if (type === 'Deployment') return 'Deploy'
  if (type === 'StatefulSet') return 'STS'
  if (type === 'DaemonSet') return 'DS'
  return type
}

const statusDotClass = (status: string) => {
  const s = status.toLowerCase()
  if (s === 'running' || s === 'ready' || s === 'active') return 'bg-emerald-500'
  if (s === 'pending' || s.includes('init') || s === 'containercreating' || s === 'schedulingdisabled') return 'bg-amber-500'
  if (s === 'succeeded' || s === 'completed') return 'bg-sky-500'
  if (s === 'failed' || s === 'crashloopbackoff' || s === 'oomkilled' || s === 'notready' || s === 'error') return 'bg-rose-500'
  return 'bg-zinc-400'
}
</script>
