<template>
  <router-view />
  <UiToast />
</template>

<script setup lang="ts">
import { watch } from 'vue'
import { useRoute } from 'vue-router'
import UiToast from '@/components/ui/UiToast.vue'
import { useSystemStore } from '@/stores/system'

const route = useRoute()
const systemStore = useSystemStore()

watch(
  () => route.meta.title as string | undefined,
  (t) => systemStore.setPageTitle(t),
  { immediate: true }
)
</script>

<style>
html,
body,
#app {
  height: 100%;
}
</style>
