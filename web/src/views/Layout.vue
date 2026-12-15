<template>
  <!-- Dedicated 5-Pane IDE Workbench Shell (prevents double-sidebar nesting) -->
  <div v-if="isWorkbenchShell" class="h-screen w-full overflow-hidden bg-[#FAFAFA] text-zinc-900">
    <NoPermission v-if="hasNoPermission" />
    <router-view v-else v-slot="{ Component, route: viewRoute }">
      <Transition name="route-fade" mode="out-in">
        <component :is="Component" :key="`${viewRoute.path}-${viewRefreshKey}`" />
      </Transition>
    </router-view>
  </div>

  <div v-else class="stratos-shell h-screen w-full flex overflow-hidden bg-[#FAFAFA] text-zinc-900">
    <!-- Light Engineering Collapsible Sidebar -->
    <aside
      v-if="!hideSidebar"
      class="stratos-sidebar shrink-0 h-full bg-[#F4F4F5] border-r border-zinc-200 flex flex-col transition-[width] duration-200 ease-out z-20"
      :style="{ width: isCollapsed ? '60px' : '238px' }"
    >
      <!-- Brand Header -->
      <div
        class="h-12 px-3 border-b border-zinc-200 flex items-center shrink-0 cursor-pointer"
        :class="isCollapsed ? 'justify-center px-0' : 'justify-between'"
        @click="router.push('/dashboard')"
      >
        <BrandLogo :collapsed="isCollapsed" size="sm" />
        <span
          v-if="!isCollapsed"
          class="font-mono text-[10px] font-medium px-1.5 py-0.5 rounded-[4px] bg-white text-zinc-600 border border-zinc-200"
        >
          IDE
        </span>
      </div>

      <!-- Sidebar Navigation -->
      <div class="flex-1 min-h-0 overflow-y-auto overflow-x-hidden py-2.5">
        <el-menu
          :default-active="activeMenu"
          :collapse="isCollapsed"
          :collapse-transition="false"
          class="stratos-menu"
          router
          :unique-opened="true"
        >
          <template v-for="menu in menuList" :key="menu.ID || menu.id || menu.path">
            <!-- Has Submenus -->
            <el-sub-menu
              v-if="menu.children && menu.children.length > 0"
              :index="String(menu.ID || menu.id || menu.path)"
              :class="{ 'menu-disabled': menu.status === 0 }"
            >
              <template #title>
                <el-icon><component :is="getIcon(menu.icon)" /></el-icon>
                <span>{{ menu.name }}</span>
              </template>
              <template v-for="subMenu in menu.children" :key="subMenu.ID || subMenu.id || subMenu.path">
                <el-sub-menu
                  v-if="subMenu.children && subMenu.children.length > 0"
                  :index="String(subMenu.ID || subMenu.id || subMenu.path)"
                  :class="{ 'menu-disabled': subMenu.status === 0, 'nested-sub-menu': true }"
                >
                  <template #title>
                    <el-icon><component :is="getIcon(subMenu.icon)" /></el-icon>
                    <span>{{ subMenu.name }}</span>
                  </template>
                  <el-menu-item
                    v-for="thirdMenu in subMenu.children"
                    :key="thirdMenu.ID || thirdMenu.id || thirdMenu.path"
                    :index="thirdMenu.status === 0 ? undefined : thirdMenu.path"
                    :class="{ 'menu-disabled': thirdMenu.status === 0 }"
                  >
                    <el-icon><component :is="getIcon(thirdMenu.icon)" /></el-icon>
                    <span>{{ thirdMenu.name }}</span>
                  </el-menu-item>
                </el-sub-menu>

                <el-menu-item
                  v-else
                  :index="subMenu.status === 0 ? undefined : subMenu.path"
                  :class="{ 'menu-disabled': subMenu.status === 0 }"
                >
                  <el-icon><component :is="getIcon(subMenu.icon)" /></el-icon>
                  <span>{{ subMenu.name }}</span>
                </el-menu-item>
              </template>
            </el-sub-menu>

            <!-- Leaf Menu -->
            <el-menu-item
              v-else
              :index="menu.status === 0 ? undefined : menu.path"
              :class="{ 'menu-disabled': menu.status === 0 }"
            >
              <el-icon><component :is="getIcon(menu.icon)" /></el-icon>
              <span>{{ menu.name }}</span>
            </el-menu-item>
          </template>
        </el-menu>
      </div>

      <!-- Bottom Workspace User Card -->
      <div class="border-t border-zinc-200 p-2 shrink-0">
        <el-dropdown trigger="click" placement="top-start" class="w-full" @command="handleUserCommand">
          <button
            type="button"
            class="w-full flex items-center rounded-[6px] transition-colors duration-150 hover:bg-zinc-200/70 cursor-pointer border-0 bg-transparent text-left"
            :class="isCollapsed ? 'justify-center p-1.5' : 'gap-2 px-2 py-1.5'"
          >
            <el-avatar :size="30" :src="avatarUrl" :key="userStore.avatarTimestamp" class="shrink-0 bg-zinc-900 text-white text-xs font-semibold">
              {{ userInitial }}
            </el-avatar>
            <div v-if="!isCollapsed" class="flex-1 min-w-0">
              <div class="text-[12.5px] font-semibold text-zinc-900 truncate leading-tight">
                {{ userStore.userInfo?.realName || userStore.userInfo?.username || '运维工程师' }}
              </div>
              <div class="text-[11px] text-zinc-500 truncate mt-0.5 leading-tight">
                {{ userRoleDisplay }}
              </div>
            </div>
            <ChevronsUpDown v-if="!isCollapsed" class="w-3.5 h-3.5 text-zinc-400 shrink-0" />
          </button>

          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="profile">
                <el-icon><User /></el-icon>
                <span>个人信息</span>
              </el-dropdown-item>
              <el-dropdown-item command="logout" divided>
                <el-icon><SwitchButton /></el-icon>
                <span>退出登录</span>
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </div>
    </aside>

    <!-- Main Workspace Area -->
    <div class="flex-1 min-w-0 h-full flex flex-col overflow-hidden">
      <!-- Sticky Top Header (Solid crisp surface, 48px) -->
      <header
        v-if="!hideSidebar"
        class="h-12 shrink-0 bg-white border-b border-zinc-200 px-4 sm:px-5 flex items-center justify-between gap-4 z-10"
      >
        <div class="flex items-center gap-2.5 min-w-0">
          <button
            type="button"
            class="w-7 h-7 rounded-[6px] border border-zinc-200 bg-white text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900 inline-flex items-center justify-center transition-colors cursor-pointer shrink-0"
            :title="isCollapsed ? '展开侧边栏' : '收起侧边栏'"
            @click="toggleSidebar"
          >
            <PanelLeftOpen v-if="isCollapsed" class="w-3.5 h-3.5" />
            <PanelLeftClose v-else class="w-3.5 h-3.5" />
          </button>

          <div class="h-4 w-px bg-zinc-200 hidden sm:block shrink-0" />

          <nav class="flex items-center gap-1.5 text-[12.5px] min-w-0 truncate" aria-label="面包屑导航">
            <router-link
              to="/dashboard"
              class="text-zinc-500 hover:text-zinc-900 font-medium transition-colors shrink-0"
            >
              首页
            </router-link>
            <template v-for="crumb in breadcrumbSegments" :key="crumb">
              <ChevronRight class="w-3.5 h-3.5 text-zinc-300 shrink-0" />
              <span class="text-zinc-500 truncate">{{ crumb }}</span>
            </template>
            <template v-if="currentRoute.meta?.title && currentRoute.path !== '/dashboard'">
              <ChevronRight class="w-3.5 h-3.5 text-zinc-300 shrink-0" />
              <span class="text-zinc-900 font-semibold truncate">
                {{ currentRoute.meta.title }}
              </span>
            </template>
          </nav>
        </div>

        <!-- Right Quick Command & Utilities -->
        <div class="flex items-center gap-1.5 shrink-0">
          <button
            type="button"
            class="h-7.5 px-2.5 rounded-[6px] border border-zinc-200 bg-zinc-50 hover:bg-white hover:border-zinc-300 text-zinc-500 hover:text-zinc-800 inline-flex items-center gap-2 text-xs transition-all cursor-pointer"
            @click="commandOpen = true"
          >
            <SearchIcon class="w-3.5 h-3.5 text-zinc-400" />
            <span class="hidden md:inline">搜索菜单或资源...</span>
            <UiKbd class="hidden sm:inline-flex">Ctrl K</UiKbd>
          </button>

          <button
            type="button"
            class="w-7.5 h-7.5 rounded-[6px] border border-zinc-200 bg-white text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900 inline-flex items-center justify-center transition-colors cursor-pointer"
            title="故障中心"
            @click="router.push('/monitor/fault-centers')"
          >
            <Bell class="w-3.5 h-3.5" />
          </button>

          <button
            type="button"
            class="w-7.5 h-7.5 rounded-[6px] border border-zinc-200 bg-white text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900 inline-flex items-center justify-center transition-colors cursor-pointer"
            title="刷新当前页面"
            @click="refreshActiveView"
          >
            <RotateCw class="w-3.5 h-3.5" :class="{ 'animate-spin': isRefreshing }" />
          </button>

          <button
            type="button"
            class="w-7.5 h-7.5 rounded-[6px] border border-zinc-200 bg-white text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900 hidden sm:inline-flex items-center justify-center transition-colors cursor-pointer"
            :title="isFullscreen ? '退出全屏' : '全屏模式'"
            @click="toggleFullscreen"
          >
            <Minimize2 v-if="isFullscreen" class="w-3.5 h-3.5" />
            <Maximize2 v-else class="w-3.5 h-3.5" />
          </button>
        </div>
      </header>

      <!-- Workspace Multi-Tabs Bar (2px bottom active indicator) -->
      <div
        v-if="!hideSidebar && visitedTabs.length > 0"
        class="h-8.5 shrink-0 bg-[#FAFAFA] border-b border-zinc-200 px-4 sm:px-5 flex items-center justify-between gap-3"
      >
        <div class="flex items-center gap-1 overflow-x-auto no-scrollbar min-w-0 h-full">
          <div
            v-for="tab in visitedTabs"
            :key="tab.path"
            class="group relative inline-flex items-center gap-1.5 h-full px-2.5 text-xs font-medium transition-colors cursor-pointer shrink-0 border-b-2"
            :class="
              isTabActive(tab.path)
                ? 'bg-white text-zinc-900 font-semibold border-zinc-900'
                : 'bg-transparent text-zinc-500 border-transparent hover:bg-zinc-100/80 hover:text-zinc-800'
            "
            @click="router.push(tab.path)"
            @auxclick.middle.prevent="!tab.affix && closeTab(tab.path)"
          >
            <span class="max-w-[140px] truncate">{{ tab.title }}</span>
            <button
              v-if="!tab.affix"
              type="button"
              class="ml-0.5 rounded-[4px] p-0.5 text-zinc-400 hover:bg-zinc-200 hover:text-zinc-800 inline-flex items-center justify-center cursor-pointer border-0 bg-transparent"
              title="关闭标签"
              @click.stop="closeTab(tab.path)"
            >
              <X class="w-3 h-3" />
            </button>
          </div>
        </div>

        <button
          v-if="visitedTabs.length > 2"
          type="button"
          class="text-[11px] text-zinc-500 hover:text-zinc-900 whitespace-nowrap px-2 py-0.5 rounded-[4px] hover:bg-zinc-200/60 transition-colors cursor-pointer border-0 bg-transparent shrink-0"
          @click="closeOtherTabs"
        >
          关闭其他
        </button>
      </div>

      <!-- Main Route View -->
      <main
        class="flex-1 min-h-0 overflow-auto"
        :class="hideSidebar ? 'p-0 bg-[#0b1120] overflow-hidden' : 'p-4 sm:p-5 bg-[#FAFAFA]'"
      >
        <NoPermission v-if="hasNoPermission" />
        <router-view v-else v-slot="{ Component, route: viewRoute }">
          <keep-alive :max="3">
            <component
              :is="Component"
              v-if="viewRoute.path.startsWith('/aiops') || viewRoute.meta.keepAlive"
              :key="`${String(viewRoute.name || viewRoute.path)}-${viewRefreshKey}`"
            />
          </keep-alive>
          <Transition name="route-fade" mode="out-in">
            <component
              :is="Component"
              v-if="!viewRoute.path.startsWith('/aiops') && !viewRoute.meta.keepAlive"
              :key="`${viewRoute.fullPath}-${viewRefreshKey}`"
            />
          </Transition>
        </router-view>
      </main>
    </div>

    <!-- Global Command Palette (Ctrl+K / Cmd+K) -->
    <UiCommandPalette
      v-model:open="commandOpen"
      :items="commandItems"
      @select="handleCommandSelect"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch, onMounted, onUnmounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { useSystemStore } from '@/stores/system'
