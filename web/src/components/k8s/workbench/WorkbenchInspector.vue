<template>
  <aside
    class="shrink-0 h-full bg-[#FAFAFA] border-l border-zinc-200 flex flex-col overflow-hidden"
    :style="{ width: `${width}px` }"
    aria-label="上下文属性检查器"
  >
    <!-- Header -->
    <div class="h-9 px-3 border-b border-zinc-200 flex items-center justify-between gap-2 shrink-0">
      <span class="text-[11px] font-semibold uppercase tracking-wider text-zinc-500">
        Inspector
      </span>
      <button
        type="button"
        class="w-6 h-6 rounded-[4px] text-zinc-500 hover:bg-zinc-200/70 hover:text-zinc-900 inline-flex items-center justify-center cursor-pointer border-0 bg-transparent"
        title="收起属性面板 (Ctrl+I)"
        @click="$emit('collapse')"
      >
        <PanelRightClose class="w-3.5 h-3.5" />
      </button>
    </div>

    <div v-if="!resource" class="flex-1 flex flex-col items-center justify-center p-6 text-center text-xs text-zinc-500">
      <Info class="w-5 h-5 text-zinc-400 mb-2" />
      <p class="m-0 font-medium text-zinc-700">未选中资源</p>
      <p class="mt-1 mb-0 text-zinc-400">在资源树或列表点击 Pod / 节点 / 工作负载即可在此查看上下文属性与操作。</p>
    </div>

    <div v-else class="flex-1 min-h-0 overflow-y-auto divide-y divide-zinc-200 text-xs">
      <!-- Resource Identity -->
      <div class="p-3.5 bg-white space-y-2.5">
        <div class="flex items-center justify-between gap-2">
          <span class="font-mono text-[10.5px] uppercase tracking-wider px-1.5 py-0.5 rounded-[4px] bg-zinc-100 border border-zinc-200 text-zinc-700">
            {{ kindLabel }}
          </span>
          <K8sStatusBadge :status="statusText" />
        </div>

        <div class="text-sm font-semibold text-zinc-900 min-w-0">
          <CopyableText :text="resourceName" :mono="false" />
        </div>

        <!-- Quick Actions -->
        <div v-if="resource.kind === 'pod'" class="pt-1 grid grid-cols-2 gap-1.5">
          <UiButton variant="outline" size="sm" class="w-full" @click="$emit('open-pod-tab', resource.data, 'pod-overview')">
            概览
          </UiButton>
          <UiButton variant="outline" size="sm" class="w-full" @click="$emit('open-pod-tab', resource.data, 'pod-logs')">
            日志
          </UiButton>
          <UiButton
            variant="outline"
            size="sm"
            class="w-full"
            :readonly="readonly"
            @click="$emit('open-pod-tab', resource.data, 'pod-terminal')"
          >
            终端
          </UiButton>
          <UiButton variant="outline" size="sm" class="w-full" @click="$emit('open-pod-tab', resource.data, 'pod-yaml')">
            YAML
          </UiButton>
          <UiButton
            variant="destructive"
            size="sm"
            class="w-full col-span-2"
            :readonly="readonly"
            @click="$emit('delete-pod', resource.data)"
          >
            删除重建
          </UiButton>
        </div>

        <div v-else-if="resource.kind === 'node'" class="pt-1 grid grid-cols-2 gap-1.5">
          <UiButton
            variant="outline"
            size="sm"
            class="w-full"
            :readonly="readonly"
            @click="$emit('open-node-ssh', resource.data)"
          >
            SSH 直连
          </UiButton>
          <UiButton variant="outline" size="sm" class="w-full" @click="$emit('open-node-detail', resource.data)">
            <span>节点详情</span>
            <ArrowUpRight class="w-3.5 h-3.5" />
          </UiButton>
        </div>

        <div v-else-if="resource.kind === 'workload'" class="pt-1 grid grid-cols-2 gap-1.5">
          <UiButton
            variant="outline"
            size="sm"
            class="w-full"
            @click="$emit('filter-workload-pods', resource.data)"
          >
            筛选关联 Pod
          </UiButton>
          <UiButton
            variant="outline"
            size="sm"
            class="w-full"
            @click="$emit('open-workload-page', resource.data)"
          >
            <span>负载管理</span>
            <ArrowUpRight class="w-3.5 h-3.5" />
          </UiButton>
        </div>
      </div>

      <!-- Properties Key-Value Grid -->
      <div class="p-3.5 space-y-2">
        <div class="text-[11px] font-semibold uppercase tracking-wider text-zinc-400 mb-2">
          属性摘要
        </div>
        <div
          v-for="prop in propertyRows"
          :key="prop.label"
          class="flex items-center justify-between gap-2 py-1 min-w-0"
        >
          <span class="text-zinc-500 shrink-0">{{ prop.label }}</span>
          <span class="font-mono text-zinc-900 tabular-nums min-w-0 flex-1 truncate text-right" :title="prop.value">
            {{ prop.value }}
          </span>
        </div>
      </div>

      <!-- Node Metrics (when Node selected) -->
      <div v-if="resource.kind === 'node'" class="p-3.5 space-y-3 bg-white">
        <div class="text-[11px] font-semibold uppercase tracking-wider text-zinc-400">
          节点水位
        </div>
        <ResourceMetricBar
          label="CPU 使用率"
          unit="%"
          :usage="Math.round(resource.data.cpuPercent ?? 0)"
          :limit="100"
        />
        <ResourceMetricBar
          label="内存使用率"
          unit="%"
          :usage="Math.round(resource.data.memoryPercent ?? 0)"
          :limit="100"
        />
      </div>

      <!-- Labels -->
      <div v-if="resourceLabels" class="p-3.5 space-y-2">
        <div class="text-[11px] font-semibold uppercase tracking-wider text-zinc-400">
          标签 (Labels)
        </div>
        <LabelChips :labels="resourceLabels" :max-visible="6" />
      </div>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { ArrowUpRight, Info, PanelRightClose } from 'lucide-vue-next'
