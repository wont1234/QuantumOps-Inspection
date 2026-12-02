<template>
  <div ref="rootRef" class="relative inline-block w-full">
    <button
      type="button"
      :disabled="disabled"
      class="w-full h-9 px-3 rounded-lg border border-slate-200 bg-white hover:border-slate-300 text-left flex items-center justify-between gap-2 text-[13.5px] transition-all cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
      :class="open && 'border-blue-600 ring-3 ring-blue-600/12'"
      @click="toggleOpen"
    >
      <span class="truncate" :class="selectedOption ? 'text-slate-900 font-medium' : 'text-slate-400'">
        {{ selectedOption ? selectedOption.label : placeholder }}
      </span>
      <ChevronDown
        class="w-4 h-4 text-slate-400 shrink-0 transition-transform duration-150"
        :class="open && 'rotate-180'"
      />
    </button>

    <Transition name="modal-spring">
      <div
        v-if="open"
        class="absolute left-0 right-0 mt-1.5 z-50 rounded-xl border border-slate-200 bg-white shadow-[var(--shadow-lg)] overflow-hidden"
      >
        <div v-if="searchable" class="p-2 border-b border-slate-100">
          <div class="flex items-center gap-1.5 rounded-lg bg-slate-50 border border-slate-200/80 px-2.5 h-8">
            <Search class="w-3.5 h-3.5 text-slate-400 shrink-0" />
            <input
              v-model="keyword"
              type="text"
              placeholder="搜索选项..."
              class="w-full bg-transparent text-xs text-slate-900 placeholder:text-slate-400 outline-none border-none"
            />
          </div>
        </div>

        <div class="max-h-60 overflow-y-auto p-1.5 space-y-0.5">
          <button
            v-for="opt in filteredOptions"
            :key="String(opt.value)"
            type="button"
            :disabled="opt.disabled"
            class="w-full flex items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-[13px] transition-colors cursor-pointer disabled:opacity-45 disabled:cursor-not-allowed border-0"
            :class="
              opt.value === modelValue
                ? 'bg-blue-50 text-blue-700 font-medium'
                : 'bg-transparent text-slate-700 hover:bg-slate-50'
            "
            @click="selectOption(opt)"
          >
            <div class="min-w-0">
              <div class="truncate">{{ opt.label }}</div>
              <div v-if="opt.description" class="text-[11px] text-slate-400 truncate">
                {{ opt.description }}
              </div>
            </div>
            <Check v-if="opt.value === modelValue" class="w-3.5 h-3.5 text-blue-600 shrink-0" />
          </button>

          <div v-if="filteredOptions.length === 0" class="py-5 text-center text-xs text-slate-400">
            暂无匹配项
          </div>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts" generic="T extends string | number">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Check, ChevronDown, Search } from 'lucide-vue-next'

export interface UiSelectOption<V = string | number> {
  label: string
  value: V
  description?: string
  disabled?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue: T | null
    options: UiSelectOption<T>[]
    placeholder?: string
    searchable?: boolean
    disabled?: boolean
  }>(),
  {
    placeholder: '请选择',
    searchable: false,
    disabled: false
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: T): void
  (e: 'change', value: T): void
}>()

const rootRef = ref<HTMLElement>()
const open = ref(false)
const keyword = ref('')

const selectedOption = computed(() =>
  props.options.find((item) => item.value === props.modelValue)
)

const filteredOptions = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return props.options
  return props.options.filter(
    (item) =>
      item.label.toLowerCase().includes(q) ||
      (item.description && item.description.toLowerCase().includes(q))
  )
})

const toggleOpen = () => {
  if (props.disabled) return
  open.value = !open.value
  if (open.value) keyword.value = ''
}

const selectOption = (opt: UiSelectOption<T>) => {
  if (opt.disabled) return
  emit('update:modelValue', opt.value)
  emit('change', opt.value)
  open.value = false
}

const handleClickOutside = (event: MouseEvent) => {
  if (rootRef.value && !rootRef.value.contains(event.target as Node)) {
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
