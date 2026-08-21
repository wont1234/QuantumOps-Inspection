<template>
  <div class="runner-container">
    <!-- 头部 -->
    <div class="page-header">
      <div class="page-title-group">
        <el-button :icon="Back" text @click="$router.push('/script-store/scripts')">返回列表</el-button>
        <div>
          <h2 class="page-title">{{ script?.name || '执行脚本' }}</h2>
          <p class="page-subtitle">{{ script?.description || '在线执行并实时查看输出' }}</p>
        </div>
      </div>
      <div class="header-actions">
        <el-button :icon="Edit" @click="$router.push(`/script-store/scripts/${scriptId}/edit`)">编辑脚本</el-button>
        <el-button
          type="primary"
          :icon="VideoPlay"
          :loading="running || connecting"
          @click="startRun"
        >
          {{ running ? '执行中...' : '开始执行' }}
        </el-button>
        <el-button
          v-if="running"
          type="danger"
          :icon="CircleClose"
          @click="stopScript"
        >
          终止
        </el-button>
      </div>
    </div>

    <el-row :gutter="20">
      <!-- 左侧：参数输入表单 -->
      <el-col :span="8">
        <el-card shadow="never">
          <template #header>
            <div class="card-header-flex">
              <span class="card-section-title">执行参数</span>
              <el-tag size="small" :type="categoryType(script?.category || '')">
                {{ categoryLabel(script?.category || '') }}
              </el-tag>
            </div>
          </template>

          <el-empty
            v-if="params.length === 0"
            description="该脚本无需外部输入参数，直接点击「开始执行」"
            :image-size="40"
          />

          <el-form v-else label-position="top">
            <el-form-item
              v-for="p in params"
              :key="p.name"
              :label="p.label || p.name"
              :required="p.required"
            >
              <el-input
                v-model="paramValues[p.name]"
                :placeholder="p.default ? `默认: ${p.default}` : `请输入 ${p.label || p.name}`"
              />
            </el-form-item>
          </el-form>

          <!-- 脚本基本信息 -->
          <div class="script-info-box">
            <div class="info-row">
              <span class="info-label">版本</span>
              <span class="info-value">v{{ script?.version || '1.0.0' }}</span>
            </div>
            <div class="info-row">
              <span class="info-label">超时时间</span>
              <span class="info-value">{{ script?.timeout || 60 }} 秒</span>
            </div>
            <div class="info-row">
              <span class="info-label">状态</span>
              <el-tag size="small" :type="script?.status === 'published' ? 'success' : 'info'">
                {{ script?.status === 'published' ? '已发布' : '草稿' }}
              </el-tag>
            </div>
          </div>
        </el-card>

        <!-- 最近执行记录 -->
        <el-card shadow="never" style="margin-top: 16px">
          <template #header>
            <div class="card-header-flex">
              <span class="card-section-title">本次状态</span>
              <el-tag
                v-if="lastStatus"
                :type="lastStatus === 'success' ? 'success' : lastStatus === 'timeout' ? 'warning' : 'danger'"
                size="small"
              >
                {{ lastStatus === 'success' ? '成功' : lastStatus === 'timeout' ? '超时' : '失败' }}
              </el-tag>
            </div>
          </template>
          <div v-if="lastDuration > 0" class="duration-box">
            <el-icon><Timer /></el-icon>
            耗时：{{ lastDuration }} ms
          </div>
          <div v-else class="duration-box text-muted">尚未执行或正在执行中</div>
        </el-card>
      </el-col>

      <!-- 右侧：实时输出终端 -->
      <el-col :span="16">
        <el-card shadow="never" class="terminal-card">
          <template #header>
            <div class="card-header-flex">
              <div class="terminal-title">
                <span class="dot red"></span>
                <span class="dot yellow"></span>
                <span class="dot green"></span>
                <span style="margin-left: 8px; font-size: 13px; font-weight: 500;">实时控制台输出</span>
              </div>
              <div class="terminal-actions">
                <el-button link size="small" @click="outputLines = []">清屏</el-button>
                <el-button link size="small" @click="copyOutput">复制输出</el-button>
              </div>
            </div>
          </template>

          <div ref="terminalRef" class="terminal-body">
            <div v-if="outputLines.length === 0 && !connecting" class="terminal-placeholder">
              等待执行... 点击上方「开始执行」按钮启动脚本
            </div>
            <div v-if="connecting" class="terminal-line connecting">
              ⏳ 正在建立 WebSocket 连接...
            </div>
            <div
              v-for="(line, idx) in outputLines"
              :key="idx"
              class="terminal-line"
              :class="line.type"
            >{{ line.content }}</div>
          </div>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Back, Edit, VideoPlay, CircleClose, Timer } from '@element-plus/icons-vue'
import { getScript } from '@/plugins/script-store/api'

const route = useRoute()
const router = useRouter()

const scriptId = computed(() => route.params.id as string)

const script = ref<any>(null)
const params = ref<any[]>([])
const paramValues = reactive<Record<string, string>>({})

const running = ref(false)
const connecting = ref(false)
const outputLines = ref<{ type: string; content: string }[]>([])
const terminalRef = ref<HTMLElement>()
const lastStatus = ref('')
const lastDuration = ref(0)

let ws: WebSocket | null = null

