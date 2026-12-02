<template>
  <div class="relative rounded-2xl overflow-hidden border border-slate-200/90 bg-slate-50 p-5 space-y-4">
    <!-- Layer 3: 3D Topology Spatial Backdrop -->
    <K8sSpatialCanvas
      mode="topology"
      :particle-count="1200"
      :health="healthDist"
    />

    <!-- Glass Control Toolbar -->
    <div class="relative z-10 mat-glass rounded-2xl px-5 py-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <div class="flex items-center gap-2">
          <GitFork class="w-4.5 h-4.5 text-blue-600" />
          <h1 class="text-base font-bold text-slate-900 m-0">集群实时空间拓扑</h1>
        </div>
        <p class="text-xs text-slate-600 mt-0.5 mb-0">
          Control Plane → Node → Workload → Pod 全链路层级映射，点击节点或 Pod 可立即跳转详情排查。
        </p>
      </div>

      <div class="flex items-center gap-2.5 flex-wrap">
        <ClusterSwitcher v-model="selectedClusterId" :clusters="clusters" />
        <NamespaceSelector
          v-model="selectedNamespaces"
          :namespaces="namespaces"
          :cluster-id="selectedClusterId"
        />
        <UiButton variant="primary" size="md" :disabled="loading" @click="loadTopology">
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新拓扑</span>
        </UiButton>
      </div>
    </div>

    <div v-if="errorState" class="relative z-10">
      <UiErrorState
        :kind="errorState.kind"
        :message="errorState.message"
        @retry="loadTopology"
      />
    </div>

    <div v-else class="relative z-10">
      <ResourceTopology
        :cluster="currentCluster"
        :nodes="nodes"
        :workloads="filteredWorkloads"
        :pods="filteredPods"
        :loading="loading"
        @select-node="goNodeDetail"
        @select-pod="goPodDetail"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { GitFork, RefreshCw } from 'lucide-vue-next'
import {
  getClusterList,
  getNamespaces,
  getNodes,
  getPods,
  getWorkloads,
  type Cluster,
  type NamespaceInfo,
  type NodeInfo,
  type PodInfo,
  type WorkloadInfo
} from '@/api/kubernetes'
import type { HealthDistribution } from '@/composables/three/useThreeScene'
import K8sSpatialCanvas from '@/components/three/K8sSpatialCanvas.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiErrorState from '@/components/ui/UiErrorState.vue'
import ClusterSwitcher from '@/components/k8s/ClusterSwitcher.vue'
import NamespaceSelector from '@/components/k8s/NamespaceSelector.vue'
import ResourceTopology from '@/components/k8s/ResourceTopology.vue'
import { classifyApiError, type DataStateError } from '@/components/k8s/types'

const router = useRouter()

const clusters = ref<Cluster[]>([])
const selectedClusterId = ref<number | null>(null)
const namespaces = ref<NamespaceInfo[]>([])
const selectedNamespaces = ref<string[]>([])
const nodes = ref<NodeInfo[]>([])
const workloads = ref<WorkloadInfo[]>([])
const pods = ref<PodInfo[]>([])
const loading = ref(false)
const errorState = ref<DataStateError | null>(null)

const currentCluster = computed(() =>
  clusters.value.find((c) => c.id === selectedClusterId.value) || null
)

const filteredWorkloads = computed(() => {
  if (selectedNamespaces.value.length === 0) return workloads.value
  const nsSet = new Set(selectedNamespaces.value)
  return workloads.value.filter((w) => nsSet.has(w.namespace))
})

const filteredPods = computed(() => {
  if (selectedNamespaces.value.length === 0) return pods.value
  const nsSet = new Set(selectedNamespaces.value)
  return pods.value.filter((p) => nsSet.has(p.namespace))
})

const healthDist = computed<HealthDistribution>(() => {
  const healthy = pods.value.filter((p) => String(p.status).toLowerCase() === 'running').length
  const warning = pods.value.filter((p) => String(p.status).toLowerCase() === 'pending').length
  const error = pods.value.filter((p) =>
    ['failed', 'crashloopbackoff', 'oomkilled', 'error'].includes(String(p.status).toLowerCase())
  ).length
  return {
    healthy: Math.max(1, healthy),
    warning,
    error
  }
})

const loadTopology = async () => {
  if (!selectedClusterId.value) return
  loading.value = true
  errorState.value = null
  const cid = selectedClusterId.value
  try {
    const [nsRes, nodeRes, workloadRes, podRes] = await Promise.all([
      getNamespaces(cid),
      getNodes(cid),
      getWorkloads(cid),
      getPods(cid)
    ])
    namespaces.value = Array.isArray(nsRes) ? nsRes : []
    nodes.value = Array.isArray(nodeRes) ? nodeRes : []
    workloads.value = Array.isArray(workloadRes) ? workloadRes : []
    pods.value = Array.isArray(podRes) ? podRes : []
  } catch (err: unknown) {
    errorState.value = classifyApiError(err)
  } finally {
    loading.value = false
  }
}

const goNodeDetail = (node: NodeInfo) => {
  if (!selectedClusterId.value) return
  void router.push(`/kubernetes/clusters/${selectedClusterId.value}/nodes/${encodeURIComponent(node.name)}`)
}

const goPodDetail = (pod: PodInfo) => {
  if (!selectedClusterId.value) return
  void router.push(
    `/kubernetes/clusters/${selectedClusterId.value}/namespaces/${encodeURIComponent(pod.namespace)}/pods/${encodeURIComponent(pod.name)}`
  )
}

watch(selectedClusterId, (cid) => {
  if (cid !== null) {
    selectedNamespaces.value = []
    void loadTopology()
  }
})

onMounted(async () => {
  try {
    const res = await getClusterList()
    clusters.value = Array.isArray(res) ? res : []
    if (clusters.value.length > 0) {
      const online = clusters.value.find((c) => c.status === 1)
      selectedClusterId.value = (online || clusters.value[0]).id
    }
  } catch (err: unknown) {
    errorState.value = classifyApiError(err)
  }
})
</script>
