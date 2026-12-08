<template>
  <div ref="rootRef" class="p-4 space-y-4 bg-[#FAFAFA] min-h-full">
    <!-- Engineering Header Strip (Solid surface, no 3D, no glass) -->
    <div class="bg-white border border-zinc-200 rounded-[6px] px-4 py-3 flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0">
        <div class="flex items-center gap-2 flex-wrap">
          <h1 class="text-sm font-semibold text-zinc-900 m-0">
            {{ cluster ? (cluster.alias || cluster.name) : 'Kubernetes 集群总览' }}
          </h1>
          <span
            v-if="cluster?.version"
            class="font-mono text-[11px] px-1.5 py-0.5 rounded-[4px] bg-zinc-100 border border-zinc-200 text-zinc-700"
          >
            {{ cluster.version }}
          </span>
          <K8sStatusBadge :status="cluster?.status === 1 ? 'Running' : 'Error'" />
        </div>
        <div v-if="cluster?.apiEndpoint" class="mt-1 text-xs text-zinc-500">
          <CopyableText :text="cluster.apiEndpoint" />
        </div>
      </div>

      <div class="flex items-center gap-2 flex-wrap">
        <UiButton variant="outline" size="sm" @click="$emit('open-problems')">
          <AlertTriangle class="w-3.5 h-3.5 text-amber-600" />
          <span class="tabular-nums">Problems ({{ problemCount }})</span>
        </UiButton>
        <select
          :value="autoRefreshSec"
          aria-label="自动刷新间隔"
          class="h-8 px-2.5 rounded-[6px] border border-zinc-200 bg-white text-xs text-zinc-700 font-medium outline-none cursor-pointer focus:border-zinc-900"
          @change="handleAutoRefreshChange"
        >
          <option :value="0">自动刷新: 关</option>
          <option :value="15">自动刷新: 15s</option>
          <option :value="30">自动刷新: 30s</option>
        </select>
        <UiButton variant="primary" size="sm" :disabled="loading" @click="$emit('refresh')">
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新集群</span>
        </UiButton>
      </div>
    </div>

    <!-- Partial cluster unreachable warning -->
    <UiInlineAlert
      v-if="partialWarning"
      variant="warning"
      title="部分集群状态同步受限"
      :description="partialWarning"
      dismissible
    />

    <!-- 4 Compact Engineering KPI Cells -->
    <div class="grid grid-cols-2 lg:grid-cols-4 border border-zinc-200 rounded-[6px] bg-white divide-y lg:divide-y-0 lg:divide-x divide-zinc-200">
      <div class="p-3.5">
        <span class="text-[11.5px] text-zinc-500 block">就绪节点</span>
        <div class="mt-1 flex items-baseline gap-1.5">
          <strong class="text-xl font-semibold text-zinc-900 tabular-nums">{{ readyNodeDisplay }}</strong>
          <span class="text-xs text-zinc-400 tabular-nums">/ {{ nodes.length }}</span>
        </div>
        <div class="mt-2">
          <ResourceMetricBar
            label="CPU"
            unit="%"
            :usage="clusterStats?.cpuUsage ?? avgCpu"
            :limit="100"
          />
        </div>
      </div>

      <div class="p-3.5">
        <span class="text-[11.5px] text-zinc-500 block">运行中 Pod</span>
        <div class="mt-1 flex items-baseline gap-1.5">
          <strong class="text-xl font-semibold text-zinc-900 tabular-nums">{{ runningPodDisplay }}</strong>
          <span class="text-xs text-zinc-400 tabular-nums">/ {{ pods.length }}</span>
        </div>
        <div class="mt-2">
          <ResourceMetricBar
            label="内存"
            unit="%"
            :usage="clusterStats?.memoryUsage ?? avgMemory"
            :limit="100"
          />
        </div>
      </div>

      <div class="p-3.5">
        <span class="text-[11.5px] text-zinc-500 block">工作负载总数</span>
        <div class="mt-1 text-xl font-semibold text-zinc-900 tabular-nums">
          {{ workloadDisplay }}
        </div>
        <div class="mt-2 text-xs text-zinc-500 flex items-center justify-between">
          <span>异常或降级</span>
          <span
            class="font-mono font-semibold tabular-nums"
            :class="abnormalWorkloads > 0 ? 'text-rose-600' : 'text-emerald-600'"
          >
            {{ abnormalWorkloads }}
          </span>
        </div>
      </div>

      <button
        type="button"
        class="p-3.5 text-left hover:bg-zinc-50 transition-colors cursor-pointer border-0 bg-transparent"
        @click="$emit('open-problems')"
      >
        <span class="text-[11.5px] text-zinc-500 block">诊断问题 (Problems)</span>
        <div
          class="mt-1 text-xl font-semibold tabular-nums"
          :class="problemCount > 0 ? 'text-amber-600' : 'text-zinc-900'"
        >
          {{ problemDisplay }}
        </div>
        <div class="mt-2 text-xs text-zinc-500">点击在底部面板定位异常</div>
      </button>
    </div>

    <!-- Compact ECharts Row -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
      <div class="lg:col-span-7 bg-white border border-zinc-200 rounded-[6px] p-4">
        <div class="flex items-center justify-between mb-2">
          <h2 class="text-xs font-semibold text-zinc-900 m-0">节点 CPU / 内存负载分布</h2>
          <span class="text-[11px] font-mono text-zinc-400 tabular-nums">Top {{ Math.min(6, nodes.length) }}</span>
        </div>
        <div ref="nodeChartEl" class="w-full h-[190px]" />
      </div>

      <div class="lg:col-span-5 bg-white border border-zinc-200 rounded-[6px] p-4">
        <div class="flex items-center justify-between mb-2">
          <h2 class="text-xs font-semibold text-zinc-900 m-0">Pod 相位健康分布</h2>
          <span class="text-[11px] font-mono text-zinc-400 tabular-nums">Total {{ pods.length }}</span>
        </div>
        <div ref="podChartEl" class="w-full h-[190px]" />
      </div>
    </div>

    <!-- Resource Explorer Table (6-State Matrix) -->
    <div class="space-y-2.5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <UiSegmented
            v-model="tableView"
            :options="[
              { label: 'Pod 实例', value: 'pods', count: filteredPods.length },
              { label: '集群节点', value: 'nodes', count: filteredNodes.length }
            ]"
          />

          <span
            v-if="selectedNamespace"
            class="inline-flex items-center gap-1 px-2 py-0.5 rounded-[4px] bg-zinc-100 border border-zinc-200 text-[11px] font-mono text-zinc-700"
          >
            <span>ns: {{ selectedNamespace }}</span>
            <button
              type="button"
              class="text-zinc-400 hover:text-zinc-900 border-0 bg-transparent p-0 cursor-pointer inline-flex items-center"
              title="清除命名空间过滤"
              @click="$emit('clear-namespace')"
            >
              <X class="w-3 h-3" />
            </button>
          </span>

          <span
            v-if="workloadFilter"
            class="inline-flex items-center gap-1 px-2 py-0.5 rounded-[4px] bg-zinc-900 text-white text-[11px] font-mono"
          >
            <span>负载: {{ workloadFilter }}</span>
            <button
              type="button"
              class="text-zinc-300 hover:text-white border-0 bg-transparent p-0 cursor-pointer inline-flex items-center"
              title="清除负载过滤"
              @click="$emit('clear-workload-filter')"
            >
              <X class="w-3 h-3" />
            </button>
          </span>
        </div>

        <div class="w-60">
          <UiInput v-model="searchKw" size="sm" placeholder="筛选名称、IP 或节点..." clearable>
            <template #prefix>
              <Search class="w-3.5 h-3.5" />
            </template>
          </UiInput>
        </div>
      </div>

      <ResourceTable
        v-if="tableView === 'pods'"
        :rows="podRows"
        :columns="podCols"
        :row-key="(row: PodRow) => `${row.namespace}/${row.name}`"
        :loading="loading"
        :error="error"
        :has-active-filters="Boolean(debouncedSearchKw.trim() || selectedNamespace || workloadFilter)"
        :last-updated-at="lastUpdatedAt"
        :watch-active="autoRefreshSec > 0"
        @refresh="$emit('refresh')"
        @clear-filters="clearFilters"
      >
        <template #cell-name="{ row }">
          <button
            type="button"
            class="font-mono font-semibold text-zinc-900 hover:underline text-left cursor-pointer border-0 bg-transparent p-0"
            @click="emitSelectPod(String(row.namespace), String(row.name), true)"
          >
            {{ row.name }}
          </button>
        </template>

        <template #cell-status="{ row }">
          <K8sStatusBadge :status="String(row.status)" />
        </template>

        <template #cell-ip="{ row }">
          <CopyableText :text="String(row.ip || '')" />
        </template>

        <template #cell-age="{ row }">
          <AgeText :fallback-age="String(row.age || '-')" />
        </template>

        <template #actions="{ row }">
          <div class="inline-flex items-center gap-1">
            <UiButton
              variant="ghost"
              size="sm"
              @click="emitSelectPod(String(row.namespace), String(row.name), false)"
            >
              检视
            </UiButton>
            <UiButton
              variant="outline"
              size="sm"
              @click="emitSelectPod(String(row.namespace), String(row.name), true)"
            >
              打开工作区
            </UiButton>
          </div>
        </template>
      </ResourceTable>

      <ResourceTable
        v-else
        :rows="nodeRows"
        :columns="nodeCols"
        row-key="name"
        :loading="loading"
        :error="error"
        :has-active-filters="Boolean(searchKw.trim())"
        :last-updated-at="lastUpdatedAt"
        :watch-active="autoRefreshSec > 0"
        @refresh="$emit('refresh')"
        @clear-filters="clearFilters"
      >
        <template #cell-name="{ row }">
          <button
            type="button"
            class="font-mono font-semibold text-zinc-900 hover:underline text-left cursor-pointer border-0 bg-transparent p-0"
            @click="emitSelectNode(String(row.name))"
          >
            {{ row.name }}
          </button>
        </template>

        <template #cell-status="{ row }">
          <K8sStatusBadge :status="String(row.status)" />
        </template>

        <template #cell-internalIP="{ row }">
          <CopyableText :text="String(row.internalIP || '')" />
        </template>

        <template #cell-cpuPercent="{ row }">
          <ResourceMetricBar label="CPU" unit="%" :usage="Number(row.cpuPercent || 0)" :limit="100" />
        </template>

        <template #cell-memoryPercent="{ row }">
          <ResourceMetricBar label="内存" unit="%" :usage="Number(row.memoryPercent || 0)" :limit="100" />
        </template>
      </ResourceTable>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import { AlertTriangle, RefreshCw, Search, X } from 'lucide-vue-next'
