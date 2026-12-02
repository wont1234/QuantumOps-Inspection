<template>
  <section class="inspection-check-table" aria-label="统一检查表">
    <div class="check-toolbar">
      <el-input v-model="keyword" class="keyword-control" clearable placeholder="搜索检查项、值、目标、详情或建议"
        aria-label="搜索检查项" :prefix-icon="Search" />
      <el-select v-model="section" class="section-control" clearable placeholder="全部分区" aria-label="按分区筛选">
        <el-option v-for="item in INSPECTION_SECTIONS" :key="item.key" :label="item.label" :value="item.key" />
      </el-select>
      <el-select v-model="status" class="status-control" clearable placeholder="全部状态" aria-label="按状态筛选">
        <el-option label="正常" value="success" /><el-option label="警告" value="warning" /><el-option label="异常" value="error" />
      </el-select>
      <el-select v-model="severity" class="severity-control" clearable placeholder="全部级别" aria-label="按严重度筛选">
        <el-option label="严重" value="critical" /><el-option label="重要" value="major" />
        <el-option label="一般" value="minor" /><el-option label="未分级" value="none" />
      </el-select>
      <el-checkbox v-model="onlyIssues" aria-label="仅看问题">仅看问题</el-checkbox>
      <el-radio-group v-model="sortMode" size="small" aria-label="检查项排序方式">
        <el-radio-button value="severity">严重度排序</el-radio-button><el-radio-button value="original">原始排序</el-radio-button>
      </el-radio-group>
      <el-button size="small" :icon="RefreshLeft" @click="resetFilters">重置</el-button>
      <span class="match-count" aria-live="polite">匹配 {{ filteredItems.length }} / 共 {{ items.length }} 项</span>
    </div>

    <el-table :data="pagedItems" row-key="key" style="width: 100%" v-loading="loading" :empty-text="emptyText">
      <el-table-column prop="sectionLabel" label="分区" width="110" fixed="left" />
      <el-table-column prop="category" label="类别" width="125" show-overflow-tooltip />
      <el-table-column prop="name" label="检查项" min-width="190" show-overflow-tooltip />
      <el-table-column label="当前值" min-width="140" show-overflow-tooltip><template #default="{ row }">{{ row.value || '-' }}</template></el-table-column>
      <el-table-column label="期望值" min-width="140" show-overflow-tooltip><template #default="{ row }">{{ row.expected || '-' }}</template></el-table-column>
      <el-table-column label="状态" width="90"><template #default="{ row }">
        <el-tag :type="getStatusTagType(row.status)" effect="dark" size="small">{{ getStatusText(row.status) }}</el-tag>
      </template></el-table-column>
      <el-table-column label="级别" width="90"><template #default="{ row }">
        <el-tag :type="getSeverityTagType(row.severity)" effect="plain" size="small">{{ getSeverityText(row.severity) }}</el-tag>
      </template></el-table-column>
      <el-table-column label="目标" min-width="285"><template #default="{ row }">
        <div v-if="getCheckTargetTotal(row) > 0" class="target-cell">
          <button type="button" class="target-expand-button" :aria-expanded="expandedTargetKeys.has(row.key)"
            :aria-label="`${expandedTargetKeys.has(row.key) ? '收起' : '展开'} ${row.name} 的目标`" @click="toggleTargets(row.key)">
            <span class="target-short">{{ row.targets?.length ? formatCheckTarget(row.targets[0]) : '目标明细未加载' }}</span>
            <el-icon class="target-chevron" :class="{ expanded: expandedTargetKeys.has(row.key) }"><ArrowDown /></el-icon>
          </button>
          <div class="target-count">已加载 {{ row.targets?.length || 0 }} / 共 {{ getCheckTargetTotal(row) }}</div>
          <div v-if="expandedTargetKeys.has(row.key)" class="target-expanded">
            <div v-for="(target, index) in row.targets || []" :key="`${row.key}-target-${index}`" class="target-full-line">{{ formatCheckTarget(target) }}</div>
            <div v-if="hasTruncatedTargets(row)" class="target-truncated">其余 {{ getCheckTargetTotal(row) - (row.targets?.length || 0) }} 个目标未加载</div>
          </div>
          <button type="button" class="target-copy-button" @click="copyText(formatCheckTargets(row), '目标已复制')">复制目标</button>
        </div><span v-else>-</span>
      </template></el-table-column>
      <el-table-column label="详情" min-width="220" show-overflow-tooltip><template #default="{ row }">{{ row.detail || '-' }}</template></el-table-column>
      <el-table-column label="建议" min-width="220" show-overflow-tooltip><template #default="{ row }">{{ row.suggestion || '-' }}</template></el-table-column>
      <el-table-column label="操作" width="100" fixed="right" align="center"><template #default="{ row }">
        <el-button type="primary" link size="small" @click="openDetail(row)">完整详情</el-button>
      </template></el-table-column>
      <template #empty><el-empty :image-size="72" :description="emptyText">
        <div v-if="items.length === 0 && nonReadySectionSummary" class="section-state-summary">{{ nonReadySectionSummary }}</div>
      </el-empty></template>
    </el-table>
    <div class="check-pagination"><el-pagination v-model:current-page="currentPage" v-model:page-size="pageSize"
      :total="filteredItems.length" :page-sizes="[10, 20, 50, 100]" layout="total, sizes, prev, pager, next" background /></div>

    <el-drawer v-model="detailVisible" :title="selectedItem ? `检查详情：${selectedItem.name}` : '检查详情'"
      size="min(760px, 96vw)" append-to-body destroy-on-close>
      <template v-if="selectedItem">
        <div class="drawer-actions"><el-button size="small" :icon="CopyDocument"
          @click="copyText(formatCheckItemFullText(selectedItem), '完整详情已复制')">复制完整详情</el-button></div>
        <el-descriptions :column="2" border size="small">
          <el-descriptions-item label="分区">{{ selectedItem.sectionLabel }} ({{ selectedItem.section }})</el-descriptions-item>
          <el-descriptions-item label="类别">{{ selectedItem.category || '-' }}</el-descriptions-item>
          <el-descriptions-item label="检查项" :span="2">{{ selectedItem.name || '-' }}</el-descriptions-item>
          <el-descriptions-item label="当前值">{{ selectedItem.value || '-' }}</el-descriptions-item>
          <el-descriptions-item label="期望值">{{ selectedItem.expected || '-' }}</el-descriptions-item>
          <el-descriptions-item label="状态"><el-tag :type="getStatusTagType(selectedItem.status)" size="small">{{ getStatusText(selectedItem.status) }}</el-tag></el-descriptions-item>
          <el-descriptions-item label="级别"><el-tag :type="getSeverityTagType(selectedItem.severity)" size="small" effect="plain">{{ getSeverityText(selectedItem.severity) }}</el-tag></el-descriptions-item>
          <el-descriptions-item label="稳定键" :span="2"><code>{{ selectedItem.key }}</code></el-descriptions-item>
        </el-descriptions>
        <section class="detail-block"><div class="detail-heading">
          <h4>目标（已加载 {{ selectedItem.targets?.length || 0 }} / 共 {{ getCheckTargetTotal(selectedItem) }}）</h4>
          <el-button v-if="getCheckTargetTotal(selectedItem) > 0" link type="primary" size="small"
            @click="copyText(formatCheckTargets(selectedItem), '目标已复制')">复制目标</el-button>
        </div>
          <div v-if="selectedItem.targets?.length" class="detail-targets">
            <div v-for="(target, index) in selectedItem.targets" :key="`detail-target-${index}`">{{ formatCheckTarget(target) }}</div>
          </div><p v-else class="detail-muted">-</p>
          <p v-if="hasTruncatedTargets(selectedItem)" class="detail-muted">其余 {{ getCheckTargetTotal(selectedItem) - (selectedItem.targets?.length || 0) }} 个目标未包含在本次采集结果中。</p>
        </section>
        <section class="detail-block"><h4>详情</h4><pre>{{ selectedItem.detail || '-' }}</pre></section>
        <section class="detail-block"><h4>建议</h4><pre>{{ selectedItem.suggestion || '-' }}</pre></section>
      </template>
    </el-drawer>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowDown, CopyDocument, RefreshLeft, Search } from '@element-plus/icons-vue'
