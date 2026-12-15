<template>
  <div class="middleware-test-page">
    <div class="page-header">
      <div class="page-title-group">
        <div class="page-title-icon">
          <el-icon><Connection /></el-icon>
        </div>
        <div>
          <h2 class="page-title">中间件连通性测试</h2>
          <p class="page-subtitle">
            由平台后端直连中间件，按步骤展示 TCP、认证、握手、读写与拓扑的真实连接情况
          </p>
        </div>
      </div>
      <div class="header-actions">
        <el-button @click="resetForm">
          <el-icon><RefreshLeft /></el-icon>
          重置
        </el-button>
      </div>
    </div>

    <div class="probe-console">
      <div class="protocol-tabs">
        <button
          v-for="item in typeOptions"
          :key="item.value"
          type="button"
          class="protocol-tab"
          :class="{ active: form.type === item.value }"
          @click="selectType(item.value)"
        >
          <span>{{ item.label }}</span>
          <em>{{ item.desc }}</em>
        </button>
      </div>

      <div class="probe-form-panel">
        <label class="block-label">
          <span>连接地址（每行一个）</span>
          <el-input
            v-model="form.addrs"
            type="textarea"
            :rows="3"
            :placeholder="getAddrPlaceholder(form.type)"
          />
        </label>

        <div class="form-grid">
          <label>
            <span>{{ form.type === 'rocketmq' ? 'AccessKey' : '用户名' }}</span>
            <el-input v-model="form.username" placeholder="无认证可留空" clearable />
          </label>
          <label>
            <span>{{ form.type === 'rocketmq' ? 'SecretKey' : '密码' }}</span>
            <el-input v-model="form.password" type="password" show-password placeholder="无认证可留空" clearable />
          </label>
          <label v-if="secretLabel">
            <span>{{ secretLabel }}</span>
            <el-input v-model="form.secret" type="password" show-password clearable />
          </label>
          <label>
            <span>超时时间</span>
            <div class="suffix-input">
            <el-input-number v-model="form.timeoutSeconds" :min="1" :max="60" controls-position="right" />
              <em>秒</em>
            </div>
          </label>
          <label>
            <span>启用 TLS</span>
            <el-switch v-model="form.tls" />
          </label>
          <label v-if="form.tls">
            <span>跳过证书校验</span>
            <el-switch v-model="form.tlsInsecure" />
          </label>
          <label v-if="form.tls && ['redis', 'kafka', 'rocketmq', 'zookeeper', 'rabbitmq', 'mongodb', 'elasticsearch', 'tcp'].includes(form.type)">
            <span>TLS 服务名（可选）</span>
            <el-input v-model.trim="form.params.tlsServerName" placeholder="证书中的 DNS 名" clearable />
          </label>
        </div>

        <div class="advanced-panel">
          <div class="advanced-title">
            <el-icon><Setting /></el-icon>
            <span>高级参数</span>
          </div>
          <div v-if="currentParamFields.length" class="form-grid">
            <label v-for="field in currentParamFields" :key="field.key">
              <span>{{ field.label }}</span>
              <el-select v-if="field.options" v-model="form.params[field.key]">
                <el-option v-for="opt in field.options" :key="opt.value" :label="opt.label" :value="opt.value" />
              </el-select>
              <el-input v-else v-model="form.params[field.key]" :placeholder="field.placeholder" clearable />
            </label>
          </div>
          <p v-else class="advanced-empty">该类型无需额外参数</p>

          <div v-if="supportsWrite" class="write-row">
            <el-switch v-model="form.allowWrite" />
            <span>{{ form.type === 'redis' ? '允许写入临时测试键并校验清理' : '允许向已存在的专用 Topic 发送测试消息' }}</span>
          </div>
        </div>

        <el-collapse class="map-collapse">
          <el-collapse-item title="地址映射表（可选）" name="addrMap">
            <MwAddrMapEditor v-model="form.addrMap" />
          </el-collapse-item>
        </el-collapse>

        <div class="action-row">
          <el-button type="primary" size="large" :disabled="testingId != null" :loading="running" @click="handleRun">
            <el-icon><VideoPlay /></el-icon>
            开始测试
          </el-button>
          <el-button size="large" :loading="saving" @click="handleSave">
            <el-icon><DocumentAdd /></el-icon>
            保存为目标
          </el-button>
          <el-button size="large" @click="discoveryOpen = true">从 Kubernetes 发现</el-button>
          <el-button size="large" @click="loadTargets">
            <el-icon><Refresh /></el-icon>
            刷新目标列表
          </el-button>
        </div>
      </div>
    </div>

    <div class="result-section">
      <div class="section-header">
        <div>
          <h3 class="section-title">测试结果</h3>
          <p class="section-subtitle">{{ resultSummaryText }}</p>
        </div>
        <el-tag v-if="report" :type="report.success ? (hasWarnings ? 'warning' : 'success') : 'danger'" effect="light">
          {{ report.success ? (hasWarnings ? '连通但有告警' : '连通正常') : '连通异常' }}
        </el-tag>
      </div>

      <template v-if="report">
        <div v-if="report.rootCause" class="root-cause">
          <strong>根因判定（{{ report.rootCode }}）</strong>
          <p>{{ report.rootCause }}</p>
        </div>

        <div class="result-cards">
          <div class="result-card">
            <span>总耗时</span>
            <strong>{{ report.totalMs }}ms</strong>
          </div>
          <div class="result-card">
            <span>执行步骤</span>
            <strong>{{ report.stages.length }}</strong>
          </div>
          <div class="result-card">
            <span>失败步骤</span>
            <strong>{{ failedStageCount }}</strong>
          </div>
          <div class="result-card">
            <span>清理状态</span>
            <strong class="cleanup-text">{{ cleanupLabel(report.cleanupStatus) }}</strong>
          </div>
        </div>

        <MwStageList :stages="report.stages" />
      </template>
      <p v-else class="result-empty">填写连接参数后点击「开始测试」，每个步骤的实际连接情况会显示在这里</p>
    </div>

    <div class="result-section">
      <div class="section-header">
        <div>
          <h3 class="section-title">已保存目标</h3>
          <p class="section-subtitle">口令加密存储，列表中不展示明文</p>
        </div>
      </div>
      <el-table
        :data="targets"
        v-loading="loadingTargets"
        class="modern-table"
        :header-cell-style="tableHeaderStyle"
        empty-text="尚未保存任何测试目标"
      >
        <el-table-column label="名称" prop="name" min-width="160" show-overflow-tooltip />
        <el-table-column label="类型" prop="type" width="120" align="center" />
        <el-table-column label="地址" prop="addrs" min-width="220" show-overflow-tooltip />
        <el-table-column label="上次结果" width="110" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.lastResult" :type="row.lastResult === 'normal' ? 'success' : 'danger'" effect="light">
              {{ row.lastResult === 'normal' ? '正常' : '异常' }}
            </el-tag>
            <span v-else>-</span>
          </template>
        </el-table-column>
        <el-table-column label="上次测试时间" width="180">
          <template #default="{ row }">{{ row.lastTestAt ? formatDateTime(row.lastTestAt) : '-' }}</template>
        </el-table-column>
        <el-table-column label="操作" width="240" align="center">
          <template #default="{ row }">
            <el-button size="small" type="primary" plain :disabled="running || (testingId != null && testingId !== row.id)"
              :loading="testingId === row.id" @click="handleTestTarget(row)">
              测试
            </el-button>
            <el-button size="small" plain @click="applyTarget(row)">载入</el-button>
            <el-button size="small" type="danger" plain @click="handleDeleteTarget(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <div v-if="histories.length" class="result-section">
      <div class="section-header">
        <div>
          <h3 class="section-title">测试历史</h3>
          <p class="section-subtitle">{{ historyTargetName }}</p>
        </div>
      </div>
      <el-table :data="histories" class="modern-table" :header-cell-style="tableHeaderStyle" empty-text="暂无历史">
        <el-table-column label="时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.checkedAt) }}</template>
        </el-table-column>
        <el-table-column label="结果" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="row.success ? 'success' : 'danger'" effect="light">
              {{ row.success ? '成功' : '失败' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="根因" prop="rootCode" width="200" show-overflow-tooltip />
        <el-table-column label="说明" prop="rootCause" min-width="240" show-overflow-tooltip />
        <el-table-column label="步骤数" prop="stageCount" width="80" align="right" />
        <el-table-column label="耗时" width="100" align="right">
          <template #default="{ row }">{{ row.durationMs }}ms</template>
        </el-table-column>
        <el-table-column label="操作人" prop="operator" width="120" show-overflow-tooltip />
      </el-table>
    </div>
    <MwDiscoveryDialog v-model="discoveryOpen" @select="applyDiscoveredTarget" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Connection, DocumentAdd, Refresh, RefreshLeft, Setting, VideoPlay } from '@element-plus/icons-vue'
import {
  createMiddlewareTarget,
  deleteMiddlewareTarget,
  getMiddlewareTargetHistories,
  getMiddlewareTargets,
  runMiddlewareProbe,
  testMiddlewareTarget,
  type MiddlewareType,
  type MwAddrMap,
  type MwDiscoveredTarget,
  type MwProbePayload,
  type MwReport,
  type MwTarget,
  type MwTestHistory
} from '@/api/monitor-middleware-probe'
import MwAddrMapEditor from './MwAddrMapEditor.vue'
import MwStageList from './MwStageList.vue'
import MwDiscoveryDialog from './MwDiscoveryDialog.vue'

const tableHeaderStyle = { background: '#fafbfc', color: '#606266', fontWeight: '600' }

interface ParamField {
  key: string
  label: string
  placeholder?: string
  options?: Array<{ label: string; value: string }>
}

const typeOptions: Array<{ label: string; value: MiddlewareType; desc: string }> = [
  { label: 'Redis', value: 'redis', desc: 'Cluster / Sentinel / 单节点' },
  { label: 'MySQL', value: 'mysql', desc: '连接与版本探测' },
  { label: 'PostgreSQL', value: 'postgresql', desc: '连接与版本探测' },
  { label: 'Kingbase', value: 'kingbase', desc: '人大金仓' },
  { label: 'Elasticsearch', value: 'elasticsearch', desc: 'REST 与集群健康' },
  { label: 'Kafka', value: 'kafka', desc: 'Broker / Topic / 生产消费' },
  { label: 'ZooKeeper', value: 'zookeeper', desc: '会话 / SASL / ACL' },
  { label: 'RocketMQ', value: 'rocketmq', desc: 'NameServer / Broker' },
  { label: 'RabbitMQ', value: 'rabbitmq', desc: 'AMQP / VHost / 队列' },
  { label: 'MongoDB', value: 'mongodb', desc: '握手 / 副本集 / 版本' },
  { label: 'TCP', value: 'tcp', desc: '通用端口连通性' }
]

const paramFields: Partial<Record<MiddlewareType, ParamField[]>> = {
  redis: [
    {
      key: 'mode',
      label: '模式',
      options: [
        { label: '单节点', value: 'standalone' },
        { label: 'Cluster', value: 'cluster' },
        { label: 'Sentinel', value: 'sentinel' }
      ]
    },
    { key: 'db', label: 'DB 序号', placeholder: '默认 0' },
    { key: 'masterName', label: 'Sentinel 主库名', placeholder: '如 mymaster' },
    { key: 'sentinelUsername', label: 'Sentinel 用户名', placeholder: '哨兵开启认证时填写' }
  ],
  mysql: [{ key: 'database', label: '库名', placeholder: '默认 information_schema' }],
  postgresql: [
    { key: 'database', label: '库名', placeholder: '默认 postgres' },
    { key: 'applicationName', label: '应用名', placeholder: '可选' }
  ],
  kingbase: [
    { key: 'database', label: '库名', placeholder: '默认 postgres' },
    { key: 'applicationName', label: '应用名', placeholder: '可选' }
  ],
  elasticsearch: [{ key: 'pathPrefix', label: '路径前缀', placeholder: '如 es' }],
  kafka: [
    { key: 'topic', label: 'Topic', placeholder: '只读可留空，写入须使用已有测试 Topic' },
    { key: 'saslMechanism', label: 'SASL 机制', options: [
      { label: '自动（已填账号时使用 PLAIN）', value: '' },
      ...['NONE', 'PLAIN', 'SCRAM-SHA-256', 'SCRAM-SHA-512'].map(value => ({ label: value, value }))
    ] }
  ],
  zookeeper: [
    { key: 'path', label: 'Znode 路径', placeholder: '默认 /' },
    { key: 'realm', label: 'DIGEST-MD5 Realm', placeholder: '默认使用服务端 challenge' },
    { key: 'digestURI', label: 'SASL digest-uri', placeholder: '默认 zookeeper/连接主机' }
  ],
  rocketmq: [
    { key: 'topic', label: 'Topic', placeholder: '只读可留空，写入须使用已有测试 Topic' },
    { key: 'producerGroup', label: '生产者组', placeholder: '默认 OPSHUB_PROBE' }
  ],
  rabbitmq: [
    { key: 'vhost', label: '虚拟主机', placeholder: '默认 /' },
    { key: 'queue', label: '已有队列', placeholder: '可选，仅查询状态' }
  ],
  mongodb: [
    { key: 'authSource', label: '认证库', placeholder: '默认 admin' },
    { key: 'authMechanism', label: '认证机制', options: [
      { label: '自动协商', value: '' },
      ...['SCRAM-SHA-1', 'SCRAM-SHA-256'].map(value => ({ label: value, value }))
    ] },
    { key: 'replicaSet', label: '副本集名称', placeholder: '可选' },
    { key: 'directConnection', label: '连接方式', options: [
      { label: '自动发现拓扑', value: '' },
      { label: '直连可达节点', value: 'true' }
    ] }
  ],
  tcp: [
    { key: 'defaultPort', label: '缺省端口', placeholder: '地址未带端口时使用，默认 80' },
    { key: 'retries', label: '失败重试次数', placeholder: '0-5，默认 1' }
  ]
}

const writeSupportedTypes: MiddlewareType[] = ['redis', 'kafka', 'rocketmq']

const running = ref(false)
const saving = ref(false)
const loadingTargets = ref(false)
const testingId = ref<number>()
const report = ref<MwReport>()
const targets = ref<MwTarget[]>([])
const histories = ref<MwTestHistory[]>([])
const historyTargetName = ref('')
const discoveryOpen = ref(false)
const discoveredSource = ref<{ target: MwDiscoveredTarget; clusterId: number }>()
const runAt = ref('')

const form = reactive({
  type: 'redis' as MiddlewareType,
  addrs: '',
  username: '',
  password: '',
  secret: '',
  tls: false,
  tlsInsecure: false,
  timeoutSeconds: 8,
  params: {} as Record<string, string>,
  addrMap: [] as MwAddrMap[],
  allowWrite: false,
  testKeyPrefix: ''
})

const currentParamFields = computed(() => (paramFields[form.type] || []).filter(field =>
  form.type !== 'redis' || !['masterName', 'sentinelUsername'].includes(field.key) || form.params.mode === 'sentinel'
))
const secretLabel = computed(() => {
  if (form.type === 'redis' && form.params.mode === 'sentinel') return 'Sentinel 密码'
  if (form.type === 'elasticsearch') return 'Bearer Token'
  if (form.type === 'rocketmq') return 'ACL SecurityToken（可选）'
  return ''
})
const supportsWrite = computed(() => writeSupportedTypes.includes(form.type))
const hasWarnings = computed(() => report.value?.stages.some(stage => stage.status === 'warn' || stage.status === 'fail'))
const failedStageCount = computed(() => report.value?.stages.filter(item => item.status === 'fail').length || 0)
const resultSummaryText = computed(() => {
  if (!report.value) {
    return '最近一次测试结果会显示在这里'
  }
  return `${formatDateTime(runAt.value)} · 共 ${report.value.stages.length} 个步骤`
})

const getAddrPlaceholder = (type: MiddlewareType) => {
  const map: Record<MiddlewareType, string> = {
    tcp: '每行一个地址，例如 10.110.177.248:34990',
    redis: '每行一个地址，例如 10.110.177.248:34990（Cluster 可填多个节点）',
    mysql: '每行一个地址，例如 10.110.177.248:33306',
    postgresql: '每行一个地址，例如 10.110.177.248:35432',
    kingbase: '每行一个地址，例如 10.110.177.248:54321',
    elasticsearch: '每行一个地址，例如 10.110.177.248:39200',
    kafka: '每行一个引导 Broker，默认端口 9092',
    zookeeper: '每行一个客户端地址，默认端口 2181',
    rocketmq: '每行一个 Remoting NameServer，默认端口 9876',
    rabbitmq: '每行一个 AMQP 地址，默认端口 5672，TLS 为 5671',
    mongodb: '每行一个节点地址，默认端口 27017'
  }
  return map[type] || '每行一个地址'
}

const cleanupLabel = (status: string) => {
  const map: Record<string, string> = {
    ok: '已清理',
    failed: '清理失败',
    retained: '按保留策略清理',
    skipped: '无需清理'
  }
  return map[status] || '-'
}

const formatDateTime = (value: string) => {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  const pad = (num: number) => String(num).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(
    date.getMinutes()
  )}:${pad(date.getSeconds())}`
}

const selectType = (type: MiddlewareType) => {
  if (form.type === type) return
  form.type = type
  form.params = {}
  form.username = ''
  form.password = ''
  form.secret = ''
  form.addrMap = []
  form.allowWrite = false
  discoveredSource.value = undefined
  report.value = undefined
}

const resetForm = () => {
  Object.assign(form, {
    type: 'redis' as MiddlewareType,
    addrs: '',
    username: '',
    password: '',
    secret: '',
    tls: false,
    tlsInsecure: false,
    timeoutSeconds: 8,
    params: {} as Record<string, string>,
    addrMap: [] as MwAddrMap[],
    allowWrite: false,
    testKeyPrefix: ''
  })
  report.value = undefined
  histories.value = []
  historyTargetName.value = ''
  discoveredSource.value = undefined
}

const parseAddrs = () =>
  form.addrs
    .split('\n')
    .map(item => item.trim())
    .filter(item => item !== '')

const buildPayload = (): MwProbePayload => ({
  type: form.type,
  addrs: parseAddrs(),
  username: form.username,
  password: form.password,
  secret: secretLabel.value ? form.secret : undefined,
  tls: form.tls,
  tlsInsecure: form.tlsInsecure,
  timeoutSeconds: form.timeoutSeconds,
  params: { ...form.params },
  addrMap: form.addrMap.filter(item => item.internal.trim() && item.external.trim()),
  allowWrite: supportsWrite.value && form.allowWrite,
  testKeyPrefix: form.testKeyPrefix
})

async function confirmWrite(type: MiddlewareType) {
  const message = type === 'redis'
    ? '将写入临时 Redis 键、回读并校验删除。确认继续？'
    : '将向指定的测试 Topic 写入一条消息。消息按服务端保留策略清理。确认继续？'
  try {
    await ElMessageBox.confirm(message, '写入确认', { type: 'warning', confirmButtonText: '确认写入', cancelButtonText: '取消' })
    return true
  } catch {
    return false
  }
}

const handleRun = async () => {
  if (!parseAddrs().length) {
    ElMessage.warning('请至少填写一个连接地址')
    return
  }
  if (form.allowWrite && !(await confirmWrite(form.type))) return

  running.value = true
  try {
    report.value = await runMiddlewareProbe(buildPayload())
    runAt.value = new Date().toISOString()
  } finally {
    running.value = false
  }
}

const handleSave = async () => {
  if (!parseAddrs().length) {
    ElMessage.warning('请至少填写一个连接地址')
    return
  }
  let name = ''
  try {
    const result = await ElMessageBox.prompt('请输入目标名称', '保存为测试目标', {
      confirmButtonText: '保存',
      cancelButtonText: '取消',
      inputValue: discoveredSource.value?.target.name,
      inputPlaceholder: '例如 生产 Redis 集群'
    })
    name = result.value?.trim() || ''
  } catch {
    return
  }
  if (!name) {
    ElMessage.warning('目标名称不能为空')
    return
  }

  saving.value = true
  try {
    const source = discoveredSource.value
    await createMiddlewareTarget({
      ...buildPayload(), name, source: source ? 'crd' : undefined,
      clusterId: source?.clusterId, namespace: source?.target.namespace, instanceName: source?.target.name
    })
    ElMessage.success('保存成功')
    await loadTargets()
  } finally {
    saving.value = false
  }
}

const loadTargets = async () => {
  loadingTargets.value = true
  try {
    targets.value = (await getMiddlewareTargets()) as unknown as MwTarget[]
  } finally {
    loadingTargets.value = false
  }
}

const applyTarget = (row: MwTarget) => {
  discoveredSource.value = undefined
  form.type = row.type
  form.addrs = row.addrs || ''
  form.username = row.username || ''
  form.password = ''
  form.secret = ''
  form.tls = !!row.tls
  form.tlsInsecure = !!row.tlsInsecure
  form.timeoutSeconds = row.timeoutSeconds || 8
  form.allowWrite = !!row.allowWrite
  form.testKeyPrefix = row.testKeyPrefix || ''
  form.params = {}
  if (row.params) {
    try {
      form.params = JSON.parse(row.params)
    } catch {
      form.params = {}
    }
  }
  form.addrMap = []
  if (row.addrMap) {
    try {
      form.addrMap = JSON.parse(row.addrMap)
    } catch {
      form.addrMap = []
    }
  }
  report.value = undefined
  ElMessage.success(row.password || row.secret ? '已载入目标参数，即时测试请重新填写凭证' : '已载入目标参数')
}

function applyDiscoveredTarget(target: MwDiscoveredTarget, clusterId: number) {
  resetForm()
  Object.assign(form, {
    type: target.type, addrs: target.addrs.join('\n'), params: { ...target.params },
    addrMap: target.addrMap.map(item => ({ ...item })), tls: target.tls
  })
  discoveredSource.value = { target, clusterId }
  if (target.note) ElMessage.warning(target.note)
}

const handleTestTarget = async (row: MwTarget) => {
  if (!row.id) {
    return
  }
  if (row.allowWrite && !(await confirmWrite(row.type))) return
  testingId.value = row.id
  try {
    report.value = await testMiddlewareTarget(row.id)
    runAt.value = new Date().toISOString()
    historyTargetName.value = row.name
    await loadHistories(row.id)
    await loadTargets()
  } finally {
    testingId.value = undefined
  }
}

const loadHistories = async (id: number) => {
  histories.value = (await getMiddlewareTargetHistories(id, { limit: 20 })) as unknown as MwTestHistory[]
}

const handleDeleteTarget = async (row: MwTarget) => {
  if (!row.id) {
    return
  }
  try {
    await ElMessageBox.confirm(`确认删除测试目标「${row.name}」及其历史记录？`, '删除确认', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消'
    })
  } catch {
    return
  }
  await deleteMiddlewareTarget(row.id)
  ElMessage.success('删除成功')
  await loadTargets()
}

onMounted(() => {
  loadTargets()
})
</script>

<style scoped>
.middleware-test-page {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.page-header,
.probe-console,
.result-section {
  background: #fff;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
}

.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: 18px 20px;
}

.page-title-group,
.header-actions,
.action-row,
.section-header,
.write-row {
  display: flex;
  align-items: center;
}

.page-title-group {
  gap: 16px;
}

.page-title-icon {
  width: 42px;
  height: 42px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  background: #F4F4F5;
  color: #18181B;
  font-size: 22px;
}

.page-title {
  margin: 0;
  color: #18181B;
  font-size: 22px;
  font-weight: 750;
  line-height: 1.3;
}

.page-subtitle,
.section-subtitle {
  margin: 4px 0 0;
  color: #71717A;
  font-size: 13px;
}

.probe-console {
  overflow: hidden;
}

.protocol-tabs {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  border-bottom: 1px solid #F4F4F5;
}

.protocol-tab {
  min-height: 76px;
  padding: 14px 18px;
  border: 0;
  border-right: 1px solid #F4F4F5;
  background: #FAFAFA;
  color: #3F3F46;
  text-align: left;
  cursor: pointer;
}

.protocol-tab:last-child {
  border-right: 0;
}

.protocol-tab span,
.protocol-tab em {
  display: block;
}

.protocol-tab span {
  color: #18181B;
  font-size: 15px;
  font-weight: 800;
}

.protocol-tab em {
  margin-top: 6px;
  color: #71717A;
  font-size: 12px;
  font-style: normal;
}

.protocol-tab.active {
  background: #F4F4F5;
  box-shadow: inset 0 -3px 0 #E4E4E7;
}

.probe-form-panel {
  padding: 18px;
}

.block-label {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 14px;
}

.block-label > span {
  color: #3F3F46;
  font-size: 13px;
  font-weight: 650;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.form-grid label {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}

.form-grid label > span {
  color: #3F3F46;
  font-size: 13px;
  font-weight: 650;
}

.suffix-input {
  display: flex;
  align-items: center;
  gap: 8px;
}

.suffix-input .el-input-number {
  flex: 1;
}

.suffix-input em {
  color: #71717A;
  font-style: normal;
  font-size: 13px;
}

.advanced-panel {
  margin-top: 16px;
  padding: 14px;
  border: 1px solid #F4F4F5;
  border-radius: 6px;
  background: #FAFAFA;
}

.advanced-title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 14px;
  color: #18181B;
  font-size: 14px;
  font-weight: 750;
}

.advanced-empty {
  margin: 0;
  color: #71717A;
  font-size: 13px;
}

.write-row {
  gap: 10px;
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px solid #F4F4F5;
  color: #3F3F46;
  font-size: 13px;
}

.map-collapse {
  margin-top: 14px;
}

.action-row {
  gap: 12px;
  margin-top: 16px;
}

.result-section {
  overflow: hidden;
}

.section-header {
  justify-content: space-between;
  gap: 16px;
  padding: 14px 16px;
  border-bottom: 1px solid #F4F4F5;
}

.section-title {
  margin: 0;
  color: #18181B;
  font-size: 16px;
  font-weight: 750;
}

.root-cause {
  margin: 14px 16px 0;
  padding: 12px 14px;
  border: 1px solid #FBC4C4;
  border-radius: 6px;
  background: #FEF0F0;
}

.root-cause strong {
  color: #F56C6C;
  font-size: 13px;
  font-weight: 750;
}

.root-cause p {
  margin: 6px 0 0;
  color: #3F3F46;
  font-size: 13px;
}

.result-cards {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  padding: 14px 16px;
  border-bottom: 1px solid #F4F4F5;
}

.result-card {
  min-height: 74px;
  padding: 14px;
  border: 1px solid #F4F4F5;
  border-radius: 6px;
  background: #FAFAFA;
}

.result-card span {
  color: #71717A;
  font-size: 13px;
}

.result-card strong {
  display: block;
  margin-top: 6px;
  color: #18181B;
  font-size: 24px;
  font-weight: 800;
}

.result-card strong.cleanup-text {
  font-size: 18px;
}

.result-empty {
  margin: 0;
  padding: 24px 16px;
  color: #71717A;
  font-size: 13px;
}

.modern-table {
  width: 100%;
}

@media (max-width: 900px) {
  .page-header,
  .action-row {
    flex-direction: column;
    align-items: stretch;
  }

  .protocol-tabs,
  .form-grid,
  .result-cards {
    grid-template-columns: 1fr;
  }
}
</style>