import { ElMessage } from 'element-plus'
import NoPermission from '@/views/NoPermission.vue'
import BrandLogo from '@/components/brand/BrandLogo.vue'
import UiKbd from '@/components/ui/UiKbd.vue'
import UiCommandPalette, { type CommandItem } from '@/components/ui/UiCommandPalette.vue'
import { getMenuCacheUsername, readUserMenuCache, writeUserMenuCache } from '@/utils/menu-cache'
import {
  Bell,
  ChevronRight,
  ChevronsUpDown,
  LayoutDashboard,
  Maximize2,
  Minimize2,
  PanelLeftClose,
  PanelLeftOpen,
  RotateCw,
  Search as SearchIcon,
  User as UserLucide,
  X
} from 'lucide-vue-next'
import {
  HomeFilled,
  User,
  UserFilled,
  Avatar,
  OfficeBuilding,
  Menu,
  SwitchButton,
  Switch,
  Platform,
  Setting,
  Document,
  Tools,
  Monitor,
  FolderOpened,
  Connection,
  Coin,
  Collection,
  Files,
  Lock,
  View,
  Odometer,
  Tickets,
  List,
  Grid,
  Cloudy,
  Grape,
  House,
  Cpu,
  DocumentChecked,
  DataLine,
  PieChart,
  Calendar,
  Timer,
  Key,
  Upload,
  Bell as ElBell,
  VideoPlay,
  AlarmClock,
  CollectionTag,
  CopyDocument,
  DataAnalysis,
  DocumentCopy,
  FirstAidKit,
  Histogram,
  Message,
  MessageBox,
  Notification,
  Operation,
  Search,
  SetUp,
  Share,
  TrendCharts,
  Warning,
  CircleCheck
} from '@element-plus/icons-vue'
import { getUserMenu } from '@/api/menu'

