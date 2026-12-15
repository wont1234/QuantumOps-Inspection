<template>
  <Teleport to="body">
    <div
      v-if="modelValue"
      class="fixed inset-0 z-3500 flex items-center justify-center p-4 bg-zinc-950/40 backdrop-blur-[2px]"
      @mousedown.self="phase !== 'terminal' && handleClose()"
    >
      <div
        class="w-full rounded-[8px] border border-zinc-200 bg-white shadow-2xl overflow-hidden flex flex-col"
        :class="phase === 'terminal' ? 'max-w-[1060px] h-[82vh]' : 'max-w-[560px]'"
        role="dialog"
        aria-modal="true"
        :aria-label="`SSH 直连节点 ${nodeName || nodeIp}`"
      >
        <!-- Modal Header -->
        <header class="h-11 px-4 border-b border-zinc-200 bg-[#FAFAFA] flex items-center justify-between gap-3 shrink-0">
          <div class="flex items-center gap-2 min-w-0">
            <span class="w-6 h-6 rounded-[4px] bg-zinc-900 text-white inline-flex items-center justify-center shrink-0">
              <TerminalIcon class="w-3.5 h-3.5" />
            </span>
            <span class="text-xs font-semibold text-zinc-900 truncate">
              原生 SSH 直连 · {{ nodeName || nodeIp || '集群节点' }}
            </span>
            <span
              v-if="nodeIp"
              class="font-mono text-[11px] px-1.5 py-0.5 rounded-[4px] bg-white border border-zinc-200 text-zinc-600 shrink-0"
            >
              {{ nodeIp }}
            </span>
            <span
              v-if="clusterName"
              class="hidden sm:inline font-mono text-[11px] text-zinc-400 truncate max-w-[180px]"
              :title="clusterName"
            >
              {{ clusterName }}
            </span>
          </div>

          <div class="flex items-center gap-1.5 shrink-0">
            <span
              v-if="phase === 'terminal'"
              class="hidden sm:inline-flex items-center gap-1 px-2 py-0.5 rounded-[4px] bg-zinc-100 border border-zinc-200 text-[10.5px] text-zinc-600"
            >
              <ShieldCheck class="w-3 h-3 text-emerald-600" />
              <span>资产鉴权 · 录像审计</span>
            </span>

            <button
              type="button"
              class="w-7 h-7 rounded-[4px] text-zinc-500 hover:bg-zinc-200/70 hover:text-zinc-900 inline-flex items-center justify-center border-0 bg-transparent cursor-pointer"
              title="关闭"
              @click="handleClose"
            >
              <X class="w-4 h-4" />
            </button>
          </div>
        </header>

        <!-- Phase 1: Matching Host -->
        <div v-if="phase === 'matching'" class="p-8 flex flex-col items-center justify-center text-center space-y-3 bg-white">
          <Loader2 class="w-6 h-6 text-zinc-700 animate-spin" />
          <div>
            <p class="text-xs font-semibold text-zinc-900 m-0">正在匹配资产管理主机记录...</p>
            <p class="text-[11.5px] text-zinc-500 mt-1 mb-0">
              按节点 IP（{{ nodeIp || '-' }}）或名称（{{ nodeName || '-' }}）检索 SSH 纳管主机的凭证与权限，零集群组件依赖。
            </p>
          </div>
        </div>

        <!-- Phase 2: Error / Retry -->
        <div v-else-if="phase === 'error'" class="p-6 space-y-4 bg-white">
          <div class="rounded-[6px] border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-800">
            {{ matchError || '检索资产主机失败，请检查网络或权限后重试。' }}
          </div>
          <div class="flex items-center justify-end gap-2">
            <UiButton variant="outline" size="sm" @click="handleClose">关闭</UiButton>
            <UiButton variant="primary" size="sm" @click="startFlow">重新匹配</UiButton>
          </div>
        </div>

        <!-- Phase 3: Active SSH Terminal -->
        <div v-else-if="phase === 'terminal' && matchedHost" class="flex-1 min-h-0 flex flex-col bg-white">
          <!-- Controls Bar -->
          <div class="px-4 py-2 border-b border-zinc-200 bg-white flex flex-wrap items-center justify-between gap-2 shrink-0">
            <div class="flex items-center gap-2 flex-wrap text-xs">
              <span class="font-mono text-zinc-700 font-medium">
                {{ matchedHost.sshUser || 'root' }}@{{ matchedHost.ip }}:{{ matchedHost.port || 22 }}
              </span>
              <UiBadge
                :variant="wsStatus === 'connected' ? 'success' : wsStatus === 'connecting' ? 'warning' : 'neutral'"
                dot
                :pulse="wsStatus === 'connected'"
              >
                {{ wsStatusText }}
              </UiBadge>
            </div>

            <div class="flex items-center gap-1.5">
              <UiButton variant="outline" size="sm" @click="openFullTerminal">
                <ExternalLink class="w-3.5 h-3.5" />
                <span>独立全屏终端</span>
              </UiButton>
              <UiButton variant="outline" size="sm" @click="clearTerminal">
                <Trash2 class="w-3.5 h-3.5" />
                <span>清屏</span>
              </UiButton>
              <UiButton variant="primary" size="sm" :readonly="readonly" @click="connectSSH">
                <RefreshCw class="w-3.5 h-3.5" />
                <span>重新连接</span>
              </UiButton>
            </div>
          </div>

          <!-- Readonly Block -->
          <div v-if="readonly" class="flex-1 flex flex-col items-center justify-center p-8 bg-zinc-50 text-center">
            <div class="w-10 h-10 rounded-[6px] bg-amber-50 border border-amber-200 text-amber-600 flex items-center justify-center mb-3">
              <Lock class="w-5 h-5" />
            </div>
            <p class="text-sm font-semibold text-zinc-800 m-0">只读账号已禁止建立 SSH 交互终端</p>
            <p class="text-xs text-zinc-500 mt-1 mb-0">
              当前仅可查看节点基础监控与属性摘要，无法连接宿主机终端。
            </p>
          </div>

          <!-- xterm Canvas -->
          <div v-else class="flex-1 min-h-0 bg-[#0F172A] p-3 flex flex-col">
            <div ref="termEl" class="w-full flex-1 min-h-[280px]" />
          </div>
        </div>

        <!-- Phase 4: Host Matched but Missing SSH Credential -->
        <div v-else-if="phase === 'bind-credential' && matchedHost" class="p-5 space-y-4 bg-white">
          <div class="rounded-[6px] border border-amber-200 bg-amber-50/70 px-3.5 py-2.5 text-xs text-amber-900 leading-relaxed">
            已在资产管理找到主机
            <code class="font-mono font-semibold px-1 py-0.5 rounded bg-white border border-amber-200 mx-0.5">
              {{ matchedHost.name }} ({{ matchedHost.ip }})
            </code>
            ，但该主机尚未绑定 SSH 登录凭证，无法直接建连。
          </div>

          <div v-if="readonly" class="text-xs text-zinc-500">
            当前为只读权限，请联系管理员前往「资产管理 → 主机管理」为该主机绑定 SSH 凭证。
          </div>

          <div v-else class="space-y-3 text-xs">
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="px-2.5 py-1 rounded-[4px] border text-xs cursor-pointer"
                :class="authMode === 'credential' ? 'bg-zinc-900 text-white border-zinc-900' : 'bg-white text-zinc-600 border-zinc-200'"
                @click="authMode = 'credential'"
              >
                选择已有凭证
              </button>
              <button
                type="button"
                class="px-2.5 py-1 rounded-[4px] border text-xs cursor-pointer"
                :class="authMode === 'password' ? 'bg-zinc-900 text-white border-zinc-900' : 'bg-white text-zinc-600 border-zinc-200'"
                @click="authMode = 'password'"
              >
                直接输入密码
              </button>
            </div>

            <div class="grid grid-cols-2 gap-3">
              <div>
                <label class="block text-[11px] font-medium text-zinc-600 mb-1">SSH 用户名</label>
                <input
                  v-model.trim="form.sshUser"
                  type="text"
                  class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 text-xs font-mono outline-none focus:border-zinc-900"
                />
              </div>
              <div>
                <label class="block text-[11px] font-medium text-zinc-600 mb-1">SSH 端口</label>
                <input
                  v-model.number="form.port"
                  type="number"
                  min="1"
                  max="65535"
                  class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 text-xs font-mono outline-none focus:border-zinc-900"
                />
              </div>
            </div>

            <div v-if="authMode === 'credential'">
              <label class="block text-[11px] font-medium text-zinc-600 mb-1">SSH 登录凭证</label>
              <select
                v-model.number="form.credentialId"
                class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 bg-white text-xs outline-none focus:border-zinc-900"
              >
                <option :value="0">请选择已保存凭证...</option>
                <option v-for="cred in credentials" :key="cred.id" :value="cred.id">
                  {{ cred.name }} ({{ cred.username || '-' }} · {{ cred.type === 'key' ? '私钥' : '密码' }})
                </option>
              </select>
            </div>

            <div v-else>
              <label class="block text-[11px] font-medium text-zinc-600 mb-1">SSH 密码（将自动加密存为托管凭证）</label>
              <input
                v-model="form.sshPassword"
                type="password"
                placeholder="请输入节点 SSH 登录密码"
                class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 text-xs outline-none focus:border-zinc-900"
              />
            </div>

            <p v-if="submitError" class="text-xs text-rose-600 m-0">{{ submitError }}</p>
          </div>

          <div class="pt-2 border-t border-zinc-100 flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <UiButton variant="outline" size="sm" @click="goToAsset('/asset/hosts')">前往主机管理</UiButton>
              <UiButton variant="outline" size="sm" @click="goToAsset('/asset/credentials')">凭证管理</UiButton>
            </div>
            <div class="flex items-center gap-2">
              <UiButton variant="outline" size="sm" @click="handleClose">取消</UiButton>
              <UiButton
                v-if="!readonly"
                variant="primary"
                size="sm"
                :loading="submitting"
                @click="submitBindCredential"
              >
                绑定并连接 SSH
              </UiButton>
            </div>
          </div>
        </div>

        <!-- Phase 5: Host Not Found -> Quick Enroll + Connect -->
        <div v-else-if="phase === 'enroll'" class="p-5 space-y-4 bg-white">
          <div class="rounded-[6px] border border-zinc-200 bg-[#FAFAFA] px-3.5 py-2.5 text-xs text-zinc-700 leading-relaxed">
            不在 K8s 集群中部署任何 Agent 或特权 Pod。资产管理中暂未找到
            <code class="font-mono font-semibold px-1 py-0.5 rounded bg-white border border-zinc-200 mx-0.5">
              {{ nodeIp || nodeName }}
            </code>
            ，纳管后即可通过平台原生 SSH 直连（受 RBAC 与录像审计管控）。
          </div>

          <div v-if="readonly" class="text-xs text-zinc-500">
            当前为只读权限，请联系管理员在「资产管理 → 主机列表」录入该节点后再通过 SSH 直连。
          </div>

          <div v-else class="space-y-3 text-xs">
            <div class="grid grid-cols-2 gap-3">
              <div>
                <label class="block text-[11px] font-medium text-zinc-600 mb-1">主机名称</label>
                <input
                  v-model.trim="form.name"
                  type="text"
                  class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 text-xs font-mono outline-none focus:border-zinc-900"
                />
              </div>
              <div>
                <label class="block text-[11px] font-medium text-zinc-600 mb-1">节点 IP</label>
                <input
                  v-model.trim="form.ip"
                  type="text"
                  class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 text-xs font-mono outline-none focus:border-zinc-900"
                />
              </div>
            </div>

            <div class="grid grid-cols-3 gap-3">
              <div>
                <label class="block text-[11px] font-medium text-zinc-600 mb-1">SSH 用户</label>
                <input
                  v-model.trim="form.sshUser"
                  type="text"
                  class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 text-xs font-mono outline-none focus:border-zinc-900"
                />
              </div>
              <div>
                <label class="block text-[11px] font-medium text-zinc-600 mb-1">SSH 端口</label>
                <input
                  v-model.number="form.port"
                  type="number"
                  min="1"
                  max="65535"
                  class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 text-xs font-mono outline-none focus:border-zinc-900"
                />
              </div>
              <div>
                <label class="block text-[11px] font-medium text-zinc-600 mb-1">资产分组</label>
                <select
                  v-model.number="form.groupId"
                  class="w-full h-8 px-2 rounded-[6px] border border-zinc-200 bg-white text-xs outline-none focus:border-zinc-900"
                >
                  <option :value="0">默认（不分组）</option>
                  <option v-for="g in groupOptions" :key="g.id" :value="g.id">
                    {{ g.label }}
                  </option>
                </select>
              </div>
            </div>

            <div class="flex items-center gap-2 pt-0.5">
              <button
                type="button"
                class="px-2.5 py-1 rounded-[4px] border text-xs cursor-pointer"
                :class="authMode === 'credential' ? 'bg-zinc-900 text-white border-zinc-900' : 'bg-white text-zinc-600 border-zinc-200'"
                @click="authMode = 'credential'"
              >
                选择已有凭证
              </button>
              <button
                type="button"
                class="px-2.5 py-1 rounded-[4px] border text-xs cursor-pointer"
                :class="authMode === 'password' ? 'bg-zinc-900 text-white border-zinc-900' : 'bg-white text-zinc-600 border-zinc-200'"
                @click="authMode = 'password'"
              >
                直接输入密码
              </button>
            </div>

            <div v-if="authMode === 'credential'">
              <label class="block text-[11px] font-medium text-zinc-600 mb-1">SSH 登录凭证</label>
              <select
                v-model.number="form.credentialId"
                class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 bg-white text-xs outline-none focus:border-zinc-900"
              >
                <option :value="0">请选择已保存凭证...</option>
                <option v-for="cred in credentials" :key="cred.id" :value="cred.id">
                  {{ cred.name }} ({{ cred.username || '-' }} · {{ cred.type === 'key' ? '私钥' : '密码' }})
                </option>
              </select>
            </div>

            <div v-else>
              <label class="block text-[11px] font-medium text-zinc-600 mb-1">SSH 密码（将自动加密存为托管凭证）</label>
              <input
                v-model="form.sshPassword"
                type="password"
                placeholder="请输入节点 SSH 登录密码"
                class="w-full h-8 px-2.5 rounded-[6px] border border-zinc-200 text-xs outline-none focus:border-zinc-900"
              />
            </div>

            <p v-if="submitError" class="text-xs text-rose-600 m-0">{{ submitError }}</p>
          </div>

          <div class="pt-2 border-t border-zinc-100 flex flex-wrap items-center justify-between gap-2">
            <UiButton variant="outline" size="sm" @click="goToAsset('/asset/hosts')">
              前往资产管理
            </UiButton>
            <div class="flex items-center gap-2">
              <UiButton variant="outline" size="sm" @click="handleClose">取消</UiButton>
              <UiButton
                v-if="!readonly"
                variant="primary"
                size="sm"
                :loading="submitting"
                @click="submitEnrollAndConnect"
              >
                一键录入并连接 SSH
              </UiButton>
            </div>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Terminal } from 'xterm'
