import type {
  CheckItem,
  CheckTarget,
  InspectionOptions,
  InspectionResult,
  InspectionSource
} from '@/api/inspection'

export interface InspectionSectionDefinition {
  key: string
  label: string
  optionKey?: keyof InspectionOptions
}

export const INSPECTION_SECTIONS = [
  { key: 'clusterInfo', label: '集群信息', optionKey: 'checkCluster' },
  { key: 'nodeHealth', label: '节点健康', optionKey: 'checkNodes' },
  { key: 'components', label: '核心组件', optionKey: 'checkCluster' },
  { key: 'workloads', label: '工作负载', optionKey: 'checkWorkloads' },
  { key: 'network', label: '网络', optionKey: 'checkNetwork' },
  { key: 'storage', label: '存储', optionKey: 'checkStorage' },
  { key: 'security', label: '安全', optionKey: 'checkSecurity' },
  { key: 'config', label: '配置', optionKey: 'checkConfig' },
  { key: 'capacity', label: '容量', optionKey: 'checkCapacity' },
  { key: 'events', label: '事件', optionKey: 'checkEvents' },
  { key: 'certs', label: '证书', optionKey: 'checkCerts' },
  { key: 'keyNamespaces', label: '关键组件', optionKey: 'checkKeyNamespaces' },
  { key: 'nodeOS', label: '节点 OS', optionKey: 'checkNodeOS' },
  { key: 'middleware', label: '中间件', optionKey: 'checkMiddleware' },
  { key: 'harmonyCloud', label: '管控平台', optionKey: 'checkHarmonyCloud' }
] as const satisfies readonly InspectionSectionDefinition[]

export type InspectionSectionKey = typeof INSPECTION_SECTIONS[number]['key']

export interface AggregatedCheckItem extends CheckItem {
  section: InspectionSectionKey
  sectionLabel: string
  key: string
  originalIndex: number
}

export type InspectionSectionState = 'ready' | 'disabled' | 'not_executed' | 'collection_failed' | 'no_resources'

export interface InspectionSectionStateItem {
  section: InspectionSectionKey
  sectionLabel: string
  state: InspectionSectionState
}

export interface InspectionItemFilters {
  keyword: string
  section: string
  status: string
  severity: string
  onlyIssues: boolean
  sortMode: 'severity' | 'original'
}

export const INSPECTION_OPTION_FIELDS: ReadonlyArray<{
  key: keyof InspectionOptions
  label: string
}> = [
  { key: 'checkCluster', label: '集群信息（含核心组件）' },
  { key: 'checkNodes', label: '节点健康' },
  { key: 'checkWorkloads', label: '工作负载' },
  { key: 'checkNetwork', label: '网络' },
  { key: 'checkStorage', label: '存储' },
  { key: 'checkSecurity', label: '安全' },
  { key: 'checkConfig', label: '配置' },
  { key: 'checkCapacity', label: '容量' },
  { key: 'checkEvents', label: '事件' },
  { key: 'checkCerts', label: '证书有效期（hc-baseCheck）' },
  { key: 'checkKeyNamespaces', label: '关键命名空间组件 + 控制面资源备份' },
  { key: 'checkMiddleware', label: '中间件（Operator CRD 状态与黄金指标）' },
  { key: 'checkHarmonyCloud', label: 'HarmonyCloud 管控平台' },
  { key: 'checkNodeOS', label: '节点 OS（需关联 Prometheus 数据源）' }
]

export function createDefaultInspectionOptions(value = true): InspectionOptions {
  return {
    checkCluster: value,
    checkNodes: value,
    checkWorkloads: value,
    checkNetwork: value,
    checkStorage: value,
    checkSecurity: value,
    checkConfig: value,
    checkCapacity: value,
    checkEvents: value,
    checkCerts: value,
    checkKeyNamespaces: value,
    checkMiddleware: value,
    checkHarmonyCloud: value,
    checkNodeOS: value
  }
}

export function normalizeInspectionOptions(options?: Partial<InspectionOptions> | null): InspectionOptions {
  if (!options) return createDefaultInspectionOptions()
  const normalized = createDefaultInspectionOptions(false)
  INSPECTION_OPTION_FIELDS.forEach(({ key }) => {
    normalized[key] = options[key] === true
  })
  return normalized
}

function getSectionRaw(result: InspectionResult | null, section: string): Record<string, any> | null | undefined {
  if (!result) return undefined
  return (result as unknown as Record<string, any>)[section]
}

