<template>
  <div ref="podRoot" class="space-y-4 text-slate-900">
    <!-- Top Header -->
    <UiPageHeader
      :title="podName"
      :subtitle="`Cluster #${clusterId} · Namespace ${namespace}`"
    >
      <template #icon>
        <Box class="w-5 h-5" />
      </template>
      <template #meta>
        <K8sStatusBadge v-if="podModel" :status="podModel.phase" />
        <UiBadge variant="neutral" class="tabular-nums">
          就绪 {{ podModel?.readyText || '-' }}
        </UiBadge>
        <UiBadge :variant="(podModel?.restarts ?? 0) > 0 ? 'warning' : 'neutral'" class="tabular-nums">
          重启 {{ podModel?.restarts ?? 0 }}
        </UiBadge>
      </template>
      <template #actions>
        <UiButton variant="outline" size="sm" @click="router.back()">
          <ArrowLeft class="w-3.5 h-3.5" />
          <span>返回</span>
        </UiButton>
        <UiButton variant="outline" size="sm" :disabled="loading" @click="loadAll">
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新</span>
        </UiButton>
        <UiButton
          variant="destructive"
          size="sm"
          :readonly="isReadonly"
          @click="confirmOpen = true"
        >
          <Trash2 class="w-3.5 h-3.5" />
          <span>删除重建</span>
        </UiButton>
      </template>
    </UiPageHeader>

    <div v-if="loading && !podModel">
      <UiSkeleton variant="card" />
    </div>

    <UiErrorState
      v-else-if="errorState && !podModel"
      :kind="errorState.kind"
      :message="errorState.message"
      @retry="loadAll"
    />

    <template v-else-if="podModel">
      <!-- 7-Tab Pod Workspace -->
      <div class="mat-surface-card px-5 pt-2">
        <UiTabs v-model="activeTab" :items="tabItems" />
      </div>

      <!-- Tab 1: 概览 -->
      <div v-if="activeTab === 'overview'" class="space-y-4">
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
          <UiCard padding="sm">
            <span class="text-xs text-slate-500 block">Pod IP</span>
            <div class="mt-1.5">
              <CopyableText :text="podModel.podIP" />
            </div>
          </UiCard>
          <UiCard padding="sm">
            <span class="text-xs text-slate-500 block">所在节点</span>
            <div class="mt-1.5">
              <CopyableText :text="podModel.nodeName" />
            </div>
          </UiCard>
          <UiCard padding="sm">
            <span class="text-xs text-slate-500 block">QoS / 重启策略</span>
            <div class="mt-1.5 text-sm font-semibold text-slate-900">
              {{ podModel.qosClass || '-' }} · {{ podModel.restartPolicy || '-' }}
            </div>
          </UiCard>
          <UiCard padding="sm">
            <span class="text-xs text-slate-500 block">创建时间</span>
            <div class="mt-1.5">
              <AgeText :timestamp="podModel.creationTimestamp" />
            </div>
          </UiCard>
        </div>

        <UiCard padding="md">
          <h3 class="text-sm font-semibold text-slate-900 mt-0 mb-3">标签与属主引用</h3>
          <div class="space-y-3">
            <div>
              <span class="text-xs text-slate-500 block mb-1.5">Labels</span>
              <LabelChips :labels="podModel.labels" :max-visible="8" />
            </div>
            <div v-if="podModel.owners.length > 0">
              <span class="text-xs text-slate-500 block mb-1.5">Owner References</span>
              <div class="flex flex-wrap gap-2">
                <UiBadge v-for="owner in podModel.owners" :key="owner.name" variant="primary">
                  {{ owner.kind }}/{{ owner.name }}
                </UiBadge>
              </div>
            </div>
          </div>
        </UiCard>

        <UiCard padding="none" class="overflow-hidden">
          <div class="px-5 py-3.5 border-b border-slate-100 font-semibold text-sm text-slate-900">
            Pod Conditions 状态条件
          </div>
          <div class="overflow-x-auto bg-white">
            <table class="w-full border-collapse text-left text-xs">
              <thead>
                <tr class="bg-slate-50 border-b border-slate-200 text-slate-600">
                  <th class="px-4 py-2.5">类型</th>
                  <th class="px-4 py-2.5">状态</th>
                  <th class="px-4 py-2.5">更新时间</th>
                  <th class="px-4 py-2.5">原因</th>
                  <th class="px-4 py-2.5">说明</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100">
                <tr v-for="cond in podModel.conditions" :key="cond.type" class="hover:bg-slate-50">
                  <td class="px-4 py-2.5 font-medium text-slate-900">{{ cond.type }}</td>
                  <td class="px-4 py-2.5">
                    <UiBadge :variant="cond.status === 'True' ? 'success' : 'danger'" dot>
                      {{ cond.status }}
                    </UiBadge>
                  </td>
                  <td class="px-4 py-2.5">
                    <AgeText :timestamp="cond.lastTransitionTime" />
                  </td>
                  <td class="px-4 py-2.5 font-mono text-slate-600">{{ cond.reason || '-' }}</td>
                  <td class="px-4 py-2.5 text-slate-600">{{ cond.message || '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </UiCard>
      </div>

      <!-- Tab 2: 容器 -->
      <div v-else-if="activeTab === 'containers'" class="space-y-4">
        <UiCard v-for="c in podModel.containers" :key="c.name" padding="md">
          <div class="flex flex-wrap items-center justify-between gap-3 pb-3 border-b border-slate-100">
            <div class="flex items-center gap-2.5">
              <span class="text-sm font-semibold text-slate-900">{{ c.name }}</span>
              <K8sStatusBadge :status="c.state" />
              <UiBadge variant="neutral" class="tabular-nums">重启 {{ c.restartCount }}</UiBadge>
            </div>
            <CopyableText :text="c.image" />
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-4 mt-4">
            <ResourceMetricBar
              label="CPU 配额 (mCores)"
              unit="m"
              :usage="c.cpuUsage"
              :request="c.cpuRequest"
              :limit="c.cpuLimit"
            />
            <ResourceMetricBar
              label="内存配额 (MiB)"
              unit="Mi"
              :usage="c.memoryUsage"
              :request="c.memoryRequest"
              :limit="c.memoryLimit"
            />
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-4 mt-4 text-xs">
            <div class="rounded-lg border border-slate-100 bg-slate-50/60 p-3">
              <div class="font-semibold text-slate-700 mb-2">端口与探针</div>
              <div v-if="c.ports.length > 0" class="flex flex-wrap gap-1.5 mb-2">
                <UiBadge v-for="port in c.ports" :key="`${port.containerPort}-${port.protocol}`" variant="info">
                  {{ port.name ? `${port.name}:` : '' }}{{ port.containerPort }}/{{ port.protocol || 'TCP' }}
                </UiBadge>
              </div>
              <div v-if="c.probes.length > 0" class="space-y-1 text-slate-600 font-mono">
                <div v-for="p in c.probes" :key="p.type">{{ p.type }}: {{ p.summary }}</div>
              </div>
              <div v-if="c.ports.length === 0 && c.probes.length === 0" class="text-slate-400">无端口/探针配置</div>
            </div>

            <div class="rounded-lg border border-slate-100 bg-slate-50/60 p-3">
              <div class="font-semibold text-slate-700 mb-2">环境变量 ({{ c.env.length }})</div>
              <div v-if="c.env.length > 0" class="max-h-28 overflow-y-auto space-y-1 font-mono text-[11.5px]">
                <div v-for="e in c.env" :key="e.name" class="truncate">
                  <span class="text-slate-500">{{ e.name }}=</span>
                  <span class="text-slate-800">{{ e.value || e.valueFromSummary || '-' }}</span>
                </div>
              </div>
              <div v-else class="text-slate-400">暂无环境变量</div>
            </div>
          </div>
        </UiCard>
      </div>

      <!-- Tab 3: 监控 -->
      <div v-else-if="activeTab === 'metrics'">
        <UiCard padding="md">
          <h3 class="text-sm font-semibold text-slate-900 mt-0 mb-1">容器资源 Request / Limit 对比</h3>
          <p class="text-xs text-slate-500 mt-0 mb-4">按当前 Pod 各容器 Spec 配额汇总</p>
          <div ref="containerChartEl" class="w-full h-[300px]" />
        </UiCard>
      </div>

      <!-- Tab 4: 日志 -->
      <LogViewer
        v-else-if="activeTab === 'logs'"
        :cluster-id="clusterId"
        :namespace="namespace"
        :pod-name="podName"
        :containers="containerNames"
      />

      <!-- Tab 5: 终端 -->
      <PodTerminal
        v-else-if="activeTab === 'terminal'"
        :cluster-id="clusterId"
        :namespace="namespace"
        :pod-name="podName"
        :containers="containerNames"
        :readonly="isReadonly"
      />

      <!-- Tab 6: 事件 -->
      <EventTimeline
        v-else-if="activeTab === 'events'"
        :events="podEvents"
        :loading="eventsLoading"
        @retry="loadPodEvents"
      />

      <!-- Tab 7: YAML -->
      <YamlViewer
        v-else-if="activeTab === 'yaml'"
        :yaml-content="yamlContent"
        :title="`${podName}.yaml`"
        :editable="false"
        :filename="`${podName}.yaml`"
      />
    </template>

    <UiDangerConfirm
      v-model:open="confirmOpen"
      title="删除 Pod 实例"
      description="删除操作不可逆，若该 Pod 由控制器管理，将立即触发重建。"
      :resource-name="podName"
      confirm-label="确认删除"
      :action-status="deleteAction.status.value"
      :error-message="deleteAction.error.value"
      :readonly="isReadonly"
      @confirm="handleDeletePod"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import * as echarts from 'echarts'
import * as yaml from 'js-yaml'
import {
  Activity,
  ArrowLeft,
  Box,
  Cpu,
  FileCode2,
  FileText,
  Radar,
  RefreshCw,
  Terminal,
  Trash2
} from 'lucide-vue-next'
import request from '@/utils/request'
import { type EventInfo } from '@/api/kubernetes'
import { useAsyncAction } from '@/composables/motion'
import { useToast } from '@/composables/useToast'
import { isReadonlyUser } from '@/utils/readonly'
import { SAAS_AXIS_LABEL, SAAS_AXIS_LINE, SAAS_SPLIT_LINE, SAAS_TOOLTIP } from '@/utils/echarts-theme'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiDangerConfirm from '@/components/ui/UiDangerConfirm.vue'
import UiErrorState from '@/components/ui/UiErrorState.vue'
import UiPageHeader from '@/components/ui/UiPageHeader.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import UiTabs, { type UiTabItem } from '@/components/ui/UiTabs.vue'
import AgeText from '@/components/k8s/AgeText.vue'
import CopyableText from '@/components/k8s/CopyableText.vue'
import EventTimeline from '@/components/k8s/EventTimeline.vue'
import K8sStatusBadge from '@/components/k8s/K8sStatusBadge.vue'
import LabelChips from '@/components/k8s/LabelChips.vue'
import LogViewer from '@/components/k8s/LogViewer.vue'
import PodTerminal from '@/components/k8s/PodTerminal.vue'
import ResourceMetricBar from '@/components/k8s/ResourceMetricBar.vue'
import YamlViewer from '@/components/k8s/YamlViewer.vue'
import {
  classifyApiError,
  type DataStateError,
  type PodContainerEnv,
  type PodContainerItem,
  type PodContainerPort,
  type PodContainerProbe,
  type PodDetailModel
} from '@/components/k8s/types'

const route = useRoute()
const router = useRouter()
const toast = useToast()

const clusterId = computed(() => Number(route.params.clusterId) || 0)
const namespace = computed(() => String(route.params.namespace || 'default'))
const podName = computed(() => String(route.params.podName || ''))
const isReadonly = computed(() => isReadonlyUser())

const podRoot = ref<HTMLElement>()
const containerChartEl = ref<HTMLElement>()

const activeTab = ref<string>('overview')
const loading = ref(false)
const eventsLoading = ref(false)
const errorState = ref<DataStateError | null>(null)
const podModel = ref<PodDetailModel | null>(null)
const podEvents = ref<EventInfo[]>([])
const yamlContent = ref('')
const confirmOpen = ref(false)

const tabItems = computed<UiTabItem[]>(() => [
  { key: 'overview', label: '概览', icon: Box },
  { key: 'containers', label: '容器', badge: podModel.value?.containers.length ?? 0, icon: Cpu },
  { key: 'metrics', label: '监控', icon: Activity },
  { key: 'logs', label: '日志', icon: FileText },
  { key: 'terminal', label: '终端', icon: Terminal },
  { key: 'events', label: '事件', badge: podEvents.value.length, icon: Radar },
  { key: 'yaml', label: 'YAML', icon: FileCode2 }
])

const containerNames = computed(() =>
  (podModel.value?.containers || []).map((c) => c.name)
)

function parseCpuMillicores(raw: unknown): number {
  const s = String(raw || '').trim()
  if (!s) return 0
  if (s.endsWith('m')) return Number(s.slice(0, -1)) || 0
  const num = Number(s)
  return Number.isFinite(num) ? num * 1000 : 0
}

function parseMemoryMiB(raw: unknown): number {
  const s = String(raw || '').trim()
  if (!s) return 0
  if (s.endsWith('Gi')) return (Number(s.slice(0, -2)) || 0) * 1024
  if (s.endsWith('Mi')) return Number(s.slice(0, -2)) || 0
  if (s.endsWith('Ki')) return Math.round((Number(s.slice(0, -2)) || 0) / 1024)
  return Number(s) || 0
}

function asRecord(v: unknown): Record<string, unknown> {
  return typeof v === 'object' && v !== null ? (v as Record<string, unknown>) : {}
}

function asStringRecord(v: unknown): Record<string, string> {
  const rec = asRecord(v)
  const out: Record<string, string> = {}
  Object.entries(rec).forEach(([k, val]) => {
    out[k] = String(val ?? '')
  })
  return out
}

function normalizePodDetail(raw: unknown): PodDetailModel {
  const root = asRecord(raw)
  const metadata = asRecord(root.metadata)
  const spec = asRecord(root.spec)
  const status = asRecord(root.status)
  const specContainers = Array.isArray(spec.containers) ? spec.containers : []
  const statusContainers = Array.isArray(status.containerStatuses) ? status.containerStatuses : []

  const containers: PodContainerItem[] = specContainers.map((item) => {
    const c = asRecord(item)
    const cname = String(c.name || '')
    const cStatus = statusContainers.find((s) => asRecord(s).name === cname)
    const cStatusRec = asRecord(cStatus)
    const stateObj = asRecord(cStatusRec.state)
    const stateKey = Object.keys(stateObj)[0] || String(status.phase || 'Unknown')
    const stateDetail = asRecord(stateObj[stateKey])

    const resources = asRecord(c.resources)
    const req = asRecord(resources.requests)
    const lim = asRecord(resources.limits)

    const ports: PodContainerPort[] = Array.isArray(c.ports)
      ? c.ports.map((p) => {
          const pr = asRecord(p)
          return {
            name: typeof pr.name === 'string' ? pr.name : undefined,
            containerPort: Number(pr.containerPort || 0),
            protocol: typeof pr.protocol === 'string' ? pr.protocol : 'TCP'
          }
        })
      : []

    const env: PodContainerEnv[] = Array.isArray(c.env)
      ? c.env.map((e) => {
          const er = asRecord(e)
          return {
            name: String(er.name || ''),
            value: typeof er.value === 'string' ? er.value : undefined,
            valueFromSummary: er.valueFrom ? 'Secret/ConfigMap 引用' : undefined
          }
        })
      : []

    const probes: PodContainerProbe[] = []
    if (c.livenessProbe) probes.push({ type: 'liveness', summary: '已配置存活探针' })
    if (c.readinessProbe) probes.push({ type: 'readiness', summary: '已配置就绪探针' })
    if (c.startupProbe) probes.push({ type: 'startup', summary: '已配置启动探针' })

    const volumeMounts = Array.isArray(c.volumeMounts)
      ? c.volumeMounts.map((v) => {
          const vr = asRecord(v)
          return {
            name: String(vr.name || ''),
            mountPath: String(vr.mountPath || ''),
            readOnly: Boolean(vr.readOnly)
          }
        })
      : []

    return {
      name: cname,
      image: String(c.image || '-'),
      ready: Boolean(cStatusRec.ready),
      restartCount: Number(cStatusRec.restartCount || 0),
      state: String(stateDetail.reason || stateKey),
      stateReason: typeof stateDetail.reason === 'string' ? stateDetail.reason : undefined,
      cpuUsage: 0,
      cpuRequest: parseCpuMillicores(req.cpu),
      cpuLimit: parseCpuMillicores(lim.cpu),
      memoryUsage: 0,
      memoryRequest: parseMemoryMiB(req.memory),
      memoryLimit: parseMemoryMiB(lim.memory),
      ports,
      env,
      probes,
      volumeMounts
    }
  })

  const readyCount = containers.filter((c) => c.ready).length
  const totalRestarts = containers.reduce((sum, c) => sum + c.restartCount, 0)

  const conditions = Array.isArray(status.conditions)
    ? status.conditions.map((cond) => {
        const cr = asRecord(cond)
        return {
          type: String(cr.type || ''),
          status: String(cr.status || 'Unknown'),
          lastTransitionTime: typeof cr.lastTransitionTime === 'string' ? cr.lastTransitionTime : undefined,
          reason: typeof cr.reason === 'string' ? cr.reason : undefined,
          message: typeof cr.message === 'string' ? cr.message : undefined
        }
      })
    : []

  const owners = Array.isArray(metadata.ownerReferences)
    ? metadata.ownerReferences.map((o) => {
        const or = asRecord(o)
        return {
          kind: String(or.kind || ''),
          name: String(or.name || ''),
          uid: typeof or.uid === 'string' ? or.uid : undefined
        }
      })
    : []

  return {
    name: String(metadata.name || podName.value),
    namespace: String(metadata.namespace || namespace.value),
    phase: String(status.phase || 'Unknown'),
    readyText: `${readyCount}/${containers.length}`,
    restarts: totalRestarts,
    podIP: String(status.podIP || '-'),
    hostIP: String(status.hostIP || '-'),
    nodeName: String(spec.nodeName || '-'),
    qosClass: String(status.qosClass || '-'),
    restartPolicy: String(spec.restartPolicy || '-'),
    serviceAccount: String(spec.serviceAccountName || 'default'),
    creationTimestamp: String(metadata.creationTimestamp || ''),
    labels: asStringRecord(metadata.labels),
    annotations: asStringRecord(metadata.annotations),
    conditions,
    owners,
    containers,
    rawJson: root
  }
}

const loadPodDetail = async () => {
  if (!clusterId.value || !podName.value) return
  loading.value = true
  errorState.value = null
  try {
    const res = await request<unknown>({
      url: `/api/v1/plugins/kubernetes/resources/pods/${encodeURIComponent(namespace.value)}/${encodeURIComponent(podName.value)}`,
      method: 'get',
      params: { clusterId: clusterId.value }
    })
    podModel.value = normalizePodDetail(res)
    yamlContent.value = yaml.dump(podModel.value.rawJson, { noRefs: true })
  } catch (err: unknown) {
    errorState.value = classifyApiError(err)
  } finally {
    loading.value = false
  }
}

const loadPodEvents = async () => {
  if (!clusterId.value || !podName.value) return
  eventsLoading.value = true
  try {
    const res = await request<EventInfo[]>({
      url: `/api/v1/plugins/kubernetes/resources/pods/${encodeURIComponent(namespace.value)}/${encodeURIComponent(podName.value)}/events`,
      method: 'get',
      params: { clusterId: clusterId.value }
    })
    podEvents.value = Array.isArray(res) ? res : []
  } catch {
    podEvents.value = []
  } finally {
    eventsLoading.value = false
  }
}

const loadAll = async () => {
  await Promise.all([loadPodDetail(), loadPodEvents()])
}

const deleteAction = useAsyncAction(async () => {
  await request({
    url: `/api/v1/plugins/kubernetes/resources/workloads/${encodeURIComponent(namespace.value)}/${encodeURIComponent(podName.value)}`,
    method: 'delete',
    params: { clusterId: clusterId.value, type: 'pod' }
  })
})

const handleDeletePod = async () => {
  const tid = toast.pending(`正在删除 Pod ${podName.value}...`)
  await deleteAction.execute()
  if (deleteAction.status.value === 'success') {
    toast.updateToast(tid, { status: 'success', title: `已删除 Pod ${podName.value}` })
    confirmOpen.value = false
    router.back()
  } else {
    toast.updateToast(tid, {
      status: 'error',
      title: '删除 Pod 失败',
      description: deleteAction.error.value
    })
  }
}

const renderContainerChart = () => {
  if (!containerChartEl.value || !podModel.value) return
  const chart = echarts.getInstanceByDom(containerChartEl.value) || echarts.init(containerChartEl.value)
  const list = podModel.value.containers
  chart.setOption({
    color: ['#2563EB', '#93C5FD', '#10B981', '#A7F3D0'],
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' }, ...SAAS_TOOLTIP },
    legend: {
      data: ['CPU Request (m)', 'CPU Limit (m)', '内存 Request (Mi)', '内存 Limit (Mi)'],
      top: 0,
      textStyle: { color: '#64748B', fontSize: 12 }
    },
    grid: { left: 10, right: 12, top: 42, bottom: 8, containLabel: true },
    xAxis: {
      type: 'category',
      data: list.map((c) => c.name),
      axisLabel: SAAS_AXIS_LABEL,
      axisLine: SAAS_AXIS_LINE,
      axisTick: { show: false }
    },
    yAxis: {
      type: 'value',
      axisLabel: SAAS_AXIS_LABEL,
      splitLine: SAAS_SPLIT_LINE
    },
    series: [
      { name: 'CPU Request (m)', type: 'bar', data: list.map((c) => c.cpuRequest), barMaxWidth: 24 },
      { name: 'CPU Limit (m)', type: 'bar', data: list.map((c) => c.cpuLimit), barMaxWidth: 24 },
      { name: '内存 Request (Mi)', type: 'bar', data: list.map((c) => c.memoryRequest), barMaxWidth: 24 },
      { name: '内存 Limit (Mi)', type: 'bar', data: list.map((c) => c.memoryLimit), barMaxWidth: 24 }
    ]
  })
}

watch(activeTab, async (tab) => {
  if (tab === 'metrics') {
    await nextTick()
    renderContainerChart()
  }
})

let resizeObserver: ResizeObserver | null = null

onMounted(() => {
  void loadAll()
  if (podRoot.value && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      if (containerChartEl.value) {
        echarts.getInstanceByDom(containerChartEl.value)?.resize()
      }
    })
    resizeObserver.observe(podRoot.value)
  }
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  if (containerChartEl.value) {
    echarts.getInstanceByDom(containerChartEl.value)?.dispose()
  }
})
</script>
