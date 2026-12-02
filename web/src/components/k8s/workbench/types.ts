import type { Cluster, NodeInfo, PodInfo, WorkloadInfo } from '@/api/kubernetes'

export type ActivitySection =
  | 'overview'
  | 'resources'
  | 'logs'
  | 'terminal'
  | 'events'
  | 'settings'

export type BottomTabKey = 'problems' | 'events' | 'logs'

export type WorkspaceTabKind =
  | 'overview'
  | 'pod-overview'
  | 'pod-logs'
  | 'pod-terminal'
  | 'pod-yaml'

export interface WorkspaceTab {
  id: string
  kind: WorkspaceTabKind
  title: string
  closable: boolean
  clusterId: number
  namespace?: string
  podName?: string
}

export type InspectedResource =
  | { kind: 'cluster'; data: Cluster }
  | { kind: 'node'; data: NodeInfo }
  | { kind: 'workload'; data: WorkloadInfo }
  | { kind: 'pod'; data: PodInfo }

export interface ProblemItem {
  id: string
  severity: 'error' | 'warning'
  kind: 'Pod' | 'Node' | 'Event'
  name: string
  namespace?: string
  message: string
  timestamp?: string
}
