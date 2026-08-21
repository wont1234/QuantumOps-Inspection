<template>
  <div class="inspection-schedule">
    <div class="page-header">
      <h2>巡检调度管理</h2>
      <el-button type="primary" @click="showCreateDialog">
        <el-icon><Plus /></el-icon>
        新建调度
      </el-button>
    </div>

    <el-table :data="schedules" v-loading="loading" style="width: 100%">
      <el-table-column prop="name" label="调度名称" width="200" />
      <el-table-column prop="scheduleType" label="调度类型" width="120">
        <template #default="{ row }">
          <el-tag :type="getScheduleTypeTag(row.scheduleType)">
            {{ getScheduleTypeLabel(row.scheduleType) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="enabled" label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="row.enabled ? 'success' : 'info'">
            {{ row.enabled ? '启用' : '禁用' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="lastRunTime" label="上次执行" width="180">
        <template #default="{ row }">
          {{ row.lastRunTime ? formatTime(row.lastRunTime) : '从未执行' }}
        </template>
      </el-table-column>
      <el-table-column prop="nextRunTime" label="下次执行" width="180">
        <template #default="{ row }">
          {{ row.nextRunTime ? formatTime(row.nextRunTime) : '-' }}
        </template>
      </el-table-column>
      <el-table-column label="操作" width="240" fixed="right">
        <template #default="{ row }">
          <el-button size="small" type="success" @click="runScheduleNow(row)">立即执行</el-button>
          <el-button size="small" @click="editSchedule(row)">编辑</el-button>
          <el-button size="small" type="danger" @click="deleteSchedule(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 创建/编辑对话框 -->
    <el-dialog
      v-model="dialogVisible"
      :title="isEdit ? '编辑调度' : '新建调度'"
      width="600px"
    >
      <el-form :model="form" :rules="rules" ref="formRef" label-width="120px">
        <el-form-item label="调度名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入调度名称" />
        </el-form-item>
        <el-form-item label="调度类型" prop="scheduleType">
          <el-select v-model="form.scheduleType" placeholder="请选择调度类型">
            <el-option label="快速巡检 (1小时)" value="quick" />
            <el-option label="深度巡检 (6小时)" value="hourly" />
            <el-option label="每日巡检报告" value="daily" />
          </el-select>
        </el-form-item>
        <el-form-item label="启用状态">
          <el-switch v-model="form.enabled" />
        </el-form-item>
        <el-form-item label="检查项">
          <el-checkbox-group v-model="selectedCheckItems">
            <el-checkbox
              v-for="item in availableCheckItems"
              :key="item.name"
              :label="item.name"
            >
              {{ item.description }}
            </el-checkbox>
          </el-checkbox-group>
        </el-form-item>
        <el-form-item label="通知对象">
          <el-select v-model="form.noticeObjectIds" multiple placeholder="请选择通知对象">
            <el-option
              v-for="obj in noticeObjects"
              :key="obj.id"
              :label="obj.name"
              :value="obj.id"
            />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submitForm">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { inspectionApi } from '@/api/inspection'

interface InspectionSchedule {
  id: number
  name: string
  scheduleType: string
  enabled: boolean
  lastRunTime?: string
  nextRunTime?: string
  checkItems: string
  noticeObjectIds: string
}

const loading = ref(false)
const schedules = ref<InspectionSchedule[]>([])
const dialogVisible = ref(false)
const isEdit = ref(false)
const formRef = ref()
const noticeObjects = ref<any[]>([])

const form = ref({
  id: 0,
  name: '',
  scheduleType: 'quick',
  enabled: true,
  checkItems: [] as any[],
  noticeObjectIds: [] as number[]
})

const selectedCheckItems = ref<string[]>([])

const availableCheckItems = [
  { name: 'node_status', description: '节点状态检查' },
  { name: 'pod_status', description: 'Pod异常状态检查' },
  { name: 'component_status', description: '核心组件状态检查' },
  { name: 'resource_usage', description: '资源使用率检查' },
  { name: 'disk_usage', description: '磁盘使用率检查' },
  { name: 'certificate_expiry', description: '证书过期检查' },
  { name: 'probe_connectivity', description: '关键服务连通性检查' }
]

const rules = {
  name: [{ required: true, message: '请输入调度名称', trigger: 'blur' }],
  scheduleType: [{ required: true, message: '请选择调度类型', trigger: 'change' }]
}

const getScheduleTypeLabel = (type: string) => {
  const labels: Record<string, string> = {
    quick: '1小时快速巡检',
    hourly: '6小时深度巡检',
    daily: '每日巡检报告'
  }
  return labels[type] || type
}

const getScheduleTypeTag = (type: string) => {
  const tags: Record<string, string> = {
    quick: 'success',
    hourly: 'warning',
    daily: 'info'
  }
  return tags[type] || 'info'
}

const formatTime = (time: string) => {
  return new Date(time).toLocaleString('zh-CN')
}

const loadSchedules = async () => {
  loading.value = true
  try {
    const res: any = await inspectionApi.getSchedules()
    schedules.value = res?.schedules || res?.data?.schedules || []
  } catch (error) {
    ElMessage.error('加载调度列表失败')
  } finally {
    loading.value = false
  }
}

const loadNoticeObjects = async () => {
  try {
    const res: any = await inspectionApi.getNoticeObjects()
    noticeObjects.value = res?.noticeObjects || res?.data?.noticeObjects || res || []
  } catch (error) {
    console.error('加载通知对象失败', error)
  }
}

const showCreateDialog = () => {
  isEdit.value = false
  form.value = {
    id: 0,
    name: '',
    scheduleType: 'quick',
    enabled: true,
    checkItems: [],
    noticeObjectIds: []
  }
  selectedCheckItems.value = []
  dialogVisible.value = true
}

const editSchedule = (row: InspectionSchedule) => {
  isEdit.value = true
  form.value = {
    id: row.id,
    name: row.name,
    scheduleType: row.scheduleType,
    enabled: row.enabled,
    checkItems: JSON.parse(row.checkItems || '[]'),
    noticeObjectIds: JSON.parse(row.noticeObjectIds || '[]')
  }
  selectedCheckItems.value = form.value.checkItems.map((item: any) => item.name)
  dialogVisible.value = true
}

const submitForm = async () => {
  if (!formRef.value) return
  
  await formRef.value.validate()
  
  const checkItems = availableCheckItems
    .filter(item => selectedCheckItems.value.includes(item.name))
    .map(item => ({
      category: 'cluster',
      name: item.name,
      enabled: true,
      severity: 'warning',
      description: item.description
    }))

  const data = {
    ...form.value,
    checkItems,
    noticeObjectIds: form.value.noticeObjectIds
  }

  try {
    if (isEdit.value) {
      await inspectionApi.updateSchedule(form.value.id, data)
      ElMessage.success('更新成功')
    } else {
      await inspectionApi.createSchedule(data)
      ElMessage.success('创建成功')
    }
    dialogVisible.value = false
    loadSchedules()
  } catch (error) {
    ElMessage.error(isEdit.value ? '更新失败' : '创建失败')
  }
}

const deleteSchedule = async (row: InspectionSchedule) => {
  try {
    await ElMessageBox.confirm('确定要删除这个调度吗？', '提示', {
      type: 'warning'
    })
    await inspectionApi.deleteSchedule(row.id)
    ElMessage.success('删除成功')
    loadSchedules()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

const runScheduleNow = async (row: InspectionSchedule) => {
  try {
    await inspectionApi.runSchedule(row.id)
    ElMessage.success(`巡检调度 [${row.name}] 已立即启动！`)
    setTimeout(() => {
      loadSchedules()
    }, 1000)
  } catch (error) {
    ElMessage.error('启动巡检失败')
  }
}

onMounted(() => {
  loadSchedules()
  loadNoticeObjects()
})
</script>

<style scoped lang="scss">
.inspection-schedule {
  padding: 20px;

  .page-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 20px;

    h2 {
      margin: 0;
      font-size: 20px;
      font-weight: 600;
    }
  }
}
</style>