import {
  INSPECTION_SECTIONS, filterAndSortInspectionItems, formatCheckItemFullText, formatCheckTarget, formatCheckTargets,
  getCheckTargetTotal, getInspectionItemsEmptyText, getInspectionSectionStateText, getSeverityTagType, getSeverityText,
  getStatusTagType, getStatusText, hasTruncatedTargets,
  type AggregatedCheckItem, type InspectionItemFilters, type InspectionSectionStateItem
} from './inspectionItems'

const props = withDefaults(defineProps<{
  items: AggregatedCheckItem[]
  sectionStates?: InspectionSectionStateItem[]
  loading?: boolean
}>(), { sectionStates: () => [], loading: false })
const keyword = ref('')
const section = ref('')
const status = ref('')
const severity = ref('')
const onlyIssues = ref(true)
const sortMode = ref<'severity' | 'original'>('severity')
const currentPage = ref(1)
const pageSize = ref(20)
const expandedTargetKeys = ref(new Set<string>())
const detailVisible = ref(false)
const selectedItem = ref<AggregatedCheckItem | null>(null)
const filters = computed<InspectionItemFilters>(() => ({ keyword: keyword.value, section: section.value, status: status.value,
  severity: severity.value, onlyIssues: onlyIssues.value, sortMode: sortMode.value }))
const filteredItems = computed(() => filterAndSortInspectionItems(props.items, filters.value))
const pagedItems = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value
  return filteredItems.value.slice(start, start + pageSize.value)
})
const filtersActive = computed(() => Boolean(keyword.value.trim() || section.value || status.value || severity.value || onlyIssues.value))
const emptyText = computed(() => getInspectionItemsEmptyText(props.items, filteredItems.value, props.sectionStates, filtersActive.value))
const nonReadySectionSummary = computed(() => props.sectionStates.filter(item => item.state !== 'ready')
  .map(item => `${item.sectionLabel}：${getInspectionSectionStateText(item.state)}`).join('；'))