import { FitAddon } from 'xterm-addon-fit'
import { WebLinksAddon } from 'xterm-addon-web-links'
import 'xterm/css/xterm.css'
import {
  ExternalLink,
  Loader2,
  Lock,
  RefreshCw,
  ShieldCheck,
  Terminal as TerminalIcon,
  Trash2,
  X
} from 'lucide-vue-next'
import { createHost, getCredentials, getHostList, updateHost } from '@/api/host'
import { getGroupTree } from '@/api/assetGroup'
import { getWebSocketUrl } from '@/utils/websocket'
import { isReadonlyUser } from '@/utils/readonly'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'

interface AssetHostRecord {
  id: number
  name: string
  groupId?: number
  type?: string
  sshUser: string
  ip: string
  eip?: string
  port: number
  credentialId: number
  tags?: string
  description?: string
}

interface AssetCredentialRecord {
  id: number
  name: string
  username?: string
  type?: string
}

interface AssetGroupOption {
  id: number
  label: string
}

type DialogPhase = 'matching' | 'terminal' | 'bind-credential' | 'enroll' | 'error'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    nodeName: string
    nodeIp: string
    externalIp?: string
    clusterName?: string
  }>(),
  {
    externalIp: '',
    clusterName: ''
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
}>()

const router = useRouter()
const readonly = computed(() => isReadonlyUser())

