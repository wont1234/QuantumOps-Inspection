<template>
  <div class="history-container">
    <div class="page-header">
      <div class="page-title-group">
        <div class="page-title-icon">
          <el-icon><Notebook /></el-icon>
        </div>
        <div>
          <h2 class="page-title">执行历史</h2>
          <p class="page-subtitle">查看 Python 脚本的历史执行记录与控制台输出详情</p>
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
        <el-table-column label="操作" width="130" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="viewOutput(row)">
              查看输出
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

    <!-- 输出日志详情弹窗 -->
    <el-dialog
      v-model="dialogVisible"
      :title="`执行日志 - ${currentLog?.scriptName || ''} (#${currentLog?.id || ''})`"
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
      <div class="log-terminal">
        <pre>{{ currentLog?.output || '（无输出内容）' }}</pre>
      </div>
      <template #footer>
        <el-button @click="copyLog">复制日志</el-button>
        <el-button type="primary" @click="dialogVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { Notebook, Search, Refresh } from '@element-plus/icons-vue'
import { getAllRunLogs, getRunLogDetail } from '@/plugins/script-store/api'

const loading = ref(false)
const logs = ref<any[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(15)
const searchKeyword = ref('')
const filterStatus = ref('')

const dialogVisible = ref(false)
const currentLog = ref<any>(null)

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

.log-terminal {
  background: #181825;
  color: #cdd6f4;
  font-family: 'Fira Code', Consolas, monospace;
  font-size: 13px;
  line-height: 1.6;
  border-radius: 8px;
  padding: 16px;
  max-height: 480px;
  overflow-y: auto;
}

.log-terminal pre {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>