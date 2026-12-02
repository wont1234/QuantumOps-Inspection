<template>
  <div ref="dashboardRoot" class="space-y-5 text-slate-900">
    <!-- Top Hero Bar -->
    <section class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between rounded-2xl border border-slate-200/90 bg-white px-6 py-5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
      <div class="min-w-0">
        <div class="flex items-center gap-2.5 flex-wrap">
          <span class="text-xs font-semibold uppercase tracking-wider text-blue-600 bg-blue-50 border border-blue-100 px-2 py-0.5 rounded-md">
            {{ systemStore.displayName }} Overview
          </span>
          <UiBadge
            :variant="activeAlertCount > 0 ? 'danger' : 'success'"
            dot
            pulse
          >
            {{ activeAlertCount > 0 ? `${activeAlertCount} 条待处理告警` : '平台运行健康' }}
          </UiBadge>
        </div>

        <h1 class="mt-2.5 mb-0 text-xl sm:text-2xl font-bold tracking-tight text-slate-900">
          {{ greetingText }}，{{ userDisplayName }}
        </h1>
        <p class="mt-1 mb-0 text-[13.5px] text-slate-500">
          聚合主机资产、Kubernetes 多集群规模、审计趋势与实时告警，直观掌握全局运行态势。
        </p>
      </div>

      <div class="flex items-center gap-2.5 flex-wrap shrink-0">
        <span class="text-xs text-slate-400 font-mono mr-1">
          更新于 {{ lastUpdated }}
        </span>
        <UiButton variant="outline" size="md" :disabled="refreshing" @click="refreshDashboard">
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': refreshing }" />
          <span>刷新数据</span>
        </UiButton>
        <UiButton
          variant="primary"
          size="md"
          @click="router.push(activeAlertCount > 0 ? '/monitor/fault-centers' : '/asset/hosts')"
        >
          <span>{{ activeAlertCount > 0 ? '处理活跃告警' : '进入主机管理' }}</span>
          <ArrowRight class="w-3.5 h-3.5" />
        </UiButton>
      </div>
    </section>

    <!-- 4-Column KPI Bento Grid -->
    <section class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
      <!-- KPI 1: Hosts -->
      <UiCard
        hoverable
        padding="md"
        class="cursor-pointer group"
        @click="router.push('/asset/hosts')"
      >
        <div class="flex items-start justify-between gap-3">
          <div>
            <span class="text-xs font-medium text-slate-500">纳管主机</span>
            <div class="mt-2 text-3xl font-bold tracking-tight text-slate-900 tabular-nums">
              {{ hostTotalCount }}
            </div>
          </div>
          <div class="w-10 h-10 rounded-xl bg-blue-50 border border-blue-100 text-blue-600 flex items-center justify-center shrink-0 group-hover:scale-105 transition-transform">
            <Server class="w-5 h-5" />
          </div>
        </div>
        <div class="mt-4">
          <div class="flex items-center justify-between text-xs mb-1.5">
            <span class="text-slate-500">
              在线 <strong class="text-slate-700 font-semibold tabular-nums">{{ hostOnlineCount }}</strong> ·
              离线 <strong class="text-slate-700 font-semibold tabular-nums">{{ hostOfflineCount }}</strong>
            </span>
            <span class="font-semibold text-blue-600 tabular-nums">{{ hostOnlineRate }}%</span>
          </div>
          <div class="h-1.5 w-full rounded-full bg-slate-100 overflow-hidden">
            <div
              class="h-full rounded-full bg-blue-600 transition-all duration-500"
              :style="{ width: `${hostOnlineRate}%` }"
            />
          </div>
        </div>
      </UiCard>

      <!-- KPI 2: K8s Clusters -->
      <UiCard
        hoverable
        padding="md"
        class="cursor-pointer group"
        @click="router.push('/kubernetes/clusters')"
      >
        <div class="flex items-start justify-between gap-3">
          <div>
            <span class="text-xs font-medium text-slate-500">K8s 集群</span>
            <div class="mt-2 text-3xl font-bold tracking-tight text-slate-900 tabular-nums">
              {{ clusters.length }}
            </div>
          </div>
          <div class="w-10 h-10 rounded-xl bg-indigo-50 border border-indigo-100 text-indigo-600 flex items-center justify-center shrink-0 group-hover:scale-105 transition-transform">
            <Boxes class="w-5 h-5" />
          </div>
        </div>
        <div class="mt-4 flex items-center gap-2 flex-wrap">
          <span class="inline-flex items-center gap-1 text-xs font-medium text-slate-600 bg-slate-100 px-2 py-0.5 rounded-md tabular-nums">
            节点 {{ totalNodeCount }}
          </span>
          <span class="inline-flex items-center gap-1 text-xs font-medium text-indigo-700 bg-indigo-50 px-2 py-0.5 rounded-md tabular-nums">
            Pod {{ totalPodCount }}
          </span>
        </div>
      </UiCard>

      <!-- KPI 3: Operation Audit -->
      <UiCard
        hoverable
        padding="md"
        class="cursor-pointer group"
        @click="router.push('/audit/operation-logs')"
      >
        <div class="flex items-start justify-between gap-3">
          <div>
            <span class="text-xs font-medium text-slate-500">今日操作审计</span>
            <div class="mt-2 text-3xl font-bold tracking-tight text-slate-900 tabular-nums">
              {{ todayOperationCount }}
            </div>
          </div>
          <div class="w-10 h-10 rounded-xl bg-emerald-50 border border-emerald-100 text-emerald-600 flex items-center justify-center shrink-0 group-hover:scale-105 transition-transform">
            <FileClock class="w-5 h-5" />
          </div>
        </div>
        <div class="mt-4 flex items-center justify-between text-xs">
          <span class="text-slate-500">近 7 日累计操作</span>
          <span class="font-semibold text-emerald-700 bg-emerald-50 px-2 py-0.5 rounded-md tabular-nums">
            {{ sevenDayOperationSum }} 次
          </span>
        </div>
      </UiCard>

      <!-- KPI 4: Active Alerts -->
      <UiCard
        hoverable
        padding="md"
        class="cursor-pointer group"
        @click="router.push('/monitor/fault-centers')"
      >
        <div class="flex items-start justify-between gap-3">
          <div>
            <span class="text-xs font-medium text-slate-500">活跃告警事件</span>
            <div
              class="mt-2 text-3xl font-bold tracking-tight tabular-nums"
              :class="activeAlertCount > 0 ? 'text-rose-600' : 'text-slate-900'"
            >
              {{ activeAlertCount }}
            </div>
          </div>
          <div
            class="w-10 h-10 rounded-xl border flex items-center justify-center shrink-0 group-hover:scale-105 transition-transform"
            :class="
              activeAlertCount > 0
                ? 'bg-rose-50 border-rose-100 text-rose-600'
                : 'bg-slate-50 border-slate-200 text-slate-600'
            "
          >
            <BellRing class="w-5 h-5" />
          </div>
        </div>
        <div class="mt-4 flex items-center justify-between text-xs">
          <span class="text-slate-500 tabular-nums">今日触发 {{ alertTodayCount }}</span>
          <span class="font-medium text-slate-600 bg-slate-100 px-2 py-0.5 rounded-md tabular-nums">
            启用规则 {{ alertEventStats.enabledRules }}/{{ alertEventStats.totalRules }}
          </span>
        </div>
      </UiCard>
    </section>

    <!-- Analytics Row 1: K8s Scale & Host Health -->
    <section class="grid grid-cols-1 xl:grid-cols-12 gap-4">
      <!-- K8s Resource Overview -->
      <UiCard padding="none" class="xl:col-span-7 overflow-hidden">
        <div class="flex items-center justify-between gap-3 px-5 py-4 border-b border-slate-100">
          <div>
            <h2 class="text-[15px] font-semibold text-slate-900 m-0">K8s 集群资源分布</h2>
            <p class="text-xs text-slate-500 mt-0.5 mb-0">各集群节点与 Pod 实例规模对比</p>
          </div>
          <UiButton variant="ghost" size="sm" @click="router.push('/kubernetes/clusters')">
            <span>查看集群</span>
            <ArrowRight class="w-3.5 h-3.5" />
          </UiButton>
        </div>

        <div class="p-5">
          <div class="grid grid-cols-3 gap-3 mb-4">
            <div class="rounded-lg border border-slate-200/80 bg-slate-50/70 px-3.5 py-2.5">
              <span class="text-[11.5px] text-slate-500 block">集群数量</span>
              <strong class="text-lg font-bold text-slate-900 tabular-nums mt-0.5 block">{{ clusters.length }}</strong>
            </div>
            <div class="rounded-lg border border-slate-200/80 bg-slate-50/70 px-3.5 py-2.5">
              <span class="text-[11.5px] text-slate-500 block">节点总数</span>
              <strong class="text-lg font-bold text-slate-900 tabular-nums mt-0.5 block">{{ totalNodeCount }}</strong>
            </div>
            <div class="rounded-lg border border-slate-200/80 bg-slate-50/70 px-3.5 py-2.5">
              <span class="text-[11.5px] text-slate-500 block">Pod 总数</span>
              <strong class="text-lg font-bold text-slate-900 tabular-nums mt-0.5 block">{{ totalPodCount }}</strong>
            </div>
          </div>

          <div ref="k8sResourceChart" class="w-full h-[260px]" />
        </div>
      </UiCard>

      <!-- Host Status Distribution -->
      <UiCard padding="none" class="xl:col-span-5 overflow-hidden">
        <div class="flex items-center justify-between gap-3 px-5 py-4 border-b border-slate-100">
          <div>
            <h2 class="text-[15px] font-semibold text-slate-900 m-0">主机资产健康度</h2>
            <p class="text-xs text-slate-500 mt-0.5 mb-0">Agent 实时连通性与在线率</p>
          </div>
          <UiButton variant="ghost" size="sm" @click="router.push('/asset/hosts')">
            <span>主机列表</span>
            <ArrowRight class="w-3.5 h-3.5" />
          </UiButton>
        </div>

        <div class="p-5 grid grid-cols-1 sm:grid-cols-12 items-center gap-4">
          <div class="sm:col-span-7">
            <div ref="hostStatusChart" class="w-full h-[250px]" />
          </div>
          <div class="sm:col-span-5 space-y-2.5">
            <div class="rounded-xl border border-slate-200/80 bg-slate-50/80 p-3.5">
              <span class="text-xs text-slate-500 block">整体在线率</span>
              <strong class="text-2xl font-bold text-slate-900 tabular-nums mt-1 block">
                {{ hostOnlineRate }}%
              </strong>
            </div>
            <div class="flex items-center justify-between rounded-lg border border-slate-100 px-3 py-2 text-xs">
              <span class="inline-flex items-center gap-1.5 text-slate-600">
                <span class="w-2 h-2 rounded-full bg-emerald-500" />
                在线主机
              </span>
              <strong class="text-sm font-semibold text-slate-900 tabular-nums">{{ hostOnlineCount }}</strong>
            </div>
            <div class="flex items-center justify-between rounded-lg border border-slate-100 px-3 py-2 text-xs">
              <span class="inline-flex items-center gap-1.5 text-slate-600">
                <span class="w-2 h-2 rounded-full bg-slate-300" />
                离线主机
              </span>
              <strong class="text-sm font-semibold text-slate-900 tabular-nums">{{ hostOfflineCount }}</strong>
            </div>
            <div class="flex items-center justify-between rounded-lg bg-slate-50 px-3 py-2 text-xs">
              <span class="text-slate-500">资产总量</span>
              <strong class="text-sm font-semibold text-slate-700 tabular-nums">{{ hostTotalCount }}</strong>
            </div>
          </div>
        </div>
      </UiCard>
    </section>

    <!-- Analytics Row 2: Operation Trend & Alerts -->
    <section class="grid grid-cols-1 xl:grid-cols-12 gap-4">
      <!-- Operation Audit Trend -->
      <UiCard padding="none" class="xl:col-span-7 overflow-hidden">
        <div class="flex items-center justify-between gap-3 px-5 py-4 border-b border-slate-100">
          <div>
            <h2 class="text-[15px] font-semibold text-slate-900 m-0">操作审计趋势</h2>
            <p class="text-xs text-slate-500 mt-0.5 mb-0">最近 7 天平台操作行为频次变化</p>
          </div>
          <div class="flex items-center gap-2">
            <UiBadge variant="neutral">峰值 {{ sevenDayPeakCount }} 次/日</UiBadge>
            <UiButton variant="ghost" size="sm" @click="router.push('/audit/operation-logs')">
              <span>操作日志</span>
              <ArrowRight class="w-3.5 h-3.5" />
            </UiButton>
          </div>
        </div>
        <div class="p-5">
          <div ref="operationTrendChart" class="w-full h-[260px]" />
        </div>
      </UiCard>

      <!-- Alert Distribution & Recent Events -->
      <UiCard padding="none" class="xl:col-span-5 overflow-hidden">
        <div class="flex items-center justify-between gap-3 px-5 py-4 border-b border-slate-100">
          <div>
            <h2 class="text-[15px] font-semibold text-slate-900 m-0">告警状态与分布</h2>
            <p class="text-xs text-slate-500 mt-0.5 mb-0">按数据源与严重等级实时聚合</p>
          </div>
          <UiButton variant="ghost" size="sm" @click="router.push('/monitor/fault-centers')">
            <span>故障中心</span>
            <ArrowRight class="w-3.5 h-3.5" />
          </UiButton>
        </div>

        <div class="p-5">
          <div class="grid grid-cols-3 gap-2.5 mb-4">
            <div class="rounded-lg border border-slate-200/80 bg-slate-50/70 px-3 py-2">
              <span class="text-[11px] text-slate-500 block">今日事件</span>
              <strong class="text-base font-bold text-slate-900 tabular-nums">{{ alertTodayCount }}</strong>
            </div>
            <div class="rounded-lg border border-slate-200/80 bg-slate-50/70 px-3 py-2">
              <span class="text-[11px] text-slate-500 block">预告警规则</span>
              <strong class="text-base font-bold text-amber-600 tabular-nums">{{ alertPendingCount }}</strong>
            </div>
            <div class="rounded-lg border border-slate-200/80 bg-slate-50/70 px-3 py-2">
              <span class="text-[11px] text-slate-500 block">触发中规则</span>
              <strong class="text-base font-bold text-rose-600 tabular-nums">{{ alertEventStats.firingRules }}</strong>
            </div>
          </div>

          <template v-if="alertEvents.length > 0">
            <div ref="alertStatsChart" class="w-full h-[180px]" />
            <div class="mt-3 space-y-2 border-t border-slate-100 pt-3">
              <div
                v-for="evt in recentActiveAlerts"
                :key="evt.id"
                class="flex items-center justify-between gap-2 text-xs rounded-lg bg-slate-50 px-3 py-2"
              >
                <span class="font-medium text-slate-700 truncate">
                  {{ evt.ruleName || evt.alertTitle || '未命名告警' }}
                </span>
                <UiBadge :variant="severityBadgeVariant(evt.severity)">
                  {{ evt.severity || '告警' }}
                </UiBadge>
              </div>
            </div>
          </template>

          <div
            v-else
            class="h-[210px] rounded-xl border border-dashed border-emerald-200 bg-emerald-50/40 flex flex-col items-center justify-center text-center px-4"
          >
            <div class="w-10 h-10 rounded-full bg-emerald-100 text-emerald-600 flex items-center justify-center mb-2.5">
              <CheckCircle2 class="w-5 h-5" />
            </div>
            <p class="text-sm font-semibold text-slate-800 m-0">当前无活跃告警事件</p>
            <p class="text-xs text-slate-500 mt-1 mb-0">所有监控数据源与规则运行平稳</p>
          </div>
        </div>
      </UiCard>
    </section>

    <!-- Quick Workspace Launchpad -->
    <section class="rounded-2xl border border-slate-200/90 bg-white shadow-[0_1px_2px_rgba(15,23,42,0.04)] overflow-hidden">
      <div class="px-5 py-4 border-b border-slate-100 flex items-center justify-between">
        <div>
          <h2 class="text-[15px] font-semibold text-slate-900 m-0">高频工作台入口</h2>
          <p class="text-xs text-slate-500 mt-0.5 mb-0">常用运维与管理模块一键直达</p>
        </div>
      </div>

      <div class="p-4 sm:p-5 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6 gap-3">
        <button
          v-for="item in quickAccess"
          :key="item.path"
          type="button"
          class="group flex items-center gap-3 rounded-xl border border-slate-200/90 bg-white p-3.5 text-left transition-all duration-150 hover:border-blue-200 hover:bg-blue-50/30 hover:shadow-xs cursor-pointer"
          @click="router.push(item.path)"
        >
          <span
            class="w-9 h-9 rounded-lg flex items-center justify-center shrink-0 border"
            :class="item.iconBoxClass"
          >
            <component :is="item.icon" class="w-4.5 h-4.5" />
          </span>
          <span class="min-w-0 flex-1">
            <strong class="block text-[13.5px] font-semibold text-slate-800 group-hover:text-blue-700 truncate">
              {{ item.label }}
            </strong>
            <em class="block text-[11.5px] text-slate-400 not-italic truncate mt-0.5">
              {{ item.desc }}
            </em>
          </span>
          <ArrowRight class="w-3.5 h-3.5 text-slate-300 group-hover:text-blue-500 group-hover:translate-x-0.5 transition-all shrink-0" />
        </button>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount, nextTick, markRaw, computed } from 'vue'