const phase = ref<DialogPhase>('matching')
const matchError = ref('')
const submitError = ref('')
const submitting = ref(false)
const matchedHost = ref<AssetHostRecord | null>(null)
const credentials = ref<AssetCredentialRecord[]>([])
const groupOptions = ref<AssetGroupOption[]>([])
const authMode = ref<'credential' | 'password'>('credential')

const form = reactive({
  name: '',
  ip: '',
  sshUser: 'root',
  port: 22,
  groupId: 0,
  credentialId: 0,
  sshPassword: ''
})

const termEl = ref<HTMLElement>()
const wsStatus = ref<'disconnected' | 'connecting' | 'connected'>('disconnected')
const wsStatusText = computed(() => {
  if (wsStatus.value === 'connected') return '已连接'
  if (wsStatus.value === 'connecting') return '连接中'
  return '未连接'
})

let terminal: Terminal | null = null
let fitAddon: FitAddon | null = null
let ws: WebSocket | null = null
let resizeObserver: ResizeObserver | null = null
let intentionalClose = false
let flowSeq = 0

const flattenGroupTree = (nodes: unknown[], depth = 0): AssetGroupOption[] => {
  if (!Array.isArray(nodes)) return []
  const list: AssetGroupOption[] = []
  nodes.forEach((node) => {
    const rec = node as { id?: number; name?: string; children?: unknown[] }
    if (rec?.id && rec?.name) {
      const prefix = depth > 0 ? `${'  '.repeat(depth)}└ ` : ''
      list.push({ id: rec.id, label: `${prefix}${rec.name}` })
    }
    if (Array.isArray(rec?.children) && rec.children.length > 0) {
      list.push(...flattenGroupTree(rec.children, depth + 1))
    }
  })
  return list
}

