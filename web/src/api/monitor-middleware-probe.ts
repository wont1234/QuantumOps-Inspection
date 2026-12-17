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
  | 'nacos'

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
  historySaved?: boolean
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
  source?: string
  clusterId?: number
  namespace?: string
  instanceName?: string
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
  probeRevision?: string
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
  return request.post<unknown, MwReport>('/api/v1/plugins/monitor/middleware-probes/run', data, { timeout: 70000 })
}

export const getMiddlewareTargets = (params?: { type?: string; keyword?: string }) => {
  return request.get<unknown, MwTarget[]>('/api/v1/plugins/monitor/middleware-targets', { params })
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

export const testMiddlewareTarget = (id: number, confirmation?: { confirmWrite: true; probeRevision: string }) => {
  return request.post<unknown, MwReport>(`/api/v1/plugins/monitor/middleware-targets/${id}/test`, confirmation, { timeout: 70000 })
}

export interface MwDiscoveredTarget {
  name: string
  namespace: string
  type: MiddlewareType
  addrs: string[]
  params: Record<string, string>
  addrMap: MwAddrMap[]
  tls: boolean
  note?: string
}

export interface MwDiscoveryResult {
  discovered: MwDiscoveredTarget[]
  degraded: boolean
  reason?: string
  hint?: string
}

export const discoverMiddlewareTargets = (clusterId: number, namespace: string, traefikVip = '') => {
  return request.get<unknown, MwDiscoveryResult>('/api/v1/plugins/monitor/middleware-discovery', {
    params: { clusterId, namespace, traefikVip: traefikVip || undefined }
  })
}

export const getMiddlewareTargetHistories = (id: number, params?: { limit?: number }) => {
  return request.get<unknown, MwTestHistory[]>(`/api/v1/plugins/monitor/middleware-targets/${id}/histories`, { params })
}
