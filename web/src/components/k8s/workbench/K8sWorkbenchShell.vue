<template>
  <div class="h-full w-full flex overflow-hidden bg-[#FAFAFA] text-zinc-900" :class="draggingMode && 'select-none'">
    <!-- Pane 1: 48px Activity Bar -->
    <WorkbenchActivityBar
      :active-section="activeSection"
      :problem-count="problems.length"
      @select="handleActivitySelect"
      @open-command="commandOpen = true"
      @go-home="router.push('/dashboard')"
    />

    <!-- Pane 2: Collapsible & Resizable Resource Navigation Tree -->
    <template v-if="showTree">
      <WorkbenchResourceTree
        :clusters="clusters"
        :cluster-id="selectedClusterId"
        :namespaces="namespaces"
        :selected-namespace="selectedNamespace"
        :workloads="workloads"
        :pods="pods"
        :nodes="nodes"
        :active-key="treeActiveKey"
        :loading="clusterLoading"
        :error="clusterError"
        :width="treeWidth"
        @update:cluster-id="handleClusterChange"
        @select-namespace="handleNamespaceChange"
        @open-overview="activateOverviewTab"
        @select-workload="handleSelectWorkload"
        @select-pod="handleSelectPod($event, true)"
        @select-node="handleSelectNode"
        @refresh="refreshClusterData"
        @collapse="showTree = false"
      />
      <div
        role="separator"
        aria-orientation="vertical"
        title="拖拽调整资源树宽度"
        class="w-1 shrink-0 h-full cursor-col-resize bg-transparent hover:bg-zinc-400/50 active:bg-zinc-600 transition-colors z-10"
        @mousedown="startDrag('tree', $event)"
      />
    </template>

    <!-- Center Column: Multi-Tab / Split Workspace + Collapsible Bottom Panel -->
    <div class="flex-1 min-w-0 h-full flex flex-col overflow-hidden bg-white">
      <!-- Workbench Top Tab Strip -->
      <header class="h-9 shrink-0 bg-[#F4F4F5] border-b border-zinc-200 px-2 flex items-center justify-between gap-2 select-none">
        <div class="flex items-center gap-0.5 overflow-x-auto no-scrollbar h-full min-w-0">
          <button
            v-if="!showTree"
            type="button"
            class="w-7 h-7 mr-1 rounded-[4px] text-zinc-500 hover:bg-zinc-200/70 hover:text-zinc-900 inline-flex items-center justify-center cursor-pointer border-0 bg-transparent shrink-0"
            title="展开资源导航树 (Ctrl+B)"
            @click="showTree = true"
          >
            <PanelLeftOpen class="w-3.5 h-3.5" />
          </button>

          <div
            v-for="tab in tabs"
            :key="tab.id"
            role="tab"
            tabindex="0"
            :aria-selected="tab.id === activeTabId"
            class="group relative h-full px-3 inline-flex items-center gap-1.5 text-xs font-medium cursor-pointer border-r border-zinc-200/80 border-b-2 transition-colors shrink-0"
            :class="
              tab.id === activeTabId
                ? 'bg-white text-zinc-900 font-semibold border-b-zinc-900'
                : 'bg-transparent text-zinc-500 border-b-transparent hover:bg-zinc-200/40 hover:text-zinc-900'
            "
            @click="activateTab(tab.id)"
            @keydown.enter="activateTab(tab.id)"
            @auxclick.middle.prevent="tab.closable && closeTab(tab.id)"
          >
            <component :is="tabIcon(tab.kind)" class="w-3.5 h-3.5 shrink-0 text-zinc-500" />
            <span class="max-w-[170px] truncate font-mono text-[11.5px]">{{ tab.title }}</span>
            <button
              v-if="tab.closable"
              type="button"
              class="ml-0.5 rounded-[4px] p-0.5 text-zinc-400 hover:bg-zinc-200 hover:text-zinc-900 inline-flex items-center justify-center cursor-pointer border-0 bg-transparent"
              title="关闭标签"
              @click.stop="closeTab(tab.id)"
            >
              <X class="w-3 h-3" />
            </button>
          </div>
        </div>

        <!-- Right Workbench Toolbar Controls -->
        <div class="flex items-center gap-1.5 shrink-0">
          <button
            v-if="tabs.length > 2"
            type="button"
            class="h-6.5 px-2 rounded-[4px] border border-zinc-200 bg-white hover:bg-zinc-50 text-[11px] text-zinc-600 hidden lg:inline-flex items-center cursor-pointer"
            title="关闭其他标签页"
            @click="closeOtherTabs"
          >
            关其他
          </button>

          <button
            v-if="tabs.length > 1"
            type="button"
            class="h-6.5 px-2 rounded-[4px] border border-zinc-200 bg-white hover:bg-zinc-50 text-[11px] text-zinc-600 hidden lg:inline-flex items-center cursor-pointer"
            title="关闭全部 Pod 标签页"
            @click="closeAllTabs"
          >
            关全部
          </button>

          <button
            type="button"
            class="h-6.5 px-2 rounded-[4px] border border-zinc-200 bg-white hover:bg-zinc-50 text-[11px] text-zinc-600 inline-flex items-center gap-1.5 cursor-pointer"
            @click="commandOpen = true"
          >
            <Search class="w-3 h-3 text-zinc-400" />
            <span class="hidden sm:inline">跳转</span>
            <UiKbd>Ctrl K</UiKbd>
          </button>

          <button
            v-if="tabs.length > 1"
            type="button"
            class="h-6.5 px-2 rounded-[4px] border text-[11px] inline-flex items-center gap-1 cursor-pointer transition-colors"
            :class="
              splitEnabled
                ? 'bg-zinc-900 text-white border-zinc-900'
                : 'bg-white text-zinc-600 border-zinc-200 hover:bg-zinc-50'
            "
            title="并排分屏对比"
            @click="toggleSplit"
          >
            <Columns2 class="w-3.5 h-3.5" />
            <span class="hidden md:inline">{{ splitEnabled ? '单栏' : '分屏' }}</span>
          </button>

          <button
            v-if="!showInspector"
            type="button"
            class="w-7 h-6.5 rounded-[4px] border border-zinc-200 bg-white text-zinc-600 hover:bg-zinc-50 inline-flex items-center justify-center cursor-pointer"
            title="展开属性 Inspector (Ctrl+I)"
            @click="showInspector = true"
          >
            <PanelRightOpen class="w-3.5 h-3.5" />
          </button>
        </div>
      </header>

      <!-- Settings Strip (when ActivityBar settings active) -->
      <div
        v-if="activeSection === 'settings'"
        class="px-4 py-2.5 bg-[#FAFAFA] border-b border-zinc-200 flex flex-wrap items-center justify-between gap-3 text-xs shrink-0"
      >
        <div class="flex items-center gap-3 flex-wrap">
          <span class="font-semibold text-zinc-800">工作台面板配置</span>
          <label class="inline-flex items-center gap-1.5 cursor-pointer text-zinc-600">
            <input v-model="showTree" type="checkbox" class="rounded border-zinc-300" />
            <span>资源导航树</span>
          </label>
          <label class="inline-flex items-center gap-1.5 cursor-pointer text-zinc-600">
            <input v-model="bottomOpen" type="checkbox" class="rounded border-zinc-300" />
            <span>底部诊断面板</span>
          </label>
          <label class="inline-flex items-center gap-1.5 cursor-pointer text-zinc-600">
            <input v-model="showInspector" type="checkbox" class="rounded border-zinc-300" />
            <span>右侧 Inspector</span>
          </label>
          <button
            type="button"
            class="px-2 py-0.5 rounded-[4px] border border-zinc-200 bg-white hover:bg-zinc-100 text-[11px] text-zinc-600 cursor-pointer"
            @click="resetLayoutDefaults"
          >
            重置面板尺寸
          </button>
        </div>

        <div class="flex items-center gap-2">
          <UiButton variant="outline" size="sm" @click="router.push('/kubernetes/clusters')">
            集群管理
          </UiButton>
          <UiButton variant="outline" size="sm" @click="router.push('/kubernetes/topology')">
            资源拓扑
          </UiButton>
          <UiButton variant="outline" size="sm" @click="router.push('/kubernetes/cluster-inspection')">
            集群巡检
          </UiButton>
        </div>
      </div>

      <!-- Pane 3: Central Multi-Tab / Split Editor Area -->
      <div ref="workspaceRowRef" class="flex-1 min-h-0 flex overflow-hidden">
        <!-- Primary Pane -->
        <div class="flex-1 min-w-[260px] h-full overflow-auto relative">
          <WorkbenchOverviewPane
            v-if="primaryTab?.kind === 'overview'"
            :cluster="currentCluster"
            :cluster-stats="clusterStats"
            :nodes="nodes"
            :workloads="workloads"
            :pods="pods"
            :selected-namespace="selectedNamespace"
            :workload-filter="workloadFilter"
            :auto-refresh-sec="autoRefreshSec"
            :problem-count="problems.length"
            :partial-warning="partialClusterWarning"
            :loading="clusterLoading"
            :error="clusterError"
            :last-updated-at="lastUpdatedAt"
            @refresh="refreshClusterData"
            @clear-namespace="handleClearNamespace"
            @clear-workload-filter="workloadFilter = ''"
            @update:auto-refresh-sec="autoRefreshSec = $event"
            @open-problems="openProblemsPanel"
            @inspect-pod="handleSelectPod"
            @inspect-node="handleSelectNode"
          />

          <WorkbenchPodOverviewPane
            v-else-if="primaryTab?.kind === 'pod-overview'"
            :pod-model="primaryPodEntry?.detail || null"
            :loading="Boolean(primaryPodEntry?.loading)"
            :error="primaryPodEntry?.error || null"
            :readonly="isReadonly"
            @refresh="reloadTabPod(primaryTab)"
            @open-sibling="openPodSideTab($event, primaryTab)"
            @delete-pod="promptDeleteTabPod(primaryTab)"
          />

          <div
            v-else-if="primaryTab?.kind === 'pod-logs' && primaryTab.podName"
            class="p-3 bg-[#FAFAFA] h-full flex flex-col overflow-hidden"
          >
            <LogViewer
              :cluster-id="primaryTab.clusterId"
              :namespace="primaryTab.namespace || 'default'"
              :pod-name="primaryTab.podName"
              :containers="resolvePodContainers(primaryTab.clusterId, primaryTab.namespace, primaryTab.podName)"
              fill-height
            />
          </div>

          <div
            v-else-if="primaryTab?.kind === 'pod-yaml' && primaryTab.podName"
            class="p-3 bg-[#FAFAFA] h-full flex flex-col overflow-hidden"
          >
            <YamlViewer
              :yaml-content="primaryPodEntry?.yaml || ''"
              :title="`${primaryTab.podName}.yaml`"
              :editable="false"
              :filename="`${primaryTab.podName}.yaml`"
              fill-height
            />
          </div>

          <div
            v-else-if="primaryTab?.kind === 'pod-terminal' && splitEnabled && secondaryTab?.id === primaryTab.id"
            class="h-full flex flex-col items-center justify-center p-6 text-center bg-[#FAFAFA]"
          >
            <Terminal class="w-6 h-6 text-zinc-400 mb-2" />
            <p class="text-xs font-semibold text-zinc-800 m-0">该终端会话已在右侧分屏中打开</p>
            <p class="text-[11.5px] text-zinc-500 mt-1 mb-3">
              为避免重复创建 WebSocket 执行会话，请直接在右侧分屏操作或切回单栏。
            </p>
            <UiButton variant="outline" size="sm" @click="splitEnabled = false">
              切回单栏查看终端
            </UiButton>
          </div>

          <!-- Keep-alive mounted primary PodTerminal sessions (up to 3 tabs) -->
          <div
            v-for="t in primaryKeptTerminals"
            :key="t.id"
            v-show="primaryTab?.id === t.id"
            class="p-3 bg-[#FAFAFA] h-full flex flex-col overflow-hidden"
          >
            <PodTerminal
              :cluster-id="t.clusterId"
              :namespace="t.namespace || 'default'"
              :pod-name="t.podName || ''"
              :containers="resolvePodContainers(t.clusterId, t.namespace, t.podName)"
              :readonly="isReadonly"
              fill-height
            />
          </div>
        </div>

        <!-- Optional Secondary Split Pane (side-by-side Pod overview + logs/terminal/YAML) -->
        <template v-if="splitEnabled && secondaryTab">
          <div
            role="separator"
            aria-orientation="vertical"
            title="拖拽调整分屏比例"
            class="w-1 shrink-0 h-full cursor-col-resize bg-zinc-200 hover:bg-zinc-400 active:bg-zinc-600 transition-colors z-10"
            @mousedown="startDrag('split', $event)"
          />
          <div
            class="min-w-[280px] shrink-0 h-full flex flex-col overflow-hidden bg-[#FAFAFA]"
            :style="{ width: `${Math.round((1 - splitRatio) * 1000) / 10}%` }"
          >
            <div class="h-8 px-3 border-b border-zinc-200 bg-[#F4F4F5] flex items-center justify-between gap-2 shrink-0">
              <div class="flex items-center gap-2 min-w-0">
                <span class="text-[10.5px] font-mono uppercase text-zinc-400">Split</span>
                <select
                  v-model="secondaryTabId"
                  aria-label="选择分屏标签"
                  class="bg-white border border-zinc-200 rounded-[4px] px-2 py-0.5 text-xs font-mono text-zinc-800 outline-none max-w-[220px]"
                >
                  <option v-for="t in tabs" :key="t.id" :value="t.id">{{ t.title }}</option>
                </select>
              </div>
              <button
                type="button"
                class="w-5 h-5 rounded-[4px] text-zinc-500 hover:bg-zinc-200 hover:text-zinc-900 inline-flex items-center justify-center cursor-pointer border-0 bg-transparent"
                title="关闭分屏"
                @click="splitEnabled = false"
              >
                <X class="w-3.5 h-3.5" />
              </button>
            </div>

            <div class="flex-1 min-h-0 flex flex-col overflow-hidden p-3">
              <div v-if="secondaryTab.kind === 'pod-overview'" class="flex-1 min-h-0 overflow-auto -m-3">
                <WorkbenchPodOverviewPane
                  :pod-model="secondaryPodEntry?.detail || null"
                  :loading="Boolean(secondaryPodEntry?.loading)"
                  :error="secondaryPodEntry?.error || null"
                  :readonly="isReadonly"
                  @refresh="reloadTabPod(secondaryTab)"
                  @open-sibling="openPodSideTab($event, secondaryTab)"
                  @delete-pod="promptDeleteTabPod(secondaryTab)"
                />
              </div>
              <LogViewer
                v-else-if="secondaryTab.kind === 'pod-logs' && secondaryTab.podName"
                :cluster-id="secondaryTab.clusterId"
                :namespace="secondaryTab.namespace || 'default'"
                :pod-name="secondaryTab.podName"
                :containers="resolvePodContainers(secondaryTab.clusterId, secondaryTab.namespace, secondaryTab.podName)"
                fill-height
              />
              <PodTerminal
                v-else-if="secondaryTab.kind === 'pod-terminal' && secondaryTab.podName"
                :cluster-id="secondaryTab.clusterId"
                :namespace="secondaryTab.namespace || 'default'"
                :pod-name="secondaryTab.podName"
                :containers="resolvePodContainers(secondaryTab.clusterId, secondaryTab.namespace, secondaryTab.podName)"
                :readonly="isReadonly"
                fill-height
              />
              <YamlViewer
                v-else-if="secondaryTab.kind === 'pod-yaml' && secondaryTab.podName"
                :yaml-content="secondaryPodEntry?.yaml || ''"
                :title="`${secondaryTab.podName}.yaml`"
                :editable="false"
                :filename="`${secondaryTab.podName}.yaml`"
                fill-height
              />
              <div v-else class="flex-1 min-h-0 overflow-auto -m-3">
                <WorkbenchOverviewPane
                  :cluster="currentCluster"
                  :cluster-stats="clusterStats"
                  :nodes="nodes"
                  :workloads="workloads"
                  :pods="pods"
                  :selected-namespace="selectedNamespace"
                  :workload-filter="workloadFilter"
                  :auto-refresh-sec="autoRefreshSec"
                  :problem-count="problems.length"
                  :partial-warning="partialClusterWarning"
                  :loading="clusterLoading"
                  :error="clusterError"
                  :last-updated-at="lastUpdatedAt"
                  @refresh="refreshClusterData"
                  @clear-namespace="handleClearNamespace"
                  @clear-workload-filter="workloadFilter = ''"
                  @update:auto-refresh-sec="autoRefreshSec = $event"
                  @open-problems="openProblemsPanel"
                  @inspect-pod="handleSelectPod"
                  @inspect-node="handleSelectNode"
                />
              </div>
            </div>
          </div>
        </template>
      </div>

      <!-- Horizontal Drag Handle for Bottom Panel -->
      <div
        v-if="bottomOpen"
        role="separator"
        aria-orientation="horizontal"
        title="拖拽调整底部诊断面板高度"
        class="h-1 shrink-0 w-full cursor-row-resize bg-transparent hover:bg-zinc-400/50 active:bg-zinc-600 transition-colors z-10"
        @mousedown="startDrag('bottom', $event)"
      />

      <!-- Pane 4: Collapsible & Resizable Bottom Drawer (Problems / Events / Logs) -->
      <WorkbenchBottomPanel
        v-model:open="bottomOpen"
        v-model:active-tab="bottomTab"
        :cluster-id="selectedClusterId"
        :problems="problems"
        :cluster-events="clusterEvents"
        :pod-events="activePodEvents"
        :events-loading="activePodEventsLoading"
        :active-pod="activeBottomPodContext"
        :height="bottomHeight"
        :resizing="draggingMode === 'bottom'"
        @select-problem="handleSelectProblem"
      />
    </div>

    <!-- Pane 5: Right Contextual Resizable Inspector -->
    <template v-if="showInspector">
      <div
        role="separator"
        aria-orientation="vertical"
        title="拖拽调整右侧属性面板宽度"
        class="w-1 shrink-0 h-full cursor-col-resize bg-transparent hover:bg-zinc-400/50 active:bg-zinc-600 transition-colors z-10"
        @mousedown="startDrag('inspector', $event)"
      />
      <WorkbenchInspector
        :resource="inspectedResource"
        :readonly="isReadonly"
        :width="inspectorWidth"
        @collapse="showInspector = false"
        @open-pod-tab="openPodKindTab"
        @delete-pod="promptDeleteSpecificPod"
        @open-node-ssh="openNodeSSHTerminal"
        @open-node-detail="goNodeDetailPage"
        @filter-workload-pods="handleFilterWorkloadPods"
        @open-workload-page="handleOpenWorkloadPage"
      />
    </template>

    <!-- Native Asset SSH Direct Connect for Nodes -->
    <NodeSSHDialog
      v-model="nodeSSHOpen"
      :node-name="nodeSSHTarget?.name || ''"
      :node-ip="nodeSSHTarget?.internalIP || ''"
      :external-ip="nodeSSHTarget?.externalIP || ''"
      :cluster-name="currentCluster?.alias || currentCluster?.name || ''"
    />

    <!-- Ctrl/Cmd+K Command Palette -->
    <UiCommandPalette
      v-model:open="commandOpen"
      :items="commandItems"
      @select="handleCommandSelect"
    />

    <!-- Danger Confirm for Pod Delete -->
    <UiDangerConfirm
      v-model:open="deleteOpen"
      title="删除 Pod 实例"
      description="删除后若该 Pod 受控于 Deployment/StatefulSet，控制器将自动拉起新副本；独立 Pod 将被永久移除。"
      :resource-name="pendingDeletePod?.name || ''"
      confirm-label="确认删除 Pod"
      :action-status="deleteAction.status.value"
      :error-message="deleteAction.error.value"
      :readonly="isReadonly"
      @confirm="executeDeletePod"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch, type Component } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import * as yaml from 'js-yaml'