const pickExactHost = (list: AssetHostRecord[]): AssetHostRecord | null => {
  const ip = (props.nodeIp || '').trim()
  const ext = props.externalIp.trim()
  const name = props.nodeName.trim()
  if (ip) {
    const byIp = list.find((h) => h.ip === ip)
    if (byIp) return byIp
    const byEip = list.find((h) => h.eip === ip)
    if (byEip) return byEip
  }
  if (ext) {
    const byExt = list.find((h) => h.ip === ext || h.eip === ext)
    if (byExt) return byExt
  }
  if (name) {
    const byName = list.find((h) => h.name === name)
    if (byName) return byName
  }
  return null
}

const cleanupTerminal = () => {
  if (ws) {
    intentionalClose = true
    ws.onopen = null
    ws.onmessage = null
    ws.onerror = null
    ws.onclose = null
    ws.close()
    ws = null
  }
  wsStatus.value = 'disconnected'
  resizeObserver?.disconnect()
  resizeObserver = null
  terminal?.dispose()
  terminal = null
  fitAddon = null
}

const connectSSH = () => {
  const host = matchedHost.value
  if (readonly.value || !terminal || !host?.id) return

  if (ws) {
    intentionalClose = true
    ws.onopen = null
    ws.onmessage = null
    ws.onerror = null
    ws.onclose = null
    ws.close()
    ws = null
  }
  intentionalClose = false
  wsStatus.value = 'connecting'

  fitAddon?.fit()
  const cols = terminal.cols >= 40 ? terminal.cols : 120
  const rows = terminal.rows >= 10 ? terminal.rows : 30

  const url = getWebSocketUrl(`/api/v1/asset/terminal/${host.id}`, { cols, rows })
  terminal.writeln(`\x1b[90m正在建立原生 SSH 会话 (${host.sshUser || 'root'}@${host.ip}:${host.port || 22})...\x1b[0m`)

  try {
    ws = new WebSocket(url)
    ws.binaryType = 'arraybuffer'

    ws.onopen = () => {
      wsStatus.value = 'connected'
      fitAddon?.fit()
      terminal?.focus()
      if (terminal && ws && ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: 'resize', cols: terminal.cols, rows: terminal.rows }))
      }
    }

    ws.onmessage = (event: MessageEvent) => {
      if (!terminal) return
      if (event.data instanceof ArrayBuffer) {
        terminal.write(new Uint8Array(event.data))
      } else if (event.data instanceof Blob) {
        void event.data.arrayBuffer().then((buf) => {
          terminal?.write(new Uint8Array(buf))
        })
      } else if (typeof event.data === 'string') {
        terminal.write(event.data)
      }
    }

    ws.onerror = () => {
      wsStatus.value = 'disconnected'
      terminal?.writeln('\r\n\x1b[31m✗ SSH WebSocket 连接异常，请确认主机端口可达、凭证有效且账号具备终端权限\x1b[0m')
    }

    ws.onclose = (event: CloseEvent) => {
      wsStatus.value = 'disconnected'
      if (!intentionalClose) {
        terminal?.writeln(
          `\r\n\x1b[33m[SSH 会话已断开] (code: ${event.code || 1000}${event.reason ? `, reason: ${event.reason}` : ''})\x1b[0m`
        )
      }
    }
  } catch {
    wsStatus.value = 'disconnected'
  }
}