import { useRouter } from 'vue-router'
import * as echarts from 'echarts'
import {
  ArrowRight,
  BellRing,
  Boxes,
  CheckCircle2,
  Cloud,
  FileClock,
  FileText,
  KeyRound,
  RefreshCw,
  Server
} from 'lucide-vue-next'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCard from '@/components/ui/UiCard.vue'
import { useSystemStore } from '@/stores/system'
import { useUserStore } from '@/stores/user'
import { getHostList } from '@/api/host'
import { getClusterList } from '@/api/kubernetes'
import { getOperationLogList } from '@/api/audit'
import {
  getMonitorAlertEvents,
  getMonitorAlertEventStats,
  type MonitorAlertEvent,
  type MonitorAlertEventStats
} from '@/api/monitor-datasource'
import {
  SAAS_AXIS_LABEL,
  SAAS_AXIS_LINE,
  SAAS_CHART_COLORS,
  SAAS_SPLIT_LINE,
  SAAS_TOOLTIP
} from '@/utils/echarts-theme'

const router = useRouter()
const systemStore = useSystemStore()
const userStore = useUserStore()

const dashboardRoot = ref<HTMLElement>()
const hostStatusChart = ref<HTMLElement>()
const k8sResourceChart = ref<HTMLElement>()
const operationTrendChart = ref<HTMLElement>()
const alertStatsChart = ref<HTMLElement>()

