<template>
  <div class="runner-container">
    <!-- 头部 -->
    <div class="page-header">
      <div class="page-title-group">
        <el-button :icon="Back" text @click="$router.push('/script-store/scripts')">返回列表</el-button>
        <div>
          <h2 class="page-title">{{ script?.name || '执行脚本' }}</h2>
          <p class="page-subtitle">{{ script?.description || '在线执行并实时查看输出与产物' }}</p>
        </div>
      </div>
      <div class="header-actions">
        <el-button :icon="Edit" @click="$router.push(`/script-store/scripts/${scriptId}/edit`)">编辑脚本</el-button>
        <el-button
          type="primary"
          :icon="VideoPlay"
          :loading="running || connecting" :disabled="uploadingParam.master_file"
          @click="startRun"
        >
          {{ running ? '执行中...' : '开始执行' }}
        </el-button>
        <el-button
          :icon="VideoPlay"
          :disabled="running || connecting || uploadingParam.master_file"
          title="使用 HTTP 同步通道快速执行（无需 WebSocket）"
          @click="startRunHTTP"
        >
          HTTP执行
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
      <!-- 左侧：参数与输入文件配置 -->
      <el-col :span="8">
        <el-card shadow="never">
          <template #header>
            <div class="card-header-flex">
              <span class="card-section-title">执行输入与参数</span>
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
              <!-- 文件/表格上传 -->
              <div v-if="p.type === 'file' && p.name === 'master_file' && isMasterScript" class="file-upload-block">
                <label class="master-choice">
                  {{ uploadedFileNames.master_file || '选择 Master 清单 CSV' }}
                  <input type="file" accept=".csv" :disabled="running || connecting || uploadingParam.master_file" @change="chooseMaster" />
                </label>
                <el-button v-if="paramValues.master_file" text :disabled="running || connecting" @click="clearUploadedFile('master_file')">移除</el-button>
                <div class="file-placeholder-text">单次加密提交 · 仅在执行时发送 · ≤ 512 KiB</div>
                <div v-if="!securePage" class="master-warning">当前连接为 HTTP，含密码清单建议通过 HTTPS 访问。</div>
              </div>
              <div v-else-if="p.type === 'file'" class="file-upload-block">
                <el-upload
                  action="#"
                  :auto-upload="false"
                  :show-file-list="false"
                  :on-change="(file: UploadFile) => handleFileUpload(p.name, file)"
                >
                  <el-button :icon="UploadFilled" size="small" :loading="uploadingParam[p.name]">
                    {{ paramValues[p.name] ? '重新上传' : '选择 Excel / CSV / 配置文件' }}
                  </el-button>
                </el-upload>
                <div v-if="uploadedFileNames[p.name]" class="uploaded-badge">
                  <el-tag size="small" type="success" closable @close="clearUploadedFile(p.name)">
                    📁 {{ uploadedFileNames[p.name] }}
                  </el-tag>
                </div>
                <div v-else class="file-placeholder-text">
                  支持 .xlsx, .xls, .csv, .json, .yaml 等格式
                </div>
              </div>

              <!-- 密码类型 -->
              <el-input
                v-else-if="isPasswordField(p)"
                v-model="paramValues[p.name]"
                type="password"
                show-password
                :placeholder="p.default ? `默认: ${p.default}` : `请输入 ${p.label || p.name}`"
              />

              <!-- 数字类型 -->
              <el-input-number
                v-else-if="p.type === 'number'"
                v-model="paramValues[p.name]"
                style="width: 100%"
              />

              <!-- 开关类型 -->
              <el-switch
                v-else-if="p.type === 'boolean'"
                v-model="paramValues[p.name]"
                active-text="开启"
                inactive-text="关闭"
              />

              <!-- 默认文本 -->
              <el-input
                v-else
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
              <span class="info-value">{{ formatTimeoutText(script?.timeout || 60) }}</span>
            </div>
            <div class="info-row">
              <span class="info-label">状态</span>
              <el-tag size="small" :type="script?.status === 'published' ? 'success' : 'info'">
                {{ script?.status === 'published' ? '已发布' : '草稿' }}
              </el-tag>
            </div>
          </div>
        </el-card>

        <!-- 最近执行状态 -->
        <el-card shadow="never" style="margin-top: 16px">
          <template #header>
            <div class="card-header-flex">
              <span class="card-section-title">本次状态</span>
              <el-tag
                v-if="running || lastStatus"
                :type="running ? 'primary' : lastStatus === 'success' ? 'success' : lastStatus === 'timeout' ? 'warning' : 'danger'"
                size="small"
              >
                <el-icon v-if="running" class="is-loading" style="margin-right: 4px"><Loading /></el-icon>
                {{ running ? '执行中...' : lastStatus === 'success' ? '成功' : lastStatus === 'timeout' ? '超时' : '失败' }}
              </el-tag>
            </div>
          </template>
          <div v-if="running" class="duration-box text-primary">
            <el-icon class="is-loading"><Loading /></el-icon>
            正在执行中，请稍候...
          </div>
          <div v-else-if="lastDuration > 0" class="duration-box">
            <el-icon><Timer /></el-icon>
            <el-tooltip :content="`${lastDuration} ms`" placement="top">
              <span>耗时：{{ formatDuration(lastDuration) }}</span>
            </el-tooltip>
          </div>
          <div v-else class="duration-box text-muted">尚未执行</div>
        </el-card>

        <!-- 📦 执行生成产物列表 -->
        <el-card v-if="artifacts.length > 0" shadow="never" style="margin-top: 16px" class="artifacts-card">
          <template #header>
            <div class="card-header-flex">
              <span class="card-section-title">📦 执行产物 ({{ artifacts.length }})</span>
              <el-button
                v-if="artifacts.length > 1"
                size="small"
                type="primary"
                plain
                @click="downloadAllZip"
              >
                📦 打包全部 (ZIP)
              </el-button>
            </div>
          </template>
          <div class="artifact-list">
            <div v-for="(art, idx) in artifacts" :key="idx" class="artifact-item">
              <div class="artifact-meta">
                <div class="artifact-name-row">
                  <span class="file-icon">{{ getFileIcon(art.ext) }}</span>
                  <span class="artifact-name" :title="art.filename">{{ art.filename }}</span>
                </div>
                <span class="artifact-size">{{ formatSize(art.size) }}</span>
              </div>
              <div class="artifact-actions">
                <el-button
                  v-if="canPreview(art.ext)"
                  type="success"
                  link
                  size="small"
                  @click="openPreview(art)"
                >
                  预览
                </el-button>
                <el-button
                  type="primary"
                  link
                  size="small"
                  @click="downloadArtifactFile(art)"
                >
                  下载
                </el-button>
              </div>
            </div>
          </div>
        </el-card>
      </el-col>

      <!-- 右侧：实时输出终端与交互输入 -->
      <el-col :span="16">
        <el-card shadow="never" class="terminal-card">
          <template #header>
            <div class="card-header-flex">
              <div class="terminal-title">
                <span class="dot red"></span>
                <span class="dot yellow"></span>
                <span class="dot green"></span>
                <span style="margin-left: 8px; font-size: 13px; font-weight: 500;">实时控制台与交互终端</span>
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

          <!-- 键盘交互输入栏（支持针对 input() / getpass() 实时响应） -->
          <div class="terminal-input-bar">
            <el-input
              v-model="stdinText"
              :disabled="!running"
              placeholder="在此输入响应内容 (如密码、IP、选项等)，按回车直接发送给 Python 进程..."
              @keyup.enter="sendStdin"
            >
              <template #prepend>
                <span style="font-family: monospace; font-weight: bold;">STDIN &gt;</span>
              </template>
              <template #append>
                <el-button :disabled="!running" type="primary" @click="sendStdin">发送</el-button>
              </template>
            </el-input>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 📊 通用全格式在线产物预览弹窗 (Excel / CSV / JSON / 图片 / 文本) -->
    <el-dialog
      v-model="previewVisible"
      :title="`📊 产物预览: ${previewItem?.filename || ''}`"
      width="80%"
      top="5vh"
      destroy-on-close
    >
      <div v-loading="previewLoading" class="preview-container">
        <!-- 1. Excel 多工作表预览 (xlsx / xls) -->
        <div v-if="excelSheets.length > 0">
          <div class="preview-table-header">
            <div class="header-left">
              <span>工作表：{{ activeSheetName }} (共 {{ currentSheetRows.length }} 行)</span>
            </div>
            <el-button size="small" type="primary" :icon="UploadFilled" @click="downloadArtifactFile(previewItem)">
              下载原始 Excel
            </el-button>
          </div>

          <el-tabs v-model="activeSheetName" type="card" @tab-change="onSheetTabChange">
            <el-tab-pane
              v-for="s in excelSheets"
              :key="s.name"
              :label="`${s.name} (${s.rows.length})`"
              :name="s.name"
            />
          </el-tabs>

          <el-table
            :data="currentSheetRows"
            border
            stripe
            height="460px"
            style="width: 100%"
            size="small"
          >
            <el-table-column
              v-for="col in currentSheetCols"
              :key="col"
              :prop="col"
              :label="col"
              min-width="120"
              show-overflow-tooltip
            />
          </el-table>
        </div>

        <!-- 2. CSV / 单表格数据视图 -->
        <div v-else-if="tableData.length > 0">
          <div class="preview-table-header">
            <span>共 {{ tableData.length }} 行数据</span>
            <el-button size="small" type="primary" @click="downloadArtifactFile(previewItem)">下载原始文件</el-button>
          </div>
          <el-table :data="tableData" border stripe height="460px" style="width: 100%" size="small">
            <el-table-column
              v-for="col in tableColumns"
              :key="col"
              :prop="col"
              :label="col"
              min-width="120"
              show-overflow-tooltip
            />
          </el-table>
        </div>

        <!-- 3. 图片视图 (png / jpg / svg) -->
        <div v-else-if="imageSrc" class="image-preview-box">
          <img :src="imageSrc" style="max-width: 100%; max-height: 520px; object-fit: contain;" />
        </div>

        <!-- 4. 纯文本 / JSON / 代码视图 -->
        <div v-else-if="textContent" class="text-preview-box">
          <pre>{{ textContent }}</pre>
        </div>

        <el-empty v-else description="暂无预览数据或空文件" />
      </div>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import nacl from 'tweetnacl'