import type { Cluster, ClusterStats, NodeInfo, PodInfo, WorkloadInfo } from '@/api/kubernetes'
import { useCountUp } from '@/composables/motion'
import { SAAS_AXIS_LABEL, SAAS_AXIS_LINE, SAAS_SPLIT_LINE, SAAS_TOOLTIP } from '@/utils/echarts-theme'
import UiButton from '@/components/ui/UiButton.vue'
import UiInlineAlert from '@/components/ui/UiInlineAlert.vue'
import UiInput from '@/components/ui/UiInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import AgeText from '@/components/k8s/AgeText.vue'
import CopyableText from '@/components/k8s/CopyableText.vue'
import K8sStatusBadge from '@/components/k8s/K8sStatusBadge.vue'
import ResourceMetricBar from '@/components/k8s/ResourceMetricBar.vue'
import ResourceTable from '@/components/k8s/ResourceTable.vue'
import type { DataStateError, K8sColumn } from '@/components/k8s/types'

interface PodRow extends Record<string, unknown> {
  name: string
  namespace: string
  status: string
  ready: string
  restarts: number
  ip: string
  node: string
  age: string
}

interface NodeRow extends Record<string, unknown> {
  name: string
  status: string
  roles: string
  internalIP: string
  cpuPercent: number
  memoryPercent: number
  podSummary: string
}

