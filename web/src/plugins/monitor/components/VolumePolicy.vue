<script setup lang="ts">
import { ref, computed } from 'vue'
import { SlidersHorizontal } from 'lucide-vue-next'
import { ElMessageBox } from 'element-plus'
import request from '@/utils/request'
import { useUserStore } from '@/stores/user'
import { eligible, type Volume } from './volumeView'

const props = defineProps<{ rows: Volume[] }>()
const groups = [
  { key: 'database', name: '数据库', hint: 'Kingbase、PostgreSQL、MySQL、MongoDB' },
  {
    key: 'middleware',
    name: '中间件',
    hint: 'Redis、Kafka、Elasticsearch、RocketMQ、RabbitMQ、ZooKeeper、Nacos 及其他',
  },
  { key: 'platform', name: '基础组件', hint: 'Prometheus、Grafana、Harbor、GitLab、Jenkins、Nexus、MinIO' },
] as const
const fields = [
  ['warn', '预警', 1, 98, 1],
  ['severe', '严重', 2, 99, 1],
  ['urgent', '紧急', 3, 100, 1],
  ['floor', '启用水位 %', 1, 100, 1],
  ['free', '严重 GiB', 0.01, 10240, 0.1],
  ['criticalFree', '紧急 GiB', 0.01, 10240, 0.1],
  ['hours', '严重', 2, 72, 1],
  ['criticalHours', '紧急', 1, 71, 1],
  ['delay', '严重水位', 5, 120, 5],
  ['freeDelay', '剩余量严重', 5, 120, 5],
  ['trendDelay', '趋势复核', 5, 120, 5],
  ['repeat', '严重', 1, 168, 1],
  ['criticalRepeat', '紧急', 1, 168, 1],
] as const
const sections = [
  { name: '空间或 inode 使用率 ≥ %', items: fields.slice(0, 3) },
  { name: '剩余空间 ≤ GiB', items: fields.slice(3, 6) },
  { name: '预计耗尽 ≤ 小时', items: fields.slice(6, 8) },
  { name: '持续确认 · 分钟', items: fields.slice(8, 11) },
  { name: '重复提醒间隔 · 小时', items: fields.slice(11) },
]
type Rule = Record<(typeof fields)[number][0], number>
type Group = (typeof groups)[number]
type Policy = Record<Group['key'], Rule> & { version: number }
const store = useUserStore()
const admin = computed(() => store.userInfo?.roles?.some((r: { code: string }) => r.code === 'admin'))
const visible = ref(false),
  busy = ref(false),
  draft = ref<Policy>(),
  defaults = ref<Policy>(),
  original = ref('')
const selected = ref<Group>(groups[0]),
  error = ref(''),
  notice = ref('')
