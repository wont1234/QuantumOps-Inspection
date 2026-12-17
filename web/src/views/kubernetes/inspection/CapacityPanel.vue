<template>
  <section class="mb-4 rounded-lg border border-slate-200 bg-white text-sm text-slate-700 tabular-nums" aria-label="PVC 容量监控">
    <div class="flex flex-wrap items-center gap-x-5 gap-y-2 px-4 py-3">
      <h3 class="flex items-center gap-2 font-semibold text-slate-900"><HardDrive :size="17"/>PVC 容量监控</h3>
      <span v-if="failed" class="text-amber-700" role="status">快照读取失败，稍后自动重试</span>
      <span v-else-if="!data">正在读取容量快照…</span>
      <span v-else-if="!data.clusters.length">暂无可管理的监控集群，可在巡检配置中开启</span>
      <template v-else>
        <span>{{ data.clusters.length }} 个集群 · {{ data.total }} 个卷{{ cluster || q ? '（已筛选卷）' : '' }}</span>
        <strong :class="data.risk ? 'text-amber-700' : 'text-slate-600'">风险 {{ data.total > data.missing || data.risk ? data.risk : '待确认' }}</strong>
        <span v-if="data.critical" class="text-rose-700">其中严重及以上 {{ data.critical }}</span>
        <button v-if="gaps" class="text-amber-700 underline underline-offset-4" @click="open = true; coverage = true">采集缺口 {{ gaps }} 个集群</button>
      </template>
      <button class="ml-auto flex items-center gap-1 rounded px-2 py-1 hover:bg-slate-100" :aria-expanded="open" @click="open = !open">
        {{ open ? '收起' : '查看容量' }}<ChevronDown :size="15" :class="{ 'rotate-180': open }"/>
      </button>
    </div>
    <div v-if="open" class="border-t border-slate-200 p-4">
      <div class="mb-3 flex flex-wrap items-center gap-2">
        <el-radio-group v-model="scope" size="small">
          <el-radio-button value="risk">风险卷</el-radio-button>
          <el-radio-button value="missing">缺指标 {{ data?.missing ?? '—' }}</el-radio-button>
          <el-radio-button value="all">全部</el-radio-button>
        </el-radio-group>
        <el-select v-model="cluster" filterable aria-label="容量监控集群" style="width: 195px">
          <el-option label="全部监控集群" :value="0"/>
          <el-option v-for="c in data?.clusters" :key="c.id" :value="c.id" :label="c.name"/>
        </el-select>
        <el-input v-model="q" clearable placeholder="搜索命名空间、类型、Pod、PVC 或存储类" style="width: 315px"/>
        <button class="ml-auto rounded px-2 py-1 hover:bg-slate-100" :aria-expanded="coverage" @click="coverage = !coverage">采集详情</button>
        <el-button :loading="loading" @click="load">读取最新快照</el-button>
      </div>
      <div v-if="coverage && data" class="mb-3 max-h-44 overflow-auto rounded bg-slate-50 p-3 text-xs">
        <div v-for="c in data.clusters" :key="c.id" class="flex flex-wrap gap-x-5 py-1">
          <strong>{{ c.name }}</strong>
          <span v-if="c.at">{{ new Date(c.at * 1000).toLocaleString() }} · 覆盖 {{ c.total - c.missing }}/{{ c.total }} 卷 · {{ c.origin }}</span>
          <span v-if="c.issue || c.missing" class="text-amber-700">{{ c.issue }} {{ c.missing ? c.missing + ' 个卷缺容量指标' : '' }}</span>
        </div>
      </div>
      <el-table v-if="data" :data="data.rows" size="small" max-height="440"
        :empty-text="!data.total ? '暂无匹配卷，请检查筛选与采集详情' : scope === 'risk' ? '有指标的卷未触发风险阈值' : '暂无匹配卷'">
        <el-table-column label="风险" width="78">
          <template #default="{ row }">
            <span :class="row.level >= 2 ? 'text-rose-700' : row.level ? 'text-amber-700' : 'text-slate-500'">
              {{ row.level ? levels[row.level] : row.usedPct < 0 ? '未知' : '正常' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="集群 / 命名空间" min-width="160">
          <template #default="{ row }">{{ row.cluster }}<div class="text-slate-500">{{ row.namespace }}</div></template>
        </el-table-column>
        <el-table-column label="PVC / 关联 Pod" min-width="225">
          <template #default="{ row }"><div class="break-all">{{ row.claim }}</div><div class="break-all text-slate-500">{{ row.pod || '—' }}</div><div v-if="row.missingReason" class="text-xs text-amber-700">{{ row.missingReason }}</div></template>
        </el-table-column>
        <el-table-column label="类型 / 存储类 / 来源" min-width="156">
          <template #default="{ row }">{{ row.engine }}<div class="text-slate-500">{{ row.class || '—' }} · {{ row.source || '缺指标' }}</div></template>
        </el-table-column>
        <el-table-column label="空间 / inode 已用" min-width="132">
          <template #default="{ row }">{{ pct(row.usedPct) }} / {{ pct(row.inodePct) }}</template>
        </el-table-column>
        <el-table-column label="可用 / 总量" min-width="154">
          <template #default="{ row }">{{ row.size ? bytes(row.free) + ' / ' + bytes(row.size) : '—' }}</template>
        </el-table-column>
        <el-table-column label="预计空间耗尽" width="130">
          <template #default="{ row }">
            {{ eta(row.hours) }}
            <div v-if="row.window" class="text-slate-500">近 {{ row.window }} 小时趋势</div>
          </template>
        </el-table-column>
      </el-table>
      <div class="mt-3 flex flex-wrap items-center justify-between gap-3 text-xs text-slate-500">
        <span>后台每 5 分钟采集，页面可见时每分钟读取快照，手动刷新仅读取快照。 空间或 inode 达 85% / 90% / 95%，或按近 1、6 小时净增长预计在 72 / 24 / 6 小时内耗尽，取较高风险。仅有 Kubelet 快照、无增长或历史不足时不预测。</span>
        <el-pagination v-if="data && data.matches > 20" v-model:current-page="page" :total="data.matches" :page-size="20" layout="total, prev, pager, next" small/>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, onUnmounted, ref, watch } from 'vue'
import { ChevronDown, HardDrive } from 'lucide-vue-next'
import request from '@/utils/request'

interface Snapshot {
  clusters: { id: number; name: string; at: number; origin: string; issue: string; missing: number; total: number }[]
  rows: {
    cluster: string; namespace: string; claim: string; pod: string; engine: string; class: string; source: string; missingReason?: string
    size: number; free: number; hours: number; window: number; usedPct: number; inodePct: number; level: number
  }[]
  total: number; risk: number; critical: number; missing: number; matches: number
}
const levels = ['', '预警', '严重', '紧急']
const pct = (v: number) => v < 0 ? '—' : v.toFixed(1) + '%'
const bytes = (v: number) => v >= 2 ** 40 ? (v / 2 ** 40).toFixed(2) + ' TiB'
  : v >= 2 ** 30 ? (v / 2 ** 30).toFixed(1) + ' GiB' : Math.ceil(v / 2 ** 20) + ' MiB'
const eta = (h: number) => h < 0 ? '—' : h === 0 ? '已耗尽' : h < 1 ? '不足 1 小时'
  : h <= 72 ? h.toFixed(1) + ' 小时' : Math.round(h / 24) + ' 天'
const data = ref<Snapshot>()
const gaps = computed(() => data.value?.clusters.filter(c => c.issue || c.missing).length)
const open = ref(false)
const coverage = ref(false)
const failed = ref(false)
const loading = ref(false)
const cluster = ref(0)
const q = ref('')
const page = ref(1)
const scope = ref('risk')
let timer: number | undefined
let debounce: number | undefined
let pending: AbortController | undefined
async function load() {
  window.clearTimeout(debounce)
  pending?.abort()
  const controller = new AbortController()
  pending = controller
  loading.value = true
  try {
    const result = await request.get<Snapshot>('/api/v1/plugins/kubernetes/inspection/capacity', {
      params: { cluster: cluster.value, page: page.value, scope: scope.value, q: q.value },
      signal: controller.signal, headers: { 'X-Silent-Error': '1' }
    })
    if (controller.signal.aborted) return
    failed.value = false
    data.value = result
    if (cluster.value && !result.clusters.some(c => c.id === cluster.value)) cluster.value = 0
    if (page.value > Math.max(1, Math.ceil(result.matches / 20))) page.value = 1
  } catch {
    if (!controller.signal.aborted) {
      failed.value = true
      data.value = undefined
    }
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}
watch([cluster, q, scope], () => {
  pending?.abort()
  page.value = 1
  window.clearTimeout(debounce)
  debounce = window.setTimeout(load, 280)
})
watch(page, () => load())
function start() {
  if (timer !== undefined) return
  void load()
  timer = window.setInterval(() => { if (!document.hidden && !loading.value) void load() }, 60000)
}
function stop() {
  window.clearInterval(timer)
  window.clearTimeout(debounce)
  pending?.abort()
  timer = undefined
}
onMounted(start)
onActivated(start)
onDeactivated(stop)
onUnmounted(stop)
</script>
