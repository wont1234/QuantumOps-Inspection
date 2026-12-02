<template>
  <div ref="overviewRoot" class="space-y-5 text-slate-900">
    <!-- Layer 3: 3D Spatial Hero Banner + Glass Control Strip -->
    <section class="relative overflow-hidden rounded-2xl border border-slate-200/90 bg-slate-50 shadow-[var(--shadow-sm)] min-h-[210px]">
      <K8sSpatialCanvas
        mode="hero"
        :particle-count="particleBudget"
        :health="clusterHealthDist"
      />

      <div class="relative z-10 p-6 flex flex-col gap-5 lg:flex-row lg:items-center lg:justify-between">
        <div class="mat-glass rounded-2xl p-5 max-w-2xl">
          <div class="flex items-center gap-2.5 flex-wrap">
            <UiBadge variant="primary" dot pulse>Kubernetes Control Plane</UiBadge>
            <UiBadge
              :variant="warningEventCount > 0 ? 'warning' : 'success'"
              dot
            >
              {{ warningEventCount > 0 ? `${warningEventCount} 条 Warning 事件` : '集群调度健康' }}
            </UiBadge>
          </div>

          <h1 class="mt-3 mb-0 text-xl sm:text-2xl font-bold tracking-tight text-slate-900">
            {{ selectedCluster ? (selectedCluster.alias || selectedCluster.name) : 'Kubernetes 集群控制台' }}
          </h1>
          <p class="mt-1.5 mb-0 text-[13px] text-slate-600 leading-relaxed">
            实时聚合节点算力水位、工作负载状态、Pod 实例运行态势与核心事件，点击任意 Pod 可直达 7-Tab 诊断工作台。
          </p>
        </div>

        <div class="mat-glass rounded-2xl p-4 flex flex-col sm:flex-row lg:flex-col xl:flex-row items-stretch sm:items-center gap-2.5 shrink-0">
          <ClusterSwitcher
            v-model="selectedClusterId"
            :clusters="clusters"
            :loading="clustersLoading"
          />

          <div class="flex items-center gap-2">
            <UiButton variant="outline" size="md" @click="router.push('/kubernetes/topology')">
              <GitFork class="w-4 h-4" />
              <span>拓扑视图</span>
            </UiButton>
            <UiButton variant="primary" size="md" :disabled="refreshing" @click="refreshClusterData">
              <RefreshCw class="w-4 h-4" :class="{ 'animate-spin': refreshing }" />
              <span>同步集群</span>
            </UiButton>
          </div>
        </div>
      </div>
    </section>

    <!-- Partial cluster or global error -->
    <UiInlineAlert
      v-if="partialClusterWarning"
      variant="warning"
      title="部分集群状态同步受限"
      :description="partialClusterWarning"
      dismissible
    />

    <!-- KPI Bento Cards with v-reveal & useCountUp -->
    <section class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
      <div v-reveal="0">
        <UiCard hoverable padding="md">
          <div class="flex items-start justify-between">
            <div>
              <span class="text-xs font-medium text-slate-500">就绪节点</span>
              <div class="mt-2 text-3xl font-bold text-slate-900 tabular-nums">
                {{ readyNodeDisplay }}
                <span class="text-sm font-medium text-slate-400">/ {{ nodes.length }}</span>
              </div>
            </div>
            <div class="w-10 h-10 rounded-xl bg-emerald-50 border border-emerald-100 text-emerald-600 flex items-center justify-center">
              <Cpu class="w-5 h-5" />
            </div>
          </div>
          <div class="mt-4">
            <ResourceMetricBar
              label="集群 CPU 使用率"
              unit="%"
              :usage="clusterStats?.cpuUsage ?? avgNodeCpuPercent"
              :request="55"
              :limit="100"
            />
          </div>
        </UiCard>
      </div>

      <div v-reveal="1">
        <UiCard hoverable padding="md">
          <div class="flex items-start justify-between">
            <div>
              <span class="text-xs font-medium text-slate-500">运行中 Pod</span>
              <div class="mt-2 text-3xl font-bold text-slate-900 tabular-nums">
                {{ runningPodDisplay }}
                <span class="text-sm font-medium text-slate-400">/ {{ pods.length }}</span>
              </div>
            </div>
            <div class="w-10 h-10 rounded-xl bg-blue-50 border border-blue-100 text-blue-600 flex items-center justify-center">
              <Boxes class="w-5 h-5" />
            </div>
          </div>
          <div class="mt-4">
            <ResourceMetricBar
              label="集群内存使用率"
              unit="%"
              :usage="clusterStats?.memoryUsage ?? avgNodeMemoryPercent"
              :request="60"
              :limit="100"
            />
          </div>
        </UiCard>
      </div>

      <div v-reveal="2">
        <UiCard hoverable padding="md">
          <div class="flex items-start justify-between">
            <div>
              <span class="text-xs font-medium text-slate-500">工作负载总数</span>
              <div class="mt-2 text-3xl font-bold text-slate-900 tabular-nums">
                {{ workloadTotalDisplay }}
              </div>
            </div>
            <div class="w-10 h-10 rounded-xl bg-indigo-50 border border-indigo-100 text-indigo-600 flex items-center justify-center">
              <Layers class="w-5 h-5" />
            </div>
          </div>
          <div class="mt-4 flex items-center justify-between text-xs text-slate-500">
            <span>异常或降级工作负载</span>
            <UiBadge :variant="abnormalWorkloadCount > 0 ? 'danger' : 'success'" dot>
              {{ abnormalWorkloadCount }} 项
            </UiBadge>
          </div>
        </UiCard>
      </div>

      <div v-reveal="3">
        <UiCard hoverable padding="md" class="cursor-pointer" @click="router.push('/kubernetes/events')">
          <div class="flex items-start justify-between">
            <div>
              <span class="text-xs font-medium text-slate-500">Warning 告警事件</span>
              <div
                class="mt-2 text-3xl font-bold tabular-nums"
                :class="warningEventCount > 0 ? 'text-amber-600' : 'text-slate-900'"
              >
                {{ warningEventDisplay }}
              </div>
            </div>
            <div
              class="w-10 h-10 rounded-xl border flex items-center justify-center"
              :class="warningEventCount > 0 ? 'bg-amber-50 border-amber-100 text-amber-600' : 'bg-slate-50 border-slate-200 text-slate-500'"
            >
              <AlertTriangle class="w-5 h-5" />
            </div>
          </div>
          <div class="mt-4 flex items-center justify-between text-xs text-slate-500">
            <span>最近事件总计 {{ events.length }} 条</span>
            <span class="text-blue-600 font-medium inline-flex items-center gap-1">
              查看事件中心 <ArrowRight class="w-3 h-3" />
            </span>
          </div>
        </UiCard>
      </div>
    </section>

    <!-- ECharts Analytics Row (with ResizeObserver) -->
    <section class="grid grid-cols-1 xl:grid-cols-12 gap-4">
      <UiCard padding="none" class="xl:col-span-7 overflow-hidden">
        <div class="px-5 py-4 border-b border-slate-100 flex items-center justify-between">
          <div>
            <h2 class="text-[15px] font-semibold text-slate-900 m-0">节点 CPU / 内存负载排行</h2>
            <p class="text-xs text-slate-500 mt-0.5 mb-0">按当前节点实时资源使用率聚合对比</p>
          </div>
          <UiButton variant="ghost" size="sm" @click="router.push('/kubernetes/nodes')">
            <span>节点管理</span>
            <ArrowRight class="w-3.5 h-3.5" />
          </UiButton>
        </div>
        <div class="p-5">
          <div ref="nodeLoadChartEl" class="w-full h-[250px]" />
        </div>
      </UiCard>

      <UiCard padding="none" class="xl:col-span-5 overflow-hidden">
        <div class="px-5 py-4 border-b border-slate-100 flex items-center justify-between">
          <div>
            <h2 class="text-[15px] font-semibold text-slate-900 m-0">Pod 运行相位分布</h2>
            <p class="text-xs text-slate-500 mt-0.5 mb-0">Running / Pending / Failed / Succeeded 实时占比</p>
          </div>
          <UiButton variant="ghost" size="sm" @click="router.push('/kubernetes/workloads')">
            <span>工作负载</span>
            <ArrowRight class="w-3.5 h-3.5" />
          </UiButton>
        </div>
        <div class="p-5">
          <div ref="podPhaseChartEl" class="w-full h-[250px]" />
        </div>
      </UiCard>
    </section>

    <!-- Interactive Resource Explorer (Pods / Nodes / Workloads) -->
    <section class="space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <UiTabs v-model="activeTab" :items="explorerTabs" />

        <div class="flex items-center gap-2.5 flex-wrap">
          <NamespaceSelector
            v-if="activeTab !== 'nodes'"
            v-model="selectedNamespaces"
            :namespaces="namespaces"
            :cluster-id="selectedClusterId"
          />
          <div class="w-56">
            <UiInput
              v-model="searchKeyword"
              placeholder="按名称、IP 或节点搜索..."
              clearable
            >
              <template #prefix>
                <Search class="w-3.5 h-3.5" />
              </template>
            </UiInput>
          </div>
        </div>
      </div>

      <!-- Pods ResourceTable -->
      <ResourceTable
        v-if="activeTab === 'pods'"
        :rows="filteredPodRows"
        :columns="podColumns"
        row-key="name"
        :loading="refreshing"
        :error="dataError"
        :has-active-filters="Boolean(searchKeyword.trim() || selectedNamespaces.length > 0)"
        :last-updated-at="lastUpdatedAt"
        :watch-active="true"
        :selectable="true"
        :batch-actions="podBatchActions"
        @refresh="refreshClusterData"
        @clear-filters="clearFilters"
      >
        <template #cell-name="{ row }">
          <button
            type="button"
            class="font-semibold text-blue-600 hover:text-blue-700 hover:underline text-left cursor-pointer border-0 bg-transparent p-0"
            @click="openPodDetail(String(row.namespace), String(row.name))"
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

        <template #cell-labels="{ row }">
          <LabelChips :labels="(row.labels as Record<string, string> | undefined)" :max-visible="2" />
        </template>

        <template #cell-age="{ row }">
          <AgeText :fallback-age="String(row.age || '-')" />
        </template>

        <template #actions="{ row }">
          <div class="inline-flex items-center gap-1.5">
            <UiButton
              variant="soft"
              size="sm"
              @click="openPodDetail(String(row.namespace), String(row.name))"
            >
              详情
            </UiButton>
            <UiButton
              variant="outline"
              size="sm"
              :readonly="isReadonly"
              @click="promptDeletePod(String(row.namespace), String(row.name))"
            >
              <Trash2 class="w-3.5 h-3.5 text-rose-600" />
            </UiButton>
          </div>
        </template>
      </ResourceTable>

      <!-- Nodes ResourceTable -->
      <ResourceTable
        v-else-if="activeTab === 'nodes'"
        :rows="filteredNodeRows"
        :columns="nodeColumns"
        row-key="name"
        :loading="refreshing"
        :error="dataError"
        :has-active-filters="Boolean(searchKeyword.trim())"
        :last-updated-at="lastUpdatedAt"
        :watch-active="true"
        @refresh="refreshClusterData"
        @clear-filters="clearFilters"
      >
        <template #cell-name="{ row }">
          <button
            type="button"
            class="font-semibold text-blue-600 hover:text-blue-700 hover:underline text-left cursor-pointer border-0 bg-transparent p-0"
            @click="openNodeDetail(String(row.name))"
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
          <ResourceMetricBar
            label="CPU"
            unit="%"
            :usage="Number(row.cpuPercent || 0)"
            :request="50"
            :limit="100"
          />
        </template>

        <template #cell-memoryPercent="{ row }">
          <ResourceMetricBar
            label="内存"
            unit="%"
            :usage="Number(row.memoryPercent || 0)"
            :request="60"
            :limit="100"
          />
        </template>

        <template #cell-age="{ row }">
          <AgeText :fallback-age="String(row.age || '-')" />
        </template>
      </ResourceTable>

      <!-- Workloads ResourceTable -->
      <ResourceTable
        v-else
        :rows="filteredWorkloadRows"
        :columns="workloadColumns"
        row-key="name"
        :loading="refreshing"
        :error="dataError"
        :has-active-filters="Boolean(searchKeyword.trim() || selectedNamespaces.length > 0)"
        :last-updated-at="lastUpdatedAt"
        :watch-active="true"
        @refresh="refreshClusterData"
        @clear-filters="clearFilters"
      >
        <template #cell-status="{ row }">
          <K8sStatusBadge :status="String(row.status || 'Running')" />
        </template>

        <template #cell-labels="{ row }">
          <LabelChips :labels="(row.labels as Record<string, string> | undefined)" :max-visible="2" />
        </template>

        <template #cell-age="{ row }">
          <AgeText :fallback-age="String(row.age || '-')" />
        </template>
      </ResourceTable>
    </section>

    <!-- Danger Confirm for Pod Delete / Restart -->
    <UiDangerConfirm
      v-model:open="deleteModalOpen"
      title="删除 Pod 实例"
      description="删除后若该 Pod 受控于 Deployment/StatefulSet，控制器将自动拉起新副本；独立 Pod 将被永久移除。"
      :resource-name="pendingDeletePod?.name || ''"
      confirm-label="确认删除 Pod"
      :action-status="deleteAction.status.value"
      :error-message="deleteAction.error.value"
      :readonly="isReadonly"
      @confirm="executeDeletePod"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import * as echarts from 'echarts'