const refreshing = ref(false)
const lastUpdated = ref('--:--:--')

const hosts = ref<any[]>([])
const clusters = ref<any[]>([])
const operationTrend = ref<{ date: string; label: string; count: number }[]>([])
const alertEvents = ref<MonitorAlertEvent[]>([])
const alertEventStats = ref<MonitorAlertEventStats>({
  totalRules: 0,
  enabledRules: 0,
  firingRules: 0,
  pendingRules: 0,
  todayEvents: 0,
  unresolvedEvents: 0
})

const quickAccess = [
  {
    label: '主机管理',
    desc: '资产连接与分组',
    path: '/asset/hosts',
    icon: markRaw(Server),
    iconBoxClass: 'bg-blue-50 border-blue-100 text-blue-600'
  },
  {
    label: 'K8s 集群',
    desc: '节点与工作负载',
    path: '/kubernetes/clusters',
    icon: markRaw(Boxes),
    iconBoxClass: 'bg-indigo-50 border-indigo-100 text-indigo-600'
  },
  {
    label: '操作审计',
    desc: '全链路行为留痕',
    path: '/audit/operation-logs',
    icon: markRaw(FileText),
    iconBoxClass: 'bg-emerald-50 border-emerald-100 text-emerald-600'
  },
  {
    label: '故障中心',
    desc: '告警聚合与处置',
    path: '/monitor/fault-centers',
    icon: markRaw(BellRing),
    iconBoxClass: 'bg-rose-50 border-rose-100 text-rose-600'
  },
  {
    label: '凭据管理',
    desc: '账号与 SSH 密钥',
    path: '/asset/credentials',
    icon: markRaw(KeyRound),
    iconBoxClass: 'bg-amber-50 border-amber-100 text-amber-600'
  },
  {
    label: '云账号',
    desc: '多云基础设施接入',
    path: '/asset/cloud-accounts',
    icon: markRaw(Cloud),
    iconBoxClass: 'bg-sky-50 border-sky-100 text-sky-600'
  }
]