import type { NodeInfo, PodInfo, WorkloadInfo } from '@/api/kubernetes'
import UiButton from '@/components/ui/UiButton.vue'
import CopyableText from '@/components/k8s/CopyableText.vue'
import K8sStatusBadge from '@/components/k8s/K8sStatusBadge.vue'
import LabelChips from '@/components/k8s/LabelChips.vue'
import ResourceMetricBar from '@/components/k8s/ResourceMetricBar.vue'
import type { InspectedResource, WorkspaceTabKind } from './types'

const props = withDefaults(
  defineProps<{
    resource: InspectedResource | null
    readonly: boolean
    width?: number
  }>(),
  {
    width: 276
  }
)

defineEmits<{
  (e: 'collapse'): void
  (e: 'open-pod-tab', pod: PodInfo, kind: WorkspaceTabKind): void
  (e: 'delete-pod', pod: PodInfo): void
  (e: 'open-node-ssh', node: NodeInfo): void
  (e: 'open-node-detail', node: NodeInfo): void
  (e: 'filter-workload-pods', workload: WorkloadInfo): void
  (e: 'open-workload-page', workload: WorkloadInfo): void
}>()

const kindLabel = computed(() => {
  if (!props.resource) return ''
  switch (props.resource.kind) {
    case 'cluster':
      return 'Cluster'
    case 'node':
      return 'Node'
    case 'workload':
      return props.resource.data.type || 'Workload'
    case 'pod':
      return 'Pod'
  }
})

const resourceName = computed(() => {
  if (!props.resource) return ''
  if (props.resource.kind === 'cluster') {
    return props.resource.data.alias || props.resource.data.name
  }
  return props.resource.data.name
})

const statusText = computed(() => {
  if (!props.resource) return 'Unknown'
  if (props.resource.kind === 'cluster') {
    return props.resource.data.status === 1 ? 'Running' : 'Error'
  }
  return props.resource.data.status || 'Running'
})

const propertyRows = computed<{ label: string; value: string }[]>(() => {
  if (!props.resource) return []
  switch (props.resource.kind) {
    case 'cluster':
      return [
        { label: '版本', value: props.resource.data.version || '-' },
        { label: 'Endpoint', value: props.resource.data.apiEndpoint || '-' },
        { label: '节点数', value: String(props.resource.data.nodeCount ?? 0) },
        { label: 'Pod 数', value: String(props.resource.data.podCount ?? 0) },
        { label: '区域', value: props.resource.data.region || '-' }
      ]
    case 'node':
      return [
        { label: '内网 IP', value: props.resource.data.internalIP || '-' },
        { label: '角色', value: props.resource.data.roles || '-' },
        { label: 'Kubelet', value: props.resource.data.version || '-' },
        { label: 'Pod 容量', value: `${props.resource.data.podCount}/${props.resource.data.podCapacity}` },
        { label: '运行时', value: props.resource.data.containerRuntime || '-' },
        { label: '存活', value: props.resource.data.age || '-' }
      ]
    case 'workload':
      return [
        { label: '命名空间', value: props.resource.data.namespace },
        { label: '类型', value: props.resource.data.type },
        { label: '就绪', value: props.resource.data.ready || '-' },
        { label: '存活', value: props.resource.data.age || '-' }
      ]
    case 'pod':
      return [
        { label: '命名空间', value: props.resource.data.namespace },
        { label: 'Pod IP', value: props.resource.data.ip || '-' },
        { label: '所在节点', value: props.resource.data.node || '-' },
        { label: '就绪', value: props.resource.data.ready || '-' },
        { label: '重启次数', value: String(props.resource.data.restarts ?? 0) },
        { label: '存活', value: props.resource.data.age || '-' }
      ]
  }
})

const resourceLabels = computed<Record<string, string> | undefined>(() => {
  if (!props.resource || props.resource.kind === 'cluster') return undefined
  return props.resource.data.labels
})
</script>