import {
  AlertTriangle,
  ArrowRight,
  Boxes,
  Cpu,
  GitFork,
  Layers,
  RefreshCw,
  Search,
  Trash2
} from 'lucide-vue-next'
import request from '@/utils/request'
import {
  getClusterEvents,
  getClusterList,
  getClusterStats,
  getNamespaces,
  getNodes,
  getPods,
  getWorkloads,
  type Cluster,
  type ClusterStats,
  type EventInfo,
  type NamespaceInfo,
  type NodeInfo,
  type PodInfo,
  type WorkloadInfo
} from '@/api/kubernetes'
import { useAsyncAction, useCountUp } from '@/composables/motion'
import type { HealthDistribution } from '@/composables/three/useThreeScene'
import { useToast } from '@/composables/useToast'
import { isReadonlyUser } from '@/utils/readonly'
import {
  SAAS_AXIS_LABEL,
  SAAS_AXIS_LINE,
  SAAS_SPLIT_LINE,
  SAAS_TOOLTIP
} from '@/utils/echarts-theme'
import K8sSpatialCanvas from '@/components/three/K8sSpatialCanvas.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiDangerConfirm from '@/components/ui/UiDangerConfirm.vue'
import UiInlineAlert from '@/components/ui/UiInlineAlert.vue'
import UiInput from '@/components/ui/UiInput.vue'
import UiTabs, { type UiTabItem } from '@/components/ui/UiTabs.vue'
import AgeText from '@/components/k8s/AgeText.vue'
import ClusterSwitcher from '@/components/k8s/ClusterSwitcher.vue'
import CopyableText from '@/components/k8s/CopyableText.vue'
import K8sStatusBadge from '@/components/k8s/K8sStatusBadge.vue'
import LabelChips from '@/components/k8s/LabelChips.vue'
import NamespaceSelector from '@/components/k8s/NamespaceSelector.vue'
import ResourceMetricBar from '@/components/k8s/ResourceMetricBar.vue'
import ResourceTable from '@/components/k8s/ResourceTable.vue'
import { classifyApiError, type DataStateError, type K8sBatchAction, type K8sColumn } from '@/components/k8s/types'

