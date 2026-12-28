<template>
  <div class="rounded-[6px] border border-zinc-200 bg-[#FAFAFA] p-4 space-y-4">
    <div class="rounded-[6px] border border-zinc-200 bg-white px-4 py-3 flex flex-wrap items-center justify-between gap-3">
      <div>
        <div class="flex items-center gap-2">
          <GitFork class="w-4 h-4 text-zinc-700" />
          <h1 class="text-sm font-semibold text-zinc-900 m-0">集群实时资源拓扑</h1>
        </div>
        <p class="text-xs text-zinc-500 mt-0.5 mb-0">
          Control Plane → Node → Workload → Pod 全链路层级映射，点击节点或 Pod 可直接跳转排障。
        </p>
      </div>

      <div class="flex items-center gap-2 flex-wrap">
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

    <div v-if="errorState">
      <UiErrorState
        :kind="errorState.kind"
        :message="errorState.message"
        @retry="loadTopology"
      />
    </div>

    <ResourceTopology
      v-else
      :cluster="currentCluster"
      :nodes="nodes"
      :workloads="filteredWorkloads"
      :pods="filteredPods"
      :loading="loading"
      @select-node="goNodeDetail"
      @select-pod="goPodDetail"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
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
import UiButton from '@/components/ui/UiButton.vue'
import UiErrorState from '@/components/ui/UiErrorState.vue'
import ClusterSwitcher from '@/components/k8s/ClusterSwitcher.vue'
import NamespaceSelector from '@/components/k8s/NamespaceSelector.vue'
import ResourceTopology from '@/components/k8s/ResourceTopology.vue'
import { classifyApiError, type DataStateError } from '@/components/k8s/types'

const router = useRouter()

const clusters = shallowRef<Cluster[]>([])
const selectedClusterId = ref<number | null>(null)
const namespaces = shallowRef<NamespaceInfo[]>([])
const selectedNamespaces = ref<string[]>([])
const nodes = shallowRef<NodeInfo[]>([])
const workloads = shallowRef<WorkloadInfo[]>([])
const pods = shallowRef<PodInfo[]>([])
const loading = ref(false)
const errorState = ref<DataStateError | null>(null)
let topoReqSeq = 0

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

const loadTopology = async () => {
  if (!selectedClusterId.value) return
  const seq = ++topoReqSeq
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
    if (seq !== topoReqSeq || selectedClusterId.value !== cid) return
    namespaces.value = Array.isArray(nsRes) ? nsRes : []
    nodes.value = Array.isArray(nodeRes) ? nodeRes : []
    workloads.value = Array.isArray(workloadRes) ? workloadRes : []
    pods.value = Array.isArray(podRes) ? podRes : []
  } catch (err: unknown) {
    if (seq === topoReqSeq) {
      errorState.value = classifyApiError(err)
    }
  } finally {
    if (seq === topoReqSeq) {
      loading.value = false
    }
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
  nodes.value = []
  workloads.value = []
  pods.value = []
  namespaces.value = []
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
      selectedClusterId.value = (online || clusters.value[0]!).id
    }
  } catch (err: unknown) {
    errorState.value = classifyApiError(err)
  }
})
</script>