interface VisitedTab {
  path: string
  title: string
  affix?: boolean
}

const SIDEBAR_STORAGE_KEY = 'stratos_sidebar_collapsed'

const router = useRouter()
const route = useRoute()
const userStore = useUserStore()
const systemStore = useSystemStore()

const isCollapsed = ref(localStorage.getItem(SIDEBAR_STORAGE_KEY) === '1')
const commandOpen = ref(false)
const viewRefreshKey = ref(0)
const isRefreshing = ref(false)
const isFullscreen = ref(false)

const visitedTabs = ref<VisitedTab[]>([
  { path: '/dashboard', title: '工作台概览', affix: true }
])

const toggleSidebar = () => {
  isCollapsed.value = !isCollapsed.value
  localStorage.setItem(SIDEBAR_STORAGE_KEY, isCollapsed.value ? '1' : '0')
}

const refreshActiveView = () => {
  isRefreshing.value = true
  viewRefreshKey.value += 1
  setTimeout(() => {
    isRefreshing.value = false
  }, 450)
}

const toggleFullscreen = async () => {
  try {
    if (!document.fullscreenElement) {
      await document.documentElement.requestFullscreen()
    } else {
      await document.exitFullscreen()
    }
  } catch {
    // 浏览器限制时忽略
  }
}