interface PodTableRow extends Record<string, unknown> {
  name: string
  namespace: string
  status: string
  ready: string
  restarts: number
  ip: string
  node: string
  age: string
  labels?: Record<string, string>
}

interface NodeTableRow extends Record<string, unknown> {
  name: string
  status: string
  roles: string
  internalIP: string
  version: string
  cpuPercent: number
  memoryPercent: number
  podSummary: string
  age: string
}

interface WorkloadTableRow extends Record<string, unknown> {
  name: string
  namespace: string
  type: string
  status: string
  ready: string
  age: string
  labels?: Record<string, string>
}

const router = useRouter()
const toast = useToast()
const isReadonly = computed(() => isReadonlyUser())

const overviewRoot = ref<HTMLElement>()
const nodeLoadChartEl = ref<HTMLElement>()
const podPhaseChartEl = ref<HTMLElement>()

const clusters = ref<Cluster[]>([])
const clustersLoading = ref(false)
const selectedClusterId = ref<number | null>(null)
const clusterStats = ref<ClusterStats | null>(null)
const namespaces = ref<NamespaceInfo[]>([])
const nodes = ref<NodeInfo[]>([])
const pods = ref<PodInfo[]>([])
const workloads = ref<WorkloadInfo[]>([])
const events = ref<EventInfo[]>([])

