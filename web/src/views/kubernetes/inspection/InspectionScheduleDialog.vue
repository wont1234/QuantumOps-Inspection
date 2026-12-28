<template>
  <el-dialog v-model="visible" title="定时巡检计划" width="min(1380px, 96vw)" top="4vh" @open="loadSchedules">
    <div class="schedule-toolbar">
      <div>
        <el-button type="primary" :icon="Plus" @click="openCreate">新建计划</el-button>
        <el-button :icon="Refresh" :loading="loading" @click="loadSchedules">刷新</el-button>
      </div>
      <span class="schedule-count">共 {{ schedules.length }} 个计划</span>
    </div>
    <el-alert v-if="inspectionRunning" title="当前已有巡检正在执行，完成后可立即执行其他计划。" type="info" :closable="false" class="schedule-alert" />
    <el-table :data="schedules" row-key="id" v-loading="loading" max-height="58vh" empty-text="暂无定时巡检计划">
      <el-table-column label="计划名称" min-width="150" fixed="left">
        <template #default="{ row }"><span class="schedule-name">{{ row.name }}</span></template>
      </el-table-column>
      <el-table-column label="集群" min-width="190">
        <template #default="{ row }">
          <el-tooltip :content="getClusterFullSummary(row.clusterIds)" placement="top" :disabled="!row.clusterIds?.length">
            <span>{{ getClusterSummary(row.clusterIds) }}</span>
          </el-tooltip>
        </template>
      </el-table-column>
      <el-table-column label="调度周期" min-width="170">
        <template #default="{ row }">
          <code>{{ row.cronExpr }}</code><div class="secondary-text">{{ describeCron(row.cronExpr) }}</div>
        </template>
      </el-table-column>
      <el-table-column prop="timezone" label="IANA 时区" min-width="150" show-overflow-tooltip />
      <el-table-column label="启用" width="80" align="center">
        <template #default="{ row }">
          <el-switch :model-value="row.enabled" :loading="togglingScheduleId === row.id"
            :disabled="togglingScheduleId !== null || deletingScheduleId !== null" @change="toggleSchedule(row)" />
        </template>
      </el-table-column>
      <el-table-column label="上次执行" min-width="220">
        <template #default="{ row }">
          <div><el-tag :type="getRunStatusType(row.lastStatus)" size="small">{{ getRunStatusText(row.lastStatus) }}</el-tag></div>
          <div class="secondary-text">{{ formatScheduleTime(row.lastRunAt, row.timezone) }}</div>
          <el-tooltip v-if="row.lastError" :content="row.lastError" placement="top">
            <div class="last-error">{{ row.lastError }}</div>
          </el-tooltip>
        </template>
      </el-table-column>
      <el-table-column label="下次执行" min-width="180">
        <template #default="{ row }">{{ formatScheduleTime(row.nextRunAt, row.timezone) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="250" fixed="right" align="center">
        <template #default="{ row }">
          <el-button link type="primary" :disabled="isRowBusy(row.id)" @click="openEdit(row)">编辑</el-button>
          <el-button link type="success" :loading="runningScheduleId === row.id"
            :disabled="inspectionRunning || isRowBusy(row.id)" @click="runNow(row)">立即执行</el-button>
          <el-button link type="danger" :loading="deletingScheduleId === row.id" :disabled="isRowBusy(row.id)" @click="removeSchedule(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="editorVisible" :title="editingId ? '编辑定时巡检计划' : '新建定时巡检计划'"
      width="min(780px, 94vw)" append-to-body :close-on-click-modal="false">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="118px" scroll-to-error>
        <el-form-item label="计划名称" prop="name">
          <el-input v-model="form.name" maxlength="100" show-word-limit placeholder="例如：生产集群每日健康巡检" />
        </el-form-item>
        <el-form-item label="巡检集群" prop="clusterIds">
          <el-select v-model="form.clusterIds" multiple filterable collapse-tags collapse-tags-tooltip :max-collapse-tags="3"
            placeholder="至少选择 1 个集群" style="width: 100%">
            <el-option v-for="cluster in clusters" :key="cluster.id" :label="cluster.alias || cluster.name" :value="cluster.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="检查项" prop="options">
          <div class="options-editor">
            <div class="option-actions">
              <span>已选 {{ selectedOptionCount }} / {{ INSPECTION_OPTION_FIELDS.length }} 项</span>
              <div><el-button size="small" @click="setAllOptions(true)">全选</el-button><el-button size="small" @click="setAllOptions(false)">清空</el-button></div>
            </div>
            <div class="options-grid">
              <el-checkbox v-for="field in INSPECTION_OPTION_FIELDS" :key="field.key" v-model="form.options[field.key]">{{ field.label }}</el-checkbox>
            </div>
          </div>
        </el-form-item>
        <el-form-item label="调度方式">
          <el-radio-group v-model="form.scheduleMode">
            <el-radio-button value="daily">每日</el-radio-button><el-radio-button value="weekly">每周</el-radio-button><el-radio-button value="custom">自定义 Cron</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="form.scheduleMode === 'daily'" label="每日时间" prop="time">
          <el-time-select v-model="form.time" start="00:00" step="00:30" end="23:30" placeholder="选择执行时间" />
          <span class="field-hint">将生成“分 时 * * *”5 位 Cron</span>
        </el-form-item>
        <template v-if="form.scheduleMode === 'weekly'">
          <el-form-item label="每周日期" prop="weeklyDay">
            <el-select v-model="form.weeklyDay" style="width: 220px">
              <el-option v-for="day in weekDays" :key="day.value" :label="day.label" :value="day.value" />
            </el-select>
          </el-form-item>
          <el-form-item label="执行时间" prop="time">
            <el-time-select v-model="form.time" start="00:00" step="00:30" end="23:30" placeholder="选择执行时间" />
            <span class="field-hint">将生成“分 时 * * 周几”5 位 Cron</span>
          </el-form-item>
        </template>
        <el-form-item v-if="form.scheduleMode === 'custom'" label="Cron 表达式" prop="cronExpr">
          <el-input v-model="form.cronExpr" placeholder="分 时 日 月 周，例如 0 2 * * *" @input="customCronTouched = true" />
          <div class="field-hint">仅支持标准 5 位 Cron；支持 *、数字、列表、范围和步长，月、周字段也需使用数字。</div>
        </el-form-item>
        <el-form-item label="IANA 时区" prop="timezone">
          <el-select v-model="form.timezone" filterable allow-create default-first-option placeholder="例如 Asia/Shanghai" style="width: 100%">
            <el-option v-for="zone in timezoneOptions" :key="zone" :label="zone" :value="zone" />
          </el-select>
          <div class="field-hint">默认 Asia/Shanghai；计划时间按此时区计算。</div>
        </el-form-item>
        <el-form-item label="是否启用"><el-switch v-model="form.enabled" active-text="启用" inactive-text="停用" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editorVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitForm">{{ editingId ? '保存修改' : '创建计划' }}</el-button>
      </template>
    </el-dialog>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh } from '@element-plus/icons-vue'