const syncFullscreenState = () => {
  isFullscreen.value = Boolean(document.fullscreenElement)
}

const activeMenu = computed(() => {
  if (route.meta?.activeMenu) {
    return route.meta.activeMenu as string
  }
  return route.path
})

const hideSidebar = computed(() => {
  return route.meta?.hideSidebar === true || false
})

const isWorkbenchShell = computed(() => {
  return route.meta?.workbenchShell === true
})

const avatarUrl = computed(() => {
  const avatar = userStore.userInfo?.avatar || ''
  if (!avatar) return ''
  if (avatar.startsWith('data:')) return avatar
  const separator = avatar.includes('?') ? '&' : '?'
  return `${avatar}${separator}t=${userStore.avatarTimestamp}`
})

const userInitial = computed(() => {
  const name = userStore.userInfo?.realName || userStore.userInfo?.username || 'S'
  return String(name).trim().charAt(0).toUpperCase()
})

const currentRoute = computed(() => route)

const userRoleDisplay = computed(() => {
  const roles = userStore.userInfo?.roles || []
  if (roles.length === 0) return '普通用户'
  const adminRole = roles.find((r: any) => r.code === 'admin')
  if (adminRole) {
    return adminRole.name || '管理员'
  }
  return roles[0]?.name || '普通用户'
})

const menuList = ref<any[]>([])
const hasNoPermission = ref(false)

const iconMap: Record<string, any> = {
  HomeFilled,
  User,
  UserFilled,
  Avatar,
  OfficeBuilding,
  Menu,
  Switch,
  SwitchButton,
  Platform,
  Setting,
  Document,
  Tools,
  Monitor,
  FolderOpened,
  Connection,
  Coin,
  Collection,
  Files,
  Lock,
  View,
  Odometer,
  Tickets,
  List,
  Grid,
  Cloudy,
  Grape,
  House,
  Cpu,
  DocumentChecked,
  DataLine,
  PieChart,
  Calendar,
  Timer,
  Key,
  Upload,
  Bell: ElBell,
  VideoPlay,
  AlarmClock,
  CollectionTag,
  CopyDocument,
  DataAnalysis,
  DocumentCopy,
  FirstAidKit,
  Histogram,
  Message,
  MessageBox,
  Notification,
  Operation,
  Search,
  SetUp,
  Share,
  TrendCharts,
  Warning,
  CircleCheck
}

const monitorMenuIconMap: Record<string, string> = {
  '/monitor': 'Monitor',
  '/monitor/dashboard': 'DataAnalysis',
  '/monitor/inspection/schedules': 'Timer',
  '/monitor/inspection/reports': 'DocumentChecked',
  '/monitor/fault-centers': 'FirstAidKit',
  '/monitor/datasources': 'Connection',
  '/monitor/rules': 'Warning',
  '/monitor/probe-tasks': 'Odometer',
  '/monitor/instant-probe': 'VideoPlay',
  '/monitor/notice-objects': 'MessageBox',
  '/monitor/notice-templates': 'DocumentCopy',
  '/monitor/duty-tables': 'Calendar'
}

const getIcon = (iconName: string) => {
  return iconMap[iconName] || Menu
}

const normalizeMonitorMenuIcons = (menus: any[]) => {
  menus.forEach(menu => {
    if (menu.path && monitorMenuIconMap[menu.path]) {
      menu.icon = monitorMenuIconMap[menu.path]
    }
    if (Array.isArray(menu.children)) {
      normalizeMonitorMenuIcons(menu.children)
    }
  })
}

