import request from '@/utils/request'

export const inspectionApi = {
  // 调度管理
  getSchedules() {
    return request.get('/api/v1/plugins/monitor/inspections/schedules')
  },

  getSchedule(id: number) {
    return request.get(`/api/v1/plugins/monitor/inspections/schedules/${id}`)
  },

  createSchedule(data: any) {
    return request.post('/api/v1/plugins/monitor/inspections/schedules', data)
  },

  updateSchedule(id: number, data: any) {
    return request.put(`/api/v1/plugins/monitor/inspections/schedules/${id}`, data)
  },

  deleteSchedule(id: number) {
    return request.delete(`/api/v1/plugins/monitor/inspections/schedules/${id}`)
  },

  runSchedule(id: number) {
    return request.post(`/api/v1/plugins/monitor/inspections/schedules/${id}/run`)
  },

  // 报告管理
  getReports(limit: number = 20) {
    return request.get('/api/v1/plugins/monitor/inspections/reports', { params: { limit } })
  },

  getLatestReport() {
    return request.get('/api/v1/plugins/monitor/inspections/reports/latest')
  },

  getReport(id: number) {
    return request.get(`/api/v1/plugins/monitor/inspections/reports/${id}`)
  },

  getReportDetail(id: number) {
    return request.get(`/api/v1/plugins/monitor/inspections/reports/${id}/detail`)
  },

  deleteReport(id: number) {
    return request.delete(`/api/v1/plugins/monitor/inspections/reports/${id}`)
  },

  clearReports(keepDays: number = 0) {
    return request.delete('/api/v1/plugins/monitor/inspections/reports/clean', { params: { keepDays } })
  },

  // 手动巡检
  runManualInspection(data: any) {
    return request.post('/api/v1/plugins/monitor/inspections/run', data)
  },

  // 通知对象
  getNoticeObjects() {
    return request.get('/api/v1/plugins/monitor/notice-objects')
  }
}

// ========== K8s 集群巡检接口 ==========
export function startInspection(data: { clusterIds: number[]; options?: InspectionOptions }) {
  return request.post<any, StartInspectionResponse>('/api/v1/plugins/kubernetes/inspection/start', data)
}

export function getInspectionProgress(inspectionId: number) {
  return request.get<any, InspectionProgress>(`/api/v1/plugins/kubernetes/inspection/progress/${inspectionId}`)
}

export function getBatchInspectionProgress(inspectionIds: number[]) {
  return request.post<any, BatchInspectionProgress>('/api/v1/plugins/kubernetes/inspection/progress/batch', { inspectionIds })
}

export function getInspectionResult(inspectionId: number) {
  return request.get<any, InspectionResultResponse>(`/api/v1/plugins/kubernetes/inspection/result/${inspectionId}`)
}

export function getInspectionHistory(params: { clusterId?: number; page?: number; pageSize?: number }) {
  return request.get<any, InspectionHistoryResponse>('/api/v1/plugins/kubernetes/inspection/history', { params })
}

export function deleteInspection(inspectionId: number) {
  return request.delete(`/api/v1/plugins/kubernetes/inspection/${inspectionId}`)
}

export interface BatchDeleteInspectionsResponse {
  deleted: number
  skipped: number
}

export function batchDeleteInspections(inspectionIds: number[]) {
  return request.post<any, BatchDeleteInspectionsResponse>('/api/v1/plugins/kubernetes/inspection/batch-delete', { inspectionIds })
}

export type InspectionExportFormat = 'excel' | 'html'

const exportRequestConfig = {
  responseType: 'blob' as const,
  headers: { 'X-Silent-Error': '1' },
  // request 的 Blob 拦截器只返回响应体，这里同时保留响应头供下载文件名解析。
  transformResponse: [(data: Blob, headers: any) => ({ data, headers })]
}

export function exportInspection(inspectionId: number, format: InspectionExportFormat = 'excel') {
  return request.get(`/api/v1/plugins/kubernetes/inspection/export/${inspectionId}`, {
    ...exportRequestConfig,
    params: { format }
  })
}

export function exportInspectionBatch(inspectionIds: number[], format: InspectionExportFormat) {
  return request.post('/api/v1/plugins/kubernetes/inspection/export/batch', { inspectionIds, format }, exportRequestConfig)
}

export interface StartInspectionResponse {
  inspectionId?: number
  inspectionIds?: number[]
}

export interface InspectionOptions {
  checkCluster: boolean
  checkNodes: boolean
  checkWorkloads: boolean
  checkNetwork: boolean
  checkStorage: boolean
  checkSecurity: boolean
  checkConfig: boolean
  checkCapacity: boolean
  checkEvents: boolean
  checkCerts: boolean
  checkKeyNamespaces: boolean
  checkMiddleware: boolean
  checkHarmonyCloud: boolean
  checkNodeOS: boolean
}

export type InspectionSource = 'manual' | 'schedule_auto' | 'schedule_manual'
export type InspectionScheduleStatus = 'pending' | 'running' | 'completed' | 'failed' | string

export interface InspectionSchedule {
  id: number
  name: string
  clusterIds: number[]
  options: InspectionOptions
  cronExpr: string
  timezone: string
  enabled: boolean
  createdBy?: number | string
  lastRunAt?: string | null
  nextRunAt?: string | null
  lastStatus?: InspectionScheduleStatus | null
  lastError?: string | null
  createdAt?: string
  updatedAt?: string
}

export interface InspectionSchedulePayload {
  name: string
  clusterIds: number[]
  options: InspectionOptions
  cronExpr: string
  timezone: string
  enabled: boolean
}

