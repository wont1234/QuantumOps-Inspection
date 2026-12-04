<template>
  <aside
    class="w-12 shrink-0 h-full bg-[#F4F4F5] border-r border-zinc-200 flex flex-col items-center justify-between py-2 select-none"
    aria-label="Kubernetes Workbench Activity Bar"
  >
    <div class="flex flex-col items-center gap-1.5 w-full">
      <!-- Return to Platform Home -->
      <UiTooltip content="返回平台工作台 (/dashboard)" placement="right">
        <button
          type="button"
          class="w-8 h-8 rounded-[6px] inline-flex items-center justify-center hover:bg-zinc-200/80 transition-colors cursor-pointer border-0 bg-transparent mb-1"
          aria-label="返回平台工作台"
          @click="$emit('go-home')"
        >
          <BrandLogo collapsed size="sm" />
        </button>
      </UiTooltip>

      <div class="w-6 h-px bg-zinc-200 mb-1" />

      <UiTooltip
        v-for="item in topItems"
        :key="item.key"
        :content="item.label"
        placement="right"
      >
        <button
          type="button"
          class="relative w-full h-10 flex items-center justify-center transition-colors cursor-pointer border-0 bg-transparent"
          :class="
            activeSection === item.key
              ? 'text-zinc-900 bg-zinc-200/75'
              : 'text-zinc-500 hover:text-zinc-900 hover:bg-zinc-200/45'
          "
          :aria-label="item.label"
          :aria-pressed="activeSection === item.key"
          @click="$emit('select', item.key)"
        >
          <span
            v-if="activeSection === item.key"
            class="absolute left-0 top-1.5 bottom-1.5 w-[2px] bg-zinc-900 rounded-r"
          />
          <component :is="item.icon" class="w-[18px] h-[18px] stroke-[1.75]" />
          <span
            v-if="item.key === 'events' && problemCount > 0"
            class="absolute top-1.5 right-2 min-w-[14px] h-3.5 px-1 rounded-full bg-amber-500 text-white text-[9px] font-semibold leading-3.5 text-center tabular-nums"
          >
            {{ problemCount > 99 ? '99+' : problemCount }}
          </span>
        </button>
      </UiTooltip>
    </div>

    <!-- Bottom Controls -->
    <div class="flex flex-col items-center gap-1 w-full">
      <UiTooltip content="全局命令面板 (Ctrl+K)" placement="right">
        <button
          type="button"
          class="w-full h-9 flex items-center justify-center text-zinc-500 hover:text-zinc-900 hover:bg-zinc-200/45 transition-colors cursor-pointer border-0 bg-transparent"
          aria-label="打开命令面板"
          @click="$emit('open-command')"
        >
          <Search class="w-[17px] h-[17px] stroke-[1.75]" />
        </button>
      </UiTooltip>

      <UiTooltip content="工作台布局与设置" placement="right">
        <button
          type="button"
          class="relative w-full h-10 flex items-center justify-center transition-colors cursor-pointer border-0 bg-transparent"
          :class="
            activeSection === 'settings'
              ? 'text-zinc-900 bg-zinc-200/75'
              : 'text-zinc-500 hover:text-zinc-900 hover:bg-zinc-200/45'
          "
          aria-label="工作台设置"
          @click="$emit('select', 'settings')"
        >
          <span
            v-if="activeSection === 'settings'"
            class="absolute left-0 top-1.5 bottom-1.5 w-[2px] bg-zinc-900 rounded-r"
          />
          <Settings class="w-[18px] h-[18px] stroke-[1.75]" />
        </button>
      </UiTooltip>
    </div>
  </aside>
</template>

<script setup lang="ts">
import type { Component } from 'vue'
import {
  Activity,
  FolderTree,
  LayoutGrid,
  ScrollText,
  Search,
  Settings,
  Terminal
} from 'lucide-vue-next'
import BrandLogo from '@/components/brand/BrandLogo.vue'
import UiTooltip from '@/components/ui/UiTooltip.vue'
import type { ActivitySection } from './types'

defineProps<{
  activeSection: ActivitySection
  problemCount: number
}>()

defineEmits<{
  (e: 'select', section: ActivitySection): void
  (e: 'open-command'): void
  (e: 'go-home'): void
}>()

const topItems: { key: ActivitySection; label: string; icon: Component }[] = [
  { key: 'overview', label: '集群总览', icon: LayoutGrid },
  { key: 'resources', label: '资源导航树 (Ctrl+B)', icon: FolderTree },
  { key: 'logs', label: '日志面板', icon: ScrollText },
  { key: 'terminal', label: '容器终端', icon: Terminal },
  { key: 'events', label: '事件与诊断 (Ctrl+J)', icon: Activity }
]
</script>