import {
  Box,
  Columns2,
  Cpu,
  FileCode2,
  LayoutGrid,
  PanelLeftOpen,
  PanelRightOpen,
  ScrollText,
  Search,
  Terminal,
  X
} from 'lucide-vue-next'
import request from '@/utils/request'
import {
  getClusterEvents,
  getClusterList,
  getClusterStats,
  getNamespaces,
  getNodes,
  getPods,
  getWorkloads,
  type Cluster,
  type ClusterStats,
  type EventInfo,
  type NamespaceInfo,
  type NodeInfo,
  type PodInfo,
  type WorkloadInfo
} from '@/api/kubernetes'
import { useAsyncAction } from '@/composables/motion'
import { useToast } from '@/composables/useToast'
import { isReadonlyUser } from '@/utils/readonly'
import UiButton from '@/components/ui/UiButton.vue'
import UiCommandPalette, { type CommandItem } from '@/components/ui/UiCommandPalette.vue'
import UiDangerConfirm from '@/components/ui/UiDangerConfirm.vue'
import UiKbd from '@/components/ui/UiKbd.vue'
import LogViewer from '@/components/k8s/LogViewer.vue'
import NodeSSHDialog from '@/components/k8s/NodeSSHDialog.vue'
import PodTerminal from '@/components/k8s/PodTerminal.vue'
import YamlViewer from '@/components/k8s/YamlViewer.vue'
import {
  classifyApiError,
  type DataStateError,
  type PodContainerEnv,
  type PodContainerItem,
  type PodContainerPort,
  type PodContainerProbe,
  type PodDetailModel
} from '@/components/k8s/types'
import WorkbenchActivityBar from './WorkbenchActivityBar.vue'
import WorkbenchBottomPanel from './WorkbenchBottomPanel.vue'
import WorkbenchInspector from './WorkbenchInspector.vue'
import WorkbenchOverviewPane from './WorkbenchOverviewPane.vue'
import WorkbenchPodOverviewPane from './WorkbenchPodOverviewPane.vue'
import WorkbenchResourceTree from './WorkbenchResourceTree.vue'
import type {
  ActivitySection,
  BottomTabKey,
  InspectedResource,
  ProblemItem,
  WorkspaceTab,
  WorkspaceTabKind
} from './types'