import type { Cluster } from '@/api/kubernetes'
import {
  createInspectionSchedule,
  deleteInspectionSchedule,
  getInspectionSchedules,
  runInspectionSchedule,
  toggleInspectionSchedule,
  updateInspectionSchedule,
  type InspectionOptions,
  type InspectionSchedule,
  type InspectionSchedulePayload
} from '@/api/inspection'
import {
  INSPECTION_OPTION_FIELDS,
  createDefaultInspectionOptions,
  normalizeInspectionOptions
} from './inspectionItems'

const props = defineProps<{
  modelValue: boolean
  clusters: Cluster[]
  inspectionRunning?: boolean
}>()
const emit = defineEmits<{
  (event: 'update:modelValue', value: boolean): void
  (event: 'run', payload: { inspectionIds: number[]; options: InspectionOptions; scheduleName: string }): void
}>()
const visible = computed({ get: () => props.modelValue, set: value => emit('update:modelValue', value) })
const schedules = ref<InspectionSchedule[]>([])
const loading = ref(false)
const editorVisible = ref(false)
const editingId = ref<number | null>(null)
const submitting = ref(false)
const runningScheduleId = ref<number | null>(null)
const togglingScheduleId = ref<number | null>(null)
const deletingScheduleId = ref<number | null>(null)
const formRef = ref()
const customCronTouched = ref(false)
const timezoneOptions = ['Asia/Shanghai', 'UTC', 'Asia/Hong_Kong', 'Asia/Singapore', 'Asia/Tokyo', 'Europe/London', 'America/New_York', 'America/Los_Angeles']
const weekDays = [
  { label: '周一', value: 1 }, { label: '周二', value: 2 }, { label: '周三', value: 3 }, { label: '周四', value: 4 },
  { label: '周五', value: 5 }, { label: '周六', value: 6 }, { label: '周日', value: 0 }
]

