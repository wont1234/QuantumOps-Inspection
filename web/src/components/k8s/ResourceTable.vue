<template>
  <div class="mat-surface-card overflow-hidden relative">
    <!-- Top slim indeterminate refresh bar (non-blocking during background refresh) -->
    <div v-if="loading && rows.length > 0" class="absolute top-0 inset-x-0 z-20">
      <UiProgress indeterminate size="xs" />
    </div>

    <!-- Partial cluster unreachable warning -->
    <div v-if="partialWarning" class="px-4 pt-3">
      <UiInlineAlert
        variant="warning"
        title="部分集群数据暂不可达"
        :description="partialWarning"
        dismissible
      />
    </div>

    <!-- Stale data > 30s warning -->
    <div v-if="isStale && !loading" class="px-4 pt-3">
      <UiInlineAlert
        variant="info"
        title="列表数据已超过 30 秒未更新"
        :description="`上次同步于 ${staleAgeText}，建议刷新获取最新集群状态。`"
      >
        <template #action>
          <UiButton variant="soft" size="sm" @click="$emit('refresh')">
            <RefreshCw class="w-3 h-3" />
            <span>立即刷新</span>
          </UiButton>
        </template>
      </UiInlineAlert>
    </div>

    <!-- Toolbar: Watch status, Refresh interval, Column config, Batch actions -->
    <div class="px-4 py-3 border-b border-slate-100 flex flex-wrap items-center justify-between gap-3 bg-white">
      <div class="flex items-center gap-2.5 flex-wrap">
        <slot name="toolbar-left" />
        <UiBadge v-if="watchActive" variant="success" dot pulse>
          Watch 实时同步中
        </UiBadge>
        <span class="text-xs text-slate-400 tabular-nums">
          共 {{ sortedRows.length }} 项
        </span>
      </div>

      <div class="flex items-center gap-2 flex-wrap">
        <slot name="toolbar-right" />

        <!-- Auto-refresh selector -->
        <div class="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-2 h-8 text-xs text-slate-600">
          <Timer class="w-3.5 h-3.5 text-slate-400" />
          <select
            :value="refreshIntervalSec"
            aria-label="自动刷新间隔"
            class="bg-transparent border-0 outline-none text-xs font-medium text-slate-700 cursor-pointer"
            @change="handleIntervalChange"
          >
            <option :value="0">手动刷新</option>
            <option :value="10">10s</option>
            <option :value="30">30s</option>
            <option :value="60">60s</option>
          </select>
        </div>

        <!-- Column configurator -->
        <div ref="colMenuRef" class="relative">
          <UiButton
            variant="outline"
            size="sm"
            title="配置显示列"
            @click="colMenuOpen = !colMenuOpen"
          >
            <SlidersHorizontal class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">列设置</span>
          </UiButton>

          <Transition name="modal-spring">
            <div
              v-if="colMenuOpen"
              class="absolute right-0 mt-1.5 w-48 z-40 rounded-xl border border-slate-200 bg-white shadow-[var(--shadow-lg)] p-2 space-y-1"
            >
              <div class="px-2 py-1 text-[11px] font-semibold text-slate-400">显示字段</div>
              <label
                v-for="col in columns"
                :key="String(col.key)"
                class="flex items-center gap-2 px-2 py-1.5 rounded-lg hover:bg-slate-50 text-xs text-slate-700 cursor-pointer"
              >
                <input
                  type="checkbox"
                  :checked="visibleColumnKeys.includes(String(col.key))"
                  class="rounded border-slate-300 text-blue-600"
                  @change="toggleColumn(String(col.key))"
                />
                <span class="truncate">{{ col.label }}</span>
              </label>
            </div>
          </Transition>
        </div>

        <UiButton variant="outline" size="sm" :disabled="loading" @click="$emit('refresh')">
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新</span>
        </UiButton>
      </div>
    </div>

    <!-- Batch action strip -->
    <Transition name="modal-spring">
      <div
        v-if="selectable && selectedRows.length > 0"
        class="px-4 py-2.5 bg-blue-50/90 border-b border-blue-100 flex items-center justify-between gap-3 flex-wrap"
      >
        <div class="text-xs font-medium text-blue-900 tabular-nums">
          已选中 <strong>{{ selectedRows.length }}</strong> 项资源
        </div>
        <div class="flex items-center gap-2 flex-wrap">
          <UiButton
            v-for="act in batchActions"
            :key="act.key"
            :variant="act.variant || 'outline'"
            size="sm"
            :readonly="act.readonlySensitive && isReadonly"
            @click="act.onAction(selectedRows)"
          >
            {{ act.label }}
          </UiButton>
          <UiButton variant="ghost" size="sm" @click="clearSelection">取消选择</UiButton>
        </div>
      </div>
    </Transition>

    <!-- State Matrix Body -->
    <div v-if="loading && rows.length === 0" class="p-4">
      <UiSkeleton variant="table" :rows="6" />
    </div>

    <div v-else-if="error && rows.length === 0" class="p-4">
      <UiErrorState
        :kind="error.kind"
        :title="error.title"
        :message="error.message"
        @retry="$emit('refresh')"
      />
    </div>

    <div v-else-if="sortedRows.length === 0" class="p-4">
      <UiEmpty
        :mode="hasActiveFilters ? 'filtered' : 'empty'"
        @clear-filters="$emit('clear-filters')"
      >
        <template v-if="$slots['empty-action']" #action>
          <slot name="empty-action" />
        </template>
      </UiEmpty>
    </div>

    <!-- Solid white readable table -->
    <div v-else class="overflow-x-auto bg-white">
      <table class="w-full border-collapse text-left text-[13px]">
        <thead>
          <tr class="border-b border-slate-200 bg-slate-50/90 text-[12px] font-semibold text-slate-600">
            <th v-if="selectable" class="w-10 px-4 py-2.5">
              <input
                type="checkbox"
                :checked="allSelected"
                aria-label="全选"
                class="rounded border-slate-300 text-blue-600 cursor-pointer"
                @change="toggleSelectAll"
              />
            </th>
            <th
              v-for="col in visibleColumns"
              :key="String(col.key)"
              :style="{ width: col.width, minWidth: col.minWidth }"
              :class="[
                'px-4 py-2.5 whitespace-nowrap select-none',
                col.align === 'right' ? 'text-right' : col.align === 'center' ? 'text-center' : 'text-left',
                col.sortable && 'cursor-pointer hover:text-slate-900'
              ]"
              @click="col.sortable && toggleSort(String(col.key))"
            >
              <span class="inline-flex items-center gap-1">
                <span>{{ col.label }}</span>
                <ArrowUpDown
                  v-if="col.sortable"
                  class="w-3 h-3"
                  :class="sortKey === String(col.key) ? 'text-blue-600' : 'text-slate-400'"
                />
              </span>
            </th>
            <th v-if="$slots.actions" class="px-4 py-2.5 text-right whitespace-nowrap">
              操作
            </th>
          </tr>
        </thead>

        <tbody class="divide-y divide-zinc-100 bg-white">
          <tr
            v-for="(row, rowIndex) in paginatedRows"
            :key="resolveRowKey(row, rowStartIndex + rowIndex)"
            class="hover:bg-zinc-50/85 transition-colors duration-100"
          >
            <td v-if="selectable" class="px-4 py-2.5 align-middle">
              <input
                type="checkbox"
                :checked="selectedKeys.includes(resolveRowKey(row, rowStartIndex + rowIndex))"
                class="rounded border-zinc-300 text-zinc-900 cursor-pointer"
                @change="toggleRowSelection(resolveRowKey(row, rowStartIndex + rowIndex))"
              />
            </td>

            <td
              v-for="col in visibleColumns"
              :key="String(col.key)"
              :class="[
                'px-4 py-2.5 align-middle text-zinc-700',
                col.numeric && 'tabular-nums',
                col.align === 'right' ? 'text-right' : col.align === 'center' ? 'text-center' : 'text-left'
              ]"
            >
              <slot
                :name="`cell-${String(col.key)}`"
                :row="row"
                :value="row[String(col.key)]"
              >
                {{ formatCell(row[String(col.key)]) }}
              </slot>
            </td>

            <td v-if="$slots.actions" class="px-4 py-2.5 align-middle text-right whitespace-nowrap">
              <slot name="actions" :row="row" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Built-in Frontend Pagination (keeps DOM <= pageSize rows) -->
    <div
      v-if="sortedRows.length > 0"
      class="px-4 py-2.5 border-t border-zinc-200 bg-[#FAFAFA] flex flex-wrap items-center justify-between gap-3 text-xs text-zinc-600"
    >
      <div class="tabular-nums">
        显示 <strong class="text-zinc-900">{{ rowStartIndex + 1 }}–{{ Math.min(rowStartIndex + pageSize, sortedRows.length) }}</strong> / 共
        <strong class="text-zinc-900">{{ sortedRows.length }}</strong> 条
      </div>

      <div class="flex items-center gap-2 flex-wrap">
        <select
          v-model.number="pageSize"
          aria-label="每页条数"
          class="h-7 px-2 rounded-[6px] border border-zinc-200 bg-white text-xs text-zinc-700 outline-none cursor-pointer"
        >
          <option :value="20">20 条/页</option>
          <option :value="50">50 条/页</option>
          <option :value="100">100 条/页</option>
          <option :value="200">200 条/页</option>
        </select>

        <div class="inline-flex items-center gap-1">
          <UiButton variant="outline" size="sm" :disabled="currentPage <= 1" @click="currentPage = Math.max(1, currentPage - 1)">
            上一页
          </UiButton>
          <span class="px-2 font-mono text-xs text-zinc-700 tabular-nums">
            {{ currentPage }} / {{ totalPages }}
          </span>
          <UiButton variant="outline" size="sm" :disabled="currentPage >= totalPages" @click="currentPage = Math.min(totalPages, currentPage + 1)">
            下一页
          </UiButton>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts" generic="T extends Record<string, unknown>">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ArrowUpDown, RefreshCw, SlidersHorizontal, Timer } from 'lucide-vue-next'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiErrorState from '@/components/ui/UiErrorState.vue'
