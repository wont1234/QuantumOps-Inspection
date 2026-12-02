<template>
  <div class="mat-surface-card overflow-hidden">
    <!-- Terminal Controls -->
    <div class="px-4 py-3 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2.5 flex-wrap">
        <div v-if="containers.length > 0" class="w-44">
          <UiSelect v-model="selectedContainer" :options="containerOptions" placeholder="选择容器" />
        </div>

        <div class="w-32">
          <UiSelect v-model="selectedShell" :options="shellOptions" />
        </div>

        <UiBadge
          :variant="status === 'connected' ? 'success' : status === 'connecting' ? 'warning' : 'neutral'"
          dot
          :pulse="status === 'connected'"
        >
          {{ statusText }}
        </UiBadge>
      </div>

      <div class="flex items-center gap-2">
        <UiButton variant="outline" size="sm" @click="clearTerminal">
          <Trash2 class="w-3.5 h-3.5" />
          <span>清屏</span>
        </UiButton>
        <UiButton
          variant="primary"
          size="sm"
          :readonly="effectiveReadonly"
          @click="reconnect"
        >
          <RefreshCw class="w-3.5 h-3.5" />
          <span>重新连接</span>
        </UiButton>
      </div>
    </div>

    <!-- Readonly Overlay or xterm Container -->
    <div v-if="effectiveReadonly" class="p-8 bg-slate-50 text-center">
      <div class="mx-auto w-10 h-10 rounded-xl bg-amber-50 border border-amber-200 text-amber-600 flex items-center justify-center mb-3">
        <Lock class="w-5 h-5" />
      </div>
      <p class="text-sm font-semibold text-slate-800 m-0">只读权限已禁止交互式容器终端</p>
      <p class="text-xs text-slate-500 mt-1 mb-0">当前账号仅可查看容器概览与只读日志，不能建立 Exec 会话。</p>
    </div>

    <div v-else class="relative bg-[#0F172A] p-3">
      <div ref="termEl" class="w-full h-[460px]" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Terminal } from 'xterm'
import { FitAddon } from 'xterm-addon-fit'
import { WebLinksAddon } from 'xterm-addon-web-links'
import 'xterm/css/xterm.css'
import { Lock, RefreshCw, Trash2 } from 'lucide-vue-next'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSelect, { type UiSelectOption } from '@/components/ui/UiSelect.vue'
import { getWebSocketUrl } from '@/utils/websocket'
import { isReadonlyUser } from '@/utils/readonly'

const props = withDefaults(
  defineProps<{
    clusterId: number
    namespace: string
    podName: string
    containers: string[]
    readonly?: boolean
  }>(),
  {
    readonly: false
  }
)

const effectiveReadonly = computed(() => props.readonly || isReadonlyUser())
const selectedContainer = ref<string>(props.containers[0] || '')
const selectedShell = ref<string>('/bin/sh')
const status = ref<'disconnected' | 'connecting' | 'connected'>('disconnected')
const termEl = ref<HTMLElement>()

const containerOptions = computed<UiSelectOption<string>[]>(() =>
  props.containers.map((name) => ({ label: name, value: name }))
)

const shellOptions: UiSelectOption<string>[] = [
  { label: '/bin/sh', value: '/bin/sh' },
  { label: '/bin/bash', value: '/bin/bash' }
]

const statusText = computed(() => {
  if (status.value === 'connected') return '已连接'
  if (status.value === 'connecting') return '连接中'
  return '未连接'
})

let terminal: Terminal | null = null
let fitAddon: FitAddon | null = null
let ws: WebSocket | null = null
let resizeObserver: ResizeObserver | null = null

const closeSocket = () => {
  if (ws) {
    ws.onopen = null
    ws.onmessage = null
    ws.onerror = null
    ws.onclose = null
    ws.close()
    ws = null
  }
  status.value = 'disconnected'
}

const connectSocket = () => {
  if (effectiveReadonly.value || !terminal || !props.clusterId || !props.namespace || !props.podName) {
    return
  }
  closeSocket()
  status.value = 'connecting'

  const url = getWebSocketUrl('/api/v1/plugins/kubernetes/shell/pods', {
    clusterId: props.clusterId,
    namespace: props.namespace,
    podName: props.podName,
    container: selectedContainer.value || props.containers[0] || '',
    shell: selectedShell.value
  })

  try {
    ws = new WebSocket(url)
    ws.onopen = () => {
      status.value = 'connected'
      fitAddon?.fit()
      terminal?.focus()
      if (terminal && ws && ws.readyState === WebSocket.OPEN) {
        ws.send(
          JSON.stringify({
            type: 'resize',
            cols: terminal.cols,
            rows: terminal.rows
          })
        )
      }
    }
    ws.onmessage = (event: MessageEvent) => {
      if (!terminal) return
      if (typeof event.data === 'string') {
        terminal.write(event.data)
      }
    }
    ws.onerror = () => {
      status.value = 'disconnected'
      terminal?.writeln('\r\n\x1b[31m[终端连接异常，请检查集群连接或容器状态]\x1b[0m')
    }
    ws.onclose = () => {
      status.value = 'disconnected'
    }
  } catch {
    status.value = 'disconnected'
  }
}

const initTerminal = () => {
  if (effectiveReadonly.value || !termEl.value) return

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
      ws.send(JSON.stringify({ type: 'input', data }))
    }
  })

  resizeObserver = new ResizeObserver(() => {
    fitAddon?.fit()
    if (terminal && ws && ws.readyState === WebSocket.OPEN) {
      ws.send(
        JSON.stringify({
          type: 'resize',
          cols: terminal.cols,
          rows: terminal.rows
        })
      )
    }
  })
  resizeObserver.observe(termEl.value)

  connectSocket()
}

const clearTerminal = () => {
  terminal?.clear()
}

const reconnect = () => {
  if (effectiveReadonly.value) return
  connectSocket()
}

watch([selectedContainer, selectedShell], () => {
  if (!effectiveReadonly.value && terminal) {
    connectSocket()
  }
})

onMounted(() => {
  initTerminal()
})

onBeforeUnmount(() => {
  closeSocket()
  resizeObserver?.disconnect()
  resizeObserver = null
  terminal?.dispose()
  terminal = null
})
</script>