const initTerminal = async () => {
  await nextTick()
  if (readonly.value || !termEl.value) return
  cleanupTerminal()

  terminal = new Terminal({
    cursorBlink: true,
    fontSize: 13,
    lineHeight: 1.35,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace',
    theme: {
      background: '#0F172A',
      foreground: '#E2E8F0',
      cursor: '#38BDF8',
      selectionBackground: 'rgba(56, 189, 248, 0.25)'
    }
  })

  fitAddon = new FitAddon()
  terminal.loadAddon(fitAddon)
  terminal.loadAddon(new WebLinksAddon())
  terminal.open(termEl.value)
  fitAddon.fit()

  terminal.onData((data: string) => {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(data)
    }
  })

  resizeObserver = new ResizeObserver(() => {
    if (!termEl.value || termEl.value.offsetWidth === 0 || termEl.value.offsetHeight === 0) return
    fitAddon?.fit()
    if (terminal && ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ type: 'resize', cols: terminal.cols, rows: terminal.rows }))
    }
  })
  resizeObserver.observe(termEl.value)

  connectSSH()
}

const loadAssetOptions = async () => {
  const [credRes, groupRes] = await Promise.allSettled([getCredentials(), getGroupTree()])
  if (credRes.status === 'fulfilled' && Array.isArray(credRes.value)) {
    credentials.value = credRes.value as AssetCredentialRecord[]
    authMode.value = credentials.value.length > 0 ? 'credential' : 'password'
    const defaultCredential = credentials.value[0]
    if (defaultCredential && !form.credentialId) form.credentialId = defaultCredential.id
  } else {
    credentials.value = []
    authMode.value = 'password'
  }
  if (groupRes.status === 'fulfilled' && Array.isArray(groupRes.value)) {
    groupOptions.value = flattenGroupTree(groupRes.value)
  } else {
    groupOptions.value = []
  }
}

