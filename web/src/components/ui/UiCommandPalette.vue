<template>
  <Teleport to="body">
    <Transition name="cmd-fade">
      <div
        v-if="open"
        class="fixed inset-0 z-3000 flex items-start justify-center pt-[12vh] px-4 bg-slate-900/30 backdrop-blur-[2px]"
        @mousedown.self="close"
      >
        <div
          class="mat-glass w-full max-w-[580px] overflow-hidden rounded-2xl shadow-[var(--shadow-xl)]"
          role="dialog"
          aria-modal="true"
          aria-label="全局快捷命令面板"
        >
          <!-- Search input -->
          <div class="flex items-center gap-3 border-b border-slate-100 px-4 py-3">
            <Search class="w-4 h-4 text-slate-400 shrink-0" />
            <input
              ref="inputRef"
              v-model="query"
              type="text"
              placeholder="搜索页面、模块或路径..."
              class="w-full bg-transparent text-sm text-slate-900 placeholder:text-slate-400 outline-none border-none"
              @keydown="handleInputKeydown"
            />
            <button
              v-if="query"
              type="button"
              class="text-xs text-slate-400 hover:text-slate-600 px-1.5 py-0.5 rounded bg-slate-100 cursor-pointer"
              @click="query = ''"
            >
              清空
            </button>
            <UiKbd>ESC</UiKbd>
          </div>

          <!-- Results list -->
          <div ref="listRef" class="max-h-[360px] overflow-y-auto p-2">
            <template v-if="flatFiltered.length > 0">
              <div v-for="group in groupedItems" :key="group.name" class="mb-2 last:mb-0">
                <div class="px-2.5 py-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                  {{ group.name }}
                </div>
                <button
                  v-for="item in group.items"
                  :key="item.id"
                  type="button"
                  :data-index="item._index"
                  class="w-full flex items-center justify-between gap-3 rounded-lg px-3 py-2 text-left transition-colors cursor-pointer"
                  :class="
                    item._index === activeIndex
                      ? 'bg-blue-50 text-blue-700'
                      : 'text-slate-700 hover:bg-slate-50'
                  "
                  @mouseenter="activeIndex = item._index"
                  @click="selectItem(item)"
                >
                  <div class="flex items-center gap-2.5 min-w-0">
                    <span
                      class="w-7 h-7 rounded-lg flex items-center justify-center shrink-0 border"
                      :class="
                        item._index === activeIndex
                          ? 'bg-white border-blue-200 text-blue-600'
                          : 'bg-slate-50 border-slate-200/80 text-slate-500'
                      "
                    >
                      <component :is="item.icon || Compass" class="w-3.5 h-3.5" />
                    </span>
                    <div class="min-w-0">
                      <div class="text-[13.5px] font-medium truncate">
                        {{ item.title }}
                      </div>
                      <div v-if="item.subtitle" class="text-[11.5px] text-slate-400 truncate">
                        {{ item.subtitle }}
                      </div>
                    </div>
                  </div>
                  <div class="flex items-center gap-2 shrink-0">
                    <span class="font-mono text-[11px] text-slate-400 hidden sm:inline">
                      {{ item.path }}
                    </span>
                    <CornerDownLeft
                      v-if="item._index === activeIndex"
                      class="w-3.5 h-3.5 text-blue-500"
                    />
                  </div>
                </button>
              </div>
            </template>

            <div v-else class="py-10 text-center">
              <p class="text-sm font-medium text-slate-600 m-0">未找到匹配的菜单或功能</p>
              <p class="text-xs text-slate-400 mt-1 mb-0">试试输入「主机」「集群」「告警」「日志」或路由路径</p>
            </div>
          </div>

          <!-- Footer hints -->
          <div class="flex items-center justify-between border-t border-slate-100 bg-slate-50/70 px-4 py-2 text-[11.5px] text-slate-500">
            <div class="flex items-center gap-3">
              <span class="inline-flex items-center gap-1"><UiKbd>↑</UiKbd><UiKbd>↓</UiKbd> 选择</span>
              <span class="inline-flex items-center gap-1"><UiKbd>Enter</UiKbd> 打开</span>
            </div>
            <span>共 {{ flatFiltered.length }} 项可用入口</span>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Compass, CornerDownLeft, Search } from 'lucide-vue-next'
import UiKbd from './UiKbd.vue'

export interface CommandItem {
  id: string
  title: string
  subtitle?: string
  path: string
  group: string
  icon?: any
  keywords?: string
}

const props = defineProps<{
  open: boolean
  items: CommandItem[]
}>()

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  (e: 'select', item: CommandItem): void
}>()

const query = ref('')
const activeIndex = ref(0)
const inputRef = ref<HTMLInputElement>()
const listRef = ref<HTMLElement>()

const filteredItems = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return props.items.slice(0, 40)
  const matched: CommandItem[] = []
  for (const item of props.items) {
    const haystack = `${item.title} ${item.subtitle || ''} ${item.group} ${item.path} ${item.keywords || ''}`.toLowerCase()
    if (haystack.includes(q)) {
      matched.push(item)
      if (matched.length >= 60) break
    }
  }
  return matched
})

const groupedItems = computed(() => {
  const groups = new Map<string, (CommandItem & { _index: number })[]>()
  filteredItems.value.forEach((item, idx) => {
    const bucket = groups.get(item.group) || []
    bucket.push({ ...item, _index: idx })
    groups.set(item.group, bucket)
  })
  return Array.from(groups.entries()).map(([name, items]) => ({ name, items }))
})

const flatFiltered = computed(() => filteredItems.value)

watch(
  () => props.open,
  async (val) => {
    if (val) {
      query.value = ''
      activeIndex.value = 0
      await nextTick()
      inputRef.value?.focus()
    }
  }
)

watch(query, () => {
  activeIndex.value = 0
})

const close = () => {
  emit('update:open', false)
}

const selectItem = (item: CommandItem) => {
  emit('select', item)
  close()
}

const scrollActiveIntoView = () => {
  nextTick(() => {
    const el = listRef.value?.querySelector(`[data-index="${activeIndex.value}"]`) as HTMLElement | null
    el?.scrollIntoView({ block: 'nearest' })
  })
}

const handleInputKeydown = (e: KeyboardEvent) => {
  const total = flatFiltered.value.length
  if (e.key === 'Escape') {
    e.preventDefault()
    close()
    return
  }
  if (!total) return

  if (e.key === 'ArrowDown') {
    e.preventDefault()
    activeIndex.value = (activeIndex.value + 1) % total
    scrollActiveIntoView()
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    activeIndex.value = (activeIndex.value - 1 + total) % total
    scrollActiveIntoView()
  } else if (e.key === 'Enter') {
    e.preventDefault()
    const target = flatFiltered.value[activeIndex.value]
    if (target) selectItem(target)
  }
}

const handleGlobalKeydown = (e: KeyboardEvent) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    emit('update:open', !props.open)
  } else if (e.key === 'Escape' && props.open) {
    close()
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleGlobalKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleGlobalKeydown)
})
</script>

<style scoped>
.cmd-fade-enter-active,
.cmd-fade-leave-active {
  transition: opacity 0.14s ease;
}
.cmd-fade-enter-from,
.cmd-fade-leave-to {
  opacity: 0;
}
</style>