const greetingText = computed(() => {
  const hour = new Date().getHours()
  if (hour < 12) return '早上好'
  if (hour < 18) return '下午好'
  return '晚上好'
})

const userDisplayName = computed(() => {
  return userStore.userInfo?.realName || userStore.userInfo?.username || '运维工程师'
})

const isHostOnline = (host: any) => {
  const status = String(host?.status ?? '').toLowerCase()
  return host?.status === 1 || ['online', 'running', 'active', 'success'].includes(status)
}

const hostOnlineCount = computed(() => hosts.value.filter(isHostOnline).length)
const hostTotalCount = computed(() => hosts.value.length)
const hostOfflineCount = computed(() => Math.max(hostTotalCount.value - hostOnlineCount.value, 0))
const hostOnlineRate = computed(() => {
  if (!hostTotalCount.value) return 0
  return Math.round((hostOnlineCount.value / hostTotalCount.value) * 100)
})

const pickNumber = (source: Record<string, any>, keys: string[]) => {
  for (const key of keys) {
    const raw = source?.[key]
    if (Array.isArray(raw)) return raw.length
    if (raw === undefined || raw === null || raw === '') continue

    const value = Number(raw)
    if (Number.isFinite(value)) return value
  }
  return 0
}

const getNodeCount = (cluster: any) => pickNumber(cluster, ['nodeCount', 'node_count', 'totalNodes', 'nodes'])
const getPodCount = (cluster: any) => pickNumber(cluster, ['podCount', 'pod_count', 'totalPods', 'pods'])
const totalNodeCount = computed(() => clusters.value.reduce((sum, item: any) => sum + getNodeCount(item), 0))
const totalPodCount = computed(() => clusters.value.reduce((sum, item: any) => sum + getPodCount(item), 0))

