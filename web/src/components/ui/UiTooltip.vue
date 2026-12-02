<template>
  <span
    class="relative inline-flex items-center"
    @mouseenter="visible = true"
    @mouseleave="visible = false"
    @focusin="visible = true"
    @focusout="visible = false"
  >
    <slot />
    <Transition name="modal-spring">
      <span
        v-if="visible && content"
        role="tooltip"
        class="pointer-events-none absolute left-1/2 -translate-x-1/2 z-50 whitespace-nowrap rounded-lg bg-slate-900 px-2.5 py-1.5 text-[11.5px] font-medium text-white shadow-[var(--shadow-md)]"
        :class="placement === 'bottom' ? 'top-full mt-1.5' : 'bottom-full mb-1.5'"
      >
        {{ content }}
      </span>
    </Transition>
  </span>
</template>

<script setup lang="ts">
import { ref } from 'vue'

withDefaults(
  defineProps<{
    content: string
    placement?: 'top' | 'bottom'
  }>(),
  {
    placement: 'top'
  }
)

const visible = ref(false)
</script>