export type InspectionScheduleListResponse = InspectionSchedule[] | {
  list?: InspectionSchedule[]
  schedules?: InspectionSchedule[]
}

const kubernetesInspectionScheduleBase = '/api/v1/plugins/kubernetes/inspection/schedules'

export function getInspectionSchedules() {
  return request.get<any, InspectionScheduleListResponse>(kubernetesInspectionScheduleBase)
}

export function createInspectionSchedule(data: InspectionSchedulePayload) {
  return request.post<any, InspectionSchedule>(kubernetesInspectionScheduleBase, data)
}

export function updateInspectionSchedule(scheduleId: number, data: InspectionSchedulePayload) {
  return request.put<any, InspectionSchedule>(`${kubernetesInspectionScheduleBase}/${scheduleId}`, data)
}

export function deleteInspectionSchedule(scheduleId: number) {
  return request.delete(`${kubernetesInspectionScheduleBase}/${scheduleId}`)
}

export function toggleInspectionSchedule(scheduleId: number, enabled: boolean) {
  return request.post(`${kubernetesInspectionScheduleBase}/${scheduleId}/toggle`, { enabled })
}

export function runInspectionSchedule(scheduleId: number) {
  return request.post<any, StartInspectionResponse>(`${kubernetesInspectionScheduleBase}/${scheduleId}/run`)
}

export interface ClusterInspection {
  id: number
  clusterId: number
  clusterName: string
  status: string
  score: number
  checkCount: number
  passCount: number
  warningCount: number
  failCount: number
  duration: number
  reportData: string
  startTime: string | null
  endTime: string | null
  source?: InspectionSource
  scheduleId?: number | null
  scheduleName?: string | null
  scheduledFor?: string | null
}

export interface InspectionProgress {
  inspectionId: number
  status: string
  progress: number
  currentStep: string
  completedClusters: number
  totalClusters: number
}

export interface BatchInspectionProgressItem {
  inspectionId: number
  clusterId: number
  clusterName: string
  status: 'pending' | 'running' | 'completed' | 'failed'
  score: number
  duration: number
}

export interface BatchInspectionProgress {
  total: number
  pending: number
  running: number
  completed: number
  failed: number
  progress: number
  items: BatchInspectionProgressItem[]
}

export interface InspectionResultResponse {
  inspection: ClusterInspection
  result: InspectionResult
}

export interface InspectionHistoryResponse {
  list: InspectionHistoryItem[]
  total: number
}

export interface InspectionResult {
  clusterId: number
  clusterName: string
  score: number
  summary: any
  details: any
  options?: InspectionOptions
  // 各检查分区（含 hc-baseCheck 集成分区），结构由后端定义
  clusterInfo?: any
  nodeHealth?: any
  components?: any
  workloads?: any
  network?: any
  storage?: any
  security?: any
  config?: any
  capacity?: any
  events?: any
  certs?: any
  keyNamespaces?: any
  nodeOS?: any
  middleware?: any
  harmonyCloud?: any
}

export interface InspectionHistoryItem {
  id: number
  clusterId: number
  clusterName: string
  status: string
  score: number
  checkCount: number
  passCount: number
  warningCount: number
  failCount: number
  duration: number
  createdAt: string
  startTime?: string | null
  endTime?: string | null
  source?: InspectionSource
  scheduleId?: number | null
  scheduleName?: string | null
  scheduledFor?: string | null
}

export type CheckSeverity = 'critical' | 'major' | 'minor'

export interface CheckTarget {
  kind?: string
  namespace?: string
  name?: string
  node?: string
  container?: string
  path?: string
}

export interface CheckItem {
  category: string
  name: string
  status: string
  value?: string
  expected?: string
  detail?: string
  suggestion?: string
  severity?: CheckSeverity
  targets?: CheckTarget[]
  targetTotal?: number
}

export interface NodeResource {
  name: string
  status: string
  cpuCapacity?: string
  cpuUsed?: string
  cpuUsagePercent?: number
  cpuUsageCollected?: boolean
  memoryCapacity?: string
  memoryUsed?: string
  memoryPercent?: number
  memoryUsageCollected?: boolean
  diskMaxPercent?: number
  diskMaxMount?: string
  diskUsageCollected?: boolean
  podCount?: number
  podCapacity?: number
}

export interface NodeOSMetric {
  nodeName: string
  missing?: boolean
  cpuCores?: number
  cpuUsedCores?: number
  cpuUsedCollected?: boolean
  cpuUsagePercent?: number
  cpuUsageCollected?: boolean
  memoryUsed?: string
  memoryTotal?: string
  memUsedPercent?: number
  memoryUsageCollected?: boolean
  diskMaxPercent?: number
  diskMaxMount?: string
  diskUsageCollected?: boolean
  load5?: number
  loadRatio?: number
  swapTotalMB?: number
  timeOffsetSec?: number
}

// ========== 集群级巡检配置（仅 admin） ==========
export function getInspectionConfig(clusterId: number) {
  return request.get(`/api/v1/plugins/kubernetes/clusters/${clusterId}/inspection-config`)
}

export function updateInspectionConfig(clusterId: number, data: { config: any; monitorDatasourceId: number | null }) {
  return request.put(`/api/v1/plugins/kubernetes/clusters/${clusterId}/inspection-config`, data)
}

// 自动关联全部未绑定集群的 Prometheus 数据源（仅 admin）
export function autoBindMonitorDataSources() {
  return request.post('/api/v1/plugins/kubernetes/inspection/auto-bind-datasources', {}, { timeout: 300000 })
}

// monitor 数据源列表（用于节点 OS 巡检的数据源关联）
export function getMonitorDataSources() {
  return request.get('/api/v1/plugins/monitor/datasources')
}