const props = withDefaults(
  defineProps<{
    cluster: Cluster | null
    clusterStats: ClusterStats | null
    nodes: NodeInfo[]
    workloads: WorkloadInfo[]
    pods: PodInfo[]
    selectedNamespace: string
    workloadFilter?: string
    autoRefreshSec?: 0 | 15 | 30
    problemCount: number
    partialWarning: string
    loading: boolean
    error: DataStateError | null
    lastUpdatedAt: number | null
  }>(),
  {
    workloadFilter: '',
    autoRefreshSec: 0
  }
)

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'clear-namespace'): void
  (e: 'clear-workload-filter'): void
  (e: 'update:autoRefreshSec', val: 0 | 15 | 30): void
  (e: 'open-problems'): void
  (e: 'inspect-pod', pod: PodInfo, openWorkspace: boolean): void
  (e: 'inspect-node', node: NodeInfo): void
}>()

const handleAutoRefreshChange = (event: Event) => {
  const raw = Number((event.target as HTMLSelectElement).value)
  const next: 0 | 15 | 30 = raw === 15 ? 15 : raw === 30 ? 30 : 0
  emit('update:autoRefreshSec', next)
}

const rootRef = ref<HTMLElement>()
const nodeChartEl = ref<HTMLElement>()
const podChartEl = ref<HTMLElement>()

const tableView = ref<'pods' | 'nodes'>('pods')
const searchKw = ref('')
const debouncedSearchKw = ref('')
let searchTimer: ReturnType<typeof setTimeout> | undefined