const todayOperationCount = computed(() => operationTrend.value[operationTrend.value.length - 1]?.count || 0)
const sevenDayOperationSum = computed(() => operationTrend.value.reduce((sum, item) => sum + item.count, 0))
const sevenDayPeakCount = computed(() => Math.max(0, ...operationTrend.value.map(i => i.count)))

const activeAlertCount = computed(() => alertEventStats.value.unresolvedEvents || 0)
const alertTodayCount = computed(() => alertEventStats.value.todayEvents || 0)
const alertPendingCount = computed(() => alertEventStats.value.pendingRules || 0)
const recentActiveAlerts = computed(() => alertEvents.value.slice(0, 3))

const severityBadgeVariant = (severity?: string) => {
  const s = String(severity || '').toLowerCase()
  if (s.includes('critical') || s.includes('p0') || s.includes('high') || s.includes('严重')) return 'danger'
  if (s.includes('warn') || s.includes('p1') || s.includes('medium') || s.includes('警告')) return 'warning'
  return 'info'
}

const formatDate = (date: Date) => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

const updateTimestamp = () => {
  const now = new Date()
  const hh = String(now.getHours()).padStart(2, '0')
  const mm = String(now.getMinutes()).padStart(2, '0')
  const ss = String(now.getSeconds()).padStart(2, '0')
  lastUpdated.value = `${hh}:${mm}:${ss}`
}