import type { UploadFile } from 'element-plus'
import { ref, reactive, computed, onMounted, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Back, Edit, VideoPlay, CircleClose, Timer, UploadFilled } from '@element-plus/icons-vue'
import {
  getScript,
  getMasterKey,
  uploadInputFile,
  previewArtifact,
  getArtifactDownloadUrl,
  getAllArtifactsZipUrl,
  runScriptOnce,
} from '@/plugins/script-store/api'
import { getWebSocketUrl } from '@/utils/websocket'

const route = useRoute()

const scriptId = computed(() => route.params.id as string)

const script = ref<any>(null)
const params = ref<any[]>([])
const paramValues = reactive<Record<string, any>>({})
const uploadingParam = reactive<Record<string, boolean>>({})
const uploadedFileNames = reactive<Record<string, string>>({})

const running = ref(false)
const connecting = ref(false)
const outputLines = ref<{ type: string; content: string }[]>([])
const terminalRef = ref<HTMLElement>()
const lastStatus = ref('')
const lastDuration = ref(0)
const lastLogId = ref<number | null>(null)
const artifacts = ref<any[]>([])

const stdinText = ref('')

// 通用多格式预览状态
const previewVisible = ref(false)
const previewLoading = ref(false)
const previewItem = ref<any>(null)