const rule = computed(() => draft.value?.[selected.value.key])
const api = '/api/v1/alert-relay/volume-policy'
const silent = { headers: { 'X-Silent-Error': '1' } }
async function open() {
  if (busy.value) return
  visible.value = true
  busy.value = true
  draft.value = undefined
  error.value = ''
  notice.value = ''
  try {
    const data = await request.get<{ policy: Policy; defaults: Policy }>(api, silent)
    draft.value = data.policy
    defaults.value = data.defaults
    original.value = JSON.stringify(data.policy)
  } catch {
    error.value = '无法读取策略，请检查管理员权限及平台版本'
  } finally {
    busy.value = false
  }
}
function restore() {
  notice.value = ''
  if (draft.value && defaults.value) draft.value[selected.value.key] = { ...defaults.value[selected.value.key] }
}
const invalid = computed(() => {
  if (!draft.value) return ''
  for (const g of groups) {
    const r = draft.value[g.key]
    for (const [key, label, min, max, step] of fields) {
      const n = r[key]
      if (!Number.isFinite(n) || n < min || n > max || (step >= 1 && n % step !== 0))
        return g.name + ' · ' + label + ' 超出范围或步长不正确'
    }
    if (!(r.warn < r.severe && r.severe < r.urgent)) return g.name + ' · 水位必须满足预警 < 严重 < 紧急'
    if (r.free <= r.criticalFree || r.hours <= r.criticalHours)
      return g.name + ' · 紧急剩余量和耗尽时间必须小于各自的严重值'
    if (r.criticalRepeat > r.repeat) return g.name + ' · 紧急提醒间隔不能长于严重间隔'
  }
  return ''
})
const preview = computed(() => {
  if (!draft.value || invalid.value) return ''
  let urgent = 0,
    severe = 0,
    added = 0,
    total = 0
  for (const v of props.rows) {
    if (!eligible(v) || !v.category || (v.usedPct < 0 && v.inodePct < 0)) continue
    const group = groups.find((g) => g.name === v.category)
    if (!group) continue
    total++
    const r = draft.value[group.key],
      used = Math.max(v.usedPct, v.inodePct)
    const low = (n: number) => v.usedPct >= r.floor && v.size > 0 && v.free >= 0 && v.free <= v.size && v.free <= n * 2 ** 30
    const trend = (n: number) => v.hours >= 0 && v.hours <= n
    const level =
      used >= r.urgent || low(r.criticalFree) || trend(r.criticalHours)
        ? 3
        : used >= r.severe || low(r.free) || trend(r.hours)
          ? 2
          : 0
    if (level === 3) urgent++
    if (level === 2) severe++
    if (level > v.level) added++
  }
  return total
    ? '当前可见快照预估 · 紧急 ' + urgent + ' 卷 · 严重 ' + severe + ' 卷 · 新增或升级 ' + added + ' 卷'
    : '暂无可用快照，无法预估'
})
async function save() {
  if (!draft.value || busy.value || invalid.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const ok = await ElMessageBox.confirm(
      preview.value + '。修改影响全部受监控集群，下轮采集生效。已启用的个人推送会按新规则通知。',
      '确认更新容量策略',
      { confirmButtonText: '保存', cancelButtonText: '取消' },
    ).then(
      () => true,
      () => false,
    )
    if (!ok) return
    const result = await request.post<Policy>(api, draft.value, silent)
    draft.value = result
    original.value = JSON.stringify(result)
    notice.value = '已保存，下轮采集生效'
  } catch {
    error.value = '保存失败，请核对阈值。如策略已被其他管理员修改，请关闭后重新打开。'
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <el-button v-if="admin" @click="open" :disabled="busy"
    ><SlidersHorizontal :size="15" class="mr-2" />告警策略</el-button
  >
  <el-drawer
    v-if="admin"
    v-model="visible"
    append-to-body
    title="PVC 告警策略"
    size="min(590px,100vw)"
    :close-on-click-modal="false"
  >
    <div class="space-y-3 text-sm text-slate-700">
      <p v-if="error" role="alert" class="text-rose-700">{{ error }}</p>
      <p v-if="!draft && busy">正在读取策略…</p>
      <template v-if="draft && rule">
        <div class="flex gap-1 rounded-lg bg-slate-100 p-1">
          <button
            v-for="g in groups"
            :key="g.key"
            class="flex-1 rounded-md py-2"
            :class="selected.key === g.key ? 'bg-white text-blue-700 font-semibold shadow-sm' : 'text-slate-600'"
            @click="selected = g"
          >
            {{ g.name }}
          </button>
        </div>
        <p class="text-xs text-slate-600">{{ selected.hint }}</p>
        <section v-for="s in sections" :key="s.name" class="border-t border-slate-100 pt-3">
          <h3 class="mb-2 font-semibold text-slate-900">{{ s.name }}</h3>
          <div class="grid grid-cols-2 gap-3 sm:grid-cols-3">
            <label
              v-for="[key, label, min, max, step] in s.items"
              :key="key"
              class="min-w-0 text-xs text-slate-600"
              >{{ label }}
              <el-input-number
                v-model="rule[key]"
                :aria-label="s.name + label"
                :min="min"
                :max="max"
                :step="step"
                :precision="step < 1 ? 2 : 0"
                :disabled="busy"
                controls-position="right"
                class="mt-1"
                style="width: 100%"
                @change="notice = ''"
              />
            </label>
          </div>
          <p v-if="s.items[0]?.[0] === 'floor'" class="mt-2 text-xs text-slate-500">
            空间使用率达到启用水位才检查剩余量。小卷可避免因总量小而反复告警。
          </p>
        </section>
        <p class="rounded-lg bg-slate-50 p-3 text-xs leading-5">
          预警仅展示。紧急水位或紧急剩余量在采集确认后进入队列。严重趋势取严重水位与趋势复核时间的较长值。每 5
          分钟采样，连续两次正常后通知恢复。保存不会开启企微推送。
        </p>
      </template>
    </div>
    <template #footer>
      <div v-if="draft" class="space-y-3 text-left text-xs">
        <p :class="invalid ? 'text-rose-700' : 'text-slate-600'">{{ invalid || preview }}</p>
        <div class="flex flex-wrap items-center gap-2">
          <el-button :disabled="busy" @click="restore">恢复本类默认值</el-button>
          <span role="status" class="ml-auto text-emerald-700">{{ notice }}</span>
          <el-button
            type="primary"
            :loading="busy"
            :disabled="!!invalid || JSON.stringify(draft) === original"
            @click="save"
            >保存策略</el-button
          >
        </div>
      </div>
    </template>
  </el-drawer>
</template>