watch(searchKw, (val) => {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    debouncedSearchKw.value = val
  }, 150)
})

const readyNodeCount = computed(() => props.nodes.filter((n) => n.status.toLowerCase() === 'ready').length)
const runningPodCount = computed(() => props.pods.filter((p) => p.status.toLowerCase() === 'running').length)
const abnormalWorkloads = computed(() =>
  props.workloads.filter((w) => {
    const s = String(w.status || '').toLowerCase()
    return s && s !== 'running' && s !== 'active' && s !== 'succeeded' && s !== 'completed'
  }).length
)

const readyNodeDisplay = useCountUp(readyNodeCount)
const runningPodDisplay = useCountUp(runningPodCount)
const workloadDisplay = useCountUp(() => props.workloads.length)
const problemDisplay = useCountUp(() => props.problemCount)

const avgCpu = computed(() =>
  props.nodes.length === 0 ? 0 : Math.round(props.nodes.reduce((a, b) => a + (b.cpuPercent ?? 0), 0) / props.nodes.length)
)
const avgMemory = computed(() =>
  props.nodes.length === 0 ? 0 : Math.round(props.nodes.reduce((a, b) => a + (b.memoryPercent ?? 0), 0) / props.nodes.length)
)

const filteredPods = computed(() => {
  const kw = debouncedSearchKw.value.trim().toLowerCase()
  const wf = (props.workloadFilter || '').trim().toLowerCase()
  return props.pods
    .filter((p) => !props.selectedNamespace || p.namespace === props.selectedNamespace)
    .filter((p) => !wf || p.name.toLowerCase().startsWith(`${wf}-`) || p.name.toLowerCase().includes(wf))
    .filter((p) => !kw || p.name.toLowerCase().includes(kw) || (p.ip || '').includes(kw) || (p.node || '').toLowerCase().includes(kw))
})

const filteredNodes = computed(() => {
  const kw = debouncedSearchKw.value.trim().toLowerCase()
  return props.nodes.filter((n) => !kw || n.name.toLowerCase().includes(kw) || (n.internalIP || '').includes(kw))
})

const podRows = computed<PodRow[]>(() =>
  filteredPods.value.map((p) => ({
    name: p.name,
    namespace: p.namespace,
    status: p.status,
    ready: p.ready,
    restarts: p.restarts,
    ip: p.ip,
    node: p.node,
    age: p.age
  }))
)

const nodeRows = computed<NodeRow[]>(() =>
  filteredNodes.value.map((n) => ({
    name: n.name,
    status: n.status,
    roles: n.roles,
    internalIP: n.internalIP,
    cpuPercent: Math.round(n.cpuPercent ?? 0),
    memoryPercent: Math.round(n.memoryPercent ?? 0),
    podSummary: `${n.podCount}/${n.podCapacity}`
  }))
)

const podCols: K8sColumn<PodRow>[] = [
  { key: 'name', label: 'Pod 名称', sortable: true, minWidth: '210px' },
  { key: 'namespace', label: '命名空间', sortable: true },
  { key: 'status', label: '状态', sortable: true },
  { key: 'ready', label: '就绪', numeric: true, align: 'center' },
  { key: 'restarts', label: '重启', sortable: true, numeric: true, align: 'right' },
  { key: 'ip', label: 'Pod IP', numeric: true },
  { key: 'node', label: '节点', sortable: true },
  { key: 'age', label: '存活', sortable: true, numeric: true }
]

const nodeCols: K8sColumn<NodeRow>[] = [
  { key: 'name', label: '节点名称', sortable: true, minWidth: '180px' },
  { key: 'status', label: '状态', sortable: true },
  { key: 'roles', label: '角色' },
  { key: 'internalIP', label: '内网 IP', numeric: true },
  { key: 'cpuPercent', label: 'CPU 水位', sortable: true, minWidth: '150px' },
  { key: 'memoryPercent', label: '内存水位', sortable: true, minWidth: '150px' },
  { key: 'podSummary', label: 'Pod 负载', numeric: true }
]

const clearFilters = () => {
  searchKw.value = ''
  debouncedSearchKw.value = ''
  emit('clear-namespace')
  emit('clear-workload-filter')
}

const emitSelectPod = (ns: string, name: string, openWorkspace: boolean) => {
  const pod = props.pods.find((p) => p.namespace === ns && p.name === name)
  if (pod) emit('inspect-pod', pod, openWorkspace)
}