const refreshing = ref(false)
const lastUpdatedAt = ref<number | null>(null)
const dataError = ref<DataStateError | null>(null)
const partialClusterWarning = ref('')

const activeTab = ref<string>('pods')
const selectedNamespaces = ref<string[]>([])
const searchKeyword = ref('')

const selectedCluster = computed(() =>
  clusters.value.find((c) => c.id === selectedClusterId.value) || null
)

const readyNodeCount = computed(() =>
  nodes.value.filter((n) => String(n.status).toLowerCase() === 'ready').length
)
const runningPodCount = computed(() =>
  pods.value.filter((p) => String(p.status).toLowerCase() === 'running').length
)
const abnormalWorkloadCount = computed(() =>
  workloads.value.filter((w) => {
    const s = String(w.status || '').toLowerCase()
    return s && s !== 'running' && s !== 'active' && s !== 'succeeded' && s !== 'completed'
  }).length
)
const warningEventCount = computed(() =>
  events.value.filter((e) => String(e.type).toLowerCase() === 'warning').length
)

const readyNodeDisplay = useCountUp(readyNodeCount)
const runningPodDisplay = useCountUp(runningPodCount)
const workloadTotalDisplay = useCountUp(() => workloads.value.length)
const warningEventDisplay = useCountUp(warningEventCount)

