<template>
  <div class="monitor-dashboard-page">
    <section class="dashboard-hero">
      <div class="dashboard-title-group">
        <div class="dashboard-title-icon">
          <el-icon><DataAnalysis /></el-icon>
        </div>
        <div>
          <h2>监控面板</h2>
          <p>实时监控系统状态，聚合规则、故障中心、数据源和告警事件</p>
        </div>
      </div>
      <div style="display: flex; align-items: center; gap: 16px;">
        <div style="display: flex; align-items: center; gap: 6px;">
          <span style="font-size: 13px; opacity: 0.85;">自动刷新:</span>
          <el-select v-model="autoRefreshInterval" size="small" style="width: 100px;" @change="setupAutoRefresh">
            <el-option label="关闭" :value="0" />
            <el-option label="15秒" :value="15" />
            <el-option label="30秒 (推荐)" :value="30" />
            <el-option label="60秒" :value="60" />
            <el-option label="5分钟" :value="300" />
          </el-select>
        </div>
        <el-tag
          :type="wsConnected ? 'success' : 'info'"
          size="small"
          effect="dark"
          style="cursor: pointer;"
          :title="wsConnected ? 'WebSocket 实时推送已连接' : '点击重新连接 WebSocket'"
          @click="initWebSocket"
        >
          {{ wsConnected ? 'WebSocket 推送已连接' : 'WebSocket 未连接 (点击重连)' }}
        </el-tag>
        <div class="hero-clock">
          <span>{{ todayText }}</span>
          <strong>{{ clockText }}</strong>
        </div>
      </div>
    </section>

    <!-- 集群节点存活实时看板 (按集群归纳) -->
    <section class="dashboard-panel node-status-panel" style="margin-bottom: 20px; padding: 20px; background: #fff; border-radius: 8px; border: 1px solid #eaedf1;">
      <div class="panel-head" style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 14px;">
        <div>
          <h3 style="margin: 0; font-size: 16px; font-weight: 600; color: #1f2937;">集群节点存活看板 (按集群归纳)</h3>
          <p style="margin: 4px 0 0 0; font-size: 12px; color: #6b7280;">按 K8s 集群聚合展示 Prometheus 节点指标与存活状态 (绿色=正常，红色=离线/异常)</p>
        </div>
        <div style="display: flex; gap: 8px; align-items: center;">
          <el-tag type="info" size="small">已接入 {{ clusterGroupList.length }} 个集群</el-tag>
          <el-button size="small" type="danger" plain @click="openHistoryDrawer">
            <el-icon><Clock /></el-icon>
            离线历史与报表
          </el-button>
          <el-button size="small" @click="fetchNodeStatuses" :loading="nodeLoading">
            <el-icon><Refresh /></el-icon>
            刷新节点状态
          </el-button>
        </div>
      </div>

      <div v-loading="nodeLoading">
        <div v-if="!clusterGroupList.length" class="empty-active" style="text-align: center; color: #9ca3af; padding: 24px;">
          未检测到节点数据（请在数据源管理中配置并启用各集群的 Prometheus 数据源）
        </div>

        <div v-else style="display: flex; flex-direction: column; gap: 12px;">
          <div v-for="group in clusterGroupList" :key="group.cluster" style="border: 1px solid #e5e7eb; border-radius: 8px; overflow: hidden; background: #fff;">
            <!-- 集群头部栏 -->
            <div
              style="display: flex; justify-content: space-between; align-items: center; padding: 12px 16px; background: #f8fafc; border-bottom: 1px solid #e5e7eb; cursor: pointer;"
              @click="toggleClusterExpand(group.cluster)"
            >
              <div style="display: flex; align-items: center; gap: 10px; min-width: 0;">
                <el-icon style="color: #3b82f6; font-size: 16px; flex-shrink: 0;"><Connection /></el-icon>
                <strong style="font-size: 14px; color: #1f2937; white-space: nowrap;">{{ group.cluster }}</strong>
                <el-tag size="small" :type="group.nodes.length === 0 ? 'info' : (group.offlineCount === 0 ? 'success' : 'danger')" effect="dark" style="flex-shrink: 0;">
                  {{ group.nodes.length === 0 ? '未检测到节点' : (group.offlineCount === 0 ? '全节点正常' : `${group.offlineCount} 节点离线`) }}
                </el-tag>
              </div>
              <div style="display: flex; align-items: center; gap: 16px;">
                <!-- 进度条摘要 -->
                <div v-if="group.nodes.length > 0" style="display: flex; align-items: center; gap: 8px; font-size: 12px; color: #6b7280;">
                  <span>节点总数: <b style="color: #1f2937;">{{ group.nodes.length }}</b></span>
                  <span style="color: #16a34a; font-weight: 600;">{{ group.onlineCount }} 正常</span>
                  <span v-if="group.offlineCount > 0" style="color: #dc2626; font-weight: 600;">{{ group.offlineCount }} 离线</span>
                  <!-- 健康度进度条 -->
                  <div style="width: 80px; height: 6px; background: #fee2e2; border-radius: 99px; overflow: hidden;">
                    <div :style="{ width: `${group.nodes.length ? Math.round(group.onlineCount / group.nodes.length * 100) : 100}%`, height: '100%', background: group.offlineCount === 0 ? '#22c55e' : '#ef4444', borderRadius: '99px', transition: 'width 0.3s' }"></div>
                  </div>
                  <span style="font-size: 11px; color: #9ca3af;">{{ group.nodes.length ? Math.round(group.onlineCount / group.nodes.length * 100) : 100 }}%</span>
                </div>
                <el-icon style="color: #9ca3af; font-size: 12px; transition: transform 0.2s;" :style="{ transform: isClusterExpanded(group.cluster) ? 'rotate(180deg)' : 'rotate(0deg)' }"><ArrowDown /></el-icon>
              </div>
            </div>

            <!-- 空节点提示 -->
            <div v-if="!group.nodes.length && isClusterExpanded(group.cluster)" style="color: #6b7280; font-size: 12px; padding: 14px 16px; background: #ffffff; line-height: 1.6;">
              <div style="font-weight: 600; color: #374151; margin-bottom: 4px; display: flex; align-items: center; gap: 4px;">
                <el-icon style="color: #eab308; font-size: 15px;"><Warning /></el-icon>
                <span>数据源连接成功，但 Prometheus 未查询到关联节点指标 (节点总数: 0)</span>
              </div>
              <div>联机检测已检索了 <code>kube_node_info</code> / <code>node_uname_info</code> / <code>up</code>。若持续显示 0 节点，请排查：</div>
              <ul style="margin: 4px 0 0 18px; padding: 0;">
                <li>确认集群中的 NodeExporter 或 kube-state-metrics 服务已正常运行并被 Prometheus 抓取；</li>
                <li>前往 <router-link to="/monitor/datasources" style="color: #2563eb; text-decoration: underline; font-weight: 500;">数据源管理</router-link>，找到 <b>{{ group.cluster }}</b> 点击【查询测试】(输入 <code>kube_node_info</code> 验证)。</li>
              </ul>
            </div>

            <!-- 节点详情（展开状态） -->
            <div v-else-if="group.nodes.length > 0 && isClusterExpanded(group.cluster)" style="padding: 12px 16px;">
              <!-- 大集群：紧凑 IP 点阵 -->
              <div v-if="group.nodes.length > 16" style="display: flex; flex-wrap: wrap; gap: 6px;">
                <el-tooltip
                  v-for="node in group.nodes"
                  :key="node.key"
                  :content="`${node.nodeIP}  |  ${node.instance}  |  ${node.job}  |  ${node.status === 1 ? '正常' : '离线 (点击查看离线历史)'}`"
                  placement="top"
                >
                  <div
                    @click="openHistoryForNode(group.cluster, node.nodeIP)"
                    :style="{
                      width: '28px', height: '28px', borderRadius: '50%', cursor: 'pointer',
                      background: node.status === 1 ? '#22c55e' : '#ef4444',
                      border: node.status === 1 ? '2px solid #16a34a' : '2px solid #dc2626',
                      display: 'flex', alignItems: 'center', justifyContent: 'center',
                      fontSize: '9px', color: '#fff', fontWeight: '700',
                      boxShadow: node.status === 1 ? '0 1px 3px rgba(34,197,94,.4)' : '0 1px 3px rgba(239,68,68,.4)'
                    }"
                  >
                    {{ node.status === 1 ? '●' : '✕' }}
                  </div>
                </el-tooltip>
                <div style="width: 100%; margin-top: 8px; font-size: 11px; color: #9ca3af; display: flex; align-items: center; gap: 6px;">
                  <span style="display:inline-flex;align-items:center;gap:3px;"><span style="width:10px;height:10px;border-radius:50%;background:#22c55e;display:inline-block;"></span> 正常</span>
                  <span style="display:inline-flex;align-items:center;gap:3px;"><span style="width:10px;height:10px;border-radius:50%;background:#ef4444;display:inline-block;"></span> 离线</span>
                  <span style="margin-left:4px;">悬浮可查看详情，点击节点可直接调出其离线溯源流水</span>
                </div>
              </div>
              <!-- 小集群：卡片列表 -->
              <div v-else style="display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 8px;">
                <div
                  v-for="node in group.nodes"
                  :key="node.key"
                  @click="openHistoryForNode(group.cluster, node.nodeIP)"
                  :style="{
                    padding: '8px 12px',
                    borderRadius: '6px',
                    border: node.status === 1 ? '1px solid #bbf7d0' : '1px solid #fecaca',
                    background: node.status === 1 ? '#f0fdf4' : '#fef2f2',
                    display: 'flex', justifyContent: 'space-between', alignItems: 'center',
                    cursor: 'pointer'
                  }"
                  :title="'点击查看该节点历史记录'"
                >
                  <div style="min-width: 0;">
                    <div style="font-weight: 600; font-size: 13px; color: #1f2937; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">{{ node.nodeIP || node.instance }}</div>
                    <div style="font-size: 11px; color: #6b7280; margin-top: 1px;">{{ node.job }}</div>
                  </div>
                  <el-tag :type="node.status === 1 ? 'success' : 'danger'" effect="dark" size="small" style="flex-shrink:0; margin-left:6px;">
                    {{ node.status === 1 ? '正常' : '离线' }}
                  </el-tag>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="dashboard-stat-grid">
      <article class="dashboard-stat-card">
        <div class="stat-icon stat-blue"><el-icon><Warning /></el-icon></div>
        <div>
          <span>告警规则</span>
          <strong>{{ stats.totalRules || rules.length }}</strong>
          <em>{{ stats.enabledRules || enabledRuleCount }} 条启用</em>
        </div>
      </article>
      <article class="dashboard-stat-card">
        <div class="stat-icon stat-amber"><el-icon><FirstAidKit /></el-icon></div>
        <div>
          <span>故障中心</span>
          <strong>{{ faultCenters.length }}</strong>
          <em>{{ activeFaultCenterCount }} 个存在活跃事件</em>
        </div>
      </article>
      <article class="dashboard-stat-card">
        <div class="stat-icon stat-green"><el-icon><Connection /></el-icon></div>
        <div>
          <span>数据源</span>
          <strong>{{ dataSources.length }}</strong>
          <em>{{ normalSourceCount }} 个连接正常</em>
        </div>
      </article>
      <article class="dashboard-stat-card distribution-card">
        <div class="stat-icon stat-red"><el-icon><Bell /></el-icon></div>
        <div>
          <span>告警分布</span>
          <div class="stat-distribution">
            <em v-for="item in severityDistribution" :key="item.name">
              <i :class="`dot-${item.name.toLowerCase()}`"></i>
              {{ item.name }}
              <b>{{ item.value }}</b>
            </em>
          </div>
        </div>
      </article>
    </section>

    <section class="dashboard-main-grid">
      <article class="dashboard-panel trend-panel">
        <div class="panel-head">
          <div>
            <h3>告警通知趋势</h3>
            <p>按最近 7 天和等级聚合事件数量</p>
          </div>
          <el-button @click="loadAll">
            <el-icon><Refresh /></el-icon>
            刷新
          </el-button>
        </div>
        <div ref="trendChartRef" class="trend-chart"></div>
      </article>

      <article class="dashboard-panel active-panel">
        <div class="panel-head stacked">
          <div>
            <h3>最近活跃告警</h3>
            <p>实时事件监控 · {{ stats.unresolvedEvents || activeEvents.length }} 条未恢复</p>
          </div>
          <el-select v-model="selectedFaultCenterId" clearable placeholder="全部故障中心" @change="loadActiveEvents">
            <el-option v-for="center in faultCenters" :key="center.id" :label="center.name" :value="center.id" />
          </el-select>
        </div>
        <div v-loading="activeLoading" class="active-list">
          <div v-if="!activeEvents.length" class="empty-active">暂无活跃告警</div>
          <article v-for="event in activeEvents" :key="event.id" class="active-event">
            <el-tag :type="getSeverityTag(event.severity)" effect="dark">{{ getSeverityName(event.severity) }}</el-tag>
            <div>
              <strong>{{ event.ruleName || '-' }}</strong>
              <p>{{ getFaultCenterName(event.faultCenterId) }} · {{ formatDateTime(event.startedAt) }}</p>
            </div>
          </article>
        </div>
      </article>
    </section>

    <section class="dashboard-bottom-grid">
      <article class="dashboard-panel">
        <div class="panel-head">
          <div>
            <h3>数据源状态</h3>
            <p>接入端连接健康度</p>
          </div>
        </div>
        <div class="source-status-list">
          <div v-for="source in dataSources.slice(0, 6)" :key="source.id" class="source-status-item">
            <span>{{ source.name }}</span>
            <em>{{ getTypeName(source.type) }}</em>
            <el-tag :type="source.status === 'normal' ? 'success' : source.status === 'abnormal' ? 'danger' : 'info'" effect="light">
              {{ source.status === 'normal' ? '正常' : source.status === 'abnormal' ? '异常' : '未测试' }}
            </el-tag>
          </div>
          <div v-if="!dataSources.length" class="empty-active">暂无数据源</div>
        </div>
      </article>

      <article class="dashboard-panel">
        <div class="panel-head">
          <div>
            <h3>等级分布</h3>
            <p>近期事件按 P0/P1/P2 统计</p>
          </div>
        </div>
        <div class="severity-distribution">
          <div v-for="item in severityDistribution" :key="item.name" class="severity-row">
            <span><i :class="`dot-${item.name.toLowerCase()}`"></i>{{ item.name }}</span>
            <strong>{{ item.value }}</strong>
            <em><b :style="{ width: `${item.percent}%` }"></b></em>
          </div>
        </div>
      </article>
    </section>

    <!-- 节点离线历史追溯与导出抽屉 -->
    <el-drawer
      v-model="historyDrawerVisible"
      title="集群节点离线与恢复历史流水追溯"
      size="920px"
      :destroy-on-close="false"
    >
      <div style="display: flex; flex-direction: column; height: 100%;">
        <!-- 筛选条件栏 -->
        <div style="background: #f8fafc; padding: 14px 16px; border-radius: 8px; border: 1px solid #e2e8f0; margin-bottom: 16px;">
          <el-form :inline="true" :model="historyQuery" size="small" style="margin-bottom: -10px;">
            <el-form-item label="所属集群">
              <el-select v-model="historyQuery.cluster" clearable placeholder="全部集群" style="width: 140px;" @change="fetchHistoryList(1)">
                <el-option v-for="g in clusterGroupList" :key="g.cluster" :label="g.cluster" :value="g.cluster" />
              </el-select>
            </el-form-item>
            <el-form-item label="节点 IP">
              <el-input v-model="historyQuery.nodeIP" clearable placeholder="模糊搜索 IP" style="width: 130px;" @keyup.enter="fetchHistoryList(1)" />
            </el-form-item>
            <el-form-item label="事件类型">
              <el-select v-model="historyQuery.eventType" clearable placeholder="全部事件" style="width: 100px;" @change="fetchHistoryList(1)">
                <el-option label="全部" value="" />
                <el-option label="离线" value="offline" />
                <el-option label="已恢复" value="recovered" />
              </el-select>
            </el-form-item>
            <el-form-item label="时间范围">
              <el-date-picker
                v-model="historyDateRange"
                type="datetimerange"
                range-separator="至"
                start-placeholder="开始时间"
                end-placeholder="结束时间"
                value-format="YYYY-MM-DD HH:mm:ss"
                style="width: 280px;"
                @change="handleHistoryDateChange"
              />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" @click="fetchHistoryList(1)" :loading="historyLoading">
                <el-icon><Search /></el-icon>
                查询
              </el-button>
              <el-button @click="resetHistoryQuery">
                <el-icon><Refresh /></el-icon>
                重置
              </el-button>
              <el-button type="success" plain @click="handleExportCSV" :loading="exportLoading">
                <el-icon><Download /></el-icon>
                导出 CSV 报表
              </el-button>
            </el-form-item>
          </el-form>
        </div>

        <!-- 历史事件列表 -->
        <div style="flex: 1; min-height: 0;">
          <el-table
            :data="historyList"
            v-loading="historyLoading"
            border
            stripe
            size="small"
            style="width: 100%; height: 100%;"
            height="100%"
          >
            <el-table-column prop="id" label="ID" width="70" align="center" />
            <el-table-column prop="startedAt" label="发生时间" width="160">
              <template #default="{ row }">
                <span style="font-family: monospace; font-size: 12px;">{{ formatDateTime(row.startedAt) }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="cluster" label="所属集群" min-width="120" show-overflow-tooltip>
              <template #default="{ row }">
                <el-tag size="small" type="info" effect="plain">{{ row.cluster }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="nodeIP" label="节点 IP" width="130">
              <template #default="{ row }">
                <strong style="color: #1f2937;">{{ row.nodeIP }}</strong>
              </template>
            </el-table-column>
            <el-table-column prop="eventType" label="事件类型" width="90" align="center">
              <template #default="{ row }">
                <el-tag v-if="row.eventType === 'offline'" type="danger" effect="dark" size="small">
                  🔴 离线
                </el-tag>
                <el-tag v-else type="success" effect="dark" size="small">
                  🟢 已恢复
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="reason" label="离线原因 / 状态" min-width="150" show-overflow-tooltip>
              <template #default="{ row }">
                <span :style="{ color: row.eventType === 'offline' ? '#dc2626' : '#16a34a', fontWeight: '500' }">
                  {{ row.reason || 'KubeletLost' }}
                </span>
                <div v-if="row.reasonDetail && row.reasonDetail !== row.reason" style="font-size: 11px; color: #9ca3af;">
                  {{ row.reasonDetail }}
                </div>
              </template>
            </el-table-column>
            <el-table-column label="持续时长" width="110">
              <template #default="{ row }">
                <span v-if="row.eventType === 'offline' && !row.endedAt" style="color: #ef4444; font-weight: 600;">
                  持续离线中
                </span>
                <span v-else style="color: #4b5563;">
                  {{ formatDuration(row.durationSeconds) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column prop="endedAt" label="恢复时间" width="160">
              <template #default="{ row }">
                <span v-if="row.endedAt" style="font-family: monospace; font-size: 12px; color: #16a34a;">
                  {{ formatDateTime(row.endedAt) }}
                </span>
                <span v-else style="color: #9ca3af;">-</span>
              </template>
            </el-table-column>
          </el-table>
        </div>

        <!-- 分页栏 -->
        <div style="margin-top: 14px; display: flex; justify-content: space-between; align-items: center;">
          <span style="font-size: 12px; color: #6b7280;">共检索到 <b>{{ historyTotal }}</b> 条状态变更记录</span>
          <el-pagination
            v-model:current-page="historyQuery.page"
            v-model:page-size="historyQuery.pageSize"
            :page-sizes="[10, 20, 50, 100]"
            layout="total, sizes, prev, pager, next"
            :total="historyTotal"
            size="small"
            @size-change="fetchHistoryList(1)"
            @current-change="fetchHistoryList"
          />
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import {
  ArrowDown,
  Bell,
  Clock,
  Connection,
  DataAnalysis,
  Download,
  FirstAidKit,
  Refresh,
  Search,
  Warning
} from '@element-plus/icons-vue'
import { ElMessage, ElNotification } from 'element-plus'
import { getWebSocketUrl } from '@/utils/websocket'
import {
  getMonitorAlertEventTrend,
  getMonitorAlertEventStats,
  getMonitorAlertEvents,
  getMonitorAlertRules,
  getMonitorDataSources,
  getMonitorFaultCenters,
  queryMonitorDataSource,
  getClusterNodesStatus,
  getNodeOfflineEvents,
  exportNodeOfflineEventsUrl,
  type MonitorAlertEvent,
  type MonitorAlertEventStats,
  type MonitorAlertEventTrendPoint,
  type MonitorAlertRule,
  type MonitorDataSource,
  type MonitorFaultCenter,
  type NodeOfflineEventItem,
  type NodeOfflineEventQueryParams
} from '@/api/monitor-datasource'

const rules = ref<MonitorAlertRule[]>([])
const dataSources = ref<MonitorDataSource[]>([])
const faultCenters = ref<MonitorFaultCenter[]>([])
const activeEvents = ref<MonitorAlertEvent[]>([])
const trendData = ref<MonitorAlertEventTrendPoint[]>([])
const activeLoading = ref(false)
const selectedFaultCenterId = ref<number>()
const trendChartRef = ref<HTMLElement>()
const now = ref(new Date())
let trendChart: echarts.ECharts | null = null
let clockTimer: ReturnType<typeof setInterval> | undefined

const stats = ref<MonitorAlertEventStats>({
  totalRules: 0,
  enabledRules: 0,
  firingRules: 0,
  pendingRules: 0,
  todayEvents: 0,
  unresolvedEvents: 0
})

const enabledRuleCount = computed(() => rules.value.filter(item => item.enabled).length)
const normalSourceCount = computed(() => dataSources.value.filter(item => item.status === 'normal').length)
const activeFaultCenterCount = computed(() => new Set(activeEvents.value.map(item => item.faultCenterId).filter(Boolean)).size)

const todayText = computed(() => {
  const date = now.value
  const week = ['星期日', '星期一', '星期二', '星期三', '星期四', '星期五', '星期六'][date.getDay()]
  return `${date.getFullYear()}年${date.getMonth() + 1}月${date.getDate()}日${week}`
})

const clockText = computed(() => {
  const date = now.value
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
})

const severityDistribution = computed(() => {
  const counts = { P0: 0, P1: 0, P2: 0 }
  trendData.value.forEach(item => {
    const key = normalizeSeverity(item.severity)
    counts[key] += Number(item.count || 0)
  })
  const max = Math.max(1, ...Object.values(counts))
  return Object.entries(counts).map(([name, value]) => ({ name, value, percent: Math.round(value / max * 100) }))
})

const normalizeSeverity = (severity?: string): 'P0' | 'P1' | 'P2' => {
  const value = String(severity || '').toLowerCase()
  if (value === 'p0' || value === 'critical') return 'P0'
  if (value === 'p2' || value === 'info') return 'P2'
  return 'P1'
}

const getSeverityName = (severity?: string) => normalizeSeverity(severity)
const getSeverityTag = (severity?: string) => {
  const value = normalizeSeverity(severity)
  if (value === 'P0') return 'danger'
  if (value === 'P1') return 'warning'
  return 'success'
}

const getTypeName = (type?: string) => {
  const map: Record<string, string> = {
    prometheus: 'Prometheus',
    victoriametrics: 'VictoriaMetrics',
    loki: 'Loki',
    elasticsearch: 'Elasticsearch'
  }
  return type ? map[type] || type : '-'
}

const getFaultCenterName = (id?: number) => {
  return faultCenters.value.find(item => item.id === id)?.name || '-'
}

const getEventTimeValue = (value?: string) => {
  const date = value ? new Date(value) : undefined
  return date && !Number.isNaN(date.getTime()) ? date.getTime() : 0
}

const sortEventsByStartedAtDesc = (events: MonitorAlertEvent[]) => {
  return [...events].sort((a, b) => {
    const diff = getEventTimeValue(b.startedAt) - getEventTimeValue(a.startedAt)
    if (diff !== 0) return diff
    return (b.id || 0) - (a.id || 0)
  })
}

const formatDate = (date: Date) => {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

const formatDateTime = (value?: string) => {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

const recentDays = () => {
  return Array.from({ length: 7 }).map((_, index) => {
    const date = new Date()
    date.setDate(date.getDate() - (6 - index))
    return formatDate(date)
  })
}

const renderTrendChart = async () => {
  await nextTick()
  if (!trendChartRef.value) return
  if (!trendChart) trendChart = echarts.init(trendChartRef.value)
  const days = recentDays()
  const seriesData = {
    P0: days.map(() => 0),
    P1: days.map(() => 0),
    P2: days.map(() => 0)
  }
  trendData.value.forEach(item => {
    const day = String(item.date || '').slice(0, 10)
    const index = days.indexOf(day)
    if (index < 0) return
    seriesData[normalizeSeverity(item.severity)][index] += Number(item.count || 0)
  })
  trendChart.setOption({
    color: ['#ef4444', '#f59e0b', '#22c55e'],
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#fff',
      borderColor: '#e5e9f2',
      borderWidth: 1,
      textStyle: { color: '#111827' },
      extraCssText: 'box-shadow: 0 12px 28px rgba(15, 23, 42, .12); border-radius: 8px;'
    },
    grid: { left: 42, right: 24, top: 28, bottom: 46 },
    legend: {
      bottom: 0,
      icon: 'circle',
      textStyle: { color: '#667085' }
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: days.map(day => day.slice(5)),
      axisLine: { lineStyle: { color: '#d8dee9' } },
      axisTick: { show: false },
      axisLabel: { color: '#667085' }
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      axisLabel: { color: '#667085' },
      splitLine: { lineStyle: { color: '#edf1f7' } }
    },
    series: [
      { name: 'P0', type: 'line', smooth: true, symbolSize: 7, lineStyle: { width: 2 }, areaStyle: { opacity: 0.18 }, data: seriesData.P0 },
      { name: 'P1', type: 'line', smooth: true, symbolSize: 7, lineStyle: { width: 2 }, areaStyle: { opacity: 0.2 }, data: seriesData.P1 },
      { name: 'P2', type: 'line', smooth: true, symbolSize: 7, lineStyle: { width: 2 }, areaStyle: { opacity: 0.08 }, data: seriesData.P2 }
    ]
  })
  trendChart.resize()
}

const loadActiveEvents = async () => {
  activeLoading.value = true
  try {
    const result = await getMonitorAlertEvents({
      page: 1,
      pageSize: 8,
      scope: 'active',
      faultCenterId: selectedFaultCenterId.value,
      sort: 'started_at'
    })
    activeEvents.value = sortEventsByStartedAtDesc(result?.list || [])
  } finally {
    activeLoading.value = false
  }
}

const unwrapArray = (result: any) => {
  if (Array.isArray(result)) return result
  if (Array.isArray(result?.data)) return result.data
  if (Array.isArray(result?.list)) return result.list
  if (Array.isArray(result?.data?.datasources)) return result.data.datasources
  if (Array.isArray(result?.data?.rules)) return result.data.rules
  if (Array.isArray(result?.data?.faultCenters)) return result.data.faultCenters
  if (Array.isArray(result?.data?.list)) return result.data.list
  if (Array.isArray(result?.data?.items)) return result.data.items
  return []
}

import { ElNotification } from 'element-plus'

const autoRefreshInterval = ref(30)
let autoRefreshTimer: ReturnType<typeof setInterval> | undefined
const wsConnected = ref(false)
let wsClient: WebSocket | null = null

const nodeLoading = ref(false)

// 集群展开/折叠状态：undefined = 自动（小集群展开，大集群折叠）
const clusterExpandMap = ref<Record<string, boolean>>({})

const isClusterExpanded = (cluster: string): boolean => {
  if (cluster in clusterExpandMap.value) return clusterExpandMap.value[cluster]
  // 默认：节点数 > 16 则折叠，否则展开
  const group = clusterGroupList.value.find(g => g.cluster === cluster)
  return !group || group.nodes.length <= 16
}

const toggleClusterExpand = (cluster: string) => {
  clusterExpandMap.value = { ...clusterExpandMap.value, [cluster]: !isClusterExpanded(cluster) }
}

interface NodeStatusItem {
  key: string
  cluster: string
  /** 去除端口后的纯 IP 或节点名 */
  nodeIP: string
  /** 原始 instance 标签值（含端口） */
  instance: string
  job: string
  status: number
}

interface ClusterGroup {
  cluster: string
  onlineCount: number
  offlineCount: number
  nodes: NodeStatusItem[]
}

const nodeList = ref<NodeStatusItem[]>([])

const isPromType = (type?: string) => {
  const t = String(type || '').toLowerCase()
  return t === 'prometheus' || t === 'victoriametrics' || t.includes('prom')
}

/** 从 instance 字段中提取纯 IP/主机名（去掉 :port 部分） */
const extractNodeIP = (instance: string): string => {
  if (!instance) return instance
  // 处理 IPv6 [::1]:port 格式
  const ipv6Match = instance.match(/^(\[.+?\])(?::\d+)?$/)
  if (ipv6Match) return ipv6Match[1]
  // 处理普通 host:port
  const lastColon = instance.lastIndexOf(':')
  if (lastColon > 0 && /^\d+$/.test(instance.slice(lastColon + 1))) {
    return instance.slice(0, lastColon)
  }
  return instance
}

/** 判断是否为真正的节点级指标（排除 kube-state-metrics、apiserver 等非节点组件） */
const isNodeExporterJob = (job: string): boolean => {
  const j = (job || '').toLowerCase()
  // 排除非节点组件
  if (j.includes('kube-state') || j.includes('kube_state') ||
    j.includes('apiserver') || j.includes('controller') ||
    j.includes('scheduler') || j.includes('etcd') ||
    j.includes('cadvisor') || j.includes('coredns') ||
    j.includes('alertmanager') || j.includes('grafana') ||
    j.includes('prometheus') || j.includes('blackbox') ||
    j === 'kubelet') {
    return false
  }
  // 保留 node-exporter 和含 node 的 job
  return true
}

const clusterGroupList = ref<ClusterGroup[]>([])

const fetchNodeStatuses = async () => {
  nodeLoading.value = true
  try {
    const res: any = await getClusterNodesStatus()
    const groups = res?.data || res
    if (Array.isArray(groups)) {
      clusterGroupList.value = groups.map((g: any) => ({
        cluster: g.cluster || '默认集群',
        onlineCount: g.onlineCount || 0,
        offlineCount: g.offlineCount || 0,
        nodes: Array.isArray(g.nodes) ? g.nodes : []
      }))
    } else {
      clusterGroupList.value = []
    }
  } catch (e) {
    console.error('Fetch node status from backend error:', e)
  } finally {
    nodeLoading.value = false
  }
}

watch(dataSources, () => {
  fetchNodeStatuses()
}, { deep: true })

const setupAutoRefresh = () => {
  if (autoRefreshTimer) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = undefined
  }
  if (autoRefreshInterval.value > 0) {
    autoRefreshTimer = setInterval(() => {
      loadAll()
      fetchNodeStatuses()
    }, autoRefreshInterval.value * 1000)
  }
}

// ========== 节点离线历史追溯与导出状态与方法 ==========
const historyDrawerVisible = ref(false)
const historyLoading = ref(false)
const exportLoading = ref(false)
const historyList = ref<NodeOfflineEventItem[]>([])
const historyTotal = ref(0)
const historyDateRange = ref<[string, string] | null>(null)
const historyQuery = ref<NodeOfflineEventQueryParams>({
  cluster: '',
  nodeIP: '',
  eventType: '',
  startDate: '',
  endDate: '',
  page: 1,
  pageSize: 20
})

const openHistoryDrawer = () => {
  historyDrawerVisible.value = true
  fetchHistoryList(1)
}

const openHistoryForNode = (cluster?: string, nodeIP?: string) => {
  historyDrawerVisible.value = true
  historyQuery.value.cluster = cluster || ''
  historyQuery.value.nodeIP = nodeIP || ''
  historyQuery.value.eventType = ''
  historyQuery.value.startDate = ''
  historyQuery.value.endDate = ''
  historyDateRange.value = null
  fetchHistoryList(1)
}

const handleHistoryDateChange = (val: any) => {
  if (val && val.length === 2) {
    historyQuery.value.startDate = val[0]
    historyQuery.value.endDate = val[1]
  } else {
    historyQuery.value.startDate = ''
    historyQuery.value.endDate = ''
  }
  fetchHistoryList(1)
}

const resetHistoryQuery = () => {
  historyDateRange.value = null
  historyQuery.value = {
    cluster: '',
    nodeIP: '',
    eventType: '',
    startDate: '',
    endDate: '',
    page: 1,
    pageSize: 20
  }
  fetchHistoryList(1)
}

const fetchHistoryList = async (page?: number) => {
  if (page) {
    historyQuery.value.page = page
  }
  historyLoading.value = true
  try {
    const res: any = await getNodeOfflineEvents(historyQuery.value)
    const data = res?.data || res
    if (data && Array.isArray(data)) {
      historyList.value = data
      historyTotal.value = res?.total || data.length
    } else if (data && Array.isArray(data.list)) {
      historyList.value = data.list
      historyTotal.value = data.total || 0
    } else {
      historyList.value = []
      historyTotal.value = 0
    }
  } catch (e: any) {
    console.error('Fetch offline events history error:', e)
    ElMessage.error(e?.message || '获取离线历史记录失败')
  } finally {
    historyLoading.value = false
  }
}

const handleExportCSV = () => {
  exportLoading.value = true
  try {
    const url = exportNodeOfflineEventsUrl(historyQuery.value)
    const link = document.createElement('a')
    link.href = url
    link.setAttribute('download', `node_offline_events_${new Date().getTime()}.csv`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    ElMessage.success('已触发离线记录报表导出下载')
  } catch (e: any) {
    ElMessage.error('导出失败：' + (e?.message || '未知错误'))
  } finally {
    exportLoading.value = false
  }
}

const formatDuration = (sec?: number) => {
  if (!sec || sec <= 0) return '< 30秒'
  if (sec < 60) return `${sec} 秒`
  if (sec < 3600) return `${Math.floor(sec / 60)} 分 ${sec % 60} 秒`
  const hours = Math.floor(sec / 3600)
  const mins = Math.floor((sec % 3600) / 60)
  return `${hours} 小时 ${mins} 分`
}

let isComponentDestroyed = false
let reconnectTimer: any = null

const initWebSocket = () => {
  if (isComponentDestroyed) return
  if (wsClient && (wsClient.readyState === WebSocket.OPEN || wsClient.readyState === WebSocket.CONNECTING)) {
    return
  }

  const wsUrl = getWebSocketUrl('/api/v1/plugins/monitor/ws')
  try {
    wsClient = new WebSocket(wsUrl)
    wsClient.onopen = () => {
      wsConnected.value = true
    }
    wsClient.onclose = () => {
      wsConnected.value = false
      if (!isComponentDestroyed) {
        if (reconnectTimer) clearTimeout(reconnectTimer)
        reconnectTimer = setTimeout(initWebSocket, 5000)
      }
    }
    wsClient.onerror = () => {
      wsConnected.value = false
    }
    wsClient.onmessage = (event) => {
      try {
        const msg = JSON.parse(event.data)
        if (!msg) return

        // 1. 处理节点离线与恢复专属实时推送
        if (msg.type === 'node_status') {
          if (msg.status === 0) {
            // 节点离线：红色报警，duration: 0 保持常驻，直到用户手动关闭
            ElNotification({
              title: `【节点离线报警】${msg.cluster || '集群'}`,
              message: `节点 IP: ${msg.nodeIP}\n发生离线！原因: ${msg.reason || 'Kubelet失联'}\n时间: ${msg.startedAt || '刚刚'}`,
              type: 'error',
              duration: 0,
              position: 'top-right'
            })
          } else if (msg.status === 1) {
            // 节点恢复：绿色通知，8秒自动关闭
            ElNotification({
              title: `【节点恢复通知】${msg.cluster || '集群'}`,
              message: `节点 IP: ${msg.nodeIP}\n已恢复正常运行！\n离线持续: ${msg.durationText || msg.duration || '已恢复'}`,
              type: 'success',
              duration: 8000,
              position: 'top-right'
            })
          }
          fetchNodeStatuses()
          if (historyDrawerVisible.value) {
            fetchHistoryList()
          }
          return
        }

        // 2. 节点高载资源水位告警专属推送（前端防抖抑制：同一节点10分钟内不重复弹窗）
        if (msg.type === 'node_resource_alert') {
          const alertKey = `${msg.cluster || ''}_${msg.nodeIP || ''}_${msg.alertLevel || ''}`
          const now = Date.now()
          if (!(window as any).__nodeAlertToastMap) {
            ;(window as any).__nodeAlertToastMap = new Map<string, number>()
          }
          const toastMap: Map<string, number> = (window as any).__nodeAlertToastMap
          const lastTime = toastMap.get(alertKey) || 0

          // 仅在首次或距上次提醒超过10分钟时展示友好通知
          if (now - lastTime >= 10 * 60 * 1000) {
            toastMap.set(alertKey, now)
            ElNotification({
              title: msg.alertLevel === 'critical' ? `【严重超载告警】${msg.cluster || '集群'}` : `【资源预警通知】${msg.cluster || '集群'}`,
              message: `节点: ${msg.nodeIP}\nCPU: ${msg.cpuPercent ?? 0}%, 内存: ${msg.memoryPercent ?? 0}%\n等级: ${msg.alertLevel === 'critical' ? '🚨 严重 (≥85%)' : '⚠️ 警告 (≥75%)'}`,
              type: msg.alertLevel === 'critical' ? 'error' : 'warning',
              duration: 8000,
              position: 'top-right'
            })
          }
          fetchNodeStatuses()
          return
        }

        // 3. 常规业务告警事件实时推送
        ElNotification({
          title: '【告警实时推送】',
          message: msg.ruleName || msg.summary || '收到最新监控告警状态变更',
          type: msg.severity === 'P0' || msg.severity === 'critical' ? 'error' : 'warning',
          duration: 6000
        })
        loadAll()
        fetchNodeStatuses()
      } catch (e) {
        console.error('WS parse error', e)
      }
    }
  } catch (e) {
    console.error('WS connection error', e)
  }
}

const loadAll = async () => {
  const start = new Date()
  start.setDate(start.getDate() - 6)
  const startDate = formatDate(start)
  const endDate = formatDate(new Date())
  const [sourceResult, ruleResult, centerResult, statsResult, trendResult] = await Promise.all([
    getMonitorDataSources(),
    getMonitorAlertRules(),
    getMonitorFaultCenters(),
    getMonitorAlertEventStats().catch(() => null),
    getMonitorAlertEventTrend({ startDate, endDate })
  ])
  dataSources.value = unwrapArray(sourceResult)
  rules.value = unwrapArray(ruleResult)
  faultCenters.value = unwrapArray(centerResult)
  if (statsResult) stats.value = statsResult
  trendData.value = unwrapArray(trendResult)
  await loadActiveEvents()
  renderTrendChart()
  fetchNodeStatuses()
}

const handleResize = () => {
  trendChart?.resize()
}

onMounted(() => {
  loadAll()
  setupAutoRefresh()
  initWebSocket()
  clockTimer = setInterval(() => {
    now.value = new Date()
  }, 1000)
  window.addEventListener('resize', handleResize)
})

onBeforeUnmount(() => {
  isComponentDestroyed = true
  if (clockTimer) clearInterval(clockTimer)
  if (autoRefreshTimer) clearInterval(autoRefreshTimer)
  if (reconnectTimer) clearTimeout(reconnectTimer)
  if (wsClient) {
    wsClient.close()
    wsClient = null
  }
  window.removeEventListener('resize', handleResize)
  trendChart?.dispose()
})
</script>

<style scoped>
.monitor-dashboard-page {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 0;
  background: transparent;
  color: #111827;
}

.dashboard-hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: 18px 20px;
  border: 1px solid #e5e9f2;
  border-radius: 8px;
  background: #fff;
  box-shadow: none;
}

.dashboard-title-group {
  display: flex;
  align-items: center;
  gap: 16px;
  min-width: 0;
}

.dashboard-title-icon {
  width: 42px;
  height: 42px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  border: 1px solid #edf1f7;
  border-radius: 8px;
  background: #f8fafc;
  color: #111827;
  font-size: 22px;
}

.dashboard-hero h2 {
  margin: 0;
  color: #111827;
  font-size: 22px;
  font-weight: 750;
  line-height: 1.3;
}

.dashboard-hero p {
  margin: 4px 0 0;
  color: #667085;
  font-size: 13px;
  font-weight: 400;
}

.hero-clock {
  text-align: right;
  color: #344054;
  white-space: nowrap;
}

.hero-clock span {
  display: block;
  color: #667085;
  font-size: 13px;
  font-weight: 500;
}

.hero-clock strong {
  display: block;
  margin-top: 6px;
  color: #111827;
  font-size: 26px;
  font-weight: 780;
  line-height: 1;
}

.dashboard-stat-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.dashboard-stat-card {
  display: flex;
  align-items: center;
  gap: 14px;
  min-height: 108px;
  padding: 18px;
  border: 1px solid #e5e9f2;
  border-radius: 8px;
  background: #fff;
  box-shadow: none;
}

.stat-icon {
  width: 46px;
  height: 46px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  border-radius: 8px;
  font-size: 23px;
}

.stat-blue { background: #eef4ff; border: 1px solid #dbe8ff; color: #2563eb; }
.stat-amber { background: #fffbeb; border: 1px solid #fde68a; color: #d97706; }
.stat-green { background: #ecfdf3; border: 1px solid #bbf7d0; color: #16a34a; }
.stat-red { background: #fff1f2; border: 1px solid #fecdd3; color: #e11d48; }

.dashboard-stat-card span,
.dashboard-stat-card em {
  display: block;
  color: #667085;
  font-size: 13px;
  font-style: normal;
  font-weight: 500;
}

.dashboard-stat-card strong {
  display: block;
  margin: 7px 0;
  color: #111827;
  font-size: 32px;
  font-weight: 780;
  line-height: 1;
}

.stat-distribution {
  display: grid;
  gap: 8px;
  margin-top: 7px;
  min-width: 132px;
}

.stat-distribution em {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #344054;
  font-size: 13px;
}

.stat-distribution b {
  margin-left: auto;
  color: #111827;
  font-size: 14px;
  font-weight: 760;
}

.dashboard-main-grid {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(340px, 1fr);
  gap: 12px;
}

.dashboard-bottom-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.dashboard-panel {
  min-width: 0;
  padding: 18px;
  border: 1px solid #e5e9f2;
  border-radius: 8px;
  background: #fff;
  box-shadow: none;
}

.panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 14px;
}

.panel-head.stacked {
  align-items: stretch;
  flex-direction: column;
}

.panel-head h3 {
  margin: 0;
  color: #111827;
  font-size: 17px;
  font-weight: 780;
}

.panel-head p {
  margin: 4px 0 0;
  color: #667085;
  font-size: 13px;
  font-weight: 400;
}

.trend-chart {
  height: 356px;
}

.active-list,
.source-status-list,
.severity-distribution {
  display: grid;
  gap: 10px;
}

.active-event,
.source-status-item {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 58px;
  padding: 12px;
  border: 1px solid #edf1f7;
  border-radius: 8px;
  background: #fbfcfe;
}

.active-event div {
  min-width: 0;
}

.active-event strong,
.source-status-item span {
  display: block;
  overflow: hidden;
  color: #111827;
  font-size: 14px;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.active-event p,
.source-status-item em {
  margin: 4px 0 0;
  color: #667085;
  font-size: 12px;
  font-style: normal;
}

.source-status-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 140px auto;
}

.severity-row {
  display: grid;
  grid-template-columns: 80px 44px minmax(0, 1fr);
  align-items: center;
  gap: 12px;
  color: #344054;
  font-size: 14px;
}

.severity-row span {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 700;
}

.severity-row i {
  width: 8px;
  height: 8px;
  display: inline-block;
  border-radius: 999px;
}

.dot-p0 { background: #ef4444; }
.dot-p1 { background: #f59e0b; }
.dot-p2 { background: #22c55e; }

.severity-row strong {
  color: #111827;
  font-size: 15px;
}

.severity-row em {
  height: 8px;
  overflow: hidden;
  border-radius: 999px;
  background: #f2f4f7;
}

.severity-row b {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: #1677ff;
}

.empty-active {
  min-height: 120px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #98a2b3;
  border: 1px dashed #d0d5dd;
  border-radius: 8px;
  background: #fcfcfd;
}

@media (max-width: 1100px) {
  .dashboard-stat-grid,
  .dashboard-main-grid,
  .dashboard-bottom-grid {
    grid-template-columns: 1fr;
  }

  .monitor-dashboard-page {
    padding: 0;
  }

  .dashboard-hero {
    align-items: flex-start;
    flex-direction: column;
  }

  .hero-clock {
    text-align: left;
  }
}
</style>