interface PodCacheEntry {
  detail: PodDetailModel | null
  yaml: string
  events: EventInfo[]
  loading: boolean
  eventsLoading: boolean
  error: DataStateError | null
}

interface PersistedLayout {
  showTree: boolean
  showInspector: boolean
  bottomOpen: boolean
  treeWidth: number
  inspectorWidth: number
  bottomHeight: number
  splitRatio: number
}

const LAYOUT_STORAGE_KEY = 'stratos_k8s_workbench_layout_v1'
const MAX_POD_CACHE = 10
const MAX_KEPT_TERMINALS = 3

const clamp = (val: number, min: number, max: number) => Math.min(max, Math.max(min, val))

const loadPersistedLayout = (): Partial<PersistedLayout> => {
  if (typeof window === 'undefined') return {}
  try {
    const raw = localStorage.getItem(LAYOUT_STORAGE_KEY)
    if (!raw) return {}
    const parsed = JSON.parse(raw) as Partial<PersistedLayout>
    return typeof parsed === 'object' && parsed !== null ? parsed : {}
  } catch {
    return {}
  }
}

const props = withDefaults(
  defineProps<{
    initialMode?: 'overview' | 'pod'
    initialClusterId?: number
    initialNamespace?: string
    initialPodName?: string
  }>(),
  {
    initialMode: 'overview',
    initialClusterId: 0,
    initialNamespace: '',
    initialPodName: ''
  }
)

const route = useRoute()
const router = useRouter()
const toast = useToast()
const isReadonly = computed(() => isReadonlyUser())

const savedLayout = loadPersistedLayout()

// Layout Pane State (restored & clamped)
const activeSection = ref<ActivitySection>(props.initialMode === 'pod' ? 'resources' : 'overview')
const showTree = ref(typeof savedLayout.showTree === 'boolean' ? savedLayout.showTree : true)
const showInspector = ref(
  typeof savedLayout.showInspector === 'boolean'
    ? savedLayout.showInspector
    : typeof window === 'undefined'
      ? true
      : window.innerWidth >= 1440
)
const bottomOpen = ref(typeof savedLayout.bottomOpen === 'boolean' ? savedLayout.bottomOpen : true)
const bottomTab = ref<BottomTabKey>(props.initialMode === 'pod' ? 'events' : 'problems')
const splitEnabled = ref(false)
const commandOpen = ref(false)

const treeWidth = ref(clamp(Number(savedLayout.treeWidth) || 244, 190, 380))
const inspectorWidth = ref(clamp(Number(savedLayout.inspectorWidth) || 276, 230, 420))
const bottomHeight = ref(clamp(Number(savedLayout.bottomHeight) || 236, 140, 520))
const splitRatio = ref(clamp(Number(savedLayout.splitRatio) || 0.5, 0.3, 0.7))

const persistLayout = () => {
  if (typeof window === 'undefined') return
  try {
    const payload: PersistedLayout = {
      showTree: showTree.value,
      showInspector: showInspector.value,
      bottomOpen: bottomOpen.value,
      treeWidth: treeWidth.value,
      inspectorWidth: inspectorWidth.value,
      bottomHeight: bottomHeight.value,
      splitRatio: splitRatio.value
    }
    localStorage.setItem(LAYOUT_STORAGE_KEY, JSON.stringify(payload))
  } catch {
    // 忽略浏览器存储配额异常
  }
}

watch([showTree, showInspector, bottomOpen], () => {
  persistLayout()
})

