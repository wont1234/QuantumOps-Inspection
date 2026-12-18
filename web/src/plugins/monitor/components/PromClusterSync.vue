<template>
  <el-button @click="open">从 Kubernetes 同步</el-button>
  <el-dialog v-model="visible" title="同步集群 Prometheus" width="min(960px, 94vw)" append-to-body
    :close-on-click-modal="false" :close-on-press-escape="!applying" :show-close="!applying" @close="cancel">
    <p class="mb-3 text-sm text-slate-600">
      通过集群 API Server 查询 Prometheus，沿用已注册的凭据。已有绑定会跳过，多个入口请手动选择。
    </p>
    <div class="mb-3 flex flex-wrap items-center gap-3 text-sm tabular-nums">
      <el-input v-model="keyword" clearable placeholder="搜索集群" style="width: 200px" />
      <span>共 {{ rows.length }} 个</span>
      <span>已关联 {{ count('bound') }}</span>
      <span class="text-emerald-700">本次成功 {{ count('synced') }}</span>
      <span class="text-amber-700">需检查 {{ count('failed') + count('empty') }}</span>
      <span v-if="busy">{{ applying ? '正在同步' : '正在发现' }} {{ done }}/{{ total }}</span>
    </div>
    <el-alert v-if="error" type="error" :title="error" :closable="false" />
    <el-table :data="filtered" row-key="id" max-height="440" :empty-text="busy ? '正在读取集群…' : '没有匹配的集群'">
      <el-table-column width="52">
        <template #header>
          <el-checkbox aria-label="全选当前可同步集群" :disabled="busy || !available.length"
            :model-value="!!available.length && available.every(r => r.selected)"
            :indeterminate="available.some(r => r.selected) && available.some(r => !r.selected)"
            @change="toggleAll" />
        </template>
        <template #default="{ row }">
          <el-checkbox v-model="row.selected" :aria-label="row.name" :disabled="busy || !canSync(row) || !choice(row)" />
        </template>
      </el-table-column>
      <el-table-column prop="name" label="集群" min-width="170" />
      <el-table-column label="命名空间 / Service : 端口" min-width="255">
        <template #default="{ row }">
          <el-select v-if="row.options.length > 1 && canSync(row)" v-model="row.key" :disabled="busy"
            placeholder="选择一个入口" @change="row.selected = true">
            <el-option v-for="ep in row.options" :key="ep.key" :label="label(ep)" :value="ep.key" />
          </el-select>
          <span v-else class="break-all">{{ label(choice(row)) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="状态" min-width="200">
        <template #default="{ row }">
          <span :class="color(row)">{{ row.message || (row.key ? '待验证' : '请选择入口') }}</span>
        </template>
      </el-table-column>
    </el-table>
    <template #footer>
      <div class="flex flex-wrap items-center gap-2">
        <el-button :disabled="busy" @click="preview">重新发现</el-button>
        <span class="mr-auto text-xs text-slate-500">验证 vector(1) 成功后创建并关联</span>
        <el-button :disabled="applying" @click="visible = false">关闭</el-button>
        <el-button type="primary" :loading="applying" :disabled="busy || !selected.length" @click="apply">
          同步所选（{{ selected.length }}）
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { registeredPromClusters, syncRegisteredProm, type PromEndpoint, type RegisteredCluster,
  type PromSyncResult } from '@/api/monitor-datasource'

interface Row extends RegisteredCluster {
  state: PromSyncResult['state'] | 'pending' | 'disabled'
  message: string
  options: PromEndpoint[]
  key: string
  selected: boolean
}

const emit = defineEmits<{ updated: [] }>()
const visible = ref(false)
const rows = ref<Row[]>([])
const busy = ref(false)
const applying = ref(false)
const done = ref(0)
const total = ref(0)
const error = ref('')
const keyword = ref('')
let controller: AbortController | undefined
const filtered = computed(() => rows.value.filter(r => r.name.toLowerCase().includes(keyword.value.trim().toLowerCase())))
const count = (state: Row['state']) => rows.value.filter(r => r.state === state).length
const choice = (row: Row) => row.options.find(o => o.key === row.key)
const label = (ep?: PromEndpoint) => ep ? `${ep.namespace} / ${ep.service} : ${ep.port}` : '—'
const canSync = (r: Row) => (r.state === 'ready' || r.state === 'failed') && !!r.options.length
const available = computed(() => filtered.value.filter(r => canSync(r) && choice(r)))
const selected = computed(() => available.value.filter(r => r.selected))
const color = (row: Row) => row.state === 'synced' ? 'text-emerald-700'
  : ['failed', 'empty'].includes(row.state) ? 'text-amber-700' : 'text-slate-600'
function toggleAll(value: unknown) {
  for (const row of available.value) row.selected = !!value
}
function cancel() {
  controller?.abort()
}
onBeforeUnmount(cancel)
function open() {
  visible.value = true
  keyword.value = ''
  void preview()
}

async function processRows(list: Row[], signal: AbortSignal, save: boolean) {
  total.value = list.length
  done.value = 0
  let index = 0
  async function worker() {
    while (!signal.aborted && index < list.length) {
      const row = list[index++]!
      const endpoint = choice(row)
      if (save && !endpoint) continue
      row.message = save ? '正在验证 PromQL…' : '正在发现…'
      try {
        const result = await syncRegisteredProm(row.id, signal, save ? endpoint : undefined)
        if (signal.aborted) return
        row.state = result.state
        row.message = result.message
        if (result.options) row.options = result.options
        if (!save || !choice(row)) row.key = row.options.length === 1 ? row.options[0]!.key : ''
        row.selected = !save && !!row.key
      } catch {
        row.state = 'failed'
        row.selected = false
        row.message = '请求未完成，请重新发现确认状态'
      }
      if (!signal.aborted) done.value++
    }
  }
  await Promise.all(Array.from({ length: Math.min(list.length, 4) }, worker))
}

async function preview() {
  cancel()
  controller = new AbortController()
  const signal = controller.signal
  busy.value = true
  done.value = total.value = 0
  rows.value = []
  error.value = ''
  try {
    const clusters = await registeredPromClusters(signal)
    if (signal.aborted) return
    rows.value = clusters.map(c => ({
      ...c, options: [], key: '', selected: false,
      state: c.monitorDatasourceId ? 'bound' : c.status === 3 ? 'disabled' : 'pending',
      message: c.monitorDatasourceId ? '已关联，跳过' : c.status === 3 ? '已停用' : '等待发现'
    }))
    await processRows(rows.value.filter(r => r.state === 'pending'), signal, false)
  } catch {
    if (!signal.aborted) error.value = '读取集群失败，请检查管理员权限或重新发现'
  } finally {
    if (!signal.aborted) busy.value = false
  }
}

async function apply() {
  if (!controller || busy.value) return
  applying.value = busy.value = true
  try {
    await processRows([...selected.value], controller.signal, true)
    emit('updated')
  } finally {
    applying.value = busy.value = false
  }
}
</script>