const getChart = (target?: HTMLElement) => {
  if (!target) return null
  return echarts.getInstanceByDom(target) || echarts.init(target)
}

const resizeCharts = () => {
  ;[hostStatusChart.value, k8sResourceChart.value, operationTrendChart.value, alertStatsChart.value].forEach((target) => {
    if (!target) return
    echarts.getInstanceByDom(target)?.resize()
  })
}

const disposeCharts = () => {
  ;[hostStatusChart.value, k8sResourceChart.value, operationTrendChart.value, alertStatsChart.value].forEach((target) => {
    if (!target) return
    echarts.getInstanceByDom(target)?.dispose()
  })
}

const fetchHosts = async () => {
  try {
    const res: any = await getHostList({ page: 1, pageSize: 100 })
    if (res) {
      if (res.list && Array.isArray(res.list)) {
        hosts.value = res.list
      } else if (Array.isArray(res)) {
        hosts.value = res
      }
    }
    await nextTick()
    renderHostStatusChart()
  } catch {
    hosts.value = []
  }
}

const fetchClusters = async () => {
  try {
    const res: any = await getClusterList()
    if (res) {
      if (res.list && Array.isArray(res.list)) {
        clusters.value = res.list
      } else if (Array.isArray(res)) {
        clusters.value = res
      }
    }
    await nextTick()
    renderK8sResourceChart()
  } catch {
    clusters.value = []
  }
}

