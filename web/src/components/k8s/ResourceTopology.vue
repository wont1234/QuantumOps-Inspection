<template>
  <div class="mat-surface-card overflow-hidden">
    <!-- Toolbar -->
    <div class="px-4 py-3 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2.5 flex-wrap">
        <span class="text-xs font-semibold text-slate-800">集群层级资源拓扑</span>
        <UiBadge variant="neutral">节点 {{ nodes.length }}</UiBadge>
        <UiBadge variant="primary">工作负载 {{ workloads.length }}</UiBadge>
        <UiBadge variant="info">Pod {{ pods.length }}</UiBadge>
      </div>

      <div class="flex items-center gap-2">
        <div class="w-48">
          <UiInput v-model="filterText" size="sm" placeholder="高亮过滤节点 / Pod..." clearable />
        </div>
        <UiButton variant="outline" size="sm" @click="zoomOut">
          <ZoomOut class="w-3.5 h-3.5" />
        </UiButton>
        <span class="text-xs font-mono text-slate-600 tabular-nums w-12 text-center">
          {{ Math.round(scale * 100) }}%
        </span>
        <UiButton variant="outline" size="sm" @click="zoomIn">
          <ZoomIn class="w-3.5 h-3.5" />
        </UiButton>
        <UiButton variant="outline" size="sm" @click="scale = 1">
          <RotateCcw class="w-3.5 h-3.5" />
        </UiButton>
      </div>
    </div>

    <div v-if="loading" class="p-6">
      <UiSkeleton variant="card" />
    </div>

    <div v-else-if="!cluster" class="p-6">
      <UiEmpty title="请先选择集群" description="从顶部集群切换器选择一个 Kubernetes 集群即可生成拓扑视图。" />
    </div>

    <div v-else class="relative overflow-auto bg-slate-50/70 p-6 min-h-[480px]">
      <div
        class="origin-top-left transition-transform duration-200 space-y-8 min-w-[780px]"
        :style="{ transform: `scale(${scale})` }"
      >
        <!-- Layer 1: Control Plane -->
        <div class="flex flex-col items-center">
          <div class="text-[11px] font-semibold uppercase tracking-wider text-slate-400 mb-2">
            Control Plane
          </div>
          <div class="mat-glass rounded-xl px-5 py-3.5 flex items-center gap-3 border border-blue-200/80 shadow-[var(--shadow-sm)]">
            <div class="w-9 h-9 rounded-lg bg-blue-600 text-white flex items-center justify-center shrink-0">
              <Cpu class="w-4.5 h-4.5" />
            </div>
            <div>
              <div class="text-sm font-semibold text-slate-900">
                {{ cluster.alias || cluster.name }}
              </div>
              <div class="text-[11.5px] font-mono text-slate-500">
                {{ cluster.version || 'Kubernetes' }} · {{ cluster.apiEndpoint || 'APIServer' }}
              </div>
            </div>
            <K8sStatusBadge :status="cluster.status === 1 ? 'Running' : 'Error'" />
          </div>
          <div class="h-6 w-px bg-blue-300" />
        </div>

        <!-- Layer 2: Nodes -->
        <div>
          <div class="text-[11px] font-semibold uppercase tracking-wider text-slate-400 mb-2.5 text-center">
            Cluster Nodes ({{ visibleNodes.length }})
          </div>
          <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
            <button
              v-for="node in visibleNodes"
              :key="node.name"
              type="button"
              class="mat-surface-card mat-surface-card-hover p-3.5 text-left cursor-pointer"
              :class="isHighlighted(node.name) && 'ring-2 ring-blue-500/40 border-blue-400'"
              @click="$emit('select-node', node)"
            >
              <div class="flex items-center justify-between gap-2 mb-1.5">
                <span class="text-xs font-semibold text-slate-900 truncate">{{ node.name }}</span>
                <K8sStatusBadge :status="node.status" />
              </div>
              <div class="text-[11px] font-mono text-slate-500 tabular-nums">
                {{ node.internalIP || '-' }} · {{ node.podCount }}/{{ node.podCapacity }} Pods
              </div>
            </button>
          </div>
        </div>

        <!-- Layer 3: Workloads & Pods -->
        <div class="grid grid-cols-1 lg:grid-cols-2 gap-5">
          <div class="rounded-xl border border-slate-200 bg-white p-4">
            <div class="text-xs font-semibold text-slate-700 mb-3 flex items-center justify-between">
              <span>工作负载节点 ({{ visibleWorkloads.length }})</span>
              <span class="text-[11px] text-slate-400">按异常状态优先展示</span>
            </div>
            <div class="space-y-2 max-h-[260px] overflow-y-auto pr-1">
              <div
                v-for="wk in visibleWorkloads.slice(0, 24)"
                :key="`${wk.namespace}-${wk.name}-${wk.type}`"
                class="flex items-center justify-between gap-2 rounded-lg border border-slate-100 bg-slate-50/70 px-3 py-2 text-xs"
              >
                <div class="min-w-0">
                  <div class="font-medium text-slate-900 truncate">{{ wk.name }}</div>
                  <div class="text-[11px] font-mono text-slate-400">
                    {{ wk.type }} · ns/{{ wk.namespace }}
                  </div>
                </div>
                <K8sStatusBadge :status="wk.status || 'Running'" />
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-slate-200 bg-white p-4">
            <div class="text-xs font-semibold text-slate-700 mb-3 flex items-center justify-between">
              <span>Pod 实例分布 ({{ visiblePods.length }})</span>
              <span class="text-[11px] text-slate-400">点击进入 7-Tab 详情</span>
            </div>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 max-h-[260px] overflow-y-auto pr-1">
              <button
                v-for="pod in visiblePods.slice(0, 30)"
                :key="`${pod.namespace}-${pod.name}`"
                type="button"
                class="rounded-lg border border-slate-200/80 bg-white hover:border-blue-300 hover:bg-blue-50/30 px-2.5 py-2 text-left cursor-pointer transition-colors"
                :class="isHighlighted(pod.name) && 'ring-2 ring-blue-500/40 border-blue-400'"
                @click="$emit('select-pod', pod)"
              >
                <div class="flex items-center justify-between gap-1.5">
                  <span class="text-[11.5px] font-medium text-slate-800 truncate">{{ pod.name }}</span>
                  <K8sStatusBadge :status="pod.status" />
                </div>
                <div class="mt-1 text-[10.5px] font-mono text-slate-400 truncate tabular-nums">
                  {{ pod.namespace }} · {{ pod.node || '-' }}
                </div>
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { Cpu, RotateCcw, ZoomIn, ZoomOut } from 'lucide-vue-next'
import type { Cluster, NodeInfo, PodInfo, WorkloadInfo } from '@/api/kubernetes'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiInput from '@/components/ui/UiInput.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import K8sStatusBadge from './K8sStatusBadge.vue'

const props = withDefaults(
  defineProps<{
    cluster: Cluster | null
    nodes: NodeInfo[]
    workloads: WorkloadInfo[]
    pods: PodInfo[]
    loading?: boolean
  }>(),
  {
    loading: false
  }
)

defineEmits<{
  (e: 'select-node', node: NodeInfo): void
  (e: 'select-pod', pod: PodInfo): void
}>()

const scale = ref(1)
const filterText = ref('')

const zoomIn = () => {
  scale.value = Math.min(1.4, Number((scale.value + 0.1).toFixed(1)))
}

const zoomOut = () => {
  scale.value = Math.max(0.7, Number((scale.value - 0.1).toFixed(1)))
}

const isHighlighted = (name: string) => {
  const q = filterText.value.trim().toLowerCase()
  return Boolean(q) && name.toLowerCase().includes(q)
}

const visibleNodes = computed(() => props.nodes)
const visibleWorkloads = computed(() => props.workloads)
const visiblePods = computed(() => props.pods)
</script>