const enterTerminalPhase = async (host: AssetHostRecord) => {
  matchedHost.value = host
  phase.value = 'terminal'
  await initTerminal()
}

const startFlow = async () => {
  const seq = ++flowSeq
  cleanupTerminal()
  phase.value = 'matching'
  matchError.value = ''
  submitError.value = ''
  matchedHost.value = null

  form.name = props.nodeName || (props.nodeIp ? `k8s-node-${props.nodeIp}` : '')
  form.ip = props.nodeIp || props.externalIp || ''
  form.sshUser = 'root'
  form.port = 22
  form.groupId = 0
  form.credentialId = 0
  form.sshPassword = ''

  try {
    let found: AssetHostRecord | null = null
    if (props.nodeIp?.trim()) {
      const res = (await getHostList({ page: 1, pageSize: 50, keyword: props.nodeIp.trim() })) as {
        list?: AssetHostRecord[]
      }
      if (seq !== flowSeq) return
      found = pickExactHost(Array.isArray(res?.list) ? res.list : [])
    }

    if (!found && props.nodeName.trim()) {
      const res = (await getHostList({ page: 1, pageSize: 50, keyword: props.nodeName.trim() })) as {
        list?: AssetHostRecord[]
      }
      if (seq !== flowSeq) return
      found = pickExactHost(Array.isArray(res?.list) ? res.list : [])
    }

    if (found) {
      if (found.credentialId && found.credentialId > 0) {
        await enterTerminalPhase(found)
        return
      }
      matchedHost.value = found
      form.sshUser = found.sshUser || 'root'
      form.port = found.port || 22
      await loadAssetOptions()
      if (seq !== flowSeq) return
      phase.value = 'bind-credential'
      return
    }

    await loadAssetOptions()
    if (seq !== flowSeq) return
    phase.value = 'enroll'
  } catch (err: unknown) {
    if (seq !== flowSeq) return
    const msg =
      (err as { response?: { data?: { message?: string } }; message?: string })?.response?.data?.message ||
      (err as { message?: string })?.message ||
      '查询资产主机列表失败'
    matchError.value = msg
    phase.value = 'error'
  }
}

