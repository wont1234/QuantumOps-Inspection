export type Change = { at: number; level: number; used: number; hours: number; inode: number }
export type Volume = {
  category: string
  severePct: number
  trigger?: string
  delay: number
  clusterId: number
  cluster: string
  namespace: string
  instance: string
  instanceSource: string
  engine: string
  claim: string
  pv: string
  pod: string
  resourceName: string
  workload: string
  node?: string
  class: string
  storageKind: string
  driver: string
  expand?: boolean
  requested: number
  createdAt: number
  state: string
  reason?: string
  missingReason?: string
  forecast?: string
  source: string
  idleSince: number
  lastActive: number
  usedPct: number
  inodePct: number
  level: number
  size: number
  free: number
  hours: number
  window: number
  events?: Change[]
}
export type Coverage = {
  id: number
  name: string
  alias: string
  disabled?: boolean
  issue: string
  local?: number
  warming?: number
  supplemented?: number
  origin: string
  at: number
  total: number
  active: number
  gaps: number
}
export type Snapshot = { clusters: Coverage[]; rows: Volume[] }
export const levels = ['正常', '预警', '严重', '紧急', '待核实']
export const colors = ['#059669', '#ca8a04', '#ea580c', '#dc2626', '#94a3b8']
export const states: Record<string, string> = {
  active: '活跃',
  unknown: '待核实',
  idle: '闲置候选',
  block: '原始块',
  waiting: '容器等待',
  terminating: '终止中',
  finished: '已结束',
  unscheduled: '未调度',
}
export const special = (v: Volume) => v.storageKind === '对象存储' || v.state === 'block'
export const abnormal = (v: Volume) => ['waiting', 'terminating', 'finished', 'unscheduled'].includes(v.state)
export const eligible = (v: Volume) => v.state === 'active' && !special(v)
export const gap = (v: Volume) => eligible(v) && v.usedPct < 0
export const risk = (v: Volume) => v.level || (eligible(v) && v.usedPct >= 0 ? 0 : 4)
export const percent = (v: number) => (v >= 0 ? v.toFixed(1) + '%' : '—')
export const bytes = (v: number) =>
  v < 0
    ? '—'
    : v >= 2 ** 40
      ? (v / 2 ** 40).toFixed(2) + ' TiB'
      : v >= 2 ** 30
        ? (v / 2 ** 30).toFixed(2) + ' GiB'
        : Math.ceil(v / 2 ** 20) + ' MiB'
export const stamp = (v: number) => (v ? new Date(v * 1000).toLocaleString('zh-CN', { hour12: false }) : '—')
export const eta = (v: number) =>
  v < 0
    ? '—'
    : v === 0
      ? '已耗尽'
      : v < 1
        ? '不足 1 小时'
        : v <= 72
          ? v.toFixed(1) + ' 小时'
          : Math.round(v / 24) + ' 天'
export const keyOf = (v: Volume) => [v.clusterId, v.namespace, v.claim].join('/')
export const groupKey = (v: Volume) =>
  v.instance ? [v.clusterId, v.namespace, v.engine, 'instance', v.instance].join('/') : 'volume/' + keyOf(v)
export const title = (v: Volume) => v.instance || v.claim
export const includes = (q: string, ...values: (string | undefined)[]) =>
  !q || values.join(' ').toLowerCase().includes(q)
export function aggregate(rows: Volume[]) {
  const map = new Map<string, Volume[]>()
  for (const v of rows) {
    const key = groupKey(v)
    if (!map.has(key)) map.set(key, [])
    map.get(key)!.push(v)
  }
  return Array.from(map, ([id, volumes]) => {
    volumes.sort((a, b) => b.level - a.level || b.usedPct - a.usedPct || a.claim.localeCompare(b.claim))
    const first = volumes[0]!
    const used = Math.max(...volumes.map((v) => v.usedPct))
    const level = first.level || (volumes.some((v) => risk(v) === 4) ? 4 : 0)
    const times = volumes.filter((v) => v.hours >= 0).map((v) => v.hours)
    const hours = times.length ? Math.min(...times) : -1
    return {
      id,
      volumes,
      first,
      level,
      used,
      hours,
      bad: volumes.filter(abnormal).length,
      gaps: volumes.filter(gap).length,
    }
  }).sort(
    (a, b) =>
      b.first.level - a.first.level ||
      b.bad - a.bad ||
      b.gaps - a.gaps ||
      b.used - a.used ||
      a.id.localeCompare(b.id),
  )
}

export type ResourceCoverage = { covered: number; prom: number; metrics: number; kubelet: number; disk: number }
export const supplemented = (c?: ResourceCoverage) => (c?.metrics || 0) + (c?.kubelet || 0)
