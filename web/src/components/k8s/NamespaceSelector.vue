<template>
  <div ref="rootRef" class="relative inline-block min-w-[220px]">
    <button
      type="button"
      class="w-full h-9 px-3 rounded-lg border border-slate-200 bg-white hover:border-slate-300 flex items-center justify-between gap-2 text-left transition-all cursor-pointer"
      :class="open && 'border-blue-600 ring-3 ring-blue-600/12'"
      @click="open = !open"
    >
      <div class="flex items-center gap-1.5 min-w-0">
        <Layers class="w-3.5 h-3.5 text-slate-400 shrink-0" />
        <span class="text-[13.5px] font-medium text-slate-900 truncate">
          {{ displaySummary }}
        </span>
      </div>
      <ChevronDown
        class="w-4 h-4 text-slate-400 shrink-0 transition-transform duration-150"
        :class="open && 'rotate-180'"
      />
    </button>

    <Transition name="modal-spring">
      <div
        v-if="open"
        class="absolute left-0 mt-1.5 w-[290px] z-50 rounded-xl border border-slate-200 bg-white shadow-[var(--shadow-lg)] overflow-hidden"
      >
        <div class="p-2 border-b border-slate-100">
          <div class="flex items-center gap-1.5 rounded-lg bg-slate-50 border border-slate-200/80 px-2.5 h-8">
            <Search class="w-3.5 h-3.5 text-slate-400 shrink-0" />
            <input
              v-model="keyword"
              type="text"
              placeholder="搜索命名空间..."
              class="w-full bg-transparent text-xs text-slate-900 placeholder:text-slate-400 outline-none border-none"
            />
          </div>
        </div>

        <!-- Recent namespaces -->
        <div v-if="recentAvailable.length > 0 && !keyword" class="px-2.5 py-2 border-b border-slate-100 bg-slate-50/60">
          <div class="text-[10.5px] font-semibold text-slate-400 mb-1.5">最近使用</div>
          <div class="flex flex-wrap gap-1">
            <button
              v-for="ns in recentAvailable"
              :key="`recent-${ns}`"
              type="button"
              class="px-2 py-0.5 rounded-md text-[11px] font-medium border cursor-pointer transition-colors"
              :class="
                modelValue.includes(ns)
                  ? 'bg-blue-50 border-blue-200 text-blue-700'
                  : 'bg-white border-slate-200 text-slate-600 hover:border-slate-300'
              "
              @click="toggleNamespace(ns)"
            >
              {{ ns }}
            </button>
          </div>
        </div>

        <div class="max-h-56 overflow-y-auto p-1.5 space-y-0.5">
          <button
            type="button"
            class="w-full flex items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors cursor-pointer border-0"
            :class="modelValue.length === 0 ? 'bg-blue-50 text-blue-700 font-semibold' : 'bg-transparent text-slate-700 hover:bg-slate-50'"
            @click="clearAll"
          >
            <span>全部命名空间</span>
            <Check v-if="modelValue.length === 0" class="w-3.5 h-3.5 text-blue-600" />
          </button>

          <button
            v-for="ns in filteredNamespaces"
            :key="ns.name"
            type="button"
            class="w-full flex items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors cursor-pointer border-0"
            :class="
              modelValue.includes(ns.name)
                ? 'bg-blue-50 text-blue-700 font-medium'
                : 'bg-transparent text-slate-700 hover:bg-slate-50'
            "
            @click="toggleNamespace(ns.name)"
          >
            <span class="truncate font-mono text-[12px]">{{ ns.name }}</span>
            <Check v-if="modelValue.includes(ns.name)" class="w-3.5 h-3.5 text-blue-600 shrink-0" />
          </button>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Check, ChevronDown, Layers, Search } from 'lucide-vue-next'
import type { NamespaceInfo } from '@/api/kubernetes'

const props = withDefaults(
  defineProps<{
    namespaces: NamespaceInfo[]
    modelValue: string[]
    clusterId?: number | null
    multiple?: boolean
  }>(),
  {
    clusterId: null,
    multiple: true
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string[]): void
  (e: 'change', value: string[]): void
}>()

const rootRef = ref<HTMLElement>()
const open = ref(false)
const keyword = ref('')

const storageKey = computed(() => `stratos_recent_ns_${props.clusterId ?? 'global'}`)

function loadRecent(): string[] {
  try {
    const raw = localStorage.getItem(storageKey.value)
    if (!raw) return []
    const parsed: unknown = JSON.parse(raw)
    return Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === 'string') : []
  } catch {
    return []
  }
}

const recentList = ref<string[]>(loadRecent())

const saveRecent = (ns: string) => {
  const next = [ns, ...recentList.value.filter((item) => item !== ns)].slice(0, 4)
  recentList.value = next
  try {
    localStorage.setItem(storageKey.value, JSON.stringify(next))
  } catch {
    // 忽略存储配额限制
  }
}

const recentAvailable = computed(() => {
  const names = new Set(props.namespaces.map((n) => n.name))
  return recentList.value.filter((n) => names.has(n))
})

const filteredNamespaces = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return props.namespaces
  return props.namespaces.filter((ns) => ns.name.toLowerCase().includes(q))
})

const displaySummary = computed(() => {
  if (props.modelValue.length === 0) return '全部命名空间'
  if (props.modelValue.length === 1) return props.modelValue[0]
  return `已选 ${props.modelValue.length} 个命名空间`
})

const clearAll = () => {
  emit('update:modelValue', [])
  emit('change', [])
  open.value = false
}

const toggleNamespace = (name: string) => {
  saveRecent(name)
  if (!props.multiple) {
    emit('update:modelValue', [name])
    emit('change', [name])
    open.value = false
    return
  }

  const next = props.modelValue.includes(name)
    ? props.modelValue.filter((n) => n !== name)
    : [...props.modelValue, name]
  emit('update:modelValue', next)
  emit('change', next)
}

const handleClickOutside = (e: MouseEvent) => {
  if (rootRef.value && !rootRef.value.contains(e.target as Node)) {
    open.value = false
  }
}

onMounted(() => {
  document.addEventListener('mousedown', handleClickOutside)
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', handleClickOutside)
})
</script>
