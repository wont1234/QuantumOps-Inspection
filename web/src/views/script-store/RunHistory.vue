<template>
  <div class="history-container">
    <div class="page-header">
      <div class="page-title-group">
        <div class="page-title-icon">
          <el-icon><Notebook /></el-icon>
        </div>
        <div>
          <h2 class="page-title">执行历史</h2>
          <p class="page-subtitle">查看 Python 脚本的历史执行记录、控制台输出与生成产物</p>
        </div>
      </div>
      <el-button :icon="Refresh" @click="fetchLogs">刷新</el-button>
    </div>

    <!-- 筛选工具栏 -->
    <div class="filter-bar">
      <el-input
        v-model="searchKeyword"
        placeholder="搜索脚本名称..."
        clearable
        :prefix-icon="Search"
        style="width: 240px"
        @keyup.enter="fetchLogs"
        @clear="fetchLogs"
      />
      <el-select
        v-model="filterStatus"
        placeholder="执行状态"
        clearable
        style="width: 140px"
        @change="fetchLogs"
      >
        <el-option label="成功" value="success" />
        <el-option label="失败" value="failed" />
        <el-option label="超时" value="timeout" />
        <el-option label="执行中" value="running" />
      </el-select>
      <el-button type="primary" :icon="Search" @click="fetchLogs">查询</el-button>
    </div>

    <!-- 历史记录表格 -->
    <el-card shadow="never">
      <el-table v-loading="loading" :data="logs" style="width: 100%">
        <el-table-column prop="id" label="ID" width="70" />
        <el-table-column prop="scriptName" label="脚本名称" min-width="160">
          <template #default="{ row }">
            <span class="script-link" @click="$router.push(`/script-store/scripts/${row.scriptId}/run`)">
              {{ row.scriptName }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="执行状态" width="110">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">
              {{ statusLabel(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="执行产物" width="130">
          <template #default="{ row }">
            <el-tag v-if="parseArtifacts(row.artifacts).length > 0" size="small" type="success">
              📦 {{ parseArtifacts(row.artifacts).length }} 个文件
            </el-tag>
            <span v-else class="text-muted" style="font-size: 12px">无</span>
          </template>
        </el-table-column>
        <el-table-column prop="exitCode" label="退出码" width="90">
          <template #default="{ row }">
            <el-tag size="small" :type="row.exitCode === 0 ? 'success' : 'danger'" effect="plain">
              {{ row.exitCode }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="duration" label="耗时" width="110">
          <template #default="{ row }">
            {{ row.duration }} ms
          </template>
        </el-table-column>
        <el-table-column prop="createdAt" label="执行时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.createdAt) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="160" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="viewOutput(row)">
              详情 / 产物
            </el-button>
            <el-button
              link
              type="primary"
              size="small"
              @click="$router.push(`/script-store/scripts/${row.scriptId}/run`)"
            >
              重跑
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页 -->
      <div v-if="total > 0" class="pagination-wrapper">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :page-sizes="[15, 30, 50]"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @current-change="fetchLogs"
          @size-change="fetchLogs"
        />
      </div>
    </el-card>

    <!-- 输出日志详情与产物弹窗 -->
    <el-dialog
      v-model="dialogVisible"
      :title="`执行详情 - ${currentLog?.scriptName || ''} (#${currentLog?.id || ''})`"
      width="75%"
      top="6vh"
    >
      <div class="log-detail-header">
        <div class="log-meta-tag">
          状态：<el-tag :type="statusType(currentLog?.status)" size="small">{{ statusLabel(currentLog?.status) }}</el-tag>
        </div>
        <div class="log-meta-tag">耗时：{{ currentLog?.duration || 0 }} ms</div>
        <div class="log-meta-tag">退出码：{{ currentLog?.exitCode }}</div>
        <div class="log-meta-tag">时间：{{ formatTime(currentLog?.createdAt) }}</div>
      </div>

      <!-- 产物列表 -->
      <div v-if="currentArtifacts.length > 0" class="dialog-artifacts-box">
        <div class="dialog-artifacts-title-row">
          <span class="dialog-artifacts-title">📦 本次执行生成的产物文件 ({{ currentArtifacts.length }})：</span>
          <el-button
            v-if="currentArtifacts.length > 1"
            size="small"
            type="primary"
            plain
            @click="downloadAllZip"
          >
            📦 打包下载全部 (ZIP)
          </el-button>
        </div>
        <div class="dialog-artifacts-list">
          <div v-for="(art, idx) in currentArtifacts" :key="idx" class="dialog-artifact-item">
            <div class="artifact-title-wrapper">
              <span class="file-icon">{{ getFileIcon(art.ext) }}</span>
              <span class="dialog-artifact-name">{{ art.filename }}</span>
              <span class="dialog-artifact-size">({{ formatSize(art.size) }})</span>
            </div>
            <div class="dialog-artifact-btns">
              <el-button
                v-if="canPreview(art.ext)"
                size="small"
                type="success"
                link
                @click="openPreview(art)"
              >
                预览
              </el-button>
              <el-button
                size="small"
                type="primary"
                link
                @click="downloadArtifact(art)"
              >
                下载
              </el-button>
            </div>
          </div>
        </div>
      </div>

      <div class="log-terminal">
        <pre>{{ currentLog?.output || '（无输出内容）' }}</pre>
      </div>
      <template #footer>
        <el-button @click="copyLog">复制日志</el-button>
        <el-button type="primary" @click="dialogVisible = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- 📊 通用全格式在线产物预览弹窗 -->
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
            <span>工作表：{{ activeSheetName }} (共 {{ currentSheetRows.length }} 行)</span>
            <el-button size="small" type="primary" @click="downloadArtifact(previewItem)">下载原始 Excel</el-button>
          </div>

          <el-tabs v-model="activeSheetName" type="card">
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
            <el-button size="small" type="primary" @click="downloadArtifact(previewItem)">下载原始文件</el-button>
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

        <!-- 3. 图片视图 -->
        <div v-else-if="imageSrc" class="image-preview-box">
          <img :src="imageSrc" style="max-width: 100%; max-height: 520px; object-fit: contain;" />
        </div>

        <!-- 4. 纯文本 / JSON -->
        <div v-else-if="textContent" class="text-preview-box">
          <pre>{{ textContent }}</pre>
        </div>

        <el-empty v-else description="暂无预览数据" />
      </div>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { Notebook, Search, Refresh } from '@element-plus/icons-vue'
import {
  getAllRunLogs,
  getRunLogDetail,
  previewArtifact,
  getArtifactDownloadUrl,
  getAllArtifactsZipUrl,
} from '@/plugins/script-store/api'

const loading = ref(false)
const logs = ref<any[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(15)
const searchKeyword = ref('')
const filterStatus = ref('')

const dialogVisible = ref(false)
const currentLog = ref<any>(null)

// 预览状态
const previewVisible = ref(false)
const previewLoading = ref(false)
const previewItem = ref<any>(null)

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

const tableColumns = ref<string[]>([])
const tableData = ref<any[]>([])
const textContent = ref('')
const imageSrc = ref('')

const currentArtifacts = computed(() => {
  if (!currentLog.value?.artifacts) return []
  return parseArtifacts(currentLog.value.artifacts)
})

function parseArtifacts(artStr: string) {
  if (!artStr) return []
  try {
    const list = typeof artStr === 'string' ? JSON.parse(artStr) : artStr
    return Array.isArray(list) ? list : []
  } catch {
    return []
  }
}

async function fetchLogs() {
  loading.value = true
  try {
    const res: any = await getAllRunLogs({
      page: page.value,
      pageSize: pageSize.value,
      keyword: searchKeyword.value || undefined,
      status: filterStatus.value || undefined,
    })
    logs.value = res?.list || []
    total.value = res?.total || 0
  } catch (e) {
    ElMessage.error('加载执行历史失败')
  } finally {
    loading.value = false
  }
}

async function viewOutput(row: any) {
  try {
    const res: any = await getRunLogDetail(row.id)
    currentLog.value = res || row
    dialogVisible.value = true
  } catch {
    currentLog.value = row
    dialogVisible.value = true
  }
}

function copyLog() {
  if (currentLog.value?.output) {
    navigator.clipboard.writeText(currentLog.value.output).then(() => ElMessage.success('已复制到剪贴板'))
  }
}

function downloadArtifact(art: any) {
  const logId = currentLog.value?.id || art.logId
  if (!logId) return
  const url = art.url || getArtifactDownloadUrl(logId, art.filename)
  window.open(url, '_blank')
}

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
    const logId = currentLog.value?.id || art.logId
    if (logId) {
      const res: any = await previewArtifact(logId, art.filename)
      if (res) {
        const ext = (art.ext || res.ext || '').toLowerCase()

        // 1. Excel 多工作表解析 (后端已自动解析)
        if (res.sheets && res.sheets.length > 0) {
          excelSheets.value = res.sheets
          activeSheetName.value = res.sheets[0].name
        }
        // 2. 图片
        else if (['.png', '.jpg', '.jpeg', '.gif', '.svg'].includes(ext)) {
          if (res.base64) {
            const mime = ext === '.svg' ? 'image/svg+xml' : `image/${ext.replace('.', '')}`
            imageSrc.value = `data:${mime};base64,${res.base64}`
          }
        }
        // 3. CSV
        else if (ext === '.csv' || ext === '.tsv') {
          const text = res.content || (res.base64 ? atob(res.base64) : '')
          parseCSVText(text, ext === '.tsv' ? '\t' : ',')
        }
        // 4. JSON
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
        // 5. 纯文本
        else {
          textContent.value = res.content || (res.base64 ? atob(res.base64) : '')
        }
      }
    }
  } catch (err: any) {
    ElMessage.error('加载预览失败: ' + (err.message || '文件读取错误'))
  } finally {
    previewLoading.value = false
  }
}

function parseCSVText(csvText: string, separator: string = ',') {
  const lines = csvText.trim().split('\n').map(l => l.trim()).filter(Boolean)
  if (lines.length === 0) return
  const headers = lines[0].split(separator).map(h => h.trim().replace(/^["']|["']$/g, ''))
  tableColumns.value = headers
  const rows = []
  for (let i = 1; i < lines.length; i++) {
    const cols = lines[i].split(separator).map(c => c.trim().replace(/^["']|["']$/g, ''))
    const rowObj: Record<string, string> = {}
    headers.forEach((h, idx) => {
      rowObj[h] = cols[idx] || ''
    })
    rows.push(rowObj)
  }
  tableData.value = rows
}

function statusType(status: string) {
  const map: Record<string, 'success' | 'danger' | 'warning' | 'info'> = {
    success: 'success',
    failed: 'danger',
    timeout: 'warning',
    running: 'info',
  }
  return map[status] || 'info'
}

function statusLabel(status: string) {
  const map: Record<string, string> = {
    success: '成功',
    failed: '失败',
    timeout: '超时',
    running: '执行中',
  }
  return map[status] || status
}

function formatTime(isoStr: string) {
  if (!isoStr) return '-'
  const d = new Date(isoStr)
  return d.toLocaleString('zh-CN', { hour12: false })
}

function formatSize(bytes: number) {
  if (!bytes) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return (bytes / Math.pow(k, i)).toFixed(2) + ' ' + sizes[i]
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
  if (!currentLog.value?.id) return
  window.open(getAllArtifactsZipUrl(currentLog.value.id), '_blank')
}

onMounted(fetchLogs)
</script>

<style scoped>
.history-container {
  padding: 24px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}

.page-title-group {
  display: flex;
  align-items: center;
  gap: 12px;
}

.page-title-icon {
  width: 40px;
  height: 40px;
  border-radius: 8px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 20px;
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

.filter-bar {
  display: flex;
  gap: 12px;
  margin-bottom: 16px;
}

.script-link {
  color: var(--el-color-primary);
  cursor: pointer;
  font-weight: 500;
}
.script-link:hover {
  text-decoration: underline;
}

.pagination-wrapper {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}

.log-detail-header {
  display: flex;
  gap: 20px;
  padding: 12px 16px;
  background: var(--el-fill-color-light);
  border-radius: 6px;
  margin-bottom: 16px;
  font-size: 13px;
}

.dialog-artifacts-box {
  background: var(--el-color-success-light-9);
  border: 1px solid var(--el-color-success-light-5);
  border-radius: 6px;
  padding: 12px 16px;
  margin-bottom: 16px;
}

.dialog-artifacts-title-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
}

.dialog-artifacts-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--el-color-success);
}

.dialog-artifacts-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dialog-artifact-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 13px;
  padding: 4px 0;
}

.artifact-title-wrapper {
  display: flex;
  align-items: center;
  gap: 6px;
}

.dialog-artifact-name {
  font-weight: 500;
}

.dialog-artifact-size {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.dialog-artifact-btns {
  display: flex;
  gap: 8px;
}

.log-terminal {
  background: #181825;
  color: #cdd6f4;
  font-family: 'Fira Code', 'Cascadia Code', Consolas, Monaco, monospace;
  font-size: 13px;
  line-height: 1.6;
  padding: 16px;
  border-radius: 6px;
  max-height: 400px;
  overflow-y: auto;
}

.log-terminal pre {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-all;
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
  background: #f8fafc;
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