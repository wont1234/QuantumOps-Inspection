<template>
  <div :class="isWorkbenchShell ? 'h-screen w-full flex flex-col overflow-hidden bg-[#FAFAFA]' : 'space-y-4'">
    <!-- Crisp Hairline Sub-Navigation Bar (solid white, 2px indicator) -->
    <nav
      :class="
        isWorkbenchShell
          ? 'bg-white border-b border-zinc-200 px-2.5 h-10 flex items-center gap-1 overflow-x-auto no-scrollbar shrink-0'
          : 'bg-white border border-zinc-200 rounded-[6px] px-2.5 h-10 flex items-center gap-1 overflow-x-auto no-scrollbar'
      "
      aria-label="Kubernetes 模块导航"
    >
      <router-link
        v-for="item in navItems"
        :key="item.path"
        :to="item.path"
        class="relative inline-flex items-center gap-1.5 h-full px-2.5 text-xs font-medium whitespace-nowrap transition-colors border-b-2"
        :class="
          isNavActive(item.path)
            ? 'text-zinc-900 font-semibold border-zinc-900'
            : 'text-zinc-500 border-transparent hover:text-zinc-900'
        "
      >
        <component :is="item.icon" class="w-3.5 h-3.5 shrink-0" />
        <span>{{ item.label }}</span>
      </router-link>
    </nav>

    <div :class="isWorkbenchShell ? 'flex-1 min-h-0 overflow-hidden' : ''">
      <router-view v-slot="{ Component }">
        <Transition name="route-fade" mode="out-in">
          <component :is="Component" />
        </Transition>
      </router-view>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import {
  Activity,
  Boxes,
  Cpu,
  GitFork,
  Layers,
  Radar,
  Server,
  ShieldCheck
} from 'lucide-vue-next'

const route = useRoute()
const isWorkbenchShell = computed(() => route.meta?.workbenchShell === true)

const navItems = [
  { label: 'Workbench 总览', path: '/kubernetes/overview', icon: Activity },
  { label: '集群管理', path: '/kubernetes/clusters', icon: Server },
  { label: '节点管理', path: '/kubernetes/nodes', icon: Cpu },
  { label: '工作负载', path: '/kubernetes/workloads', icon: Boxes },
  { label: '命名空间', path: '/kubernetes/namespaces', icon: Layers },
  { label: '事件中心', path: '/kubernetes/events', icon: Radar },
  { label: '集群拓扑', path: '/kubernetes/topology', icon: GitFork },
  { label: '集群巡检', path: '/kubernetes/cluster-inspection', icon: ShieldCheck }
]

const isNavActive = (path: string) => {
  if (route.path === path) return true
  if (path === '/kubernetes/clusters' && route.path.startsWith('/kubernetes/clusters/') && !route.path.includes('/nodes/') && !route.path.includes('/pods/')) {
    return true
  }
  if (path === '/kubernetes/nodes' && route.path.includes('/nodes/')) {
    return true
  }
  if (path === '/kubernetes/workloads' && route.path.includes('/pods/')) {
    return true
  }
  return false
}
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
