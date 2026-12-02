<template>
  <div class="space-y-4">
    <!-- Floating Glass Sub-Navigation Bar for Kubernetes Console -->
    <nav
      class="mat-glass rounded-xl px-3 py-2 flex items-center gap-1.5 overflow-x-auto no-scrollbar"
      aria-label="Kubernetes 模块导航"
    >
      <router-link
        v-for="item in navItems"
        :key="item.path"
        :to="item.path"
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium whitespace-nowrap transition-all duration-150"
        :class="
          isNavActive(item.path)
            ? 'bg-blue-600 text-white shadow-[var(--shadow-xs)]'
            : 'text-slate-600 hover:bg-white/80 hover:text-slate-900'
        "
      >
        <component :is="item.icon" class="w-3.5 h-3.5 shrink-0" />
        <span>{{ item.label }}</span>
      </router-link>
    </nav>

    <router-view v-slot="{ Component }">
      <Transition name="route-fade" mode="out-in">
        <component :is="Component" />
      </Transition>
    </router-view>
  </div>
</template>

<script setup lang="ts">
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

const navItems = [
  { label: '集群总览', path: '/kubernetes/overview', icon: Activity },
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
