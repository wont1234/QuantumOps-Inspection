<template>
  <div class="space-y-4 text-slate-900">
    <UiPageHeader
      title="Kubernetes 事件中心"
      subtitle="按集群、命名空间与事件等级聚合追踪调度异常、镜像拉取与健康探针告警。"
    >
      <template #icon>
        <Radar class="w-5 h-5" />
      </template>
      <template #meta>
        <UiBadge variant="warning" dot>Warning {{ warningCount }}</UiBadge>
        <UiBadge variant="info" dot>Normal {{ normalCount }}</UiBadge>
      </template>
      <template #actions>
        <ClusterSwitcher v-model="selectedClusterId" :clusters="clusters" />
        <NamespaceSelector
          v-model="selectedNamespaces"
          :namespaces="namespaces"
          :cluster-id="selectedClusterId"
        />
        <UiButton variant="outline" size="md" :disabled="loading" @click="loadEvents">
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新</span>
        </UiButton>
      </template>
    </UiPageHeader>

    <!-- Filter Controls -->
    <div class="mat-surface-card p-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-3 flex-wrap">
        <UiSegmented v-model="levelFilter" :options="levelOptions" />
        <div class="w-64">
          <UiInput v-model="keyword" placeholder="搜索 Reason、对象名或事件描述..." clearable>
            <template #prefix>
              <Search class="w-3.5 h-3.5" />
            </template>
          </UiInput>
        </div>
      </div>

      <UiSegmented v-model="viewMode" :options="viewOptions" />
    </div>

    <!-- Timeline or Table -->
    <EventTimeline
      v-if="viewMode === 'timeline'"
      :events="filteredEvents"
      :loading="loading"
      :error="errorState"
      :has-active-filters="hasFilters"
      @retry="loadEvents"
      @clear-filters="clearFilters"
    />

    <ResourceTable
      v-else
      :rows="tableRows"
      :columns="eventColumns"
      :loading="loading"
      :error="errorState"
      :has-active-filters="hasFilters"
      :last-updated-at="lastUpdatedAt"
      @refresh="loadEvents"
      @clear-filters="clearFilters"
    >
      <template #cell-type="{ row }">
        <UiBadge :variant="String(row.type).toLowerCase() === 'warning' ? 'warning' : 'info'" dot>
          {{ row.type }}
        </UiBadge>
      </template>
      <template #cell-lastTimestamp="{ row }">
        <AgeText :timestamp="String(row.lastTimestamp || '')" />
      </template>
    </ResourceTable>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { Radar, RefreshCw, Search } from 'lucide-vue-next'
import {
  getClusterEvents,
  getClusterList,
  getNamespaces,
  type Cluster,
  type EventInfo,
  type NamespaceInfo
} from '@/api/kubernetes'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiInput from '@/components/ui/UiInput.vue'
import UiPageHeader from '@/components/ui/UiPageHeader.vue'
import UiSegmented, { type UiSegmentOption } from '@/components/ui/UiSegmented.vue'
import AgeText from '@/components/k8s/AgeText.vue'
import ClusterSwitcher from '@/components/k8s/ClusterSwitcher.vue'
import EventTimeline from '@/components/k8s/EventTimeline.vue'
import NamespaceSelector from '@/components/k8s/NamespaceSelector.vue'
import ResourceTable from '@/components/k8s/ResourceTable.vue'
import { classifyApiError, type DataStateError, type K8sColumn } from '@/components/k8s/types'

interface EventTableRow extends Record<string, unknown> {
  type: string
  reason: string
  objectText: string
  namespace: string
  message: string
  count: number
  source: string
  lastTimestamp: string
}

const clusters = shallowRef<Cluster[]>([])
const selectedClusterId = ref<number | null>(null)
const namespaces = shallowRef<NamespaceInfo[]>([])
const selectedNamespaces = ref<string[]>([])
const events = shallowRef<EventInfo[]>([])

let eventsReqSeq = 0

const loading = ref(false)
const errorState = ref<DataStateError | null>(null)
const lastUpdatedAt = ref<number | null>(null)

const levelFilter = ref<'all' | 'warning' | 'normal'>('all')
const viewMode = ref<'timeline' | 'table'>('timeline')
const keyword = ref('')

