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
          <div class="rounded-[6px] border border-zinc-200 bg-white p-4">
            <div class="text-xs font-semibold text-zinc-800 mb-3 flex items-center justify-between">
              <span>工作负载节点 ({{ visibleWorkloads.length }})</span>
              <span class="text-[11px] text-zinc-400 tabular-nums">已显示 {{ displayedWorkloads.length }} / {{ visibleWorkloads.length }}</span>
            </div>
            <div class="space-y-2 max-h-[300px] overflow-y-auto pr-1">
              <div
                v-for="wk in displayedWorkloads"
                :key="`${wk.namespace}-${wk.name}-${wk.type}`"
                class="flex items-center justify-between gap-2 rounded-[6px] border border-zinc-200/80 bg-[#FAFAFA] px-3 py-2 text-xs"
              >
                <div class="min-w-0">
                  <div class="font-medium text-zinc-900 truncate">{{ wk.name }}</div>
                  <div class="text-[11px] font-mono text-zinc-400">
                    {{ wk.type }} · ns/{{ wk.namespace }}
                  </div>
                </div>
                <K8sStatusBadge :status="wk.status || 'Running'" />
              </div>
              <div
                v-if="visibleWorkloads.length > displayedWorkloads.length"
                class="pt-1 flex items-center justify-between text-[11px] text-zinc-500"
              >
                <button
                  type="button"
                  class="text-zinc-800 font-medium hover:underline border-0 bg-transparent p-0 cursor-pointer"
                  @click="workloadLimit += 40"
                >
                  加载更多 (+40)
                </button>
                <button
                  type="button"
                  class="text-zinc-500 hover:underline border-0 bg-transparent p-0 cursor-pointer"
                  @click="workloadLimit = visibleWorkloads.length"
                >
                  全部显示
                </button>
              </div>
            </div>
          </div>

          <div class="rounded-[6px] border border-zinc-200 bg-white p-4">
            <div class="text-xs font-semibold text-zinc-800 mb-3 flex items-center justify-between">
              <span>Pod 实例分布 ({{ visiblePods.length }})</span>
              <span class="text-[11px] text-zinc-400 tabular-nums">已显示 {{ displayedPods.length }} / {{ visiblePods.length }}</span>
            </div>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 max-h-[300px] overflow-y-auto pr-1">
              <button
                v-for="pod in displayedPods"
                :key="`${pod.namespace}-${pod.name}`"
                type="button"
                class="rounded-[6px] border border-zinc-200 bg-white hover:border-zinc-400 hover:bg-zinc-50 px-2.5 py-2 text-left cursor-pointer transition-colors"
                :class="isHighlighted(pod.name) && 'ring-2 ring-zinc-900/30 border-zinc-900'"
                @click="$emit('select-pod', pod)"
              >
                <div class="flex items-center justify-between gap-1.5">
                  <span class="text-[11.5px] font-medium text-zinc-800 truncate">{{ pod.name }}</span>
                  <K8sStatusBadge :status="pod.status" />
                </div>
                <div class="mt-1 text-[10.5px] font-mono text-zinc-400 truncate tabular-nums">
                  {{ pod.namespace }} · {{ pod.node || '-' }}
                </div>
              </button>
            </div>
            <div
              v-if="visiblePods.length > displayedPods.length"
              class="pt-2 flex items-center justify-between text-[11px] text-zinc-500 border-t border-zinc-100 mt-2"
            >
              <button
                type="button"
                class="text-zinc-800 font-medium hover:underline border-0 bg-transparent p-0 cursor-pointer"
                @click="podLimit += 60"
              >
                加载更多 (+60)
              </button>
              <button
                type="button"
                class="text-zinc-500 hover:underline border-0 bg-transparent p-0 cursor-pointer"
                @click="podLimit = visiblePods.length"
              >
                全部显示
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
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
const workloadLimit = ref(40)
const podLimit = ref(60)

watch(
  () => [props.pods, props.workloads, filterText.value],
  () => {
    workloadLimit.value = 40
    podLimit.value = 60
  }
)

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
const visibleWorkloads = computed(() => {
  const q = filterText.value.trim().toLowerCase()
  if (!q) return props.workloads
  return props.workloads.filter((w) => w.name.toLowerCase().includes(q) || w.namespace.toLowerCase().includes(q))
})
const visiblePods = computed(() => {
  const q = filterText.value.trim().toLowerCase()
  if (!q) return props.pods
  return props.pods.filter((p) => p.name.toLowerCase().includes(q) || p.namespace.toLowerCase().includes(q) || (p.node || '').toLowerCase().includes(q))
})
const displayedWorkloads = computed(() => visibleWorkloads.value.slice(0, workloadLimit.value))
const displayedPods = computed(() => visiblePods.value.slice(0, podLimit.value))
</script>
