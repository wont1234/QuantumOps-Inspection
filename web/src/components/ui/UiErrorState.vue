<template>
  <div class="flex flex-col items-center justify-center text-center py-12 px-6 bg-white rounded-xl border border-rose-200/80">
    <div
      class="w-11 h-11 rounded-xl border flex items-center justify-center mb-3"
      :class="iconStyleClass"
    >
      <component :is="iconComponent" class="w-5 h-5" />
    </div>

    <h3 class="text-sm font-semibold text-slate-900 m-0">
      {{ title || meta.title }}
    </h3>
    <p class="mt-1 mb-0 text-xs text-slate-500 max-w-md leading-relaxed">
      {{ message || meta.description }}
    </p>

    <div class="mt-4 flex items-center gap-2">
      <UiButton variant="outline" size="sm" @click="$emit('retry')">
        <RefreshCw class="w-3.5 h-3.5" />
        <span>重新加载</span>
      </UiButton>
      <slot name="action" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, type Component } from 'vue'
import {
  AlertTriangle,
  FileWarning,
  Lock,
  RefreshCw,
  ServerOff,
  WifiOff
} from 'lucide-vue-next'
import UiButton from './UiButton.vue'
import type { ErrorKind } from '@/components/k8s/types'

const props = withDefaults(
  defineProps<{
    kind?: ErrorKind
    title?: string
    message?: string
  }>(),
  {
    kind: 'unknown',
    title: '',
    message: ''
  }
)

defineEmits<{
  (e: 'retry'): void
}>()

const kindMeta: Record<ErrorKind, { title: string; description: string }> = {
  network: {
    title: '网络连接异常',
    description: '无法连接到平台服务端，请检查网络连通性或稍后重试。'
  },
  forbidden: {
    title: '无权限访问该资源 (403)',
    description: '当前账号缺少对应的 Kubernetes RBAC 或平台接口权限，请联系管理员授权。'
  },
  'not-found': {
    title: '目标资源不存在 (404)',
    description: '该资源可能已被删除、重建或迁移至其他命名空间。'
  },
  'cluster-unreachable': {
    title: '目标集群 APIServer 失联',
    description: '集群连接超时或证书已过期，请前往集群管理检查集群健康状态。'
  },
  unknown: {
    title: '数据加载失败',
    description: '请求处理过程中出现异常，请重试或查看服务端日志。'
  }
}

const meta = computed(() => kindMeta[props.kind])

const iconComponent = computed<Component>(() => {
  switch (props.kind) {
    case 'network':
      return WifiOff
    case 'forbidden':
      return Lock
    case 'not-found':
      return FileWarning
    case 'cluster-unreachable':
      return ServerOff
    default:
      return AlertTriangle
  }
})

const iconStyleClass = computed(() => {
  if (props.kind === 'forbidden') return 'bg-amber-50 border-amber-200 text-amber-600'
  if (props.kind === 'not-found') return 'bg-slate-50 border-slate-200 text-slate-600'
  return 'bg-rose-50 border-rose-200 text-rose-600'
})
</script>
