<script setup lang="ts">
import { h, computed, onUnmounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  HardDrive,
  Plus,
  Trash2,
  FileDown,
  FileUp,
  ShieldCheck,
  ArrowRight,
  History,
  Server,
} from 'lucide-vue-next'
import request from '@/utils/request'

type Host = { id: number; ip: string; eip?: string; name: string; port?: number; sshUser?: string }
type Slot = { Disk: string; VG: string; LV: string; Path: string }
type Layout = { Role: string; Slots: Slot[] }
type Device = { Name: string; Size: string; Serial: string; Type: string }
type Result = {
  Address: string
  Hostname: string
  Stage: string
  Role: string
  Error: string
  Backup: string
  Check: string
  Blocks: string[] | null
  Warnings: string[] | null
  Steps: string[] | null
  Devices: Device[] | null
  Changes: (Slot & { Action: string; Detail: string })[] | null
}
type Form = {
  HostID: number
  IP: string
  EIP: string
  Port: number
  Role: string
  User: string
  Password: string
  Jump: string
  JumpUser: string
  JumpPassword: string
  JumpPort: number
  Line: number
  Disks: string[]
  Ticket: string
}
type Row = {
  input: Form
  auto: boolean
  pins: { Node: string; Via: string }
  result?: Result
  token: string
  devices: Device[]
  error: string
}
type Verification = {
  result?: Result
  planToken?: string
  challenge?: { Fingerprint: string; Address: string; Jump: boolean }
}
type Job = { ID: string; Results: Result[]; Running: boolean; Stop: boolean; Reboot: boolean }
const props = defineProps<{ hosts: Host[] }>()
const show = defineModel<boolean>({ required: true })
const api = '/api/v1/hosts/disk-deploy'
const rows = ref<Row[]>([]),
  layouts = ref<Layout[]>([]),
  active = ref(0)
const current = computed(() => rows.value[active.value])
const input = computed(() => current.value?.input)
const job = ref<Job | null>(null),
  last = ref<Job | null>(null)
const migrate = ref(false),
  reboot = ref(false),
  busy = ref(false),
  progress = ref('')