// Excel 多 Sheet 结构
interface ExcelSheet {
  name: string
  cols: string[]
  rows: Record<string, any>[]
}
const excelSheets = ref<ExcelSheet[]>([])
const activeSheetName = ref('')

const currentSheetCols = computed(() => {
  const s = excelSheets.value.find(item => item.name === activeSheetName.value)
  return s ? s.cols : []
})
const currentSheetRows = computed(() => {
  const s = excelSheets.value.find(item => item.name === activeSheetName.value)
  return s ? s.rows : []
})

// 单表格与文本
const tableColumns = ref<string[]>([])
const tableData = ref<any[]>([])
const textContent = ref('')
const imageSrc = ref('')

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
          params.value.forEach((p: any) => {
            if (p.name === 'master_file' && p.type === 'file' && isMasterScript.value) return
            if (p.default !== undefined && p.default !== '') {
              paramValues[p.name] = p.default
            }
          })
        } catch {}
      }
    }
  } catch {
    ElMessage.error('加载脚本失败')
  }
}

const isMasterScript = computed(() => script.value?.content?.includes('def load_masters(') || script.value?.name?.includes('中间件数量统计'))
const securePage = window.location.protocol === 'https:'
function base64(bytes: Uint8Array) {
  let raw = ''
  for (let i = 0; i < bytes.length; i += 8192) raw += String.fromCharCode(...bytes.subarray(i, i + 8192))
  return btoa(raw)
}