const resetLayoutDefaults = () => {
  treeWidth.value = 244
  inspectorWidth.value = 276
  bottomHeight.value = 236
  splitRatio.value = 0.5
  showTree.value = true
  bottomOpen.value = true
  showInspector.value = typeof window === 'undefined' ? true : window.innerWidth >= 1440
  persistLayout()
}

// Mouse-drag resizing
type DragMode = 'tree' | 'inspector' | 'bottom' | 'split'
const draggingMode = ref<DragMode | null>(null)
const workspaceRowRef = ref<HTMLElement>()
let dragStartX = 0
let dragStartY = 0
let dragStartVal = 0
let dragContainerWidth = 0

const onDragMove = (e: MouseEvent) => {
  if (!draggingMode.value) return
  if (draggingMode.value === 'tree') {
    treeWidth.value = clamp(dragStartVal + (e.clientX - dragStartX), 190, 380)
  } else if (draggingMode.value === 'inspector') {
    inspectorWidth.value = clamp(dragStartVal - (e.clientX - dragStartX), 230, 420)
  } else if (draggingMode.value === 'bottom') {
    bottomHeight.value = clamp(dragStartVal - (e.clientY - dragStartY), 140, 520)
  } else if (draggingMode.value === 'split' && dragContainerWidth > 0) {
    const deltaRatio = (e.clientX - dragStartX) / dragContainerWidth
    splitRatio.value = clamp(dragStartVal + deltaRatio, 0.3, 0.7)
  }
}

const stopDrag = () => {
  if (!draggingMode.value) return
  draggingMode.value = null
  window.removeEventListener('mousemove', onDragMove)
  window.removeEventListener('mouseup', stopDrag)
  persistLayout()
}

const startDrag = (mode: DragMode, e: MouseEvent) => {
  e.preventDefault()
  draggingMode.value = mode
  dragStartX = e.clientX
  dragStartY = e.clientY
  if (mode === 'tree') dragStartVal = treeWidth.value
  else if (mode === 'inspector') dragStartVal = inspectorWidth.value
  else if (mode === 'bottom') dragStartVal = bottomHeight.value
  else if (mode === 'split') {
    dragStartVal = splitRatio.value
    dragContainerWidth = workspaceRowRef.value?.clientWidth || 1000
  }
  window.addEventListener('mousemove', onDragMove)
  window.addEventListener('mouseup', stopDrag)
}

// Cluster & Resource Data (shallowRef prevents deep reactive Proxy overhead on 2,000+ Pods)
const clusters = shallowRef<Cluster[]>([])
const selectedClusterId = ref<number | null>(props.initialClusterId > 0 ? props.initialClusterId : null)
const selectedNamespace = ref('')
const workloadFilter = ref('')
const autoRefreshSec = ref<0 | 15 | 30>(0)
const clusterStats = shallowRef<ClusterStats | null>(null)
const namespaces = shallowRef<NamespaceInfo[]>([])
const nodes = shallowRef<NodeInfo[]>([])
const workloads = shallowRef<WorkloadInfo[]>([])
const pods = shallowRef<PodInfo[]>([])
const clusterEvents = shallowRef<EventInfo[]>([])

let clusterLoadSeq = 0
let autoRefreshTimer: ReturnType<typeof setInterval> | null = null
let bootReady = false

const clusterLoading = ref(false)
const clusterError = ref<DataStateError | null>(null)
const partialClusterWarning = ref('')
const lastUpdatedAt = ref<number | null>(null)

// Tabs State
const tabs = ref<WorkspaceTab[]>([
  {
    id: 'overview',
    kind: 'overview',
    title: '集群总览',
    closable: false,
    clusterId: props.initialClusterId || 0
  }
])
const activeTabId = ref<string>('overview')
const secondaryTabId = ref<string>('overview')
const recentTerminalIds = ref<string[]>([])

const touchTerminalId = (id: string) => {
  const next = recentTerminalIds.value.filter((x) => x !== id)
  next.push(id)
  if (next.length > MAX_KEPT_TERMINALS) {
    next.splice(0, next.length - MAX_KEPT_TERMINALS)
  }
  recentTerminalIds.value = next
}

// Per-Pod LRU Cache (isolates primary vs split tabs)
const podCache = shallowRef<Map<string, PodCacheEntry>>(new Map())
const podLoadSeqMap = new Map<string, number>()

const makePodKey = (cid: number, ns: string, name: string) => `${cid}:${ns}:${name}`

const patchPodCache = (key: string, patch: Partial<PodCacheEntry>) => {
  const next = new Map(podCache.value)
  const existing: PodCacheEntry = next.get(key) || {
    detail: null,
    yaml: '',
    events: [],
    loading: false,
    eventsLoading: false,
    error: null
  }
  next.delete(key)
  next.set(key, { ...existing, ...patch })
  while (next.size > MAX_POD_CACHE) {
    const oldestKey = next.keys().next().value
    if (!oldestKey) break
    next.delete(oldestKey)
  }
  podCache.value = next
}

const getPodEntryForTab = (tab?: WorkspaceTab | null): PodCacheEntry | null => {
  if (!tab?.podName) return null
  const key = makePodKey(tab.clusterId, tab.namespace || 'default', tab.podName)
  return podCache.value.get(key) || null
}

// Inspected Resource State
const inspectedResource = shallowRef<InspectedResource | null>(null)

const currentCluster = computed(() =>
  clusters.value.find((c) => c.id === selectedClusterId.value) || null
)

const primaryTab = computed(() =>
  tabs.value.find((t) => t.id === activeTabId.value) || tabs.value[0]
)

const secondaryTab = computed(() =>
  tabs.value.find((t) => t.id === secondaryTabId.value) || null
)

const primaryPodEntry = computed(() => getPodEntryForTab(primaryTab.value))
const secondaryPodEntry = computed(() => getPodEntryForTab(secondaryTab.value))

const keptTerminalTabs = computed<WorkspaceTab[]>(() =>
  recentTerminalIds.value
    .map((id) => tabs.value.find((t) => t.id === id && t.kind === 'pod-terminal'))
    .filter((t): t is WorkspaceTab => Boolean(t))
)

const primaryKeptTerminals = computed<WorkspaceTab[]>(() =>
  keptTerminalTabs.value.filter(
    (t) => !(splitEnabled.value && secondaryTab.value?.id === t.id)
  )
)

const activePodScope = computed(() => {
  if (primaryTab.value?.podName) {
    return {
      clusterId: primaryTab.value.clusterId,
      namespace: primaryTab.value.namespace || 'default',
      podName: primaryTab.value.podName
    }
  }
  if (inspectedResource.value?.kind === 'pod') {
    return {
      clusterId: selectedClusterId.value || 0,
      namespace: inspectedResource.value.data.namespace,
      podName: inspectedResource.value.data.name
    }
  }
  return null
})

const activeScopeCacheEntry = computed<PodCacheEntry | null>(() => {
  const scope = activePodScope.value
  if (!scope) return null
  return podCache.value.get(makePodKey(scope.clusterId, scope.namespace, scope.podName)) || null
})

const activePodEvents = computed<EventInfo[]>(() => activeScopeCacheEntry.value?.events || [])
const activePodEventsLoading = computed<boolean>(() => Boolean(activeScopeCacheEntry.value?.eventsLoading))

const activeBottomPodContext = computed(() => {
  const scope = activePodScope.value
  if (!scope) return null
  return {
    namespace: scope.namespace,
    podName: scope.podName,
    containers: resolvePodContainers(scope.clusterId, scope.namespace, scope.podName)
  }
})

const treeActiveKey = computed(() => {
  if (primaryTab.value?.kind === 'overview' && !inspectedResource.value) return 'overview'
  if (inspectedResource.value?.kind === 'pod') {
    return `pod:${inspectedResource.value.data.namespace}:${inspectedResource.value.data.name}`
  }
  if (inspectedResource.value?.kind === 'node') {
    return `node:${inspectedResource.value.data.name}`
  }
  if (inspectedResource.value?.kind === 'workload') {
    return `workload:${inspectedResource.value.data.namespace}:${inspectedResource.value.data.name}`
  }
  return 'overview'
})