const avgNodeCpuPercent = computed(() => {
  if (nodes.value.length === 0) return 0
  const sum = nodes.value.reduce((acc, n) => acc + (n.cpuPercent ?? 0), 0)
  return Math.round(sum / nodes.value.length)
})

const avgNodeMemoryPercent = computed(() => {
  if (nodes.value.length === 0) return 0
  const sum = nodes.value.reduce((acc, n) => acc + (n.memoryPercent ?? 0), 0)
  return Math.round(sum / nodes.value.length)
})

const particleBudget = computed(() => {
  const scale = nodes.value.length * 40 + pods.value.length * 8
  return Math.max(800, Math.min(2800, scale || 1400))
})

const clusterHealthDist = computed<HealthDistribution>(() => {
  const healthy = Math.max(1, runningPodCount.value + readyNodeCount.value)
  const warning = warningEventCount.value
  const error = pods.value.filter((p) =>
    ['failed', 'crashloopbackoff', 'oomkilled', 'error'].includes(String(p.status).toLowerCase())
  ).length
  return { healthy, warning, error }
})

const explorerTabs = computed<UiTabItem[]>(() => [
  { key: 'pods', label: 'Pod 实例', badge: pods.value.length },
  { key: 'nodes', label: '集群节点', badge: nodes.value.length },
  { key: 'workloads', label: '工作负载', badge: workloads.value.length }
])

const podColumns: K8sColumn<PodTableRow>[] = [
  { key: 'name', label: 'Pod 名称', sortable: true, minWidth: '200px' },
  { key: 'namespace', label: '命名空间', sortable: true },
  { key: 'status', label: '状态', sortable: true },
  { key: 'ready', label: '就绪', numeric: true, align: 'center' },
  { key: 'restarts', label: '重启', sortable: true, numeric: true, align: 'right' },
  { key: 'ip', label: 'Pod IP', numeric: true },
  { key: 'node', label: '所在节点', sortable: true },
  { key: 'labels', label: '标签', defaultVisible: true },
  { key: 'age', label: '存活时长', sortable: true, numeric: true }
]

const nodeColumns: K8sColumn<NodeTableRow>[] = [
  { key: 'name', label: '节点名称', sortable: true, minWidth: '180px' },
  { key: 'status', label: '状态', sortable: true },
  { key: 'roles', label: '角色', sortable: true },
  { key: 'internalIP', label: '内网 IP', numeric: true },
  { key: 'cpuPercent', label: 'CPU 水位', sortable: true, minWidth: '160px' },
  { key: 'memoryPercent', label: '内存水位', sortable: true, minWidth: '160px' },
  { key: 'podSummary', label: 'Pod 负载', numeric: true },
  { key: 'age', label: '运行时长', numeric: true }
]