const normalizeMonitorMenuEntries = (menus: any[]) => {
  const hasDashboard = menus.some(menu => menu.path === '/monitor/dashboard')
  const hasProbeTask = menus.some(menu => menu.path === '/monitor/probe-tasks')
  const hasInstantProbe = menus.some(menu => menu.path === '/monitor/instant-probe')
  const hasInspectionSchedule = menus.some(menu => menu.path === '/monitor/inspection/schedules')
  const hasInspectionReport = menus.some(menu => menu.path === '/monitor/inspection/reports')
  const normalized: any[] = []
  let probeAnchor: any = null

  menus.forEach(menu => {
    if (menu.path === '/monitor/domain') {
      if (hasProbeTask) {
        return
      }
      probeAnchor = {
        ...menu,
        name: '拨测任务',
        path: '/monitor/probe-tasks',
        icon: 'Odometer',
        sort: menu.sort || 4,
      }
      normalized.push(probeAnchor)
      return
    }
    if (menu.path === '/monitor/probe-tasks') {
      probeAnchor = menu
    }
    normalized.push(menu)
  })

  if (!hasDashboard) {
    const monitorParent = normalized.find(menu => menu.path === '/monitor')
    const firstMonitorChild = normalized.find(menu => menu.parentPath === '/monitor' || menu.parentId === monitorParent?.ID || menu.parentId === monitorParent?.id)
    if (monitorParent || firstMonitorChild) {
      normalized.push({
        ID: 'monitor_dashboard',
        id: 'monitor_dashboard',
        name: '监控面板',
        code: 'monitor_dashboard',
        type: 2,
        parentId: firstMonitorChild?.parentId ?? monitorParent?.ID ?? monitorParent?.id ?? 0,
        parentPath: firstMonitorChild?.parentPath ?? '/monitor',
        path: '/monitor/dashboard',
        component: 'monitor/MonitorDashboard',
        icon: 'DataAnalysis',
        sort: 0.5,
        visible: 1,
        status: 1,
      })
    }
  }

  if (!hasInspectionSchedule) {
    const monitorParent = normalized.find(menu => menu.path === '/monitor')
    const firstMonitorChild = normalized.find(menu => menu.parentPath === '/monitor' || menu.parentId === monitorParent?.ID || menu.parentId === monitorParent?.id)
    if (monitorParent || firstMonitorChild) {
      normalized.push({
        ID: 'monitor_inspection_schedules',
        id: 'monitor_inspection_schedules',
        name: '巡检调度',
        code: 'monitor_inspection_schedules',
        type: 2,
        parentId: firstMonitorChild?.parentId ?? monitorParent?.ID ?? monitorParent?.id ?? 0,
        parentPath: firstMonitorChild?.parentPath ?? '/monitor',
        path: '/monitor/inspection/schedules',
        component: 'monitor/InspectionSchedule',
        icon: 'Timer',
        sort: 1.5,
        visible: 1,
        status: 1,
      })
    }
  }

  if (!hasInspectionReport) {
    const monitorParent = normalized.find(menu => menu.path === '/monitor')
    const firstMonitorChild = normalized.find(menu => menu.parentPath === '/monitor' || menu.parentId === monitorParent?.ID || menu.parentId === monitorParent?.id)
    if (monitorParent || firstMonitorChild) {
      normalized.push({
        ID: 'monitor_inspection_reports',
        id: 'monitor_inspection_reports',
        name: '巡检报告',
        code: 'monitor_inspection_reports',
        type: 2,
        parentId: firstMonitorChild?.parentId ?? monitorParent?.ID ?? monitorParent?.id ?? 0,
        parentPath: firstMonitorChild?.parentPath ?? '/monitor',
        path: '/monitor/inspection/reports',
        component: 'monitor/InspectionReport',
        icon: 'DocumentChecked',
        sort: 1.6,
        visible: 1,
        status: 1,
      })
    }
  }

  if (!hasInstantProbe) {
    const monitorParent = normalized.find(menu => menu.path === '/monitor')
    const anchor = probeAnchor || normalized.find(menu => menu.path === '/monitor/probe-tasks')
    if (monitorParent || anchor) {
      normalized.push({
        ID: 'monitor_instant_probe',
        id: 'monitor_instant_probe',
        name: '即时拨测',
        code: 'monitor_instant_probe',
        type: 2,
        parentId: anchor?.parentId ?? monitorParent?.ID ?? monitorParent?.id ?? 0,
        parentPath: anchor?.parentPath ?? '/monitor',
        path: '/monitor/instant-probe',
        component: 'monitor/InstantProbe',
        icon: 'VideoPlay',
        sort: (anchor?.sort || 4) + 0.1,
        visible: 1,
        status: 1,
      })
    }
  }

  return normalized
}

const hiddenMenuPaths = new Set([
  '/aiops',
  '/aiops/reports',
  '/service-operations',
  '/applications',
  '/applications/services',
  '/applications/topology',
  '/applications/observability',
  '/applications/dependencies',
  '/changes',
  '/changes/events',
  '/changes/sources',
  '/changes/webhooks',
  '/incidents',
  '/incidents/active',
  '/incidents/history',
  '/incidents/reviews',
  '/incidents/actions',
  '/runbooks',
  '/runbooks/list',
  '/runbooks/executions',
  '/runbooks/commands',
  '/health-checks',
  '/health-checks/hosts',
  '/health-checks/kubernetes',
  '/health-checks/capacity',
  '/health-checks/backups'
])

