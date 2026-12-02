<template>
  <Teleport to="body">
    <Transition name="modal-spring">
      <div
        v-if="open"
        class="fixed inset-0 z-3500 flex items-center justify-center p-4 bg-slate-900/35 backdrop-blur-[2px]"
        @mousedown.self="handleClose"
      >
        <div
          class="w-full max-w-[460px] rounded-[14px] border border-slate-200 bg-white shadow-[var(--shadow-xl)] overflow-hidden"
          role="dialog"
          aria-modal="true"
        >
          <div class="px-5 py-4 border-b border-slate-100 flex items-start gap-3">
            <div class="w-9 h-9 rounded-xl bg-rose-50 border border-rose-200 text-rose-600 flex items-center justify-center shrink-0">
              <AlertTriangle class="w-4.5 h-4.5" />
            </div>
            <div class="min-w-0 flex-1">
              <h3 class="text-[15px] font-semibold text-slate-900 m-0">{{ title }}</h3>
              <p class="mt-1 mb-0 text-xs text-slate-500 leading-relaxed">
                {{ description }}
              </p>
            </div>
          </div>

          <div class="p-5 space-y-3 bg-white">
            <div class="rounded-lg border border-rose-100 bg-rose-50/60 px-3 py-2 text-xs text-rose-900">
              请输入资源名称
              <code class="font-mono font-semibold px-1.5 py-0.5 rounded bg-white border border-rose-200 text-rose-700 mx-1">
                {{ resourceName }}
              </code>
              以确认此危险操作：
            </div>

            <UiInput
              v-model="confirmInput"
              :placeholder="`请输入 ${resourceName}`"
              clearable
              @enter="handleConfirm"
            />

            <p v-if="errorMessage" class="text-xs text-rose-600 m-0">
              {{ errorMessage }}
            </p>
          </div>

          <div class="px-5 py-3.5 border-t border-slate-100 bg-slate-50 flex items-center justify-end gap-2">
            <UiButton variant="outline" size="sm" :disabled="isPending" @click="handleClose">
              取消
            </UiButton>
            <UiButton
              variant="destructive"
              size="sm"
              :loading="isPending"
              :disabled="!isMatched"
              :readonly="readonly"
              @click="handleConfirm"
            >
              <Check v-if="actionStatus === 'success'" class="w-3.5 h-3.5" />
              <span>{{ confirmLabel }}</span>
            </UiButton>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { AlertTriangle, Check } from 'lucide-vue-next'
import type { AsyncActionStatus } from '@/composables/motion'
import UiButton from './UiButton.vue'
import UiInput from './UiInput.vue'

const props = withDefaults(
  defineProps<{
    open: boolean
    title?: string
    description?: string
    resourceName: string
    confirmLabel?: string
    actionStatus?: AsyncActionStatus
    errorMessage?: string
    readonly?: boolean
  }>(),
  {
    title: '确认危险操作',
    description: '此操作不可逆，将立即作用于集群中的目标资源。',
    confirmLabel: '确认执行',
    actionStatus: 'idle',
    errorMessage: '',
    readonly: false
  }
)

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  (e: 'confirm'): void
}>()

const confirmInput = ref('')

const isPending = computed(() => props.actionStatus === 'pending')
const isMatched = computed(() => confirmInput.value.trim() === props.resourceName.trim() && props.resourceName.trim().length > 0)

watch(
  () => props.open,
  (val) => {
    if (val) {
      confirmInput.value = ''
    }
  }
)

const handleClose = () => {
  if (isPending.value) return
  emit('update:open', false)
}

const handleConfirm = () => {
  if (!isMatched.value || isPending.value || props.readonly) return
  emit('confirm')
}
</script>