// Aggregated Problems for Bottom Panel
const problems = computed<ProblemItem[]>(() => {
  const list: ProblemItem[] = []
  nodes.value.forEach((n) => {
    if (n.status.toLowerCase() !== 'ready') {
      list.push({
        id: `node-${n.name}`,
        severity: 'error',
        kind: 'Node',
        name: n.name,
        message: `节点状态异常：${n.status}`
      })
    }
  })

  pods.value.forEach((p) => {
    const s = p.status.toLowerCase()
    if (['failed', 'crashloopbackoff', 'oomkilled', 'imagepullbackoff', 'errimagepull', 'error'].includes(s)) {
      list.push({
        id: `pod-${p.namespace}-${p.name}`,
        severity: 'error',
        kind: 'Pod',
        name: p.name,
        namespace: p.namespace,
        message: `Pod 状态异常 (${p.status})，重启次数 ${p.restarts}`
      })
    } else if (s === 'pending') {
      list.push({
        id: `pod-warn-${p.namespace}-${p.name}`,
        severity: 'warning',
        kind: 'Pod',
        name: p.name,
        namespace: p.namespace,
        message: 'Pod 处于 Pending 调度等待状态'
      })
    }
  })

  clusterEvents.value
    .filter((e) => String(e.type).toLowerCase() === 'warning')
    .slice(0, 15)
    .forEach((e, idx) => {
      list.push({
        id: `ev-${idx}-${e.reason}`,
        severity: 'warning',
        kind: 'Event',
        name: e.involvedObject?.name || e.reason || 'Event',
        namespace: e.involvedObject?.namespace,
        message: `[${e.reason}] ${e.message}`,
        timestamp: e.lastTimestamp || e.firstTimestamp
      })
    })

  return list
})

const tabIcon = (kind: WorkspaceTabKind): Component => {
  switch (kind) {
    case 'overview':
      return LayoutGrid
    case 'pod-logs':
      return ScrollText
    case 'pod-terminal':
      return Terminal
    case 'pod-yaml':
      return FileCode2
    default:
      return Box
  }
}

function asRecord(v: unknown): Record<string, unknown> {
  return typeof v === 'object' && v !== null ? (v as Record<string, unknown>) : {}
}

function asStringRecord(v: unknown): Record<string, string> {
  const rec = asRecord(v)
  const out: Record<string, string> = {}
  Object.entries(rec).forEach(([k, val]) => {
    out[k] = String(val ?? '')
  })
  return out
}

function parseCpuMilli(raw: unknown): number {
  const s = String(raw || '').trim()
  if (!s) return 0
  if (s.endsWith('n')) return Math.round((Number(s.slice(0, -1)) || 0) / 1_000_000)
  if (s.endsWith('u')) return Math.round((Number(s.slice(0, -1)) || 0) / 1_000)
  if (s.endsWith('m')) return Number(s.slice(0, -1)) || 0
  const n = Number(s)
  return Number.isFinite(n) ? Math.round(n * 1000) : 0
}

function parseMemMiB(raw: unknown): number {
  const s = String(raw || '').trim()
  if (!s) return 0
  if (s.endsWith('Ti')) return Math.round((Number(s.slice(0, -2)) || 0) * 1024 * 1024)
  if (s.endsWith('Gi')) return Math.round((Number(s.slice(0, -2)) || 0) * 1024)
  if (s.endsWith('Mi')) return Math.round(Number(s.slice(0, -2)) || 0)
  if (s.endsWith('Ki')) return Math.round((Number(s.slice(0, -2)) || 0) / 1024)
  if (s.endsWith('T')) return Math.round(((Number(s.slice(0, -1)) || 0) * 1e12) / (1024 * 1024))
  if (s.endsWith('G')) return Math.round(((Number(s.slice(0, -1)) || 0) * 1e9) / (1024 * 1024))
  if (s.endsWith('M')) return Math.round(((Number(s.slice(0, -1)) || 0) * 1e6) / (1024 * 1024))
  if (s.endsWith('K')) return Math.round(((Number(s.slice(0, -1)) || 0) * 1e3) / (1024 * 1024))
  const bytes = Number(s)
  if (!Number.isFinite(bytes) || bytes <= 0) return 0
  return Math.round(bytes / (1024 * 1024))
}

function formatValueFromSummary(vfRaw: unknown): string | undefined {
  if (!vfRaw || typeof vfRaw !== 'object') return undefined
  const vf = asRecord(vfRaw)
  if (vf.secretKeyRef) {
    const ref = asRecord(vf.secretKeyRef)
    return `Secret: ${ref.name || '-'}/${ref.key || '-'}`
  }
  if (vf.configMapKeyRef) {
    const ref = asRecord(vf.configMapKeyRef)
    return `ConfigMap: ${ref.name || '-'}/${ref.key || '-'}`
  }
  if (vf.fieldRef) {
    const ref = asRecord(vf.fieldRef)
    return `Field: ${ref.fieldPath || '-'}`
  }
  if (vf.resourceFieldRef) {
    const ref = asRecord(vf.resourceFieldRef)
    return `Resource: ${ref.resource || '-'}`
  }
  return 'Secret/ConfigMap'
}

interface PodLiveMetrics {
  cpuMilli: number
  memoryMiB: number
}

function normalizePodDetail(
  raw: unknown,
  fallbackNs: string,
  fallbackName: string,
  liveMetrics?: PodLiveMetrics | null
): PodDetailModel {
  const root = asRecord(raw)
  const metadata = asRecord(root.metadata)
  const spec = asRecord(root.spec)
  const status = asRecord(root.status)
  const specContainers = Array.isArray(spec.containers) ? spec.containers : []
  const statusContainers = Array.isArray(status.containerStatuses) ? status.containerStatuses : []

  const containers: PodContainerItem[] = specContainers.map((item) => {
    const c = asRecord(item)
    const cname = String(c.name || '')
    const cStatus = statusContainers.find((s) => asRecord(s).name === cname)
    const cStatusRec = asRecord(cStatus)
    const stateObj = asRecord(cStatusRec.state)
    const stateKey = Object.keys(stateObj)[0] || String(status.phase || 'Unknown')
    const stateDetail = asRecord(stateObj[stateKey])

    const resources = asRecord(c.resources)
    const req = asRecord(resources.requests)
    const lim = asRecord(resources.limits)

    const ports: PodContainerPort[] = Array.isArray(c.ports)
      ? c.ports.map((p) => {
          const pr = asRecord(p)
          return {
            name: typeof pr.name === 'string' ? pr.name : undefined,
            containerPort: Number(pr.containerPort || 0),
            protocol: typeof pr.protocol === 'string' ? pr.protocol : 'TCP'
          }
        })
      : []

    const env: PodContainerEnv[] = Array.isArray(c.env)
      ? c.env.map((e) => {
          const er = asRecord(e)
          return {
            name: String(er.name || ''),
            value: typeof er.value === 'string' ? er.value : undefined,
            valueFromSummary: formatValueFromSummary(er.valueFrom)
          }
        })
      : []

    const probes: PodContainerProbe[] = []
    if (c.livenessProbe) probes.push({ type: 'liveness', summary: '已配置' })
    if (c.readinessProbe) probes.push({ type: 'readiness', summary: '已配置' })
    if (c.startupProbe) probes.push({ type: 'startup', summary: '已配置' })

    const volumeMounts = Array.isArray(c.volumeMounts)
      ? c.volumeMounts.map((v) => {
          const vr = asRecord(v)
          return {
            name: String(vr.name || ''),
            mountPath: String(vr.mountPath || ''),
            readOnly: Boolean(vr.readOnly)
          }
        })
      : []

    const command = Array.isArray(c.command) ? c.command.map(String) : undefined
    const args = Array.isArray(c.args) ? c.args.map(String) : undefined

    return {
      name: cname,
      image: String(c.image || '-'),
      ready: Boolean(cStatusRec.ready),
      restartCount: Number(cStatusRec.restartCount || 0),
      state: String(stateDetail.reason || stateKey),
      stateReason: typeof stateDetail.reason === 'string' ? stateDetail.reason : undefined,
      cpuUsage: 0,
      cpuRequest: parseCpuMilli(req.cpu),
      cpuLimit: parseCpuMilli(lim.cpu),
      memoryUsage: 0,
      memoryRequest: parseMemMiB(req.memory),
      memoryLimit: parseMemMiB(lim.memory),
      ports,
      env,
      probes,
      volumeMounts,
      command,
      args
    }
  })

  const readyCount = containers.filter((c) => c.ready).length
  const totalRestarts = containers.reduce((sum, c) => sum + c.restartCount, 0)

  if (liveMetrics && containers.length === 1) {
    containers[0]!.cpuUsage = liveMetrics.cpuMilli
    containers[0]!.memoryUsage = liveMetrics.memoryMiB
  }

  return {
    name: String(metadata.name || fallbackName),
    namespace: String(metadata.namespace || fallbackNs),
    phase: String(status.phase || 'Unknown'),
    readyText: `${readyCount}/${containers.length}`,
    restarts: totalRestarts,
    podIP: String(status.podIP || '-'),
    hostIP: String(status.hostIP || '-'),
    nodeName: String(spec.nodeName || '-'),
    qosClass: String(status.qosClass || '-'),
    restartPolicy: String(spec.restartPolicy || '-'),
    serviceAccount: String(spec.serviceAccountName || 'default'),
    creationTimestamp: String(metadata.creationTimestamp || ''),
    labels: asStringRecord(metadata.labels),
    annotations: asStringRecord(metadata.annotations),
    conditions: Array.isArray(status.conditions)
      ? status.conditions.map((cond) => {
          const cr = asRecord(cond)
          return {
            type: String(cr.type || ''),
            status: String(cr.status || 'Unknown'),
            lastTransitionTime: typeof cr.lastTransitionTime === 'string' ? cr.lastTransitionTime : undefined,
            reason: typeof cr.reason === 'string' ? cr.reason : undefined,
            message: typeof cr.message === 'string' ? cr.message : undefined
          }
        })
      : [],
    owners: Array.isArray(metadata.ownerReferences)
      ? metadata.ownerReferences.map((o) => {
          const or = asRecord(o)
          return {
            kind: String(or.kind || ''),
            name: String(or.name || ''),
            uid: typeof or.uid === 'string' ? or.uid : undefined
          }
        })
      : [],
    containers,
    metricsAvailable: Boolean(liveMetrics),
    podCpuUsage: liveMetrics?.cpuMilli ?? 0,
    podMemoryUsage: liveMetrics?.memoryMiB ?? 0,
    rawJson: root
  }
}

