<template>
  <div v-if="pairs.length > 0" class="flex flex-wrap items-center gap-1.5">
    <button
      v-for="item in visiblePairs"
      :key="item.pair"
      type="button"
      class="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-slate-50 hover:bg-blue-50 hover:border-blue-200 px-2 py-0.5 text-[11.5px] font-mono text-slate-700 transition-colors cursor-pointer"
      :title="`点击复制 ${item.pair}`"
      @click="handleSelect(item.pair)"
    >
      <span class="text-slate-500">{{ item.key }}=</span>
      <span class="font-medium text-slate-800 max-w-[140px] truncate">{{ item.val }}</span>
    </button>

    <button
      v-if="hiddenCount > 0"
      type="button"
      class="inline-flex items-center rounded-md border border-dashed border-slate-300 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-500 hover:text-blue-600 hover:border-blue-300 cursor-pointer"
      @click="expanded = !expanded"
    >
      {{ expanded ? '收起' : `+${hiddenCount}` }}
    </button>
  </div>
  <span v-else class="text-xs text-slate-400">-</span>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useToast } from '@/composables/useToast'

const props = withDefaults(
  defineProps<{
    labels?: Record<string, string>
    maxVisible?: number
  }>(),
  {
    labels: () => ({}),
    maxVisible: 3
  }
)

const emit = defineEmits<{
  (e: 'select', pair: string): void
}>()

const expanded = ref(false)
const toast = useToast()

const pairs = computed(() =>
  Object.entries(props.labels || {}).map(([key, val]) => ({
    key,
    val,
    pair: `${key}=${val}`
  }))
)

const hiddenCount = computed(() => Math.max(0, pairs.value.length - props.maxVisible))

const visiblePairs = computed(() =>
  expanded.value ? pairs.value : pairs.value.slice(0, props.maxVisible)
)

const handleSelect = async (pair: string) => {
  emit('select', pair)
  try {
    await navigator.clipboard.writeText(pair)
    toast.success('标签已复制', pair)
  } catch {
    // 忽略剪贴板权限受限
  }
}
</script>
