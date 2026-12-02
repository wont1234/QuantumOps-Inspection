<template>
  <router-view />
  <UiToast />
</template>

<script setup lang="ts">
import UiToast from '@/components/ui/UiToast.vue'
</script>

<style>
html,
body,
#app {
  height: 100%;
}
</style>
