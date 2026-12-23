<template>
  <el-button v-if="admin" @click="visible = true">个人告警中转</el-button>
  <el-drawer v-if="admin" v-model="visible" title="个人告警中转" size="min(640px, 100vw)"
    append-to-body @open="start" @closed="stop">
    <div class="space-y-5 text-sm text-slate-700">
      <p v-if="error" class="rounded bg-rose-50 p-3 text-rose-800" role="alert">{{ error }}</p>
      <template v-if="snapshot">
        <section class="rounded-lg border border-slate-200 bg-slate-50 p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <strong class="text-slate-900">企业微信 · 个人单聊</strong>
            <span :class="ready ? 'text-emerald-800' : 'text-amber-800'">{{ status }}</span>
          </div>
          <p class="mt-2">最近心跳 {{ stamp(snapshot.config.lastPoll) }} · 待发送 {{ snapshot.pending }} 条</p>
          <p class="mt-1">{{ snapshot.config.enabled ? '正式推送已开启' : '正式推送已关闭' }} · {{ snapshot.config.tested ? '企微已确认测试' : '尚未通过测试' }}</p>
        </section>
        <section>
          <h3 class="font-semibold text-slate-900">连接中转机</h3>
          <p class="my-2 leading-6">生成令牌后，在 Windows 中转机启动代理，按提示填写平台地址、令牌和机器人凭据。向机器人单聊发送代理显示的配对码。</p>
          <div class="flex flex-wrap gap-2">
            <el-button :disabled="busy" @click="control('rotate')">{{ snapshot.paired ? '重置令牌' : '生成令牌' }}</el-button>
            <el-button :disabled="busy || !ready" @click="control('test')">发送 test</el-button>
            <el-button v-if="snapshot.paired" :disabled="busy" @click="control('revoke')">撤销代理</el-button>
          </div>
          <div v-if="token" class="mt-3 rounded border border-amber-300 p-3">
            <p>令牌仅显示一次，请通过安全渠道交给中转机。</p>
            <code class="my-2 block select-all break-all">{{ token }}</code>
            <el-button size="small" @click="token = ''">已保存，隐藏令牌</el-button>
          </div>
          <p class="mt-2 text-emerald-800" role="status">{{ note }}</p>
        </section>
        <section class="border-y border-slate-200 py-4">
          <div class="flex items-center justify-between">
            <h3 class="font-semibold text-slate-900">正式推送</h3>
            <el-switch v-model="form.enabled" aria-label="正式推送" :disabled="!form.enabled && (!ready || !snapshot.config.tested)" />
          </div>
          <p class="mt-2">确认本人已收到 test 再开启。选中来源将覆盖全部受监控集群，消息包含集群名、节点地址或卷名及水位。</p>
          <div class="mt-2 grid gap-1">
            <el-checkbox v-model="form.pvc">PVC 容量风险（在中间件监控 → 告警策略配置）</el-checkbox>
            <el-checkbox v-model="form.node">节点离线持续 1 分钟</el-checkbox>
            <el-checkbox v-model="form.resources">节点 CPU 或内存 ≥ 85% 持续 5 分钟</el-checkbox>
          </div>
          <p class="my-2 text-xs leading-5 text-slate-600">同集群同类风险合并。PVC 按分类策略提醒，节点离线每 30 分钟、CPU 或内存每 4 小时提醒。连续两次正常后通知恢复。停用来源将取消其待发事件。</p>
          <el-button type="primary" :loading="busy" @click="control('save')">保存策略</el-button>
        </section>
        <div class="flex items-center justify-between">
          <h3 class="font-semibold text-slate-900">最近投递记录</h3>
          <el-button size="small" @click="load()">刷新</el-button>
        </div>
        <p v-if="!snapshot.records.length">暂无投递记录</p>
        <details v-for="r in snapshot.records" :key="r.id" class="border-b border-slate-200 pb-2">
          <summary class="cursor-pointer break-all">{{ stamp(r.at) }} · {{ r.cluster }} · {{ r.kind }} · {{ r.result }}</summary>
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

interface Policy { enabled: boolean; pvc: boolean; node: boolean; resources: boolean }
interface Snapshot {
  config: Policy & { lastPoll: number; tested: boolean; status: string }
  online: boolean; paired: boolean; pending: number
  records: {id:number; at:number; cluster:string; kind:string; result:string; detail:string}[]
}
const adminStore = useUserStore()
const admin = computed(() => adminStore.userInfo?.roles?.some((r: { code: string }) => r.code === 'admin'))
const visible = ref(false)
const snapshot = ref<Snapshot>()
const form = reactive<Policy>({enabled:false,pvc:true,node:true,resources:false})
const token = ref('')
const note = ref('')
const error = ref('')
const busy = ref(false)
const ready = computed(() => snapshot.value?.online && snapshot.value.config.status === 'ready')
const labels: Record<string,string> = { ready:'已连接', binding:'等待单聊配对', offline:'企微连接中断', auth_failed:'机器人认证失败' }
const status = computed(() => !snapshot.value?.paired ? '未配置' : !snapshot.value.online ? '代理离线' : labels[snapshot.value.config.status])
const stamp = (t:number) => t ? new Date(t*1000).toLocaleString() : '暂无'
const api = '/api/v1/alert-relay'
const silent = { headers: { 'X-Silent-Error': '1' } }
let timer: number | undefined
let seq = 0
async function load(reset=false) {
  const id = ++seq
  try {
    const s = await request.get<Snapshot>(api,silent)
    if (id !== seq || !visible.value) return
    if (reset || !snapshot.value) {
      const {enabled,pvc,node,resources} = s.config
      Object.assign(form,{enabled,pvc,node,resources})
    }
    snapshot.value=s
    error.value=''
  } catch { if(id===seq) error.value='读取中转状态失败，请检查权限和服务状态' }
}
async function control(action:string) {
  if (busy.value) return
  const message = action==='test' ? '向绑定的个人会话发送一条 test？'
    : (action==='rotate'||action==='revoke') && snapshot.value?.paired ? '原令牌将失效，正式推送将关闭，待发事件将取消。是否继续？'
    : action==='save' && form.enabled ? '已确认本人收到 test，并允许通过该机器人推送所选来源的告警和恢复消息？' : ''
  if (message && !await ElMessageBox.confirm(message,'确认操作').then(()=>true,()=>false)) return
  busy.value=true
  note.value=''
  try {
    const result = await request.post<{token:string}>(api,{action,...form},silent)
    if(action==='rotate'||action==='revoke') token.value=result.token
    note.value=action==='test'?'测试已排队，请等待代理领取。':'设置已更新'
    await load(action!=='test')
  } catch (e) { error.value=e instanceof Error ? e.message : '操作失败' }
  finally { busy.value=false }
}
function start() { void load(true); timer=window.setInterval(()=>{ if(!busy.value && !document.hidden) void load() },15000) }
function stop() { window.clearInterval(timer); seq++; token.value=''; note.value=''; snapshot.value=undefined }
onUnmounted(stop)
</script>