const panel = ref<'edit' | 'review' | 'job'>('edit')
const file = ref<HTMLInputElement>()
let timer: number | undefined
const opts = { headers: { 'X-Silent-Error': '1' } }
const layout = (role: string) => layouts.value.find((l) => l.Role === role)?.Slots || []
const size = (d: Device) => (Number(d.Size) / 2 ** 30).toFixed(1) + ' GiB'
const address = (v: Form) => (v.HostID && v.Jump ? v.IP : v.EIP || v.IP)
const method = (v: Form) => (v.EIP && !(v.HostID && v.Jump) ? 'EIP 直连' : v.Jump ? '部署机跳转' : '内网直连')
const statusWarning = ref('')
const results = computed(() => job.value?.Results || [])
const viewed = computed(() => (panel.value === 'job' ? results.value[active.value] : current.value?.result))
const checked = computed(() => rows.value.filter((r) => r.token).length)
const pending = computed(() => rows.value.filter((r) => r.token && r.result?.Check === '待配置').length)
const blocked = computed(() => rows.value.filter((r) => !r.token && (r.error || r.result)).length)
const stageLabel = (row: Row) => {
  if (row.error) return '未通过'
  if (row.token && row.result?.Check === '通过') return '符合布局 · 跳过'
  return row.result?.Stage || '未检查'
}
const allowed = computed(() => checked.value === rows.value.length && pending.value > 0 && rows.value.length <= 50)
const phrase = computed(
  () => '确认分盘 ' + pending.value + ' 台' + (migrate.value ? ' 迁移' : '') + (reboot.value ? ' 重启' : ''),
)
function make(v: Partial<Form> = {}): Row {
  const f: Form = {
    HostID: 0,
    IP: '',
    EIP: '',
    Port: 22,
    User: 'root',
    Password: '',
    Role: '工作节点',
    Jump: '',
    JumpUser: '',
    JumpPassword: '',
    JumpPort: 22,
    Line: 0,
    Ticket: '',
    Disks: [],
    ...v,
  }
  if (!f.Disks?.length) f.Disks = layout(f.Role).map((s) => s.Disk)
  return { input: f, auto: !v.Disks?.length, pins: { Node: '', Via: '' }, token: '', devices: [], error: '' }
}
function reset(r: Row, connection = false) {
  r.result = undefined
  r.error = ''
  r.token = ''
  if (connection) {
    r.devices = []
    r.pins = { Node: '', Via: '' }
  }
}
function selectDisk(row: Row) {
  row.auto = false
  reset(row)
}
function setRole(r: Row, role: string) {
  r.auto = true
  r.input.Role = role
  r.input.Disks = layout(role).map((s) => s.Disk)
  reset(r)
}
function add() {
  if (rows.value.length >= 50) return
  rows.value.push(make())
  active.value = rows.value.length - 1
}
function remove() {
  rows.value.splice(active.value, 1)
  active.value = Math.max(0, active.value - 1)
}
function chooseJob(j: Job) {
  job.value = j
  panel.value = 'job'
  active.value = Math.max(
    0,
    j.Results.findIndex(
      (x) => x.Stage !== '排队中' && !['完成', '重启复检通过', '已跳过', '未执行'].includes(x.Stage),
    ),
  )
}
async function poll() {
  window.clearTimeout(timer)
  try {
    const j = await request.get<Job | null>(api + '/job', opts)
    last.value = j
    if (!show.value) return
    statusWarning.value = ''
    if (panel.value === 'job' && job.value?.Running && !j) {
      statusWarning.value = '任务记录已丢失，执行结果未知。请核实主机现场，切勿直接重试。'
      return
    }
    if (j && panel.value === 'job' && j.ID === job.value?.ID) {
      const focus = j.Results.findIndex((r) => r.Error || r.Check === '执行中' || r.Check.startsWith('重启前通过'))
      if (
        focus >= 0 &&
        (!job.value?.Results.length ||
          results.value[active.value]?.Stage !== j.Results[active.value]?.Stage ||
          !j.Running)
      )
        active.value = focus
      job.value = j
    } else if (j?.Running) chooseJob(j)
    if (j?.Running) timer = window.setTimeout(poll, 2200)
  } catch {
    if (show.value && job.value?.Running) {
      statusWarning.value = '正在重连，以下为上次状态，请勿重复执行。'
      timer = window.setTimeout(poll, 5000)
    }
  }
}
watch(show, async (v) => {
  window.clearTimeout(timer)
  if (!v) {
    rows.value = []
    job.value = null
    last.value = null
    return
  }
  busy.value = true
  panel.value = 'edit'
  statusWarning.value = ''
  active.value = 0
  reboot.value = false
  migrate.value = false
  try {
    layouts.value = await request.get<Layout[]>(api + '/layouts')
    if (!show.value) return
    if (props.hosts.length > 50) ElMessage.warning('每批最多 50 台，请减少所选节点')
    rows.value = props.hosts.map((h) =>
      make({ HostID: h.id, IP: h.ip, EIP: h.eip || '', Port: h.port || 22, User: h.sshUser || 'root' }),
    )
    if (!rows.value.length) add()
    await poll()
  } finally {
    busy.value = false
  }
})
onUnmounted(() => window.clearTimeout(timer))
function errorMessage(e: unknown) {
  const err = e as { message?: string; response?: { data?: { message?: string } } }
  return err?.response?.data?.message || err?.message || '请求失败，请检查连接'
}
async function upload() {
  const el = file.value,
    f = el?.files?.[0]
  if (!el || !f) return
  el.value = ''
  const body = new FormData()
  body.append('file', f)
  busy.value = true
  try {
    const data = await request.post<Form[]>(api + '/import', body)
    rows.value = data.map((v) => make(v))
    active.value = 0
    await check(true)
  } finally {
    busy.value = false
  }
}
async function download(template = false) {
  const data = template
    ? await request.get<Blob>(api + '/template', { responseType: 'blob' })
    : await request.post<Blob>(
        api + '/export',
        panel.value === 'job'
          ? results.value
          : rows.value.map(
              (r) =>
                r.result || {
                  IP: r.input.IP,
                  Address: address(r.input),
                  Line: r.input.Line,
                  Role: r.input.Role,
                  Stage: '未通过',
                  Error: r.error,
                },
            ),
        { responseType: 'blob' },
      )
  const url = URL.createObjectURL(data)
  const a = document.createElement('a')
  a.href = url
  a.download = template ? '集群节点分盘模板.xlsx' : '分盘检查结果.xlsx'
  a.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}
