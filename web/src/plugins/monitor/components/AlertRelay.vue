<template>
  <el-button v-if="admin" @click="visible = true">企微告警中转</el-button>
  <el-drawer
    v-if="admin"
    v-model="visible"
    title="企微告警中转"
    size="min(640px, 100vw)"
    append-to-body
    @open="start"
    @closed="stop"
  >
    <div class="space-y-5 text-sm text-slate-700">
      <p v-if="error" class="rounded bg-rose-50 p-3 text-rose-800" role="alert">{{ error }}</p>
      <template v-if="snapshot">
        <section class="rounded-lg border border-slate-200 bg-slate-50 p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <strong class="text-slate-900">企业微信 · 长连接</strong>
            <span :class="ready ? 'text-emerald-800' : 'text-amber-800'">{{ status }}</span>
          </div>
          <p class="mt-2">最近心跳 {{ stamp(snapshot.config.lastPoll) }} · 待发送 {{ snapshot.pending }} 条</p>
          <p class="mt-1">
            {{ snapshot.config.enabled ? '正式推送已开启' : '正式推送已关闭' }} ·
            {{ snapshot.config.tested ? '个人测试通过' : '个人待测试' }}
          </p>
        </section>
        <details :open="!snapshot.paired || !!token">
          <summary class="cursor-pointer font-semibold text-slate-900">个人绑定与令牌</summary>
          <p class="my-2 leading-6">
            生成令牌后，在 Windows
            中转机启动代理，按提示填写平台地址、令牌和机器人凭据。向机器人单聊发送代理显示的配对码。
          </p>
          <div class="flex flex-wrap gap-2">
            <el-button :disabled="busy" @click="control('rotate')">{{
              snapshot.paired ? '重置令牌' : '生成令牌'
            }}</el-button>
            <el-button :disabled="busy || !ready" @click="control('test')">发送 test</el-button>
            <el-button v-if="snapshot.paired" :disabled="busy" @click="control('revoke')">撤销代理</el-button>
          </div>
          <div v-if="token" class="mt-3 rounded border border-amber-300 p-3">
            <p>令牌仅显示一次，请通过安全渠道交给中转机。</p>
            <code class="my-2 block select-all break-all">{{ token }}</code>
            <el-button size="small" @click="token = ''">已保存，隐藏令牌</el-button>
          </div>
        </details>
        <section class="space-y-3 rounded-lg border border-slate-200 p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="font-semibold text-slate-900">运维群</h3>
            <span class="text-xs text-slate-600">{{
              bound
                ? '已绑定 · ' +
                  snapshot.config.groupRef.slice(0, 8) +
                  (snapshot.config.groupTested ? ' · 测试通过' : ' · 待测试')
                : '未绑定'
            }}</span>
          </div>
          <p v-if="!snapshot.config.groupCapable" class="text-amber-800">
            群聊需要 v2.3.28 或更新的 Windows 中转程序连接平台。
          </p>
          <template v-if="!bound">
            <p>先完成个人测试。由已绑定的本人在目标群里 @机器人，发送下方指令。配对码 10 分钟有效。</p>
            <p v-if="pairCode && pairing" class="select-all rounded bg-slate-100 p-3 font-mono text-slate-900">
              绑定告警 {{ pairCode }}
            </p>
            <p v-if="pairing" class="text-xs">等待群消息 · {{ stamp(snapshot.config.groupExpires) }} 到期</p>
            <el-button
              :disabled="busy || !ready || !snapshot.config.tested || !snapshot.config.groupCapable"
              @click="control('pairGroup')"
              >{{ pairing ? '重新生成配对码' : '生成群配对码' }}</el-button
            >
          </template>
          <el-button
            v-else
            :disabled="busy || !ready || !snapshot.config.groupCapable"
            @click="control('testGroup')"
            >群聊发送 test</el-button
          >
          <el-button v-if="bound || pairing" :disabled="busy" @click="control('unbindGroup')">{{
            bound ? '解绑群聊' : '取消配对'
          }}</el-button>
        </section>
        <p v-if="note" role="status" class="text-emerald-800">{{ note }}</p>

        <section class="border-y border-slate-200 py-4">
          <div class="flex items-center justify-between">
            <h3 class="font-semibold text-slate-900">正式推送</h3>
            <el-switch
              v-model="form.enabled"
              aria-label="正式推送"
              :disabled="!form.enabled && (!ready || !snapshot.config.tested)"
            />
          </div>
          <p class="mt-2">
            以下来源适用于所有接收端。选中来源将覆盖全部受监控集群，消息包含集群名、节点地址或卷名及水位。
          </p>
          <div class="mt-2 grid gap-1">
            <el-checkbox v-model="form.pvc">PVC 容量风险（在中间件监控 → 告警策略配置）</el-checkbox>
            <el-checkbox v-model="form.node">节点未就绪 1 分钟，资源采集中断 15 分钟，API 与指标同时失联 5 分钟</el-checkbox>
            <el-checkbox v-model="form.resources">节点 CPU 或内存 ≥ 85% 持续 5 分钟</el-checkbox>
          </div>
          <div class="my-3 space-y-3">
            <el-radio-group v-model="form.mode" aria-label="推送目标">
              <el-radio-button value="personal">仅个人</el-radio-button>
              <el-radio-button value="both" :disabled="!canGroup">个人和群聊</el-radio-button>
              <el-radio-button value="group" :disabled="!canGroup">仅群聊</el-radio-button>
            </el-radio-group>
            <div v-if="form.mode !== 'personal'" class="space-y-2 rounded-lg bg-slate-50 p-3">
              <strong>群聊接收范围</strong>
              <div v-if="form.pvc" class="flex flex-wrap items-center gap-2">
                <span>PVC</span>
                <el-select v-model="form.groupPVC" aria-label="群聊容量等级" style="width: 170px">
                  <el-option label="严重及紧急" :value="2" />
                  <el-option label="仅紧急" :value="3" />
                  <el-option label="不接收" :value="0" />
                </el-select>
              </div>
              <el-checkbox v-if="form.node" v-model="form.groupNode">NodeNotReady</el-checkbox>
              <el-checkbox v-if="form.resources" v-model="form.groupResources">节点 CPU / 内存</el-checkbox>
              <p class="text-xs leading-5">
                群聊仅接收所选告警及对应恢复。紧急每 30 秒最多一批，其余每分钟最多一批。
              </p>
              <p v-if="form.mode === 'group'" class="text-amber-800">
                仅群聊模式将停止个人正式推送，群里未选中的告警不会发送。
              </p>
            </div>
          </div>
          <p class="my-2 text-xs leading-5 text-slate-600">
            每个接收端独立合并同集群同类风险。PVC 按分类策略提醒，单节点缺指标或自动补采成功仅在面板提示。采集中断仅首报和恢复，节点未就绪每 30 分钟、CPU 或内存每 4
            小时提醒。连续两次正常后通知恢复。停用来源将取消其待发事件。
          </p>
          <el-button type="primary" :loading="busy" @click="control('save')">保存策略</el-button>
        </section>
        <div class="flex items-center justify-between">
          <h3 class="font-semibold text-slate-900">最近投递记录</h3>
          <el-button size="small" @click="load()">刷新</el-button>
        </div>
        <p v-if="!snapshot.records.length">暂无投递记录</p>
        <details v-for="r in snapshot.records" :key="r.id" class="border-b border-slate-200 pb-2">
          <summary class="cursor-pointer break-all">
            {{ r.toGroup ? '群聊' : '个人' }} · {{ stamp(r.at) }} · {{ r.cluster }} · {{ r.kind }} · {{ r.result }}
          </summary>
          <div class="mt-2 whitespace-pre-wrap break-all text-slate-600">{{ r.detail }}</div>
        </details>
      </template>
    </div>
  </el-drawer>