import UiInlineAlert from '@/components/ui/UiInlineAlert.vue'
import UiProgress from '@/components/ui/UiProgress.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import { isReadonlyUser } from '@/utils/readonly'
import type { DataStateError, K8sBatchAction, K8sColumn } from './types'

const props = withDefaults(
  defineProps<{
    rows: T[]
    columns: K8sColumn<T>[]
    rowKey?: keyof T | ((row: T) => string)
    loading?: boolean
    error?: DataStateError | null
    partialWarning?: string
    hasActiveFilters?: boolean
    lastUpdatedAt?: number | null
    watchActive?: boolean
    selectable?: boolean
    batchActions?: K8sBatchAction<T>[]
    defaultPageSize?: number
  }>(),
  {
    rowKey: undefined,
    loading: false,
    error: null,
    partialWarning: '',
    hasActiveFilters: false,
    lastUpdatedAt: null,
    watchActive: false,
    selectable: false,
    batchActions: () => [],
    defaultPageSize: 50
  }
)

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'clear-filters'): void
}>()

const isReadonly = computed(() => isReadonlyUser())

const visibleColumnKeys = ref<string[]>(
  props.columns.filter((c) => c.defaultVisible !== false).map((c) => String(c.key))
)

watch(
  () => props.columns,
  (cols) => {
    if (visibleColumnKeys.value.length === 0) {
      visibleColumnKeys.value = cols.filter((c) => c.defaultVisible !== false).map((c) => String(c.key))
    }
  }
)

