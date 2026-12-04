<template>
  <span class="inline-flex items-center gap-1.5 min-w-0 max-w-full group">
    <span :class="['truncate', mono ? 'font-mono text-xs tabular-nums' : '']" :title="display || text || '-'">
      {{ display || text || '-' }}
    </span>
    <button
      v-if="text"
      type="button"
      class="inline-flex items-center justify-center w-5 h-5 rounded text-zinc-400 hover:text-zinc-900 hover:bg-zinc-100 opacity-75 group-hover:opacity-100 transition-all cursor-pointer border-0 bg-transparent shrink-0"
      :title="copied ? '已复制' : `复制 ${text}`"
      @click.stop="copyValue"
    >
      <Check v-if="copied" class="w-3.5 h-3.5 text-emerald-600" />
      <Copy v-else class="w-3.5 h-3.5" />
    </button>
  </span>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { Check, Copy } from 'lucide-vue-next'

const props = withDefaults(
  defineProps<{
    text: string
    display?: string
    mono?: boolean
  }>(),
  {
    display: '',
    mono: true
  }
)

const copied = ref(false)

const copyValue = async () => {
  if (!props.text) return
  try {
    await navigator.clipboard.writeText(props.text)
  } catch {
    const textarea = document.createElement('textarea')
    textarea.value = props.text
    textarea.style.position = 'fixed'
    textarea.style.opacity = '0'
    document.body.appendChild(textarea)
    textarea.select()
    document.execCommand('copy')
    document.body.removeChild(textarea)
  }
  copied.value = true
  setTimeout(() => {
    copied.value = false
  }, 1800)
}
</script>