// 加载脚本信息
async function loadScript() {
  try {
    const s: any = await getScript(scriptId.value)
    if (s) {
      script.value = s
      if (script.value.parameters) {
        try {
          params.value = JSON.parse(script.value.parameters)
          // 填入默认值
          params.value.forEach((p: any) => {
            if (p.default) paramValues[p.name] = p.default
          })
        } catch {}
      }
    }
  } catch {
    ElMessage.error('加载脚本失败')
  }
}

// 开始执行
function startRun() {
  // 校验必填参数
  for (const p of params.value) {
    if (p.required && !paramValues[p.name]) {
      ElMessage.warning(`请填写参数：${p.label || p.name}`)
      return
    }
  }

  outputLines.value = []
  lastStatus.value = ''
  lastDuration.value = 0
  connecting.value = true

  // 构造 WebSocket URL（使用当前 host，带上 token）
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const token = localStorage.getItem('token') || ''
  const wsURL = `${proto}//${window.location.host}/api/v1/plugins/script-store/scripts/${scriptId.value}/run/ws?token=${token}`

  ws = new WebSocket(wsURL)

  ws.onopen = () => {
    connecting.value = false
    running.value = true
    // 发送参数给后端
    ws!.send(JSON.stringify(paramValues))
  }

  ws.onmessage = (event) => {
    try {
      const msg = JSON.parse(event.data)
      if (msg.type === 'end') {
        running.value = false
        lastStatus.value = msg.status
        lastDuration.value = msg.duration
        ws?.close()
        ws = null
      } else if (msg.type === 'start') {
        addLine('start', msg.content)
      } else if (msg.type === 'stdout') {
        addLine('stdout', msg.content)
      } else if (msg.type === 'stderr') {
        addLine('stderr', msg.content)
      } else if (msg.type === 'error') {
        addLine('error', msg.content)
      } else if (msg.type === 'done') {
        addLine('done', msg.content)
      }
    } catch {
      addLine('stdout', event.data)
    }
  }

  ws.onerror = () => {
    connecting.value = false
    running.value = false
    addLine('error', 'WebSocket 连接失败，请检查网络或联系管理员')
  }

  ws.onclose = () => {
    connecting.value = false
    if (running.value) {
      running.value = false
      if (!lastStatus.value) lastStatus.value = 'failed'
    }
  }
}

// 停止脚本
function stopScript() {
  ws?.close()
  running.value = false
  addLine('error', '⚠️ 用户手动终止执行\n')
}

function addLine(type: string, content: string) {
  outputLines.value.push({ type, content })
  nextTick(() => {
    if (terminalRef.value) {
      terminalRef.value.scrollTop = terminalRef.value.scrollHeight
    }
  })
}

function copyOutput() {
  const text = outputLines.value.map(l => l.content).join('')
  navigator.clipboard.writeText(text).then(() => ElMessage.success('已复制到剪贴板'))
}

function categoryLabel(cat: string) {
  const map: Record<string, string> = { inspection: '巡检', ops: '运维', custom: '自定义' }
  return map[cat] || cat
}

function categoryType(cat: string): 'primary' | 'success' | 'warning' | 'danger' | 'info' {
  const map: Record<string, 'primary' | 'success' | 'warning' | 'danger' | 'info'> = {
    inspection: 'primary', ops: 'warning', custom: 'info',
  }
  return map[cat] || 'info'
}

onMounted(loadScript)
</script>

<style scoped>
.runner-container {
  padding: 24px;
  min-height: 100%;
}

.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 20px;
}

.page-title-group {
  display: flex;
  align-items: center;
  gap: 14px;
}

.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

.header-actions {
  display: flex;
  gap: 10px;
}

.card-header-flex {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.card-section-title {
  font-weight: 600;
  font-size: 14px;
  color: var(--el-text-color-primary);
}

.script-info-box {
  background: var(--el-fill-color-light);
  border-radius: 6px;
  padding: 12px;
  margin-top: 16px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.info-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 13px;
}

.info-label {
  color: var(--el-text-color-secondary);
}

.info-value {
  font-weight: 500;
  color: var(--el-text-color-primary);
}

.duration-box {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--el-text-color-primary);
}

.text-muted {
  color: var(--el-text-color-placeholder);
}

.terminal-card :deep(.el-card__body) {
  padding: 0;
}

.terminal-title {
  display: flex;
  align-items: center;
}

.dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  margin-right: 5px;
}

.dot.red { background: #ff5f56; }
.dot.yellow { background: #ffbd2e; }
.dot.green { background: #27c93f; }

.terminal-body {
  background: #181825;
  color: #cdd6f4;
  font-family: 'Fira Code', 'Cascadia Code', Consolas, Monaco, monospace;
  font-size: 13px;
  line-height: 1.6;
  padding: 16px;
  height: 520px;
  overflow-y: auto;
  border-radius: 0 0 8px 8px;
}

.terminal-placeholder {
  color: #6c7086;
  font-style: italic;
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
}

.terminal-line {
  white-space: pre-wrap;
  word-break: break-all;
}

.terminal-line.start { color: #89b4fa; }
.terminal-line.stdout { color: #a6e3a1; }
.terminal-line.stderr { color: #fab387; }
.terminal-line.error { color: #f38ba8; }
.terminal-line.done { color: #94e2d5; font-weight: bold; }
.terminal-line.connecting { color: #f9e2af; }
</style>