const podStatusChartColor = (status: string): string => {
  const s = status.toLowerCase()
  if (s === 'running' || s === 'ready' || s === 'active') return '#10B981'
  if (s === 'pending' || s.includes('init') || s === 'containercreating' || s === 'terminating') return '#F59E0B'
  if (
    s === 'failed' ||
    s === 'crashloopbackoff' ||
    s === 'oomkilled' ||
    s === 'imagepullbackoff' ||
    s === 'errimagepull' ||
    s === 'error'
  ) {
    return '#EF4444'
  }
  if (s === 'succeeded' || s === 'completed') return '#0EA5E9'
  return '#A1A1AA'
}

const emitSelectNode = (name: string) => {
  const node = props.nodes.find((n) => n.name === name)
  if (node) emit('inspect-node', node)
}

const renderCharts = () => {
  if (nodeChartEl.value) {
    const chart = echarts.getInstanceByDom(nodeChartEl.value) || echarts.init(nodeChartEl.value)
    const topNodes = [...props.nodes].sort((a, b) => (b.cpuPercent ?? 0) - (a.cpuPercent ?? 0)).slice(0, 6)
    chart.setOption({
      color: ['#18181B', '#A1A1AA'],
      tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' }, ...SAAS_TOOLTIP },
      legend: { data: ['CPU %', '内存 %'], top: 0, right: 4, textStyle: { color: '#71717A', fontSize: 11.5 } },
      grid: { left: 6, right: 8, top: 30, bottom: 4, containLabel: true },
      xAxis: {
        type: 'category',
        data: topNodes.length > 0 ? topNodes.map((n) => n.name) : ['暂无节点'],
        axisLabel: { ...SAAS_AXIS_LABEL, hideOverlap: true },
        axisLine: SAAS_AXIS_LINE,
        axisTick: { show: false }
      },
      yAxis: {
        type: 'value',
        max: 100,
        axisLabel: { ...SAAS_AXIS_LABEL, formatter: '{value}%' },
        splitLine: SAAS_SPLIT_LINE
      },
      series: [
        {
          name: 'CPU %',
          type: 'bar',
          data: topNodes.length > 0 ? topNodes.map((n) => Math.round(n.cpuPercent ?? 0)) : [0],
          itemStyle: { color: '#18181B', borderRadius: [3, 3, 0, 0] },
          barMaxWidth: 20
        },
        {
          name: '内存 %',
          type: 'bar',
          data: topNodes.length > 0 ? topNodes.map((n) => Math.round(n.memoryPercent ?? 0)) : [0],
          itemStyle: { color: '#A1A1AA', borderRadius: [3, 3, 0, 0] },
          barMaxWidth: 20
        }
      ]
    })
  }

  if (podChartEl.value) {
    const chart = echarts.getInstanceByDom(podChartEl.value) || echarts.init(podChartEl.value)
    const map = new Map<string, number>()
    props.pods.forEach((p) => map.set(p.status || 'Unknown', (map.get(p.status || 'Unknown') || 0) + 1))
    const data = Array.from(map.entries()).map(([name, value]) => ({
      name,
      value,
      itemStyle: { color: podStatusChartColor(name) }
    }))
    chart.setOption({
      tooltip: { trigger: 'item', formatter: '{b}: {c} ({d}%)', ...SAAS_TOOLTIP },
      legend: { bottom: 0, left: 'center', icon: 'circle', itemWidth: 8, itemHeight: 8, textStyle: { color: '#71717A', fontSize: 11.5 } },
      series: [
        {
          type: 'pie',
          radius: ['52%', '74%'],
          center: ['50%', '42%'],
          itemStyle: { borderColor: '#FFFFFF', borderWidth: 2 },
          label: { show: false },
          data: data.length > 0 ? data : [{ name: '暂无数据', value: 0, itemStyle: { color: '#E4E4E7' } }]
        }
      ]
    })
  }
}

const resizeCharts = () => {
  if (nodeChartEl.value) echarts.getInstanceByDom(nodeChartEl.value)?.resize()
  if (podChartEl.value) echarts.getInstanceByDom(podChartEl.value)?.resize()
}

let resizeObserver: ResizeObserver | null = null

watch([() => props.nodes, () => props.pods], async () => {
  await nextTick()
  renderCharts()
})

onMounted(async () => {
  await nextTick()
  renderCharts()
  if (rootRef.value && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => resizeCharts())
    resizeObserver.observe(rootRef.value)
  }
})

onBeforeUnmount(() => {
  if (searchTimer) clearTimeout(searchTimer)
  resizeObserver?.disconnect()
  if (nodeChartEl.value) echarts.getInstanceByDom(nodeChartEl.value)?.dispose()
  if (podChartEl.value) echarts.getInstanceByDom(podChartEl.value)?.dispose()
})
</script>