const hiddenMenuCodes = new Set([
  'aiops',
  'aiops-assistant',
  'aiops-diagnosis',
  'aiops-logs',
  'aiops-alerts',
  'aiops-sessions',
  'aiops-settings',
  'aiops-reports',
  'aiops-knowledge',
  'aiops-tasks',
  'aiops-risks',
  'aiops-remediation',
  'aiops-feedbacks',
  'service-operations',
  'applications',
  'application-services',
  'application-topology',
  'application-observability',
  'application-dependencies',
  'changes',
  'change-events',
  'change-sources',
  'change-webhooks',
  'incidents',
  'incident-active',
  'incident-history',
  'incident-reviews',
  'incident-actions',
  'runbooks',
  'runbook-list',
  'runbook-executions',
  'runbook-commands',
  'health-checks',
  'health-hosts',
  'health-kubernetes',
  'health-capacity',
  'health-backups'
])

const shouldHideMenuEntry = (menu: any) => {
  const path = String(menu?.path || '')
  const code = String(menu?.code || '')
  return hiddenMenuPaths.has(path) || path.startsWith('/aiops/') || hiddenMenuCodes.has(code)
}

const buildMenuTree = (menus: any[]) => {
  const filteredMenus = menus.filter(menu => {
    return menu.visible === undefined || menu.visible === 1
  })

  const uniqueMenus: any[] = []
  const seenSignatures = new Set<string>()

  for (const menu of filteredMenus) {
    let parentKey = 'root'
    if (menu.parentId !== undefined && menu.parentId !== 0) {
      parentKey = `parent_${menu.parentId}`
    } else if (menu.parentPath !== undefined && menu.parentPath !== '' && menu.parentPath !== '/') {
      parentKey = menu.parentPath
    }

    const signature = `${menu.name}_${parentKey}`
    if (seenSignatures.has(signature)) {
      continue
    }
    seenSignatures.add(signature)
    uniqueMenus.push(menu)
  }

  const menuMap = new Map()
  const pathToMenuMap = new Map()

  uniqueMenus.forEach(menu => {
    const menuId = menu.ID || menu.id || menu.path
    if (!menuId) return

    const { children, ...menuWithoutChildren } = menu
    menuMap.set(menuId, menuWithoutChildren)

    if (menu.path && menu.path.startsWith('/')) {
      pathToMenuMap.set(menu.path, menuWithoutChildren)
    }
  })

  const tree: any[] = []

  filteredMenus.forEach(menu => {
    const menuId = menu.ID || menu.id || menu.path
    const menuItem = menuMap.get(menuId)
    if (!menuItem) return

    let parentId = null
    if (menu.parentPath !== undefined) {
      parentId = menu.parentPath || null
    } else if (menu.parentId !== undefined) {
      parentId = menu.parentId === 0 ? null : menu.parentId
    }

    if (parentId && menuMap.has(parentId)) {
      const parent = menuMap.get(parentId)
      if (!parent.children) parent.children = []
      parent.children.push(menuItem)
    } else if (parentId && pathToMenuMap.has(parentId)) {
      const parent = pathToMenuMap.get(parentId)
      if (!parent.children) parent.children = []
      parent.children.push(menuItem)
    } else {
      tree.push(menuItem)
    }
  })

  const sortMenus = (menus: any[]) => {
    menus.sort((a, b) => (a.sort || 0) - (b.sort || 0))
    menus.forEach(menu => {
      if (menu.children && menu.children.length > 0) {
        sortMenus(menu.children)
      }
    })
  }

  sortMenus(tree)

  const cleanEmptyChildren = (nodes: any[]) => {
    for (let i = 0; i < nodes.length; i++) {
      const node = nodes[i]
      if (Array.isArray(node.children) && node.children.length === 0) {
        delete node.children
        node.hasChildren = false
      } else if (Array.isArray(node.children) && node.children.length > 0) {
        node.hasChildren = true
        cleanEmptyChildren(node.children)
      } else if (node.children) {
        delete node.children
        node.hasChildren = false
      } else {
        node.hasChildren = false
      }
    }
  }

  cleanEmptyChildren(tree)
  normalizeMonitorMenuIcons(tree)

  return tree
}

const flattenMenus = (menus: any[], result: any[] = []) => {
  menus.forEach(menu => {
    const { children, ...menuWithoutChildren } = menu
    result.push(menuWithoutChildren)
    if (children && children.length > 0) {
      flattenMenus(children, result)
    }
  })
  return result
}

const prepareMenuList = (menus: any[]) => {
  const flatMenus = normalizeMonitorMenuEntries(flattenMenus(menus).filter(menu => !shouldHideMenuEntry(menu)))
  return buildMenuTree(flatMenus)
}

const getMenuCacheKey = () => {
  return getMenuCacheUsername(userStore.userInfo)
}

const restoreCachedMenu = () => {
  const cachedMenus = readUserMenuCache(getMenuCacheKey())
  if (Array.isArray(cachedMenus) && cachedMenus.length > 0) {
    menuList.value = prepareMenuList(cachedMenus)
    hasNoPermission.value = false
  }
}