async function chooseMaster(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  clearUploadedFile('master_file')
  if (!/\.csv$/i.test(file.name) || !file.size || file.size > 524288) {
    ElMessage.error('请选择非空 CSV，最大 512 KiB')
    return
  }
  uploadingParam.master_file = true
  try {
    const key: any = await getMasterKey(scriptId.value)
    const recipient = Uint8Array.from(atob(key.publicKey), c => c.charCodeAt(0))
    const client = nacl.box.keyPair()
    const nonce = nacl.randomBytes(nacl.box.nonceLength)
    const bytes = new Uint8Array(await file.arrayBuffer())
    try {
      const sealed = nacl.box(bytes, nonce, recipient, client.secretKey)
      paramValues.master_file = ['mw1', key.publicKey, base64(client.publicKey), base64(nonce), base64(sealed)].join(':')
      uploadedFileNames.master_file = file.name + ' · 已加密，15 分钟内执行'
    } finally {
      bytes.fill(0)
      client.secretKey.fill(0)
    }
  } catch (err: any) {
    ElMessage.error(err.message || '清单加密失败，请检查平台及脚本版本')
  } finally {
    uploadingParam.master_file = false
  }
}

function takeParams() {
  const values = { ...paramValues }
  if (values.master_file?.startsWith?.('mw1:')) clearUploadedFile('master_file')
  return values
}

// 处理输入文件上传
async function handleFileUpload(paramName: string, uploadFile: UploadFile) {
  if (!uploadFile?.raw) return
  uploadingParam[paramName] = true
  const formData = new FormData()
  formData.append('file', uploadFile.raw)
  formData.append('script_id', scriptId.value)

  try {
    const res: any = await uploadInputFile(formData)
    if (res) {
      paramValues[paramName] = res.absPath || res.savedPath
      uploadedFileNames[paramName] = res.filename || uploadFile.name
      ElMessage.success(`文件 ${uploadFile.name} 上传就绪`)
    }
  } catch (err: any) {
    ElMessage.error('上传文件失败: ' + (err.message || '网络错误'))
  } finally {
    uploadingParam[paramName] = false
  }
}

function clearUploadedFile(paramName: string) {
  paramValues[paramName] = ''
  delete uploadedFileNames[paramName]
}

// 通过 HTTP 同步接口快速执行脚本（免 WebSocket 通道）
async function startRunHTTP() {
  // 校验必填参数
  for (const p of params.value) {
    if (p.required && (paramValues[p.name] === undefined || paramValues[p.name] === '')) {
      ElMessage.warning(`请填写参数：${p.label || p.name}`)
      return
    }
  }

  outputLines.value = []
  artifacts.value = []
  lastStatus.value = ''
  lastDuration.value = 0
  lastLogId.value = null
  running.value = true
  connecting.value = false

  addLine('start', `🚀 开始通过 HTTP 任务通道执行脚本: ${script.value?.name || scriptId.value}...\n`)

  try {
    const res: any = await runScriptOnce(scriptId.value, takeParams())
    running.value = false
    if (res) {
      lastStatus.value = res.status || 'success'
      lastDuration.value = res.duration || 0
      if (res.logId) lastLogId.value = res.logId
      if (res.output) {
        addLine('stdout', res.output)
      }
      if (res.error) {
        addLine('error', res.error)
      }
      if (res.artifacts) {
        try {
          artifacts.value = typeof res.artifacts === 'string' ? JSON.parse(res.artifacts) : res.artifacts
        } catch {}
      }
      addLine('done', `\n🏁 [HTTP执行完毕] 耗时: ${res.duration || 0}s, 状态: ${res.status || '成功'}\n`)
      ElMessage.success('脚本执行完成')
    }
  } catch (err: any) {
    running.value = false
    lastStatus.value = 'failed'
    addLine('error', `❌ 脚本执行失败: ${err.message || '网络或接口异常'}\n`)
    ElMessage.error('执行失败: ' + (err.message || '未知错误'))
  }
}