const fetchOperationLogs = async () => {
  try {
    const today = new Date()
    const days = Array.from({ length: 7 }, (_, index) => {
      const date = new Date(today)
      date.setDate(today.getDate() - (6 - index))
      return {
        date: formatDate(date),
        label: `${date.getMonth() + 1}/${date.getDate()}`
      }
    })

    const results = await Promise.all(
      days.map(day =>
        getOperationLogList({
          page: 1,
          pageSize: 1,
          startTime: day.date,
          endTime: day.date
        }).catch(() => ({ total: 0 }))
      )
    )

    operationTrend.value = days.map((day, index) => ({
      ...day,
      count: Number((results[index] as any)?.total || 0)
    }))
    await nextTick()
    renderOperationTrendChart()
  } catch {
    operationTrend.value = []
  }
}

const fetchAlertEvents = async () => {
  try {
    const [stats, eventsRes]: any[] = await Promise.all([
      getMonitorAlertEventStats(),
      getMonitorAlertEvents({ page: 1, pageSize: 100, scope: 'active' })
    ])
    if (stats) {
      alertEventStats.value = {
        totalRules: Number(stats.totalRules || 0),
        enabledRules: Number(stats.enabledRules || 0),
        firingRules: Number(stats.firingRules || 0),
        pendingRules: Number(stats.pendingRules || 0),
        todayEvents: Number(stats.todayEvents || 0),
        unresolvedEvents: Number(stats.unresolvedEvents || 0)
      }
    }
    if (eventsRes?.list && Array.isArray(eventsRes.list)) {
      alertEvents.value = eventsRes.list
    } else if (Array.isArray(eventsRes)) {
      alertEvents.value = eventsRes
    } else {
      alertEvents.value = []
    }
    await nextTick()
    renderAlertStatsChart()
  } catch {
    alertEvents.value = []
  }
}

const renderHostStatusChart = () => {
  const chart = getChart(hostStatusChart.value)
  if (!chart) return

  chart.setOption({
    color: ['#10B981', '#E2E8F0'],
    tooltip: {
      trigger: 'item',
      formatter: '{b}: {c} ({d}%)',
      ...SAAS_TOOLTIP
    },
    legend: {
      bottom: 0,
      left: 'center',
      itemWidth: 8,
      itemHeight: 8,
      icon: 'circle',
      itemGap: 18,
      textStyle: {
        color: '#64748B',
        fontSize: 12
      }
    },
    series: [
      {
        name: '主机状态',
        type: 'pie',
        radius: ['58%', '78%'],
        center: ['50%', '44%'],
        avoidLabelOverlap: false,
        itemStyle: {
          borderRadius: 8,
          borderColor: '#FFFFFF',
          borderWidth: 3
        },
        label: {
          show: true,
          position: 'center',
          formatter: `{val|${hostOnlineRate.value}%}\n{sub|在线率}`,
          rich: {
            val: {
              fontSize: 22,
              fontWeight: 700,
              color: '#0F172A',
              lineHeight: 28
            },
            sub: {
              fontSize: 12,
              color: '#64748B',
              lineHeight: 18
            }
          }
        },
        labelLine: { show: false },
        data: [
          { value: hostOnlineCount.value, name: '在线', itemStyle: { color: '#10B981' } },
          { value: hostOfflineCount.value, name: '离线', itemStyle: { color: '#E2E8F0' } }
        ]
      }
    ]
  })
}

const renderK8sResourceChart = () => {
  const chart = getChart(k8sResourceChart.value)
  if (!chart) return

  const clusterNames = clusters.value.map(c => c.name || '未命名')
  const nodeCounts = clusters.value.map(getNodeCount)
  const podCounts = clusters.value.map(getPodCount)

  chart.setOption({
    color: ['#2563EB', '#38BDF8'],
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      ...SAAS_TOOLTIP
    },
    legend: {
      data: ['节点数', 'Pod数'],
      top: 0,
      right: 4,
      icon: 'roundRect',
      itemWidth: 10,
      itemHeight: 10,
      textStyle: {
        color: '#64748B',
        fontSize: 12
      }
    },
    grid: {
      left: 6,
      right: 8,
      bottom: 4,
      top: 38,
      containLabel: true
    },
    xAxis: {
      type: 'category',
      data: clusterNames.length > 0 ? clusterNames : ['暂无集群'],
      axisLabel: {
        ...SAAS_AXIS_LABEL,
        interval: 0,
        rotate: clusterNames.length > 4 ? 25 : 0,
        hideOverlap: true
      },
      axisLine: SAAS_AXIS_LINE,
      axisTick: { show: false }
    },
    yAxis: {
      type: 'value',
      axisLabel: SAAS_AXIS_LABEL,
      splitLine: SAAS_SPLIT_LINE
    },
    series: [
      {
        name: '节点数',
        type: 'bar',
        data: nodeCounts.length > 0 ? nodeCounts : [0],
        itemStyle: {
          color: '#2563EB',
          borderRadius: [5, 5, 0, 0]
        },
        barMaxWidth: 28,
        barGap: '24%'
      },
      {
        name: 'Pod数',
        type: 'bar',
        data: podCounts.length > 0 ? podCounts : [0],
        itemStyle: {
          color: '#38BDF8',
          borderRadius: [5, 5, 0, 0]
        },
        barMaxWidth: 28,
        barGap: '24%'
      }
    ]
  })
}