const resolvePodContainers = (cid?: number, ns?: string, name?: string): string[] => {
  if (cid && ns && name) {
    const cached = podCache.value.get(makePodKey(cid, ns, name))
    if (cached?.detail?.containers?.length) {
      return cached.detail.containers.map((c) => c.name).filter(Boolean)
    }
  }
  const found = pods.value.find((p) => p.namespace === ns && p.name === name)
  if (found?.containers && found.containers.length > 0) {
    return found.containers.map((c) => c.name).filter(Boolean)
  }
  return []
}

const ensureYamlForTab = (tab?: WorkspaceTab | null) => {
  if (!tab || tab.kind !== 'pod-yaml' || !tab.podName) return
  const key = makePodKey(tab.clusterId, tab.namespace || 'default', tab.podName)
  const entry = podCache.value.get(key)
  if (!entry?.detail || entry.yaml) return
  patchPodCache(key, {
    yaml: yaml.dump(entry.detail.rawJson, { noRefs: true })
  })
}

watch(
  [primaryTab, secondaryTab, splitEnabled, podCache],
  () => {
    ensureYamlForTab(primaryTab.value)
    if (splitEnabled.value) {
      ensureYamlForTab(secondaryTab.value)
    }
  }
)

watch([secondaryTabId, splitEnabled], () => {
  if (!splitEnabled.value) return
  const tab = secondaryTab.value
  if (tab?.podName) {
    const entry = getPodEntryForTab(tab)
    if (!entry || (!entry.detail && !entry.loading)) {
      void loadPodDetailsAndEvents(tab.clusterId, tab.namespace || 'default', tab.podName)
    }
  }
})

const extractPodMetrics = (raw: unknown, podName: string): PodLiveMetrics | null => {
  const root = asRecord(raw)
  const metricsMap = asRecord(root.metrics || root)
  const entry = metricsMap[podName]
  if (!entry || typeof entry !== 'object') return null
  const rec = asRecord(entry)
  return {
    cpuMilli: Number(rec.cpu || 0),
    memoryMiB: Math.round((Number(rec.memory || 0)) / (1024 * 1024))
  }
}

const loadPodDetailsAndEvents = async (cid: number, ns: string, name: string) => {
  const key = makePodKey(cid, ns, name)
  const seq = (podLoadSeqMap.get(key) || 0) + 1
  podLoadSeqMap.set(key, seq)

  patchPodCache(key, {
    loading: true,
    eventsLoading: true,
    error: null
  })

  try {
    const [detailRes, eventsRes, metricsRes] = await Promise.allSettled([
      request<unknown>({
        url: `/api/v1/plugins/kubernetes/resources/pods/${encodeURIComponent(ns)}/${encodeURIComponent(name)}`,
        method: 'get',
        params: { clusterId: cid },
        headers: { 'X-Silent-Error': '1' }
      }),
      request<EventInfo[]>({
        url: `/api/v1/plugins/kubernetes/resources/pods/${encodeURIComponent(ns)}/${encodeURIComponent(name)}/events`,
        method: 'get',
        params: { clusterId: cid },
        headers: { 'X-Silent-Error': '1' }
      }),
      request<unknown>({
        url: '/api/v1/plugins/kubernetes/resources/pods/metrics',
        method: 'get',
        params: { clusterId: cid, namespace: ns },
        headers: { 'X-Silent-Error': '1' }
      })
    ])

    if (podLoadSeqMap.get(key) !== seq) return

    const liveMetrics = metricsRes.status === 'fulfilled' ? extractPodMetrics(metricsRes.value, name) : null
    const patch: Partial<PodCacheEntry> = {
      events: eventsRes.status === 'fulfilled' && Array.isArray(eventsRes.value) ? eventsRes.value : []
    }

    if (detailRes.status === 'fulfilled') {
      const normalized = normalizePodDetail(detailRes.value, ns, name, liveMetrics)
      patch.detail = normalized
      patch.yaml = ''
      patch.error = null
    } else {
      patch.error = classifyApiError(detailRes.reason)
    }

    patchPodCache(key, patch)
  } finally {
    if (podLoadSeqMap.get(key) === seq) {
      patchPodCache(key, {
        loading: false,
        eventsLoading: false
      })
    }
  }
}

const reloadTabPod = (tab?: WorkspaceTab | null) => {
  if (tab?.podName) {
    void loadPodDetailsAndEvents(tab.clusterId, tab.namespace || 'default', tab.podName)
  }
}

const ensureTab = (tab: WorkspaceTab, makeSecondaryIfSplit = false) => {
  if (!tabs.value.some((t) => t.id === tab.id)) {
    tabs.value.push(tab)
  }
  if (tab.kind === 'pod-terminal') {
    touchTerminalId(tab.id)
  }
  if (makeSecondaryIfSplit) {
    splitEnabled.value = true
    secondaryTabId.value = tab.id
  } else {
    activeTabId.value = tab.id
  }
}

const openPodKindTab = (pod: PodInfo, kind: WorkspaceTabKind, asSplit = false) => {
  const cid = selectedClusterId.value || props.initialClusterId || 0
  inspectedResource.value = { kind: 'pod', data: pod }
  const suffix = kind === 'pod-logs' ? 'Logs' : kind === 'pod-terminal' ? 'Exec' : kind === 'pod-yaml' ? 'YAML' : 'Pod'
  ensureTab(
    {
      id: `${kind}:${cid}:${pod.namespace}:${pod.name}`,
      kind,
      title: `${pod.name} · ${suffix}`,
      closable: true,
      clusterId: cid,
      namespace: pod.namespace,
      podName: pod.name
    },
    asSplit
  )
  void loadPodDetailsAndEvents(cid, pod.namespace, pod.name)
}

const openPodSideTab = (kind: WorkspaceTabKind, sourceTab?: WorkspaceTab | null) => {
  const target = sourceTab?.podName
    ? {
        clusterId: sourceTab.clusterId,
        namespace: sourceTab.namespace || 'default',
        podName: sourceTab.podName
      }
    : activePodScope.value
  if (!target) return

  const cachedDetail = podCache.value.get(makePodKey(target.clusterId, target.namespace, target.podName))?.detail
  const pod: PodInfo = pods.value.find((p) => p.namespace === target.namespace && p.name === target.podName) || {
    name: target.podName,
    namespace: target.namespace,
    ready: cachedDetail?.readyText || '-',
    status: cachedDetail?.phase || 'Running',
    restarts: cachedDetail?.restarts || 0,
    age: '-',
    ip: cachedDetail?.podIP || '-',
    node: cachedDetail?.nodeName || '-',
    labels: cachedDetail?.labels || {}
  }
  openPodKindTab(pod, kind, true)
}

const handleSelectPod = (pod: PodInfo, openWorkspace: boolean) => {
  inspectedResource.value = { kind: 'pod', data: pod }
  showInspector.value = true
  const cid = selectedClusterId.value || 0
  if (openWorkspace) {
    openPodKindTab(pod, 'pod-overview', false)
  } else {
    void loadPodDetailsAndEvents(cid, pod.namespace, pod.name)
  }
}

const handleSelectNode = (node: NodeInfo) => {
  inspectedResource.value = { kind: 'node', data: node }
  showInspector.value = true
}

const handleSelectWorkload = (wk: WorkloadInfo) => {
  inspectedResource.value = { kind: 'workload', data: wk }
  showInspector.value = true
}