// 开始执行（优先 WebSocket 实时流式执行，连接失败自动平滑无缝回退至 HTTP 快速通道）
function startRun() {
  // 校验必填参数
  for (const p of params.value) {
    if (p.required && (paramValues[p.name] === undefined || paramValues[p.name] === '')) {
      ElMessage.warning(`请填写参数：${p.label || p.name}`)
      return
    }
  }

  outputLines.value = []
  artifacts.value = []
  lastStatus.value = ''
  lastDuration.value = 0
  lastLogId.value = null
  connecting.value = true

  const wsURL = getWebSocketUrl(`/api/v1/plugins/script-store/scripts/${scriptId.value}/run/ws`)
  let hasReceivedStart = false

  try {
    ws = new WebSocket(wsURL)

    ws.onopen = () => {
      connecting.value = false
      running.value = true
      hasReceivedStart = true
      // 发送参数给后端
      ws!.send(JSON.stringify(takeParams()))
    }

    ws.onmessage = (event) => {
      try {
        const msg = JSON.parse(event.data)
        if (msg.type === 'end') {
          running.value = false
          lastStatus.value = msg.status
          lastDuration.value = msg.duration
          if (msg.logId) lastLogId.value = msg.logId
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
        } else if (msg.type === 'artifacts') {
          try {
            artifacts.value = typeof msg.content === 'string' ? JSON.parse(msg.content) : msg.content
          } catch {}
        }
      } catch {
        addLine('stdout', event.data)
      }
    }

    ws.onerror = async () => {
      connecting.value = false
      if (!hasReceivedStart) {
        if (ws) {
          try { ws.close() } catch {}
          ws = null
        }
        addLine('stderr', '⚠️ WebSocket 通道建立失败，正在自动无缝切换为 HTTP 任务通道执行...\n')
        await startRunHTTP()
      } else {
        running.value = false
        addLine('error', '⚠️ WebSocket 连接中断\n')
      }
    }

    ws.onclose = () => {
      connecting.value = false
      if (running.value && hasReceivedStart) {
        running.value = false
        if (!lastStatus.value) lastStatus.value = 'failed'
      }
    }
  } catch (e: any) {
    connecting.value = false
    addLine('stderr', '⚠️ 初始化 WebSocket 出现异常，正在自动无缝切换为 HTTP 任务通道执行...\n')
    startRunHTTP()
  }
}

// 终止脚本
function stopScript() {
  ws?.close()
  running.value = false
  addLine('error', '⚠️ 用户手动终止执行\n')
}

