<script setup lang="ts">
import { shallowRef, ref, computed, watch, onMounted, onUnmounted, onActivated, onDeactivated } from 'vue'
import {
  Database,
  HardDrive,
  Server,
  ShieldAlert,
  AlertTriangle,
  RefreshCw,
  ChevronRight,
  Search,
  ChevronDown,
  Activity,
  Layers,
  Bell,
  Copy,
  CircleCheck,
} from 'lucide-vue-next'
import request from '@/utils/request'
import KafkaAccess from './KafkaAccess.vue'
import VolumePolicy from './VolumePolicy.vue'
import {
  aggregate,
  levels,
  colors,
  states,
  eligible,
  gap,
  special,
  abnormal,
  percent,
  bytes,
  eta,
  stamp,
  keyOf,
  title,
  includes,
  risk,
  type Volume,
  type Snapshot,
  type ResourceCoverage,
  supplemented,
} from './volumeView'

const api = '/api/v1/plugins/kubernetes/middleware-capacity'
type NodeGroup = { clusterId: number; onlineCount: number; nodes: unknown[]; coverage: ResourceCoverage }
const nodeGroups = shallowRef<Record<number, NodeGroup>>({})
const headers = { 'X-Silent-Error': '1' }
const data = shallowRef<Snapshot>({ clusters: [], rows: [] })
const busy = ref(false),
  failed = ref(false),
  loaded = ref(false)
const cluster = ref(0),
  engine = ref(''),
  query = ref(''),
  filter = ref('all'),
  tab = ref(0),
  page = ref(1)
const expanded = ref(new Set<string>()),
  coverage = ref(false),
  detail = ref(false),
  selected = ref('')
