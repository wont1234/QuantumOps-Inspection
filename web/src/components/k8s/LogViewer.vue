<template>
  <div class="mat-surface-card overflow-hidden">
    <!-- Top Controls Bar -->
    <div class="px-4 py-3 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2 flex-wrap">
        <div v-if="containers.length > 0" class="w-44">
          <UiSelect
            v-model="selectedContainer"
            :options="containerOptions"
            placeholder="选择容器"
          />
        </div>

        <div class="w-56">
          <UiInput
            v-model="searchQuery"
            size="md"
            placeholder="搜索日志关键词高亮..."
            clearable
          >
            <template #prefix>
              <Search class="w-3.5 h-3.5" />
            </template>
          </UiInput>
        </div>

        <span v-if="searchQuery.trim()" class="text-xs text-blue-600 font-medium tabular-nums">
          命中 {{ matchCount }} 行
        </span>
      </div>

      <div class="flex items-center gap-2 flex-wrap">
        <select
          v-model.number="tailLines"
          aria-label="日志行数"
          class="h-8 px-2.5 rounded-lg border border-slate-200 bg-white text-xs text-slate-700 font-medium outline-none cursor-pointer"
        >
          <option :value="100">最近 100 行</option>
          <option :value="500">最近 500 行</option>
          <option :value="1000">最近 1000 行</option>
          <option :value="2000">最近 2000 行</option>
        </select>

        <UiButton
          :variant="showTimestamps ? 'soft' : 'outline'"
          size="sm"
          @click="showTimestamps = !showTimestamps"
        >
          <Clock class="w-3.5 h-3.5" />
          <span>时间戳</span>
        </UiButton>

        <UiButton
          :variant="following ? 'primary' : 'outline'"
          size="sm"
          @click="toggleFollow"
        >
          <Radio class="w-3.5 h-3.5" :class="following && 'animate-pulse'" />
          <span>{{ following ? '实时追踪中' : '跟随日志' }}</span>
        </UiButton>

        <UiButton variant="outline" size="sm" @click="copyLogs">
          <Check v-if="copied" class="w-3.5 h-3.5 text-emerald-600" />
          <Copy v-else class="w-3.5 h-3.5" />
          <span>复制</span>
        </UiButton>

        <UiButton variant="outline" size="sm" @click="downloadLogs">
          <Download class="w-3.5 h-3.5" />
          <span>下载</span>
        </UiButton>

        <UiButton variant="outline" size="sm" :disabled="loading" @click="fetchLogs">
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
        </UiButton>
      </div>
    </div>

    <div v-if="loading && lines.length === 0" class="p-4">
      <UiSkeleton variant="text" :rows="10" />
    </div>

    <div v-else-if="errorState" class="p-4">
      <UiErrorState
        :kind="errorState.kind"
        :message="errorState.message"
        @retry="fetchLogs"
      />
    </div>

    <div v-else-if="lines.length === 0" class="p-4">
      <UiEmpty title="暂无容器日志输出" description="目标容器尚未输出标准日志或日志已被轮转清理。" />
    </div>

    <!-- High-contrast solid white log viewer (Readability first) -->
    <div
      v-else
      ref="logBoxRef"
      class="bg-white max-h-[520px] overflow-auto px-4 py-3 font-mono text-[12.5px] leading-6 text-slate-800"
    >
      <div
        v-for="(line, idx) in lines"
        :key="idx"
        class="flex items-start gap-3 px-2 py-0.5 rounded hover:bg-slate-50"
        :class="lineMatches(line) && 'bg-amber-50/70'"
      >
        <span class="w-10 text-right text-slate-400 select-none shrink-0 tabular-nums">
          {{ idx + 1 }}
        </span>
        <span class="flex-1 whitespace-pre-wrap break-all">
          <template v-for="(seg, sIdx) in highlightSegments(line)" :key="sIdx">
            <mark v-if="seg.hit" class="bg-amber-200 text-slate-900 rounded px-0.5">{{ seg.text }}</mark>
            <template v-else>{{ seg.text }}</template>
          </template>
        </span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Check, Clock, Copy, Download, Radio, RefreshCw, Search } from 'lucide-vue-next'
import request from '@/utils/request'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiErrorState from '@/components/ui/UiErrorState.vue'
import UiInput from '@/components/ui/UiInput.vue'
import UiSelect, { type UiSelectOption } from '@/components/ui/UiSelect.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import { classifyApiError, type DataStateError } from './types'

const props = defineProps<{
  clusterId: number
  namespace: string
  podName: string
  containers: string[]
}>()