// 发送 Stdin 到后端 Python 进程
function sendStdin() {
  if (!ws || !running.value) return
  if (!stdinText.value) return

  const text = stdinText.value
  ws.send(JSON.stringify({ type: 'stdin', data: text + '\n' }))
  addLine('stdin', `⌨️ [输入] ${text}\n`)
  stdinText.value = ''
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

function formatTimeoutText(seconds: number) {
  if (!seconds || seconds <= 0) return '60 秒 (1分钟)'
  if (seconds < 60) return `${seconds} 秒`
  if (seconds < 3600) {
    const mins = Math.floor(seconds / 60)
    const secs = seconds % 60
    return secs > 0 ? `${seconds} 秒 (${mins}分${secs}秒)` : `${seconds} 秒 (${mins}分钟)`
  }
  const hours = Math.floor(seconds / 3600)
  const remMins = Math.floor((seconds % 3600) / 60)
  return remMins > 0 ? `${seconds} 秒 (${hours}小时${remMins}分)` : `${seconds} 秒 (${hours}小时)`
}

function formatDuration(ms: number) {
  if (!ms || ms <= 0) return '0 ms'
  if (ms < 1000) return `${ms} ms`
  const totalSecs = ms / 1000
  if (totalSecs < 60) return `${totalSecs.toFixed(1)} 秒`
  const mins = Math.floor(totalSecs / 60)
  const remSecs = Math.floor(totalSecs % 60)
  return `${mins} 分 ${remSecs} 秒`
}

// 下载产物
function downloadArtifactFile(art: any) {
  const logId = art?.logId || lastLogId.value || scriptId.value
  const url = art?.url || getArtifactDownloadUrl(logId, art.filename)
  window.open(url, '_blank')
}

// 通用多格式在线预览
async function openPreview(art: any) {
  previewItem.value = art
  previewVisible.value = true
  previewLoading.value = true
  excelSheets.value = []
  activeSheetName.value = ''
  tableColumns.value = []
  tableData.value = []
  textContent.value = ''
  imageSrc.value = ''

  try {
    const targetLogId = art.logId || lastLogId.value || scriptId.value
    const res: any = await previewArtifact(targetLogId, art.filename)
    if (res) {
      const ext = (art.ext || res.ext || '').toLowerCase()

      // 1. Excel 文件解析 (后端已自动解析所有工作表)
      if (res.sheets && res.sheets.length > 0) {
        excelSheets.value = res.sheets
        activeSheetName.value = res.sheets[0].name
      } else if (ext === '.xlsx' || ext === '.xls') {
        textContent.value = '⚠️ 未能解析 Excel 工作表结构（服务器 Python 环境缺少 openpyxl 解析库）。\n\n请在服务器执行安装: pip install openpyxl\n或者直接点击右上角「下载原始 Excel」按钮在本地打开查看。'
      }
      // 2. 图片预览 (.png, .jpg, .jpeg, .svg, .gif)
      else if (['.png', '.jpg', '.jpeg', '.gif', '.svg'].includes(ext)) {
        if (res.base64) {
          const mime = ext === '.svg' ? 'image/svg+xml' : `image/${ext.replace('.', '')}`
          imageSrc.value = `data:${mime};base64,${res.base64}`
        }
      }
      // 3. CSV / TSV 格式
      else if (ext === '.csv' || ext === '.tsv') {
        const text = res.content || (res.base64 ? atob(res.base64) : '')
        parseCSVText(text, ext === '.tsv' ? '\t' : ',')
      }
      // 4. JSON 格式
      else if (ext === '.json') {
        const text = res.content || (res.base64 ? atob(res.base64) : '')
        try {
          const parsed = JSON.parse(text)
          if (Array.isArray(parsed) && parsed.length > 0 && typeof parsed[0] === 'object') {
            tableColumns.value = Object.keys(parsed[0])
            tableData.value = parsed
          } else {
            textContent.value = JSON.stringify(parsed, null, 2)
          }
        } catch {
          textContent.value = text
        }
      }
      // 5. 纯文本 / 代码 / 日志
      else {
        textContent.value = res.content || (res.base64 ? atob(res.base64) : '')
      }
    }
  } catch (err: any) {
    ElMessage.error('加载预览失败: ' + (err.message || '文件读取错误'))
  } finally {
    previewLoading.value = false
  }
}

function onSheetTabChange(tabName: any) {
  activeSheetName.value = tabName
}

function parseCSVText(csvText: string, separator: string = ',') {
  const lines = csvText.trim().split('\n').map(l => l.trim()).filter(Boolean)
  if (lines.length === 0) return
  const headers = lines[0]!.split(separator).map(h => h.trim().replace(/^["']|["']$/g, ''))
  tableColumns.value = headers
  const rows = []
  for (let i = 1; i < lines.length; i++) {
    const cols = lines[i]!.split(separator).map(c => c.trim().replace(/^["']|["']$/g, ''))
    const rowObj: Record<string, string> = {}
    headers.forEach((h, idx) => {
      rowObj[h] = cols[idx] || ''
    })
    rows.push(rowObj)
  }
  tableData.value = rows
}

function formatSize(bytes: number) {
  if (!bytes) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return (bytes / Math.pow(k, i)).toFixed(2) + ' ' + sizes[i]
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

function isPasswordField(p: any): boolean {
  if (p.type === 'password') return true
  const lowerName = (p.name || '').toLowerCase()
  const lowerLabel = (p.label || '').toLowerCase()
  return lowerName.includes('password') || lowerName.includes('pwd') || lowerName.includes('secret') || lowerName.includes('token') ||
         lowerLabel.includes('密码') || lowerLabel.includes('密钥') || lowerLabel.includes('口令') || lowerLabel.includes('token')
}

function getFileIcon(ext: string) {
  ext = (ext || '').toLowerCase()
  if (ext === '.xlsx' || ext === '.xls') return '📊'
  if (ext === '.csv' || ext === '.tsv') return '📄'
  if (ext === '.json' || ext === '.jsonl') return '📋'
  if (['.png', '.jpg', '.jpeg', '.svg', '.gif'].includes(ext)) return '🖼️'
  if (['.zip', '.tar', '.gz', '.rar', '.7z'].includes(ext)) return '📦'
  if (['.yaml', '.yml', '.xml', '.ini', '.conf'].includes(ext)) return '⚙️'
  if (['.py', '.sh', '.bash', '.ps1'].includes(ext)) return '🐍'
  return '📝'
}

function canPreview(ext: string) {
  ext = (ext || '').toLowerCase()
  return ['.xlsx', '.xls', '.csv', '.tsv', '.json', '.txt', '.log', '.png', '.jpg', '.jpeg', '.svg', '.gif', '.yaml', '.yml', '.xml', '.ini', '.py', '.sh', '.md'].includes(ext)
}

function downloadAllZip() {
  const logId = lastLogId.value || scriptId.value
  window.open(getAllArtifactsZipUrl(logId), '_blank')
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

.master-choice { position: relative; cursor: pointer; border: 1px solid var(--el-border-color); border-radius: 6px; padding: 6px 10px; overflow-wrap: anywhere; }
.master-choice input { position: absolute; inset: 0; width: 100%; opacity: 0; cursor: pointer; }
.master-choice:focus-within { outline: 2px solid var(--el-color-primary); }
.master-warning { color: #92400e; font-size: 12px; }
.file-upload-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
}

.uploaded-badge {
  margin-top: 4px;
}

.file-placeholder-text {
  font-size: 12px;
  color: var(--el-text-color-placeholder);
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

.artifacts-card {
  border: 1px solid var(--el-color-primary-light-8);
}

.artifact-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.artifact-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 10px;
  background: var(--el-fill-color-light);
  border-radius: 6px;
}

.artifact-meta {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  max-width: 60%;
}

.artifact-name-row {
  display: flex;
  align-items: center;
  gap: 6px;
  overflow: hidden;
}

.file-icon {
  font-size: 14px;
  flex-shrink: 0;
}

.artifact-name {
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.artifact-size {
  font-size: 11px;
  color: var(--el-text-color-secondary);
}

.artifact-actions {
  display: flex;
  gap: 6px;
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
  height: 480px;
  overflow-y: auto;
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
.terminal-line.stdin { color: #f5c2e7; font-weight: bold; }

.terminal-input-bar {
  padding: 10px 14px;
  background: #11111b;
  border-top: 1px solid #313244;
}

.preview-container {
  min-height: 240px;
}

.preview-table-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

.image-preview-box {
  display: flex;
  justify-content: center;
  align-items: center;
  padding: 16px;
  background: #FAFAFA;
  border-radius: 6px;
}

.text-preview-box {
  background: #181825;
  color: #cdd6f4;
  padding: 16px;
  border-radius: 6px;
  max-height: 500px;
  overflow-y: auto;
  font-family: monospace;
}
</style>