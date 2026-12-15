<template>
  <el-dialog v-model="open" title="从 Kubernetes 发现中间件" width="min(820px, 95vw)" @open="loadClusters">
    <div class="flex flex-wrap items-center gap-3 pb-4">
      <ClusterSwitcher v-model="clusterId" :clusters="clusters" :loading="loadingClusters" @change="clearResults" />
      <el-input
        v-model.trim="namespace"
        class="max-w-56"
        aria-label="命名空间"
        placeholder="命名空间，留空为全部"
        clearable
        @input="clearResults"
        @keyup.enter="discover"
      />
      <el-button type="primary" :disabled="clusterId === null" :loading="loading" @click="discover">发现</el-button>
    </div>
    <el-alert v-if="result?.degraded" class="mb-3" type="warning" :closable="false"
      :title="result.reason || '部分资源不可读取'" :description="result.hint" show-icon />
    <el-table v-if="result" :data="result.discovered" empty-text="未找到支持的中间件实例">
      <el-table-column label="实例" min-width="155">
        <template #default="{ row }">
          <div>{{ row.name }}</div>
          <div class="text-xs text-slate-500">{{ row.namespace }}</div>
        </template>
      </el-table-column>
      <el-table-column prop="type" label="类型" width="115" />
      <el-table-column label="外部地址" min-width="215">
        <template #default="{ row }">
          <div v-for="addr in row.addrs" :key="addr" class="font-mono text-xs">{{ addr }}</div>
          <span v-if="row.note" class="text-sm text-slate-500">{{ row.note }}</span>
        </template>
      </el-table-column>
      <el-table-column label="映射" width="70" align="right">
        <template #default="{ row }">{{ row.addrMap.length }}</template>
      </el-table-column>
      <el-table-column label="操作" width="85" align="center">
        <template #default="{ row }">
          <el-button type="primary" link @click="select(row)">填入</el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import ClusterSwitcher from '@/components/k8s/ClusterSwitcher.vue'
import { getClusterList, type Cluster } from '@/api/kubernetes'
import { discoverMiddlewareTargets, type MwDiscoveredTarget, type MwDiscoveryResult } from '@/api/monitor-middleware-probe'

const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ select: [target: MwDiscoveredTarget, clusterId: number] }>()
const clusters = ref<Cluster[]>([])
const clusterId = ref<number | null>(null)
const namespace = ref('')
const result = ref<MwDiscoveryResult>()
const loadingClusters = ref(false)
const loading = ref(false)
let query = 0

function clearResults() {
  query++
  result.value = undefined
  loading.value = false
}

async function loadClusters() {
  if (clusters.value.length) return
  loadingClusters.value = true
  try {
    clusters.value = (await getClusterList()) as unknown as Cluster[]
    clusterId.value = clusters.value[0]?.id ?? null
  } finally {
    loadingClusters.value = false
  }
}

async function discover() {
  if (clusterId.value === null || loading.value) return
  clearResults()
  const currentQuery = query
  loading.value = true
  try {
    const data = await discoverMiddlewareTargets(clusterId.value, namespace.value)
    if (query === currentQuery) result.value = data
  } finally {
    if (query === currentQuery) loading.value = false
  }
}

function select(target: MwDiscoveredTarget) {
  if (clusterId.value === null) return
  emit('select', target, clusterId.value)
  open.value = false
}
</script>