const saveMenuCache = (menus: any[]) => {
  writeUserMenuCache(getMenuCacheKey(), menus)
}

const loadMenu = async () => {
  try {
    const systemMenus = await getUserMenu() || []
    const nextMenuList = prepareMenuList(systemMenus)
    menuList.value = nextMenuList
    saveMenuCache(systemMenus)

    const roles = userStore.userInfo?.roles || []
    const isSuperAdmin = roles.some((r: any) => r.code === 'admin')
    if (!isSuperAdmin && menuList.value.length === 0) {
      hasNoPermission.value = true
    } else {
      hasNoPermission.value = false
    }
  } catch (error) {
    ElMessage.error('加载菜单失败')
  }
}

// Structured breadcrumb segments from menu tree
const findMenuAncestors = (nodes: any[], targetPath: string, trail: string[] = []): string[] | null => {
  for (const node of nodes) {
    if (node.path === targetPath) {
      return trail
    }
    if (Array.isArray(node.children) && node.children.length > 0) {
      const found = findMenuAncestors(node.children, targetPath, [...trail, node.name])
      if (found) return found
    }
  }
  return null
}

const breadcrumbSegments = computed(() => {
  const target = (route.meta?.activeMenu as string) || route.path
  if (target === '/dashboard') return []
  return findMenuAncestors(menuList.value, target) || []
})

// Dynamic Command Palette entries from menuList
const commandItems = computed<CommandItem[]>(() => {
  const items: CommandItem[] = [
    {
      id: 'cmd-dashboard',
      title: '工作台概览',
      subtitle: '全局资产、集群与告警监控大盘',
      path: '/dashboard',
      group: '常用入口',
      icon: LayoutDashboard,
      keywords: 'home overview 首页 总览'
    },
    {
      id: 'cmd-k8s-overview',
      title: 'Kubernetes 集群总览',
      subtitle: '3D 空间拓扑、算力水位与 Pod 快速排障',
      path: '/kubernetes/overview',
      group: '容器管理',
      icon: LayoutDashboard,
      keywords: 'k8s kubernetes overview 集群总览'
    },
    {
      id: 'cmd-k8s-events',
      title: 'Kubernetes 事件中心',
      subtitle: '集群 Normal / Warning 事件时间线追踪',
      path: '/kubernetes/events',
      group: '容器管理',
      icon: Bell,
      keywords: 'k8s events 事件中心'
    },
    {
      id: 'cmd-k8s-topology',
      title: 'Kubernetes 集群拓扑',
      subtitle: 'Control Plane → Node → Workload → Pod 全景关系',
      path: '/kubernetes/topology',
      group: '容器管理',
      icon: LayoutDashboard,
      keywords: 'k8s topology 集群拓扑'
    },
    {
      id: 'cmd-profile',
      title: '个人信息',
      subtitle: '账号资料与安全设置',
      path: '/profile',
      group: '账户设置',
      icon: UserLucide,
      keywords: 'profile account 个人 密码'
    }
  ]

  const walk = (nodes: any[], groupName: string) => {
    nodes.forEach(node => {
      if (node.status === 0) return
      if (Array.isArray(node.children) && node.children.length > 0) {
        walk(node.children, node.name || groupName)
      } else if (node.path && node.path.startsWith('/') && node.path !== '/dashboard') {
        items.push({
          id: `cmd-${node.path}`,
          title: node.name,
          subtitle: groupName !== '功能导航' ? groupName : undefined,
          path: node.path,
          group: groupName || '功能导航',
          keywords: `${node.code || ''} ${node.path}`
        })
      }
    })
  }

  walk(menuList.value, '功能导航')
  return items
})

const handleCommandSelect = (item: CommandItem) => {
  router.push(item.path)
}

// Workspace tabs management
const isTabActive = (path: string) => {
  return route.path === path
}

const syncVisitedTabs = () => {
  if (hideSidebar.value || route.path === '/login' || route.path.startsWith('/mfa/')) return
  const title = (route.meta?.title as string) || ''
  if (!title || route.path === '/dashboard') return
  const exists = visitedTabs.value.some(t => t.path === route.path)
  if (!exists) {
    visitedTabs.value.push({ path: route.path, title })
    if (visitedTabs.value.length > 10) {
      // 保留固定首页与最近的标签
      const firstRemovable = visitedTabs.value.findIndex(t => !t.affix && t.path !== route.path)
      if (firstRemovable > -1) {
        visitedTabs.value.splice(firstRemovable, 1)
      }
    }
  }
}

watch(
  () => route.path,
  () => {
    syncVisitedTabs()
  },
  { immediate: true }
)

const closeTab = (path: string) => {
  const idx = visitedTabs.value.findIndex(t => t.path === path)
  const tab = visitedTabs.value[idx]
  if (!tab || tab.affix) return
  const wasActive = route.path === path
  visitedTabs.value.splice(idx, 1)
  if (wasActive) {
    const fallback = visitedTabs.value[idx] || visitedTabs.value[idx - 1] || visitedTabs.value[0]
    if (fallback) {
      router.push(fallback.path)
    }
  }
}

