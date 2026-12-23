<script setup lang="ts">
import { ref, computed, onUnmounted } from 'vue'
import { Network } from 'lucide-vue-next'
import { useUserStore } from '@/stores/user'
import request from '@/utils/request'
import type { Coverage } from './volumeView'

type Row = {
  name: string
  namespace: string
  uid: string
  state: string
  address: string
  issues: string[]
  routes: string[]
  action: string
  before: string[]
  after: string[]
  actual: string[]
  ready: number
  updated: number
}
type Item = Row & { cluster: number; label: string }
type Preview = { row: Row; token: string }
const props = defineProps<{ clusters: Coverage[] }>()
const store = useUserStore()
const admin = computed(() => store.userInfo?.roles?.some((r: { code: string }) => r.code === 'admin'))
const url = '/api/v1/plugins/kubernetes/kafka-access/'
const silent = { headers: { 'X-Silent-Error': '1' } }
const show = ref(false),
  busy = ref(false),
  scanning = ref(false),
  searched = ref(false),
  selected = ref<number[]>([]),
  rows = ref<Item[]>([]),
  notes = ref<string[]>([]),
  finished = ref(0),
  total = ref(0),
  query = ref(''),
  onlyRisk = ref(false)
const error = ref(''),
  notice = ref(''),
  plan = ref<{ item: Item; token: string }>(),
  confirmed = ref(false),
  tracking = ref<Item>()
const risk = (r: Item) => r.state !== '配置一致' && r.state !== '未开启'
const filtered = computed(() =>
  rows.value
    .filter(
      (r) =>
        (!onlyRisk.value || risk(r)) &&
        [r.label, r.namespace, r.name, r.address]
          .join(' ')
          .toLowerCase()
          .includes(query.value.trim().toLowerCase()),
    )
    .sort((a, b) => Number(risk(b)) - Number(risk(a)) || a.label.localeCompare(b.label)),
)
const fields = ['EnableExternal', 'MultiAddresses', 'ExternalAddress']
const msg = (e: unknown) => (e as { message?: string })?.message || '请求失败，请检查网络和管理员权限'
const payload = (r: Item) => ({
  cluster: r.cluster,
  namespace: r.namespace,
  name: r.name,
  uid: r.uid,
  action: r.action,
})
const label = (c: Coverage) => (c.alias ? c.alias + ' · ' + c.name : c.name)
const locked = computed(() => busy.value || scanning.value || !!plan.value)
let timer: number | undefined,
  epoch = 0
