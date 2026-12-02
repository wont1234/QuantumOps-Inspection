<template>
  <div ref="rootRef" class="relative inline-block min-w-[230px]">
    <button
      type="button"
      :disabled="loading"
      class="w-full h-9 px-3 rounded-lg border border-slate-200 bg-white hover:border-slate-300 flex items-center justify-between gap-2 text-left transition-all cursor-pointer disabled:opacity-60"
      :class="open && 'border-blue-600 ring-3 ring-blue-600/12'"
      @click="open = !open"
    >
      <div class="flex items-center gap-2 min-w-0">
        <span
          class="w-2 h-2 rounded-full shrink-0"
          :class="statusDotClass(selectedCluster?.status)"
        />
        <span class="text-[13.5px] font-medium text-slate-900 truncate">
          {{ selectedLabel }}
        </span>
        <span
          v-if="selectedCluster?.version"
          class="hidden sm:inline-block text-[11px] font-mono text-slate-500 bg-slate-100 px-1.5 py-0.5 rounded shrink-0"
        >
          {{ selectedCluster.version }}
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
        class="absolute left-0 mt-1.5 w-[310px] z-50 rounded-xl border border-slate-200 bg-white shadow-[var(--shadow-lg)] overflow-hidden"
      >
        <div class="px-3 py-2 border-b border-slate-100 flex items-center justify-between">
          <span class="text-xs font-semibold text-slate-500">切换 Kubernetes 集群</span>
          <span class="text-[11px] text-slate-400 tabular-nums">共 {{ clusters.length }} 个</span>
        </div>

        <div class="max-h-64 overflow-y-auto p-1.5 space-y-0.5">
          <button
            v-if="allowAll"
            type="button"
            class="w-full flex items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-xs transition-colors cursor-pointer border-0"
            :class="modelValue === null ? 'bg-blue-50 text-blue-700 font-semibold' : 'bg-transparent text-slate-700 hover:bg-slate-50'"
            @click="selectCluster(null)"
          >
            <span>全部集群聚合视图</span>
            <Check v-if="modelValue === null" class="w-3.5 h-3.5 text-blue-600" />
          </button>

          <button
            v-for="cluster in clusters"
            :key="cluster.id"
            type="button"
            class="w-full flex items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left transition-colors cursor-pointer border-0"
            :class="
              cluster.id === modelValue
                ? 'bg-blue-50 text-blue-700'
                : 'bg-transparent text-slate-700 hover:bg-slate-50'
            "
            @click="selectCluster(cluster.id)"
          >
            <div class="flex items-center gap-2 min-w-0">
              <span class="w-2 h-2 rounded-full shrink-0" :class="statusDotClass(cluster.status)" />
              <div class="min-w-0">
                <div class="text-[13px] font-medium truncate">
                  {{ cluster.alias || cluster.name }}
                </div>
                <div class="text-[11px] text-slate-400 tabular-nums truncate">
                  {{ cluster.version || 'K8s' }} · {{ cluster.nodeCount || 0 }} 节点 · {{ cluster.podCount || 0 }} Pod
                </div>
              </div>
            </div>
            <Check v-if="cluster.id === modelValue" class="w-3.5 h-3.5 text-blue-600 shrink-0" />
          </button>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Check, ChevronDown } from 'lucide-vue-next'
import type { Cluster } from '@/api/kubernetes'

const props = withDefaults(
  defineProps<{
    clusters: Cluster[]
    modelValue: number | null
    loading?: boolean
    allowAll?: boolean
  }>(),
  {
    loading: false,
    allowAll: false
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', id: number | null): void
  (e: 'change', id: number | null): void
}>()

const rootRef = ref<HTMLElement>()
const open = ref(false)

const selectedCluster = computed(() =>
  props.clusters.find((c) => c.id === props.modelValue) || null
)

const selectedLabel = computed(() => {
  if (props.modelValue === null) {
    return props.allowAll ? '全部集群' : '选择集群'
  }
  return selectedCluster.value?.alias || selectedCluster.value?.name || `集群 #${props.modelValue}`
})

const statusDotClass = (status?: number) => {
  if (status === 1) return 'bg-emerald-500'
  if (status === 0 || status === 2) return 'bg-rose-500'
  return 'bg-slate-300'
}

const selectCluster = (id: number | null) => {
  emit('update:modelValue', id)
  emit('change', id)
  open.value = false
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