const workloadColumns: K8sColumn<WorkloadTableRow>[] = [
  { key: 'name', label: '负载名称', sortable: true, minWidth: '190px' },
  { key: 'type', label: '类型', sortable: true },
  { key: 'namespace', label: '命名空间', sortable: true },
  { key: 'status', label: '状态', sortable: true },
  { key: 'ready', label: '副本就绪', numeric: true, align: 'center' },
  { key: 'labels', label: '标签' },
  { key: 'age', label: '运行时长', numeric: true }
]

const filteredPodRows = computed<PodTableRow[]>(() => {
  const kw = searchKeyword.value.trim().toLowerCase()
  const nsSet = new Set(selectedNamespaces.value)
  return pods.value
    .filter((p) => (nsSet.size === 0 || nsSet.has(p.namespace)))
    .filter((p) => {
      if (!kw) return true
      return (
        p.name.toLowerCase().includes(kw) ||
        p.namespace.toLowerCase().includes(kw) ||
        (p.ip || '').toLowerCase().includes(kw) ||
        (p.node || '').toLowerCase().includes(kw)
      )
    })
    .map((p) => ({
      name: p.name,
      namespace: p.namespace,
      status: p.status,
      ready: p.ready,
      restarts: p.restarts,
      ip: p.ip,
      node: p.node,
      age: p.age,
      labels: p.labels
    }))
})

const filteredNodeRows = computed<NodeTableRow[]>(() => {
  const kw = searchKeyword.value.trim().toLowerCase()
  return nodes.value
    .filter((n) => {
      if (!kw) return true
      return n.name.toLowerCase().includes(kw) || (n.internalIP || '').toLowerCase().includes(kw)
    })
    .map((n) => ({
      name: n.name,
      status: n.status,
      roles: n.roles,
      internalIP: n.internalIP,
      version: n.version,
      cpuPercent: Math.round(n.cpuPercent ?? 0),
      memoryPercent: Math.round(n.memoryPercent ?? 0),
      podSummary: `${n.podCount}/${n.podCapacity}`,
      age: n.age
    }))
})

const filteredWorkloadRows = computed<WorkloadTableRow[]>(() => {
  const kw = searchKeyword.value.trim().toLowerCase()
  const nsSet = new Set(selectedNamespaces.value)
  return workloads.value
    .filter((w) => (nsSet.size === 0 || nsSet.has(w.namespace)))
    .filter((w) => !kw || w.name.toLowerCase().includes(kw) || w.type.toLowerCase().includes(kw))
    .map((w) => ({
      name: w.name,
      namespace: w.namespace,
      type: w.type,
      status: w.status || 'Running',
      ready: w.ready || `${w.available ?? 0}/${w.replicas ?? 0}`,
      age: w.age || '-',
      labels: w.labels
    }))
})

// Delete Pod workflow with UiDangerConfirm & useAsyncAction
const deleteModalOpen = ref(false)
const pendingDeletePod = ref<{ namespace: string; name: string } | null>(null)

const deleteAction = useAsyncAction(async (ns: string, name: string) => {
  if (!selectedClusterId.value) return
  await request({
    url: `/api/v1/plugins/kubernetes/resources/workloads/${encodeURIComponent(ns)}/${encodeURIComponent(name)}`,
    method: 'delete',
    params: { clusterId: selectedClusterId.value, type: 'pod' }
  })
})

const promptDeletePod = (namespace: string, name: string) => {
  pendingDeletePod.value = { namespace, name }
  deleteAction.reset()
  deleteModalOpen.value = true
}

const executeDeletePod = async () => {
  if (!pendingDeletePod.value) return
  const { namespace, name } = pendingDeletePod.value
  const tid = toast.pending(`正在删除 Pod ${name}...`)
  await deleteAction.execute(namespace, name)
  if (deleteAction.status.value === 'success') {
    toast.updateToast(tid, { status: 'success', title: `已删除 Pod ${name}` })
    deleteModalOpen.value = false
    await refreshClusterData()
  } else {
    toast.updateToast(tid, {
      status: 'error',
      title: `删除失败: ${name}`,
      description: deleteAction.error.value
    })
  }
}