watch([keyword, section, status, severity, onlyIssues, sortMode, pageSize], () => { currentPage.value = 1 })
watch(() => filteredItems.value.length, length => {
  const maxPage = Math.max(1, Math.ceil(length / pageSize.value))
  if (currentPage.value > maxPage) currentPage.value = maxPage
})
watch(() => props.items, () => {
  currentPage.value = 1
  expandedTargetKeys.value = new Set()
  if (selectedItem.value && !props.items.some(item => item.key === selectedItem.value?.key)) {
    detailVisible.value = false
    selectedItem.value = null
  }
})
const resetFilters = () => {
  keyword.value = ''; section.value = ''; status.value = ''; severity.value = ''
  onlyIssues.value = true; sortMode.value = 'severity'; pageSize.value = 20; currentPage.value = 1
}
const toggleTargets = (key: string) => {
  const next = new Set(expandedTargetKeys.value)
  if (next.has(key)) next.delete(key); else next.add(key)
  expandedTargetKeys.value = next
}
const openDetail = (item: AggregatedCheckItem) => { selectedItem.value = item; detailVisible.value = true }
const copyText = async (text: string, successMessage: string) => {
  try {
    if (navigator.clipboard && window.isSecureContext) await navigator.clipboard.writeText(text)
    else {
      const textarea = document.createElement('textarea')
      textarea.value = text; textarea.style.position = 'fixed'; textarea.style.opacity = '0'
      document.body.appendChild(textarea); textarea.select()
      const copied = document.execCommand('copy'); textarea.remove()
      if (!copied) throw new Error('copy failed')
    }
    ElMessage.success(successMessage)
  } catch { ElMessage.error('复制失败，请在完整详情中手动复制') }
}
</script>

<style scoped>
.inspection-check-table { min-width: 0; }
.check-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-bottom: 14px; }
.keyword-control { width: 300px; }
.section-control { width: 145px; }
.status-control, .severity-control { width: 125px; }
.match-count { margin-left: auto; color: #3F3F46; font-size: 13px; white-space: nowrap; font-variant-numeric: tabular-nums; }
:deep(.el-table th.el-table__cell) { color: #3F3F46; background: #FAFAFA; border-bottom: 1px solid #E4E4E7; font-weight: 600; }
.target-cell { line-height: 20px; }
.target-expand-button, .target-copy-button { padding: 0; border: 0; color: #18181B; background: transparent; font: inherit; font-weight: 500; cursor: pointer; }
.target-expand-button:hover, .target-copy-button:hover { color: #3F3F46; text-decoration: underline; }
.target-expand-button { display: flex; align-items: center; gap: 4px; width: 100%; text-align: left; }
.target-expand-button:focus-visible, .target-copy-button:focus-visible { outline: 2px solid #18181B; outline-offset: 2px; border-radius: 4px; }
.target-short { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.target-chevron { flex-shrink: 0; transition: transform 0.2s; }
.target-chevron.expanded { transform: rotate(180deg); }
.target-count, .target-truncated { color: #71717A; font-size: 12px; font-variant-numeric: tabular-nums; }
.target-expanded { max-height: 180px; margin: 4px 0; overflow: auto; }
.target-full-line { overflow-wrap: anywhere; white-space: normal; }
.target-copy-button { margin-top: 2px; font-size: 12px; }
.check-pagination { display: flex; justify-content: flex-end; margin-top: 16px; overflow-x: auto; }
.section-state-summary { max-width: 760px; color: #71717A; font-size: 12px; line-height: 1.8; }
.drawer-actions { display: flex; justify-content: flex-end; margin-bottom: 12px; }
.detail-block { margin-top: 20px; }
.detail-block h4 { margin: 0 0 8px; color: #18181B; font-size: 14px; }
.detail-block pre, .detail-targets { margin: 0; padding: 12px; border: 1px solid #E4E4E7; border-radius: 6px; color: #3F3F46; background: #FAFAFA; font-family: inherit; line-height: 1.7; overflow-wrap: anywhere; white-space: pre-wrap; }
.detail-targets div + div { margin-top: 6px; }
.detail-heading { display: flex; align-items: center; justify-content: space-between; }
.detail-muted { color: #71717A; font-size: 13px; }
@media (max-width: 900px) {
  .keyword-control { width: 100%; }
  .section-control { flex: 1 1 180px; }
  .status-control, .severity-control { flex: 1 1 125px; }
  .match-count { width: 100%; margin-left: 0; }
}
@media (max-width: 560px) {
  .check-toolbar { align-items: flex-start; }
  .section-control, .status-control, .severity-control { width: 100%; flex-basis: 100%; }
  .check-pagination { justify-content: flex-start; }
}
</style>
