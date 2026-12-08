<template>
  <div class="p-4 space-y-4 bg-[#FAFAFA] min-h-full">
    <div v-if="loading && !podModel">
      <UiSkeleton variant="card" />
    </div>

    <UiErrorState
      v-else-if="error && !podModel"
      :kind="error.kind"
      :message="error.message"
      @retry="$emit('refresh')"
    />

    <template v-else-if="podModel">
      <!-- Pod Header Strip -->
      <div class="bg-white border border-zinc-200 rounded-[6px] px-4 py-3 flex flex-wrap items-center justify-between gap-3">
        <div class="min-w-0">
          <div class="flex items-center gap-2 flex-wrap">
            <span class="font-mono text-[11px] px-1.5 py-0.5 rounded-[4px] bg-zinc-100 border border-zinc-200 text-zinc-700">
              Pod
            </span>
            <h2 class="text-sm font-semibold text-zinc-900 m-0 font-mono truncate">
              {{ podModel.name }}
            </h2>
            <K8sStatusBadge :status="podModel.phase" />
            <span class="text-xs font-mono text-zinc-500 tabular-nums">
              就绪 {{ podModel.readyText }} · 重启 {{ podModel.restarts }}
            </span>
          </div>
          <div
            class="mt-1 text-xs font-mono text-zinc-500 truncate"
            :title="`ns/${podModel.namespace} · Node ${podModel.nodeName} · IP ${podModel.podIP}`"
          >
            ns/{{ podModel.namespace }} · Node {{ podModel.nodeName }} · IP {{ podModel.podIP }}
          </div>
        </div>

        <div class="flex items-center gap-1.5 flex-wrap">
          <UiButton variant="outline" size="sm" @click="$emit('open-sibling', 'pod-logs')">
            <ScrollText class="w-3.5 h-3.5" />
            <span>并排日志</span>
          </UiButton>
          <UiButton
            variant="outline"
            size="sm"
            :readonly="readonly"
            @click="$emit('open-sibling', 'pod-terminal')"
          >
            <Terminal class="w-3.5 h-3.5" />
            <span>并排终端</span>
          </UiButton>
          <UiButton variant="outline" size="sm" @click="$emit('open-sibling', 'pod-yaml')">
            <FileCode2 class="w-3.5 h-3.5" />
            <span>并排 YAML</span>
          </UiButton>
          <UiButton
            variant="destructive"
            size="sm"
            :readonly="readonly"
            @click="$emit('delete-pod')"
          >
            <Trash2 class="w-3.5 h-3.5" />
            <span>删除重建</span>
          </UiButton>
        </div>
      </div>

      <!-- Key Metadata Cells -->
      <div class="grid grid-cols-2 md:grid-cols-4 border border-zinc-200 rounded-[6px] bg-white divide-y md:divide-y-0 md:divide-x divide-zinc-200 text-xs">
        <div class="p-3 min-w-0 overflow-hidden">
          <span class="text-zinc-500 block">Pod IP</span>
          <div class="mt-1 min-w-0"><CopyableText :text="podModel.podIP" /></div>
        </div>
        <div class="p-3 min-w-0 overflow-hidden">
          <span class="text-zinc-500 block">所在节点</span>
          <div class="mt-1 min-w-0"><CopyableText :text="podModel.nodeName" /></div>
        </div>
        <div class="p-3 min-w-0 overflow-hidden">
          <span class="text-zinc-500 block">QoS / 重启策略</span>
          <div
            class="mt-1 font-mono font-semibold text-zinc-900 truncate"
            :title="`${podModel.qosClass} · ${podModel.restartPolicy}`"
          >
            {{ podModel.qosClass }} · {{ podModel.restartPolicy }}
          </div>
        </div>
        <div class="p-3 min-w-0 overflow-hidden">
          <span class="text-zinc-500 block">创建时间</span>
          <div class="mt-1 min-w-0"><AgeText :timestamp="podModel.creationTimestamp" /></div>
        </div>
      </div>

      <!-- Containers Solid Table/Cards -->
      <div class="bg-white border border-zinc-200 rounded-[6px] overflow-hidden">
        <div class="px-4 py-2.5 border-b border-zinc-200 bg-[#FAFAFA] flex flex-wrap items-center justify-between gap-2 text-xs font-semibold text-zinc-800">
          <div class="flex items-center gap-2 flex-wrap">
            <span>容器规格与配额 ({{ podModel.containers.length }})</span>
            <span
              v-if="podModel.metricsAvailable && podModel.containers.length > 1"
              class="font-mono text-[11px] font-medium px-2 py-0.5 rounded-[4px] bg-zinc-100 border border-zinc-200 text-zinc-700 tabular-nums"
            >
              Pod 合计: CPU {{ podModel.podCpuUsage || 0 }}m · 内存 {{ podModel.podMemoryUsage || 0 }}Mi
            </span>
          </div>
          <span class="font-mono text-zinc-400">ServiceAccount: {{ podModel.serviceAccount }}</span>
        </div>
        <div class="divide-y divide-zinc-100">
          <div v-for="c in podModel.containers" :key="c.name" class="p-4 space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2 min-w-0">
              <div class="flex items-center gap-2 min-w-0">
                <span class="font-mono text-xs font-semibold text-zinc-900 truncate">{{ c.name }}</span>
                <K8sStatusBadge :status="c.state" />
                <span class="font-mono text-[11px] text-zinc-500 tabular-nums shrink-0">重启 {{ c.restartCount }}</span>
              </div>
              <div class="min-w-0 max-w-full"><CopyableText :text="c.image" /></div>
            </div>

            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div class="space-y-1">
                <ResourceMetricBar
                  :label="podModel.metricsAvailable && podModel.containers.length === 1 ? 'CPU 实时使用 / Limit' : 'CPU Request / Limit'"
                  unit="m"
                  :usage="podModel.metricsAvailable && podModel.containers.length === 1 ? c.cpuUsage : c.cpuRequest"
                  :request="c.cpuRequest"
                  :limit="c.cpuLimit"
                />
                <div class="flex items-center justify-between text-[11px] font-mono text-zinc-500 tabular-nums">
                  <span>Request: {{ c.cpuRequest > 0 ? `${c.cpuRequest}m` : '未配置' }}</span>
                  <span>Limit: {{ c.cpuLimit > 0 ? `${c.cpuLimit}m` : '无上限' }}</span>
                </div>
              </div>

              <div class="space-y-1">
                <ResourceMetricBar
                  :label="podModel.metricsAvailable && podModel.containers.length === 1 ? '内存 实时使用 / Limit' : '内存 Request / Limit'"
                  unit="Mi"
                  :usage="podModel.metricsAvailable && podModel.containers.length === 1 ? c.memoryUsage : c.memoryRequest"
                  :request="c.memoryRequest"
                  :limit="c.memoryLimit"
                />
                <div class="flex items-center justify-between text-[11px] font-mono text-zinc-500 tabular-nums">
                  <span>Request: {{ c.memoryRequest > 0 ? `${c.memoryRequest}Mi` : '未配置' }}</span>
                  <span>Limit: {{ c.memoryLimit > 0 ? `${c.memoryLimit}Mi` : '无上限' }}</span>
                </div>
              </div>
            </div>

            <div v-if="c.ports.length > 0 || c.probes.length > 0" class="flex flex-wrap items-center gap-2 text-[11px]">
              <span
                v-for="p in c.ports"
                :key="`${p.containerPort}-${p.protocol}`"
                class="font-mono px-1.5 py-0.5 rounded-[4px] bg-zinc-100 border border-zinc-200 text-zinc-700"
              >
                {{ p.name ? `${p.name}:` : '' }}{{ p.containerPort }}/{{ p.protocol || 'TCP' }}
              </span>
              <span
                v-for="pr in c.probes"
                :key="pr.type"
                class="font-mono px-1.5 py-0.5 rounded-[4px] bg-zinc-50 border border-zinc-200 text-zinc-600"
              >
                {{ pr.type }}: {{ pr.summary }}
              </span>
            </div>

            <!-- Collapsible Startup Command / Env / Volume Mounts -->
            <div
              v-if="(c.command && c.command.length > 0) || (c.args && c.args.length > 0) || c.env.length > 0 || c.volumeMounts.length > 0"
              class="pt-1 flex flex-wrap items-center gap-2 text-[11px]"
            >
              <button
                v-if="(c.command && c.command.length > 0) || (c.args && c.args.length > 0)"
                type="button"
                class="inline-flex items-center gap-1 px-2 py-1 rounded-[4px] border border-zinc-200 bg-zinc-50 hover:bg-zinc-100 text-zinc-700 cursor-pointer font-medium"
                @click="toggleContainerSection(c.name, 'cmd')"
              >
                <ChevronRight
                  class="w-3 h-3 transition-transform"
                  :class="isSectionOpen(c.name, 'cmd') && 'rotate-90'"
                />
                <span>启动命令与参数</span>
              </button>

              <button
                v-if="c.env.length > 0"
                type="button"
                class="inline-flex items-center gap-1 px-2 py-1 rounded-[4px] border border-zinc-200 bg-zinc-50 hover:bg-zinc-100 text-zinc-700 cursor-pointer font-medium tabular-nums"
                @click="toggleContainerSection(c.name, 'env')"
              >
                <ChevronRight
                  class="w-3 h-3 transition-transform"
                  :class="isSectionOpen(c.name, 'env') && 'rotate-90'"
                />
                <span>环境变量 ({{ c.env.length }})</span>
              </button>

              <button
                v-if="c.volumeMounts.length > 0"
                type="button"
                class="inline-flex items-center gap-1 px-2 py-1 rounded-[4px] border border-zinc-200 bg-zinc-50 hover:bg-zinc-100 text-zinc-700 cursor-pointer font-medium tabular-nums"
                @click="toggleContainerSection(c.name, 'mounts')"
              >
                <ChevronRight
                  class="w-3 h-3 transition-transform"
                  :class="isSectionOpen(c.name, 'mounts') && 'rotate-90'"
                />
                <span>卷挂载 ({{ c.volumeMounts.length }})</span>
              </button>
            </div>

            <div
              v-if="isSectionOpen(c.name, 'cmd') && ((c.command && c.command.length > 0) || (c.args && c.args.length > 0))"
              class="rounded-[6px] border border-zinc-200 bg-[#FAFAFA] p-2.5 font-mono text-[11.5px] text-zinc-800 space-y-1"
            >
              <div v-if="c.command && c.command.length > 0" class="break-all">
                <span class="text-zinc-400 mr-2 select-none">Command:</span>{{ c.command.join(' ') }}
              </div>
              <div v-if="c.args && c.args.length > 0" class="break-all">
                <span class="text-zinc-400 mr-2 select-none">Args:</span>{{ c.args.join(' ') }}
              </div>
            </div>

            <div
              v-if="isSectionOpen(c.name, 'env') && c.env.length > 0"
              class="rounded-[6px] border border-zinc-200 bg-[#FAFAFA] overflow-hidden"
            >
              <div class="max-h-56 overflow-auto divide-y divide-zinc-200/70">
                <div
                  v-for="item in c.env"
                  :key="item.name"
                  class="px-3 py-1.5 flex items-center justify-between gap-3 text-[11.5px] font-mono min-w-0 hover:bg-white"
                >
                  <span class="text-zinc-700 font-semibold shrink-0 max-w-[40%] truncate" :title="item.name">
                    {{ item.name }}
                  </span>
                  <div class="flex items-center gap-1.5 min-w-0 flex-1 justify-end">
                    <span
                      v-if="item.value !== undefined"
                      class="text-zinc-600 truncate"
                      :title="isEnvSensitive(item.name) && !isEnvRevealed(c.name, item.name) ? '敏感变量已脱敏' : item.value"
                    >
                      {{ isEnvSensitive(item.name) && !isEnvRevealed(c.name, item.name) ? '••••••••' : item.value }}
                    </span>
                    <span v-else class="text-zinc-500 bg-zinc-100 border border-zinc-200 px-1.5 py-0 rounded-[4px] text-[10.5px] truncate">
                      {{ item.valueFromSummary || 'Secret/ConfigMap' }}
                    </span>
                    <button
                      v-if="item.value !== undefined && isEnvSensitive(item.name)"
                      type="button"
                      class="w-5 h-5 rounded-[4px] text-zinc-400 hover:text-zinc-900 hover:bg-zinc-200/70 inline-flex items-center justify-center border-0 bg-transparent cursor-pointer shrink-0"
                      :title="isEnvRevealed(c.name, item.name) ? '隐藏明文' : '显示明文'"
                      @click="toggleRevealEnv(c.name, item.name)"
                    >
                      <EyeOff v-if="isEnvRevealed(c.name, item.name)" class="w-3 h-3" />
                      <Eye v-else class="w-3 h-3" />
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <div
              v-if="isSectionOpen(c.name, 'mounts') && c.volumeMounts.length > 0"
              class="rounded-[6px] border border-zinc-200 bg-[#FAFAFA] overflow-hidden"
            >
              <div class="max-h-52 overflow-auto divide-y divide-zinc-200/70">
                <div
                  v-for="m in c.volumeMounts"
                  :key="`${m.name}-${m.mountPath}`"
                  class="px-3 py-1.5 flex items-center justify-between gap-3 text-[11.5px] font-mono min-w-0 hover:bg-white"
                >
                  <span class="text-zinc-800 truncate min-w-0 flex-1" :title="m.mountPath">{{ m.mountPath }}</span>
                  <div class="flex items-center gap-2 shrink-0">
                    <span class="text-zinc-500 max-w-[180px] truncate" :title="m.name">{{ m.name }}</span>
                    <span
                      class="px-1.5 py-0 rounded-[4px] text-[10px] border"
                      :class="m.readOnly ? 'bg-zinc-100 border-zinc-200 text-zinc-600' : 'bg-emerald-50 border-emerald-200 text-emerald-700'"
                    >
                      {{ m.readOnly ? 'RO' : 'RW' }}
                    </span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Labels & Conditions -->
      <div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
        <div class="lg:col-span-5 bg-white border border-zinc-200 rounded-[6px] p-4 space-y-3">
          <div class="text-xs font-semibold text-zinc-800">标签与属主引用</div>
          <LabelChips :labels="podModel.labels" :max-visible="8" />
          <div v-if="podModel.owners.length > 0" class="pt-2 border-t border-zinc-100 flex flex-wrap gap-1.5">
            <span
              v-for="owner in podModel.owners"
              :key="owner.name"
              class="font-mono text-[11px] px-2 py-0.5 rounded-[4px] bg-zinc-100 border border-zinc-200 text-zinc-700"
            >
              {{ owner.kind }}/{{ owner.name }}
            </span>
          </div>
        </div>

        <div class="lg:col-span-7 bg-white border border-zinc-200 rounded-[6px] overflow-hidden">
          <div class="px-4 py-2.5 border-b border-zinc-200 bg-[#FAFAFA] text-xs font-semibold text-zinc-800">
            Pod Conditions
          </div>
          <div class="overflow-x-auto">
            <table class="w-full text-left border-collapse text-xs">
              <thead>
                <tr class="border-b border-zinc-200 text-zinc-500">
                  <th class="px-3 py-2 font-semibold">类型</th>
                  <th class="px-3 py-2 font-semibold">状态</th>
                  <th class="px-3 py-2 font-semibold">原因</th>
                  <th class="px-3 py-2 font-semibold text-right">时间</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-zinc-100">
                <tr v-for="cond in podModel.conditions" :key="cond.type" class="hover:bg-zinc-50">
                  <td class="px-3 py-2 font-medium text-zinc-900">{{ cond.type }}</td>
                  <td class="px-3 py-2">
                    <UiBadge :variant="cond.status === 'True' ? 'success' : 'danger'" dot>
                      {{ cond.status }}
                    </UiBadge>
                  </td>
                  <td class="px-3 py-2 font-mono text-zinc-600">{{ cond.reason || '-' }}</td>
                  <td class="px-3 py-2 text-right"><AgeText :timestamp="cond.lastTransitionTime" /></td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ChevronRight, Eye, EyeOff, FileCode2, ScrollText, Terminal, Trash2 } from 'lucide-vue-next'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiErrorState from '@/components/ui/UiErrorState.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import AgeText from '@/components/k8s/AgeText.vue'
