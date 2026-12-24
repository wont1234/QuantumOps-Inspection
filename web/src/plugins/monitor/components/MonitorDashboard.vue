<template>
  <div class="monitor-dashboard-page">
    <!-- 1. 顶部 48px 单行工程控制条（参考 Grafana / CloudMonitor） -->
    <header class="toolbar-strip">
      <div class="toolbar-left">
        <div class="toolbar-icon">
          <el-icon><DataAnalysis /></el-icon>
        </div>
        <h2 class="toolbar-title">监控总览</h2>
        <button
          type="button"
          class="live-pill"
          :class="wsConnected ? 'is-live' : 'is-offline'"
          :title="wsConnected ? 'WebSocket 实时推送已连接' : 'WebSocket 未连接，点击重连'"
          @click="initWebSocket"
        >
          <span class="live-dot" />
          <span>{{ wsConnected ? 'Live' : '点击重连' }}</span>
        </button>
        <span class="toolbar-meta">更新于 {{ lastUpdatedText }}</span>
      </div>

      <div class="toolbar-right">
        <div class="range-segmented" role="group" aria-label="告警趋势时间范围">
          <button
            v-for="item in rangeOptions"
            :key="item.days"
            type="button"
            class="range-btn"
            :class="{ active: trendDays === item.days }"
            @click="changeTrendDays(item.days)"
          >
            {{ item.label }}
          </button>
        </div>

        <div class="refresh-combo">
          <el-button size="small" :loading="refreshing" @click="refreshDashboard">
            <el-icon><Refresh /></el-icon>
            刷新
          </el-button>
          <el-select
            v-model="autoRefreshInterval"
            size="small"
            class="interval-select"
            aria-label="自动刷新周期"
            @change="setupAutoRefresh"
          >
            <el-option label="手动" :value="0" />
            <el-option label="15s" :value="15" />
            <el-option label="30s" :value="30" />
            <el-option label="60s" :value="60" />
            <el-option label="5m" :value="300" />
          </el-select>
        </div>

        <el-button size="small" @click="openHistoryDrawer">
          <el-icon><Clock /></el-icon>
          离线历史报表
        </el-button>

        <el-button size="small" type="primary" @click="router.push('/monitor/datasources')">
          <el-icon><Connection /></el-icon>
          数据源管理
        </el-button>
      </div>
    </header>

    <!-- 2. 首屏 KPI 指标带（4列无缝分隔，点击可下钻） -->
    <section class="kpi-strip" aria-label="核心观测指标">
      <button
        type="button"
        class="kpi-cell"
        :class="{ 'is-alert': unresolvedCount > 0 }"
        @click="router.push('/monitor/fault-centers')"
      >
        <div class="kpi-head">
          <span class="kpi-label">未恢复活跃告警</span>
          <el-icon class="kpi-icon" :class="unresolvedCount > 0 ? 'tone-danger' : 'tone-muted'">
            <Bell />
          </el-icon>
        </div>
        <div class="kpi-value-row">
          <strong class="kpi-value" :class="{ 'tone-danger': unresolvedCount > 0 }">{{ unresolvedCount }}</strong>
          <span class="kpi-sub">今日累计 {{ stats.todayEvents || 0 }}</span>
        </div>
        <div class="kpi-foot">
          <span class="sev-chip is-p0">P0 {{ severityCounts.P0 }}</span>
          <span class="sev-chip is-p1">P1 {{ severityCounts.P1 }}</span>
          <span class="kpi-link">查看故障中心 →</span>
        </div>
      </button>

      <button
        type="button"
        class="kpi-cell"
        :class="{ 'is-alert': totalOfflineNodes > 0 }"
        @click="focusAbnormalNodes"
      >
        <div class="kpi-head">
          <span class="kpi-label">集群节点健康率</span>
          <el-icon class="kpi-icon" :class="totalOfflineNodes > 0 ? 'tone-danger' : abnormalClusterCount || !totalNodes ? 'tone-warning' : 'tone-success'">
            <Monitor />
          </el-icon>
        </div>
        <div class="kpi-value-row">
          <strong class="kpi-value">{{ nodeHealthRate }}</strong>
          <span class="kpi-sub">{{ totalOnlineNodes }} 在线 · 共 {{ totalNodes }}</span>
        </div>
        <div class="kpi-foot">
          <span v-if="totalOfflineNodes > 0" class="tone-danger-text">{{ totalOfflineNodes }} 节点未就绪</span>
          <span v-else-if="abnormalClusterCount" class="text-amber-700">{{ abnormalClusterCount }} 集群采集异常</span>
          <span v-else-if="totalNodes" class="tone-success-text">{{ clusterGroupList.length }} 集群全部在线</span>
          <span v-else>暂无节点快照</span>
          <span class="kpi-link">{{ abnormalClusterCount > 0 ? '筛选异常 →' : '查看点阵 →' }}</span>
        </div>
      </button>

      <button type="button" class="kpi-cell" @click="router.push('/monitor/rules')">
        <div class="kpi-head">
          <span class="kpi-label">告警规则</span>
          <el-icon class="kpi-icon tone-muted"><Warning /></el-icon>
        </div>
        <div class="kpi-value-row">
          <strong class="kpi-value">{{ stats.enabledRules || enabledRuleCount }}</strong>
          <span class="kpi-sub">/ {{ stats.totalRules || rules.length }} 总规则</span>
        </div>
        <div class="kpi-foot">
          <span>触发中 {{ stats.firingRules || 0 }} 条</span>
          <span class="kpi-link">规则配置 →</span>
        </div>
      </button>

      <button type="button" class="kpi-cell" @click="router.push('/monitor/datasources')">
        <div class="kpi-head">
          <span class="kpi-label">数据源连通</span>
          <el-icon class="kpi-icon" :class="abnormalSourceCount > 0 ? 'tone-warning' : 'tone-success'">
            <Connection />
          </el-icon>
        </div>
        <div class="kpi-value-row">
          <strong class="kpi-value">{{ normalSourceCount }}</strong>
          <span class="kpi-sub">/ {{ dataSources.length }} 已接入</span>
        </div>
        <div class="kpi-foot">
          <span v-if="abnormalSourceCount > 0" class="tone-danger-text">{{ abnormalSourceCount }} 个异常</span>
          <span v-else>全部探测正常</span>
          <span class="kpi-link">管理数据源 →</span>
        </div>
      </button>
    </section>

    <!-- 3. 7:5 主观测区：告警趋势图（含 P0/P1/P2 过滤胶囊）+ 实时活跃告警流 -->
    <section class="main-observability-grid">
      <article class="panel-card trend-card">
        <div class="panel-header">
          <div>
            <h3>告警通知趋势</h3>
            <p>最近 {{ trendDays }} 天按严重等级聚合（点击右侧胶囊可隔离/切换等级）</p>
          </div>
          <div class="severity-filter-pills" role="group" aria-label="按告警等级筛选趋势">
            <button
              v-for="item in severityDistribution"
              :key="item.name"
              type="button"
              class="sev-filter-pill"
              :class="[
                `is-${item.name.toLowerCase()}`,
                { 'is-muted': selectedSeverities.length > 0 && !selectedSeverities.includes(item.name) }
              ]"
              @click="toggleSeveritySeries(item.name)"
            >
              <i :class="`dot-${item.name.toLowerCase()}`" />
              <span>{{ item.name }}</span>
              <b>{{ item.value }}</b>
            </button>
          </div>
        </div>
        <div ref="trendChartRef" class="trend-chart" />
      </article>

      <article class="panel-card active-alerts-card">
        <div class="panel-header compact">
          <div>
            <h3>实时活跃告警</h3>
            <p>{{ unresolvedCount }} 条未恢复事件</p>
          </div>
          <el-select
            v-model="selectedFaultCenterId"
            clearable
            size="small"
            placeholder="全部故障中心"
            style="width: 150px;"
            @change="loadActiveEvents"
          >
            <el-option v-for="center in faultCenters" :key="center.id" :label="center.name" :value="center.id" />
          </el-select>
        </div>

        <div v-loading="activeLoading" class="active-list">
          <div v-if="!activeEvents.length" class="empty-box">
            <el-icon><CircleCheck /></el-icon>
            <span>当前无未恢复活跃告警</span>
          </div>
          <article
            v-for="event in activeEvents"
            :key="event.id"
            class="active-event-row"
            @click="router.push('/monitor/fault-centers')"
          >
            <span class="sev-badge" :class="`is-${normalizeSeverity(event.severity).toLowerCase()}`">
              {{ getSeverityName(event.severity) }}
            </span>
            <div class="active-event-body">
              <strong :title="event.ruleName">{{ event.ruleName || '-' }}</strong>
              <p>{{ getFaultCenterName(event.faultCenterId) }} · {{ formatDateTime(event.startedAt) }}</p>
            </div>
            <span class="event-action-link">处理 →</span>
          </article>
        </div>
      </article>
    </section>

    <!-- 4. 集群节点存活看板（Datadog 风格状态矩阵 + 异常筛选 + 关键字过滤） -->
    <section ref="nodeSectionRef" class="panel-card">
      <div class="panel-header wrap-header">
        <div>
          <h3>
            集群节点存活看板
            <span class="header-count-chip">{{ clusterGroupList.length }} 集群 / {{ totalNodes }} 节点</span>
          </h3>
          <p>红色表示未就绪，橙色表示采集异常或待确认。在线率仅统计已确认节点。</p>
        </div>

        <div class="node-toolbar">
          <div class="range-segmented" role="group" aria-label="节点筛选模式">
            <button
              type="button"
              class="range-btn"
              :class="{ active: nodeFilterMode === 'all' }"
              @click="nodeFilterMode = 'all'"
            >
              全部 ({{ clusterGroupList.length }})
            </button>
            <button
              type="button"
              class="range-btn"
              :class="{ active: nodeFilterMode === 'abnormal' }"
              @click="nodeFilterMode = 'abnormal'"
            >
              仅看异常 ({{ abnormalClusterCount }})
            </button>
          </div>

          <el-input
            v-model="nodeSearchKeyword"
            size="small"
            clearable
            placeholder="搜索集群 / 节点 IP..."
            class="node-search-input"
          >
            <template #prefix>
              <el-icon><Search /></el-icon>
            </template>
          </el-input>

          <el-button size="small" @click="toggleExpandAllClusters">
            {{ allClustersExpanded ? '全部折叠' : '全部展开' }}
          </el-button>

          <el-button size="small" :loading="nodeLoading" @click="fetchNodeStatuses">
            <el-icon><Refresh /></el-icon>
            刷新节点
          </el-button>
        </div>
      </div>

      <div v-loading="nodeLoading">
        <div v-if="!filteredClusterGroups.length" class="empty-box">
          <span v-if="!clusterGroupList.length">
            暂无节点快照，请稍后刷新或核对 Prometheus 数据源
          </span>
          <span v-else-if="nodeFilterMode === 'abnormal' && !nodeSearchKeyword.trim()">
            所有集群节点均运行正常，当前无离线节点
          </span>
          <span v-else>
            未匹配到符合「{{ nodeSearchKeyword }}」的集群或节点
          </span>
        </div>

        <div v-else class="cluster-list">
          <div v-for="group in filteredClusterGroups" :key="group.cluster" class="cluster-item">
            <div class="cluster-head" @click="toggleClusterExpand(group.cluster)">
              <div class="cluster-head-left">
                <span
                  class="cluster-status-dot"
                  :class="!group.offlineCount && group.issue ? 'bg-amber-500' : (group.offlineCount === 0 ? 'is-ok' : 'is-err')"
                />
                <strong class="cluster-name">{{ group.cluster }}</strong>
                <span v-if="supplemented(group.coverage)" class="rounded bg-amber-50 px-2 py-1 text-xs text-amber-800">自动补采</span>
                <span
                  class="cluster-badge"
                  :class="!group.offlineCount && group.issue ? 'text-amber-700' : (group.offlineCount === 0 ? 'is-ok' : 'is-err')"
                >
                  {{ group.offlineCount ? group.offlineCount + ' 节点未就绪' : group.issue || '全节点正常' }}
                </span>
              </div>

              <div class="cluster-head-right">
                <div v-if="group.nodes.length > 0" class="cluster-metrics">
                  <span>总数 <b>{{ group.nodes.length }}</b></span>
                  <span v-if="group.offlineCount && group.issue" class="text-amber-700">{{ group.issue }}</span>
                  <span class="tone-success-text">{{ group.onlineCount }} 在线</span>
                  <span v-if="group.offlineCount > 0" class="tone-danger-text">{{ group.offlineCount }} 未就绪</span>
                  <div class="health-track" :title="`健康率 ${healthPercent(group)}%`">
                    <div
                      class="health-fill"
                      :class="group.offlineCount > 0 ? 'is-err' : 'is-ok'"
                      :style="{ width: `${healthPercent(group)}%` }"
                    />
                  </div>
                  <span class="health-pct">{{ healthPercent(group) }}%</span>
                </div>
                <el-icon class="expand-chevron" :class="{ expanded: isClusterExpanded(group.cluster) }">
                  <ArrowDown />
                </el-icon>
              </div>
            </div>

            <!-- 空节点排查说明 -->
            <div v-if="!group.nodes.length && isClusterExpanded(group.cluster)" class="cluster-empty-detail">
              <div class="empty-detail-title">
                <el-icon class="tone-warning"><Warning /></el-icon>
                <span>{{ group.issue || '暂无节点快照' }}</span>
              </div>
              <p>请核对集群授权与节点采集链路。缺指标不会判为离线。</p>
            </div>

            <!-- 节点矩阵 / 卡片 -->
            <div v-else-if="group.nodes.length > 0 && isClusterExpanded(group.cluster)" class="cluster-body">
              <div v-if="group.clusterId && group.coverage" class="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-slate-600">
                <span class="font-medium text-slate-800">全群资源覆盖 {{ group.coverage.covered }} 台</span>
                <span v-if="group.coverage.prom">Prometheus {{ group.coverage.prom }}</span>
                <span v-if="group.coverage.metrics">Metrics Server {{ group.coverage.metrics }}</span>
                <span v-if="group.coverage.kubelet">Kubelet {{ group.coverage.kubelet }}</span>
                <span>根分区 {{ group.coverage.disk }} 台</span>
                <span v-if="supplemented(group.coverage)">补采按可分配资源计算</span>
              </div>
              <!-- 大集群：Datadog 紧凑状态方阵（离线节点自动前置） -->
              <template v-if="group.nodes.length > 16">
                <div class="node-matrix">
                  <el-tooltip
                    v-for="node in group.nodes"
                    :key="node.key"
                    :content="`${node.aliases || node.nodeIP} | ${node.instance} | ${usageText(node)} | ${nodeLabel(node)}`"
                    placement="top"
                  >
                    <button
                      type="button"
                      class="node-tile"
                      :class="nodeClass(node)"
                      :aria-label="`${node.nodeIP} ${nodeLabel(node)}`"
                      @click="openHistoryForNode(group.cluster, node.nodeIP)"
                    />
                  </el-tooltip>
                </div>
                <div class="matrix-legend">
                  <span><i class="legend-tile is-ok" /> 在线</span>
                  <span><i class="legend-tile is-offline" /> 未就绪</span>
                  <span><i class="legend-tile is-collection" /> 采集异常或待确认</span>
                  <span class="legend-tip">悬浮查看节点明细，点击方块追溯离线记录</span>
                </div>
              </template>

              <!-- 小集群：紧凑工程卡片 -->
              <div v-else class="node-card-grid">
                <button
                  v-for="node in group.nodes"
                  :key="node.key"
                  type="button"
                  class="node-card-item"
                  :class="nodeClass(node)"
                  :title="node.instance + ' · ' + (node.aliases || node.nodeIP) + ' · ' + nodeLabel(node) + ' · ' + usageText(node)"
                  @click="openHistoryForNode(group.cluster, node.nodeIP)"
                >
                  <div class="node-card-info">
                    <strong>{{ node.nodeIP || node.instance }}</strong>
                    <span>{{ node.issue || node.usage?.source || node.job }}</span>
                  </div>
                  <span class="node-pill" :class="nodeClass(node)">
                    {{ node.status === 1 ? '在线' : nodeLabel(node) }}
                  </span>
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 5. 底部全宽紧凑数据源连通状态条 -->
    <section class="panel-card">
      <div class="panel-header compact">
        <div>
          <h3>数据源连通状态</h3>
          <p>共接入 {{ dataSources.length }} 个数据源，{{ normalSourceCount }} 个正常</p>
        </div>
        <button type="button" class="text-link-btn" @click="router.push('/monitor/datasources')">
          管理全部 →
        </button>
      </div>

      <div v-if="!dataSources.length" class="empty-box compact">暂无已配置数据源</div>
      <div v-else class="datasource-grid">
        <div
          v-for="source in dataSources.slice(0, 8)"
          :key="source.id"
          class="datasource-chip"
          @click="router.push('/monitor/datasources')"
        >
          <span
            class="source-dot"
            :class="source.status === 'normal' ? 'is-ok' : source.status === 'abnormal' ? 'is-err' : 'is-idle'"
          />
          <div class="source-meta">
            <strong :title="source.name">{{ source.name }}</strong>
            <span>{{ getTypeName(source.type) }}</span>
          </div>
          <span
            class="source-state"
            :class="source.status === 'normal' ? 'is-ok' : source.status === 'abnormal' ? 'is-err' : 'is-idle'"
          >
            {{ source.status === 'normal' ? '正常' : source.status === 'abnormal' ? '异常' : '未测试' }}
          </span>
        </div>
      </div>
    </section>

    <!-- 节点未就绪历史追溯与导出抽屉 -->
    <el-drawer
      v-model="historyDrawerVisible"
      title="集群节点离线与恢复历史流水追溯"
      size="920px"
      :destroy-on-close="false"
    >
      <div class="drawer-body">
        <div class="drawer-filter-box">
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
              <el-button type="primary" :loading="historyLoading" @click="fetchHistoryList(1)">
                <el-icon><Search /></el-icon>
                查询
              </el-button>
              <el-button @click="resetHistoryQuery">
                <el-icon><Refresh /></el-icon>
                重置
              </el-button>
              <el-button type="success" plain :loading="exportLoading" @click="handleExportCSV">
                <el-icon><Download /></el-icon>
                导出 CSV 报表
              </el-button>
            </el-form-item>
          </el-form>
        </div>

        <div class="drawer-table-wrap">
          <el-table
            v-loading="historyLoading"
            :data="historyList"
            border
            stripe
            size="small"
            style="width: 100%; height: 100%;"
            height="100%"
          >
            <el-table-column prop="id" label="ID" width="70" align="center" />
            <el-table-column prop="startedAt" label="发生时间" width="160">
              <template #default="{ row }">
                <span class="mono-text">{{ formatDateTime(row.startedAt) }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="cluster" label="所属集群" min-width="120" show-overflow-tooltip>
              <template #default="{ row }">
                <el-tag size="small" type="info" effect="plain">{{ row.cluster }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="nodeIP" label="节点 IP" width="130">
              <template #default="{ row }">
                <strong class="mono-text">{{ row.nodeIP }}</strong>
              </template>
            </el-table-column>
            <el-table-column prop="eventType" label="事件类型" width="90" align="center">
              <template #default="{ row }">
                <el-tag v-if="row.eventType === 'offline'" type="danger" effect="light" size="small">
                  离线
                </el-tag>
                <el-tag v-else type="success" effect="light" size="small">
                  已恢复
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="reason" label="离线原因 / 状态" min-width="150" show-overflow-tooltip>
              <template #default="{ row }">
                <span :class="row.eventType === 'offline' ? 'tone-danger-text' : 'tone-success-text'">
                  {{ row.reason || 'KubeletLost' }}
                </span>
                <div v-if="row.reasonDetail && row.reasonDetail !== row.reason" class="reason-detail">
                  {{ row.reasonDetail }}
                </div>
              </template>
            </el-table-column>
            <el-table-column label="持续时长" width="110">
              <template #default="{ row }">
                <span v-if="row.eventType === 'offline' && !row.endedAt" class="tone-danger-text">
                  持续离线中
                </span>
                <span v-else class="duration-text">
                  {{ formatDuration(row.durationSeconds) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column prop="endedAt" label="恢复时间" width="160">
              <template #default="{ row }">
                <span v-if="row.endedAt" class="mono-text tone-success-text">
                  {{ formatDateTime(row.endedAt) }}
                </span>
                <span v-else class="muted-dash">-</span>
              </template>
            </el-table-column>
          </el-table>
        </div>

        <div class="drawer-pager">
          <span class="pager-summary">共检索到 <b>{{ historyTotal }}</b> 条状态变更记录</span>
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
import { useRouter } from 'vue-router'
import * as echarts from 'echarts'
import {
  ArrowDown,
  Bell,
  CircleCheck,
  Clock,
  Connection,
  DataAnalysis,
  Download,
  Monitor,
  Refresh,
  Search,
  Warning
} from '@element-plus/icons-vue'
import { ElMessage, ElNotification } from 'element-plus'
import { getWebSocketUrl } from '@/utils/websocket'
import { SAAS_AXIS_LABEL, SAAS_AXIS_LINE, SAAS_SPLIT_LINE, SAAS_TOOLTIP } from '@/utils/echarts-theme'
import {
  getMonitorAlertEventTrend,
  getMonitorAlertEventStats,
  getMonitorAlertEvents,
  getMonitorAlertRules,
  getMonitorDataSources,
  getMonitorFaultCenters,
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

type SeverityLevel = 'P0' | 'P1' | 'P2'

import { supplemented, type ResourceCoverage } from './volumeView'
interface NodeStatusItem {
  usage?: { source?: string; cpu?: number; memory?: number; disk?: number }
  issue?: string
  aliases?: string
  key: string
  cluster: string
  nodeIP: string
  instance: string
  job: string
  status: number
}

interface ClusterGroup {
  coverage?: ResourceCoverage
  clusterId?: number
  issue: string
  cluster: string
  onlineCount: number
  offlineCount: number
  nodes: NodeStatusItem[]
}

const router = useRouter()

const rules = ref<MonitorAlertRule[]>([])
const dataSources = ref<MonitorDataSource[]>([])
const faultCenters = ref<MonitorFaultCenter[]>([])
const activeEvents = ref<MonitorAlertEvent[]>([])
const trendData = ref<MonitorAlertEventTrendPoint[]>([])
const activeLoading = ref(false)
const refreshing = ref(false)
const selectedFaultCenterId = ref<number>()
const trendChartRef = ref<HTMLElement>()
const nodeSectionRef = ref<HTMLElement>()
const lastUpdatedAt = ref<Date>(new Date())
let trendChart: echarts.ECharts | null = null
let trendObserver: ResizeObserver | null = null

const trendDays = ref<3 | 7 | 14>(7)
const rangeOptions: { label: string; days: 3 | 7 | 14 }[] = [
  { label: '3 天', days: 3 },
  { label: '7 天', days: 7 },
  { label: '14 天', days: 14 }
]
const selectedSeverities = ref<SeverityLevel[]>([])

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
const abnormalSourceCount = computed(() => dataSources.value.filter(item => item.status === 'abnormal').length)
const unresolvedCount = computed(() => stats.value.unresolvedEvents || activeEvents.value.length)

const lastUpdatedText = computed(() => {
  const d = lastUpdatedAt.value
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
})

const normalizeSeverity = (severity?: string): SeverityLevel => {
  const value = String(severity || '').toLowerCase()
  if (value === 'p0' || value === 'critical') return 'P0'
  if (value === 'p2' || value === 'info') return 'P2'
  return 'P1'
}

const severityCounts = computed<Record<SeverityLevel, number>>(() => {
  const counts: Record<SeverityLevel, number> = { P0: 0, P1: 0, P2: 0 }
  trendData.value.forEach(item => {
    const key = normalizeSeverity(item.severity)
    counts[key] += Number(item.count || 0)
  })
  return counts
})

const severityDistribution = computed(() => {
  const counts = severityCounts.value
  return (['P0', 'P1', 'P2'] as SeverityLevel[]).map(name => ({
    name,
    value: counts[name]
  }))
})

const getSeverityName = (severity?: string) => normalizeSeverity(severity)

const getTypeName = (type?: string) => {
  const map: Record<string, string> = {
    prometheus: 'Prometheus',
    victoriametrics: 'VictoriaMetrics',
    loki: 'Loki',
    elasticsearch: 'Elasticsearch',
    opensearch: 'OpenSearch',
    opshub_logs: 'OpsHub Logs'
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

const recentDays = (daysCount: number) => {
  return Array.from({ length: daysCount }).map((_, index) => {
    const date = new Date()
    date.setDate(date.getDate() - (daysCount - 1 - index))
    return formatDate(date)
  })
}

const toggleSeveritySeries = (level: SeverityLevel) => {
  const exists = selectedSeverities.value.includes(level)
  if (exists) {
    selectedSeverities.value = selectedSeverities.value.filter(item => item !== level)
  } else {
    selectedSeverities.value = [...selectedSeverities.value, level]
  }
  renderTrendChart()
}

const renderTrendChart = async () => {
  await nextTick()
  if (!trendChartRef.value) return
  if (!trendChart) trendChart = echarts.init(trendChartRef.value)

  const days = recentDays(trendDays.value)
  const seriesData: Record<SeverityLevel, number[]> = {
    P0: days.map(() => 0),
    P1: days.map(() => 0),
    P2: days.map(() => 0)
  }
  trendData.value.forEach(item => {
    const day = String(item.date || '').slice(0, 10)
    const index = days.indexOf(day)
    if (index < 0) return
    const values = seriesData[normalizeSeverity(item.severity)]
    values[index] = (values[index] ?? 0) + Number(item.count || 0)
  })

  const activeLevels: SeverityLevel[] =
    selectedSeverities.value.length > 0 ? selectedSeverities.value : ['P0', 'P1', 'P2']

  const seriesColorMap: Record<SeverityLevel, string> = {
    P0: '#EF4444',
    P1: '#F59E0B',
    P2: '#10B981'
  }

  trendChart.setOption(
    {
      tooltip: {
        trigger: 'axis',
        ...SAAS_TOOLTIP
      },
      grid: { left: 40, right: 16, top: 20, bottom: 28 },
      xAxis: {
        type: 'category',
        boundaryGap: false,
        data: days.map(day => day.slice(5)),
        axisLine: SAAS_AXIS_LINE,
        axisTick: { show: false },
        axisLabel: SAAS_AXIS_LABEL
      },
      yAxis: {
        type: 'value',
        minInterval: 1,
        axisLabel: SAAS_AXIS_LABEL,
        splitLine: SAAS_SPLIT_LINE
      },
      series: activeLevels.map(level => ({
        name: level,
        type: 'line',
        smooth: true,
        symbolSize: 6,
        itemStyle: { color: seriesColorMap[level] },
        lineStyle: { width: 2, color: seriesColorMap[level] },
        areaStyle: { opacity: level === 'P2' ? 0.08 : 0.14, color: seriesColorMap[level] },
        data: seriesData[level]
      }))
    },
    true
  )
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

const unwrapArray = <T = any>(result: unknown): T[] => {
  if (Array.isArray(result)) return result as T[]
  const obj = result as Record<string, unknown> | null | undefined
  if (!obj) return []
  if (Array.isArray(obj.data)) return obj.data as T[]
  if (Array.isArray(obj.list)) return obj.list as T[]
  const nested = obj.data as Record<string, unknown> | undefined
  if (nested) {
    for (const key of ['datasources', 'rules', 'faultCenters', 'list', 'items']) {
      if (Array.isArray(nested[key])) return nested[key] as T[]
    }
  }
  return []
}

const autoRefreshInterval = ref(30)
let autoRefreshTimer: ReturnType<typeof setInterval> | undefined
const wsConnected = ref(false)
let wsClient: WebSocket | null = null

const nodeLoading = ref(false)
const nodeFilterMode = ref<'all' | 'abnormal'>('all')
const nodeSearchKeyword = ref('')
const clusterExpandMap = ref<Record<string, boolean>>({})
const usageText = (n: NodeStatusItem) => {
  const u = n.usage
  if (!u?.source) return n.issue || n.job
  const pct = (v?: number) => v == null ? '—' : v.toFixed(1) + '%'
  return [u.source, 'CPU ' + pct(u.cpu), '内存 ' + pct(u.memory), '根分区 ' + pct(u.disk)].join(' · ')
}
const nodeClass = (n: NodeStatusItem) => n.status === 0 ? 'is-offline' : n.issue || n.status === 2 ? 'is-collection' : 'is-ok'
const nodeLabel = (n: NodeStatusItem) => n.status === 0 ? '未就绪' : n.status === 2 ? '待确认' : n.issue ? '在线 · ' + n.issue : '在线'
const clusterGroupList = ref<ClusterGroup[]>([])

const totalNodes = computed(() => clusterGroupList.value.reduce((acc, g) => acc + g.nodes.length, 0))
const totalOnlineNodes = computed(() => clusterGroupList.value.reduce((acc, g) => acc + g.onlineCount, 0))
const totalOfflineNodes = computed(() => clusterGroupList.value.reduce((acc, g) => acc + g.offlineCount, 0))
const abnormalClusterCount = computed(() => clusterGroupList.value.filter(g => g.offlineCount > 0 || g.issue).length)
const nodeHealthRate = computed(() =>
  totalOnlineNodes.value + totalOfflineNodes.value
    ? Math.round((totalOnlineNodes.value / (totalOnlineNodes.value + totalOfflineNodes.value)) * 100) + '%' : '—'
)

const sortedClusterGroups = computed<ClusterGroup[]>(() => {
  return [...clusterGroupList.value]
    .map(group => ({
      ...group,
      nodes: [...group.nodes].sort((a, b) => a.status - b.status)
    }))
    .sort((a, b) => {
      if (a.offlineCount !== b.offlineCount) return b.offlineCount - a.offlineCount
      if (!!a.issue !== !!b.issue) return a.issue ? -1 : 1
      return b.nodes.length - a.nodes.length
    })
})

const filteredClusterGroups = computed<ClusterGroup[]>(() => {
  const kw = nodeSearchKeyword.value.trim().toLowerCase()
  return sortedClusterGroups.value
    .filter(group => (nodeFilterMode.value === 'abnormal' ? group.offlineCount > 0 || group.issue : true))
    .map(group => {
      if (!kw) return group
      const clusterMatch = group.cluster.toLowerCase().includes(kw)
      if (clusterMatch) return group
      const matchedNodes = group.nodes.filter(
        n =>
          n.aliases?.includes(kw) ||
          n.nodeIP.toLowerCase().includes(kw) ||
          n.instance.toLowerCase().includes(kw) ||
          n.job.toLowerCase().includes(kw)
      )
      return {
        ...group,
        onlineCount: matchedNodes.filter(n => n.status === 1).length,
        offlineCount: matchedNodes.filter(n => n.status === 0).length,
        nodes: matchedNodes
      }
    })
    .filter(group => (!kw ? true : group.cluster.toLowerCase().includes(kw) || group.nodes.length > 0))
})

const isClusterExpanded = (cluster: string): boolean => {
  if (cluster in clusterExpandMap.value) return !!clusterExpandMap.value[cluster]
  const group = clusterGroupList.value.find(g => g.cluster === cluster)
  if (!group) return false
  if (group.offlineCount > 0 || group.issue) return true
  return group.nodes.length <= 16
}

const toggleClusterExpand = (cluster: string) => {
  clusterExpandMap.value = { ...clusterExpandMap.value, [cluster]: !isClusterExpanded(cluster) }
}

const allClustersExpanded = computed(
  () =>
    filteredClusterGroups.value.length > 0 &&
    filteredClusterGroups.value.every(g => isClusterExpanded(g.cluster))
)

const toggleExpandAllClusters = () => {
  const target = !allClustersExpanded.value
  const next: Record<string, boolean> = { ...clusterExpandMap.value }
  filteredClusterGroups.value.forEach(g => {
    next[g.cluster] = target
  })
  clusterExpandMap.value = next
}

const healthPercent = (group: ClusterGroup) => {
  if (!group.nodes.length) return 100
  return Math.round((group.onlineCount / group.nodes.length) * 100)
}

const focusAbnormalNodes = () => {
  if (abnormalClusterCount.value > 0) {
    nodeFilterMode.value = 'abnormal'
  } else {
    nodeFilterMode.value = 'all'
  }
  nodeSectionRef.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

const fetchNodeStatuses = async () => {
  nodeLoading.value = true
  try {
    const res = await getClusterNodesStatus()
    const raw = (res as { data?: unknown })?.data ?? res
    if (Array.isArray(raw)) {
      clusterGroupList.value = raw.map((g: Record<string, unknown>) => ({
        cluster: String(g.cluster || '默认集群'),
        issue: String(g.issue || ''),
        clusterId: Number(g.clusterId || 0),
        coverage: g.coverage as ResourceCoverage | undefined,
        onlineCount: Number(g.onlineCount || 0),
        offlineCount: Number(g.offlineCount || 0),
        nodes: Array.isArray(g.nodes) ? (g.nodes as NodeStatusItem[]) : []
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

watch(
  dataSources,
  () => {
    fetchNodeStatuses()
  },
  { deep: true }
)

const setupAutoRefresh = () => {
  if (autoRefreshTimer) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = undefined
  }
  if (autoRefreshInterval.value > 0) {
    autoRefreshTimer = setInterval(() => {
      loadAll()
    }, autoRefreshInterval.value * 1000)
  }
}

const changeTrendDays = (days: 3 | 7 | 14) => {
  if (trendDays.value === days) return
  trendDays.value = days
  loadTrendOnly()
}

const loadTrendOnly = async () => {
  const start = new Date()
  start.setDate(start.getDate() - (trendDays.value - 1))
  const startDate = formatDate(start)
  const endDate = formatDate(new Date())
  const trendResult = await getMonitorAlertEventTrend({ startDate, endDate })
  trendData.value = unwrapArray(trendResult)
  renderTrendChart()
}

// ========== 节点未就绪历史追溯与导出状态与方法 ==========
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

const handleHistoryDateChange = (val: [string, string] | null) => {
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
    const res = await getNodeOfflineEvents(historyQuery.value)
    const raw = res as { data?: unknown; total?: number }
    const data = (raw?.data ?? raw) as NodeOfflineEventItem[] | { list?: NodeOfflineEventItem[]; total?: number }
    if (Array.isArray(data)) {
      historyList.value = data
      historyTotal.value = raw?.total || data.length
    } else if (data && Array.isArray(data.list)) {
      historyList.value = data.list
      historyTotal.value = data.total || 0
    } else {
      historyList.value = []
      historyTotal.value = 0
    }
  } catch (e) {
    const msg = e instanceof Error ? e.message : '获取离线历史记录失败'
    console.error('Fetch offline events history error:', e)
    ElMessage.error(msg)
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
  } catch (e) {
    const msg = e instanceof Error ? e.message : '未知错误'
    ElMessage.error('导出失败：' + msg)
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
let reconnectTimer: ReturnType<typeof setTimeout> | null = null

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

        if (['node_batch', 'node_status', 'node_resource_alert'].includes(msg.type)) {
          fetchNodeStatuses()
          if (historyDrawerVisible.value) fetchHistoryList()
          if (msg.resources) ElNotification({ title: '节点资源提醒', message: msg.resources + ' 个节点资源水位偏高', type: 'warning', duration: 4500 })
          return
        }

        ElNotification({
          title: '【告警实时推送】',
          message: msg.ruleName || msg.summary || '收到最新监控告警状态变更',
          type: msg.severity === 'P0' || msg.severity === 'critical' ? 'error' : 'warning',
          duration: 6000
        })
        loadAll()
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
  start.setDate(start.getDate() - (trendDays.value - 1))
  const startDate = formatDate(start)
  const endDate = formatDate(new Date())

  const [sourceResult, ruleResult, centerResult, statsResult, trendResult] = await Promise.all([
    getMonitorDataSources(),
    getMonitorAlertRules(),
    getMonitorFaultCenters(),
    getMonitorAlertEventStats().catch(() => null),
    getMonitorAlertEventTrend({ startDate, endDate })
  ])
  dataSources.value = unwrapArray<MonitorDataSource>(sourceResult)
  rules.value = unwrapArray<MonitorAlertRule>(ruleResult)
  faultCenters.value = unwrapArray<MonitorFaultCenter>(centerResult)
  if (statsResult) stats.value = statsResult
  trendData.value = unwrapArray<MonitorAlertEventTrendPoint>(trendResult)
  await Promise.all([loadActiveEvents(), fetchNodeStatuses()])
  lastUpdatedAt.value = new Date()
  renderTrendChart()
}

const refreshDashboard = async () => {
  refreshing.value = true
  try {
    await loadAll()
  } finally {
    refreshing.value = false
  }
}

onMounted(() => {
  loadAll()
  setupAutoRefresh()
  initWebSocket()
  if (trendChartRef.value && typeof ResizeObserver !== 'undefined') {
    trendObserver = new ResizeObserver(() => {
      trendChart?.resize()
    })
    trendObserver.observe(trendChartRef.value)
  }
})

onBeforeUnmount(() => {
  isComponentDestroyed = true
  if (autoRefreshTimer) clearInterval(autoRefreshTimer)
  if (reconnectTimer) clearTimeout(reconnectTimer)
  if (wsClient) {
    wsClient.close()
    wsClient = null
  }
  trendObserver?.disconnect()
  trendObserver = null
  trendChart?.dispose()
})
</script>

<style scoped>
.monitor-dashboard-page {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 0;
  color: #18181B;
}

/* 1. 48px 单行工程控制条 */
.toolbar-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  min-height: 52px;
  padding: 8px 16px;
  background: #FFFFFF;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
}

.toolbar-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.toolbar-icon {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  background: #F4F4F5;
  border: 1px solid #E4E4E7;
  color: #18181B;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 15px;
  flex-shrink: 0;
}

.toolbar-title {
  margin: 0;
  font-size: 15px;
  font-weight: 650;
  color: #18181B;
  white-space: nowrap;
}

.live-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 22px;
  padding: 0 8px;
  border-radius: 999px;
  border: 1px solid #E4E4E7;
  background: #FAFAFA;
  color: #3F3F46;
  font-size: 11.5px;
  font-weight: 500;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.live-pill:hover {
  background: #F4F4F5;
  border-color: #D4D4D8;
}

.live-pill.is-live {
  border-color: #BBF7D0;
  background: #ECFDF5;
  color: #15803D;
}

.live-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: #A1A1AA;
}

.live-pill.is-live .live-dot {
  background: #10B981;
  box-shadow: 0 0 0 2px rgba(16, 185, 129, 0.2);
}

.toolbar-meta {
  font-size: 12px;
  color: #71717A;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.toolbar-right {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.range-segmented {
  display: inline-flex;
  align-items: center;
  padding: 2px;
  background: #F4F4F5;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
}

.range-btn {
  height: 24px;
  padding: 0 10px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: #71717A;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
  transition: all 0.15s ease;
}

.range-btn:hover {
  color: #18181B;
}

.range-btn.active {
  background: #FFFFFF;
  color: #18181B;
  font-weight: 600;
  box-shadow: var(--shadow-xs);
}

.refresh-combo {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.interval-select {
  width: 74px;
}

/* 2. 首屏 4 列 KPI 指标带 */
.kpi-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  background: #FFFFFF;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  overflow: hidden;
}

.kpi-cell {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 14px 18px;
  border: 0;
  border-right: 1px solid #E4E4E7;
  background: #FFFFFF;
  text-align: left;
  cursor: pointer;
  transition: background 0.15s ease;
}

.kpi-cell:last-child {
  border-right: 0;
}

.kpi-cell:hover {
  background: #FAFAFA;
}

.kpi-cell.is-alert::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 3px;
  background: #EF4444;
}

.kpi-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.kpi-label {
  font-size: 12px;
  font-weight: 500;
  color: #71717A;
}

.kpi-icon {
  font-size: 15px;
}

.kpi-value-row {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.kpi-value {
  font-size: 26px;
  font-weight: 700;
  line-height: 1;
  color: #18181B;
  font-variant-numeric: tabular-nums;
}

.kpi-sub {
  font-size: 12px;
  color: #71717A;
  font-variant-numeric: tabular-nums;
}

.kpi-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: #71717A;
}

.kpi-link {
  margin-left: auto;
  font-size: 11.5px;
  color: #71717A;
  font-weight: 500;
}

.kpi-cell:hover .kpi-link {
  color: #18181B;
}

.sev-chip {
  display: inline-flex;
  align-items: center;
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.sev-chip.is-p0 {
  background: #FEF2F2;
  color: #DC2626;
}

.sev-chip.is-p1 {
  background: #FFFBEB;
  color: #D97706;
}

.tone-danger { color: #EF4444; }
.tone-danger-text { color: #DC2626; font-weight: 600; }
.tone-warning { color: #F59E0B; }
.tone-success { color: #10B981; }
.tone-success-text { color: #16A34A; font-weight: 600; }
.tone-muted { color: #71717A; }

/* 3. 主观测区（7:5 布局） */
.main-observability-grid {
  display: grid;
  grid-template-columns: minmax(0, 7fr) minmax(320px, 5fr);
  gap: 12px;
}

.panel-card {
  min-width: 0;
  padding: 16px 18px;
  background: #FFFFFF;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
}

.panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}

.panel-header.wrap-header {
  flex-wrap: wrap;
}

.panel-header h3 {
  margin: 0;
  font-size: 15px;
  font-weight: 650;
  color: #18181B;
  display: flex;
  align-items: center;
  gap: 8px;
}

.panel-header p {
  margin: 3px 0 0;
  font-size: 12px;
  color: #71717A;
}

.header-count-chip {
  padding: 2px 7px;
  border-radius: 4px;
  background: #F4F4F5;
  border: 1px solid #E4E4E7;
  color: #3F3F46;
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.severity-filter-pills {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.sev-filter-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 9px;
  border-radius: 6px;
  border: 1px solid #E4E4E7;
  background: #FAFAFA;
  color: #18181B;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.15s ease;
}

.sev-filter-pill:hover {
  background: #F4F4F5;
  border-color: #D4D4D8;
}

.sev-filter-pill.is-muted {
  opacity: 0.45;
}

.sev-filter-pill i {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  display: inline-block;
}

.dot-p0 { background: #EF4444; }
.dot-p1 { background: #F59E0B; }
.dot-p2 { background: #10B981; }

.sev-filter-pill b {
  font-variant-numeric: tabular-nums;
  font-weight: 700;
}

.trend-chart {
  width: 100%;
  height: 290px;
}

.active-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 290px;
  overflow-y: auto;
}

.active-event-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  background: #FAFAFA;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.active-event-row:hover {
  background: #F4F4F5;
  border-color: #D4D4D8;
}

.sev-badge {
  flex-shrink: 0;
  padding: 2px 7px;
  border-radius: 4px;
  font-size: 11px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.sev-badge.is-p0 {
  background: #FEF2F2;
  color: #DC2626;
  border: 1px solid #FECACA;
}

.sev-badge.is-p1 {
  background: #FFFBEB;
  color: #D97706;
  border: 1px solid #FDE68A;
}

.sev-badge.is-p2 {
  background: #ECFDF5;
  color: #16A34A;
  border: 1px solid #BBF7D0;
}

.active-event-body {
  flex: 1;
  min-width: 0;
}

.active-event-body strong {
  display: block;
  font-size: 13px;
  font-weight: 600;
  color: #18181B;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.active-event-body p {
  margin: 2px 0 0;
  font-size: 11.5px;
  color: #71717A;
  font-variant-numeric: tabular-nums;
}

.event-action-link {
  flex-shrink: 0;
  font-size: 11.5px;
  color: #71717A;
  font-weight: 500;
  opacity: 0;
  transition: opacity 0.15s ease;
}

.active-event-row:hover .event-action-link {
  opacity: 1;
  color: #18181B;
}

/* 4. 集群节点存活看板 */
.node-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.node-search-input {
  width: 200px;
}

.cluster-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.cluster-item {
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  background: #FFFFFF;
  overflow: hidden;
}

.cluster-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  background: #FAFAFA;
  border-bottom: 1px solid #E4E4E7;
  cursor: pointer;
  user-select: none;
}

.cluster-head:hover {
  background: #F4F4F5;
}

.cluster-head-left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.cluster-status-dot {
  width: 8px;
  height: 8px;
  border-radius: 999px;
  flex-shrink: 0;
}

.cluster-status-dot.is-ok { background: #10B981; }
.cluster-status-dot.is-err { background: #EF4444; }
.cluster-status-dot.is-empty { background: #A1A1AA; }

.cluster-name {
  font-size: 13.5px;
  font-weight: 600;
  color: #18181B;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.cluster-badge {
  flex-shrink: 0;
  padding: 1px 7px;
  border-radius: 4px;
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.cluster-badge.is-ok {
  background: #ECFDF5;
  color: #15803D;
  border: 1px solid #BBF7D0;
}

.cluster-badge.is-err {
  background: #FEF2F2;
  color: #DC2626;
  border: 1px solid #FECACA;
}

.cluster-badge.is-muted {
  background: #F4F4F5;
  color: #71717A;
  border: 1px solid #E4E4E7;
}

.cluster-head-right {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-shrink: 0;
}

.cluster-metrics {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 12px;
  color: #71717A;
  font-variant-numeric: tabular-nums;
}

.cluster-metrics b {
  color: #18181B;
}

.health-track {
  width: 72px;
  height: 6px;
  border-radius: 999px;
  background: #F4F4F5;
  overflow: hidden;
}

.health-fill {
  height: 100%;
  border-radius: 999px;
  transition: width 0.25s ease;
}

.health-fill.is-ok { background: #10B981; }
.health-fill.is-err { background: #EF4444; }

.health-pct {
  font-size: 11.5px;
  color: #71717A;
  min-width: 32px;
  text-align: right;
}

.expand-chevron {
  color: #71717A;
  font-size: 12px;
  transition: transform 0.2s ease;
}

.expand-chevron.expanded {
  transform: rotate(180deg);
}

.cluster-empty-detail {
  padding: 12px 14px;
  font-size: 12px;
  color: #71717A;
  background: #FFFFFF;
}

.empty-detail-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
  color: #3F3F46;
  margin-bottom: 4px;
}

.cluster-empty-detail p {
  margin: 0;
}

.cluster-body {
  padding: 12px 14px;
  background: #FFFFFF;
}

/* Datadog 紧凑方阵 */
.node-matrix {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.node-tile {
  width: 16px;
  height: 16px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 3px;
  cursor: pointer;
  transition: transform 0.12s ease, filter 0.12s ease;
}

.node-tile:hover {
  transform: scale(1.18);
}

.node-tile.is-collection, .legend-tile.is-collection { background: #D97706; border-color: #B45309; }
.node-pill.is-collection { color: #92400E; background: #FEF3C7; }
.node-tile.is-ok {
  background: #10B981;
  border-color: #059669;
}

.node-tile.is-offline {
  background: #EF4444;
  border-color: #DC2626;
  box-shadow: 0 0 0 2px rgba(239, 68, 68, 0.2);
}

.matrix-legend {
  margin-top: 10px;
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 11.5px;
  color: #71717A;
}

.matrix-legend span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.legend-tile {
  width: 10px;
  height: 10px;
  border-radius: 2px;
  display: inline-block;
}

.legend-tile.is-ok { background: #10B981; }
.legend-tile.is-offline { background: #EF4444; }

.node-card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
  gap: 8px;
}

.node-card-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 12px;
  border-radius: 6px;
  border: 1px solid #E4E4E7;
  background: #FAFAFA;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.node-card-item:hover {
  background: #F4F4F5;
  border-color: #D4D4D8;
}

.node-card-item.is-offline {
  background: #FEF2F2;
  border-color: #FECACA;
}

.node-card-info {
  min-width: 0;
}

.node-card-info strong {
  display: block;
  font-size: 12.5px;
  font-weight: 600;
  color: #18181B;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-variant-numeric: tabular-nums;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.node-card-info span {
  display: block;
  font-size: 11px;
  color: #71717A;
  margin-top: 2px;
}

.node-pill {
  flex-shrink: 0;
  padding: 2px 7px;
  border-radius: 4px;
  font-size: 11px;
  font-weight: 600;
}

.node-pill.is-ok {
  background: #ECFDF5;
  color: #15803D;
}

.node-pill.is-offline {
  background: #FEE2E2;
  color: #DC2626;
}

/* 5. 数据源状态条 */
.text-link-btn {
  border: 0;
  background: transparent;
  padding: 0;
  color: #71717A;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
}

.text-link-btn:hover {
  color: #18181B;
}

.datasource-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 8px;
}

.datasource-chip {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  background: #FAFAFA;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease;
}

.datasource-chip:hover {
  background: #F4F4F5;
  border-color: #D4D4D8;
}

.source-dot {
  width: 8px;
  height: 8px;
  border-radius: 999px;
  flex-shrink: 0;
}

.source-dot.is-ok { background: #10B981; }
.source-dot.is-err { background: #EF4444; }
.source-dot.is-idle { background: #A1A1AA; }

.source-meta {
  flex: 1;
  min-width: 0;
}

.source-meta strong {
  display: block;
  font-size: 13px;
  font-weight: 600;
  color: #18181B;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.source-meta span {
  display: block;
  font-size: 11px;
  color: #71717A;
}

.source-state {
  flex-shrink: 0;
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 4px;
}

.source-state.is-ok { background: #ECFDF5; color: #15803D; }
.source-state.is-err { background: #FEF2F2; color: #DC2626; }
.source-state.is-idle { background: #F4F4F5; color: #71717A; }

/* 空状态 */
.empty-box {
  min-height: 110px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  color: #71717A;
  font-size: 12.5px;
  border: 1px dashed #E4E4E7;
  border-radius: 6px;
  background: #FAFAFA;
  padding: 16px;
  text-align: center;
}

.empty-box.compact {
  min-height: 64px;
}

/* 抽屉内样式 */
.drawer-body {
  display: flex;
  flex-direction: column;
  height: 100%;
}

.drawer-filter-box {
  background: #FAFAFA;
  padding: 14px 16px;
  border-radius: 6px;
  border: 1px solid #E4E4E7;
  margin-bottom: 14px;
}

.drawer-table-wrap {
  flex: 1;
  min-height: 0;
}

.drawer-pager {
  margin-top: 14px;
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.pager-summary {
  font-size: 12px;
  color: #71717A;
  font-variant-numeric: tabular-nums;
}

.mono-text {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.reason-detail {
  font-size: 11px;
  color: #71717A;
}

.duration-text {
  color: #3F3F46;
  font-variant-numeric: tabular-nums;
}

.muted-dash {
  color: #A1A1AA;
}

@media (max-width: 1180px) {
  .kpi-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .kpi-cell {
    border-bottom: 1px solid #E4E4E7;
  }

  .main-observability-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .kpi-strip {
    grid-template-columns: 1fr;
  }

  .kpi-cell {
    border-right: 0;
  }

  .cluster-metrics {
    display: none;
  }

  .node-search-input {
    width: 100%;
  }
}
</style>