function close() {
  window.clearTimeout(timer)
  epoch++
  plan.value = undefined
  tracking.value = undefined
  scanning.value = false
  busy.value = false
  error.value = ''
  notice.value = ''
}
onUnmounted(close)
async function scan() {
  if (locked.value) return
  close()
  const id = epoch
  const queue = props.clusters.filter((c) => (selected.value.length ? selected.value.includes(c.id) : !c.disabled))
  total.value = queue.length
  if (!total.value) {
    error.value = '请选择至少一个已导入的集群'
    return
  }
  rows.value = []
  notes.value = []
  finished.value = 0
  scanning.value = true
  searched.value = true
  async function worker() {
    while (id === epoch && queue.length) {
      const c = queue.shift()!
      try {
        const list = await request.post<Row[]>(url + 'scan', { cluster: c.id }, silent)
        if (id !== epoch) return
        if (!list.length) notes.value.push(label(c) + ' · 无 Kafka 实例')
        rows.value.push(...list.map((r) => ({ ...r, cluster: c.id, label: label(c) })))
      } catch (e) {
        if (id === epoch) notes.value.push(label(c) + ' · ' + msg(e))
      }
      if (id === epoch) finished.value++
    }
  }
  await Promise.all([worker(), worker(), worker()])
  if (id === epoch) scanning.value = false
}
function replace(r: Item) {
  rows.value = rows.value.map((x) => (x.uid === r.uid && x.cluster === r.cluster ? r : x))
}
async function preview(r: Item) {
  if (locked.value) return
  close()
  const id = epoch
  confirmed.value = false
  busy.value = true
  try {
    const p = await request.post<Preview>(url + 'preview', payload(r), silent)
    if (id === epoch) plan.value = { item: { ...r, ...p.row }, token: p.token }
  } catch (e) {
    if (id === epoch) error.value = msg(e)
  } finally {
    if (id === epoch) busy.value = false
  }
}
async function follow(r: Item, id: number, end: number) {
  if (epoch !== id) return
  try {
    const current = await request.post<Row>(url + 'progress', payload(r), silent)
    if (epoch !== id) return
    replace({ ...r, ...current })
    const ready = current.ready === 3 && current.updated === 3 && !current.issues.length
    if (ready && current.action === (r.action === 'repair' ? 'rollback' : 'repair')) {
      notice.value =
        r.name +
        (r.action === 'repair'
          ? ' · 配置与分区健康检查通过，请到中间件连通性验证外部握手。'
          : ' · 已恢复修复前的三项参数，分区健康检查通过。')
      tracking.value = undefined
      return
    }
    notice.value =
      r.name +
      ' · 就绪 ' +
      current.ready +
      '/3 · 已更新 ' +
      current.updated +
      '/3 · ' +
      (current.issues[0] || '等待 Operator 同步')
  } catch (e) {
    if (epoch !== id) return
    notice.value = msg(e)
  }
  if (Date.now() > end) {
    tracking.value = undefined
    notice.value += ' · 跟踪已超时，请重新检查。'
    return
  }
  timer = window.setTimeout(() => follow(r, id, end), 15000)
}
async function submit() {
  if (!plan.value || !confirmed.value || busy.value) return
  const { item, token } = plan.value,
    id = epoch
  busy.value = true
  error.value = ''
  try {
    await request.post(url + 'commit', { ...payload(item), token }, silent)
    if (id !== epoch) return
    plan.value = undefined
    tracking.value = item
    notice.value = '已提交，等待 Operator 同步。关闭或重新检查只会停止页面跟踪。'
    void follow(item, id, Date.now() + 12 * 60000)
  } catch (e) {
    if (id === epoch) {
      error.value = msg(e)
      plan.value = undefined
    }
  } finally {
    if (id === epoch) busy.value = false
  }
}
</script>
<template>
  <el-button v-if="admin" @click="show = true"><Network :size="15" class="mr-2" />Kafka 外部访问</el-button>
  <el-drawer
    v-if="admin"
    v-model="show"
    title="Kafka 外部访问"
    size="min(900px,100vw)"
    append-to-body
    :close-on-click-modal="false"
    :show-close="!busy"
    :close-on-press-escape="!busy"
    @close="close"
  >
    <div class="space-y-4 text-sm text-slate-700">
      <div v-if="!plan" class="flex flex-wrap items-center gap-2">
        <el-select
          v-model="selected"
          multiple
          filterable
          collapse-tags
          collapse-tags-tooltip
          clearable
          class="min-w-48 flex-1"
          placeholder="默认检查全部监控集群"
          :disabled="locked"
        >
          <el-option v-for="c in clusters" :key="c.id" :value="c.id" :label="label(c)" />
        </el-select>
        <el-button type="primary" :loading="scanning" :disabled="busy" @click="scan">批量检查</el-button>
      </div>
      <p v-if="error" class="rounded-lg bg-rose-50 p-3 text-rose-800" role="alert">{{ error }}</p>
      <p v-if="notice" class="rounded-lg bg-blue-50 p-3 text-blue-900" role="status">{{ notice }}</p>
      <section v-if="plan" class="space-y-4">
        <el-button text :disabled="busy" @click="plan = undefined">← 返回检查结果</el-button>
        <h3 class="text-lg font-semibold text-slate-900">
          {{ plan.item.action === 'repair' ? '修复' : '回退' }}预览 · {{ plan.item.name }}
        </h3>
        <p class="break-all">{{ plan.item.label }} / {{ plan.item.namespace }}</p>
        <div class="grid grid-cols-3 gap-2 rounded-lg border border-slate-200 p-3 text-xs">
          <strong>init 参数</strong><strong>当前</strong><strong>提交后</strong>
          <template v-for="(key, i) in fields" :key="key">
            <span class="break-all">{{ key }}</span
            ><span class="break-all">{{ plan.item.before[i] || '缺失' }}</span
            ><span class="break-all font-semibold text-blue-700">{{ plan.item.after[i] || '移除' }}</span>
          </template>
        </div>
        <p v-if="plan.item.action === 'repair'">
          路由、就绪端点、Exporter 和服务端模拟通过。将在 KafkaCluster 注解保存原始参数状态，便于回退。
        </p>
        <p v-else>
          回退仅还原三项 init 参数并删除回退标记。外部连接将中断，若 Pod 启动失败，请按手册核实版本后处理。
        </p>
        <p v-if="plan.item.issues.length" class="text-rose-700">{{ plan.item.issues.join(' · ') }}</p>
        <div class="rounded-lg bg-amber-50 p-3 text-amber-900">
          将触发三个 Broker 滚动更新，可能短暂影响读写。确认后无法通过关闭页面取消。预览 3 分钟内有效。
        </div>
        <el-checkbox v-model="confirmed">我已核对目标实例及维护窗口，允许滚动更新</el-checkbox>
        <div>
          <el-button type="primary" :disabled="!confirmed" :loading="busy" @click="submit"
            >确认{{ plan.item.action === 'repair' ? '修复' : '回退' }}</el-button
          >
        </div>
      </section>
      <template v-else>
        <p class="text-xs leading-5 text-slate-500">
          只读检查 · 按实例汇总，不发送企微通知。配置一致仅代表资源匹配，外部认证请使用<router-link class="text-blue-700 underline" to="/monitor/middleware-test" @click="show=false">中间件连通性测试</router-link>。
        </p>
        <template v-if="searched">
          <div class="flex flex-wrap items-center gap-3">
            <strong>集群 {{ finished }}/{{ total }}</strong
            ><span>{{ rows.length }} 个实例</span>
            <el-checkbox v-model="onlyRisk">仅看异常 {{ rows.filter(risk).length }}</el-checkbox>
            <el-input v-model="query" clearable placeholder="搜索集群、实例、地址" style="max-width: 240px" />
          </div>
          <details v-if="notes.length" class="rounded-lg bg-slate-50 p-3 text-xs leading-6">
            <summary class="cursor-pointer">无实例或未完成检查 · {{ notes.length }} 个集群</summary>
            <p v-for="n in notes" :key="n">{{ n }}</p>
          </details>
          <article
            v-for="r in filtered"
            :key="r.cluster + '-' + r.uid"
            class="space-y-2 rounded-lg border border-slate-200 p-4"
          >
            <div class="flex flex-wrap items-center gap-2">
              <strong class="break-all text-slate-900">{{ r.name }}</strong>
              <span :class="risk(r) ? 'text-amber-800' : 'text-slate-600'">{{ r.state }}</span>
              <span v-if="r.address" class="text-xs">就绪 {{ r.ready }}/3</span>
              <el-button
                v-if="r.action"
                size="small"
                class="ml-auto"
                :disabled="locked || (!!tracking && tracking.uid !== r.uid)"
                @click="preview(r)"
                >{{ r.action === 'repair' ? '预览修复' : '预览回退' }}</el-button
              >
            </div>
            <div class="break-all text-xs text-slate-500">{{ r.label }} / {{ r.namespace }}</div>
            <p v-if="r.address" class="break-all font-mono text-xs">{{ r.address }}</p>
            <p v-if="r.issues.length" class="text-xs text-amber-800">{{ r.issues.join(' · ') }}</p>
            <details v-if="r.address" class="text-xs leading-6">
              <summary class="cursor-pointer">参数与路由 · {{ r.routes.length }}/3</summary>
              <p v-for="(key, i) in fields" :key="key" class="break-all">
                {{ key }} · CR {{ r.before[i] || '缺失' }} · StatefulSet {{ r.actual[i] || '缺失' }}
              </p>
              <p v-for="route in r.routes" :key="route">{{ route }}</p>
            </details>
          </article>
          <p v-if="!scanning && !filtered.length" class="py-6 text-center text-slate-500">没有匹配的实例</p>
        </template>
      </template>
    </div>
  </el-drawer>
</template>