function hasCollectionFailure(raw: Record<string, any>): boolean {
  const state = String(raw.connectionState || raw.status || '').toLowerCase()
  if (state === 'failed' || state === 'error' || state === 'collection_failed') return true
  if (raw.error || raw.collectionError) return true
  const note = String(raw.note || '')
  return /采集失败|查询失败|连接失败|未关联.*数据源|未配置.*数据源|数据源.*不可用/.test(note)
}

export function getInspectionSectionState(
  result: InspectionResult | null,
  definition: InspectionSectionDefinition,
  options?: Partial<InspectionOptions>
): InspectionSectionState {
  if (definition.optionKey && options?.[definition.optionKey] === false) return 'disabled'
  const raw = getSectionRaw(result, definition.key)
  if (!raw) return 'not_executed'
  if (hasCollectionFailure(raw) && (!Array.isArray(raw.items) || raw.items.length === 0)) {
    return 'collection_failed'
  }
  if (Array.isArray(raw.items)) {
    return raw.items.length > 0 ? 'ready' : 'no_resources'
  }
  return 'not_executed'
}

export function collectInspectionSectionStates(
  result: InspectionResult | null,
  options?: Partial<InspectionOptions>
): InspectionSectionStateItem[] {
  return INSPECTION_SECTIONS.map(definition => ({
    section: definition.key,
    sectionLabel: definition.label,
    state: getInspectionSectionState(result, definition, options)
  }))
}

export function getInspectionSectionStateText(state: InspectionSectionState): string {
  switch (state) {
    case 'disabled': return '未启用'
    case 'not_executed': return '未执行'
    case 'collection_failed': return '采集失败'
    case 'no_resources': return '无资源'
    default: return '已加载'
  }
}

export function collectInspectionItems(
  result: InspectionResult | null,
  options?: Partial<InspectionOptions>
): AggregatedCheckItem[] {
  if (!result) return []
  const items: AggregatedCheckItem[] = []
  INSPECTION_SECTIONS.forEach(definition => {
    if (getInspectionSectionState(result, definition, options) === 'disabled') return
    const raw = getSectionRaw(result, definition.key)
    const sectionItems: CheckItem[] = Array.isArray(raw?.items) ? raw.items : []
    const keyCounts = new Map<string, number>()
    sectionItems.forEach(item => {
      const identity = `${item.category || '未分类'}:${item.name || '未命名检查项'}`
      const occurrence = (keyCounts.get(identity) || 0) + 1
      keyCounts.set(identity, occurrence)
      items.push({
        ...item,
        section: definition.key,
        sectionLabel: definition.label,
        key: `${definition.key}:${identity}${occurrence > 1 ? `#${occurrence}` : ''}`,
        originalIndex: items.length
      })
    })
  })
  return items
}

export function getStatusTagType(status?: string): 'success' | 'warning' | 'danger' | 'info' {
  switch (status) {
    case 'success': return 'success'
    case 'warning': return 'warning'
    case 'error':
    case 'failed': return 'danger'
    default: return 'info'
  }
}

export function getStatusText(status?: string): string {
  switch (status) {
    case 'success': return '正常'
    case 'warning': return '警告'
    case 'error':
    case 'failed': return '异常'
    case 'disabled': return '未启用'
    case 'skipped': return '已跳过'
    case 'pending': return '未执行'
    default: return '未知'
  }
}

export function getSeverityTagType(severity?: string): 'success' | 'warning' | 'danger' | 'info' {
  switch (severity) {
    case 'critical': return 'danger'
    case 'major': return 'warning'
    default: return 'info'
  }
}

export function getSeverityText(severity?: string): string {
  switch (severity) {
    case 'critical': return '严重'
    case 'major': return '重要'
    case 'minor': return '一般'
    default: return '未分级'
  }
}

export function formatCheckTarget(target: CheckTarget): string {
  const resourceName = [target.namespace?.trim(), target.name?.trim()].filter(Boolean).join('/')
  const resource = [target.kind?.trim(), resourceName].filter(Boolean).join(' ')
  const parts = [
    resource,
    target.node?.trim() && !(target.kind?.trim().toLowerCase() === 'node' && target.name?.trim() === target.node.trim())
      ? `Node ${target.node.trim()}` : '',
    target.container?.trim() ? `Container ${target.container.trim()}` : '',
    target.path?.trim() ? `Path ${target.path.trim()}` : ''
  ].filter(Boolean)
  return parts.join(' · ') || '-'
}

export function getCheckTargetTotal(item: Pick<CheckItem, 'targets' | 'targetTotal'>): number {
  return Math.max(item.targetTotal || 0, item.targets?.length || 0)
}