const closeOtherTabs = () => {
  visitedTabs.value = visitedTabs.value.filter(t => t.affix || t.path === route.path)
}

const handleUserCommand = (command: string) => {
  if (command === 'logout') {
    handleLogout()
  } else if (command === 'profile') {
    router.push('/profile')
  }
}

const handleLogout = async () => {
  await userStore.logout()
  if (userStore.isLogin) return
  const { clearMFAFlag } = await import('@/router')
  clearMFAFlag()
  await router.replace('/login')
}

onMounted(async () => {
  restoreCachedMenu()

  if (!systemStore.loaded) {
    systemStore.loadFullConfig().catch(() => {})
  }

  const profilePromise = !userStore.userInfo
    ? userStore.getProfile().catch(() => null)
    : Promise.resolve(userStore.userInfo)

  loadMenu()

  if (!userStore.userInfo) {
    profilePromise.then(() => loadMenu())
  }

  const handlePluginChange = () => {
    loadMenu()
  }

  window.removeEventListener('plugins-changed', handlePluginChange)
  window.addEventListener('plugins-changed', handlePluginChange)
  document.addEventListener('fullscreenchange', syncFullscreenState)

  onUnmounted(() => {
    window.removeEventListener('plugins-changed', handlePluginChange)
    document.removeEventListener('fullscreenchange', syncFullscreenState)
  })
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

.stratos-menu {
  border-right: none !important;
  background-color: transparent !important;
  width: 100% !important;
}

.stratos-menu :deep(.el-menu) {
  background-color: transparent !important;
  border-right: none !important;
}

.stratos-menu :deep(.el-menu-item),
.stratos-menu :deep(.el-sub-menu__title) {
  height: 34px !important;
  line-height: 34px !important;
  margin: 2px 8px !important;
  padding-left: 10px !important;
  padding-right: 10px !important;
  border-radius: 6px !important;
  font-size: 13px !important;
  font-weight: 500;
  color: #52525B !important;
  background-color: transparent !important;
  position: relative;
  transition: background-color 0.12s ease, color 0.12s ease !important;
}

.stratos-menu.el-menu--collapse :deep(.el-menu-item),
.stratos-menu.el-menu--collapse :deep(.el-sub-menu__title) {
  margin: 3px 8px !important;
  padding: 0 !important;
  justify-content: center;
}

.stratos-menu :deep(.el-menu-item:hover),
.stratos-menu :deep(.el-sub-menu__title:hover) {
  background-color: #E4E4E7 !important;
  color: #18181B !important;
}

.stratos-menu :deep(.el-menu-item.is-active) {
  background-color: #E4E4E7 !important;
  color: #18181B !important;
  font-weight: 600;
}

.stratos-menu :deep(.el-menu-item.is-active)::before {
  content: "";
  position: absolute;
  left: 0;
  top: 6px;
  bottom: 6px;
  width: 2px;
  background-color: #18181B;
  border-radius: 2px;
}

.stratos-menu :deep(.el-sub-menu.is-active > .el-sub-menu__title) {
  color: #18181B !important;
  font-weight: 600;
}

.stratos-menu :deep(.el-menu-item .el-icon),
.stratos-menu :deep(.el-sub-menu__title .el-icon) {
  font-size: 15px !important;
  margin-right: 8px !important;
  color: #71717A;
  transition: color 0.12s ease;
}

.stratos-menu.el-menu--collapse :deep(.el-menu-item .el-icon),
.stratos-menu.el-menu--collapse :deep(.el-sub-menu__title .el-icon) {
  margin-right: 0 !important;
}

.stratos-menu :deep(.el-menu-item.is-active .el-icon) {
  color: #18181B !important;
}

.stratos-menu :deep(.el-menu--inline) {
  position: relative;
  margin-left: 18px;
  padding-left: 6px;
  border-left: 1px solid #E4E4E7;
}

.stratos-menu :deep(.el-menu--inline .el-menu-item) {
  height: 31px !important;
  line-height: 31px !important;
  margin: 1px 8px 1px 4px !important;
  padding-left: 10px !important;
  font-size: 12.5px !important;
}

.stratos-menu :deep(.nested-sub-menu > .el-sub-menu__title) {
  height: 31px !important;
  line-height: 31px !important;
  margin: 1px 8px 1px 4px !important;
  padding-left: 10px !important;
  font-size: 12.5px !important;
}

.stratos-menu :deep(.nested-sub-menu .el-menu--inline) {
  margin-left: 14px;
}

.stratos-menu :deep(.el-sub-menu__icon-arrow) {
  color: #94A3B8;
  font-size: 12px;
}

.stratos-menu :deep(.menu-disabled) {
  opacity: 0.4 !important;
  cursor: not-allowed !important;
}

.stratos-menu :deep(.menu-disabled.el-menu-item),
.stratos-menu :deep(.menu-disabled.el-sub-menu__title) {
  pointer-events: none !important;
}
</style>
