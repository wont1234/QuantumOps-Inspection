<template>
  <div class="mat-surface-card overflow-hidden">
    <!-- Toolbar -->
    <div class="px-4 py-3 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-3">
        <span class="text-xs font-semibold text-slate-700">{{ title }}</span>
        <UiSegmented v-model="mode" :options="modeOptions" />
      </div>

      <div class="flex items-center gap-2">
        <UiButton variant="outline" size="sm" @click="copyYaml">
          <Check v-if="copied" class="w-3.5 h-3.5 text-emerald-600" />
          <Copy v-else class="w-3.5 h-3.5" />
          <span>复制</span>
        </UiButton>

        <UiButton variant="outline" size="sm" @click="downloadYaml">
          <Download class="w-3.5 h-3.5" />
          <span>导出</span>
        </UiButton>

        <UiButton
          v-if="editable && mode === 'edit'"
          variant="primary"
          size="sm"
          :loading="saving"
          :readonly="readonly"
          :disabled="draft === yamlContent"
          @click="$emit('save', draft)"
        >
          <Save class="w-3.5 h-3.5" />
          <span>保存 YAML</span>
        </UiButton>
      </div>
    </div>

    <!-- Solid white readable YAML view / editor / diff -->
    <div v-if="mode === 'read'" class="bg-white max-h-[540px] overflow-auto px-4 py-3 font-mono text-[12.5px] leading-6 text-slate-800">
      <div v-for="(line, idx) in sourceLines" :key="idx" class="flex items-start gap-4 hover:bg-slate-50 px-2 rounded">
        <span class="w-9 text-right text-slate-400 select-none shrink-0 tabular-nums">{{ idx + 1 }}</span>
        <span class="whitespace-pre flex-1">{{ line }}</span>
      </div>
    </div>

    <div v-else-if="mode === 'edit'" class="bg-white p-4">
      <textarea
        v-model="draft"
        rows="22"
        spellcheck="false"
        class="w-full rounded-xl border border-slate-200 bg-slate-50/40 p-4 font-mono text-[12.5px] leading-6 text-slate-900 outline-none focus:border-blue-600 focus:bg-white transition-colors"
      />
    </div>

    <div v-else class="bg-white max-h-[540px] overflow-auto px-4 py-3 font-mono text-[12.5px] leading-6">
      <div
        v-if="!hasDiffChanges"
        class="py-8 text-center text-xs text-slate-500 font-sans"
      >
        当前 YAML 内容未发生修改，无差异可对比。
      </div>
      <div
        v-for="(item, idx) in diffLines"
        v-else
        :key="idx"
        class="flex items-start gap-3 px-2 rounded"
        :class="
          item.type === 'added'
            ? 'bg-emerald-50 text-emerald-900'
            : item.type === 'removed'
              ? 'bg-rose-50 text-rose-900'
              : 'text-slate-600'
        "
      >
        <span class="w-8 text-right text-slate-400 select-none tabular-nums shrink-0">
          {{ item.lineNoOld ?? '' }}
        </span>
        <span class="w-8 text-right text-slate-400 select-none tabular-nums shrink-0">
          {{ item.lineNoNew ?? '' }}
        </span>
        <span class="w-4 select-none font-bold shrink-0">
          {{ item.type === 'added' ? '+' : item.type === 'removed' ? '-' : ' ' }}
        </span>
        <span class="whitespace-pre flex-1">{{ item.text }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Check, Copy, Download, Save } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented, { type UiSegmentOption } from '@/components/ui/UiSegmented.vue'
import type { YamlDiffLine } from './types'

type YamlMode = 'read' | 'edit' | 'diff'

const props = withDefaults(
  defineProps<{
    yamlContent: string
    title?: string
    editable?: boolean
    saving?: boolean
    readonly?: boolean
    filename?: string
  }>(),
  {
    title: '资源清单 (YAML)',
    editable: true,
    saving: false,
    readonly: false,
    filename: 'resource.yaml'
  }
)

defineEmits<{
  (e: 'save', nextYaml: string): void
}>()

const mode = ref<YamlMode>('read')
const draft = ref<string>(props.yamlContent)
const copied = ref<boolean>(false)

watch(
  () => props.yamlContent,
  (val) => {
    draft.value = val
  }
)

const modeOptions = computed<UiSegmentOption<YamlMode>[]>(() => {
  const opts: UiSegmentOption<YamlMode>[] = [{ label: '只读预览', value: 'read' }]
  if (props.editable) {
    opts.push({ label: '编辑', value: 'edit' })
    opts.push({ label: 'Diff 对比', value: 'diff' })
  }
  return opts
})

const sourceLines = computed(() => (props.yamlContent || '').split(/\r?\n/))

const diffLines = computed<YamlDiffLine[]>(() => {
  const oldArr = (props.yamlContent || '').split(/\r?\n/)
  const newArr = (draft.value || '').split(/\r?\n/)
  const maxLen = Math.max(oldArr.length, newArr.length)
  const out: YamlDiffLine[] = []

  for (let i = 0; i < maxLen; i++) {
    const oldLine = oldArr[i]
    const newLine = newArr[i]
    if (oldLine === newLine && oldLine !== undefined) {
      out.push({ type: 'unchanged', lineNoOld: i + 1, lineNoNew: i + 1, text: oldLine })
    } else {
      if (oldLine !== undefined) {
        out.push({ type: 'removed', lineNoOld: i + 1, lineNoNew: null, text: oldLine })
      }
      if (newLine !== undefined) {
        out.push({ type: 'added', lineNoOld: null, lineNoNew: i + 1, text: newLine })
      }
    }
  }
  return out
})

const hasDiffChanges = computed(() => diffLines.value.some((l) => l.type !== 'unchanged'))

const copyYaml = async () => {
  const text = mode.value === 'edit' ? draft.value : props.yamlContent
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    // 忽略剪贴板限制
  }
}

const downloadYaml = () => {
  const text = mode.value === 'edit' ? draft.value : props.yamlContent
  const blob = new Blob([text], { type: 'text/yaml;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = props.filename
  link.click()
  URL.revokeObjectURL(url)
}
</script>