const podBatchActions: K8sBatchAction<PodTableRow>[] = [
  {
    key: 'batch-delete',
    label: '批量删除 Pod',
    variant: 'destructive',
    readonlySensitive: true,
    onAction: async (rows) => {
      if (!selectedClusterId.value || rows.length === 0) return
      const tid = toast.pending(`正在删除 ${rows.length} 个 Pod...`)
      try {
        await Promise.all(
          rows.map((r) =>
            request({
              url: `/api/v1/plugins/kubernetes/resources/workloads/${encodeURIComponent(r.namespace)}/${encodeURIComponent(r.name)}`,
              method: 'delete',
              params: { clusterId: selectedClusterId.value, type: 'pod' }
            })
          )
        )
        toast.updateToast(tid, { status: 'success', title: `已批量删除 ${rows.length} 个 Pod` })
        await refreshClusterData()
      } catch (err: unknown) {
        const parsed = classifyApiError(err)
        toast.updateToast(tid, { status: 'error', title: '批量删除失败', description: parsed.message })
      }
    }
  }
]

const clearFilters = () => {
  searchKeyword.value = ''
  selectedNamespaces.value = []
}

const openPodDetail = (namespace: string, podName: string) => {
  if (!selectedClusterId.value) return
  void router.push(
    `/kubernetes/clusters/${selectedClusterId.value}/namespaces/${encodeURIComponent(namespace)}/pods/${encodeURIComponent(podName)}`
  )
}

const openNodeDetail = (nodeName: string) => {
  if (!selectedClusterId.value) return
  void router.push(`/kubernetes/clusters/${selectedClusterId.value}/nodes/${encodeURIComponent(nodeName)}`)
}

// Data Loading
const loadClusters = async () => {
  clustersLoading.value = true
  try {
    const res = await getClusterList()
    clusters.value = Array.isArray(res) ? res : []
    const offlineClusters = clusters.value.filter((c) => c.status !== 1)
    if (offlineClusters.length > 0 && offlineClusters.length < clusters.value.length) {
      partialClusterWarning.value = `有 ${offlineClusters.length} 个集群（${offlineClusters.map((c) => c.alias || c.name).join('、')}）当前处于离线或失联状态，其余正常集群仍可访问。`
    } else {
      partialClusterWarning.value = ''
    }
    if (clusters.value.length > 0 && selectedClusterId.value === null) {
      const online = clusters.value.find((c) => c.status === 1)
      selectedClusterId.value = (online || clusters.value[0]).id
    }
  } catch (err: unknown) {
    dataError.value = classifyApiError(err)
  } finally {
    clustersLoading.value = false
  }
}

const refreshClusterData = async () => {
  if (!selectedClusterId.value) return
  refreshing.value = true
  dataError.value = null
  const cid = selectedClusterId.value

  try {
    const [statsRes, nsRes, nodeRes, podRes, workloadRes, eventRes] = await Promise.allSettled([
      getClusterStats(cid),
      getNamespaces(cid),
      getNodes(cid),
      getPods(cid),
      getWorkloads(cid),
      getClusterEvents(cid)
    ])

    let allFailed = true
    if (statsRes.status === 'fulfilled') {
      clusterStats.value = statsRes.value
      allFailed = false
    }
    if (nsRes.status === 'fulfilled') {
      namespaces.value = Array.isArray(nsRes.value) ? nsRes.value : []
      allFailed = false
    }
    if (nodeRes.status === 'fulfilled') {
      nodes.value = Array.isArray(nodeRes.value) ? nodeRes.value : []
      allFailed = false
    }
    if (podRes.status === 'fulfilled') {
      pods.value = Array.isArray(podRes.value) ? podRes.value : []
      allFailed = false
    }
    if (workloadRes.status === 'fulfilled') {
      workloads.value = Array.isArray(workloadRes.value) ? workloadRes.value : []
      allFailed = false
    }
    if (eventRes.status === 'fulfilled') {
      events.value = Array.isArray(eventRes.value) ? eventRes.value : []
      allFailed = false
    }

    if (allFailed && nodeRes.status === 'rejected') {
      dataError.value = classifyApiError(nodeRes.reason)
    }
    lastUpdatedAt.value = Date.now()
    await nextTick()
    renderCharts()
  } catch (err: unknown) {
    dataError.value = classifyApiError(err)
  } finally {
    refreshing.value = false
  }
}

