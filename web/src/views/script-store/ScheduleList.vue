<template>
  <div class="schedule-list-container">
    <!-- 头部区域 -->
    <div class="page-header">
      <div class="header-left">
        <div class="header-icon-box">
          <el-icon><Timer /></el-icon>
        </div>
        <div>
          <h2 class="page-title">定时调度与自动化计划</h2>
          <p class="page-subtitle">配置 Cron 表达式或常用周期，让 Python 脚本全自动定时执行并生成巡检与运行报表</p>
        </div>
      </div>
      <div class="header-actions">
        <el-button type="primary" :icon="Plus" @click="openCreateDialog()">
          新建定时任务
        </el-button>
        <el-button :icon="Refresh" @click="fetchData">刷新</el-button>
      </div>
    </div>

    <!-- 顶部状态看板 -->
    <div class="metric-banner">
      <div class="metric-item">
        <span class="metric-label">📋 总计划任务数</span>
        <span class="metric-value">{{ schedules.length }}</span>
      </div>
      <div class="metric-divider"></div>
      <div class="metric-item">
        <span class="metric-label">🟢 运行中任务</span>
        <span class="metric-value text-success">{{ enabledCount }}</span>
      </div>
      <div class="metric-divider"></div>
      <div class="metric-item">
        <span class="metric-label">⏸️ 已暂停任务</span>
        <span class="metric-value text-muted">{{ disabledCount }}</span>
      </div>
      <div class="metric-divider"></div>
      <div class="metric-item">
        <span class="metric-label">⏰ 最近下次调度</span>
        <span class="metric-value-sm">{{ nextUpcomingTime }}</span>
      </div>
    </div>

    <!-- 过滤搜索栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <el-input
          v-model="searchKeyword"
          placeholder="搜索任务名称、脚本或 Cron..."
          clearable
          :prefix-icon="Search"
          style="width: 260px"
          @keyup.enter="fetchData"
          @clear="fetchData"
        />
        <el-select
          v-model="filterStatus"
          placeholder="状态过滤"
          clearable
          style="width: 130px"
          @change="fetchData"
        >
          <el-option label="全部状态" value="" />
          <el-option label="运行中" :value="true" />
          <el-option label="已暂停" :value="false" />
        </el-select>
        <el-select
          v-model="filterScriptId"
          placeholder="按脚本筛选"
          clearable
          filterable
          style="width: 200px"
          @change="fetchData"
        >
          <el-option
            v-for="s in scriptOptions"
            :key="s.id"
            :label="s.name"
            :value="s.id"
          />
        </el-select>
        <el-button type="primary" :icon="Search" @click="fetchData">查询</el-button>
      </div>
    </div>

    <!-- 任务表格 -->
    <el-card shadow="never">
      <el-table
        v-loading="loading"
        :data="schedules"
        style="width: 100%"
      >
        <el-table-column prop="id" label="ID" width="70" />
        <el-table-column label="启停" width="80">
          <template #default="{ row }">
            <el-switch
              :model-value="row.enabled"
              :loading="row._toggling"
              @change="handleToggle(row)"
            />
          </template>
        </el-table-column>
        <el-table-column prop="name" label="任务名称" min-width="180">
          <template #default="{ row }">
            <div class="schedule-name-cell">
              <span class="schedule-title" @click="openEditDialog(row)">{{ row.name }}</span>
              <p v-if="row.description" class="schedule-desc">{{ row.description }}</p>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="scriptName" label="关联脚本" min-width="170">
          <template #default="{ row }">
            <el-tag size="small" type="info" class="script-tag" @click="$router.push(`/script-store/scripts/${row.scriptId}/run`)">
              🐍 {{ row.scriptName }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="cronExpr" label="调度周期 (Cron)" min-width="170">
          <template #default="{ row }">
            <el-tooltip :content="explainCronText(row.cronExpr)" placement="top">
              <el-tag size="small" effect="plain" type="primary" class="cron-badge">
                ⏰ {{ row.cronExpr }}
              </el-tag>
            </el-tooltip>
            <span class="cron-desc-inline">{{ explainCronText(row.cronExpr) }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="nextRunAt" label="下次预计运行" width="170">
          <template #default="{ row }">
            <span v-if="row.enabled && row.nextRunAt" class="next-run-text">
              {{ formatDateTime(row.nextRunAt) }}
            </span>
            <span v-else class="text-muted">已暂停</span>
          </template>
        </el-table-column>
        <el-table-column prop="lastRunAt" label="上次运行 / 状态" width="190">
          <template #default="{ row }">
            <div v-if="row.lastRunAt" class="last-run-box">
              <span class="last-time">{{ formatDateTime(row.lastRunAt) }}</span>
              <el-tag
                size="small"
                :type="statusTagType(row.lastStatus)"
                style="margin-left: 6px"
              >
                {{ statusLabel(row.lastStatus) }}
              </el-tag>
            </div>
            <span v-else class="text-muted">尚未运行</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button
              link
              type="success"
              size="small"
              :loading="row._running"
              @click="handleRunNow(row)"
            >
              ⚡ 立即执行
            </el-button>
            <el-button
              link
              type="primary"
              size="small"
              @click="openEditDialog(row)"
            >
              编辑
            </el-button>
            <el-button
              v-if="row.lastLogId"
              link
              type="info"
              size="small"
              @click="$router.push(`/script-store/history`)"
            >
              日志
            </el-button>
            <el-popconfirm
              title="确定删除此计划任务？"
              @confirm="handleDelete(row)"
            >
              <template #reference>
                <el-button link type="danger" size="small">删除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页 -->
      <div v-if="total > 0" class="pagination-box">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :page-sizes="[10, 20, 50]"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @current-change="fetchData"
          @size-change="fetchData"
        />
      </div>
    </el-card>

    <!-- 新建 / 编辑 定时任务弹窗 -->
    <el-dialog
      v-model="dialogVisible"
      :title="isEdit ? '✏️ 编辑定时调度任务' : '⏰ 新建定时调度任务'"
      width="680px"
      top="6vh"
      destroy-on-close
    >
      <el-form
        ref="formRef"
        :model="form"
        :rules="formRules"
        label-position="top"
      >
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="任务名称" prop="name">
              <el-input v-model="form.name" placeholder="例如：每日设备深度巡检 06:30" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="关联 Python 脚本" prop="scriptId">
              <el-select
                v-model="form.scriptId"
                placeholder="请选择要执行的脚本"
                style="width: 100%"
                :disabled="isEdit"
                filterable
                @change="onScriptSelected"
              >
                <el-option
                  v-for="s in scriptOptions"
                  :key="s.id"
                  :label="s.name"
                  :value="s.id"
                />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>

        <el-form-item label="任务描述">
          <el-input
            v-model="form.description"
            type="textarea"
            :rows="2"
            placeholder="描述此定时任务的执行目的、频率与通知安排..."
          />
        </el-form-item>

        <!-- Cron 表达式与快捷选择 -->
        <el-card shadow="never" class="cron-config-card">
          <el-form-item label="Cron 调度表达式" prop="cronExpr" style="margin-bottom: 8px">
            <el-input
              v-model="form.cronExpr"
              placeholder="分 时 日 月 周，如：30 6 * * *"
              @input="onCronInput"
            />
          </el-form-item>

          <!-- 快捷预设按钮 -->
          <div class="preset-pills-row">
            <span class="preset-label">⚡ 常用周期预设：</span>
            <div class="preset-pills">
              <el-tag
                v-for="p in cronPresets"
                :key="p.expr"
                size="small"
                effect="plain"
                class="preset-pill"
                @click="applyPreset(p.expr)"
              >
                {{ p.label }}
              </el-tag>
            </div>
          </div>

          <!-- Cron 解析与未来时间预测看板 -->
          <div v-if="cronExplanation || nextTimesPreview.length > 0" class="cron-preview-box">
            <div v-if="cronExplanation" class="cron-explain-line">
              <span class="explain-icon">💡</span>
              <strong>周期语义：</strong> {{ cronExplanation }}
            </div>
            <div v-if="nextTimesPreview.length > 0" class="cron-next-list">
              <span class="preview-title">📅 接下来的预计触发时间点：</span>
              <div class="times-grid">
                <span v-for="(t, idx) in nextTimesPreview" :key="idx" class="time-item">
                  #{{ idx + 1 }}: {{ t }}
                </span>
              </div>
            </div>
          </div>
          <div v-else-if="cronError" class="cron-error-tip">
            ⚠️ {{ cronError }}
          </div>
        </el-card>

        <!-- 脚本预设参数表单 (动态渲染) -->
        <div v-if="selectedScriptParams.length > 0" class="params-section">
          <div class="params-section-title">⚙️ 脚本预设执行参数</div>
          <el-row :gutter="12">
            <el-col
              v-for="param in selectedScriptParams"
              :key="param.name"
              :span="param.type === 'string' && param.name.length > 15 ? 24 : 12"
            >
              <el-form-item :label="param.label || param.name" :required="param.required">
                <el-input
                  v-if="param.type === 'string' || !param.type"
                  v-model="paramValues[param.name]"
                  :placeholder="param.default || '请输入...'"
                />
                <el-input
                  v-else-if="param.type === 'password'"
                  v-model="paramValues[param.name]"
                  type="password"
                  show-password
                  :placeholder="param.default || '请输入密码...'"
                />
                <el-input-number
                  v-else-if="param.type === 'number'"
                  v-model="paramValues[param.name]"
                  style="width: 100%"
                />
                <el-switch
                  v-else-if="param.type === 'boolean'"
                  v-model="paramValues[param.name]"
                />
                <el-input
                  v-else-if="param.type === 'file'"
                  v-model="paramValues[param.name]"
                  placeholder="可填服务器文件绝对路径 (如 /root/.../devices.xlsx)"
                />
              </el-form-item>
            </el-col>
          </el-row>
        </div>

        <el-form-item label="任务状态" style="margin-top: 16px">
          <el-switch
            v-model="form.enabled"
            active-text="启用调度"
            inactive-text="暂时停用"
          />
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitForm">
          {{ isEdit ? '保存修改' : '立即创建' }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { Timer, Plus, Refresh, Search } from '@element-plus/icons-vue'
import {
  getSchedules,
  createSchedule,
  updateSchedule,
  deleteSchedule,
  toggleSchedule,
  triggerScheduleNow,
  previewCronTimes,
  getScripts,
  getScript,
} from '@/plugins/script-store/api'

const loading = ref(false)
const submitting = ref(false)
const schedules = ref<any[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(10)
const searchKeyword = ref('')
const filterStatus = ref<any>('')
const filterScriptId = ref<any>('')
const scriptOptions = ref<any[]>([])

// 对话框状态
const dialogVisible = ref(false)
const isEdit = ref(false)
const editId = ref<number | null>(null)
const formRef = ref()

const form = reactive({
  scriptId: undefined as any,
  name: '',
  description: '',
  cronExpr: '30 6 * * *',
  enabled: true,
})

const formRules = {
  name: [{ required: true, message: '请输入任务名称', trigger: 'blur' }],
  scriptId: [{ required: true, message: '请选择关联脚本', trigger: 'change' }],
  cronExpr: [{ required: true, message: '请输入 Cron 表达式', trigger: 'blur' }],
}

// 动态参数支持
const selectedScriptParams = ref<any[]>([])
const paramValues = reactive<Record<string, any>>({})

// Cron 预览
const cronExplanation = ref('')
const nextTimesPreview = ref<string[]>([])
const cronError = ref('')
let previewTimer: any = null

const cronPresets = [
  { label: '每 10 分钟', expr: '*/10 * * * *' },
  { label: '每 30 分钟', expr: '*/30 * * * *' },
  { label: '每 1 小时', expr: '0 * * * *' },
  { label: '每 2 小时', expr: '0 */2 * * *' },
  { label: '每 4 小时', expr: '0 */4 * * *' },
  { label: '每日 06:30', expr: '30 6 * * *' },
  { label: '每日凌晨 02:00', expr: '0 2 * * *' },
  { label: '工作日 09:00', expr: '0 9 * * 1-5' },
  { label: '每周一 00:00', expr: '0 0 * * 1' },
]

// 计算属性看板
const enabledCount = computed(() => schedules.value.filter(s => s.enabled).length)
const disabledCount = computed(() => schedules.value.filter(s => !s.enabled).length)
const nextUpcomingTime = computed(() => {
  const active = schedules.value.filter(s => s.enabled && s.nextRunAt)
  if (active.length === 0) return '无活动任务'
  active.sort((a, b) => new Date(a.nextRunAt).getTime() - new Date(b.nextRunAt).getTime())
  return formatDateTime(active[0].nextRunAt)
})

// 数据加载
async function fetchData() {
  loading.value = true
  try {
    const res: any = await getSchedules({
      page: page.value,
      pageSize: pageSize.value,
      keyword: searchKeyword.value,
      enabled: filterStatus.value !== '' ? filterStatus.value : undefined,
      scriptId: filterScriptId.value || undefined,
    })
    schedules.value = res?.list || []
    total.value = res?.total || 0
  } catch (err: any) {
    ElMessage.error(err.message || '加载定时任务失败')
  } finally {
    loading.value = false
  }
}

async function loadScriptOptions() {
  try {
    const res: any = await getScripts({ pageSize: 100 })
    scriptOptions.value = res?.list || []
  } catch {
    // 忽略加载错误
  }
}

// 脚本选择变化时提取参数定义
async function onScriptSelected(scriptId: number) {
  selectedScriptParams.value = []
  Object.keys(paramValues).forEach(k => delete paramValues[k])

  if (!scriptId) return
  try {
    const script: any = await getScript(scriptId)
    if (script?.parameters) {
      const parsed = typeof script.parameters === 'string' ? JSON.parse(script.parameters) : script.parameters
      if (Array.isArray(parsed)) {
        selectedScriptParams.value = parsed
        parsed.forEach(p => {
          paramValues[p.name] = p.default || ''
        })
      }
    }
  } catch {
    // 忽略
  }
}

// Cron 输入监听与防抖预览
function onCronInput() {
  clearTimeout(previewTimer)
  previewTimer = setTimeout(() => {
    fetchCronPreview(form.cronExpr)
  }, 300)
}

function applyPreset(expr: string) {
  form.cronExpr = expr
  fetchCronPreview(expr)
}

async function fetchCronPreview(expr: string) {
  if (!expr || !expr.trim()) {
    cronExplanation.value = ''
    nextTimesPreview.value = []
    cronError.value = ''
    return
  }
  try {
    const res: any = await previewCronTimes({ cronExpr: expr, count: 5 })
    cronExplanation.value = res?.explanation || ''
    nextTimesPreview.value = res?.nextTimes || []
    cronError.value = ''
  } catch (err: any) {
    cronExplanation.value = ''
    nextTimesPreview.value = []
    cronError.value = err.message || '无效的 Cron 表达式'
  }
}

// 打开新建
function openCreateDialog(presetScriptId?: number) {
  isEdit.value = false
  editId.value = null
  form.scriptId = presetScriptId || undefined
  form.name = ''
  form.description = ''
  form.cronExpr = '30 6 * * *'
  form.enabled = true
  selectedScriptParams.value = []
  Object.keys(paramValues).forEach(k => delete paramValues[k])
  dialogVisible.value = true

  if (presetScriptId) {
    onScriptSelected(presetScriptId)
  }
  fetchCronPreview(form.cronExpr)
}

// 打开编辑
async function openEditDialog(row: any) {
  isEdit.value = true
  editId.value = row.id
  form.scriptId = row.scriptId
  form.name = row.name
  form.description = row.description
  form.cronExpr = row.cronExpr
  form.enabled = row.enabled
  dialogVisible.value = true

  await onScriptSelected(row.scriptId)

  // 回填已保存的参数值
  if (row.params) {
    try {
      const savedParams = JSON.parse(row.params)
      Object.assign(paramValues, savedParams)
    } catch {}
  }
  fetchCronPreview(row.cronExpr)
}

// 提交表单
async function submitForm() {
  if (!formRef.value) return
  await formRef.value.validate(async (valid: boolean) => {
    if (!valid) return
    submitting.value = true
    try {
      const payload: any = {
        scriptId: form.scriptId,
        name: form.name,
        description: form.description,
        cronExpr: form.cronExpr,
        enabled: form.enabled,
        params: JSON.stringify(paramValues),
      }

      if (isEdit.value && editId.value) {
        await updateSchedule(editId.value, payload)
        ElMessage.success('定时任务更新成功')
      } else {
        await createSchedule(payload)
        ElMessage.success('定时任务创建成功')
      }
      dialogVisible.value = false
      fetchData()
    } catch (err: any) {
      ElMessage.error(err.message || '保存失败')
    } finally {
      submitting.value = false
    }
  })
}

// 启停任务
async function handleToggle(row: any) {
  row._toggling = true
  try {
    const res: any = await toggleSchedule(row.id)
    row.enabled = res.enabled
    row.nextRunAt = res.nextRunAt
    ElMessage.success(row.enabled ? `任务 [${row.name}] 已启用` : `任务 [${row.name}] 已暂停`)
  } catch (err: any) {
    ElMessage.error(err.message || '切换状态失败')
  } finally {
    row._toggling = false
  }
}

// 手动立即触发一次
async function handleRunNow(row: any) {
  row._running = true
  try {
    await triggerScheduleNow(row.id)
    ElMessage.success(`计划任务 [${row.name}] 已触发并在后台运行`)
    setTimeout(fetchData, 1500)
  } catch (err: any) {
    ElMessage.error(err.message || '触发失败')
  } finally {
    row._running = false
  }
}

// 删除任务
async function handleDelete(row: any) {
  try {
    await deleteSchedule(row.id)
    ElMessage.success('定时任务已删除')
    fetchData()
  } catch (err: any) {
    ElMessage.error(err.message || '删除失败')
  }
}

// 工具函数
function explainCronText(expr: string) {
  const p = cronPresets.find(item => item.expr === expr)
  if (p) return p.label
  return expr
}

function formatDateTime(str?: string) {
  if (!str) return '-'
  return new Date(str).toLocaleString('zh-CN', { hour12: false })
}

function statusTagType(status?: string) {
  switch (status) {
    case 'success': return 'success'
    case 'failed': return 'danger'
    case 'timeout': return 'warning'
    case 'running': return 'primary'
    default: return 'info'
  }
}

function statusLabel(status?: string) {
  switch (status) {
    case 'success': return '成功'
    case 'failed': return '失败'
    case 'timeout': return '超时'
    case 'running': return '执行中'
    default: return status || '未知'
  }
}

onMounted(() => {
  fetchData()
  loadScriptOptions()
})
</script>

<style scoped>
.schedule-list-container {
  padding: 20px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 14px;
}

.header-icon-box {
  width: 44px;
  height: 44px;
  border-radius: 10px;
  background: linear-gradient(135deg, #e6f7ff, #bae7ff);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 24px;
  color: #1890ff;
}

.page-title {
  margin: 0;
  font-size: 19px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.page-subtitle {
  margin: 4px 0 0 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

.metric-banner {
  display: flex;
  align-items: center;
  background: var(--el-bg-color-overlay);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  padding: 14px 20px;
  margin-bottom: 16px;
  gap: 24px;
}

.metric-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.metric-label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.metric-value {
  font-size: 18px;
  font-weight: 700;
  color: var(--el-text-color-primary);
}

.metric-value-sm {
  font-size: 14px;
  font-weight: 600;
  color: #409eff;
}

.metric-divider {
  width: 1px;
  height: 28px;
  background: var(--el-border-color-lighter);
}

.text-success { color: #67c23a; }
.text-muted { color: var(--el-text-color-placeholder); }

.toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 14px;
}

.toolbar-left {
  display: flex;
  gap: 10px;
  align-items: center;
}

.schedule-name-cell {
  display: flex;
  flex-direction: column;
}

.schedule-title {
  font-weight: 600;
  color: var(--el-color-primary);
  cursor: pointer;
}

.schedule-title:hover {
  text-decoration: underline;
}

.schedule-desc {
  margin: 2px 0 0 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.script-tag {
  cursor: pointer;
}

.script-tag:hover {
  opacity: 0.85;
}

.cron-badge {
  font-family: monospace;
  font-weight: 600;
}

.cron-desc-inline {
  display: block;
  font-size: 11px;
  color: var(--el-text-color-secondary);
  margin-top: 2px;
}

.next-run-text {
  font-size: 13px;
  color: #409eff;
  font-weight: 500;
}

.last-run-box {
  display: flex;
  align-items: center;
  font-size: 12px;
}

.last-time {
  color: var(--el-text-color-regular);
}

.pagination-box {
  display: flex;
  justify-content: flex-end;
  margin-top: 14px;
}

/* 弹窗样式 */
.cron-config-card {
  background: var(--el-fill-color-light);
  border-radius: 6px;
  margin-bottom: 16px;
  padding: 12px;
}

.preset-pills-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}

.preset-label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.preset-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.preset-pill {
  cursor: pointer;
  transition: all 0.2s;
}

.preset-pill:hover {
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  border-color: var(--el-color-primary-light-5);
}

.cron-preview-box {
  background: var(--el-bg-color-overlay);
  border: 1px dashed var(--el-border-color);
  border-radius: 6px;
  padding: 10px 14px;
  font-size: 12px;
}

.cron-explain-line {
  color: var(--el-text-color-primary);
  margin-bottom: 6px;
}

.explain-icon {
  margin-right: 4px;
}

.preview-title {
  color: var(--el-text-color-secondary);
  display: block;
  margin-bottom: 4px;
}

.times-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 4px 12px;
  font-family: monospace;
  color: var(--el-color-primary);
}

.cron-error-tip {
  color: #f56c6c;
  font-size: 12px;
  padding: 4px 0;
}

.params-section {
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
  padding: 14px;
  margin-top: 14px;
}

.params-section-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-primary);
  margin-bottom: 12px;
}
</style>