// 仅按标准连续盘序匹配，明确指定的盘符始终优先。新映射仍需重新走完整后端预检。
function standardDisks(row: Row): string[] | undefined {
  if (!row.auto || row.token || row.result?.Error) return
  const n = layout(row.input.Role).length
  if (!n || row.devices.length !== n + 1) return
  for (const prefix of ['vd', 'sd', 'xvd']) {
    const names = Array.from({ length: n + 1 }, (_, i) => prefix + String.fromCharCode(97 + i))
    if (
      !names.every((name, i) =>
        row.devices.some(
          (d) => d.Name === name && (i === 0 ? d.Type === '系统盘' : d.Type !== '系统盘' && d.Type !== '只读'),
        ),
      )
    )
      continue
    return names.slice(1)
  }
}
async function check(all: boolean) {
  busy.value = true
  const batch = all ? rows.value : current.value ? [current.value] : []
  try {
    for (const r of batch) reset(r)
    let queue = batch
    // 跳板和目标分别核验。只复用本次已核对的地址和指纹，改变地址时仍会清空。
    for (let round = 0; queue.length && round < 3; round++) {
      const challenges: { row: Row; key: 'Node' | 'Via'; address: string; fp: string }[] = []
      for (const [index, r] of queue.entries()) {
        active.value = rows.value.indexOf(r)
        progress.value = '只读预检 ' + (index + 1) + ' / ' + queue.length
        try {
          const inspect = () =>
            request.post<Verification>(
              api + '/inspect',
              { Input: r.input, Pins: r.pins, Migrate: migrate.value },
              opts,
            )
          let res = await inspect()
          if (!res.challenge && !res.planToken) {
            r.result = res.result
            r.devices = res.result?.Devices || []
            const disks = standardDisks(r)
            if (disks?.some((d, i) => d !== r.input.Disks[i])) {
              r.input.Disks = disks
              reset(r)
              res = await inspect()
            }
          }
          const c = res.challenge
          if (c) {
            challenges.push({ row: r, key: c.Jump ? 'Via' : 'Node', address: c.Address, fp: c.Fingerprint })
          } else {
            r.result = res.result
            r.devices = r.result?.Devices || []
            if (
              r.auto &&
              res.planToken &&
              r.result?.Check === '待配置' &&
              !standardDisks(r)?.every((d, i) => d === r.input.Disks[i])
            ) {
              r.error = '磁盘数量或盘序与角色不符。请核对用途，切换为手动选盘后重新预检。'
            } else r.token = res.planToken || ''
          }
        } catch (e) {
          r.error = errorMessage(e)
        }
      }
      if (!challenges.length) break
      const pins = new Map<string, string>()
      for (const c of challenges) {
        const prior = pins.get(c.address)
        if (prior && prior !== c.fp) {
          for (const entry of challenges)
            entry.row.error = '同一地址返回不同 SSH 指纹，已停止认证，请核实 ' + c.address
          return
        }
        pins.set(c.address, c.fp)
      }
      try {
        await ElMessageBox.confirm(
          h('div', [
            h('p', '请通过可信渠道逐项核对。确认后仅向匹配这些指纹的主机发送认证信息。'),
            h(
              'div',
              { style: 'max-height:45vh;overflow:auto;overflow-wrap:anywhere' },
              Array.from(pins, ([address, fp]) =>
                h('div', { style: 'margin-top:10px' }, [
                  h('strong', address),
                  h('div', { style: 'font-family:monospace;font-size:12px' }, fp),
                ]),
              ),
            ),
          ]),
          '核对 SSH 主机指纹 · ' + pins.size + ' 个地址',
          { confirmButtonText: '一致，继续预检', cancelButtonText: '取消', closeOnClickModal: false },
        )
      } catch {
        for (const c of challenges) c.row.error = '已取消指纹确认'
        break
      }
      for (const c of challenges) c.row.pins[c.key] = c.fp
      queue = challenges.map((c) => c.row)
    }
    if (all && batch.length && batch.every((r) => r.token)) {
      reviewPlans()
    } else if (all)
      active.value = Math.max(
        0,
        rows.value.findIndex((r) => !r.token),
      )
  } finally {
    busy.value = false
    progress.value = ''
  }
}
async function execute() {
  if (!allowed.value || busy.value) return
  busy.value = true
  try {
    const id = await request.post<string>(api + '/execute', {
      Tokens: rows.value.map((r) => r.token),
      Confirm: phrase.value,
      Migrate: migrate.value,
      Reboot: reboot.value,
    })
    job.value = { ID: id, Running: true, Stop: false, Reboot: reboot.value, Results: [] }
    panel.value = 'job'
    rows.value = []
    active.value = 0
    await poll()
  } catch {
    await poll()
  } finally {
    busy.value = false
  }
}
async function stop() {
  if (!job.value) return
  await request.post(api + '/stop', { ID: job.value.ID })
  await poll()
}
function reviewPlans() {
  reboot.value = false
  panel.value = 'review'
  active.value = Math.max(
    0,
    rows.value.findIndex((r) => r.result?.Check === '待配置'),
  )
}
function back() {
  reboot.value = false
  if (!rows.value.length) add()
  active.value = 0
  panel.value = 'edit'
}
function changeAll(role: string) {
  rows.value.forEach((r) => setRole(r, role))
  ElMessage.success('已按角色恢复默认盘符，请核对后重新检查')
}
</script>
<template>
  <el-dialog
    v-model="show"
    width="min(1100px,96vw)"
    top="5vh"
    append-to-body
    destroy-on-close
    :show-close="!busy"
    :close-on-click-modal="false"
    :close-on-press-escape="!busy"
  >
    <template #header>
      <div class="flex flex-wrap items-center gap-3 px-2 pt-1">
        <div class="grid size-10 place-items-center rounded-xl bg-slate-100"><HardDrive class="size-5" /></div>
        <div>
          <h2 class="text-lg font-semibold text-slate-900">集群节点分盘</h2>
          <p class="text-xs text-slate-500">整盘 LVM · XFS · UUID 持久挂载</p>
        </div>
        <div class="ml-auto mr-10 flex items-center gap-3 text-sm">
          <span
            v-for="(label, i) in ['节点与预检', '变更确认', '执行记录']"
            :key="label"
            class="flex items-center gap-2"
            :class="panel === ['edit', 'review', 'job'][i] ? 'font-semibold text-blue-700' : 'text-slate-400'"
          >
            <span class="rounded-full bg-slate-100 px-2 py-0.5 text-xs">{{ i + 1 }}</span
            >{{ label }}
          </span>
        </div>
      </div>
    </template>
    <div class="mx-2 overflow-hidden rounded-xl border border-slate-200 bg-white text-sm text-slate-800">
      <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 bg-slate-50 px-4 py-3">
        <template v-if="panel === 'edit'">
          <el-button @click="add" :disabled="busy || rows.length >= 50"><Plus :size="15" />添加节点</el-button>
          <input type="file" accept=".xlsx" class="hidden" ref="file" @change="upload" />
          <el-button @click="file?.click()" :disabled="busy"
            ><FileUp :size="15" />Excel 导入并预检（替换列表）</el-button
          >
          <el-button text @click="download(true)"><FileDown :size="15" />模板</el-button>
          <el-dropdown v-if="rows.length > 1" :disabled="busy" @command="changeAll">
            <el-button>统一角色</el-button>
            <template #dropdown
              ><el-dropdown-menu
                ><el-dropdown-item v-for="l in layouts" :key="l.Role" :command="l.Role">{{
                  l.Role
                }}</el-dropdown-item></el-dropdown-menu
              ></template
            >
          </el-dropdown>
          <el-button v-if="last" text class="ml-auto" :disabled="busy" @click="chooseJob(last)"
            ><History :size="15" />最近任务</el-button
          >
        </template>
        <span v-else-if="panel === 'review'" class="font-medium">整批确认一次 · 逐台执行，异常时停止</span>
        <span v-else class="font-medium">{{
          statusWarning ||
          (job?.Running ? (job.Stop ? '当前节点完成后停止' : '任务执行中，关闭窗口不终止任务') : '任务已结束')
        }}</span>
        <span class="ml-auto text-xs text-slate-600" v-if="panel !== 'job'">{{
          progress ||
          `待分盘 ${pending} · 已符合 ${checked - pending} · 未通过 ${blocked} · 未检 ${rows.length - checked - blocked}`
        }}</span>
        <el-button
          v-if="panel === 'job' || rows.some((r) => r.result || r.error)"
          :disabled="busy"
          @click="download()"
          ><FileDown :size="15" />导出结果</el-button
        >
      </div>
      <div class="grid max-h-[58vh] min-h-80 grid-cols-1 overflow-auto md:grid-cols-[230px_1fr]">
        <aside class="max-h-44 overflow-auto border-r border-slate-200 p-2 md:max-h-[58vh]">
          <button
            v-for="(item, i) in panel === 'job' ? results : rows"
            :key="i"
            type="button"
            @click="active = i"
            :disabled="busy"
            class="mb-1 flex w-full items-center gap-2 rounded-lg px-3 py-3 text-left hover:bg-slate-100 focus-visible:ring-2"
            :class="active === i ? 'bg-blue-50 text-blue-800' : 'text-slate-700'"
          >
            <Server :size="16" class="shrink-0" />
            <span class="min-w-0">
              <template v-if="'input' in item"
                ><strong class="block truncate">{{ address(item.input) || '新节点 ' + (i + 1) }}</strong>
                <span
                  class="text-xs"
                  :class="
                    item.error || item.result?.Blocks?.length || item.result?.Error
                      ? 'text-rose-700'
                      : item.token
                        ? 'text-emerald-700'
                        : 'text-slate-500'
                  "
                  >{{ item.input.Role }} · {{ stageLabel(item) }}</span
                ></template
              >
              <template v-else
                ><strong class="block truncate">{{ item.Address }}</strong
                ><span class="text-xs" :class="item.Error ? 'text-rose-700' : 'text-slate-600'">{{
                  item.Stage
                }}</span></template
              >
            </span>
          </button>
          <p v-if="!rows.length && panel !== 'job'" class="p-4 text-slate-500">添加节点或导入 Excel</p>
        </aside>
        <main :key="panel + active" class="min-w-0 p-5 md:overflow-auto">
          <div v-if="viewed?.Blocks?.length" class="mb-3 rounded bg-rose-50 p-3 text-rose-800" role="alert">
            <strong>{{ viewed.Address }} · 已拦截</strong>
            <p v-for="(reason, i) in viewed.Blocks" :key="i" class="mt-1 break-all">{{ reason }}</p>
          </div>
          <template v-if="panel === 'edit' && current && input">
            <div class="mb-4 flex flex-wrap items-center gap-3">
              <el-radio-group
                :model-value="input.Role"
                :disabled="busy"
                @change="(v: string | number | boolean | undefined) => current && setRole(current, String(v))"
              >
                <el-radio-button v-for="l in layouts" :key="l.Role" :value="l.Role">{{ l.Role }}</el-radio-button>
              </el-radio-group>
              <span class="text-xs text-slate-500"
                >{{ method(input) }} ·
                {{
                  input.HostID ? '资产凭据' : input.Ticket ? 'Excel 第 ' + input.Line + ' 行' : '临时登录'
                }}</span
              >
              <el-button class="ml-auto" text :disabled="busy" @click="remove"
                ><Trash2 :size="15" />移除</el-button
              >
            </div>
            <div
              @input="reset(current, true)"
              @change="reset(current, true)"
              class="grid grid-cols-2 gap-3 sm:grid-cols-3"
            >
              <label
                >节点 IP<el-input
                  v-model.trim="input.IP"
                  :disabled="busy || !!input.HostID || !!input.Ticket"
                  placeholder="内网 IP"
              /></label>
              <label
                >节点 EIP<el-input
                  v-model.trim="input.EIP"
                  :disabled="busy || !!input.HostID || !!input.Ticket"
                  placeholder="可选，优先直连"
              /></label>
              <label
                >SSH 端口<el-input-number
                  v-model="input.Port"
                  :disabled="busy || !!input.HostID || !!input.Ticket"
                  :min="1"
                  :max="65535"
                  :controls="false"
                  style="width: 100%"
              /></label>
              <template v-if="!input.HostID && !input.Ticket">
                <label>账号<el-input v-model.trim="input.User" :disabled="busy" autocomplete="off" /></label>
                <label class="sm:col-span-2"
                  >密码<el-input
                    v-model="input.Password"
                    :disabled="busy"
                    type="password"
                    show-password
                    autocomplete="new-password"
                    placeholder="仅本次分盘使用，需 root 权限"
                /></label>
              </template>
              <template v-if="!input.EIP || input.HostID">
                <label
                  >部署机 EIP<el-input
                    v-model.trim="input.Jump"
                    :disabled="busy || !!input.Ticket"
                    placeholder="留空直连"
                /></label>
                <template v-if="input.Jump">
                  <label
                    >部署机端口<el-input-number
                      v-model="input.JumpPort"
                      :disabled="busy || !!input.Ticket"
                      :min="1"
                      :max="65535"
                      :controls="false"
                      style="width: 100%"
                  /></label>
                  <label
                    >部署机账号<el-input
                      v-model.trim="input.JumpUser"
                      :disabled="busy || !!input.Ticket"
                      :placeholder="input.HostID ? '必填' : '默认沿用节点账号'"
                  /></label>
                  <label v-if="!input.Ticket"
                    >部署机密码<el-input
                      v-model="input.JumpPassword"
                      :disabled="busy"
                      type="password"
                      autocomplete="new-password"
                      :placeholder="input.HostID ? '必填' : '默认沿用节点密码'"
                  /></label>
                </template>
              </template>
            </div>
            <div class="my-4 flex items-center justify-between">
              <strong>磁盘用途</strong>
              <el-checkbox v-model="current.auto" :disabled="busy" @change="reset(current)"
                >自动识别标准盘序</el-checkbox
              >
              <el-button :disabled="busy" @click="check(false)"
                ><ShieldCheck :size="16" />只读查盘与预检</el-button
              >
            </div>
            <div class="rounded-lg border border-slate-200">
              <div
                v-for="(slot, i) in layout(input.Role)"
                :key="slot.VG"
                class="flex flex-wrap items-center gap-3 border-b border-slate-100 p-3 last:border-0"
              >
                <el-select
                  v-model="input.Disks[i]"
                  filterable
                  allow-create
                  default-first-option
                  style="width: 190px"
                  :disabled="busy"
                  @change="current && selectDisk(current)"
                >
                  <el-option
                    v-for="d in current.devices"
                    :key="d.Name"
                    :value="d.Name"
                    :label="d.Name + ' · ' + size(d)"
                    :disabled="['系统盘', '只读'].includes(d.Type)"
                    >{{ d.Name }} · {{ size(d) }} · {{ d.Type }}</el-option
                  >
                </el-select>
                <ArrowRight :size="14" class="text-slate-400" /><span class="font-medium">{{ slot.VG }}</span>
                <code class="ml-auto text-xs text-slate-600">{{ slot.Path || '仅创建卷组' }}</code>
              </div>
            </div>
            <div v-if="current.devices.length" class="mt-2 flex flex-wrap gap-2">
              <span v-for="d in current.devices" :key="d.Name" class="rounded bg-slate-100 px-2 py-1 text-xs"
                >{{ d.Name }} · {{ size(d) }} · {{ d.Type }} {{ d.Serial }}</span
              >
            </div>
            <p class="mt-3 text-xs text-slate-500">
              盘符留空按角色识别标准盘序。可指定整盘名，如 sdb 或
              nvme1n1。请确认盘上没有未识别的裸数据。只读检查不会初始化磁盘。模板临时凭据和预检计划有效期 15 分钟。
            </p>
            <p v-if="current.error" class="mt-3 rounded bg-rose-50 p-3 text-rose-800">{{ current.error }}</p>
          </template>
          <template v-if="panel === 'review'">
            <div v-if="allowed" class="mt-4 space-y-2">
              <strong>待分盘 {{ pending }} 台 · 自动跳过 {{ checked - pending }} 台</strong>
              <div class="max-h-44 overflow-auto rounded border border-slate-200">
                <button
                  v-for="(r, i) in rows"
                  :key="i"
                  type="button"
                  :disabled="busy"
                  @click="active = i"
                  class="block w-full border-b border-slate-100 p-2 text-left text-xs hover:bg-slate-50"
                >
                  {{ r.result?.Address }} · {{ r.input.Role }} ·
                  {{
                    r.result?.Check === '通过'
                      ? '跳过，不写盘、不重启'
                      : r.result?.Changes?.map((c) => c.Disk + ' ' + c.Action).join(' / ')
                  }}
                  <span v-for="w in r.result?.Warnings" :key="w" class="block text-amber-800">{{ w }}</span>
                </button>
              </div>
              <div class="rounded bg-amber-50 p-3 text-amber-950">
                确认前请核对整盘、备份及业务排空。新建卷将写入 LVM 并格式化为 XFS，无法自动撤销。
                <p v-if="migrate">已允许停服迁移，失败时可能需要手动恢复服务。</p>
              </div>
              <el-checkbox v-model="reboot" :disabled="busy">
                自动重启并核对挂载、读写状态和测试文件 SHA-256，仅处理待分盘的 {{ pending }} 台
              </el-checkbox>
            </div>
            <p v-else class="mt-4 text-emerald-700">全部符合布局，已跳过，无需写盘或重启。</p>
          </template>
          <div v-if="viewed" class="mt-3 space-y-2">
            <div class="flex flex-wrap items-center gap-2">
              <b>{{ viewed.Hostname || viewed.Address }}</b
              ><span class="text-slate-500">{{ viewed.Address }} · {{ viewed.Role }}</span>
              <span class="ml-auto text-sm font-medium"
                >{{ viewed.Stage
                }}<template v-if="panel === 'job' && viewed.Check && viewed.Check !== '执行中'">
                  · {{ viewed.Check }}</template
                ></span
              >
            </div>
            <div v-if="panel !== 'edit'" class="divide-y divide-slate-100 rounded-lg border border-slate-200">
              <div v-for="v in viewed.Changes" :key="v.VG" class="p-3">
                <div class="flex flex-wrap items-center gap-3">
                  <b>/dev/{{ v.Disk }}</b>
                  <span v-for="d in viewed.Devices?.filter((x) => x.Name === v.Disk)" :key="d.Name"
                    >{{ size(d) }} {{ d.Serial }}</span
                  >
                  <span>{{ v.VG }}{{ v.LV ? ' / ' + v.LV : '' }}</span>
                  <strong class="ml-auto text-blue-700">{{ v.Action }}</strong>
                </div>
                <div class="mt-1 text-xs text-slate-500">{{ v.Path }} {{ v.Detail }}</div>
              </div>
            </div>
            <p v-for="(s, i) in viewed.Warnings" :key="'w' + i" class="rounded bg-amber-50 p-2 text-amber-900">
              {{ s }}
            </p>
            <p v-if="viewed.Backup" class="break-all">挂载表备份 {{ viewed.Backup }}</p>
            <ol v-if="viewed.Steps?.length" class="rounded bg-slate-50 p-3">
              <li v-for="(s, i) in viewed.Steps" :key="i" class="py-1 text-xs">{{ i + 1 }}. {{ s }}</li>
            </ol>
            <p v-if="viewed.Error" class="rounded bg-rose-50 p-3 text-rose-800">{{ viewed.Error }}</p>
          </div>
        </main>
      </div>
    </div>
    <template #footer>
      <div class="mx-2 flex flex-wrap items-center justify-end gap-2">
        <template v-if="panel === 'edit'">
          <p v-if="blocked" class="w-full text-left text-sm text-rose-700">
            {{ blocked }} 台未通过。请处理后重新预检，或从本批移除这些节点。已符合布局的节点无需分盘。
          </p>
          <el-checkbox v-model="migrate" class="mr-auto" :disabled="busy" @change="rows.forEach((r) => reset(r))"
            >允许停服迁移非空目录（保留源数据）</el-checkbox
          >
          <el-button :disabled="busy || !rows.length || rows.length > 50" :loading="busy" @click="check(true)"
            >全部只读预检</el-button
          >
          <el-button
            type="primary"
            :disabled="busy || !rows.length || rows.length > 50 || checked !== rows.length"
            @click="reviewPlans"
            >{{ checked === rows.length && !pending ? '核对布局' : '开始分盘 · 核对变更' }}</el-button
          >
        </template>
        <template v-else-if="panel === 'review'">
          <el-button :disabled="busy" @click="back">返回调整</el-button>
          <el-button v-if="allowed" type="danger" :disabled="busy" :loading="busy" @click="execute"
            >确认分盘 {{ pending }} 台{{ reboot ? '并重启复检' : '，不重启' }}</el-button
          >
        </template>
        <template v-else>
          <el-button v-if="job?.Running" :disabled="job.Stop || !!statusWarning" @click="stop"
            >当前节点完成后停止</el-button
          >
          <el-button v-else @click="back">返回配置</el-button>
          <el-button @click="show = false">关闭</el-button>
        </template>
      </div>
    </template>
  </el-dialog>
</template>