const handleFilterWorkloadPods = (wk: WorkloadInfo) => {
  selectedNamespace.value = wk.namespace
  workloadFilter.value = wk.name
  activeTabId.value = 'overview'
  activeSection.value = 'overview'
  toast.info(`已过滤命名空间 ${wk.namespace} 下关联负载 ${wk.name} 的 Pod`)
}

const handleOpenWorkloadPage = (wk: WorkloadInfo) => {
  void router.push({
    path: '/kubernetes/workloads',
    query: {
      clusterId: selectedClusterId.value ? String(selectedClusterId.value) : undefined,
      namespace: wk.namespace,
      keyword: wk.name
    }
  })
}

const handleNamespaceChange = (ns: string) => {
  selectedNamespace.value = ns
  workloadFilter.value = ''
}

const handleClearNamespace = () => {
  selectedNamespace.value = ''
  workloadFilter.value = ''
}

const activateOverviewTab = () => {
  activeTabId.value = 'overview'
  activeSection.value = 'overview'
  if (currentCluster.value) {
    inspectedResource.value = { kind: 'cluster', data: currentCluster.value }
  }
}

const activateTab = (id: string) => {
  activeTabId.value = id
  const tab = tabs.value.find((t) => t.id === id)
  if (!tab) return
  if (tab.kind === 'overview') {
    if (currentCluster.value) {
      inspectedResource.value = { kind: 'cluster', data: currentCluster.value }
    }
    return
  }
  if (tab.kind === 'pod-terminal') {
    touchTerminalId(tab.id)
  }
  if (tab.podName && tab.namespace) {
    const found = pods.value.find((p) => p.namespace === tab.namespace && p.name === tab.podName)
    if (found) inspectedResource.value = { kind: 'pod', data: found }
    void loadPodDetailsAndEvents(tab.clusterId, tab.namespace, tab.podName)
  }
}

const closeTab = (id: string) => {
  const idx = tabs.value.findIndex((t) => t.id === id)
  if (idx === -1 || !tabs.value[idx]?.closable) return
  tabs.value.splice(idx, 1)
  recentTerminalIds.value = recentTerminalIds.value.filter((x) => x !== id)

  if (activeTabId.value === id) {
    const next = tabs.value[idx] || tabs.value[idx - 1] || tabs.value[0]
    if (next) activateTab(next.id)
  }
  if (secondaryTabId.value === id) {
    const fallback = tabs.value.find((t) => t.id !== activeTabId.value) || tabs.value[0]
    secondaryTabId.value = fallback?.id || 'overview'
    if (tabs.value.length <= 1) splitEnabled.value = false
  }
}

const closeOtherTabs = () => {
  const keepIds = new Set<string>(['overview', activeTabId.value])
  tabs.value = tabs.value.filter((t) => !t.closable || keepIds.has(t.id))
  recentTerminalIds.value = recentTerminalIds.value.filter((id) => tabs.value.some((t) => t.id === id))
  if (!tabs.value.some((t) => t.id === secondaryTabId.value)) {
    const fallback = tabs.value.find((t) => t.id !== activeTabId.value) || tabs.value[0]
    secondaryTabId.value = fallback?.id || 'overview'
  }
  if (tabs.value.length <= 1) splitEnabled.value = false
  activateTab(activeTabId.value)
}

const closeAllTabs = () => {
  tabs.value = tabs.value.filter((t) => !t.closable)
  recentTerminalIds.value = []
  splitEnabled.value = false
  secondaryTabId.value = 'overview'
  activateOverviewTab()
}

const toggleSplit = () => {
  splitEnabled.value = !splitEnabled.value
  if (splitEnabled.value) {
    const other = tabs.value.find((t) => t.id !== activeTabId.value) || tabs.value[0]
    if (other) secondaryTabId.value = other.id
  }
}

const handleActivitySelect = (sec: ActivitySection) => {
  activeSection.value = sec
  if (sec === 'resources') {
    showTree.value = !showTree.value
  } else if (sec === 'overview') {
    activateOverviewTab()
  } else if (sec === 'events') {
    bottomOpen.value = true
    bottomTab.value = 'events'
  } else if (sec === 'logs') {
    if (activePodScope.value) {
      bottomOpen.value = true
      bottomTab.value = 'logs'
    } else if (pods.value[0]) {
      openPodKindTab(pods.value[0], 'pod-logs', false)
    } else {
      bottomOpen.value = true
      bottomTab.value = 'logs'
    }
  } else if (sec === 'terminal') {
    const target = activePodScope.value
      ? pods.value.find((p) => p.namespace === activePodScope.value?.namespace && p.name === activePodScope.value?.podName)
      : pods.value[0]
    if (target) {
      openPodKindTab(target, 'pod-terminal', false)
    } else {
      toast.info('请先选择一个 Pod 实例')
    }
  }
}

const openProblemsPanel = () => {
  bottomOpen.value = true
  bottomTab.value = 'problems'
}

const handleSelectProblem = (item: ProblemItem) => {
  if (item.kind === 'Pod' && item.namespace) {
    const pod = pods.value.find((p) => p.namespace === item.namespace && p.name === item.name)
    if (pod) handleSelectPod(pod, true)
  } else if (item.kind === 'Node') {
    const node = nodes.value.find((n) => n.name === item.name)
    if (node) handleSelectNode(node)
  }
}

const nodeSSHOpen = ref(false)
const nodeSSHTarget = shallowRef<NodeInfo | null>(null)

const openNodeSSHTerminal = (node: NodeInfo) => {
  nodeSSHTarget.value = node
  nodeSSHOpen.value = true
}

const goNodeDetailPage = (node: NodeInfo) => {
  if (!selectedClusterId.value) return
  void router.push(`/kubernetes/clusters/${selectedClusterId.value}/nodes/${encodeURIComponent(node.name)}`)
}

// Delete Pod workflow
const deleteOpen = ref(false)
const pendingDeletePod = ref<{ namespace: string; name: string } | null>(null)

const deleteAction = useAsyncAction(async (ns: string, name: string) => {
  if (!selectedClusterId.value) return
  await request({
    url: `/api/v1/plugins/kubernetes/resources/workloads/${encodeURIComponent(ns)}/${encodeURIComponent(name)}`,
    method: 'delete',
    params: { clusterId: selectedClusterId.value, type: 'pod' }
  })
})

const promptDeleteSpecificPod = (pod: PodInfo) => {
  pendingDeletePod.value = { namespace: pod.namespace, name: pod.name }
  deleteAction.reset()
  deleteOpen.value = true
}

const promptDeleteTabPod = (tab?: WorkspaceTab | null) => {
  if (tab?.podName) {
    pendingDeletePod.value = {
      namespace: tab.namespace || 'default',
      name: tab.podName
    }
  } else if (activePodScope.value) {
    pendingDeletePod.value = {
      namespace: activePodScope.value.namespace,
      name: activePodScope.value.podName
    }
  } else {
    return
  }
  deleteAction.reset()
  deleteOpen.value = true
}

const executeDeletePod = async () => {
  if (!pendingDeletePod.value) return
  const { namespace, name } = pendingDeletePod.value
  const tid = toast.pending(`正在删除 Pod ${name}...`)
  await deleteAction.execute(namespace, name)
  if (deleteAction.status.value === 'success') {
    toast.updateToast(tid, { status: 'success', title: `已删除 Pod ${name}` })
    deleteOpen.value = false
    await refreshClusterData()
  } else {
    toast.updateToast(tid, { status: 'error', title: '删除 Pod 失败', description: deleteAction.error.value })
  }
}

// Command Palette Items (Ctrl+K) - lazy built when open, indexes all 2,000+ Pods
const commandItems = computed<CommandItem[]>(() => {
  if (!commandOpen.value) return []
  const list: CommandItem[] = [
    { id: 'wb-overview', title: '切换到集群总览', path: '#overview', group: '工作台动作', icon: LayoutGrid },
    { id: 'wb-toggle-tree', title: '切换左侧资源导航树 (Ctrl+B)', path: '#toggle-tree', group: '工作台动作', icon: Box },
    { id: 'wb-toggle-bottom', title: '切换底部诊断面板 (Ctrl+J)', path: '#toggle-bottom', group: '工作台动作', icon: ScrollText },
    { id: 'wb-toggle-inspector', title: '切换右侧属性 Inspector (Ctrl+I)', path: '#toggle-inspector', group: '工作台动作', icon: Cpu },
    { id: 'wb-dashboard', title: '返回 Stratos 平台首页', path: '/dashboard', group: '平台导航', icon: LayoutGrid }
  ]

  pods.value.forEach((p) => {
    list.push({
      id: `pod-${p.namespace}-${p.name}`,
      title: p.name,
      subtitle: `Pod · ns/${p.namespace} · ${p.status}`,
      path: `pod:${p.namespace}:${p.name}`,
      group: 'Pod 实例',
      icon: Box,
      keywords: `${p.ip} ${p.node} ${p.namespace}`
    })
  })

  nodes.value.forEach((n) => {
    list.push({
      id: `node-${n.name}`,
      title: n.name,
      subtitle: `Node · ${n.internalIP} · ${n.status}`,
      path: `node:${n.name}`,
      group: '集群节点',
      icon: Cpu,
      keywords: `${n.internalIP} ${n.roles}`
    })
  })

  return list
})

