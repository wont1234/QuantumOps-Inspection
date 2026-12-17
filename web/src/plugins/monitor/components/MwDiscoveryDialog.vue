<template>
  <el-dialog v-model="open" title="从 Kubernetes 发现中间件" width="min(980px, 95vw)" top="5vh" append-to-body :body-style="{ maxHeight: '78vh', overflowY: 'auto' }" @open="loadClusters">
    <div class="flex flex-wrap items-center gap-3 pb-4">
      <el-select v-model="clusterId" filterable :teleported="true" aria-label="选择 Kubernetes 集群"
        placeholder="搜索集群名或别名" :loading="loadingClusters" style="width: min(100%, 360px)" @change="changeCluster">
        <el-option v-for="c in clusters" :key="c.id" :value="c.id"
          :label="c.alias && c.alias !== c.name ? c.alias + ' · ' + c.name : c.name"/>
      </el-select>
      <el-input
        v-model.trim="namespace"
        class="max-w-56"
        aria-label="命名空间"
        placeholder="命名空间，留空为全部"
        clearable
        @input="clearResults"
        @keyup.enter="discover"
      />
      <el-input v-model.trim="traefikVip" class="max-w-56" aria-label="Traefik VIP"
        placeholder="可选，指定 Traefik VIP" clearable @input="clearResults" @keyup.enter="discover" />
      <el-button type="primary" :disabled="clusterId === null" :loading="loading" @click="discover">发现</el-button>
    </div>
    <el-alert v-if="result?.degraded" class="mb-3" type="warning" :closable="false"
      :title="result.reason || '部分资源不可读取'" :description="result.hint" show-icon />
    <div v-if="result" class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <span class="text-sm text-slate-600">匹配 {{ filtered.length }} / {{ result.discovered?.length ?? 0 }} 个实例</span>
      <el-input v-model="keyword" clearable placeholder="搜索实例、类型或命名空间" style="width: min(100%, 280px)" />
    </div>
    <el-table v-if="result" :data="filtered" max-height="48vh" empty-text="未找到支持的中间件实例">
      <el-table-column label="实例" min-width="155">
        <template #default="{ row }">
          <div>{{ row.name }}</div>
          <div class="text-xs text-slate-500">{{ row.namespace }}</div>
        </template>
      </el-table-column>
      <el-table-column prop="type" label="类型" width="115" />
      <el-table-column label="外部地址" min-width="215">
        <template #default="{ row }">
          <div v-for="addr in row.addrs" :key="addr" class="break-all font-mono text-xs">{{ addr }}</div>
          <span v-if="row.note" class="text-sm text-slate-500">{{ row.note }}</span>
        </template>
      </el-table-column>
      <el-table-column label="映射" width="70" align="right">
        <template #default="{ row }">{{ row.addrMap?.length ?? 0 }}</template>
      </el-table-column>
      <el-table-column label="操作" fixed="right" width="85" align="center">
        <template #default="{ row }">
          <el-button type="primary" link @click="select(row)">填入</el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { getClusterList, type Cluster } from '@/api/kubernetes'
import { discoverMiddlewareTargets, type MwDiscoveredTarget, type MwDiscoveryResult } from '@/api/monitor-middleware-probe'

const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ select: [target: MwDiscoveredTarget, clusterId: number] }>()
const clusters = ref<Cluster[]>([])
const clusterId = ref<number | null>(null)
const namespace = ref('')
const traefikVip = ref('')
function changeCluster() {
  traefikVip.value = ''
  clearResults()
}
const result = ref<MwDiscoveryResult>()
const loadingClusters = ref(false)
const loading = ref(false)
const keyword = ref('')
const filtered = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  return (result.value?.discovered ?? []).filter(item =>
    [item.name, item.namespace, item.type].some(text => text.toLowerCase().includes(q)))
})
let query = 0

function clearResults() {
  keyword.value = ''
  query++
  result.value = undefined
  loading.value = false
}

async function loadClusters() {
  if (clusters.value.length) return
  loadingClusters.value = true
  try {
    clusters.value = await getClusterList()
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
    const data = await discoverMiddlewareTargets(clusterId.value, namespace.value, traefikVip.value)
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