const form = reactive({
  name: '',
  clusterIds: [] as number[],
  options: createDefaultInspectionOptions(),
  scheduleMode: 'daily' as 'daily' | 'weekly' | 'custom',
  time: '02:00',
  weeklyDay: 1,
  cronExpr: '0 2 * * *',
  timezone: 'Asia/Shanghai',
  enabled: true
})
const selectedOptionCount = computed(() => Object.values(form.options).filter(Boolean).length)
const isRowBusy = (_id: number) => runningScheduleId.value !== null || togglingScheduleId.value !== null || deletingScheduleId.value !== null || submitting.value

const cronFieldDefinitions = [
  { min: 0, max: 59 },
  { min: 0, max: 23 },
  { min: 1, max: 31 },
  { min: 1, max: 12 },
  { min: 0, max: 7 }
]
function parseCronAtom(value: string, fieldIndex: number): number | null {
  const definition = cronFieldDefinitions[fieldIndex]
  if (!definition) return null
  const parsed = /^\d+$/.test(value) ? Number(value) : NaN
  return Number.isInteger(parsed) && parsed >= definition.min && parsed <= definition.max ? parsed : null
}
function validateCronField(part: string, fieldIndex: number): boolean {
  if (!part) return false
  return part.split(',').every(segment => {
    if (!segment) return false
    const pieces = segment.split('/')
    if (pieces.length > 2) return false
    if (pieces.length === 2 && (!/^\d+$/.test(pieces[1] ?? '') || Number(pieces[1]) <= 0)) return false
    const base = pieces[0] ?? ''
    if (base === '*') return true
    const range = base.split('-')
    if (range.length > 2 || !range[0]) return false
    const start = parseCronAtom(range[0], fieldIndex)
    if (start === null) return false
    if (range.length === 1) return true
    const end = parseCronAtom(range[1] ?? '', fieldIndex)
    return end !== null && start <= end
  })
}
function validateCronExpression(expression: string): string {
  const fields = expression.trim().split(/\s+/)
  if (fields.length !== 5 || fields.some(field => !field)) return 'Cron 必须恰好包含分、时、日、月、周 5 个字段'
  return fields.every((field, index) => validateCronField(field, index)) ? '' : 'Cron 字段值、范围、列表或步长不合法'
}
function isValidTimezone(timezone: string): boolean {
  if (!timezone.trim()) return false
  try {
    new Intl.DateTimeFormat('zh-CN', { timeZone: timezone.trim() }).format(new Date())
    return true
  } catch {
    return false
  }
}

const rules = {
  name: [{ required: true, whitespace: true, message: '请输入计划名称', trigger: 'blur' }],
  clusterIds: [{
    validator: (_rule: unknown, value: number[], callback: (error?: Error) => void) => {
      callback(Array.isArray(value) && value.length > 0 ? undefined : new Error('至少选择 1 个巡检集群'))
    }, trigger: 'change'
  }],
  options: [{
    validator: (_rule: unknown, _value: unknown, callback: (error?: Error) => void) => {
      callback(selectedOptionCount.value > 0 ? undefined : new Error('至少启用 1 个检查项'))
    }, trigger: 'change'
  }],
  time: [{
    validator: (_rule: unknown, value: string, callback: (error?: Error) => void) => {
      callback(/^([01]\d|2[0-3]):[0-5]\d$/.test(value) ? undefined : new Error('请选择合法的执行时间'))
    }, trigger: 'change'
  }],
  cronExpr: [{
    validator: (_rule: unknown, value: string, callback: (error?: Error) => void) => {
      if (form.scheduleMode !== 'custom') return callback()
      const error = validateCronExpression(value || '')
      callback(error ? new Error(error) : undefined)
    }, trigger: ['blur', 'change']
  }],
  timezone: [{
    validator: (_rule: unknown, value: string, callback: (error?: Error) => void) => {
      callback(isValidTimezone(value || '') ? undefined : new Error('请输入合法的 IANA 时区，例如 Asia/Shanghai'))
    }, trigger: ['blur', 'change']
  }]
}

