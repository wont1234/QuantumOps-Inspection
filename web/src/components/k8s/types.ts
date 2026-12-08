export type ErrorKind =
  | 'network'
  | 'forbidden'
  | 'not-found'
  | 'cluster-unreachable'
  | 'unknown'

export interface DataStateError {
  kind: ErrorKind
  title?: string
  message: string
}

export interface K8sColumn<T extends Record<string, unknown>> {
  key: keyof T | string
  label: string
  width?: string
  minWidth?: string
  align?: 'left' | 'center' | 'right'
  sortable?: boolean
  defaultVisible?: boolean
  numeric?: boolean
}

export interface K8sBatchAction<T extends Record<string, unknown>> {
  key: string
  label: string
  variant?: 'outline' | 'primary' | 'destructive'
  readonlySensitive?: boolean
  onAction: (rows: T[]) => void | Promise<void>
}

export interface PodContainerProbe {
  type: 'liveness' | 'readiness' | 'startup'
  summary: string
}

export interface PodContainerPort {
  name?: string
  containerPort: number
  protocol?: string
}

export interface PodContainerEnv {
  name: string
  value?: string
  valueFromSummary?: string
}

export interface PodContainerItem {
  name: string
  image: string
  ready: boolean
  restartCount: number
  state: string
  stateReason?: string
  cpuUsage: number
  cpuRequest: number
  cpuLimit: number
  memoryUsage: number
  memoryRequest: number
  memoryLimit: number
  ports: PodContainerPort[]
  env: PodContainerEnv[]
  probes: PodContainerProbe[]
  volumeMounts: { name: string; mountPath: string; readOnly?: boolean }[]
  command?: string[]
  args?: string[]
}

export interface PodConditionItem {
  type: string
  status: string
  lastTransitionTime?: string
  reason?: string
  message?: string
}

export interface PodOwnerRef {
  kind: string
  name: string
  uid?: string
}

export interface PodDetailModel {
  name: string
  namespace: string
  phase: string
  readyText: string
  restarts: number
  podIP: string
  hostIP: string
  nodeName: string
  qosClass: string
  restartPolicy: string
  serviceAccount: string
  creationTimestamp: string
  labels: Record<string, string>
  annotations: Record<string, string>
  conditions: PodConditionItem[]
  owners: PodOwnerRef[]
  containers: PodContainerItem[]
  metricsAvailable?: boolean
  podCpuUsage?: number
  podMemoryUsage?: number
  rawJson: Record<string, unknown>
}

export interface TopologyNodeItem {
  id: string
  kind: 'ControlPlane' | 'Node' | 'Workload' | 'Pod'
  label: string
  subtitle?: string
  status: string
  namespace?: string
  parentId?: string
}

export interface TopologyEdgeItem {
  id: string
  from: string
  to: string
  healthy: boolean
}

export interface YamlDiffLine {
  type: 'unchanged' | 'added' | 'removed'
  lineNoOld: number | null
  lineNoNew: number | null
  text: string
}

export function classifyApiError(err: unknown): DataStateError {
  if (typeof err === 'object' && err !== null) {
    const record = err as Record<string, unknown>
    const response = record.response as Record<string, unknown> | undefined
    const status = typeof response?.status === 'number'
      ? response.status
      : typeof record.status === 'number'
        ? record.status
        : 0

    const responseData = response?.data as Record<string, unknown> | undefined
    const msg =
      (typeof responseData?.message === 'string' && responseData.message) ||
      (typeof record.message === 'string' && record.message) ||
      '请求失败，请稍后重试'

    const lower = msg.toLowerCase()
    if (status === 403 || lower.includes('forbidden') || lower.includes('权限')) {
      return { kind: 'forbidden', message: msg }
    }
    if (status === 404 || lower.includes('not found') || lower.includes('不存在')) {
      return { kind: 'not-found', message: msg }
    }
    if (
      lower.includes('apiserver') ||
      lower.includes('kubeconfig') ||
      lower.includes('cluster') && (lower.includes('unreachable') || lower.includes('dial') || lower.includes('失联'))
    ) {
      return { kind: 'cluster-unreachable', message: msg }
    }
    if (
      lower.includes('network') ||
      lower.includes('timeout') ||
      lower.includes('econnrefused') ||
      status === 0 ||
      status >= 502
    ) {
      return { kind: 'network', message: msg }
    }
    return { kind: 'unknown', message: msg }
  }

  return {
    kind: 'unknown',
    message: typeof err === 'string' ? err : '请求失败，请稍后重试'
  }
}
