<template>
  <div class="inspection-container">
    <!-- 页面标题和操作按钮 -->
    <div class="page-header">
      <div class="page-title-group">
        <div class="page-title-icon">
          <el-icon><DocumentChecked /></el-icon>
        </div>
        <div>
          <h2 class="page-title">集群巡检</h2>
          <p class="page-subtitle">对 Kubernetes 集群进行健康检查，生成巡检报告</p>
        </div>
      </div>
      <div class="header-actions">
        <el-select
          v-model="selectedClusterIds"
          placeholder="选择集群（可多选）"
          class="cluster-select"
          multiple
          filterable
          collapse-tags
          collapse-tags-tooltip
          :max-collapse-tags="2"
          :disabled="inspecting"
          @change="handleClusterChange"
        >
          <template #prefix>
            <el-icon class="search-icon"><Platform /></el-icon>
          </template>
          <el-option
            v-for="cluster in clusterList"
            :key="cluster.id"
            :label="cluster.alias || cluster.name"
            :value="cluster.id"
          />
        </el-select>
        <el-button @click="toggleSelectAll">{{ allClustersSelected ? '清空选择' : '全选集群' }}</el-button>
        <span class="selected-count">已选 {{ selectedClusterIds.length }}</span>
        <el-button class="black-button" @click="handleStartInspection" :loading="inspecting" :disabled="selectedClusterIds.length === 0">
          <el-icon style="margin-right: 6px;"><Refresh /></el-icon>
          {{ inspecting ? '巡检中...' : '开始巡检' }}
        </el-button>
        <el-button @click="scheduleDialogVisible = true">
          <el-icon style="margin-right: 6px;"><Calendar /></el-icon>
          定时巡检
        </el-button>
        <el-button @click="historyDialogVisible = true">
          <el-icon style="margin-right: 6px;"><Clock /></el-icon>
          历史记录
        </el-button>
        <el-button @click="openConfigDialog" :disabled="selectedClusterIds.length === 0">
          <el-icon style="margin-right: 6px;"><Setting /></el-icon>
          巡检配置
        </el-button>
      </div>
    </div>

    <CapacityPanel />

    <!-- 批量巡检进度 -->
    <div class="progress-section" v-if="inspecting || batchProgress">
      <div class="progress-card">
        <div class="progress-header">
          <div class="progress-animation" v-if="inspecting">
            <div class="progress-spinner"></div>
          </div>
          <div class="progress-info">
            <span class="progress-title">{{ inspecting ? '正在执行批量巡检...' : '批量巡检已结束' }}</span>
            <span class="progress-step">{{ progressInfo.currentStep }}</span>
          </div>
        </div>
        <el-progress
          :percentage="progressInfo.progress"
          :stroke-width="16"
          :color="progressColors"
          :striped="inspecting"
          :striped-flow="inspecting"
        >
          <template #default="{ percentage }">
            <span class="progress-text">{{ percentage }}%</span>
          </template>
        </el-progress>
        <div class="batch-summary" v-if="batchProgress">
          共 {{ batchProgress.total }} 个集群：等待 {{ batchProgress.pending }}，执行中 {{ batchProgress.running }}，完成 {{ batchProgress.completed }}，失败 {{ batchProgress.failed }}
        </div>
        <div class="batch-export-actions" v-if="!inspecting && currentInspectionIds.length">
          <el-button size="small" :loading="exporting" :disabled="exporting" @click="handleExportCurrentBatch('html')">
            <el-icon style="margin-right: 6px;"><Download /></el-icon>
            本批 HTML 总报告
          </el-button>
          <el-button size="small" :loading="exporting" :disabled="exporting" @click="handleExportCurrentBatch('excel')">
            <el-icon style="margin-right: 6px;"><Download /></el-icon>
            本批 Excel 总报告
          </el-button>
        </div>
        <el-table :data="batchProgress?.items || []" size="small" border max-height="360">
          <el-table-column prop="clusterName" label="集群" min-width="180" show-overflow-tooltip />
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="getInspectionStatusType(row.status)" size="small">{{ getInspectionStatusText(row.status) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="score" label="评分" width="90" />
          <el-table-column prop="duration" label="耗时(秒)" width="100" />
          <el-table-column label="操作" width="110" fixed="right">
            <template #default="{ row }">
              <el-button v-if="row.status === 'completed'" type="primary" link size="small" @click="viewBatchReport(row)">查看报告</el-button>
            </template>
          </el-table-column>
        </el-table>
      </div>
    </div>

    <!-- 空状态 - 未执行巡检 -->
    <div class="empty-state" v-if="!inspecting && !inspectionResult && !batchProgress">
      <div class="empty-content">
        <div class="empty-icon">
          <el-icon><DocumentChecked /></el-icon>
        </div>
        <h3 class="empty-title">开始集群健康巡检</h3>
        <p class="empty-desc">选择一个 Kubernetes 集群，执行全面的健康检查，包括节点状态、工作负载、网络、存储、安全配置等多个维度</p>
        <div class="empty-features">
          <div class="feature-item">
            <el-icon><Monitor /></el-icon>
            <span>节点健康</span>
          </div>
          <div class="feature-item">
            <el-icon><Box /></el-icon>
            <span>工作负载</span>
          </div>
          <div class="feature-item">
            <el-icon><Connection /></el-icon>
            <span>网络状态</span>
          </div>
          <div class="feature-item">
            <el-icon><Files /></el-icon>
            <span>存储管理</span>
          </div>
          <div class="feature-item">
            <el-icon><Lock /></el-icon>
            <span>安全配置</span>
          </div>
          <div class="feature-item">
            <el-icon><DataAnalysis /></el-icon>
            <span>容量规划</span>
          </div>
        </div>
        <el-button class="black-button start-btn" size="large" @click="handleStartInspection" :disabled="selectedClusterIds.length === 0">
          <el-icon style="margin-right: 8px;"><Refresh /></el-icon>
          立即开始巡检
        </el-button>
      </div>
    </div>

    <!-- 巡检结果详情 -->
    <div class="result-section" v-if="inspectionResult">
      <div class="inspection-origin" v-if="currentInspection">
        <span>本次来源：</span>
        <el-tag :type="getInspectionSourceTagType(currentInspection.source)" size="small">
          {{ getInspectionSourceText(currentInspection.source) }}
        </el-tag>
        <span v-if="currentInspection.scheduleName">计划：{{ currentInspection.scheduleName }}</span>
        <span v-if="currentInspection.scheduledFor" class="origin-scheduled-time">计划时间：{{ currentInspection.scheduledFor }}</span>
      </div>
      <!-- 统计卡片 -->
      <div class="stats-grid">
        <div class="stat-card score-card">
          <div class="score-circle" :class="getScoreClass(inspectionResult.score)">
            <svg viewBox="0 0 100 100">
              <circle class="score-bg" cx="50" cy="50" r="45" />
              <circle
                class="score-progress"
                cx="50" cy="50" r="45"
                :stroke-dasharray="scoreCircle"
                :stroke-dashoffset="scoreOffset"
              />
            </svg>
            <div class="score-value">{{ inspectionResult.score }}</div>
            <div class="score-label">健康评分</div>
          </div>
          <div class="score-formula">
            <code>round((pass + 0.5 * warning) / total * 100)</code>
            <span>级别不参与计分；0 项为 100 分。</span>
          </div>
        </div>
        <div class="stat-card">
          <div class="stat-icon stat-icon-blue">
            <el-icon><DocumentChecked /></el-icon>
          </div>
          <div class="stat-content">
            <div class="stat-label">检查项目</div>
            <div class="stat-value">{{ inspectionResult.summary.totalChecks }}</div>
          </div>
        </div>
        <div class="stat-card">
          <div class="stat-icon stat-icon-green">
            <el-icon><CircleCheckFilled /></el-icon>
          </div>
          <div class="stat-content">
            <div class="stat-label">通过项</div>
            <div class="stat-value success-text">{{ inspectionResult.summary.passedChecks }}</div>
          </div>
        </div>
        <div class="stat-card">
          <div class="stat-icon" :class="getIssueIconClass()">
            <el-icon><WarnTriangleFilled /></el-icon>
          </div>
          <div class="stat-content">
            <div class="stat-label">发现问题</div>
            <div class="stat-value" :class="getIssueClass()">
              {{ inspectionResult.summary.warningChecks + inspectionResult.summary.failedChecks }}
            </div>
          </div>
        </div>
        <div class="stat-card">
          <div class="stat-icon stat-icon-green">
            <el-icon><CircleCheckFilled /></el-icon>
          </div>
          <div class="stat-content">
            <div class="stat-label">通过率</div>
            <div class="stat-value">
              {{ inspectionResult.summary.totalChecks ? Math.round((inspectionResult.summary.passedChecks / inspectionResult.summary.totalChecks) * 100) : 100 }}%
            </div>
          </div>
        </div>
      </div>
      <el-tabs v-model="activeTab" class="inspection-tabs">
        <el-tab-pane label="概览" name="overview">
          <div class="overview-content">
            <!-- 结果统计 -->
            <div class="result-summary">
              <div class="summary-item success">
                <el-icon><CircleCheckFilled /></el-icon>
                <span class="summary-label">正常</span>
                <span class="summary-value">{{ inspectionResult.summary.passedChecks }}</span>
              </div>
              <div class="summary-item warning">
                <el-icon><WarningFilled /></el-icon>
                <span class="summary-label">警告</span>
                <span class="summary-value">{{ inspectionResult.summary.warningChecks }}</span>
              </div>
              <div class="summary-item error">
                <el-icon><CircleCloseFilled /></el-icon>
                <span class="summary-label">异常</span>
                <span class="summary-value">{{ inspectionResult.summary.failedChecks }}</span>
              </div>
            </div>

            <!-- 全部检查项统一在此展示，分区页仅保留专用资源明细 -->
            <InspectionCheckTable :items="allCheckItems" :section-states="checkSectionStates" />
          </div>
        </el-tab-pane>

        <el-tab-pane label="集群信息" name="cluster">
          <div class="tab-content">
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">Kubernetes 版本</span>
                <span class="info-value">{{ inspectionResult.clusterInfo.version }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">平台</span>
                <span class="info-value">{{ inspectionResult.clusterInfo.platform }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">Go 版本</span>
                <span class="info-value">{{ inspectionResult.clusterInfo.goVersion }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">连接延迟</span>
                <span class="info-value">{{ inspectionResult.clusterInfo.connectionDelay }}ms</span>
              </div>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane label="节点健康" name="nodes">
          <div class="tab-content">
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">节点总数</span>
                <span class="info-value">{{ inspectionResult.nodeHealth.totalNodes }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">Ready 节点</span>
                <span class="info-value success-text">{{ inspectionResult.nodeHealth.readyNodes }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">NotReady 节点</span>
                <span class="info-value" :class="{ 'error-text': inspectionResult.nodeHealth.notReadyNodes > 0 }">
                  {{ inspectionResult.nodeHealth.notReadyNodes }}
                </span>
              </div>
              <div class="info-item">
                <span class="info-label">有资源压力</span>
                <span class="info-value" :class="{ 'warning-text': inspectionResult.nodeHealth.pressureNodes > 0 }">
                  {{ inspectionResult.nodeHealth.pressureNodes }}
                </span>
              </div>
            </div>
            <!-- 节点资源利用率表格 -->
            <div class="check-items-table" v-if="inspectionResult.nodeHealth.nodeUtilization.length">
              <h4 class="table-title">节点资源利用率</h4>
                <el-table :data="inspectionResult.nodeHealth.nodeUtilization" style="width: 100%" :header-cell-style="tableHeaderStyle">
                  <el-table-column prop="name" label="节点名称" min-width="180" fixed="left" />
                  <el-table-column label="状态" width="100">
                    <template #default="{ row }">
                      <el-tag :type="row.status === 'Ready' ? 'success' : 'danger'" effect="dark" size="small">
                        {{ row.status }}
                      </el-tag>
                    </template>
                  </el-table-column>
                  <el-table-column prop="cpuCapacity" label="CPU容量" width="110" />
                  <el-table-column label="CPU实际使用" width="130">
                    <template #default="{ row }">{{ formatMetricValue(row.cpuUsed, row.cpuUsageCollected, 2, ' 核') }}</template>
                  </el-table-column>
                  <el-table-column label="CPU实际使用率" width="140">
                    <template #default="{ row }">{{ formatPercent(row.cpuUsagePercent, row.cpuUsageCollected) }}</template>
                  </el-table-column>
                  <el-table-column prop="memoryCapacity" label="内存容量" width="110" />
                  <el-table-column label="内存实际使用" width="130">
                    <template #default="{ row }">{{ formatMetricValue(row.memoryUsed, row.memoryUsageCollected) }}</template>
                  </el-table-column>
                  <el-table-column label="内存实际使用率" width="140">
                    <template #default="{ row }">{{ formatPercent(row.memoryPercent, row.memoryUsageCollected) }}</template>
                  </el-table-column>
                  <el-table-column label="最大磁盘使用率" width="140">
                    <template #default="{ row }">
                      <span :class="{ 'warning-text': isFiniteNumber(row.diskMaxPercent) && row.diskMaxPercent > 85 }">
                        {{ formatPercent(row.diskMaxPercent, row.diskUsageCollected) }}
                      </span>
                    </template>
                  </el-table-column>
                  <el-table-column label="最大磁盘挂载点" min-width="150" show-overflow-tooltip>
                    <template #default="{ row }">{{ formatMetricValue(row.diskMaxMount, row.diskUsageCollected) }}</template>
                  </el-table-column>
                  <el-table-column label="Pod数量/容量" width="130">
                    <template #default="{ row }">
                      {{ row.podCount ?? '-' }}/{{ row.podCapacity ?? '-' }}
                    </template>
                  </el-table-column>
                </el-table>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane label="工作负载" name="workloads">
          <div class="tab-content">
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">Deployment</span>
                <span class="info-value">{{ inspectionResult.workloads.healthyDeployments }}/{{ inspectionResult.workloads.totalDeployments }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">DaemonSet</span>
                <span class="info-value">{{ inspectionResult.workloads.healthyDaemonSets }}/{{ inspectionResult.workloads.totalDaemonSets }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">StatefulSet</span>
                <span class="info-value">{{ inspectionResult.workloads.healthyStatefulSets }}/{{ inspectionResult.workloads.totalStatefulSets }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">Pod总数</span>
                <span class="info-value">{{ inspectionResult.workloads.runningPods }}/{{ inspectionResult.workloads.totalPods }}</span>
              </div>
            </div>
            <!-- 异常工作负载 -->
            <div class="check-items-table" v-if="inspectionResult.workloads.unhealthyWorkloads.length">
              <h4 class="table-title">异常工作负载</h4>
              <el-table :data="inspectionResult.workloads.unhealthyWorkloads" style="width: 100%" :header-cell-style="tableHeaderStyle">
                <el-table-column prop="kind" label="类型" width="120" />
                <el-table-column prop="namespace" label="命名空间" width="150" />
                <el-table-column prop="name" label="名称" min-width="200" />
                <el-table-column prop="ready" label="就绪状态" width="120" />
                <el-table-column prop="reason" label="原因" min-width="200" />
              </el-table>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane label="网络" name="network">
          <div class="tab-content">
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">Service总数</span>
                <span class="info-value">{{ inspectionResult.network.totalServices }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">Ingress总数</span>
                <span class="info-value">{{ inspectionResult.network.totalIngresses }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">NetworkPolicy</span>
                <span class="info-value">{{ inspectionResult.network.networkPolicies }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">无Endpoint的Service</span>
                <span class="info-value" :class="{ 'warning-text': inspectionResult.network.noEndpointServices > 0 }">
                  {{ inspectionResult.network.noEndpointServices }}
                </span>
              </div>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane label="存储" name="storage">
          <div class="tab-content">
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">PV总数</span>
                <span class="info-value">{{ inspectionResult.storage.totalPVs }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">PVC总数</span>
                <span class="info-value">{{ inspectionResult.storage.totalPVCs }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">StorageClass</span>
                <span class="info-value">{{ inspectionResult.storage.storageClasses }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">Pending PVC</span>
                <span class="info-value" :class="{ 'warning-text': inspectionResult.storage.pendingPVCs > 0 }">
                  {{ inspectionResult.storage.pendingPVCs }}
                </span>
              </div>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane label="安全" name="security">
          <div class="tab-content">
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">ServiceAccount</span>
                <span class="info-value">{{ inspectionResult.security.serviceAccounts }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">特权Pod</span>
                <span class="info-value" :class="{ 'warning-text': inspectionResult.security.privilegedPods > 0 }">
                  {{ inspectionResult.security.privilegedPods }}
                </span>
              </div>
              <div class="info-item">
                <span class="info-label">hostNetwork Pod</span>
                <span class="info-value" :class="{ 'warning-text': inspectionResult.security.hostNetworkPods > 0 }">
                  {{ inspectionResult.security.hostNetworkPods }}
                </span>
              </div>
              <div class="info-item">
                <span class="info-label">cluster-admin绑定</span>
                <span class="info-value">{{ inspectionResult.security.clusterAdminBindings }}</span>
              </div>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane label="容量" name="capacity">
          <div class="tab-content">
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">CPU分配率</span>
                <span class="info-value" :class="getCapacityClass(inspectionResult.capacity.cpuAllocatePercent)">
                  {{ formatPercent(inspectionResult.capacity.cpuAllocatePercent) }}
                </span>
              </div>
              <div class="info-item">
                <span class="info-label">内存分配率</span>
                <span class="info-value" :class="getCapacityClass(inspectionResult.capacity.memoryAllocatePercent)">
                  {{ formatPercent(inspectionResult.capacity.memoryAllocatePercent) }}
                </span>
              </div>
              <div class="info-item">
                <span class="info-label">Pod密度</span>
                <span class="info-value" :class="getCapacityClass(inspectionResult.capacity.podDensityPercent)">
                  {{ formatPercent(inspectionResult.capacity.podDensityPercent) }}
                </span>
              </div>
              <div class="info-item">
                <span class="info-label">Pod数量</span>
                <span class="info-value">{{ inspectionResult.capacity.currentPodCount }}/{{ inspectionResult.capacity.totalPodCapacity }}</span>
              </div>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane label="事件" name="events">
          <div class="tab-content">
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">Warning事件</span>
                <span class="info-value" :class="{ 'warning-text': inspectionResult.events.warningEvents > 10 }">
                  {{ inspectionResult.events.warningEvents }}
                </span>
              </div>
              <div class="info-item">
                <span class="info-label">Error事件</span>
                <span class="info-value" :class="{ 'error-text': inspectionResult.events.errorEvents > 0 }">
                  {{ inspectionResult.events.errorEvents }}
                </span>
              </div>
            </div>
            <!-- 最近事件 -->
            <div class="check-items-table" v-if="inspectionResult.events.recentEvents.length">
              <h4 class="table-title">最近告警事件</h4>
              <el-table :data="inspectionResult.events.recentEvents" style="width: 100%" :header-cell-style="tableHeaderStyle">
                <el-table-column prop="type" label="类型" width="100" />
                <el-table-column prop="reason" label="原因" width="150" />
                <el-table-column prop="object" label="对象" width="200" show-overflow-tooltip />
                <el-table-column prop="namespace" label="命名空间" width="120" />
                <el-table-column prop="count" label="次数" width="80" />
                <el-table-column prop="lastSeen" label="最后发生" width="180" />
                <el-table-column prop="message" label="消息" min-width="300" show-overflow-tooltip />
              </el-table>
            </div>
          </div>
        </el-tab-pane>

        <!-- hc-baseCheck 集成：证书有效期 -->
        <el-tab-pane label="证书" name="certs" v-if="inspectionResult.certs">
          <div class="tab-content">
            <div class="check-items-table" v-if="inspectionResult.certs.certs && inspectionResult.certs.certs.length">
              <h4 class="table-title">证书明细</h4>
              <el-table :data="inspectionResult.certs.certs" style="width: 100%" :header-cell-style="tableHeaderStyle">
                <el-table-column prop="name" label="证书" width="180" />
                <el-table-column prop="endpoint" label="Endpoint" width="200" show-overflow-tooltip />
                <el-table-column prop="subject" label="Subject" min-width="160" show-overflow-tooltip />
                <el-table-column label="到期时间" width="140">
                  <template #default="{ row }">{{ row.notAfter ? row.notAfter.substring(0, 10) : '-' }}</template>
                </el-table-column>
                <el-table-column label="剩余天数" width="110">
                  <template #default="{ row }">
                    <span :class="{ 'error-text': row.daysLeft < 30, 'warning-text': row.daysLeft >= 30 && row.daysLeft < 90 }">
                      {{ row.daysLeft }}天
                    </span>
                  </template>
                </el-table-column>
              </el-table>
            </div>
          </div>
        </el-tab-pane>

        <!-- hc-baseCheck 集成：关键命名空间组件 + 控制面资源备份 -->
        <el-tab-pane label="关键组件" name="keyNamespaces" v-if="inspectionResult.keyNamespaces">
          <div class="tab-content">
            <div class="check-items-table" v-if="inspectionResult.keyNamespaces.workloads && inspectionResult.keyNamespaces.workloads.length">
              <h4 class="table-title">关键命名空间工作负载</h4>
              <el-table :data="inspectionResult.keyNamespaces.workloads" style="width: 100%" :header-cell-style="tableHeaderStyle">
                <el-table-column prop="namespace" label="命名空间" width="140" />
                <el-table-column prop="kind" label="类型" width="120" />
                <el-table-column prop="name" label="名称" min-width="200" show-overflow-tooltip />
                <el-table-column label="副本" width="110">
                  <template #default="{ row }">
                    <span v-if="row.kind !== 'Pod'" :class="{ 'error-text': row.readyReplicas < row.desiredReplicas }">
                      {{ row.readyReplicas }}/{{ row.desiredReplicas }}
                    </span>
                    <span v-else>-</span>
                  </template>
                </el-table-column>
                <el-table-column label="反亲和" width="100">
                  <template #default="{ row }">
                    <el-tag v-if="row.kind === 'StatefulSet' && row.desiredReplicas > 1" :type="row.hasAntiAffinity ? 'success' : 'warning'" size="small">
                      {{ row.hasAntiAffinity ? '已配置' : '未配置' }}
                    </el-tag>
                    <span v-else>-</span>
                  </template>
                </el-table-column>
              </el-table>
            </div>
            <div class="check-items-table" v-if="inspectionResult.keyNamespaces.backups && inspectionResult.keyNamespaces.backups.length">
              <h4 class="table-title">控制面资源备份（velero，只读；不代表 etcd snapshot 或恢复演练验证）</h4>
              <el-table :data="inspectionResult.keyNamespaces.backups" style="width: 100%" :header-cell-style="tableHeaderStyle">
                <el-table-column prop="name" label="备份名称" min-width="200" show-overflow-tooltip />
                <el-table-column prop="namespace" label="命名空间" width="120" />
                <el-table-column label="状态" width="130">
                  <template #default="{ row }">
                    <el-tag :type="row.phase === 'Completed' ? 'success' : 'danger'" size="small">{{ row.phase || 'Unknown' }}</el-tag>
                  </template>
                </el-table-column>
                <el-table-column prop="completion" label="完成时间" width="200" show-overflow-tooltip />
                <el-table-column prop="ageHours" label="距今(小时)" width="110" />
              </el-table>
            </div>
          </div>
        </el-tab-pane>

        <!-- HarmonyCloud 管控平台专项 -->
        <el-tab-pane label="管控平台" name="harmonyCloud" v-if="inspectionResult.harmonyCloud">
          <div class="tab-content">
            <el-alert type="info" :closable="false" style="margin-bottom: 12px;"
              title="通过 discovery/dynamic API 只读检查；资源明细不逐条评分，仅按各维度聚合检查项计分。Mystra 与 acl 分量已排除。" />
            <el-divider content-position="left">白名单资源明细</el-divider>
            <el-table :data="inspectionResult.harmonyCloud.resources || []" size="small" border stripe max-height="480">
              <el-table-column prop="kind" label="资源类型" width="150" />
              <el-table-column prop="namespace" label="命名空间" width="170" show-overflow-tooltip />
              <el-table-column prop="name" label="名称" min-width="210" show-overflow-tooltip />
              <el-table-column prop="phase" label="状态/版本" width="170" show-overflow-tooltip />
              <el-table-column prop="ready" label="就绪/时间" width="160" show-overflow-tooltip />
              <el-table-column label="检查" width="80">
                <template #default="{ row }"><el-tag :type="getStatusTagType(row.status)" size="small">{{ getStatusText(row.status) }}</el-tag></template>
              </el-table-column>
              <el-table-column prop="detail" label="白名单异常摘要" min-width="260" show-overflow-tooltip />
            </el-table>
            <el-empty v-if="!(inspectionResult.harmonyCloud.resources || []).length" description="未发现 HarmonyCloud 管控资源" :image-size="60" />
          </div>
        </el-tab-pane>

        <!-- hc-baseCheck 集成：节点 OS（P2 接入 monitor 数据源） -->
        <!-- 中间件专项巡检（Operator CRD 只读探测） -->
        <el-tab-pane label="中间件" name="middleware" v-if="inspectionResult.middleware">
          <el-alert type="info" :closable="false" style="margin-bottom: 12px;"
            title="Operator CRD 只读探测，覆盖 MySQL/Redis/PostgreSQL/ES/RocketMQ/ZooKeeper/Kafka/Nacos/RabbitMQ/MongoDB；未安装对应 CRD 的类型自动跳过，不产生任何写操作。" />
          <el-table :data="inspectionResult.middleware.instances || []" size="small" border stripe>
            <el-table-column prop="type" label="类型" width="110" />
            <el-table-column prop="name" label="实例" min-width="160" show-overflow-tooltip />
            <el-table-column prop="namespace" label="命名空间" width="140" show-overflow-tooltip />
            <el-table-column prop="phase" label="Phase" width="110" />
            <el-table-column prop="conditions" label="Conditions" width="170" show-overflow-tooltip />
            <el-table-column label="状态" width="90">
              <template #default="{ row }">
                <el-tag :type="row.status === 'success' ? 'success' : row.status === 'warning' ? 'warning' : 'danger'" size="small">
                  {{ row.status === 'success' ? '正常' : row.status === 'warning' ? '警告' : '异常' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="问题" min-width="220">
              <template #default="{ row }">{{ (row.issues || []).join('；') || '-' }}</template>
            </el-table-column>
          </el-table>
          <el-empty v-if="!(inspectionResult.middleware.instances || []).length" description="未发现中间件 CR 实例" :image-size="60" />
        </el-tab-pane>
        <el-tab-pane label="节点OS" name="nodeOS" v-if="inspectionResult.nodeOS">
          <div class="tab-content">
            <el-alert v-if="inspectionResult.nodeOS.note" :title="inspectionResult.nodeOS.note" type="info" :closable="false" style="margin-bottom: 16px;" />
            <div class="check-items-table" v-if="inspectionResult.nodeOS.nodes && inspectionResult.nodeOS.nodes.length">
              <h4 class="table-title">节点指标</h4>
                <el-table :data="inspectionResult.nodeOS.nodes" style="width: 100%" :header-cell-style="tableHeaderStyle">
                  <el-table-column prop="nodeName" label="节点" min-width="160" fixed="left" />
                  <el-table-column label="CPU总核数" width="110">
                    <template #default="{ row }">{{ formatMetricValue(row.cpuCores, row.missing ? false : undefined, 0, ' 核') }}</template>
                  </el-table-column>
                  <el-table-column label="CPU实际使用" width="130">
                    <template #default="{ row }">{{ formatMetricValue(row.cpuUsedCores, row.cpuUsedCollected, 2, ' 核') }}</template>
                  </el-table-column>
                  <el-table-column label="CPU实际使用率" width="140">
                    <template #default="{ row }">{{ formatPercent(row.cpuUsagePercent, row.cpuUsageCollected) }}</template>
                  </el-table-column>
                  <el-table-column label="内存总量" width="110">
                    <template #default="{ row }">{{ formatMetricValue(row.memoryTotal, row.memoryUsageCollected) }}</template>
                  </el-table-column>
                  <el-table-column label="内存实际使用" width="130">
                    <template #default="{ row }">{{ formatMetricValue(row.memoryUsed, row.memoryUsageCollected) }}</template>
                  </el-table-column>
                  <el-table-column label="内存实际使用率" width="140">
                    <template #default="{ row }">{{ formatPercent(row.memUsedPercent, row.memoryUsageCollected) }}</template>
                  </el-table-column>
                  <el-table-column label="最大磁盘使用率" width="140">
                    <template #default="{ row }">
                      <span :class="{ 'warning-text': isFiniteNumber(row.diskMaxPercent) && row.diskMaxPercent > 85 }">
                        {{ formatPercent(row.diskMaxPercent, row.diskUsageCollected) }}
                      </span>
                    </template>
                  </el-table-column>
                  <el-table-column label="最大磁盘挂载点" min-width="150" show-overflow-tooltip>
                    <template #default="{ row }">{{ formatMetricValue(row.diskMaxMount, row.diskUsageCollected) }}</template>
                  </el-table-column>
                  <el-table-column label="Load5" width="100">
                    <template #default="{ row }">{{ formatMetricValue(row.load5, row.missing ? false : undefined, 2) }}</template>
                  </el-table-column>
                  <el-table-column label="Swap(MB)" width="110">
                    <template #default="{ row }">{{ formatMetricValue(row.swapTotalMB, row.missing ? false : undefined, 1) }}</template>
                  </el-table-column>
                  <el-table-column label="时间偏移(s)" width="110">
                    <template #default="{ row }">
                      <span :class="{ 'warning-text': isFiniteNumber(row.timeOffsetSec) && Math.abs(row.timeOffsetSec) > 5 }">
                        {{ formatMetricValue(row.timeOffsetSec, row.missing ? false : undefined, 2) }}
                      </span>
                    </template>
                  </el-table-column>
                </el-table>
            </div>
          </div>
        </el-tab-pane>
      </el-tabs>

      <!-- 导出按钮 -->
      <div class="export-actions">
        <el-button class="black-button" :loading="exporting" :disabled="exporting" @click="handleExportSingle('html')">
          <el-icon style="margin-right: 6px;"><Download /></el-icon>
          导出 HTML 报告
        </el-button>
        <el-button class="black-button" :loading="exporting" :disabled="exporting" @click="handleExportSingle('excel')">
          <el-icon style="margin-right: 6px;"><Download /></el-icon>
          导出 Excel 报告
        </el-button>
        <el-button @click="handleStartInspection" :disabled="inspecting || exporting">
          <el-icon style="margin-right: 6px;"><Refresh /></el-icon>
          重新巡检
        </el-button>
      </div>
    </div>

    <!-- 历史记录对话框 -->
    <el-dialog v-model="historyDialogVisible" title="巡检历史记录" width="95vw" class="history-dialog">
      <template v-if="historyList.length === 0 && !historyLoading">
        <div class="history-empty">
          <el-icon class="history-empty-icon"><Clock /></el-icon>
          <p class="history-empty-text">暂无巡检记录</p>
          <p class="history-empty-hint">执行集群巡检后，历史记录将会显示在这里</p>
        </div>
      </template>
      <template v-else>
        <div class="history-toolbar">
          <span>已选 {{ selectedHistoryIds.length }} 条终态记录，可导出 {{ exportableHistoryIds.length }} 条</span>
          <div class="history-export-actions">
            <el-button size="small" :loading="exporting" :disabled="exporting || batchDeleting || exportableHistoryIds.length === 0"
              @click="handleExportSelectedHistory('html')">导出选中 HTML 总报告</el-button>
            <el-button size="small" :loading="exporting" :disabled="exporting || batchDeleting || exportableHistoryIds.length === 0"
              @click="handleExportSelectedHistory('excel')">导出选中 Excel 总报告</el-button>
            <el-button type="danger" size="small" :loading="batchDeleting"
              :disabled="batchDeleting || exporting || selectedHistoryIds.length === 0" @click="handleBatchDeleteHistory">
              批量删除 ({{ selectedHistoryIds.length }})
            </el-button>
          </div>
        </div>
        <el-table ref="historyTableRef" :data="historyList" row-key="id" max-height="60vh" style="width: 100%"
          :header-cell-style="tableHeaderStyle" v-loading="historyLoading || batchDeleting" @selection-change="handleHistorySelectionChange">
          <el-table-column type="selection" width="48" reserve-selection :selectable="isHistoryRowSelectable" />
          <el-table-column prop="id" label="巡检ID" width="90" fixed="left" />
          <el-table-column prop="clusterName" label="集群" min-width="150" show-overflow-tooltip />
          <el-table-column label="来源 / 计划" min-width="150">
            <template #default="{ row }">
              <el-tag :type="getInspectionSourceTagType(row.source)" size="small">{{ getInspectionSourceText(row.source) }}</el-tag>
              <div v-if="row.scheduleName" class="history-schedule-name">{{ row.scheduleName }}</div>
              <div v-if="row.scheduledFor" class="history-scheduled-for">计划：{{ row.scheduledFor }}</div>
            </template>
          </el-table-column>
          <el-table-column label="评分" width="90">
            <template #default="{ row }">
              <span :class="getScoreClass(row.score)">{{ row.score }}/100</span>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="90">
            <template #default="{ row }">
              <el-tag :type="getInspectionStatusType(row.status)" size="small">{{ getInspectionStatusText(row.status) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="创建时间" width="180" show-overflow-tooltip>
            <template #default="{ row }">{{ row.createdAt || '-' }}</template>
          </el-table-column>
          <el-table-column label="开始时间" width="180" show-overflow-tooltip>
            <template #default="{ row }">{{ row.startTime || '-' }}</template>
          </el-table-column>
          <el-table-column label="结束时间" width="180" show-overflow-tooltip>
            <template #default="{ row }">{{ row.endTime || '-' }}</template>
          </el-table-column>
          <el-table-column label="耗时" width="90">
            <template #default="{ row }">{{ formatDuration(row.duration) }}</template>
          </el-table-column>
          <el-table-column prop="checkCount" label="检查项" width="80" />
          <el-table-column prop="passCount" label="通过" width="80" />
          <el-table-column prop="warningCount" label="警告" width="80" />
          <el-table-column prop="failCount" label="失败" width="80" />
          <el-table-column label="通过率" width="90">
            <template #default="{ row }">
              {{ row.checkCount ? Math.round((row.passCount / row.checkCount) * 100) : 100 }}%
            </template>
          </el-table-column>
          <el-table-column label="操作" width="150" fixed="right">
            <template #default="{ row }">
              <el-button type="primary" link size="small" @click="handleViewHistory(row)" :disabled="row.status !== 'completed'">
                查看
              </el-button>
              <el-button type="danger" link size="small" @click="handleDeleteHistory(row)" :disabled="batchDeleting">
                删除
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="pagination-wrapper" v-if="historyTotal > 0">
          <el-pagination
            v-model:current-page="historyPage"
            v-model:page-size="historyPageSize"
            :total="historyTotal"
            :page-sizes="[10, 20, 50, 100]"
            layout="total, sizes, prev, pager, next"
            @size-change="loadHistory"
            @current-change="loadHistory"
          />
        </div>
      </template>
    </el-dialog>
    <InspectionScheduleDialog
      v-model="scheduleDialogVisible"
      :clusters="clusterList"
      :inspection-running="inspecting"
      @run="handleScheduledInspectionRun"
    />

    <!-- 巡检选项对话框 -->
    <el-dialog v-model="optionsDialogVisible" title="巡检选项" width="520px">
      <div style="margin-bottom: 12px;">
        <el-button size="small" @click="setAllOptions(true)">全选</el-button>
        <el-button size="small" @click="setAllOptions(false)">清空</el-button>
      </div>
      <el-checkbox v-model="inspectionOptions.checkCluster">集群信息</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkNodes">节点健康</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkWorkloads">工作负载</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkNetwork">网络</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkStorage">存储</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkSecurity">安全</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkConfig">配置</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkCapacity">容量</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkEvents">事件</el-checkbox>
      <el-divider style="margin: 8px 0;" />
      <el-checkbox v-model="inspectionOptions.checkCerts">证书有效期（hc-baseCheck）</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkKeyNamespaces">关键命名空间组件 + 控制面资源备份</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkMiddleware">中间件（Operator CRD 状态，覆盖 10 类）</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkHarmonyCloud">HarmonyCloud 管控平台（CloudComponent/Stellaris/NodePool/证书/APIService）</el-checkbox>
      <el-checkbox v-model="inspectionOptions.checkNodeOS">节点 OS（磁盘/负载/swap/时间偏移，需关联数据源）</el-checkbox>
      <template #footer>
        <el-button @click="optionsDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="inspecting" @click="confirmStartInspection">开始巡检</el-button>
      </template>
    </el-dialog>

    <!-- 集群级巡检配置对话框（仅 admin 可保存） -->
    <el-dialog v-model="configDialogVisible" title="集群巡检配置" width="640px">
      <el-alert title="集群级配置，仅管理员可修改；保存后对后续巡检生效。" type="info" :closable="false" style="margin-bottom: 16px;" />
      <el-form label-width="180px" v-loading="configLoading">
        <el-form-item label="配置集群">
          <el-select v-model="configClusterId" filterable style="width: 100%;"
            :disabled="configLoading || configSaving || autoBinding" @change="loadConfig">
            <el-option v-for="cluster in clusterList" :key="cluster.id" :label="cluster.name" :value="cluster.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="关键命名空间">
          <el-select v-model="configForm.keyNamespaces" multiple filterable allow-create default-first-option
            placeholder="输入命名空间后回车，如 monitoring" style="width: 100%;">
            <el-option v-for="ns in ['monitoring','logging','velero','harbor','minio','kube-system']" :key="ns" :label="ns" :value="ns" />
          </el-select>
        </el-form-item>
        <el-form-item label="证书告警阈值(天)">
          <el-input-number v-model="configForm.certExpiryWarnDays" :min="1" :max="3650" />
        </el-form-item>
        <el-form-item label="证书错误阈值(天)">
          <el-input-number v-model="configForm.certExpiryErrorDays" :min="1" :max="365" />
        </el-form-item>
        <el-form-item label="磁盘告警阈值(%)">
          <el-input-number v-model="configForm.diskUsageWarnPercent" :min="1" :max="100" />
        </el-form-item>
        <el-form-item label="负载告警比(load5/核数)">
          <el-input-number v-model="configForm.nodeLoadWarnRatio" :min="0.1" :max="10" :step="0.1" />
        </el-form-item>
        <el-form-item label="时间偏移告警(秒)">
          <el-input-number v-model="configForm.nodeTimeOffsetWarnSec" :min="0.1" :max="3600" :step="0.5" />
        </el-form-item>
        <el-form-item label="备份时效(小时)">
          <el-input-number v-model="configForm.backupMaxAgeHours" :min="1" :max="720" />
        </el-form-item>
        <el-form-item label="PVC 容量监控">
          <el-select v-model="configForm.capacityMode">
            <el-option value="auto" label="自动识别（名称或别名含中间件、middleware、DBS、DevOps 或 DevPos）"/>
            <el-option value="on" label="开启"/>
            <el-option value="off" label="关闭"/>
          </el-select>
        </el-form-item>
        <el-form-item label="巡检数据源(Prometheus)">
          <el-select v-model="configForm.monitorDatasourceId" clearable placeholder="用于节点 OS 与中间件指标巡检" style="width: 100%;">
            <el-option v-for="ds in dataSourceList" :key="ds.id" :label="`${ds.name} (${ds.url})`" :value="ds.id" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button :loading="autoBinding" :disabled="configLoading || configSaving" @click="autoBindDatasources">自动关联全部集群</el-button>
        <el-button @click="configDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="configSaving" @click="saveConfig">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  DocumentChecked,
  Platform,
  Refresh,
  Clock,
  WarnTriangleFilled,
  CircleCheckFilled,
  WarningFilled,
  CircleCloseFilled,
  Download,
  Monitor,
  Box,
  Connection,
  Files,
  Lock,
  DataAnalysis,
  Setting,
  Calendar
} from '@element-plus/icons-vue'
import { getClusterList, type Cluster } from '@/api/kubernetes'
import CapacityPanel from './inspection/CapacityPanel.vue'
import InspectionCheckTable from './inspection/InspectionCheckTable.vue'
import InspectionScheduleDialog from './inspection/InspectionScheduleDialog.vue'
import {
  collectInspectionItems,
  collectInspectionSectionStates,
  createDefaultInspectionOptions,
  getInspectionSourceTagType,
  getInspectionSourceText,
  getStatusTagType,
  getStatusText
} from './inspection/inspectionItems'
import {
  startInspection,
  getBatchInspectionProgress,
  getInspectionResult,
  getInspectionHistory,
  deleteInspection,
  batchDeleteInspections,
  exportInspection,
  exportInspectionBatch,
  type InspectionResult,
  type InspectionProgress,
  type BatchInspectionProgress,
  type BatchInspectionProgressItem,
  type InspectionHistoryItem,
  type ClusterInspection,
  type InspectionOptions,
  type InspectionExportFormat,
  getInspectionConfig,
  updateInspectionConfig,
  autoBindMonitorDataSources,
  getMonitorDataSources
} from '@/api/inspection'

// 状态
const clusterList = ref<Cluster[]>([])
const selectedClusterIds = ref<number[]>([])
const selectedClusterId = computed(() => selectedClusterIds.value[0])
const allClustersSelected = computed(() => clusterList.value.length > 0 && selectedClusterIds.value.length === clusterList.value.length)
const inspecting = ref(false)
const currentInspectionId = ref<number>()
const currentInspectionIds = ref<number[]>([])
const batchProgress = ref<BatchInspectionProgress | null>(null)
let pollTimer: ReturnType<typeof setTimeout> | undefined
const currentInspection = ref<ClusterInspection | null>(null)
const inspectionResult = ref<InspectionResult | null>(null)
const resultInspectionOptions = ref<InspectionOptions>()
const activeInspectionOptions = ref<InspectionOptions>()
const scheduleDialogVisible = ref(false)
const progressInfo = ref<InspectionProgress>({
  inspectionId: 0,
  status: '',
  progress: 0,
  currentStep: '',
  completedClusters: 0,
  totalClusters: 0
})
const activeTab = ref('overview')
const exporting = ref(false)

// 巡检选项
const optionsDialogVisible = ref(false)
const inspectionOptions = ref<InspectionOptions>(createDefaultInspectionOptions())
const setAllOptions = (val: boolean) => {
  Object.keys(inspectionOptions.value).forEach(k => {
    (inspectionOptions.value as any)[k] = val
  })
}

// 集群级巡检配置
const configDialogVisible = ref(false)
const configClusterId = ref<number>()
const configLoading = ref(false)
const configSaving = ref(false)
const autoBinding = ref(false)
const dataSourceList = ref<any[]>([])
const createDefaultConfigForm = () => ({
  capacityMode: 'auto',
  keyNamespaces: [] as string[],
  certExpiryWarnDays: 90,
  certExpiryErrorDays: 30,
  diskUsageWarnPercent: 85,
  nodeLoadWarnRatio: 0.7,
  nodeTimeOffsetWarnSec: 5,
  backupMaxAgeHours: 24,
  monitorDatasourceId: null as number | null
})
const configForm = ref(createDefaultConfigForm())

const loadConfig = async () => {
  const clusterId = configClusterId.value
  if (!clusterId) return
  configLoading.value = true
  try {
    const cfg: any = await getInspectionConfig(clusterId)
    const data = cfg?.data || cfg
    configForm.value = {
      ...createDefaultConfigForm(),
      ...(data?.config || {}),
      monitorDatasourceId: data?.monitorDatasourceId ?? null
    }
  } catch (error: any) {
    ElMessage.error('加载巡检配置失败: ' + (error.message || '仅管理员可查看'))
  } finally {
    configLoading.value = false
  }
}

const openConfigDialog = async () => {
  if (!selectedClusterId.value) return
  configClusterId.value = selectedClusterId.value
  configDialogVisible.value = true
  try {
    const [, dsList]: any[] = await Promise.all([
      loadConfig(),
      getMonitorDataSources()
    ])
    const list = dsList?.data || dsList
    dataSourceList.value = Array.isArray(list) ? list : (list?.items || [])
  } catch (error: any) {
    ElMessage.error('加载巡检配置失败: ' + (error.message || '仅管理员可查看'))
  }
}

const autoBindDatasources = async () => {
  try {
    await ElMessageBox.confirm(
      '将扫描全部未关联数据源的集群，按节点 InternalIP 唯一最高命中自动绑定；已有配置不会覆盖，并列命中会保留为未绑定。是否继续？',
      '自动关联数据源',
      { confirmButtonText: '开始关联', cancelButtonText: '取消', type: 'info' }
    )
  } catch {
    return
  }

  autoBinding.value = true
  try {
    const response: any = await autoBindMonitorDataSources()
    const result = response?.data || response
    const items = result?.items || []
    const pending = items.filter((item: any) => item.status !== 'bound')
    const lines = [
      `待关联 ${result?.totalClusters || 0} 个集群：成功 ${result?.bound || 0}，未命中 ${result?.unmatched || 0}，并列 ${result?.ambiguous || 0}，失败 ${result?.failed || 0}，已跳过 ${result?.skipped || 0}。`
    ]
    if (pending.length > 0) {
      const details = pending.slice(0, 8).map((item: any) => `${item.clusterName}：${item.detail || item.status}`)
      lines.push(details.join('；'))
      if (pending.length > 8) lines.push(`其余 ${pending.length - 8} 个集群请在配置中手工确认。`)
    }
    if (result?.datasourceErrors?.length > 0) {
      lines.push(`有 ${result.datasourceErrors.length} 个数据源查询失败：${result.datasourceErrors.slice(0, 2).join('；')}`)
    }
    await ElMessageBox.alert(lines.join('\n'), '自动关联完成', {
      confirmButtonText: '知道了',
      type: (result?.bound || 0) > 0 ? 'success' : 'warning'
    }).catch(() => {})
    await loadConfig()
  } catch (error: any) {
    ElMessage.error('自动关联失败: ' + (error.message || '仅管理员可执行'))
  } finally {
    autoBinding.value = false
  }
}

const saveConfig = async () => {
  const clusterId = configClusterId.value
  if (!clusterId) return
  configSaving.value = true
  try {
    const { monitorDatasourceId, ...config } = configForm.value
    await updateInspectionConfig(clusterId, { config, monitorDatasourceId })
    ElMessage.success('巡检配置已保存')
    configDialogVisible.value = false
  } catch (error: any) {
    ElMessage.error('保存失败: ' + (error.message || '仅管理员可修改'))
  } finally {
    configSaving.value = false
  }
}

// 历史记录
const historyDialogVisible = ref(false)
const historyList = ref<InspectionHistoryItem[]>([])
const historyLoading = ref(false)
const historyPage = ref(1)
const historyPageSize = ref(10)
const historyTotal = ref(0)
const historyTableRef = ref<any>()
const selectedHistoryIds = ref<number[]>([])
const exportableHistoryIds = ref<number[]>([])
const batchDeleting = ref(false)

// 进度条颜色
const progressColors = [
  { color: '#909399', percentage: 30 },
  { color: '#e6a23c', percentage: 60 },
  { color: '#67c23a', percentage: 100 }
]

// 表格头样式
const tableHeaderStyle = {
  background: '#000',
  color: '#fff',
  fontSize: '14px',
  fontWeight: '600'
}

// 统一检查表及分区空态均由共享纯展示逻辑计算
const allCheckItems = computed(() => collectInspectionItems(inspectionResult.value, resultInspectionOptions.value))
const checkSectionStates = computed(() => collectInspectionSectionStates(inspectionResult.value, resultInspectionOptions.value))

// 圆环进度条计算
const scoreCircle = computed(() => {
  const circumference = 2 * Math.PI * 45
  return `${circumference} ${circumference}`
})

const scoreOffset = computed(() => {
  if (!inspectionResult.value) return 283
  const circumference = 2 * Math.PI * 45
  const progress = inspectionResult.value.score / 100
  return circumference * (1 - progress)
})

// 监听历史对话框打开
watch(historyDialogVisible, (visible) => {
  if (visible) {
    loadHistory()
  } else {
    historyTableRef.value?.clearSelection()
    selectedHistoryIds.value = []
    exportableHistoryIds.value = []
  }
})

// 获取评分样式类
const getScoreClass = (score: number) => {
  if (score >= 80) return 'score-excellent'
  if (score >= 60) return 'score-good'
  return 'score-poor'
}

// 获取问题图标样式
const getIssueIconClass = () => {
  if (!inspectionResult.value) return 'stat-icon-blue'
  const issues = inspectionResult.value.summary.warningChecks + inspectionResult.value.summary.failedChecks
  if (issues === 0) return 'stat-icon-green'
  if (inspectionResult.value.summary.failedChecks > 0) return 'stat-icon-red'
  return 'stat-icon-orange'
}

// 获取问题数量样式
const getIssueClass = () => {
  if (!inspectionResult.value) return ''
  if (inspectionResult.value.summary.failedChecks > 0) return 'error-text'
  if (inspectionResult.value.summary.warningChecks > 0) return 'warning-text'
  return 'success-text'
}

const isFiniteNumber = (value: unknown): value is number => {
  return typeof value === 'number' && Number.isFinite(value)
}

const formatMetricValue = (value: unknown, collected?: boolean, digits = 1, suffix = '') => {
  if (collected === false) return '未采集'
  if (value === undefined || value === null || value === '') return '-'
  if (typeof value === 'number') {
    return isFiniteNumber(value) ? `${value.toFixed(digits)}${suffix}` : '-'
  }
  return `${value}${suffix}`
}

const formatPercent = (value: unknown, collected?: boolean) => {
  return formatMetricValue(value, collected, 1, '%')
}

const formatDuration = (duration?: number | null) => {
  return isFiniteNumber(duration) ? `${duration}秒` : '-'
}

const getInspectionStatusType = (status: string) => {
  switch (status) {
    case 'completed': return 'success'
    case 'failed': return 'danger'
    case 'running': return 'warning'
    default: return 'info'
  }
}

const getInspectionStatusText = (status: string) => {
  switch (status) {
    case 'pending': return '等待中'
    case 'running': return '巡检中'
    case 'completed': return '已完成'
    case 'failed': return '失败'
    default: return '未知'
  }
}

// 获取容量样式
const getCapacityClass = (percent: number) => {
  if (percent > 85) return 'error-text'
  if (percent > 70) return 'warning-text'
  return 'success-text'
}

// 加载集群列表
const loadClusters = async () => {
  try {
    const data = await getClusterList() as unknown as Cluster[]
    clusterList.value = Array.isArray(data) ? data : []
    const firstCluster = clusterList.value[0]
    if (firstCluster && selectedClusterIds.value.length === 0) {
      selectedClusterIds.value = [firstCluster.id]
    }
  } catch (error: any) {
    ElMessage.error('获取集群列表失败: ' + (error.message || '未知错误'))
  }
}

// 处理集群变更
const handleClusterChange = () => {
  inspectionResult.value = null
  currentInspection.value = null
}

const toggleSelectAll = () => {
  selectedClusterIds.value = allClustersSelected.value ? [] : clusterList.value.map(cluster => cluster.id)
  handleClusterChange()
}

// 开始巡检：先弹出巡检选项
const handleStartInspection = () => {
  if (selectedClusterIds.value.length === 0) {
    ElMessage.warning('请先选择集群')
    return
  }
  optionsDialogVisible.value = true
}

// 确认选项后执行巡检
const confirmStartInspection = async () => {
  optionsDialogVisible.value = false
  activeInspectionOptions.value = { ...inspectionOptions.value }
  inspecting.value = true
  inspectionResult.value = null
  progressInfo.value = {
    inspectionId: 0,
    status: 'running',
    progress: 0,
    currentStep: '初始化巡检...',
    completedClusters: 0,
    totalClusters: selectedClusterIds.value.length
  }
  currentInspectionIds.value = []
  currentInspectionId.value = undefined
  batchProgress.value = null

  try {
    const data = await startInspection({
      clusterIds: [...selectedClusterIds.value],
      options: { ...inspectionOptions.value }
    })
    const inspectionIds = data.inspectionIds?.length
      ? data.inspectionIds
      : data.inspectionId ? [data.inspectionId] : []
    if (inspectionIds.length === 0) throw new Error('后端未返回巡检ID')
    currentInspectionIds.value = inspectionIds
    pollProgress()
  } catch (error: any) {
    inspecting.value = false
    ElMessage.error('启动巡检失败: ' + (error.message || '未知错误'))
  }
}

const handleScheduledInspectionRun = (payload: {
  inspectionIds: number[]
  options: InspectionOptions
  scheduleName: string
}) => {
  if (inspecting.value || payload.inspectionIds.length === 0) return
  if (pollTimer) clearTimeout(pollTimer)
  activeInspectionOptions.value = { ...payload.options }
  resultInspectionOptions.value = { ...payload.options }
  currentInspection.value = null
  inspectionResult.value = null
  currentInspectionId.value = undefined
  currentInspectionIds.value = [...payload.inspectionIds]
  batchProgress.value = null
  activeTab.value = 'overview'
  inspecting.value = true
  progressInfo.value = {
    inspectionId: 0,
    status: 'running',
    progress: 0,
    currentStep: `计划“${payload.scheduleName}”立即执行，正在获取进度...`,
    completedClusters: 0,
    totalClusters: payload.inspectionIds.length
  }
  pollProgress()
}

// 使用单个定时器轮询整批进度
const pollProgress = async () => {
  if (currentInspectionIds.value.length === 0) return

  try {
    const data = await getBatchInspectionProgress(currentInspectionIds.value)
    batchProgress.value = data
    const active = data.pending + data.running
    progressInfo.value = {
      inspectionId: currentInspectionIds.value[0] || 0,
      status: active > 0 ? 'running' : 'completed',
      progress: data.progress,
      currentStep: active > 0 ? `等待 ${data.pending}，执行中 ${data.running}` : `完成 ${data.completed}，失败 ${data.failed}`,
      completedClusters: data.completed + data.failed,
      totalClusters: data.total
    }

    if (active > 0) {
      pollTimer = setTimeout(pollProgress, 1000)
      return
    }

    inspecting.value = false
    const firstCompleted = data.items.find(item => item.status === 'completed')
    if (firstCompleted) {
      currentInspectionId.value = firstCompleted.inspectionId
      await loadInspectionResult(activeInspectionOptions.value)
    }
    if (data.failed > 0) {
      ElMessage.warning(`批量巡检结束：${data.completed} 个成功，${data.failed} 个失败`)
    } else {
      ElMessage.success('批量巡检完成')
    }
  } catch (error) {
    pollTimer = setTimeout(pollProgress, 2000)
  }
}

const viewBatchReport = async (item: BatchInspectionProgressItem) => {
  currentInspectionId.value = item.inspectionId
  await loadInspectionResult(activeInspectionOptions.value)
}

// 加载巡检结果
const loadInspectionResult = async (options?: InspectionOptions) => {
  if (!currentInspectionId.value) return

  try {
    const data = await getInspectionResult(currentInspectionId.value)
    currentInspection.value = data.inspection
    resultInspectionOptions.value = data.result.options || options
    inspectionResult.value = data.result
  } catch (error: any) {
    ElMessage.error('获取巡检结果失败: ' + (error.message || '未知错误'))
  }
}

const getExportHeader = (headers: any, name: string) => {
  if (!headers) return ''
  const value = typeof headers.get === 'function'
    ? headers.get(name)
    : headers[name] || headers[name.toLowerCase()]
  return typeof value === 'string' ? value : ''
}

const getBackendErrorMessage = (data: any) => {
  const message = data?.message || data?.msg || data?.error || data?.detail
  return typeof message === 'string' && message.trim() ? message : ''
}

const parseJsonBlobMessage = async (blob: Blob) => {
  const fallback = '后端返回了 JSON 错误，未生成报告'
  try {
    const data = JSON.parse(await blob.text())
    return getBackendErrorMessage(data) || fallback
  } catch {
    return fallback
  }
}

const isJsonContent = (contentType: string) => contentType.toLowerCase().includes('json')

const getContentDispositionFilename = (disposition: string) => {
  if (!disposition) return ''
  const encodedMatch = disposition.match(/filename\*\s*=\s*([^;]+)/i)
  if (encodedMatch) {
    let value = (encodedMatch[1] || '').trim().replace(/^["']|["']$/g, '').replace(/^UTF-8''/i, '')
    try {
      value = decodeURIComponent(value)
    } catch {
      // 保留未解码的安全文件名，后续仍会清理路径和扩展名。
    }
    return value
  }
  const normalMatch = disposition.match(/filename\s*=\s*"([^"]*)"|filename\s*=\s*([^;]+)/i)
  return (normalMatch?.[1] || normalMatch?.[2] || '').trim().replace(/^["']|["']$/g, '')
}

const downloadInspectionReport = async (response: any, format: InspectionExportFormat, fallbackBase: string) => {
  const blob = response?.data instanceof Blob ? response.data : response instanceof Blob ? response : null
  if (!blob) throw new Error('导出响应不是有效文件')

  const headers = response?.headers
  const contentType = getExportHeader(headers, 'content-type') || blob.type || ''
  if (isJsonContent(contentType)) {
    throw new Error(await parseJsonBlobMessage(blob))
  }

  const disposition = getExportHeader(headers, 'content-disposition')
  const extension = format === 'excel' ? 'xlsx' : 'html'
  const rawFilename = getContentDispositionFilename(disposition) || `${fallbackBase}.${extension}`
  const basename = rawFilename.split(/[\\/]/).pop() || `${fallbackBase}.${extension}`
  const safeFilename = basename.replace(/[<>:"/\\|?*\x00-\x1F]/g, '_').trim()
  const filenameBase = safeFilename.replace(/\.[^.]+$/, '') || fallbackBase
  const filename = `${filenameBase}.${extension}`

  const url = window.URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.style.display = 'none'
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.URL.revokeObjectURL(url)
}

const getExportErrorMessage = async (error: any) => {
  const response = error?.response
  const responseData = response?.data
  const blob = responseData instanceof Blob
    ? responseData
    : responseData?.data instanceof Blob ? responseData.data : null
  if (blob) {
    const contentType = getExportHeader(response?.headers, 'content-type')
      || getExportHeader(responseData?.headers, 'content-type')
      || blob.type
      || ''
    if (isJsonContent(contentType)) return parseJsonBlobMessage(blob)
  }
  return getBackendErrorMessage(responseData)
    || getBackendErrorMessage(responseData?.data)
    || error?.message
    || '未知错误'
}

const runInspectionExport = async (
  loader: () => Promise<any>,
  format: InspectionExportFormat,
  fallbackBase: string
) => {
  if (exporting.value) return
  exporting.value = true
  try {
    const response = await loader()
    await downloadInspectionReport(response, format, fallbackBase)
    ElMessage.success('导出成功')
  } catch (error: any) {
    ElMessage.error('导出失败: ' + await getExportErrorMessage(error))
  } finally {
    exporting.value = false
  }
}

const handleExportSingle = (format: InspectionExportFormat) => {
  const inspectionId = currentInspectionId.value
  if (!inspectionId) return
  const clusterName = currentInspection.value?.clusterName || 'report'
  const fallbackBase = `cluster-inspection-${clusterName}-${inspectionId}-${new Date().toISOString().slice(0, 10)}`
  return runInspectionExport(() => exportInspection(inspectionId, format), format, fallbackBase)
}

const handleExportCurrentBatch = (format: InspectionExportFormat) => {
  const inspectionIds = [...currentInspectionIds.value]
  if (!inspectionIds.length || inspecting.value) return
  const fallbackBase = `cluster-inspection-batch-${inspectionIds.length}-${new Date().toISOString().slice(0, 10)}`
  return runInspectionExport(() => exportInspectionBatch(inspectionIds, format), format, fallbackBase)
}

const handleExportSelectedHistory = (format: InspectionExportFormat) => {
  const inspectionIds = [...exportableHistoryIds.value]
  if (!inspectionIds.length) return
  const fallbackBase = `cluster-inspection-selected-${inspectionIds.length}-${new Date().toISOString().slice(0, 10)}`
  return runInspectionExport(() => exportInspectionBatch(inspectionIds, format), format, fallbackBase)
}

const isHistoryRowSelectable = (row: InspectionHistoryItem) => row.status === 'completed' || row.status === 'failed'

const handleHistorySelectionChange = (rows: InspectionHistoryItem[]) => {
  selectedHistoryIds.value = rows.filter(row => row.status === 'completed' || row.status === 'failed').map(row => row.id)
  exportableHistoryIds.value = rows.filter(row => row.status === 'completed').map(row => row.id)
}

// 加载历史记录
const loadHistory = async () => {
  historyLoading.value = true
  try {
    const data = await getInspectionHistory({
      clusterId: selectedClusterId.value,
      page: historyPage.value,
      pageSize: historyPageSize.value
    })
    historyList.value = data.list || []
    historyTotal.value = data.total
  } catch (error: any) {
    ElMessage.error('获取历史记录失败: ' + (error.message || '未知错误'))
  } finally {
    historyLoading.value = false
  }
}

// 查看历史记录
const handleViewHistory = async (item: InspectionHistoryItem) => {
  currentInspectionId.value = item.id
  await loadInspectionResult()
  historyDialogVisible.value = false
}

const handleBatchDeleteHistory = async () => {
  const inspectionIds = [...selectedHistoryIds.value]
  if (!inspectionIds.length || batchDeleting.value) return
  try {
    await ElMessageBox.confirm(
      `确定要永久删除选中的 ${inspectionIds.length} 条巡检记录吗？删除后不可恢复。`,
      '批量删除巡检记录',
      { type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消' }
    )
  } catch {
    return
  }

  batchDeleting.value = true
  try {
    const result = await batchDeleteInspections(inspectionIds)
    const deleted = Number(result?.deleted || 0)
    const skipped = Number(result?.skipped || 0)
    historyTotal.value = Math.max(0, historyTotal.value - deleted)
    const maxPage = Math.max(1, Math.ceil(historyTotal.value / historyPageSize.value))
    if (historyPage.value > maxPage) historyPage.value = maxPage

    historyTableRef.value?.clearSelection()
    selectedHistoryIds.value = []
    exportableHistoryIds.value = []
    if (deleted === 0) {
      ElMessage.warning(`未删除记录，${skipped} 条不可删除或已不存在`)
    } else if (skipped > 0) {
      ElMessage.warning(`已删除 ${deleted} 条，跳过 ${skipped} 条不可删除或已不存在的记录`)
    } else {
      ElMessage.success(`已删除 ${deleted} 条巡检记录`)
    }
    await loadHistory()
  } catch (error: any) {
    ElMessage.error('批量删除失败: ' + (error.message || '未知错误'))
  } finally {
    batchDeleting.value = false
  }
}

// 删除历史记录
const handleDeleteHistory = async (item: InspectionHistoryItem) => {
  try {
    await ElMessageBox.confirm('确定要删除这条巡检记录吗?', '提示', {
      type: 'warning'
    })
    await deleteInspection(item.id)
    historyTableRef.value?.toggleRowSelection(item, false)
    selectedHistoryIds.value = selectedHistoryIds.value.filter(id => id !== item.id)
    exportableHistoryIds.value = exportableHistoryIds.value.filter(id => id !== item.id)
    ElMessage.success('删除成功')
    await loadHistory()
  } catch (error: any) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败: ' + (error.message || '未知错误'))
    }
  }
}

onMounted(() => {
  loadClusters()
})

onUnmounted(() => {
  if (pollTimer) clearTimeout(pollTimer)
})
</script>

<style scoped>
.inspection-container {
  padding: 0;
  background-color: transparent;
}

/* 页面头部 */
.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  margin-bottom: 16px;
  padding: 16px 20px;
  background: #FFFFFF;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  box-shadow: var(--shadow-xs);
}

.page-title-group {
  display: flex;
  align-items: flex-start;
  gap: 16px;
}

.page-title-icon {
  width: 48px;
  height: 48px;
  background: #F4F4F5;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #18181B;
  font-size: 22px;
  flex-shrink: 0;
  border: 1px solid #E4E4E7;
}

.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  color: #18181B;
  line-height: 1.3;
}

.page-subtitle {
  margin: 4px 0 0 0;
  font-size: 13px;
  color: #71717A;
  line-height: 1.4;
}

.header-actions {
  display: flex;
  gap: 12px;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.cluster-select {
  width: 360px;
}

.selected-count {
  color: #3F3F46;
  font-size: 13px;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.batch-summary {
  margin: 14px 0 10px;
  color: #3F3F46;
  font-size: 14px;
}

.black-button {
  background-color: #18181B !important;
  color: #FFFFFF !important;
  border-color: #18181B !important;
  border-radius: 6px;
  padding: 10px 20px;
  font-weight: 500;
}

.black-button:hover {
  background-color: #27272A !important;
  border-color: #27272A !important;
}

/* 进度条 */
.progress-section {
  margin-bottom: 16px;
}

.progress-card {
  padding: 24px;
  background: #FFFFFF;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  box-shadow: var(--shadow-xs);
}

.progress-header {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 20px;
}

.progress-animation {
  width: 40px;
  height: 40px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.progress-spinner {
  width: 32px;
  height: 32px;
  border: 3px solid #F4F4F5;
  border-top-color: #18181B;
  border-radius: 50%;
  animation: spin 1s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

.progress-info {
  flex: 1;
}

.progress-title {
  display: block;
  font-size: 16px;
  font-weight: 600;
  color: #18181B;
  margin-bottom: 4px;
}

.progress-step {
  font-size: 14px;
  color: #71717A;
}

.progress-text {
  font-size: 14px;
  font-weight: 600;
  color: #18181B;
  font-variant-numeric: tabular-nums;
}

/* 空状态 */
.empty-state {
  background: #FFFFFF;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  box-shadow: var(--shadow-xs);
  padding: 60px 40px;
}

.empty-content {
  max-width: 600px;
  margin: 0 auto;
  text-align: center;
}

.empty-icon {
  width: 100px;
  height: 100px;
  margin: 0 auto 24px;
  background: #F4F4F5;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #18181B;
  font-size: 48px;
  border: 1px solid #E4E4E7;
}

.empty-title {
  margin: 0 0 12px;
  font-size: 24px;
  font-weight: 600;
  color: #18181B;
}

.empty-desc {
  margin: 0 0 32px;
  font-size: 14px;
  color: #71717A;
  line-height: 1.6;
}

.empty-features {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 16px;
  margin-bottom: 32px;
}

.feature-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 16px;
  background: #F4F4F5;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  font-size: 13px;
  color: #3F3F46;
}

.feature-item .el-icon {
  font-size: 16px;
  color: #18181B;
}

.start-btn {
  height: 44px;
  padding: 0 32px;
  font-size: 15px;
}

/* 结果部分 */
.result-section {
  background: #FFFFFF;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  box-shadow: var(--shadow-xs);
  padding: 20px;
}

/* 统计卡片 */
.stats-grid {
  display: grid;
  grid-template-columns: minmax(280px, 1.35fr) repeat(4, 1fr);
  gap: 16px;
  margin-bottom: 24px;
}

.stat-card {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 16px;
  background: #FAFAFA;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  transition: all 0.3s ease;
}

.stat-card:not(.score-card):hover {
  background: #F4F4F5;
}

/* 评分圆环卡片 */
.score-card {
  grid-row: span 1;
  justify-content: center;
  padding: 20px;
  background: #FAFAFA;
  border: 1px solid #E4E4E7;
}

.score-formula {
  display: flex;
  flex-direction: column;
  gap: 6px;
  color: #3F3F46;
  font-size: 12px;
  line-height: 1.5;
}

.score-formula code {
  color: #18181B;
  font-weight: 600;
  overflow-wrap: anywhere;
}

.inspection-origin {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 16px;
  padding: 10px 12px;
  border-radius: 6px;
  color: #3F3F46;
  background: #FAFAFA;
  border: 1px solid #E4E4E7;
  font-size: 13px;
}

.origin-scheduled-time,
.history-scheduled-for {
  color: #71717A;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.history-schedule-name {
  margin-top: 5px;
  color: #3F3F46;
  font-size: 12px;
  overflow-wrap: anywhere;
}

.score-circle {
  position: relative;
  width: 100px;
  height: 100px;
  flex-shrink: 0;
}

.score-circle svg {
  width: 100%;
  height: 100%;
  transform: rotate(-90deg);
}

.score-circle .score-bg {
  fill: none;
  stroke: #E4E4E7;
  stroke-width: 8;
}

.score-circle .score-progress {
  fill: none;
  stroke: #18181B;
  stroke-width: 8;
  stroke-linecap: round;
  transition: stroke-dashoffset 0.8s ease;
}

.score-circle.score-excellent .score-progress {
  stroke: #16A34A;
}

.score-circle.score-good .score-progress {
  stroke: #D97706;
}

.score-circle.score-poor .score-progress {
  stroke: #DC2626;
}

.score-value {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -60%);
  font-size: 28px;
  font-weight: 700;
  color: #18181B;
  font-variant-numeric: tabular-nums;
}

.score-label {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, 50%);
  font-size: 12px;
  color: #71717A;
}

.stat-icon {
  width: 48px;
  height: 48px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 24px;
  flex-shrink: 0;
}

.stat-icon .el-icon {
  font-size: 24px;
  color: inherit;
}

.stat-icon-blue {
  background: #F4F4F5;
  color: #18181B;
  border: 1px solid #E4E4E7;
}

.stat-icon-green {
  background: #ECFDF5;
  color: #16A34A;
  border: 1px solid #BBF7D0;
}

.stat-icon-orange {
  background: #FFFBEB;
  color: #D97706;
  border: 1px solid #FDE68A;
}

.stat-icon-red {
  background: #FEF2F2;
  color: #DC2626;
  border: 1px solid #FECACA;
}

.stat-content {
  flex: 1;
}

.stat-label {
  font-size: 13px;
  color: #71717A;
  margin-bottom: 4px;
}

.stat-value {
  font-size: 24px;
  font-weight: 700;
  color: #18181B;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}

.stat-value.score-excellent {
  color: #16A34A;
}

.stat-value.score-good {
  color: #D97706;
}

.stat-value.score-poor {
  color: #DC2626;
}

.inspection-tabs {
  :deep(.el-tabs__header) {
    margin-bottom: 20px;
  }

  :deep(.el-tabs__item) {
    font-size: 14px;
    font-weight: 500;
  }

  :deep(.el-tabs__item.is-active) {
    color: #18181B;
    font-weight: 600;
  }

  :deep(.el-tabs__active-bar) {
    background-color: #18181B;
  }
}

/* 概览内容 */
.overview-content {
  padding: 0;
}

.result-summary {
  display: flex;
  gap: 40px;
  margin-bottom: 24px;
  padding: 20px;
  background: #FAFAFA;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
}

.summary-item {
  display: flex;
  align-items: center;
  gap: 12px;
}

.summary-item .el-icon {
  font-size: 24px;
}

.summary-item.success .el-icon {
  color: #16A34A;
}

.summary-item.warning .el-icon {
  color: #D97706;
}

.summary-item.error .el-icon {
  color: #DC2626;
}

.summary-label {
  font-size: 14px;
  color: #71717A;
}

.summary-value {
  font-size: 24px;
  font-weight: 700;
  color: #18181B;
  font-variant-numeric: tabular-nums;
}

/* Tab内容 */
.tab-content {
  padding: 0;
}

.info-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 16px;
  margin-bottom: 24px;
  padding: 16px;
  background: #FAFAFA;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
}

.info-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.info-label {
  font-size: 13px;
  color: #71717A;
}

.info-value {
  font-size: 18px;
  font-weight: 600;
  color: #18181B;
  font-variant-numeric: tabular-nums;
}

.success-text {
  color: #16A34A;
}

.warning-text {
  color: #D97706;
}

.error-text {
  color: #DC2626;
}

/* 表格 */
.check-items-table {
  margin-top: 16px;
}

.table-title {
  margin: 0 0 12px 0;
  font-size: 14px;
  font-weight: 600;
  color: #18181B;
}

/* 导出按钮 */
.export-actions {
  display: flex;
  justify-content: center;
  gap: 16px;
  margin-top: 24px;
  padding-top: 24px;
  border-top: 1px solid #E4E4E7;
}

.batch-export-actions {
  display: flex;
  gap: 10px;
  margin: 0 0 12px;
}

.history-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  margin-bottom: 12px;
  color: #3F3F46;
}

.history-export-actions {
  display: flex;
  gap: 10px;
}

.target-list {
  max-width: 100%;
  line-height: 20px;
}

.target-line,
.target-total {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.target-total {
  color: #71717A;
  font-size: 12px;
}

:global(.history-dialog) {
  max-width: 1600px;
}

:global(.inspection-target-tooltip) {
  max-width: min(720px, 80vw);
}

:global(.inspection-target-tooltip .target-tooltip-content) {
  max-height: 50vh;
  overflow: auto;
  line-height: 22px;
  white-space: normal;
  overflow-wrap: anywhere;
}

/* 分页 */
.pagination-wrapper {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

/* 响应式 */
@media (max-width: 1200px) {
  .stats-grid {
    grid-template-columns: repeat(3, 1fr);
  }

  .score-card {
    grid-column: span 1;
  }

  .info-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 768px) {
  .stats-grid {
    grid-template-columns: 1fr;
  }

  .info-grid {
    grid-template-columns: 1fr;
  }

  .page-header {
    flex-direction: column;
    gap: 16px;
  }

  .header-actions {
    flex-wrap: wrap;
  }

  .cluster-select {
    width: 100%;
  }

  .empty-features {
    gap: 8px;
  }

  .feature-item {
    padding: 6px 12px;
    font-size: 12px;
  }
}

/* 历史记录空状态 */
.history-empty {
  padding: 60px 20px;
  text-align: center;
}

.history-empty-icon {
  font-size: 64px;
  color: #D4D4D8;
  margin-bottom: 16px;
}

.history-empty-text {
  margin: 0 0 8px;
  font-size: 16px;
  color: #3F3F46;
}

.history-empty-hint {
  margin: 0;
  font-size: 14px;
  color: #71717A;
}
</style>