const volume = computed(() => data.value.rows.find((v) => keyOf(v) === selected.value))
const monitored = computed(() => data.value.clusters.filter((c) => !c.disabled))
const issues = computed(() => monitored.value.filter((c) => c.issue || c.gaps || !c.at).length)
const rows = computed(() => data.value.rows.filter((v) => !cluster.value || cluster.value === v.clusterId))
const types = computed(() => Array.from(new Set(rows.value.map((v) => v.engine))).sort())
const groups = computed(() => aggregate(rows.value))
const queryMatch = computed(() => {
  const q = query.value.trim().toLowerCase()
  const alias = new Map(data.value.clusters.map((c) => [c.id, c.alias]))
  return (v: Volume) =>
    (!engine.value || engine.value === v.engine) &&
    includes(
      q,
      v.cluster,
      alias.get(v.clusterId),
      v.namespace,
      v.instance,
      v.resourceName,
      v.workload,
      v.pod,
      v.engine,
      v.claim,
      v.pv,
      v.class,
      v.driver,
      v.node,
    )
})
const visible = computed(() => groups.value.filter((g) => g.volumes.some(queryMatch.value)))
const flat = computed(() => visible.value.flatMap((g) => g.volumes.filter(queryMatch.value)))
const applicable = computed(() => flat.value.filter(eligible))
const rate = computed(() =>
  applicable.value.length
    ? percent((100 * applicable.value.filter((v) => !gap(v)).length) / applicable.value.length)
    : '—',
)
const cards = computed(() => [
  { name: '监控集群', value: monitored.value.length, icon: Server, color: 'text-blue-700', key: 'cluster' },
  { name: '存储卷', value: flat.value.length, icon: HardDrive, color: 'text-slate-700', key: 'volumes' },
  {
    name: '紧急卷',
    value: flat.value.filter((v) => v.level === 3).length,
    icon: ShieldAlert,
    color: 'text-red-600',
    key: '3',
  },
  {
    name: '严重卷',
    value: flat.value.filter((v) => v.level === 2).length,
    icon: AlertTriangle,
    color: 'text-orange-600',
    key: '2',
  },
  { name: '活跃卷覆盖', value: rate.value, icon: CircleCheck, color: 'text-emerald-700', key: 'coverage' },
])
const distribution = computed(() =>
  levels.map((label, i) => ({ label, color: colors[i], count: flat.value.filter((v) => risk(v) === i).length })),
)
const ring = computed(() => {
  let n = 0
  return !flat.value.length
    ? '#e2e8f0'
    : 'conic-gradient(' +
        distribution.value
          .map((d) => {
            const start = n
            n += (360 * d.count) / flat.value.length
            return d.color + ' ' + start + 'deg ' + n + 'deg'
          })
          .join(',') +
        ')'
})
const ranking = computed(() => {
  const m = new Map<string, Volume>()
  for (const v of flat.value)
    if (v.usedPct >= 0 && v.usedPct > (m.get(v.engine)?.usedPct ?? -1)) m.set(v.engine, v)
  return [...m.values()].sort((a, b) => b.usedPct - a.usedPct).slice(0, 5)
})
const options = [
  ['all', '全部状态'],
  ['risk', '容量风险'],
  ['3', '紧急'],
  ['2', '严重'],
  ['1', '预警'],
  ['0', '正常'],
  ['4', '待核实或不适用'],
  ['bad', '运行异常'],
  ['gap', '缺容量指标'],
  ['idle', '闲置候选'],
  ['special', '特殊存储'],
]
function match(v: Volume) {
  switch (filter.value) {
    case 'all':
      return true
    case 'risk':
      return v.level > 0
    case 'bad':
      return abnormal(v)
    case 'gap':
      return gap(v)
    case 'idle':
      return v.state === 'idle'
    case 'special':
      return special(v)
    default:
      return String(risk(v)) === filter.value
  }
}
const filtered = computed(() =>
  visible.value.filter((g) => g.volumes.some((v) => queryMatch.value(v) && match(v))),
)
const volumes = computed(() => flat.value.filter(match))
const changes = computed(() =>
  flat.value.flatMap((v) => (v.events || []).map((e) => ({ v, e }))).sort((a, b) => b.e.at - a.e.at),
)
const count = computed(() =>
  tab.value === 2 ? changes.value.length : tab.value === 1 ? volumes.value.length : filtered.value.length,
)
function slice<T>(items: T[]) {
  return items.slice((page.value - 1) * 15, page.value * 15)
}
const tabs = ['实例总览', '存储卷', '风险事件']
const updated = computed(() =>
  Math.max(0, ...monitored.value.filter((c) => !cluster.value || cluster.value === c.id).map((c) => c.at)),
)
function apply(f: string, t = 0) {
  tab.value = t
  filter.value = f
  page.value = 1
}
function card(key: string) {
  if (key === 'cluster' || key === 'coverage') coverage.value = true
  else apply(key === 'volumes' ? 'all' : key, 1)
}
function selectCluster(id: number) {
  reset()
  cluster.value = id
  coverage.value = false
}
function reset() {
  cluster.value = 0
  engine.value = ''
  query.value = ''
  apply('all')
}
function toggle(id: string) {
  if (expanded.value.has(id)) expanded.value.delete(id)
  else expanded.value.add(id)
}
watch(cluster, () => (engine.value = ''))
watch(query, () => {
  filter.value = 'all'
  if (tab.value === 2) tab.value = 0
})
watch([cluster, engine, filter, query, tab], () => {
  page.value = 1
  expanded.value.clear()
})
watch(count, (n) => {
  page.value = Math.min(page.value, Math.max(1, Math.ceil(n / 15)))
})
const trace = shallowRef<[number, number][]>([]),
  range = ref(24),
  loadingTrend = ref(false),
  trendFailed = ref(false)
