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
export function startInspection(data: { clusterIds: number[]; options?: any }) {
  return request.post('/api/v1/plugins/kubernetes/inspection/start', data)
}

export function getInspectionProgress(inspectionId: number) {
  return request.get(`/api/v1/plugins/kubernetes/inspection/progress/${inspectionId}`)
}

export function getBatchInspectionProgress(inspectionIds: number[]) {
  return request.post('/api/v1/plugins/kubernetes/inspection/progress/batch', { inspectionIds })
}

export function getInspectionResult(inspectionId: number) {
  return request.get(`/api/v1/plugins/kubernetes/inspection/result/${inspectionId}`)
}

export function getInspectionHistory(params: { clusterId?: number; page?: number; pageSize?: number }) {
  return request.get('/api/v1/plugins/kubernetes/inspection/history', { params })
}

export function deleteInspection(inspectionId: number) {
  return request.delete(`/api/v1/plugins/kubernetes/inspection/${inspectionId}`)
}

export function exportInspection(inspectionId: number) {
  return request.get(`/api/v1/plugins/kubernetes/inspection/export/${inspectionId}`, { responseType: 'blob' })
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
  startTime: string
  endTime: string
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

export interface InspectionResult {
  clusterId: number
  clusterName: string
  score: number
  summary: any
  details: any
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
  createdAt: string
}

export interface CheckItem {
  name: string
  category: string
  enabled: boolean
  description?: string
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