import CopyableText from '@/components/k8s/CopyableText.vue'
import K8sStatusBadge from '@/components/k8s/K8sStatusBadge.vue'
import LabelChips from '@/components/k8s/LabelChips.vue'
import ResourceMetricBar from '@/components/k8s/ResourceMetricBar.vue'
import type { DataStateError, PodDetailModel } from '@/components/k8s/types'
import type { WorkspaceTabKind } from './types'

defineProps<{
  podModel: PodDetailModel | null
  loading: boolean
  error: DataStateError | null
  readonly: boolean
}>()

defineEmits<{
  (e: 'refresh'): void
  (e: 'open-sibling', kind: WorkspaceTabKind): void
  (e: 'delete-pod'): void
}>()

const openContainerSections = ref<Set<string>>(new Set())
const revealedEnvKeys = ref<Set<string>>(new Set())

const isSectionOpen = (containerName: string, sec: 'cmd' | 'env' | 'mounts') =>
  openContainerSections.value.has(`${containerName}:${sec}`)

const toggleContainerSection = (containerName: string, sec: 'cmd' | 'env' | 'mounts') => {
  const key = `${containerName}:${sec}`
  const next = new Set(openContainerSections.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  openContainerSections.value = next
}

const isEnvSensitive = (name: string) =>
  /pass|secret|token|key|pwd|credential|auth/i.test(name)

const isEnvRevealed = (containerName: string, envName: string) =>
  revealedEnvKeys.value.has(`${containerName}:${envName}`)

const toggleRevealEnv = (containerName: string, envName: string) => {
  const key = `${containerName}:${envName}`
  const next = new Set(revealedEnvKeys.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  revealedEnvKeys.value = next
}
</script>