function normalizeSchedule(row: InspectionSchedule): InspectionSchedule {
  return { ...row, clusterIds: Array.isArray(row.clusterIds) ? row.clusterIds : [], options: normalizeInspectionOptions(row.options) }
}
async function loadSchedules() {
  if (loading.value) return
  loading.value = true
  try {
    const data = await getInspectionSchedules()
    const list = Array.isArray(data) ? data : (data.list || data.schedules || [])
    schedules.value = list.map(normalizeSchedule)
  } catch (error: any) {
    ElMessage.error('加载定时巡检计划失败：' + (error.message || '未知错误'))
  } finally {
    loading.value = false
  }
}
function resetForm() {
  editingId.value = null
  form.name = ''
  form.clusterIds = []
  form.options = createDefaultInspectionOptions()
  form.scheduleMode = 'daily'
  form.time = '02:00'
  form.weeklyDay = 1
  form.cronExpr = '0 2 * * *'
  form.timezone = 'Asia/Shanghai'
  form.enabled = true
  customCronTouched.value = false
}
function openCreate() {
  resetForm()
  editorVisible.value = true
}
function openEdit(row: InspectionSchedule) {
  editingId.value = row.id
  form.name = row.name
  form.clusterIds = [...row.clusterIds]
  form.options = normalizeInspectionOptions(row.options)
  form.timezone = row.timezone || 'Asia/Shanghai'
  form.enabled = row.enabled
  form.cronExpr = row.cronExpr
  form.time = '02:00'
  form.weeklyDay = 1
  const daily = row.cronExpr.match(/^(\d{1,2}) (\d{1,2}) \* \* \*$/)
  const weekly = row.cronExpr.match(/^(\d{1,2}) (\d{1,2}) \* \* ([0-7])$/)
  if (daily && Number(daily[1]) <= 59 && Number(daily[2]) <= 23) {
    form.scheduleMode = 'daily'
    form.time = `${daily[2]!.padStart(2, '0')}:${daily[1]!.padStart(2, '0')}`
  } else if (weekly && Number(weekly[1]) <= 59 && Number(weekly[2]) <= 23) {
    form.scheduleMode = 'weekly'
    form.time = `${weekly[2]!.padStart(2, '0')}:${weekly[1]!.padStart(2, '0')}`
    form.weeklyDay = Number(weekly[3])
  } else {
    form.scheduleMode = 'custom'
  }
  customCronTouched.value = false
  editorVisible.value = true
}
function setAllOptions(value: boolean) {
  form.options = createDefaultInspectionOptions(value)
}
function buildCronExpression(): string {
  if (form.scheduleMode === 'custom') return form.cronExpr.trim().replace(/\s+/g, ' ')
  const [hour, minute] = form.time.split(':')
  return form.scheduleMode === 'daily' ? `${Number(minute)} ${Number(hour)} * * *` : `${Number(minute)} ${Number(hour)} * * ${form.weeklyDay}`
}
async function submitForm() {
  if (submitting.value) return
  try {
    await formRef.value?.validate()
  } catch {
    return
  }
  const cronExpr = buildCronExpression()
  const cronError = validateCronExpression(cronExpr)
  if (cronError) return ElMessage.error(cronError)
  if (!isValidTimezone(form.timezone)) return ElMessage.error('请输入合法的 IANA 时区')
  if (!form.clusterIds.length) return ElMessage.error('至少选择 1 个巡检集群')
  if (!selectedOptionCount.value) return ElMessage.error('至少启用 1 个检查项')
  const payload: InspectionSchedulePayload = {
    name: form.name.trim(), clusterIds: [...form.clusterIds], options: { ...form.options },
    cronExpr, timezone: form.timezone.trim(), enabled: form.enabled
  }
  if (!payload.name) return ElMessage.error('请输入计划名称')
  submitting.value = true
  try {
    if (editingId.value) await updateInspectionSchedule(editingId.value, payload)
    else await createInspectionSchedule(payload)
    ElMessage.success(editingId.value ? '定时巡检计划已更新' : '定时巡检计划已创建')
    editorVisible.value = false
    await loadSchedules()
  } catch (error: any) {
    ElMessage.error('保存定时巡检计划失败：' + (error.message || '未知错误'))
  } finally {
    submitting.value = false
  }
}
async function toggleSchedule(row: InspectionSchedule) {
  if (togglingScheduleId.value !== null) return
  const enabled = !row.enabled
  togglingScheduleId.value = row.id
  try {
    await toggleInspectionSchedule(row.id, enabled)
    row.enabled = enabled
    ElMessage.success(enabled ? '计划已启用' : '计划已停用')
    await loadSchedules()
  } catch (error: any) {
    ElMessage.error('切换计划状态失败：' + (error.message || '未知错误'))
  } finally {
    togglingScheduleId.value = null
  }
}
async function removeSchedule(row: InspectionSchedule) {
  if (deletingScheduleId.value !== null) return
  try {
    await ElMessageBox.confirm(`确定永久删除定时巡检计划“${row.name}”吗？历史巡检记录不会删除。`, '删除定时巡检计划', {
      type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消'
    })
  } catch {
    return
  }
  deletingScheduleId.value = row.id
  try {
    await deleteInspectionSchedule(row.id)
    if (editingId.value === row.id) editorVisible.value = false
    ElMessage.success('定时巡检计划已删除')
    await loadSchedules()
  } catch (error: any) {
    ElMessage.error('删除定时巡检计划失败：' + (error.message || '未知错误'))
  } finally {
    deletingScheduleId.value = null
  }
}
async function runNow(row: InspectionSchedule) {
  if (runningScheduleId.value !== null || props.inspectionRunning) return
  runningScheduleId.value = row.id
  try {
    const data = await runInspectionSchedule(row.id)
    const inspectionIds = data.inspectionIds?.length ? data.inspectionIds : (data.inspectionId ? [data.inspectionId] : [])
    if (!inspectionIds.length) throw new Error('后端未返回巡检 ID')
    ElMessage.success(`计划“${row.name}”已立即执行`)
    emit('run', { inspectionIds, options: normalizeInspectionOptions(row.options), scheduleName: row.name })
    visible.value = false
  } catch (error: any) {
    ElMessage.error('立即执行失败：' + (error.message || '未知错误'))
  } finally {
    runningScheduleId.value = null
  }
}
function getClusterNames(clusterIds: number[]): string[] {
  return (clusterIds || []).map(id => {
    const cluster = props.clusters.find(item => item.id === id)
    return cluster ? (cluster.alias || cluster.name) : `集群 #${id}`
  })
}
function getClusterSummary(clusterIds: number[]): string {
  const names = getClusterNames(clusterIds)
  if (!names.length) return '-'
  return names.length <= 2 ? names.join('、') : `${names.slice(0, 2).join('、')} 等 ${names.length} 个`
}
function getClusterFullSummary(clusterIds: number[]): string { return getClusterNames(clusterIds).join('、') || '未选择集群' }
function describeCron(cronExpr: string): string {
  if (/^\d{1,2} \d{1,2} \* \* \*$/.test(cronExpr)) return '每日'
  if (/^\d{1,2} \d{1,2} \* \* [0-7]$/.test(cronExpr)) return '每周'
  return '自定义 5 位 Cron'
}
function formatScheduleTime(value?: string | null, timezone = 'Asia/Shanghai'): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  try {
    return new Intl.DateTimeFormat('zh-CN', { timeZone: timezone || 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false }).format(date)
  } catch {
    return value
  }
}
function getRunStatusText(status?: string | null): string {
  return ({ completed: '已完成', success: '成功', failed: '失败', running: '执行中', pending: '等待中' } as Record<string, string>)[status || ''] || '未执行'
}
function getRunStatusType(status?: string | null): 'success' | 'warning' | 'danger' | 'info' {
  if (status === 'completed' || status === 'success') return 'success'
  if (status === 'failed') return 'danger'
  if (status === 'running' || status === 'pending') return 'warning'
  return 'info'
}
</script>

<style scoped>
.schedule-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 14px; }
.schedule-count, .secondary-text, .field-hint { color: #71717A; font-size: 12px; }
.schedule-alert { margin-bottom: 12px; }
.schedule-name { font-weight: 600; overflow-wrap: anywhere; }
.secondary-text { margin-top: 5px; }
.last-error { margin-top: 5px; overflow: hidden; color: #f56c6c; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.options-editor { width: 100%; }
.option-actions { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 8px; color: #3F3F46; font-size: 13px; }
.options-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); width: 100%; padding: 10px 12px; border: 1px solid #E4E4E7; border-radius: 6px; }
.options-grid :deep(.el-checkbox) { height: auto; min-height: 32px; margin-right: 8px; white-space: normal; }
.options-grid :deep(.el-checkbox__label) { line-height: 1.5; }
.field-hint { display: block; margin-top: 6px; line-height: 1.5; }
@media (max-width: 680px) {
  .schedule-toolbar, .option-actions { align-items: flex-start; flex-direction: column; }
  .options-grid { grid-template-columns: 1fr; }
}
</style>
