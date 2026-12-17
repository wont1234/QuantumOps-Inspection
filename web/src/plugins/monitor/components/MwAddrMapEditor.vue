<template>
  <div class="mw-addr-map">
    <div class="mw-addr-map-head">
      <span>内部地址 → 外部地址映射</span>
      <el-button size="small" @click="addRow">
        <el-icon><Plus /></el-icon>
        添加映射
      </el-button>
    </div>
    <p class="mw-addr-map-tip">
      {{ nodeLabel }} 通告的地址无法直连时，按实际 Service 填写外部 VIP 和端口。可通过 Kubernetes 发现自动匹配。
    </p>

    <div v-for="(item, index) in rows" :key="index" class="mw-addr-map-row">
      <el-input v-model="item.internal" placeholder="内部地址 IP:端口" size="small" />
      <span class="mw-addr-map-arrow">→</span>
      <el-input v-model="item.external" placeholder="外部地址，如 10.110.177.248:34990" size="small" />
      <el-input v-model="item.remark" placeholder="备注" size="small" class="mw-addr-map-remark" />
      <el-button size="small" type="danger" aria-label="删除映射" plain @click="removeRow(index)">
        <el-icon><Delete /></el-icon>
      </el-button>
    </div>

    <p v-if="!rows.length" class="mw-addr-map-empty">未配置映射，将按服务端通告地址直接连接</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Delete, Plus } from '@element-plus/icons-vue'
import type { MwAddrMap } from '@/api/monitor-middleware-probe'

const props = defineProps<{
  modelValue: MwAddrMap[]
  nodeLabel: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: MwAddrMap[]): void
}>()

const rows = computed({
  get: () => props.modelValue || [],
  set: value => emit('update:modelValue', value)
})

const addRow = () => {
  rows.value = [...rows.value, { internal: '', external: '', remark: '' }]
}

const removeRow = (index: number) => {
  const next = [...rows.value]
  next.splice(index, 1)
  rows.value = next
}
</script>

<style scoped>
.mw-addr-map {
  padding: 12px 14px;
  border: 1px solid #F4F4F5;
  border-radius: 6px;
  background: #FAFAFA;
}

.mw-addr-map-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  color: #18181B;
  font-size: 13px;
  font-weight: 750;
}

.mw-addr-map-tip {
  margin: 8px 0 12px;
  color: #71717A;
  font-size: 12px;
}

.mw-addr-map-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.mw-addr-map-arrow {
  color: #71717A;
}

.mw-addr-map-remark {
  max-width: 160px;
}

.mw-addr-map-empty {
  margin: 0;
  color: #71717A;
  font-size: 12px;
}

@media (max-width: 900px) {
  .mw-addr-map-row {
    flex-wrap: wrap;
  }

  .mw-addr-map-remark {
    max-width: none;
  }
}
</style>
