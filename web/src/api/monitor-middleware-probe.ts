import request from '@/utils/request'

export type MiddlewareType =
  | 'tcp'
  | 'redis'
  | 'mysql'
  | 'postgresql'
  | 'kingbase'
  | 'elasticsearch'
  | 'kafka'
  | 'zookeeper'
  | 'rocketmq'
  | 'rabbitmq'
  | 'mongodb'

export type StageStatus = 'ok' | 'warn' | 'fail' | 'skip'

export interface MwAddrMap {
  internal: string
  external: string
  remark?: string
}

export interface MwStage {
  key: string
  name: string
  status: StageStatus
  durationMs: number
  detail?: string
  fields?: Record<string, any>
  err?: string
  hint?: string
}

export interface MwReport {
  type: string
  success: boolean
  rootCode: string
  rootCause: string
  failedStage?: string
  stages: MwStage[]
  totalMs: number
  cleanupStatus: string
}

export interface MwProbePayload {
  name?: string
  type: MiddlewareType
  addrs: string[]
  username?: string
  password?: string
  secret?: string
  tls?: boolean
  tlsInsecure?: boolean
  timeoutSeconds?: number
  params?: Record<string, string>
  addrMap?: MwAddrMap[]
  allowWrite?: boolean
  testKeyPrefix?: string
  targetId?: number
}

export interface MwTarget {
  id?: number
  name: string
  type: MiddlewareType
  addrs: string
  username?: string
  password?: string
  secret?: string
  tls?: boolean
  tlsInsecure?: boolean
  timeoutSeconds?: number
  params?: string
  addrMap?: string
  allowWrite?: boolean
  testKeyPrefix?: string
  source?: string
  clusterId?: number
  namespace?: string
  instanceName?: string
  lastResult?: string
  lastTestAt?: string
  lastError?: string
  description?: string
  createdAt?: string
  updatedAt?: string
}

export interface MwTestHistory {
  id: number
  targetId: number
  targetName?: string
  type: string
  endpoint?: string
  success: boolean
  rootCode?: string
  rootCause?: string
  failedStage?: string
  stageCount: number
  durationMs: number
  stages?: string
  cleanupStatus?: string
  operator?: string
  checkedAt: string
}

export const runMiddlewareProbe = (data: MwProbePayload) => {
  return request.post('/api/v1/plugins/monitor/middleware-probes/run', data)
}

export const getMiddlewareTargets = (params?: { type?: string; keyword?: string }) => {
  return request.get('/api/v1/plugins/monitor/middleware-targets', { params })
}

export const createMiddlewareTarget = (data: MwProbePayload & { description?: string }) => {
  return request.post('/api/v1/plugins/monitor/middleware-targets', data)
}

export const updateMiddlewareTarget = (id: number, data: MwProbePayload & { description?: string }) => {
  return request.put(`/api/v1/plugins/monitor/middleware-targets/${id}`, data)
}

export const deleteMiddlewareTarget = (id: number) => {
  return request.delete(`/api/v1/plugins/monitor/middleware-targets/${id}`)
}

export const testMiddlewareTarget = (id: number) => {
  return request.post(`/api/v1/plugins/monitor/middleware-targets/${id}/test`)
}

export const getMiddlewareTargetHistories = (id: number, params?: { limit?: number }) => {
  return request.get(`/api/v1/plugins/monitor/middleware-targets/${id}/histories`, { params })
}