const warningCount = computed(() => events.value.filter((e) => e.type?.toLowerCase() === 'warning').length)
const normalCount = computed(() => events.value.filter((e) => e.type?.toLowerCase() !== 'warning').length)

const levelOptions = computed<UiSegmentOption<'all' | 'warning' | 'normal'>[]>(() => [
  { label: '全部事件', value: 'all', count: events.value.length },
  { label: 'Warning', value: 'warning', count: warningCount.value },
  { label: 'Normal', value: 'normal', count: normalCount.value }
])

const viewOptions: UiSegmentOption<'timeline' | 'table'>[] = [
  { label: '时间线', value: 'timeline' },
  { label: '表格视图', value: 'table' }
]

const eventColumns: K8sColumn<EventTableRow>[] = [
  { key: 'type', label: '级别', sortable: true },
  { key: 'reason', label: '原因', sortable: true },
  { key: 'objectText', label: '关联对象', sortable: true },
  { key: 'namespace', label: '命名空间', sortable: true },
  { key: 'count', label: '次数', sortable: true, numeric: true, align: 'right' },
  { key: 'message', label: '事件信息', minWidth: '280px' },
  { key: 'lastTimestamp', label: '最近发生', sortable: true, numeric: true }
]

const hasFilters = computed(() =>
  levelFilter.value !== 'all' || selectedNamespaces.value.length > 0 || keyword.value.trim().length > 0
)

const filteredEvents = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  const nsSet = new Set(selectedNamespaces.value)
  return events.value.filter((ev) => {
    const isWarn = String(ev.type || '').toLowerCase() === 'warning'
    if (levelFilter.value === 'warning' && !isWarn) return false
    if (levelFilter.value === 'normal' && isWarn) return false
    if (nsSet.size > 0 && ev.involvedObject?.namespace && !nsSet.has(ev.involvedObject.namespace)) {
      return false
    }
    if (kw) {
      const hay = `${ev.reason} ${ev.message} ${ev.involvedObject?.kind} ${ev.involvedObject?.name} ${ev.source}`.toLowerCase()
      if (!hay.includes(kw)) return false
    }
    return true
  })
})

const tableRows = computed<EventTableRow[]>(() =>
  filteredEvents.value.map((ev) => ({
    type: ev.type || 'Normal',
    reason: ev.reason || '-',
    objectText: ev.involvedObject?.kind ? `${ev.involvedObject.kind}/${ev.involvedObject.name}` : '-',
    namespace: ev.involvedObject?.namespace || '-',
    message: ev.message || '-',
    count: ev.count || 1,
    source: ev.source || '-',
    lastTimestamp: ev.lastTimestamp || ev.firstTimestamp || ''
  }))
)

const clearFilters = () => {
  levelFilter.value = 'all'
  selectedNamespaces.value = []
  keyword.value = ''
}

const loadEvents = async () => {
  if (!selectedClusterId.value) return
  const seq = ++eventsReqSeq
  const cid = selectedClusterId.value
  loading.value = true
  errorState.value = null
  try {
    const [nsRes, evRes] = await Promise.all([
      getNamespaces(cid),
      getClusterEvents(cid)
    ])
    if (seq !== eventsReqSeq || selectedClusterId.value !== cid) return
    namespaces.value = Array.isArray(nsRes) ? nsRes : []
    events.value = Array.isArray(evRes) ? evRes : []
    lastUpdatedAt.value = Date.now()
  } catch (err: unknown) {
    if (seq === eventsReqSeq) {
      errorState.value = classifyApiError(err)
    }
  } finally {
    if (seq === eventsReqSeq) {
      loading.value = false
    }
  }
}

watch(selectedClusterId, (cid) => {
  events.value = []
  namespaces.value = []
  if (cid !== null) {
    selectedNamespaces.value = []
    void loadEvents()
  }
})

onMounted(async () => {
  try {
    const res = await getClusterList()
    clusters.value = Array.isArray(res) ? res : []
    if (clusters.value.length > 0) {
      const online = clusters.value.find((c) => c.status === 1)
      selectedClusterId.value = (online || clusters.value[0]!).id
    }
  } catch (err: unknown) {
    errorState.value = classifyApiError(err)
  }
})
</script>
