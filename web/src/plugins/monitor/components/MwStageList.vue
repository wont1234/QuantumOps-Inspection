<template>
  <div class="mw-stage-list">
    <div v-for="(stage, index) in stages" :key="`${stage.key}-${index}`" class="mw-stage" :class="stage.status">
      <div class="mw-stage-head">
        <span class="mw-stage-index">{{ index + 1 }}</span>
        <strong class="mw-stage-name">{{ stage.name }}</strong>
        <el-tag :type="statusTagType(stage.status)" effect="light" size="small">
          {{ statusLabel(stage.status) }}
        </el-tag>
        <span class="mw-stage-key">{{ stage.key }}</span>
        <span class="mw-stage-duration">{{ stage.durationMs }}ms</span>
      </div>

      <p v-if="stage.detail" class="mw-stage-detail">{{ stage.detail }}</p>

      <details v-if="fieldEntries(stage).length" :open="stage.status === 'fail' || stage.status === 'warn'" class="mt-2">
        <summary class="cursor-pointer text-xs text-slate-600">连接详情</summary>
        <div class="mw-stage-fields">
          <div v-for="item in fieldEntries(stage)" :key="item.key" class="mw-stage-field">
            <span>{{ item.key }}</span>
            <code>{{ item.value }}</code>
          </div>
        </div>
      </details>

      <p v-if="stage.err" class="mw-stage-err">错误：{{ stage.err }}</p>
      <p v-if="stage.hint" class="mw-stage-hint">建议：{{ stage.hint }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { MwStage, StageStatus } from '@/api/monitor-middleware-probe'

defineProps<{
  stages: MwStage[]
}>()

const statusLabel = (status: StageStatus) => {
  const map: Record<StageStatus, string> = {
    ok: '成功',
    warn: '告警',
    fail: '失败',
    skip: '跳过'
  }
  return map[status] || status
}

const statusTagType = (status: StageStatus) => {
  const map: Record<StageStatus, 'success' | 'warning' | 'danger' | 'info'> = {
    ok: 'success',
    warn: 'warning',
    fail: 'danger',
    skip: 'info'
  }
  return map[status] || 'info'
}

const fieldLabels: Record<string, string> = {
  total: '端点总数', reachable: '可达', connected: '已连接', unreachable: '未连接',
  brokers: 'Broker 通告', unmappedUnreachable: '缺少映射', mappings: '已使用映射',
  endpoint: '入口', version: '版本', remapMiss: '映射缺失'
}

const fieldEntries = (stage: MwStage) => {
  if (!stage.fields) {
    return []
  }
  return Object.entries(stage.fields).map(([key, value]) => ({
    key: fieldLabels[key] || key,
    value: Array.isArray(value) && value.every(v => typeof v === 'string') ? value.join('\n')
      : key === 'brokers' && value ? Object.entries(value).map(([addr, name]) => `${addr}  ${name}`).join('\n')
      : typeof value === 'string' ? value : JSON.stringify(value)
  }))
}
</script>

<style scoped>
.mw-stage-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 14px 16px;
}

.mw-stage {
  padding: 8px 12px;
  overflow-wrap: anywhere;
  border: 1px solid #F4F4F5;
  border-left: 3px solid #E4E4E7;
  border-radius: 6px;
  background: #fff;
}

.mw-stage.ok {
  border-left-color: #67C23A;
}

.mw-stage.warn {
  border-left-color: #E6A23C;
}

.mw-stage.fail {
  border-left-color: #F56C6C;
}

.mw-stage-head {
  display: flex;
  align-items: center;
  gap: 6px;
}

.mw-stage-index {
  width: 20px;
  height: 20px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  border-radius: 50%;
  background: #F4F4F5;
  color: #3F3F46;
  font-size: 12px;
  font-weight: 700;
}

.mw-stage-name {
  color: #18181B;
  font-size: 14px;
  font-weight: 750;
}

.mw-stage-key {
  color: #71717A;
  font-size: 12px;
}

.mw-stage-duration {
  margin-left: auto;
  color: #3F3F46;
  font-size: 13px;
  font-weight: 650;
}

.mw-stage-detail {
  margin: 8px 0 0;
  color: #3F3F46;
  font-size: 13px;
}

.mw-stage-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px 14px;
  margin-top: 10px;
  padding: 10px;
  border-radius: 6px;
  background: #FAFAFA;
}

.mw-stage-field {
  display: flex;
  gap: 8px;
  min-width: 0;
  font-size: 12px;
}

.mw-stage-field span {
  max-width: 45%;
  color: #71717A;
}

.mw-stage-field code {
  min-width: 0;
  overflow-wrap: anywhere;
  color: #18181B;
  white-space: pre-wrap;
  font-family: var(--el-font-family);
}

.mw-stage-err {
  margin: 8px 0 0;
  color: #F56C6C;
  font-size: 12px;
  overflow-wrap: anywhere;
}

.mw-stage-hint {
  margin: 6px 0 0;
  color: #E6A23C;
  font-size: 12px;
}

@media (max-width: 900px) {
  .mw-stage-fields {
    grid-template-columns: 1fr;
  }

  .mw-stage-head {
    flex-wrap: wrap;
  }
}
</style>