const renderOperationTrendChart = () => {
  const chart = getChart(operationTrendChart.value)
  if (!chart) return

  const dates = operationTrend.value.map(item => item.label)
  const counts = operationTrend.value.map(item => item.count)

  chart.setOption({
    tooltip: {
      trigger: 'axis',
      ...SAAS_TOOLTIP
    },
    grid: {
      left: 6,
      right: 12,
      bottom: 4,
      top: 16,
      containLabel: true
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: dates,
      axisLabel: SAAS_AXIS_LABEL,
      axisLine: SAAS_AXIS_LINE,
      axisTick: { show: false }
    },
    yAxis: {
      type: 'value',
      axisLabel: SAAS_AXIS_LABEL,
      splitLine: SAAS_SPLIT_LINE
    },
    series: [
      {
        name: '操作次数',
        type: 'line',
        smooth: 0.35,
        data: counts,
        symbol: 'circle',
        symbolSize: 6,
        itemStyle: { color: '#2563EB' },
        lineStyle: { width: 2.5, color: '#2563EB' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(37, 99, 235, 0.18)' },
            { offset: 1, color: 'rgba(37, 99, 235, 0.01)' }
          ])
        }
      }
    ]
  })
}

const renderAlertStatsChart = () => {
  if (alertEvents.value.length === 0) {
    if (alertStatsChart.value) {
      echarts.getInstanceByDom(alertStatsChart.value)?.dispose()
    }
    return
  }

  const chart = getChart(alertStatsChart.value)
  if (!chart) return

  const typeMap = new Map<string, number>()
  alertEvents.value.forEach((event: MonitorAlertEvent) => {
    const type = event.dataSourceType || event.severity || '未知'
    typeMap.set(type, (typeMap.get(type) || 0) + 1)
  })

  const typeData = Array.from(typeMap.entries())
    .map(([name, value]) => ({ name, value }))
    .sort((a, b) => b.value - a.value)
    .slice(0, 5)

  chart.setOption({
    color: SAAS_CHART_COLORS,
    tooltip: {
      trigger: 'item',
      formatter: '{b}: {c} ({d}%)',
      ...SAAS_TOOLTIP
    },
    legend: {
      orient: 'vertical',
      right: 4,
      top: 'middle',
      itemWidth: 8,
      itemHeight: 8,
      icon: 'circle',
      textStyle: {
        color: '#475569',
        fontSize: 12
      }
    },
    series: [
      {
        name: '告警类型',
        type: 'pie',
        radius: ['52%', '76%'],
        center: ['34%', '50%'],
        itemStyle: {
          borderRadius: 6,
          borderColor: '#FFFFFF',
          borderWidth: 2.5
        },
        label: { show: false },
        data: typeData
      }
    ]
  })
}

const refreshDashboard = async () => {
  refreshing.value = true
  try {
    await Promise.all([
      fetchHosts(),
      fetchClusters(),
      fetchOperationLogs(),
      fetchAlertEvents()
    ])
    updateTimestamp()
  } finally {
    refreshing.value = false
  }
}

let resizeObserver: ResizeObserver | null = null

onMounted(() => {
  refreshDashboard()
  window.addEventListener('resize', resizeCharts)
  if (dashboardRoot.value && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      resizeCharts()
    })
    resizeObserver.observe(dashboardRoot.value)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', resizeCharts)
  resizeObserver?.disconnect()
  disposeCharts()
})
</script>