// ECharts rendering
const renderCharts = () => {
  if (nodeLoadChartEl.value) {
    const chart = echarts.getInstanceByDom(nodeLoadChartEl.value) || echarts.init(nodeLoadChartEl.value)
    const topNodes = [...nodes.value]
      .sort((a, b) => (b.cpuPercent ?? 0) - (a.cpuPercent ?? 0))
      .slice(0, 6)

    chart.setOption({
      color: ['#2563EB', '#0EA5E9'],
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        ...SAAS_TOOLTIP
      },
      legend: {
        data: ['CPU %', '内存 %'],
        top: 0,
        right: 4,
        textStyle: { color: '#64748B', fontSize: 12 }
      },
      grid: { left: 8, right: 12, top: 36, bottom: 6, containLabel: true },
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
          itemStyle: { color: '#2563EB', borderRadius: [4, 4, 0, 0] },
          barMaxWidth: 24
        },
        {
          name: '内存 %',
          type: 'bar',
          data: topNodes.length > 0 ? topNodes.map((n) => Math.round(n.memoryPercent ?? 0)) : [0],
          itemStyle: { color: '#0EA5E9', borderRadius: [4, 4, 0, 0] },
          barMaxWidth: 24
        }
      ]
    })
  }

  if (podPhaseChartEl.value) {
    const chart = echarts.getInstanceByDom(podPhaseChartEl.value) || echarts.init(podPhaseChartEl.value)
    const phaseCounts = new Map<string, number>()
    pods.value.forEach((p) => {
      const key = p.status || 'Unknown'
      phaseCounts.set(key, (phaseCounts.get(key) || 0) + 1)
    })
    const entries = Array.from(phaseCounts.entries()).map(([name, value]) => ({ name, value }))

    chart.setOption({
      color: ['#10B981', '#F59E0B', '#EF4444', '#0EA5E9', '#94A3B8'],
      tooltip: {
        trigger: 'item',
        formatter: '{b}: {c} ({d}%)',
        ...SAAS_TOOLTIP
      },
      legend: {
        bottom: 0,
        left: 'center',
        icon: 'circle',
        itemWidth: 8,
        itemHeight: 8,
        textStyle: { color: '#64748B', fontSize: 12 }
      },
      series: [
        {
          name: 'Pod 状态',
          type: 'pie',
          radius: ['54%', '76%'],
          center: ['50%', '44%'],
          itemStyle: { borderColor: '#FFFFFF', borderWidth: 3, borderRadius: 6 },
          label: { show: false },
          data: entries.length > 0 ? entries : [{ name: '暂无数据', value: 0 }]
        }
      ]
    })
  }
}

const resizeCharts = () => {
  if (nodeLoadChartEl.value) echarts.getInstanceByDom(nodeLoadChartEl.value)?.resize()
  if (podPhaseChartEl.value) echarts.getInstanceByDom(podPhaseChartEl.value)?.resize()
}

let chartResizeObserver: ResizeObserver | null = null

watch(selectedClusterId, (val) => {
  if (val !== null) {
    selectedNamespaces.value = []
    void refreshClusterData()
  }
})

onMounted(async () => {
  await loadClusters()
  if (selectedClusterId.value !== null) {
    await refreshClusterData()
  } else {
    await nextTick()
    renderCharts()
  }

  window.addEventListener('resize', resizeCharts)
  if (overviewRoot.value && typeof ResizeObserver !== 'undefined') {
    chartResizeObserver = new ResizeObserver(() => resizeCharts())
    chartResizeObserver.observe(overviewRoot.value)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', resizeCharts)
  chartResizeObserver?.disconnect()
  if (nodeLoadChartEl.value) echarts.getInstanceByDom(nodeLoadChartEl.value)?.dispose()
  if (podPhaseChartEl.value) echarts.getInstanceByDom(podPhaseChartEl.value)?.dispose()
})
</script>