let trendID = 0
async function readTrend() {
  const v = volume.value,
    id = ++trendID
  if (!v || !detail.value) return
  loadingTrend.value = true
  trendFailed.value = false
  try {
    const result = await request.get<{ trend?: [number, number][] }>(api, {
      headers,
      params: { cluster: v.clusterId, volume: v.namespace + '/' + v.claim },
    })
    if (id === trendID) trace.value = result.trend || []
  } catch {
    if (id === trendID) trendFailed.value = true
  } finally {
    if (id === trendID) loadingTrend.value = false
  }
}
function inspect(v: Volume) {
  selected.value = keyOf(v)
  trace.value = []
  detail.value = true
  range.value = 24
  copied.value = ''
  void readTrend()
}
const chart = computed(() => {
  const end = trace.value[trace.value.length - 1]?.[0] || 0,
    span = range.value * 3600
  const points = trace.value.filter((p) => p[0] >= end - span && p[1] >= 0)
  const start = points[0]?.[0] || end
  const path = points
    .map(
      ([t, y], i) =>
        (!i || t - points[i - 1]![0] > (end - t >= 86400 ? 7500 : 720) ? 'M' : 'L') +
        ((t - start) * 400) / Math.max(1, end - start) +
        ' ' +
        (100 - y),
    )
    .join(' ')
  return { points, path, start, end }
})
const copied = ref('')
async function copy(value: string) {
  try {
    if (navigator.clipboard) await navigator.clipboard.writeText(value)
    else {
      const el = document.createElement('textarea')
      el.value = value
      document.body.appendChild(el)
      el.select()
      try {
        if (!document.execCommand('copy')) throw Error()
      } finally {
        el.remove()
      }
    }
    copied.value = '已复制 ' + value
  } catch {
    copied.value = '请选中文字手动复制'
  }
}
const fields = computed(() => {
  const v = volume.value
  if (!v) return []
  return [
    ['集群', v.cluster],
    ['命名空间', v.namespace],
    ['平台实例', v.instance || (v.instanceSource === 'conflict' ? '标签冲突' : '未识别')],
    ['实例来源', v.instanceSource],
    ['资源名', v.resourceName],
    ['InstanceSet', v.workload],
    ['Pod', v.pod],
    ['节点', v.node],
    ['PVC', v.claim],
    ['PV', v.pv],
    ['存储类', v.class],
    ['存储类型', v.storageKind],
    ['驱动', v.driver],
    ['允许扩容', v.expand == null ? '未知' : v.expand ? '允许，需核实存储池余量' : '否'],
    ['申请容量', bytes(v.requested)],
    ['采集来源', v.source],
    ['预测来源', v.forecast || '暂无趋势'],
    ['最后活跃', stamp(v.lastActive)],
    ['闲置起点', stamp(v.idleSince)],
  ].filter((f) => f[1]) as [string, string][]
})
let timer: number | undefined, pending: AbortController | undefined
async function load() {
  if (busy.value || document.hidden) return
  const controller = new AbortController()
  pending = controller
  busy.value = true
  try {
    const result = await request.get<Snapshot>(api, { headers, signal: controller.signal })
    if (controller.signal.aborted) return
    data.value = result
    failed.value = false
    loaded.value = true
    if (cluster.value && !result.clusters.some((c) => c.id === cluster.value && !c.disabled)) cluster.value = 0
    if (engine.value && !types.value.includes(engine.value)) engine.value = ''
    if (detail.value) {
      if (volume.value) void readTrend()
      else detail.value = false
    }
  } catch {
    if (!controller.signal.aborted) {
      failed.value = true
      data.value = { clusters: [], rows: [] }
      detail.value = false
    }
  } finally {
    if (pending === controller) busy.value = false
  }
}
function start() {
  if (timer !== undefined) return
  void load()
  timer = window.setInterval(load, 60000)
  document.addEventListener('visibilitychange', load)
}
function stop() {
  pending?.abort()
  pending = undefined
  busy.value = false
  window.clearInterval(timer)
  timer = undefined
  document.removeEventListener('visibilitychange', load)
  trendID++
}
// 仅在查看覆盖时读取已采集的集群摘要，不触发实时巡检。
watch(coverage, async open => {
  if (!open) return
  nodeGroups.value = {}
  try {
    const groups = await request.get<NodeGroup[]>('/api/v1/plugins/monitor/cluster-nodes', { headers })
    if (Array.isArray(groups)) nodeGroups.value = Object.fromEntries(groups.filter(g => g.clusterId && g.coverage).map(g => [g.clusterId, g]))
  } catch { /* 节点权限与卷权限独立 */ }
})
onMounted(start)
onActivated(start)
onUnmounted(stop)
onDeactivated(stop)
</script>
<template>
  <main class="monitor space-y-4 text-sm text-slate-700 tabular-nums">
    <header class="flex flex-wrap items-center gap-3">
      <div class="rounded-xl bg-slate-900 p-2.5 text-white"><Activity :size="21" /></div>
      <div>
        <h1 class="text-xl font-semibold tracking-tight text-slate-950">中间件监控</h1>
        <div class="text-xs text-slate-500">存储与挂载 · 每 5 分钟采集 · 最新快照 {{ stamp(updated) }}</div>
      </div>
      <button
        class="ml-auto text-xs font-medium"
        :class="issues ? 'text-amber-700' : 'text-blue-700'"
        @click="coverage = true"
      >
        集群覆盖 {{ issues ? '· ' + issues + ' 个提示' : '' }} ↗
      </button>
      <KafkaAccess :clusters="data.clusters" />
      <VolumePolicy :rows="data.rows" />
      <el-button :loading="busy" @click="load"><RefreshCw v-if="!busy" :size="14" class="mr-2" />刷新</el-button>
    </header>
    <div v-if="failed" role="alert" class="box p-4 text-rose-700">快照读取失败，请检查权限或稍后刷新。</div>
    <el-skeleton v-else-if="!loaded" animated :rows="7" />
    <template v-else>
      <section class="grid grid-cols-2 gap-3 lg:grid-cols-5">
        <button
          v-for="c in cards"
          :key="c.key"
          @click="card(c.key)"
          class="box flex items-center justify-between px-5 py-4 text-left hover:border-blue-400"
        >
          <div>
            <div class="mb-1 text-xs text-slate-600">{{ c.name }}</div>
            <strong class="text-2xl font-semibold" :class="c.color">{{ c.value }}</strong>
          </div>
          <component :is="c.icon" :size="22" :class="c.color" />
        </button>
      </section>
      <section class="grid gap-4 lg:grid-cols-2">
        <div class="box p-5">
          <h2>卷风险分布</h2>
          <div class="mt-3 flex items-center justify-around gap-5">
            <div class="grid h-32 w-32 shrink-0 place-items-center rounded-full" :style="{ background: ring }">
              <button
                class="grid h-24 w-24 content-center rounded-full bg-white text-xs text-slate-500"
                @click="apply('risk', 1)"
              >
                <strong class="text-2xl text-slate-900">{{ flat.filter((v) => v.level > 0).length }}</strong
                >风险卷
              </button>
            </div>
            <div class="w-full max-w-60">
              <button
                v-for="(d, i) in distribution"
                :key="d.label"
                class="flex w-full items-center gap-2 rounded px-2 py-1 text-xs hover:bg-slate-50"
                @click="apply(String(i), 1)"
              >
                <span class="h-2 w-2 rounded-full" :style="{ background: d.color }" />{{
                  i === 4 ? '待核实或不适用' : d.label
                }}<b class="ml-auto">{{ d.count }}</b>
              </button>
            </div>
          </div>
        </div>
        <div class="box p-5">
          <h2>空间使用率排行 <span class="ml-2 text-xs font-normal text-slate-500">各类型最高值 · 前 5</span></h2>
          <div class="mt-3 space-y-1">
            <button
              v-for="v in ranking"
              :key="v.engine"
              class="flex w-full items-center gap-3 py-1 text-xs hover:text-blue-700"
              :title="v.cluster + ' / ' + title(v)"
              @click="inspect(v)"
            >
              <span class="w-24 truncate text-left">{{ v.engine }}</span
              ><span class="bar"><i :style="{ width: percent(v.usedPct), background: colors[v.level] }" /></span
              ><b class="w-14 text-right">{{ percent(v.usedPct) }}</b>
            </button>
            <div v-if="!ranking.length" class="py-10 text-center text-slate-500">暂无空间指标</div>
          </div>
        </div>
      </section>
      <section class="box overflow-hidden">
        <div class="flex flex-wrap items-center gap-x-5 border-b border-slate-100 px-5">
          <button
            v-for="(name, i) in tabs"
            :key="name"
            :aria-pressed="tab === i"
            class="flex items-center gap-2 border-b-2 py-3"
            :class="
              tab === i ? 'border-blue-600 font-semibold text-blue-700' : 'border-transparent text-slate-600'
            "
            @click="apply('all', i)"
          >
            <component :is="[Database, Layers, Bell][i]" :size="15" />{{ name }}
          </button>
          <button class="ml-auto text-xs text-slate-600 hover:text-blue-700" @click="apply('bad', 1)">
            运行异常 {{ flat.filter(abnormal).length }}
          </button>
          <button class="text-xs text-slate-600 hover:text-blue-700" @click="apply('gap', 1)">
            缺指标 {{ flat.filter(gap).length }}
          </button>
        </div>
        <div class="flex flex-wrap items-center gap-2 px-4 py-3">
          <el-input
            v-model="query"
            :prefix-icon="Search"
            clearable
            placeholder="实例、PVC、Pod、资源名或节点"
            style="width: min(100%, 300px)"
          />
          <el-select v-model="cluster" filterable aria-label="监控集群" style="width: 195px"
            ><el-option label="全部监控集群" :value="0" /><el-option
              v-for="c in monitored"
              :key="c.id"
              :label="c.name"
              :value="c.id"
          /></el-select>
          <el-select v-model="engine" placeholder="全部类型" aria-label="类型" style="width: 148px"
            ><el-option label="全部类型" value="" /><el-option v-for="e in types" :key="e" :label="e" :value="e"
          /></el-select>
          <el-select v-if="tab !== 2" v-model="filter" aria-label="状态" style="width: 145px"
            ><el-option v-for="f in options" :key="f[0]" :value="f[0]" :label="f[1]"
          /></el-select>
          <button class="ml-auto text-xs text-blue-700" @click="reset">重置</button>
        </div>
        <div v-if="tab === 2" class="px-5 pb-3 text-xs text-slate-500">
          本次服务运行期间的卷风险变化，每卷最近 12 条。投递回执请查看通知对象。
        </div>
        <div v-if="tab === 1 && filter === 'idle'" class="px-5 pb-3 text-xs text-amber-800">
          申请量 {{ bytes(volumes.reduce((n, v) => n + v.requested, 0)) }} · 无引用不代表可以删除
        </div>
        <div class="overflow-x-auto">
          <table v-if="tab === 0">
            <thead>
              <tr>
                <th>风险</th>
                <th>实例 / 类型</th>
                <th>集群 / 命名空间</th>
                <th>卷数</th>
                <th>最高空间使用率</th>
                <th>最早耗尽</th>
              </tr>
            </thead>
            <tbody>
              <template v-for="g in slice(filtered)" :key="g.id">
                <tr class="cursor-pointer hover:bg-slate-50" @click="toggle(g.id)">
                  <td>
                    <button
                      class="flex items-center gap-2"
                      :aria-expanded="expanded.has(g.id)"
                      :aria-label="'展开 ' + title(g.first)"
                    >
                      <component :is="expanded.has(g.id) ? ChevronDown : ChevronRight" :size="15" /><i
                        class="dot"
                        :style="{ background: colors[g.level] }"
                      />{{ levels[g.level] }}
                    </button>
                  </td>
                  <td class="wrap">
                    <b>{{ title(g.first) }}</b
                    ><small>{{ g.first.engine }}{{ !g.first.instance ? ' · 按卷显示' : '' }}</small>
                  </td>
                  <td>
                    {{ g.first.cluster }}<small>{{ g.first.namespace }}</small>
                  </td>
                  <td>
                    {{ g.volumes.length
                    }}<small v-if="g.bad || g.gaps">{{ g.bad ? '异常 ' + g.bad : '缺指标 ' + g.gaps }}</small>
                  </td>
                  <td>
                    <div class="flex items-center gap-2">
                      <span class="bar"
                        ><i
                          :style="{
                            width: g.used < 0 ? '0' : percent(g.used),
                            background: colors[g.first.level],
                          }" /></span
                      >{{ percent(g.used) }}
                    </div>
                  </td>
                  <td>{{ eta(g.hours) }}</td>
                </tr>
                <template v-if="expanded.has(g.id)">
                  <tr
                    v-for="v in g.volumes"
                    :key="keyOf(v)"
                    class="cursor-pointer bg-slate-50 hover:bg-blue-50"
                    @click="inspect(v)"
                  >
                    <td><i class="dot" :style="{ background: colors[risk(v)] }" /> {{ states[v.state] }}</td>
                    <td colspan="2" class="wrap">
                      <button class="text-left text-blue-700">{{ v.claim }}</button
                      ><small>{{ v.pod || '无关联 Pod' }}</small>
                    </td>
                    <td colspan="2">
                      {{ percent(v.usedPct) }} · 余 {{ v.usedPct >= 0 ? bytes(v.free) : '—'
                      }}<small>总量 {{ v.size ? bytes(v.size) : '—' }} · inode {{ percent(v.inodePct) }}</small>
                    </td>
                    <td>{{ eta(v.hours) }} ↗</td>
                  </tr>
                </template>
              </template>
            </tbody>
          </table>
          <table v-else-if="tab === 1">
            <thead>
              <tr>
                <th>风险 / 状态</th>
                <th>实例 / PVC</th>
                <th>集群 / 命名空间</th>
                <th>存储类</th>
                <th>空间 / inode</th>
                <th>可用 / 总量</th>
                <th>预计耗尽</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="v in slice(volumes)"
                :key="keyOf(v)"
                @click="inspect(v)"
                class="cursor-pointer hover:bg-slate-50"
              >
                <td>
                  <i class="dot" :style="{ background: colors[risk(v)] }" /> {{ levels[risk(v)]
                  }}<small>{{ states[v.state] }}</small>
                </td>
                <td class="wrap">
                  <button class="text-left font-medium text-blue-700">{{ v.instance || '实例未识别' }}</button
                  ><small>{{ v.claim }}</small>
                </td>
                <td>
                  {{ v.cluster }}<small>{{ v.namespace }}</small>
                </td>
                <td>
                  {{ v.class || '—' }}<small>{{ v.storageKind || v.source }}</small>
                </td>
                <td>{{ percent(v.usedPct) }} / {{ percent(v.inodePct) }}</td>
                <td>{{ v.usedPct >= 0 ? bytes(v.free) + ' / ' + bytes(v.size) : '—' }}</td>
                <td>{{ eta(v.hours) }}</td>
              </tr>
            </tbody>
          </table>
          <table v-else>
            <thead>
              <tr>
                <th>采样时间</th>
                <th>风险</th>
                <th>集群 / 命名空间</th>
                <th>实例 / PVC</th>
                <th>空间 / inode</th>
                <th>预计耗尽</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="{ v, e } in slice(changes)"
                :key="keyOf(v) + e.at"
                class="cursor-pointer hover:bg-slate-50"
                @click="inspect(v)"
              >
                <td>{{ stamp(e.at) }}</td>
                <td><i class="dot" :style="{ background: colors[e.level] }" /> {{ levels[e.level] }}</td>
                <td>
                  {{ v.cluster }}<small>{{ v.namespace }}</small>
                </td>
                <td class="wrap">
                  <button class="text-blue-700">{{ v.instance || v.engine }}</button><small>{{ v.claim }}</small>
                </td>
                <td>{{ percent(e.used) }} / {{ percent(e.inode) }}</td>
                <td>{{ eta(e.hours) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="!count" class="py-10 text-center text-slate-500">
          {{
            !monitored.length
              ? '暂无可管理的监控集群'
              : tab === 2
                ? '暂无风险变化记录'
                : '未找到匹配项，请检查筛选与集群覆盖'
          }}
        </div>
        <div class="flex flex-wrap items-center justify-between gap-3 p-4 text-xs text-slate-500">
          <span
            >共 {{ count }} {{ ['组', '个卷', '条记录'][tab] }} ·
            {{ tab === 0 ? '实例展示全部关联卷，未识别实例按卷单列' : '点击行查看卷详情' }}</span
          >
          <el-pagination
            v-if="count > 15"
            v-model:current-page="page"
            small
            layout="prev,pager,next"
            :page-size="15"
            :total="count"
          />
        </div>
      </section>
    </template>
    <el-drawer v-model="coverage" title="集群覆盖" size="min(580px,100vw)" append-to-body>
      <p class="mb-4 text-sm text-slate-600">
        已监控 {{ monitored.length }} · 未监控 {{ data.clusters.length - monitored.length }} · 采集提示
        {{ issues }}
      </p>
      <div v-for="c in data.clusters" :key="c.id" class="border-b border-slate-200 py-3 text-sm">
        <div class="flex items-center justify-between gap-2">
          <button
            :disabled="!!c.disabled"
            class="break-all text-left font-semibold text-blue-700 disabled:text-slate-500"
            @click="selectCluster(c.id)"
          >
            {{ c.name }}
          </button>
          <span
            class="shrink-0"
            :class="c.disabled ? 'text-slate-500' : c.issue || c.gaps ? 'text-orange-700' : 'text-emerald-700'"
            >{{ c.disabled ? '未监控' : c.issue || c.gaps ? '采集提示' : '已监控' }}</span
          >
        </div>
        <div class="mt-1 text-xs text-slate-500">
          {{ c.alias }}
          <span v-if="!c.disabled"
            >{{ c.origin }} · 活跃卷覆盖 {{ c.active - c.gaps }} / {{ c.active }} · {{ stamp(c.at) }}</span
          >
        </div>
        <div v-if="!c.disabled" class="mt-2 flex flex-wrap gap-2 text-xs text-slate-600">
          <template v-if="nodeGroups[c.id]">
            <span>就绪 {{ nodeGroups[c.id]?.onlineCount }}/{{ nodeGroups[c.id]?.nodes.length }}</span>
            <span>资源 {{ nodeGroups[c.id]?.coverage.covered }}/{{ nodeGroups[c.id]?.nodes.length }}</span>
            <span v-if="supplemented(nodeGroups[c.id]?.coverage)" class="text-amber-700">补采 {{ supplemented(nodeGroups[c.id]?.coverage) }} 台</span>
          </template>
          <span v-else>暂无节点快照</span>
          <span v-if="c.supplemented">Kubelet 补采 {{ c.supplemented }} 卷</span>
          <span v-if="c.local">本地历史 {{ c.local }} 卷</span>
          <span v-if="c.warming">积累中 {{ c.warming }} 卷</span>
        </div>
        <div v-if="c.issue || c.gaps" class="mt-1 text-xs text-amber-800">
          {{ c.issue }} {{ c.gaps ? c.gaps + ' 个卷缺指标' : '' }}
        </div>
      </div>
      <p class="mt-4 text-xs text-slate-500">范围与 Prometheus 关联可在容器管理 → 集群巡检 → 巡检配置中调整。</p>
    </el-drawer>
    <el-drawer v-model="detail" size="min(570px,100vw)" title="存储卷详情" append-to-body>
      <div v-if="volume" class="space-y-5 break-all text-sm text-slate-700 tabular-nums">
        <div>
          <div class="text-lg font-semibold text-slate-900">
            {{ volume.instance || '实例未识别' }} · {{ volume.engine }}
          </div>
          <div class="mt-1">{{ volume.claim }}</div>
          <p v-if="volume.reason || volume.missingReason || special(volume)" class="mt-2 text-amber-800">
            {{ volume.reason || volume.missingReason || '特殊存储不参与水位预测' }}
          </p>
        </div>
        <div class="grid grid-cols-3 gap-2 rounded-lg bg-slate-50 p-4">
          <div>
            空间 / inode
            <div class="mt-1 font-semibold">{{ percent(volume.usedPct) }} / {{ percent(volume.inodePct) }}</div>
          </div>
          <div>
            剩余 / 总量
            <div class="mt-1 font-semibold">
              {{ volume.usedPct >= 0 ? bytes(volume.free) + ' / ' + bytes(volume.size) : '—' }}
            </div>
          </div>
          <div>
            预计耗尽
            <div class="mt-1 font-semibold">{{ eta(volume.hours) }}</div>
            <span v-if="volume.window" class="text-xs">{{ volume.forecast }} · 近 {{ volume.window }} 小时趋势</span>
            <span v-else-if="volume.forecast" class="text-xs">{{ volume.forecast }}</span>
          </div>
        </div>
        <div v-if="!special(volume)" class="rounded-lg bg-slate-50 p-3 text-xs leading-5">
          <strong>{{ volume.category }} · {{ levels[risk(volume)] }}</strong>
          <div v-if="volume.trigger">{{ volume.trigger }}</div>
          <div v-if="eligible(volume) && volume.level >= 2">
            {{ volume.delay ? '持续确认 ' + volume.delay + ' 分钟' : '本轮达到紧急水位' }} ·
            是否推送取决于通知开关和去重状态
          </div>
        </div>
        <section v-if="!special(volume)">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <b>空间使用率</b>
            <div class="flex gap-1">
              <button
                v-for="n in [1, 6, 24, 168]"
                :key="n"
                class="rounded px-2 py-1 text-xs"
                :class="range === n ? 'bg-blue-50 text-blue-800' : 'text-slate-600'"
                @click="range = n"
              >
                {{ n === 168 ? '7 天' : n + ' 小时' }}
              </button>
            </div>
          </div>
          <div
            v-if="loadingTrend || trendFailed || chart.points.length < 2"
            class="py-6 text-center text-slate-500"
          >
            {{ loadingTrend ? '加载中…' : trendFailed ? '趋势读取失败' : '等待至少两次有效采样' }}
          </div>
          <div v-else class="my-2">
            <svg viewBox="0 0 440 120" class="w-full" role="img" aria-label="空间使用率趋势">
              <g transform="translate(35,10)">
                <g v-for="v in [0, 50, 100]" :key="v">
                  <line :y1="100 - v" :y2="100 - v" x2="400" stroke="#e2e8f0" stroke-dasharray="3 3" />
                  <text x="-4" :y="103 - v" text-anchor="end" font-size="10" fill="#64748b">{{ v }}%</text>
                </g>
                <line
                  x2="400"
                  :y1="100 - volume.severePct"
                  :y2="100 - volume.severePct"
                  stroke="#fb923c"
                  stroke-dasharray="4 3"
                />
                <path :d="chart.path" stroke="#2563eb" stroke-width="2" fill="none" />
                <circle
                  v-for="p in chart.points"
                  :key="p[0]"
                  :cx="((p[0] - chart.start) * 400) / Math.max(1, chart.end - chart.start)"
                  :cy="100 - p[1]"
                  r="1.4"
                  fill="#2563eb"
                >
                  <title>{{ stamp(p[0]) }} · {{ percent(p[1]) }}</title>
                </circle>
              </g>
            </svg>
            <div class="flex justify-between text-xs text-slate-500">
              <span>{{ stamp(chart.start) }}</span
              >{{ stamp(chart.end) }}
            </div>
          </div>
          <p class="text-xs text-slate-500">
            按本次运行的实际采样区间绘制，橙线为严重水位 {{ volume.severePct }}%。
          </p>
        </section>
        <section>
          <h3 class="mb-2 font-semibold">资源信息</h3>
          <div v-for="f in fields" :key="f[0]" class="flex gap-3 border-b border-slate-100 py-1.5">
            <span class="w-24 shrink-0 text-slate-500">{{ f[0] }}</span
            ><span class="flex-1 select-text">{{ f[1] }}</span
            ><button :aria-label="'复制' + f[0]" class="text-slate-500 hover:text-blue-700" @click="copy(f[1])">
              <Copy :size="13" />
            </button>
          </div>
          <div role="status" class="text-xs text-blue-700">{{ copied }}</div>
        </section>
        <section>
          <b>近期风险变化</b>
          <p v-if="!volume.events?.length" class="mt-2 text-slate-500">暂无记录</p>
          <div v-for="e in volume.events" :key="e.at" class="mt-2 flex justify-between text-xs">
            <span>{{ stamp(e.at) }}</span
            >{{ levels[e.level] }} · 空间 {{ percent(e.used) }} · inode {{ percent(e.inode) }}
          </div>
        </section>
      </div>
    </el-drawer>
  </main>
</template>

<style scoped>
.monitor {
  padding: 16px;
  min-height: 100%;
  background: var(--saas-surface-soft, #f8fafc);
}
.box {
  background: var(--saas-surface, white);
  border: 1px solid var(--saas-border, #e2e8f0);
  border-radius: 12px;
}
h2 {
  font-size: 14px;
  font-weight: 600;
  color: var(--saas-ink, #0f172a);
}
button {
  cursor: pointer;
}
button:disabled {
  cursor: default;
}
table {
  width: 100%;
  min-width: 880px;
  text-align: left;
  font-size: 13px;
  border-collapse: collapse;
}
th,
td {
  padding: 12px 16px;
  border-bottom: 1px solid var(--saas-border, #e2e8f0);
}
th {
  font-size: 12px;
  font-weight: 500;
  color: #475569;
  background: #f8fafc;
}
td {
  max-width: 260px;
  overflow-wrap: anywhere;
}
td.wrap {
  min-width: 195px;
  width: 28%;
}
td small {
  display: block;
  margin-top: 3px;
  color: #64748b;
  font-size: 12px;
}
.bar {
  display: block;
  flex: 1;
  min-width: 60px;
  height: 7px;
  background: #edf2f7;
  border-radius: 6px;
  overflow: hidden;
}
.bar i {
  display: block;
  height: 100%;
  border-radius: 6px;
}
.dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
}
</style>