const submitBindCredential = async () => {
  if (!matchedHost.value) return
  submitError.value = ''
  if (!form.sshUser) {
    submitError.value = '请输入 SSH 用户名'
    return
  }
  if (authMode.value === 'credential' && !form.credentialId) {
    submitError.value = '请选择一个 SSH 凭证'
    return
  }
  if (authMode.value === 'password' && !form.sshPassword) {
    submitError.value = '请输入 SSH 登录密码'
    return
  }

  submitting.value = true
  try {
    const updated = (await updateHost(matchedHost.value.id, {
      id: matchedHost.value.id,
      name: matchedHost.value.name,
      groupId: matchedHost.value.groupId || 0,
      type: matchedHost.value.type || 'self',
      sshUser: form.sshUser,
      ip: matchedHost.value.ip,
      eip: matchedHost.value.eip || '',
      port: Number(form.port) || 22,
      credentialId: authMode.value === 'credential' ? form.credentialId : 0,
      sshPassword: authMode.value === 'password' ? form.sshPassword : '',
      tags: matchedHost.value.tags || '',
      description: matchedHost.value.description || ''
    })) as Partial<AssetHostRecord> | undefined

    const nextHost: AssetHostRecord = {
      ...matchedHost.value,
      sshUser: form.sshUser,
      port: Number(form.port) || 22,
      credentialId: updated?.credentialId || form.credentialId || 1
    }
    form.sshPassword = ''
    await enterTerminalPhase(nextHost)
  } catch (err: unknown) {
    submitError.value =
      (err as { response?: { data?: { message?: string } }; message?: string })?.response?.data?.message ||
      (err as { message?: string })?.message ||
      '绑定 SSH 凭证失败'
  } finally {
    submitting.value = false
  }
}

const submitEnrollAndConnect = async () => {
  submitError.value = ''
  if (!form.name || form.name.length < 2) {
    submitError.value = '主机名称至少 2 个字符'
    return
  }
  if (!form.ip) {
    submitError.value = '请输入有效的节点 IP 地址'
    return
  }
  if (!form.sshUser) {
    submitError.value = '请输入 SSH 用户名'
    return
  }
  if (authMode.value === 'credential' && !form.credentialId) {
    submitError.value = '请选择一个 SSH 凭证或切换为输入密码'
    return
  }
  if (authMode.value === 'password' && !form.sshPassword) {
    submitError.value = '请输入 SSH 登录密码'
    return
  }

  submitting.value = true
  try {
    const created = (await createHost({
      name: form.name,
      groupId: form.groupId || 0,
      type: 'self',
      sshUser: form.sshUser,
      ip: form.ip,
      port: Number(form.port) || 22,
      credentialId: authMode.value === 'credential' ? form.credentialId : 0,
      sshPassword: authMode.value === 'password' ? form.sshPassword : '',
      tags: 'k8s-node',
      description: props.clusterName ? `K8s 集群 ${props.clusterName} 节点直连录入` : 'K8s 节点直连录入'
    })) as AssetHostRecord

    form.sshPassword = ''
    await enterTerminalPhase(created)
  } catch (err: unknown) {
    submitError.value =
      (err as { response?: { data?: { message?: string } }; message?: string })?.response?.data?.message ||
      (err as { message?: string })?.message ||
      '录入主机失败'
  } finally {
    submitting.value = false
  }
}

const clearTerminal = () => {
  terminal?.clear()
}

const openFullTerminal = () => {
  if (!matchedHost.value?.id) return
  const hostId = matchedHost.value.id
  handleClose()
  void router.push({ path: '/terminal', query: { hostId: String(hostId) } })
}

const goToAsset = (path: string) => {
  handleClose()
  void router.push(path)
}

const handleClose = () => {
  flowSeq++
  cleanupTerminal()
  emit('update:modelValue', false)
}

const onWindowKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Escape' && props.modelValue && phase.value !== 'terminal') {
    handleClose()
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      window.addEventListener('keydown', onWindowKeydown)
      void startFlow()
    } else {
      window.removeEventListener('keydown', onWindowKeydown)
      flowSeq++
      cleanupTerminal()
    }
  }
)

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onWindowKeydown)
  cleanupTerminal()
})
</script>