const selectedContainer = ref<string>(props.containers[0] || '')
const tailLines = ref<number>(500)
const showTimestamps = ref<boolean>(true)
const following = ref<boolean>(false)
const searchQuery = ref<string>('')
const rawLogText = ref<string>('')
const loading = ref<boolean>(false)
const errorState = ref<DataStateError | null>(null)
const copied = ref<boolean>(false)
const logBoxRef = ref<HTMLElement>()

let followTimer: ReturnType<typeof setInterval> | null = null
let logReqSeq = 0

const containerOptions = computed<UiSelectOption<string>[]>(() =>
  props.containers.map((name) => ({ label: name, value: name }))
)

const lines = computed(() => {
  if (!rawLogText.value) return []
  return rawLogText.value.split(/\r?\n/).filter((l, idx, arr) => idx < arr.length - 1 || l !== '')
})

const lineMatches = (line: string): boolean => {
  const q = searchQuery.value.trim().toLowerCase()
  return Boolean(q) && line.toLowerCase().includes(q)
}

const matchCount = computed(() => {
  if (!searchQuery.value.trim()) return 0
  return lines.value.filter(lineMatches).length
})

const highlightSegments = (line: string): { text: string; hit: boolean }[] => {
  const q = searchQuery.value.trim()
  if (!q) return [{ text: line, hit: false }]
  const lowerLine = line.toLowerCase()
  const lowerQ = q.toLowerCase()
  const segments: { text: string; hit: boolean }[] = []
  let cursor = 0
  let idx = lowerLine.indexOf(lowerQ, cursor)
  while (idx !== -1) {
    if (idx > cursor) {
      segments.push({ text: line.slice(cursor, idx), hit: false })
    }
    segments.push({ text: line.slice(idx, idx + q.length), hit: true })
    cursor = idx + q.length
    idx = lowerLine.indexOf(lowerQ, cursor)
  }
  if (cursor < line.length) {
    segments.push({ text: line.slice(cursor), hit: false })
  }
  return segments
}

const fetchLogs = async () => {
  const container = selectedContainer.value || props.containers[0] || ''
  if (!props.clusterId || !props.namespace || !props.podName || !container) return
  const seq = ++logReqSeq
  loading.value = true
  errorState.value = null
  try {
    const res = await request<unknown>({
      url: '/api/v1/plugins/kubernetes/resources/pods/logs',
      method: 'get',
      params: {
        clusterId: props.clusterId,
        namespace: props.namespace,
        podName: props.podName,
        container,
        tailLines: tailLines.value,
        timestamps: showTimestamps.value
      },
      headers: { 'X-Silent-Error': '1' }
    })
    if (seq !== logReqSeq) return
    if (typeof res === 'string') {
      rawLogText.value = res
    } else if (typeof res === 'object' && res !== null) {
      const record = res as Record<string, unknown>
      rawLogText.value = String(record.logs ?? record.content ?? record.data ?? '')
    } else {
      rawLogText.value = ''
    }
    if (following.value) {
      await nextTick()
      if (logBoxRef.value) {
        logBoxRef.value.scrollTop = logBoxRef.value.scrollHeight
      }
    }
  } catch (err: unknown) {
    if (seq === logReqSeq) {
      errorState.value = classifyApiError(err)
    }
  } finally {
    if (seq === logReqSeq) {
      loading.value = false
    }
  }
}

const toggleFollow = () => {
  following.value = !following.value
  if (followTimer !== null) {
    clearInterval(followTimer)
    followTimer = null
  }
  if (following.value) {
    void fetchLogs()
    followTimer = setInterval(() => {
      if (!document.hidden && !loading.value) {
        void fetchLogs()
      }
    }, 3000)
  }
}

const copyLogs = async () => {
  if (!rawLogText.value) return
  try {
    await navigator.clipboard.writeText(rawLogText.value)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    // 忽略剪贴板限制
  }
}

const downloadLogs = () => {
  const link = document.createElement('a')
  link.href = `data:text/plain;charset=utf-8,${encodeURIComponent(rawLogText.value || '')}`
  link.download = `${props.podName}-${selectedContainer.value || 'container'}.log`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
}

watch(
  () => props.containers,
  (list) => {
    if (list.length > 0 && !list.includes(selectedContainer.value)) {
      selectedContainer.value = list[0]
      void fetchLogs()
    }
  },
  { immediate: true }
)

watch(
  () => [props.clusterId, props.namespace, props.podName],
  () => {
    rawLogText.value = ''
    errorState.value = null
    void fetchLogs()
  }
)

watch([selectedContainer, tailLines, showTimestamps], () => {
  void fetchLogs()
})

onMounted(() => {
  void fetchLogs()
})

onBeforeUnmount(() => {
  if (followTimer !== null) {
    clearInterval(followTimer)
    followTimer = null
  }
})
</script>
