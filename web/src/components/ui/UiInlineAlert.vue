<template>
  <div
    v-if="!dismissed"
    class="flex items-start justify-between gap-3 rounded-xl border px-4 py-3 text-xs"
    :class="containerClass"
    role="alert"
  >
    <div class="flex items-start gap-2.5 min-w-0">
      <component :is="iconComponent" class="w-4 h-4 shrink-0 mt-0.5" />
      <div class="min-w-0">
        <div v-if="title" class="font-semibold leading-snug">{{ title }}</div>
        <div v-if="description" class="opacity-90 mt-0.5 leading-relaxed">{{ description }}</div>
        <slot />
      </div>
    </div>

    <div class="flex items-center gap-2 shrink-0">
      <slot name="action" />
      <button
        v-if="dismissible"
        type="button"
        class="p-0.5 rounded hover:bg-black/5 cursor-pointer border-0 bg-transparent text-current opacity-70 hover:opacity-100"
        title="关闭提示"
        @click="dismissed = true"
      >
        <X class="w-3.5 h-3.5" />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, type Component } from 'vue'
import { AlertCircle, AlertTriangle, CheckCircle2, Info, X } from 'lucide-vue-next'

type AlertVariant = 'info' | 'warning' | 'danger' | 'success'

const props = withDefaults(
  defineProps<{
    variant?: AlertVariant
    title?: string
    description?: string
    dismissible?: boolean
  }>(),
  {
    variant: 'info',
    title: '',
    description: '',
    dismissible: false
  }
)

const dismissed = ref(false)

const styleMap: Record<AlertVariant, string> = {
  info: 'bg-sky-50 border-sky-200 text-sky-900',
  warning: 'bg-amber-50 border-amber-200 text-amber-900',
  danger: 'bg-rose-50 border-rose-200 text-rose-900',
  success: 'bg-emerald-50 border-emerald-200 text-emerald-900'
}

const iconMap: Record<AlertVariant, Component> = {
  info: Info,
  warning: AlertTriangle,
  danger: AlertCircle,
  success: CheckCircle2
}

const containerClass = computed(() => styleMap[props.variant])
const iconComponent = computed(() => iconMap[props.variant])
</script>
