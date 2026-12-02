<template>
  <K8sWorkbenchShell
    initial-mode="pod"
    :initial-cluster-id="clusterId"
    :initial-namespace="namespace"
    :initial-pod-name="podName"
  />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import K8sWorkbenchShell from '@/components/k8s/workbench/K8sWorkbenchShell.vue'

const route = useRoute()

const clusterId = computed(() => Number(route.params.clusterId) || 0)
const namespace = computed(() => String(route.params.namespace || 'default'))
const podName = computed(() => String(route.params.podName || ''))
</script>
