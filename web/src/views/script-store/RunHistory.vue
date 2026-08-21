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
        <div class="dialog-artifacts-title">📦 本次执行生成的产物文件：</div>
        <div class="dialog-artifacts-list">
          <div v-for="(art, idx) in currentArtifacts" :key="idx" class="dialog-artifact-item">
            <span class="dialog-artifact-name">📄 {{ art.filename }} ({{ formatSize(art.size) }})</span>
            <div class="dialog-artifact-btns">
              <el-button
                v-if="['.xlsx', '.xls', '.csv', '.json', '.txt', '.log'].includes(art.ext)"
                size="small"
                type="success"
                link
                @click="openPreview(art)"
              >
                预览表格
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

    <!-- 在线表格/数据预览弹窗 -->
    <el-dialog
      v-model="previewVisible"
      :title="`📊 产物预览: ${previewItem?.filename || ''}`"
      width="75%"
      destroy-on-close
    >
      <div v-loading="previewLoading" class="preview-container">
        <!-- 表格视图 -->
        <div v-if="tableData.length > 0">
          <div class="preview-table-header">
            <span>共 {{ tableData.length }} 行数据</span>
            <el-button size="small" type="primary" @click="downloadArtifact(previewItem)">下载原始文件</el-button>
          </div>
          <el-table :data="tableData" border stripe height="460px" style="width: 100%">
            <el-table-column
              v-for="col in tableColumns"
              :key="col"
              :prop="col"
              :label="col"
              show-overflow-tooltip
            />
          </el-table>
        </div>

        <!-- 文本视图 -->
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
const tableColumns = ref<string[]>([])
const tableData = ref<any[]>([])
const textContent = ref('')

const currentArtifacts = computed(() => {
  return parseArtifacts(currentLog.value?.artifacts)
})

function parseArtifacts(artifactsStr: any) {
  if (!artifactsStr) return []
  if (Array.isArray(artifactsStr)) return artifactsStr
  try {
    return JSON.parse(artifactsStr)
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
      keyword: searchKeyword.value,
      status: filterStatus.value,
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
  if (!currentLog.value?.id) return
  const url = art.url || getArtifactDownloadUrl(currentLog.value.id, art.filename)
  window.open(url, '_blank')
}

async function openPreview(art: any) {
  previewItem.value = art
  previewVisible.value = true
  previewLoading.value = true
  tableColumns.value = []
  tableData.value = []
  textContent.value = ''

  try {
    if (currentLog.value?.id) {
      const res: any = await previewArtifact(currentLog.value.id, art.filename)
      if (res && res.content) {
        const ext = (art.ext || '').toLowerCase()
        if (ext === '.csv') {
          parseCSV(res.content)
        } else if (ext === '.json') {
          try {
            const parsed = JSON.parse(res.content)
            if (Array.isArray(parsed) && parsed.length > 0 && typeof parsed[0] === 'object') {
              tableColumns.value = Object.keys(parsed[0])
              tableData.value = parsed
            } else {
              textContent.value = JSON.stringify(parsed, null, 2)
            }
          } catch {
            textContent.value = res.content
          }
        } else {
          textContent.value = res.content
        }
      }
    }
  } catch (err: any) {
    ElMessage.error('加载预览失败: ' + (err.message || '文件读取错误'))
  } finally {
    previewLoading.value = false
  }
}

function parseCSV(csvText: string) {
  const lines = csvText.trim().split('\n').map(l => l.trim()).filter(Boolean)
  if (lines.length === 0) return
  const headers = lines[0].split(',').map(h => h.trim().replace(/^["']|["']$/g, ''))
  tableColumns.value = headers
  const rows = []
  for (let i = 1; i < lines.length; i++) {
    const cols = lines[i].split(',').map(c => c.trim().replace(/^["']|["']$/g, ''))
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

function statusType(s: string) {
  const map: Record<string, 'success' | 'danger' | 'warning' | 'info'> = {
    success: 'success', failed: 'danger', timeout: 'warning', running: 'info',
  }
  return map[s] || 'info'
}

function statusLabel(s: string) {
  const map: Record<string, string> = {
    success: '成功', failed: '失败', timeout: '超时', running: '执行中',
  }
  return map[s] || s
}

function formatTime(t: string) {
  if (!t) return ''
  return t.replace('T', ' ').substring(0, 19)
}

onMounted(fetchLogs)
</script>

<style scoped>
.history-container {
  padding: 24px;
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

.page-title-icon {
  width: 44px;
  height: 44px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  border-radius: 10px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 22px;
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
  margin-bottom: 20px;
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
  margin-bottom: 14px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

.dialog-artifacts-box {
  background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
  padding: 12px;
  margin-bottom: 14px;
}

.dialog-artifacts-title {
  font-size: 13px;
  font-weight: 600;
  margin-bottom: 8px;
  color: var(--el-text-color-primary);
}

.dialog-artifacts-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.dialog-artifact-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 13px;
}

.dialog-artifact-name {
  color: var(--el-text-color-regular);
}

.dialog-artifact-btns {
  display: flex;
  gap: 8px;
}

.log-terminal {
  background: #181825;
  color: #cdd6f4;
  font-family: 'Fira Code', Consolas, monospace;
  font-size: 13px;
  line-height: 1.6;
  border-radius: 8px;
  padding: 16px;
  max-height: 400px;
  overflow-y: auto;
}

.log-terminal pre {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-all;
}

.preview-container {
  min-height: 200px;
}

.preview-table-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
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