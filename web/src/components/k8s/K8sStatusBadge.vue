<template>
  <UiBadge
    :variant="resolved.variant"
    :dot="resolved.dot"
    :pulse="resolved.pulse"
    :spinning="resolved.spinning"
  >
    {{ status || 'Unknown' }}
  </UiBadge>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import UiBadge from '@/components/ui/UiBadge.vue'

const props = withDefaults(
  defineProps<{
    status?: string
    pulse?: boolean
  }>(),
  {
    status: '',
    pulse: false
  }
)

type BadgeTone = 'neutral' | 'primary' | 'success' | 'warning' | 'danger' | 'info'

interface StatusStyle {
  variant: BadgeTone
  dot: boolean
  pulse: boolean
  spinning: boolean
}

const resolved = computed<StatusStyle>(() => {
  const s = String(props.status || '').trim().toLowerCase()

  if (s === 'running' || s === 'ready' || s === 'active' || s === 'healthy') {
    return { variant: 'success', dot: true, pulse: props.pulse, spinning: false }
  }
  if (
    s === 'pending' ||
    s === 'containercreating' ||
    s === 'podinitializing' ||
    s.startsWith('init') ||
    s === 'schedulingdisabled'
  ) {
    return { variant: 'warning', dot: true, pulse: false, spinning: false }
  }
  if (s === 'succeeded' || s === 'completed') {
    return { variant: 'info', dot: true, pulse: false, spinning: false }
  }
  if (
    s === 'failed' ||
    s === 'crashloopbackoff' ||
    s === 'oomkilled' ||
    s === 'imagepullbackoff' ||
    s === 'errimagepull' ||
    s === 'error' ||
    s === 'notready'
  ) {
    return { variant: 'danger', dot: true, pulse: false, spinning: false }
  }
  if (s === 'terminating') {
    return { variant: 'neutral', dot: false, pulse: false, spinning: true }
  }
  return { variant: 'neutral', dot: true, pulse: false, spinning: false }
})
</script>