</template>
<script setup lang="ts">
import { computed, onUnmounted, reactive, ref } from 'vue'
import { ElMessageBox } from 'element-plus'
import request from '@/utils/request'
import { useUserStore } from '@/stores/user'

interface Policy {
  mode: string
  groupPVC: number
  groupNode: boolean
  groupResources: boolean
  groupRef: string
  enabled: boolean
  pvc: boolean
  node: boolean
  resources: boolean
}
interface Snapshot {
  config: Policy & {
    groupExpires: number
    groupTested: boolean
    groupCapable: boolean
    lastPoll: number
    tested: boolean
    status: string
  }
  online: boolean
  paired: boolean
  pending: number
  records: {
    toGroup: boolean
    id: number
    at: number
    cluster: string
    kind: string
    result: string
    detail: string
  }[]
}
const adminStore = useUserStore()
const admin = computed(() => adminStore.userInfo?.roles?.some((r: { code: string }) => r.code === 'admin'))
const visible = ref(false)
const snapshot = ref<Snapshot>()
const form = reactive<Policy>({
  mode: 'personal',
  groupPVC: 2,
  groupNode: true,
  groupResources: false,
  groupRef: '',
  enabled: false,
  pvc: true,
  node: true,
  resources: false,
})
const pairCode = ref('')
const bound = computed(() => !!snapshot.value?.config.groupRef)
const pairing = computed(() => !!snapshot.value && snapshot.value.config.groupExpires > Date.now() / 1000)
const canGroup = computed(
  () => bound.value && snapshot.value?.config.groupTested && snapshot.value.config.groupCapable,
)
const token = ref('')
const note = ref('')
const error = ref('')
const busy = ref(false)
const ready = computed(() => snapshot.value?.online && snapshot.value.config.status === 'ready')
const labels: Record<string, string> = {
  ready: '已连接',
  binding: '等待单聊配对',
  offline: '企微连接中断',
  auth_failed: '机器人认证失败',
}
const status = computed(() =>
  !snapshot.value?.paired ? '未配置' : !snapshot.value.online ? '代理离线' : labels[snapshot.value.config.status],
)
const stamp = (t: number) => (t ? new Date(t * 1000).toLocaleString() : '暂无')
const api = '/api/v1/alert-relay'
const silent = { headers: { 'X-Silent-Error': '1' } }
let timer: number | undefined
let seq = 0
async function load(reset = false) {
  const id = ++seq
  try {
    const s = await request.get<Snapshot>(api, silent)
    if (id !== seq || !visible.value) return
    if (s.config.groupRef || !s.config.groupExpires) pairCode.value = ''
    if (reset || !snapshot.value || form.groupRef !== s.config.groupRef) {
      const { mode, groupRef, groupPVC, groupNode, groupResources } = s.config
      Object.assign(form, { mode: mode || 'personal', groupRef, groupPVC, groupNode, groupResources })
      const { enabled, pvc, node, resources } = s.config
      Object.assign(form, { enabled, pvc, node, resources })
    }
    snapshot.value = s
    error.value = ''
  } catch {
    if (id === seq) error.value = '读取中转状态失败，请检查权限和服务状态'
  }
}
async function control(action: string) {
  if (busy.value) return
  const message =
    action === 'testGroup'
      ? '向绑定群聊发送一条 test？'
      : action === 'unbindGroup'
        ? '解除群配对并恢复仅个人模式？群聊待发消息将取消。'
        : action === 'save' && form.enabled && form.mode !== 'personal'
          ? '请确认目标群收到 test，且群成员有权查看所选集群、节点与存储信息。启用所选推送范围？'
          : action === 'test'
            ? '向绑定的个人会话发送一条 test？'
            : (action === 'rotate' || action === 'revoke') && snapshot.value?.paired
              ? '原令牌将失效，正式推送将关闭，待发事件将取消。是否继续？'
              : action === 'save' && form.enabled
                ? '已确认本人收到 test，并允许通过该机器人推送所选来源的告警和恢复消息？'
                : ''
  if (
    message &&
    !(await ElMessageBox.confirm(message, '确认操作').then(
      () => true,
      () => false,
    ))
  )
    return
  busy.value = true
  note.value = ''
  try {
    const result = await request.post<{ token: string; pairCode: string }>(api, { action, ...form }, silent)
    if (action === 'rotate' || action === 'revoke') token.value = result.token
    pairCode.value = result.pairCode || ''
    note.value = action.startsWith('test') ? '测试已排队，请等待代理领取。' : '设置已更新'
    await load(!action.startsWith('test'))
  } catch (e) {
    error.value = e instanceof Error ? e.message : '操作失败'
  } finally {
    busy.value = false
  }
}
function start() {
  void load(true)
  timer = window.setInterval(() => {
    if (!busy.value && !document.hidden) void load()
  }, 15000)
}
function stop() {
  window.clearInterval(timer)
  seq++
  pairCode.value = ''
  token.value = ''
  note.value = ''
  snapshot.value = undefined
}
onUnmounted(stop)
</script>
