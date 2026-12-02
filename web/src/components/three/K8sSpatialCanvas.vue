<template>
  <div
    class="mat-mesh mat-grid mat-grain pointer-events-none select-none overflow-hidden"
    :class="containerClass"
    aria-hidden="true"
  >
    <canvas
      v-if="webglSupported"
      ref="canvasRef"
      class="pointer-events-none absolute inset-0 w-full h-full block"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, toRef } from 'vue'
import {
  useThreeScene,
  type HealthDistribution,
  type ThreeSceneMode
} from '@/composables/three/useThreeScene'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    mode?: ThreeSceneMode
    particleCount?: number
    health?: HealthDistribution
    enableScrollParallax?: boolean
    class?: string
  }>(),
  {
    mode: 'hero',
    particleCount: undefined,
    health: () => ({ healthy: 88, warning: 8, error: 4 }),
    enableScrollParallax: true,
    class: ''
  }
)

const canvasRef = ref<HTMLCanvasElement>()
const healthRef = toRef(props, 'health')

const { webglSupported } = useThreeScene(canvasRef, {
  mode: props.mode,
  particleCount: props.particleCount,
  health: healthRef,
  enableScrollParallax: props.enableScrollParallax
})

const containerClass = computed(() =>
  cn('absolute inset-0 w-full h-full z-0', props.class)
)
</script>