const visibleColumns = computed(() =>
  props.columns.filter((c) => visibleColumnKeys.value.includes(String(c.key)))
)

const toggleColumn = (key: string) => {
  if (visibleColumnKeys.value.includes(key)) {
    if (visibleColumnKeys.value.length <= 1) return
    visibleColumnKeys.value = visibleColumnKeys.value.filter((k) => k !== key)
  } else {
    visibleColumnKeys.value = [...visibleColumnKeys.value, key]
  }
}

const colMenuRef = ref<HTMLElement>()
const colMenuOpen = ref(false)

// Sorting
const sortKey = ref<string>('')
const sortOrder = ref<'asc' | 'desc'>('asc')

const toggleSort = (key: string) => {
  if (sortKey.value === key) {
    sortOrder.value = sortOrder.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortKey.value = key
    sortOrder.value = 'asc'
  }
}

const sortedRows = computed(() => {
  if (!sortKey.value) return props.rows
  const key = sortKey.value
  const dir = sortOrder.value === 'asc' ? 1 : -1
  return [...props.rows].sort((a, b) => {
    const va = a[key]
    const vb = b[key]
    if (typeof va === 'number' && typeof vb === 'number') {
      return (va - vb) * dir
    }
    return String(va ?? '').localeCompare(String(vb ?? ''), 'zh-CN', { numeric: true }) * dir
  })
})

