<template>
  <div class="middleware-test-page">
    <UiPageHeader title="中间件连通性测试" subtitle="从平台后端发起连接，默认只读">
      <template #icon><el-icon><Connection /></el-icon></template>
      <template #actions>
        <el-button :disabled="probeBusy || saving" @click="discoveryOpen = true">从 Kubernetes 发现</el-button>
        <el-button :disabled="probeBusy || saving" @click="resetForm"><el-icon><RefreshLeft /></el-icon>重置</el-button>
      </template>
    </UiPageHeader>

    <div class="probe-console">
      <div class="protocol-tabs">
        <button
          v-for="item in typeOptions"
          :key="item.value"
          :title="item.desc"
          type="button"
          class="protocol-tab"
          :disabled="probeBusy || saving"
          :aria-pressed="form.type === item.value"
          :class="{ active: form.type === item.value }"
          @click="selectType(item.value)"
        >
          <span>{{ item.label }}</span>

        </button>
      </div>

      <div class="probe-form-panel">
        <div class="mb-4 flex flex-wrap items-center gap-3 rounded-md bg-slate-50 px-3 py-3">
          <el-radio-group v-if="form.type === 'redis'" :model-value="redisMode" aria-label="Redis 连接模式"
            :disabled="probeBusy || saving" @change="changeRedisMode">
            <el-radio-button value="standalone">单节点</el-radio-button>
            <el-radio-button value="cluster">Cluster</el-radio-button>
            <el-radio-button value="sentinel">Sentinel</el-radio-button>
          </el-radio-group>
          <p class="min-w-0 flex-1 basis-64 text-sm leading-6 text-slate-600">{{ connectionHint }}</p>
        </div>
        <label class="block-label">
          <span>{{ addressLabel }}（每行一个）</span>
          <el-input
            v-model="form.addrs"
            type="textarea"
            :autosize="{ minRows: 1, maxRows: 6 }"
            :placeholder="getAddrPlaceholder(form.type)"
          />
        </label>

        <div class="form-grid">
          <label v-if="form.type !== 'tcp'">
            <span>{{ form.type === 'rocketmq' ? 'AccessKey' : sentinel ? '数据节点用户名' : '用户名' }}</span>
            <el-input v-model="form.username" :placeholder="usernamePlaceholder" clearable />
          </label>
          <label v-if="form.type !== 'tcp'">
            <span>{{ form.type === 'rocketmq' ? 'SecretKey' : sentinel ? '数据节点密码' : '密码' }}</span>
            <el-input v-model="form.password" type="password" show-password :placeholder="form.type === 'rabbitmq' ? '使用测试账号密码' : '无认证可留空'" clearable />
          </label>
          <label v-if="sentinel">
            <span>Sentinel 主库名（必填）</span>
            <el-input v-model.trim="form.params.masterName" placeholder="如 mymaster" />
          </label>
          <label v-if="secretLabel">
            <span>{{ secretLabel }}</span>
            <el-input v-model="form.secret" type="password" show-password clearable />
          </label>
        </div>
        <details class="advanced-panel" :key="form.type + redisMode" ref="optionsPanel">
          <summary class="cursor-pointer text-sm font-medium">
            连接选项 · {{ form.timeoutSeconds }} 秒 · {{ form.tls ? (form.tlsInsecure ? 'TLS 跳过校验' : 'TLS') : '未启用 TLS' }}
            <span v-if="form.allowWrite" class="text-amber-700"> · 允许写入</span>
            <span v-else>{{ supportsWrite ? ' · 只读（可选写入）' : ' · 只读' }}</span>
          </summary>
          <div class="form-grid mt-3">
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
            <label v-if="form.tls">
              <span>TLS 服务名（可选）</span>
              <el-input v-model.trim="form.params.tlsServerName" placeholder="证书中的 DNS 名" clearable />
            </label>
            <label v-for="field in currentParamFields" :key="field.key">
              <span>{{ field.label }}</span>
              <el-select v-if="field.options" v-model="form.params[field.key]">
                <el-option v-for="opt in field.options" :key="opt.value" :label="opt.label" :value="opt.value" />
              </el-select>
              <el-input v-else v-model="form.params[field.key]" :placeholder="field.placeholder" clearable />
            </label>
          </div>

          <div v-if="supportsWrite" class="write-row">
            <el-switch v-model="form.allowWrite" />
            <span>{{ form.type === 'redis' ? '允许写入临时测试键并校验清理' : '允许向已存在的专用 Topic 发送测试消息' }}</span>
          </div>
        </details>

        <details v-if="supportsMapping" ref="mapPanel" class="mt-3 rounded-md border border-zinc-200 px-3 py-2">
          <summary class="cursor-pointer text-sm font-medium">{{ nodeLabel }} 地址映射 · {{ form.addrMap.length }} 条</summary>
          <MwAddrMapEditor v-model="form.addrMap" :node-label="nodeLabel" />
        </details>

        <div class="action-row">
          <el-button type="primary" size="large" :disabled="probeBusy || saving" :loading="running" @click="handleRun">
            <el-icon><VideoPlay /></el-icon>
            开始测试
          </el-button>
          <el-button size="large" :disabled="probeBusy || saving" :loading="saving" @click="handleSave">
            <el-icon><DocumentAdd /></el-icon>
            保存为目标
          </el-button>
        </div>
      </div>
    </div>

    <div v-if="report" ref="resultPanel" class="result-section" aria-live="polite">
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

        <div class="flex flex-wrap gap-x-5 gap-y-2 px-4 pt-3 text-sm tabular-nums">
          <strong>{{ report.totalMs }} ms</strong>
          <span v-for="item in portCounts" :key="item.name" :class="{ 'text-amber-700': item.ok < item.total }">
            {{ item.name }} · {{ item.ok }}/{{ item.total }} 可达
          </span>
          <span v-if="warningCount" class="text-amber-700">告警 {{ warningCount }} 步</span>
          <span v-if="failedStageCount" class="text-rose-700">失败 {{ failedStageCount }} 步</span>
          <span v-if="report.cleanupStatus && report.cleanupStatus !== 'skipped'">{{ cleanupLabel(report.cleanupStatus) }}</span>
        </div>
        <div v-if="missingMappings.length" class="mx-4 mt-3 flex flex-wrap items-center gap-3 rounded-md bg-amber-50 p-3 text-sm">
          <span>{{ missingMappings.length }} 个内部地址未映射，请核对外部入口</span>
          <el-button size="small" :disabled="probeBusy || saving" @click="fillMappings">带入映射表</el-button>
        </div>
        <MwStageList :stages="report.stages" />
      </template>
    </div>

    <div class="result-section">
      <div class="section-header">
        <div>
          <h3 class="section-title">已保存目标</h3>
          <p class="section-subtitle">口令加密存储，列表中不展示明文</p>
        </div>
        <el-button :loading="loadingTargets" @click="loadTargets"><el-icon><Refresh /></el-icon>刷新</el-button>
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
            <el-tag v-if="row.lastResult" :type="targetStatus(row.lastResult).type" effect="light">
              {{ targetStatus(row.lastResult).label }}
            </el-tag>
            <span v-else>-</span>
          </template>
        </el-table-column>
        <el-table-column label="上次测试时间" width="180">
          <template #default="{ row }">{{ row.lastTestAt ? formatDateTime(row.lastTestAt) : '-' }}</template>
        </el-table-column>
        <el-table-column label="操作" width="285" align="center">
          <template #default="{ row }">
            <el-button size="small" type="primary" plain :disabled="probeBusy || saving || deletingIds.has(row.id)"
              :loading="testingId === row.id" @click="handleTestTarget(row)">
              测试
            </el-button>
            <el-button size="small" plain @click="loadHistories(row)">历史</el-button>
            <el-button size="small" plain :disabled="probeBusy || saving" @click="applyTarget(row)">载入</el-button>
            <el-button size="small" type="danger" plain :disabled="testingId === row.id || deletingIds.has(row.id)"
              @click="handleDeleteTarget(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <div v-if="historyTarget" class="result-section">
      <div class="section-header">
        <div>
          <h3 class="section-title">测试历史</h3>
          <p class="section-subtitle">{{ historyTarget.name }}</p>
        </div>
      </div>
      <el-table :data="histories" v-loading="loadingHistory" class="modern-table" :header-cell-style="tableHeaderStyle" empty-text="暂无历史">
        <el-table-column type="expand">
          <template #default="{ row }">
            <MwStageList v-if="row.parsedStages.length" :stages="row.parsedStages" />
            <p v-else class="result-empty">该记录暂无步骤明细</p>
          </template>
        </el-table-column>
        <el-table-column label="时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.checkedAt) }}</template>
        </el-table-column>
        <el-table-column label="结果" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="row.success ? (row.hasWarnings ? 'warning' : 'success') : 'danger'" effect="light">
              {{ row.success ? (row.hasWarnings ? '有告警' : '成功') : '失败' }}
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
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Connection, DocumentAdd, Refresh, RefreshLeft, VideoPlay } from '@element-plus/icons-vue'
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
  type MwStage,
  type MwTarget,
  type MwTestHistory
} from '@/api/monitor-middleware-probe'
import UiPageHeader from '@/components/ui/UiPageHeader.vue'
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
  { label: 'Nacos', value: 'nacos', desc: '认证 / 服务发现 / 实例健康' },
  { label: 'TCP', value: 'tcp', desc: '通用端口连通性' }
]