const handleCommandSelect = (item: CommandItem) => {
  if (item.path === '#overview') {
    activateOverviewTab()
  } else if (item.path === '#toggle-tree') {
    showTree.value = !showTree.value
  } else if (item.path === '#toggle-bottom') {
    bottomOpen.value = !bottomOpen.value
  } else if (item.path === '#toggle-inspector') {
    showInspector.value = !showInspector.value
  } else if (item.path.startsWith('pod:')) {
    const [, ns, name] = item.path.split(':')
    const pod = pods.value.find((p) => p.namespace === ns && p.name === name)
    if (pod) handleSelectPod(pod, true)
  } else if (item.path.startsWith('node:')) {
    const name = item.path.slice(5)
    const node = nodes.value.find((n) => n.name === name)
    if (node) handleSelectNode(node)
  } else if (item.path.startsWith('/')) {
    void router.push(item.path)
  }
}

// Keyboard Shortcuts (Ctrl+B / Ctrl+J / Ctrl+I) - ignored inside inputs & xterm terminal
const isInteractiveTextFocus = (target: EventTarget | null): boolean => {
  const el = (target as HTMLElement | null) || (document.activeElement as HTMLElement | null)
  if (!el) return false
  return Boolean(el.closest('input, textarea, select, [contenteditable="true"], .xterm, .xterm-helper-textarea'))
}

const handleKeydown = (e: KeyboardEvent) => {
  if (!(e.ctrlKey || e.metaKey)) return
  if (isInteractiveTextFocus(e.target)) return
  const key = e.key.toLowerCase()
  if (key === 'b') {
    e.preventDefault()
    showTree.value = !showTree.value
  } else if (key === 'j') {
    e.preventDefault()
    bottomOpen.value = !bottomOpen.value
  } else if (key === 'i') {
    e.preventDefault()
    showInspector.value = !showInspector.value
  }
}

// Data Loading
const resetClusterScopedState = (cid: number | null) => {
  clusterStats.value = null
  namespaces.value = []
  nodes.value = []
  workloads.value = []
  pods.value = []
  clusterEvents.value = []
  inspectedResource.value = null
  workloadFilter.value = ''
  podCache.value = new Map()
  podLoadSeqMap.clear()
  recentTerminalIds.value = []
  splitEnabled.value = false
  activeTabId.value = 'overview'
  secondaryTabId.value = 'overview'
  tabs.value = [
    {
      id: 'overview',
      kind: 'overview',
      title: '集群总览',
      closable: false,
      clusterId: cid || 0
    }
  ]
}

const handleClusterChange = (id: number | null) => {
  selectedClusterId.value = id
  selectedNamespace.value = ''
  resetClusterScopedState(id)
  if (id !== null) {
    void refreshClusterData()
  }
}

const refreshClusterData = async () => {
  if (!selectedClusterId.value) return
  const seq = ++clusterLoadSeq
  clusterLoading.value = true
  clusterError.value = null
  const cid = selectedClusterId.value

  try {
    const [statsRes, nsRes, nodeRes, podRes, workloadRes, eventRes] = await Promise.allSettled([
      getClusterStats(cid),
      getNamespaces(cid),
      getNodes(cid),
      getPods(cid),
      getWorkloads(cid),
      getClusterEvents(cid)
    ])

    if (seq !== clusterLoadSeq || selectedClusterId.value !== cid) return

    let anySuccess = false
    if (statsRes.status === 'fulfilled') {
      clusterStats.value = statsRes.value
      anySuccess = true
    }
    if (nsRes.status === 'fulfilled') {
      namespaces.value = Array.isArray(nsRes.value) ? nsRes.value : []
      anySuccess = true
    }
    if (nodeRes.status === 'fulfilled') {
      nodes.value = Array.isArray(nodeRes.value) ? nodeRes.value : []
      anySuccess = true
    }
    if (podRes.status === 'fulfilled') {
      pods.value = Array.isArray(podRes.value) ? podRes.value : []
      anySuccess = true
    }
    if (workloadRes.status === 'fulfilled') {
      workloads.value = Array.isArray(workloadRes.value) ? workloadRes.value : []
      anySuccess = true
    }
    if (eventRes.status === 'fulfilled') {
      clusterEvents.value = Array.isArray(eventRes.value) ? eventRes.value : []
      anySuccess = true
    }

    if (!anySuccess && nodeRes.status === 'rejected') {
      clusterError.value = classifyApiError(nodeRes.reason)
    }

    if (!inspectedResource.value && currentCluster.value) {
      inspectedResource.value = { kind: 'cluster', data: currentCluster.value }
    }
    lastUpdatedAt.value = Date.now()
  } catch (err: unknown) {
    if (seq === clusterLoadSeq) {
      clusterError.value = classifyApiError(err)
    }
  } finally {
    if (seq === clusterLoadSeq) {
      clusterLoading.value = false
    }
  }
}

// URL Query Sync (overview mode)
watch([selectedClusterId, selectedNamespace], ([cid, ns]) => {
  if (!bootReady || props.initialMode !== 'overview') return
  const nextQuery: Record<string, string> = {}
  Object.entries(route.query).forEach(([k, v]) => {
    if (typeof v === 'string' && k !== 'clusterId' && k !== 'ns') {
      nextQuery[k] = v
    }
  })
  if (cid) nextQuery.clusterId = String(cid)
  if (ns) nextQuery.ns = ns

  const curCid = typeof route.query.clusterId === 'string' ? route.query.clusterId : ''
  const curNs = typeof route.query.ns === 'string' ? route.query.ns : ''
  if (curCid === (nextQuery.clusterId || '') && curNs === (nextQuery.ns || '')) return
  void router.replace({ query: nextQuery }).catch(() => {})
})

// Auto-refresh interval
watch(autoRefreshSec, (sec) => {
  if (autoRefreshTimer !== null) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
  if (sec > 0) {
    autoRefreshTimer = setInterval(() => {
      if (!document.hidden && !clusterLoading.value && selectedClusterId.value) {
        void refreshClusterData()
      }
    }, sec * 1000)
  }
})

onMounted(async () => {
  window.addEventListener('keydown', handleKeydown)
  try {
    const list = await getClusterList()
    clusters.value = Array.isArray(list) ? list : []
    const offline = clusters.value.filter((c) => c.status !== 1)
    if (offline.length > 0 && offline.length < clusters.value.length) {
      partialClusterWarning.value = `有 ${offline.length} 个集群处于离线状态，其余集群数据正常展示。`
    }

    if (props.initialMode === 'overview') {
      const qCid = Number(route.query.clusterId || 0)
      if (qCid > 0 && clusters.value.some((c) => c.id === qCid)) {
        selectedClusterId.value = qCid
      }
      if (typeof route.query.ns === 'string' && route.query.ns.trim()) {
        selectedNamespace.value = route.query.ns.trim()
      }
    }

    if (selectedClusterId.value === null && clusters.value.length > 0) {
      const online = clusters.value.find((c) => c.status === 1)
      selectedClusterId.value = (online || clusters.value[0]!).id
    }
  } catch (err: unknown) {
    clusterError.value = classifyApiError(err)
  }

  bootReady = true

  if (selectedClusterId.value !== null) {
    await refreshClusterData()
  }

  if (props.initialMode === 'pod' && props.initialPodName && selectedClusterId.value) {
    const ns = props.initialNamespace || 'default'
    const matchedPod: PodInfo = pods.value.find((p) => p.namespace === ns && p.name === props.initialPodName) || {
      name: props.initialPodName,
      namespace: ns,
      ready: '-',
      status: 'Running',
      restarts: 0,
      age: '-',
      ip: '-',
      node: '-',
      labels: {}
    }
    openPodKindTab(matchedPod, 'pod-overview', false)
    openPodKindTab(matchedPod, 'pod-logs', true)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
  stopDrag()
  if (autoRefreshTimer !== null) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
})
</script>

<style scoped>
.no-scrollbar {
  scrollbar-width: none;
  -ms-overflow-style: none;
}
.no-scrollbar::-webkit-scrollbar {
  display: none;
}
</style>