const resolveRowKey = (row: T, idx: number): string => {
  if (typeof props.rowKey === 'function') return props.rowKey(row)
  if (props.rowKey) return String(row[String(props.rowKey)] ?? idx)
  return String(row.id ?? row.name ?? idx)
}

// Pagination
const currentPage = ref(1)
const pageSize = ref(props.defaultPageSize)

const totalPages = computed(() => Math.max(1, Math.ceil(sortedRows.value.length / pageSize.value)))

const rowStartIndex = computed(() => (currentPage.value - 1) * pageSize.value)

const paginatedRows = computed(() => {
  const start = rowStartIndex.value
  return sortedRows.value.slice(start, start + pageSize.value)
})

watch([() => sortedRows.value.length, pageSize], () => {
  if (currentPage.value > totalPages.value) {
    currentPage.value = totalPages.value
  }
  if (currentPage.value < 1) {
    currentPage.value = 1
  }
})

// Selection (current page safe)
const selectedKeys = ref<string[]>([])
const selectedRows = computed(() =>
  paginatedRows.value.filter((row, idx) => selectedKeys.value.includes(resolveRowKey(row, rowStartIndex.value + idx)))
)

const allSelected = computed(
  () =>
    paginatedRows.value.length > 0 &&
    paginatedRows.value.every((row, idx) => selectedKeys.value.includes(resolveRowKey(row, rowStartIndex.value + idx)))
)

const toggleSelectAll = () => {
  if (allSelected.value) {
    selectedKeys.value = []
  } else {
    selectedKeys.value = paginatedRows.value.map((row, idx) => resolveRowKey(row, rowStartIndex.value + idx))
  }
}

const toggleRowSelection = (key: string) => {
  selectedKeys.value = selectedKeys.value.includes(key)
    ? selectedKeys.value.filter((k) => k !== key)
    : [...selectedKeys.value, key]
}

const clearSelection = () => {
  selectedKeys.value = []
}

// Stale > 30s tracker
const nowTick = ref(Date.now())
const isStale = computed(() => {
  if (!props.lastUpdatedAt) return false
  return nowTick.value - props.lastUpdatedAt > 30_000
})

const staleAgeText = computed(() => {
  if (!props.lastUpdatedAt) return ''
  const sec = Math.max(1, Math.floor((nowTick.value - props.lastUpdatedAt) / 1000))
  return sec >= 60 ? `${Math.floor(sec / 60)} 分钟前` : `${sec} 秒前`
})

// Auto-refresh interval
const refreshIntervalSec = ref<number>(0)
let refreshTimer: ReturnType<typeof setInterval> | null = null
let staleTimer: ReturnType<typeof setInterval> | null = null

const setupRefreshTimer = () => {
  if (refreshTimer !== null) {
    clearInterval(refreshTimer)
    refreshTimer = null
  }
  if (refreshIntervalSec.value > 0) {
    refreshTimer = setInterval(() => {
      if (!document.hidden && !props.loading) {
        emit('refresh')
      }
    }, refreshIntervalSec.value * 1000)
  }
}

const handleIntervalChange = (e: Event) => {
  const select = e.target as HTMLSelectElement
  refreshIntervalSec.value = Number(select.value) || 0
  setupRefreshTimer()
}

const formatCell = (value: unknown): string => {
  if (value === null || value === undefined || value === '') return '-'
  return String(value)
}

const handleClickOutside = (e: MouseEvent) => {
  if (colMenuRef.value && !colMenuRef.value.contains(e.target as Node)) {
    colMenuOpen.value = false
  }
}

onMounted(() => {
  document.addEventListener('mousedown', handleClickOutside)
  staleTimer = setInterval(() => {
    nowTick.value = Date.now()
  }, 5000)
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', handleClickOutside)
  if (refreshTimer !== null) clearInterval(refreshTimer)
  if (staleTimer !== null) clearInterval(staleTimer)
})
</script>
