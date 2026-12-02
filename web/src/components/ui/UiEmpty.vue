<template>
  <div class="flex flex-col items-center justify-center text-center py-12 px-6 bg-white rounded-xl border border-dashed border-slate-200">
    <div class="w-11 h-11 rounded-xl bg-slate-50 border border-slate-200/80 text-slate-400 flex items-center justify-center mb-3">
      <FilterX v-if="mode === 'filtered'" class="w-5 h-5" />
      <Inbox v-else class="w-5 h-5" />
    </div>

    <h3 class="text-sm font-semibold text-slate-800 m-0">
      {{ resolvedTitle }}
    </h3>
    <p class="mt-1 mb-0 text-xs text-slate-500 max-w-sm leading-relaxed">
      {{ resolvedDescription }}
    </p>

    <div class="mt-4 flex items-center gap-2">
      <UiButton
        v-if="mode === 'filtered'"
        variant="outline"
        size="sm"
        @click="$emit('clear-filters')"
      >
        清除筛选条件
      </UiButton>
      <slot name="action" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { FilterX, Inbox } from 'lucide-vue-next'
import UiButton from './UiButton.vue'

const props = withDefaults(
  defineProps<{
    mode?: 'empty' | 'filtered'
    title?: string
    description?: string
  }>(),
  {
    mode: 'empty',
    title: '',
    description: ''
  }
)

defineEmits<{
  (e: 'clear-filters'): void
}>()

const resolvedTitle = computed(() => {
  if (props.title) return props.title
  return props.mode === 'filtered' ? '未找到匹配的资源' : '当前暂无资源'
})

const resolvedDescription = computed(() => {
  if (props.description) return props.description
  return props.mode === 'filtered'
    ? '当前搜索关键词或筛选条件没有命中结果，您可以尝试调整条件。'
    : '该命名空间或集群下暂无对应数据记录。'
})
</script>
