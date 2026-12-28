<template>
  <div class="inspection-report">
    <div class="page-header">
      <div>
        <h2>巡检报告与分析中心</h2>
        <p style="margin: 4px 0 0 0; color: #606266; font-size: 13px;">实时监控与巡检历史汇总，支持按类型过滤、日报聚合与一键 CSV 电子表格导出</p>
      </div>
      <div class="header-actions">
        <el-button type="primary" @click="runManualInspection">
          <el-icon><VideoPlay /></el-icon>
          手动执行巡检
        </el-button>
        <el-popconfirm title="确定清理所有历史快速巡检记录（Quick）吗？" @confirm="handleClearQuickReports">
          <template #reference>
            <el-button type="warning" plain>
              <el-icon><Delete /></el-icon>
              清理快速巡检旧记录
            </el-button>
          </template>
        </el-popconfirm>
        <el-popconfirm title="确定清理 7 天以前的历史巡检报告吗？" @confirm="handleClearReports">
          <template #reference>
            <el-button type="danger" plain>
              <el-icon><Delete /></el-icon>
              清理过期报告
            </el-button>
          </template>
        </el-popconfirm>
      </div>
    </div>

    <!-- 顶部独立区：最新【每日巡检日报】专属展示卡片 (置顶防刷屏淹没) -->
    <div v-if="dailyReport" class="daily-report-banner">
      <el-card class="daily-card" shadow="hover">
        <template #header>
          <div class="daily-header">
            <div class="daily-title">
              <span class="badge-icon">📅</span>
              <strong>最新每日巡检日报</strong>
              <el-tag type="info" size="small" effect="plain" style="margin-left: 8px;">每天 02:00 自动生成</el-tag>
            </div>
            <div style="display: flex; gap: 8px; align-items: center;">
              <el-tag :type="getHealthLevelTag(dailyReport.healthLevel, dailyReport.score)" effect="dark">
                {{ getHealthLevelLabel(dailyReport.healthLevel, dailyReport.score) }}
              </el-tag>
              <el-button size="small" type="success" plain @click="exportReportCSV(dailyReport.id)">
                <el-icon><Download /></el-icon> 导出 CSV 日报
              </el-button>
            </div>
          </div>
        </template>
        <div class="daily-body">
          <div class="score-box">
            <span class="score-val" :style="{ color: getScoreColor(dailyReport.score) }">{{ dailyReport.score }}</span>
            <span class="score-unit">/ 100 分</span>
          </div>
          <div class="daily-metrics">
            <div class="metric-item">
              <span class="m-label">检测时间</span>
              <span class="m-val">{{ formatTime(dailyReport.startTime) }}</span>
            </div>
            <div class="metric-item">
              <span class="m-label">通过检查项</span>
              <span class="m-val success">{{ dailyReport.passedChecks }}</span>
            </div>
            <div class="metric-item">
              <span class="m-label">警告项</span>
              <span class="m-val warning">{{ dailyReport.warningChecks }}</span>
            </div>
            <div class="metric-item">
              <span class="m-label">失败项</span>
              <span class="m-val danger">{{ dailyReport.failedChecks }}</span>
            </div>
          </div>
          <div class="daily-actions">
            <el-button type="primary" size="small" @click="viewReportDetail(dailyReport.id)">查看全量诊断</el-button>
          </div>
        </div>
      </el-card>
    </div>

    <!-- 主列表区：Tabs 选项卡 + 表格 + 分页器 -->
    <el-card class="main-table-card" style="margin-top: 16px;">
      <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px;">
        <el-radio-group v-model="activeTab" size="default" @change="handleTabChange">
          <el-radio-button label="all">全部报告</el-radio-button>
          <el-radio-button label="daily">⭐ 每日巡检日报</el-radio-button>
          <el-radio-button label="hourly">6小时深度巡检</el-radio-button>
          <el-radio-button label="quick">1小时快速巡检</el-radio-button>
          <el-radio-button label="manual">手动巡检</el-radio-button>
        </el-radio-group>

        <div style="display: flex; gap: 12px; align-items: center;">
          <el-checkbox v-model="onlyIssues" label="只看有问题的报告" @change="handleTabChange" />
          <el-button size="small" icon="Refresh" @click="loadReports">刷新</el-button>
        </div>
      </div>

      <el-table :data="filteredReports" v-loading="loading" style="width: 100%">
        <el-table-column prop="startTime" label="执行时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.startTime) }}
          </template>
        </el-table-column>
        <el-table-column prop="scheduleType" label="巡检类型" width="140">
          <template #default="{ row }">
            <el-tag :type="getScheduleTypeTag(row.scheduleType)">
              {{ getScheduleTypeLabel(row.scheduleType) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="score" label="健康得分" width="120">
          <template #default="{ row }">
            <span :style="{ color: getScoreColor(row.score) }" style="font-weight: bold; font-size: 16px;">{{ row.score }}</span>
          </template>
        </el-table-column>
        <el-table-column label="健康状态" width="140">
          <template #default="{ row }">
            <el-tag :type="getHealthLevelTag(row.healthLevel, row.score)">
              {{ getHealthLevelLabel(row.healthLevel, row.score) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="检查结果" min-width="200">
          <template #default="{ row }">
            <span class="check-result">
              <span class="success">{{ row.passedChecks }} 通过</span>
              <span class="warning" v-if="row.warningChecks > 0">{{ row.warningChecks }} 警告</span>
              <span class="danger" v-if="row.failedChecks > 0">{{ row.failedChecks }} 失败</span>
            </span>
          </template>
        </el-table-column>
        <el-table-column label="检查总数" width="110">
          <template #default="{ row }">
            {{ row.totalChecks || (row.passedChecks + row.warningChecks + row.failedChecks) }} 项
          </template>
        </el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" link @click="viewReportDetail(row.id)">详情</el-button>
            <el-button size="small" type="success" link @click="exportReportCSV(row.id)">
              <el-icon style="margin-right: 2px;"><Download /></el-icon>导出CSV
            </el-button>
            <el-popconfirm title="确定删除此巡检报告吗？" @confirm="handleDeleteReport(row.id)">
              <template #reference>
                <el-button size="small" type="danger" link>删除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页组件 -->
      <div style="display: flex; justify-content: flex-end; margin-top: 16px;">
        <el-pagination
          v-model:current-page="currentPage"
          v-model:page-size="pageSize"
          :page-sizes="[10, 20, 50, 100]"
          layout="total, sizes, prev, pager, next, jumper"
          :total="total"
          @size-change="handleSizeChange"
          @current-change="handleCurrentChange"
        />
      </div>
    </el-card>

    <!-- 报告详情对话框 -->
    <el-dialog
      v-model="detailDialogVisible"
      title="巡检报告完整诊断"
      width="920px"
    >
      <div v-if="reportDetail" class="report-detail">
        <div class="detail-header" style="display: flex; justify-content: space-between; align-items: center;">
          <div style="display: flex; align-items: center; gap: 16px;">
            <div class="score-display" :style="{ color: getScoreColor(reportDetail.score) }">
              {{ reportDetail.score }}<span style="font-size: 16px; color: #909399;">/100分</span>
            </div>
            <el-tag :type="getHealthLevelTag(reportDetail.healthLevel, reportDetail.score)" size="large" effect="dark">
              {{ getHealthLevelLabel(reportDetail.healthLevel, reportDetail.score) }}
            </el-tag>
          </div>
          <el-button type="success" @click="exportReportCSV(reportDetail.id)">
            <el-icon><Download /></el-icon> 导出 CSV 电子表格
          </el-button>
        </div>

        <div class="detail-summary" style="margin-top: 16px;">
          <el-descriptions :column="3" border>
            <el-descriptions-item label="巡检ID">#{{ reportDetail.id }}</el-descriptions-item>
            <el-descriptions-item label="执行时间">{{ formatTime(reportDetail.startTime) }}</el-descriptions-item>
            <el-descriptions-item label="巡检类型">{{ getScheduleTypeLabel(reportDetail.scheduleType) }}</el-descriptions-item>
            <el-descriptions-item label="检查总数">{{ reportDetail.totalChecks || (reportDetail.passedChecks + reportDetail.warningChecks + reportDetail.failedChecks) }} 项</el-descriptions-item>
            <el-descriptions-item label="通过项">{{ reportDetail.passedChecks }}</el-descriptions-item>
            <el-descriptions-item label="异常项">{{ reportDetail.warningChecks + reportDetail.failedChecks }}</el-descriptions-item>
          </el-descriptions>
        </div>

        <!-- 详细检查项结果列表 -->
        <div v-if="resultDetail?.clusters?.length" style="margin-top: 20px;">
          <h3 style="margin-bottom: 12px; font-size: 15px; color: #1f2937;">🔍 集群诊断明细</h3>
          <el-collapse v-model="activeCollapse">
            <el-collapse-item
              v-for="cluster in resultDetail.clusters"
              :key="cluster.clusterId || cluster.clusterName"
              :name="String(cluster.clusterId || cluster.clusterName)"
            >
              <template #title>
                <div style="display: flex; justify-content: space-between; align-items: center; width: 100%; padding-right: 12px;">
                  <span><strong>{{ cluster.clusterName }}</strong> (评分: <b :style="{ color: getScoreColor(cluster.score) }">{{ cluster.score }}</b>)</span>
                  <div>
                    <el-tag size="small" type="success" style="margin-right: 6px;">{{ cluster.checks?.filter((c: { status: string }) => c.status === 'passed').length }} 通过</el-tag>
                    <el-tag size="small" type="danger" v-if="cluster.checks?.filter((c: { status: string }) => c.status !== 'passed').length > 0">
                      {{ cluster.checks?.filter((c: { status: string }) => c.status !== 'passed').length }} 异常
                    </el-tag>
                  </div>
                </div>
              </template>

              <el-table :data="cluster.checks" size="small" border style="width: 100%">
                <el-table-column prop="category" label="分类" width="100" />
                <el-table-column prop="name" label="检查项" width="180" />
                <el-table-column prop="status" label="状态" width="90">
                  <template #default="{ row }">
                    <el-tag :type="getStatusTag(row.status)" size="small">
                      {{ getStatusLabel(row.status) }}
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column prop="severity" label="级别" width="90" />
                <el-table-column prop="message" label="诊断描述与输出" />
                <el-table-column prop="threshold" label="阈值" width="120" />
              </el-table>
            </el-collapse-item>
          </el-collapse>
        </div>
      </div>
    </el-dialog>

    <!-- 手动执行巡检对话框 -->
    <el-dialog v-model="manualDialogVisible" title="手动发起集群巡检" width="500px">
      <el-form label-position="top">
        <el-form-item label="勾选检查项">
          <el-checkbox-group v-model="manualForm.checkItems">
            <el-checkbox v-for="item in availableCheckItems" :key="item.name" :label="item.name">
              {{ item.description }}
            </el-checkbox>
          </el-checkbox-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="manualDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="executing" @click="executeManualInspection">立即执行</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { VideoPlay, Delete, Download } from '@element-plus/icons-vue'
import request from '@/utils/request'

const reports = ref<any[]>([])
const latestReport = ref<any>(null)
const dailyReport = ref<any>(null)
const loading = ref(false)
const executing = ref(false)
const activeTab = ref('all')
const onlyIssues = ref(false)

const currentPage = ref(1)
const pageSize = ref(20)
const total = ref(0)

const detailDialogVisible = ref(false)
const manualDialogVisible = ref(false)
const reportDetail = ref<any>(null)
const resultDetail = ref<any>(null)
const activeCollapse = ref<string[]>([])

const manualForm = ref({
  checkItems: ['node_status', 'pod_status', 'probe_connectivity']
})

const availableCheckItems = [
  { name: 'node_status', description: '节点存活与状态检查' },
  { name: 'pod_status', description: 'Pod异常与重启检查' },
  { name: 'component_status', description: '核心组件状态检查' },
  { name: 'resource_usage', description: '资源使用率检查' },
  { name: 'disk_usage', description: '磁盘使用率检查' },
  { name: 'certificate_expiry', description: '证书过期检查' },
  { name: 'probe_connectivity', description: '关键服务连通性检查' }
]

const filteredReports = computed(() => reports.value)

const handleTabChange = () => {
  currentPage.value = 1
  loadReports()
}

const handleSizeChange = (val: number) => {
  pageSize.value = val
  currentPage.value = 1
  loadReports()
}

const handleCurrentChange = (val: number) => {
  currentPage.value = val
  loadReports()
}

const loadReports = async () => {
  loading.value = true
  try {
    const res: any = await request({
      url: '/api/v1/plugins/monitor/inspections/reports',
      method: 'get',
      params: {
        page: currentPage.value,
        pageSize: pageSize.value,
        scheduleType: activeTab.value,
        onlyIssues: onlyIssues.value
      }
    })
    const data = res?.data || res
    reports.value = data?.reports || []
    total.value = data?.total || reports.value.length

    // 寻找最新一条每日巡检日报 (Daily) 用于顶部专属卡片
    const foundDaily = reports.value.find(r => r.scheduleType === 'daily')
    if (foundDaily && !dailyReport.value) {
      dailyReport.value = foundDaily
    }
  } catch (error) {
    ElMessage.error('加载巡检报告失败')
  } finally {
    loading.value = false
  }
}

const loadLatestReport = async () => {
  try {
    const res: any = await request({
      url: '/api/v1/plugins/monitor/inspections/reports/latest',
      method: 'get'
    })
    const r = res?.data?.report || res?.report || res
    if (r && r.id) {
      latestReport.value = r
    }
  } catch (error) {
    console.error('加载最新报告错误', error)
  }
}

const viewReportDetail = async (id: number) => {
  try {
    const res: any = await request({
      url: `/api/v1/plugins/monitor/inspections/reports/${id}/detail`,
      method: 'get'
    })
    const reportDataObj = res?.data || res
    const rawReport = reportDataObj?.report || reportDataObj
    let rawResult = reportDataObj?.result

    if (!rawResult && rawReport?.reportData) {
      try {
        rawResult = typeof rawReport.reportData === 'string' ? JSON.parse(rawReport.reportData) : rawReport.reportData
      } catch (e) {}
    }

    reportDetail.value = rawReport
    resultDetail.value = rawResult

    const clusters = rawResult?.clusters || []
    if (Array.isArray(clusters) && clusters.length > 0) {
      // 优化项：对每个集群内的诊断检查项进行排序，将异常项（failed/warning/critical）排列在前
      clusters.forEach((c: any) => {
        if (Array.isArray(c.checks)) {
          c.checks.sort((a: any, b: any) => {
            const isAbnormalA = a.status !== 'passed' && a.status !== 'success'
            const isAbnormalB = b.status !== 'passed' && b.status !== 'success'
            if (isAbnormalA && !isAbnormalB) return -1
            if (!isAbnormalA && isAbnormalB) return 1
            return 0
          })
        }
      })
      activeCollapse.value = clusters.map((c: any) => String(c.clusterId || c.clusterName))
    } else {
      activeCollapse.value = []
    }
    detailDialogVisible.value = true
  } catch (error) {
    ElMessage.error('获取报告详情失败')
  }
}

// 导出 CSV 报告表格
const exportReportCSV = (id: number) => {
  const exportUrl = `/api/v1/plugins/monitor/inspections/reports/${id}/export`
  window.open(exportUrl, '_blank')
}

const handleDeleteReport = async (id: number) => {
  try {
    await request({
      url: `/api/v1/plugins/monitor/inspections/reports/${id}`,
      method: 'delete'
    })
    ElMessage.success('报告已彻底删除')
    loadReports()
  } catch (error) {
    ElMessage.error('删除报告失败')
  }
}

const handleClearReports = async () => {
  try {
    await request({
      url: '/api/v1/plugins/monitor/inspections/reports/clean',
      method: 'delete',
      params: { keepDays: 7 }
    })
    ElMessage.success('已清空 7 天前的历史巡检报告')
    loadReports()
  } catch (error) {
    ElMessage.error('清理失败')
  }
}

const handleClearQuickReports = async () => {
  try {
    await request({
      url: '/api/v1/plugins/monitor/inspections/reports/clean',
      method: 'delete',
      params: { scheduleType: 'quick' }
    })
    ElMessage.success('已清空历史快速巡检记录')
    loadReports()
  } catch (error) {
    ElMessage.error('清理失败')
  }
}

const runManualInspection = () => {
  manualDialogVisible.value = true
}

const executeManualInspection = async () => {
  executing.value = true
  try {
    const checkItems = availableCheckItems
      .filter(item => manualForm.value.checkItems.includes(item.name))
      .map(item => ({
        category: 'cluster',
        name: item.name,
        enabled: true,
        severity: 'warning',
        description: item.description
      }))

    await request({
      url: '/api/v1/plugins/monitor/inspections/run',
      method: 'post',
      data: { checkItems }
    })
    ElMessage.success('巡检任务已提交')
    manualDialogVisible.value = false
    setTimeout(() => {
      loadReports()
    }, 2000)
  } catch (error) {
    ElMessage.error('发起巡检失败')
  } finally {
    executing.value = false
  }
}

const getScheduleTypeLabel = (type: string) => {
  const labels: Record<string, string> = {
    quick: '1小时快速巡检',
    hourly: '6小时深度巡检',
    daily: '⭐ 每日巡检日报',
    manual: '手动巡检'
  }
  return labels[type] || type || '巡检'
}

const getScheduleTypeTag = (type: string) => {
  const tags: Record<string, string> = {
    quick: 'success',
    hourly: 'warning',
    daily: 'danger',
    manual: 'info'
  }
  return tags[type] || 'info'
}

const getHealthLevelLabel = (_level: string, score?: number) => {
  if (score !== undefined && score !== null) {
    if (score >= 90) return '优良 (Healthy)'
    if (score >= 70) return '警告 (Warning)'
    return '严重 (Critical)'
  }
  return '优良 (Healthy)'
}

const getHealthLevelTag = (_level: string, score?: number) => {
  if (score !== undefined && score !== null) {
    return score >= 90 ? 'success' : score >= 70 ? 'warning' : 'danger'
  }
  return 'success'
}

const getScoreColor = (score: number) => {
  if (score >= 90) return '#10b981'
  if (score >= 70) return '#f59e0b'
  return '#ef4444'
}

const getStatusLabel = (status: string) => {
  return status === 'passed' ? '通过' : status === 'warning' ? '警告' : '失败'
}

const getStatusTag = (status: string) => {
  return status === 'passed' ? 'success' : status === 'warning' ? 'warning' : 'danger'
}

const formatTime = (t: string) => {
  if (!t) return '-'
  return new Date(t).toLocaleString('zh-CN')
}

onMounted(() => {
  loadReports()
  loadLatestReport()
})
</script>

<style scoped lang="scss">
.inspection-report {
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
      color: #18181B;
    }
  }

  .daily-report-banner {
    margin-bottom: 16px;

    .daily-card {
      background: #FAFAFA;
      border: 1px solid #bbf7d0;

      .daily-header {
        display: flex;
        justify-content: space-between;
        align-items: center;

        .daily-title {
          display: flex;
          align-items: center;
          font-size: 16px;
          color: #166534;

          .badge-icon {
            font-size: 18px;
            margin-right: 6px;
          }
        }
      }

      .daily-body {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 24px;
        padding: 8px 0;

        .score-box {
          display: flex;
          align-items: baseline;
          gap: 4px;

          .score-val {
            font-size: 40px;
            font-weight: 800;
            line-height: 1;
          }

          .score-unit {
            font-size: 13px;
            color: #71717A;
          }
        }

        .daily-metrics {
          display: flex;
          gap: 32px;

          .metric-item {
            display: flex;
            flex-direction: column;

            .m-label {
              font-size: 12px;
              color: #71717A;
              margin-bottom: 4px;
            }

            .m-val {
              font-size: 16px;
              font-weight: 600;
              color: #18181B;

              &.success { color: #16a34a; }
              &.warning { color: #d97706; }
              &.danger { color: #dc2626; }
            }
          }
        }
      }
    }
  }

  .check-result {
    span {
      margin-right: 12px;
      font-size: 13px;

      &.success { color: #16a34a; font-weight: 500; }
      &.warning { color: #d97706; font-weight: 500; }
      &.danger { color: #dc2626; font-weight: 600; }
    }
  }

  .report-detail {
    .score-display {
      font-size: 44px;
      font-weight: 800;
    }
  }
}
</style>