const paramFields: Partial<Record<MiddlewareType, ParamField[]>> = {
  redis: [
    { key: 'db', label: 'DB 序号', placeholder: '默认 0' },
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
  nacos: [
    { key: 'apiVersion', label: 'Nacos API 版本', options: [
      { label: '2.x OpenAPI', value: 'v2' }, { label: '3.x Client API', value: 'v3' }
    ] },
    { key: 'pathPrefix', label: 'API 路径前缀', placeholder: '默认 /nacos，根路径填 /' },
    { key: 'namespaceId', label: '命名空间 ID', placeholder: '默认 public，填写 ID 而非名称' },
    { key: 'groupName', label: '服务分组', placeholder: '默认 DEFAULT_GROUP' },
    { key: 'serviceName', label: '服务名', placeholder: '3.x 必填，2.x 留空查询服务数量' },
    { key: 'grpcPort', label: '客户端 gRPC 端口（可选）', placeholder: '仅测 TCP，如 9848 或实际映射端口' }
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
let targetsRequest = 0
const testingId = ref<number>()
const probeBusy = computed(() => running.value || testingId.value != null)
const deletingIds = reactive(new Set<number>())
const report = ref<MwReport>()
const targets = ref<MwTarget[]>([])
const histories = ref<Array<MwTestHistory & { parsedStages: MwStage[]; hasWarnings: boolean }>>([])
const historyTarget = ref<{ id: number; name: string }>()
const loadingHistory = ref(false)
let historyRequest = 0
const discoveryOpen = ref(false)
const discoveredSource = ref<{ target: MwDiscoveredTarget; clusterId: number }>()
const runAt = ref('')
const resultTarget = ref('')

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

const redisMode = computed(() => form.params.mode || 'standalone')
const sentinel = computed(() => form.type === 'redis' && redisMode.value === 'sentinel')
const supportsMapping = computed(() => ['kafka', 'rocketmq', 'mongodb'].includes(form.type)
  || (form.type === 'redis' && redisMode.value !== 'standalone'))
const nodeLabel = computed(() => {
  if (form.type === 'mongodb') return '副本集成员'
  if (form.type === 'redis') return sentinel.value ? '主库' : '分片节点'
  return 'Broker'
})
const optionsPanel = ref<HTMLDetailsElement>()
function showLoadedOptions() {
  nextTick(() => {
    if (optionsPanel.value) optionsPanel.value.open = sentinel.value || form.tls || form.allowWrite ||
      Object.entries(form.params).some(([key, value]) =>
        key !== 'mode' && !(key === 'apiVersion' && value === 'v2') && !!value)
  })
}
const mapPanel = ref<HTMLDetailsElement>()
const resultPanel = ref<HTMLElement>()
const testedForm = ref('')
const connectionKey = () => JSON.stringify([form.type, form.addrs, form.params, form.tls])
const missingMappings = computed(() => {
  if (!supportsMapping.value || testedForm.value !== connectionKey() || report.value?.type !== form.type) return []
  const known = new Set(form.addrMap.map(row => row.internal.trim()))
  const missing = new Set<string>()
  for (const stage of report.value.stages) {
    const addresses = stage.fields?.unmappedUnreachable
    if (!Array.isArray(addresses)) continue
    for (const addr of addresses) {
      if (typeof addr === 'string' && addr && !known.has(addr)) missing.add(addr)
    }
  }
  return [...missing]
})
async function fillMappings() {
  const brokers = report.value?.stages.find(stage => stage.fields?.brokers)?.fields?.brokers
  if (form.addrMap.length + missingMappings.value.length > 256) {
    ElMessage.warning('最多支持 256 条映射，请先整理已有映射')
    return
  }
  for (const internal of missingMappings.value) {
    const label = brokers?.[internal]
    form.addrMap.push({ internal, external: '', remark: typeof label === 'string' ? label : '' })
  }
  if (mapPanel.value) mapPanel.value.open = true
  await nextTick()
  mapPanel.value?.scrollIntoView({ block: 'center' })
}
const addressLabel = computed(() => {
  if (sentinel.value) return '哨兵地址'
  if (form.type === 'redis' && redisMode.value === 'cluster') return '集群种子节点'
  if (form.type === 'kafka') return '引导 Broker'
  if (form.type === 'rocketmq') return 'NameServer 地址'
  return '连接地址'
})
const connectionHint = computed(() => {
  if (sentinel.value) return '填写哨兵端口（默认 26379）和主库名。哨兵与数据节点独立认证，发现主库后还会连接数据端口。'
  if (form.type === 'redis' && redisMode.value === 'cluster') return '填写种子节点（默认 6379）。仅使用 DB 0，发现分片后如内部地址不可达，请配置地址映射。'
  const hints: Record<MiddlewareType, string> = {
    redis: '直连数据端口（默认 6379）。多地址会检查各端口，仅在首个可达入口执行 Redis 命令。',
    mysql: '填写业务入口或代理地址（默认 3306）。检查各端口后，仅登录首个可达入口并查询版本。',
    postgresql: '填写数据库入口（默认 5432）。仅登录首个可达入口，主备节点请分别验证。',
    kingbase: '填写金仓数据库入口（默认 54321）。仅登录首个可达入口，请核对实际库名。',
    elasticsearch: '填写 REST 端口（默认 9200），在首个可达入口查询集群健康。代理路径单独填写。',
    kafka: '填写引导 Broker。获取元数据后会连接通告地址，内外网地址不一致时请配置映射。',
    zookeeper: '填写客户端端口（默认 2181）。在首个可达节点建立会话并检查指定路径。',
    rocketmq: '填写 NameServer（默认 9876）。查询路由后再连接 Broker，请核对通告地址。',
    rabbitmq: '使用 AMQP 端口，默认 5672，TLS 默认 5671。请核对虚拟主机，管理页面端口不适用。',
    mongodb: '自动发现可填写多个种子节点。选择直连时仅连接首个可达节点。',
    nacos: '使用 API 入口，默认 8848。仅查询首个可达入口，按版本选择接口。匿名访问请留空账号和密码，认证时建议开启 TLS。',
    tcp: '仅检查各地址的端口和可选 TLS 握手，不执行数据库登录。'
  }
  return hints[form.type]
})
function changeRedisMode(value: string | number | boolean | undefined) {
  const mode = String(value)
  if (mode === redisMode.value) return
  if (sentinel.value || mode === 'sentinel') form.addrs = ''
  form.params.mode = mode
  showLoadedOptions()
  if (mode === 'cluster') delete form.params.db
  delete form.params.masterName
  delete form.params.sentinelUsername
  form.secret = ''
  form.addrMap = []
  form.allowWrite = false
  discoveredSource.value = undefined
  report.value = undefined
}
const currentParamFields = computed(() => (paramFields[form.type] || []).filter(field => {
  if (form.type !== 'redis') return true
  if (field.key === 'db') return redisMode.value !== 'cluster'
  return sentinel.value
}))
const secretLabel = computed(() => {
  if (form.type === 'redis' && form.params.mode === 'sentinel') return 'Sentinel 密码'
  if (form.type === 'elasticsearch') return 'Bearer Token'
  if (form.type === 'rocketmq') return 'ACL SecurityToken（可选）'
  return ''
})
const supportsWrite = computed(() => writeSupportedTypes.includes(form.type))
const usernamePlaceholder = computed(() => {
  if (form.type === 'rabbitmq') return '账号密码均留空时使用 guest 默认凭证'
  if (form.type === 'postgresql') return '默认 postgres'
  if (form.type === 'kingbase') return '默认 system'
  return '无认证可留空'
})
const hasWarnings = computed(() => report.value?.stages.some(stage => stage.status === 'warn' || stage.status === 'fail'))
const warningCount = computed(() => report.value?.stages.filter(stage => stage.status === 'warn').length || 0)
const portCounts = computed(() => (report.value?.stages ?? []).flatMap(({ name, fields }) =>
  typeof fields?.reachable === 'number' && typeof fields.total === 'number'
    ? [{ name, ok: fields.reachable, total: fields.total }] : []))
watch(report, async value => {
  if (!value) return
  await nextTick()
  resultPanel.value?.scrollIntoView({ block: 'start' })
})
const failedStageCount = computed(() => report.value?.stages.filter(item => item.status === 'fail').length || 0)
const resultSummaryText = computed(() => {
  if (!report.value) {
    return '最近一次测试结果会显示在这里'
  }
  return `${resultTarget.value} · ${formatDateTime(runAt.value)} · 共 ${report.value.stages.length} 个步骤`
})

const getAddrPlaceholder = (type: MiddlewareType) => {
  const map: Record<MiddlewareType, string> = {
    nacos: 'nacos.example.net:8848，每行一个 API 入口',
    tcp: '每行一个地址，例如 10.110.177.248:34990',
    redis: sentinel.value ? 'sentinel.example.net:26379' : 'redis.example.net:6379',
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

function targetStatus(status: string): { type: 'success' | 'warning' | 'danger'; label: string } {
  if (status === 'normal') return { type: 'success', label: '正常' }
  if (status === 'warning') return { type: 'warning', label: '有告警' }
  return { type: 'danger', label: '异常' }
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
  form.addrs = ''
  form.tls = false
  form.tlsInsecure = false
  form.params = type === 'nacos' ? { apiVersion: 'v2' } : {}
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
  clearHistory()
  showLoadedOptions()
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
  tlsInsecure: form.tls && form.tlsInsecure,
  timeoutSeconds: form.timeoutSeconds,
  params: { ...form.params },
  addrMap: (supportsMapping.value ? form.addrMap : []).filter(item => item.internal.trim() || item.external.trim()).map(item => ({ ...item })),
  allowWrite: supportsWrite.value && form.allowWrite,
  testKeyPrefix: form.testKeyPrefix
})

function describeTarget(name: string, addrs: string[]) {
  const first = addrs[0]
  return first ? `${name} · ${first}${addrs.length > 1 ? ` 等 ${addrs.length} 个入口` : ''}` : name
}

async function confirmWrite(type: MiddlewareType, target: string, topic?: string) {
  const message = type === 'redis'
    ? `目标 ${target}。将写入临时 Redis 键、回读并校验删除。确认继续？`
    : `目标 ${target}${topic ? `，Topic ${topic}` : ''}。将写入一条测试消息，由服务端保留策略清理。确认继续？`
  try {
    await ElMessageBox.confirm(message, '写入确认', { type: 'warning', confirmButtonText: '确认写入', cancelButtonText: '取消' })
    return true
  } catch {
    return false
  }
}

function validatedPayload() {
  if (sentinel.value && !form.params.masterName?.trim()) {
    ElMessage.warning('请填写 Sentinel 主库名')
    return
  }
  if (supportsMapping.value && form.addrMap.some(row => !!row.internal.trim() !== !!row.external.trim())) {
    if (mapPanel.value) mapPanel.value.open = true
    ElMessage.warning('请补全内部和外部地址，或删除未使用的映射')
    return
  }
  const payload = buildPayload()
  if (!payload.addrs.length) {
    ElMessage.warning('请至少填写一个连接地址')
    return
  }
  return payload
}

const handleRun = async () => {
  if (probeBusy.value || saving.value) return
  const payload = validatedPayload()
  if (!payload) return
  const label = describeTarget(payload.type, payload.addrs)
  running.value = true
  try {
    if (payload.allowWrite && !(await confirmWrite(payload.type, label, payload.params?.topic))) return
    report.value = undefined
    testedForm.value = connectionKey()
    const result = await runMiddlewareProbe(payload)
    resultTarget.value = label
    runAt.value = new Date().toISOString()
    report.value = result
  } finally {
    running.value = false
  }
}

const handleSave = async () => {
  if (saving.value || probeBusy.value) return
  const payload = validatedPayload()
  if (!payload) return
  const source = discoveredSource.value
  saving.value = true
  try {
    let name: string
    try {
      const result = await ElMessageBox.prompt('请输入目标名称', '保存为测试目标', {
        confirmButtonText: '保存',
        cancelButtonText: '取消',
        inputValue: source?.target.name,
        inputPlaceholder: '例如 生产 Redis 集群',
        inputValidator: value => Boolean(value?.trim()) || '目标名称不能为空'
      })
      name = result.value.trim()
    } catch {
      return
    }
    await createMiddlewareTarget({
      ...payload, name, source: source ? 'crd' : undefined,
      clusterId: source?.clusterId, namespace: source?.target.namespace, instanceName: source?.target.name
    })
    ElMessage.success('保存成功')
    await loadTargets()
  } finally {
    saving.value = false
  }
}

const loadTargets = async () => {
  const request = ++targetsRequest
  loadingTargets.value = true
  try {
    const rows = await getMiddlewareTargets()
    if (request === targetsRequest) targets.value = rows
  } finally {
    if (request === targetsRequest) loadingTargets.value = false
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
      const value = JSON.parse(row.params)
      if (value && typeof value === 'object' && !Array.isArray(value)) form.params = value
    } catch {
      form.params = {}
    }
  }
  if (form.type === 'nacos') form.params.apiVersion ||= 'v2'
  form.addrMap = []
  if (row.addrMap) {
    try {
      const value = JSON.parse(row.addrMap)
      if (Array.isArray(value)) form.addrMap = value.filter(item => item && typeof item.internal === 'string' && typeof item.external === 'string')
    } catch {
      form.addrMap = []
    }
  }
  report.value = undefined
  showLoadedOptions()
  ElMessage.success(row.password || row.secret ? '已载入目标参数，即时测试请重新填写凭证' : '已载入目标参数')
}

function applyDiscoveredTarget(target: MwDiscoveredTarget, clusterId: number) {
  resetForm()
  Object.assign(form, {
    type: target.type, addrs: (target.addrs ?? []).join('\n'), params: { ...target.params },
    addrMap: (target.addrMap ?? []).map(item => ({ ...item })), tls: target.tls
  })
  if (form.type === 'nacos') form.params.apiVersion ||= 'v2'
  discoveredSource.value = { target, clusterId }
  showLoadedOptions()
  if (target.note) ElMessage.warning(target.note)
}

const handleTestTarget = async (row: MwTarget) => {
  const id = row.id
  if (!id || probeBusy.value || saving.value || deletingIds.has(id)) return
  const label = describeTarget(row.name, row.addrs.split('\n'))
  testingId.value = id
  try {
    let confirmation: { confirmWrite: true; probeRevision: string } | undefined
    if (row.allowWrite) {
      if (!row.probeRevision) {
        ElMessage.warning('目标版本缺失，请刷新列表后重试')
        return
      }
      if (!(await confirmWrite(row.type, label))) return
      confirmation = { confirmWrite: true, probeRevision: row.probeRevision }
    }
    report.value = undefined
    testedForm.value = ''
    const result = await testMiddlewareTarget(id, confirmation)
    resultTarget.value = label
    runAt.value = new Date().toISOString()
    report.value = result
    if (result.historySaved && historyTarget.value?.id === id) await loadHistories(row)
    await loadTargets()
  } finally {
    testingId.value = undefined
  }
}

function clearHistory() {
  historyRequest++
  historyTarget.value = undefined
  histories.value = []
  loadingHistory.value = false
}

function historyStages(raw?: string): MwStage[] {
  if (!raw) return []
  try {
    const stages = JSON.parse(raw)
    return Array.isArray(stages) ? stages.filter(stage => stage && typeof stage.key === 'string') : []
  } catch {
    return []
  }
}

const loadHistories = async (row: MwTarget) => {
  if (!row.id) return
  const request = ++historyRequest
  historyTarget.value = { id: row.id, name: row.name }
  histories.value = []
  loadingHistory.value = true
  try {
    const records = await getMiddlewareTargetHistories(row.id, { limit: 50 })
    if (request !== historyRequest) return
    histories.value = records.map(record => {
      const parsedStages = historyStages(record.stages)
      return {
        ...record,
        parsedStages,
        hasWarnings: record.cleanupStatus === 'failed' || parsedStages.some(stage => stage.status === 'warn')
      }
    })
  } finally {
    if (request === historyRequest) loadingHistory.value = false
  }
}

const handleDeleteTarget = async (row: MwTarget) => {
  const id = row.id
  if (!id || testingId.value === id || deletingIds.has(id)) return
  deletingIds.add(id)
  try {
    try {
      await ElMessageBox.confirm(`确认删除测试目标「${row.name}」及其历史记录？`, '删除确认', {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消'
      })
    } catch {
      return
    }
    await deleteMiddlewareTarget(id)
    if (historyTarget.value?.id === id) clearHistory()
    ElMessage.success('删除成功')
    await loadTargets()
  } finally {
    deletingIds.delete(id)
  }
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

.probe-console,
.result-section {
  background: var(--saas-surface);
  border: 1px solid var(--saas-border);
  border-radius: 6px;
  scroll-margin-top: 12px;
  overflow-wrap: anywhere;
}
.action-row, .section-header, .write-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
}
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
  grid-template-columns: repeat(auto-fit, minmax(min(120px, 100%), 1fr));
  border-bottom: 1px solid #F4F4F5;
}

.protocol-tab {
  min-height: 38px;
  padding: 10px 12px;
  border: 0;
  border-right: 1px solid #F4F4F5;
  background: #FAFAFA;
  color: #3F3F46;
  text-align: center;
  cursor: pointer;
}

.protocol-tab:last-child {
  border-right: 0;
}

.protocol-tab span {
  font-size: 14px;
  font-weight: 600;
}
.protocol-tab.active {
  background: var(--el-color-primary-light-9);
  box-shadow: inset 0 -3px 0 var(--el-color-primary);
}

.protocol-tab:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: -3px;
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

.write-row {
  gap: 10px;
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px solid #F4F4F5;
  color: #3F3F46;
  font-size: 13px;
}

.action-row {
  flex-wrap: wrap;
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

.modern-table {
  width: 100%;
}

@media (max-width: 900px) {


  .protocol-tabs {
    grid-template-columns: repeat(auto-fit, minmax(min(110px, 100%), 1fr));
    overflow-wrap: anywhere;
  }

  .action-row :deep(.el-button) {
    margin-left: 0;
  }

  .form-grid {
    grid-template-columns: 1fr;
  }
}
</style>