export function hasTruncatedTargets(item: Pick<CheckItem, 'targets' | 'targetTotal'>): boolean {
  return getCheckTargetTotal(item) > (item.targets?.length || 0)
}

export function formatCheckTargets(item: Pick<CheckItem, 'targets' | 'targetTotal'>): string {
  const loaded = (item.targets || []).map(formatCheckTarget)
  if (hasTruncatedTargets(item)) {
    loaded.push(`其余 ${getCheckTargetTotal(item) - loaded.length} 个目标未加载`)
  }
  return loaded.join('\n') || '-'
}

function getItemSearchText(item: AggregatedCheckItem): string {
  return [
    item.section,
    item.sectionLabel,
    item.category,
    item.name,
    item.status,
    getStatusText(item.status),
    item.severity,
    getSeverityText(item.severity),
    item.value,
    item.expected,
    item.detail,
    item.suggestion,
    ...(item.targets || []).map(formatCheckTarget)
  ].filter(value => value !== undefined && value !== null).join(' ').toLowerCase()
}

export function filterAndSortInspectionItems(
  items: AggregatedCheckItem[],
  filters: InspectionItemFilters
): AggregatedCheckItem[] {
  const keyword = filters.keyword.trim().toLowerCase()
  const severityRank: Record<string, number> = { critical: 0, major: 1, minor: 2 }
  const statusRank: Record<string, number> = { error: 0, warning: 1, success: 2 }
  return items
    .filter(item => !keyword || getItemSearchText(item).includes(keyword))
    .filter(item => !filters.section || item.section === filters.section)
    .filter(item => !filters.status || item.status === filters.status)
    .filter(item => {
      if (!filters.severity) return true
      return filters.severity === 'none' ? !item.severity : item.severity === filters.severity
    })
    .filter(item => !filters.onlyIssues || item.status === 'warning' || item.status === 'error')
    .sort((left, right) => {
      if (filters.sortMode === 'original') return left.originalIndex - right.originalIndex
      const severityDiff = (severityRank[left.severity || ''] ?? 3) - (severityRank[right.severity || ''] ?? 3)
      if (severityDiff !== 0) return severityDiff
      const statusDiff = (statusRank[left.status] ?? 3) - (statusRank[right.status] ?? 3)
      return statusDiff !== 0 ? statusDiff : left.originalIndex - right.originalIndex
    })
}

export function getInspectionItemsEmptyText(
  sourceItems: AggregatedCheckItem[],
  filteredItems: AggregatedCheckItem[],
  sectionStates: InspectionSectionStateItem[],
  filtersActive: boolean
): string {
  if (sourceItems.length > 0 && filteredItems.length === 0 && filtersActive) {
    return '筛选无结果，请调整关键词、筛选条件或关闭“仅看问题”'
  }
  if (sourceItems.length > 0) return '暂无检查项'
  const states = sectionStates.map(item => item.state)
  if (states.length > 0 && states.every(state => state === 'disabled')) return '所有检查分区均未启用'
  if (states.some(state => state === 'collection_failed')) return '采集失败，未获取检查项'
  if (states.some(state => state === 'no_resources' || state === 'ready')) return '已执行，但无资源或检查项'
  if (states.some(state => state === 'disabled')) return '已启用分区未执行，其余分区未启用'
  return '分区未执行'
}

export function formatCheckItemFullText(item: AggregatedCheckItem): string {
  return [
    `分区：${item.sectionLabel} (${item.section})`,
    `键：${item.key}`,
    `类别：${item.category || '-'}`,
    `检查项：${item.name || '-'}`,
    `当前值：${item.value || '-'}`,
    `期望值：${item.expected || '-'}`,
    `状态：${getStatusText(item.status)}`,
    `级别：${getSeverityText(item.severity)}`,
    `目标（已加载 ${item.targets?.length || 0} / 共 ${getCheckTargetTotal(item)}）：\n${formatCheckTargets(item)}`,
    `详情：${item.detail || '-'}`,
    `建议：${item.suggestion || '-'}`
  ].join('\n\n')
}

export function getInspectionSourceText(source?: InspectionSource | string | null): string {
  switch (source) {
    case 'schedule_auto': return '计划自动'
    case 'schedule_manual': return '计划立即'
    default: return '手动'
  }
}

export function getInspectionSourceTagType(source?: InspectionSource | string | null): 'success' | 'warning' | 'info' {
  switch (source) {
    case 'schedule_auto': return 'success'
    case 'schedule_manual': return 'warning'
    default: return 'info'
  }
}
