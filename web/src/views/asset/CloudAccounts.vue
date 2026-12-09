<template>
  <div class="cloud-accounts-page">
    <!-- 页面标题和操作按钮 -->
    <div class="page-header">
      <div class="page-title-group">
        <div class="page-title-icon">
          <el-icon><Cloudy /></el-icon>
        </div>
        <div>
          <h2 class="page-title">云账号管理</h2>
          <p class="page-subtitle">管理云平台账号，用于导入云主机</p>
        </div>
      </div>
      <div class="header-actions">
        <el-button @click="handleSyncAllAccounts" :loading="syncAllLoading" class="black-button">
          <el-icon style="margin-right: 6px;"><Refresh /></el-icon>
          同步全部账号
        </el-button>
        <el-button @click="showExcelImportDialog = true" class="black-button">
          <el-icon style="margin-right: 6px;"><Upload /></el-icon>
          导入账号 (Excel)
        </el-button>
        <el-button @click="handleAdd" class="black-button">
          <el-icon style="margin-right: 6px;"><Plus /></el-icon>
          新增账号
        </el-button>
      </div>
    </div>

    <!-- 搜索栏 -->
    <div class="search-bar">
      <div class="search-inputs">
        <el-input
          v-model="searchForm.keyword"
          placeholder="搜索账号名称..."
          clearable
          class="search-input"
        >
          <template #prefix>
            <el-icon class="search-icon"><Search /></el-icon>
          </template>
        </el-input>

        <el-select
          v-model="searchForm.provider"
          placeholder="云厂商"
          clearable
          class="search-input"
        >
          <el-option label="全部" value="" />
          <el-option label="阿里云" value="aliyun" />
          <el-option label="腾讯云" value="tencent" />
          <el-option label="京东云" value="jdcloud" />
          <el-option label="UCloud/专有云" value="ucloud" />
        </el-select>

        <el-select
          v-model="searchForm.status"
          placeholder="状态"
          clearable
          class="search-input"
        >
          <el-option label="全部" value="" />
          <el-option label="启用" :value="1" />
          <el-option label="禁用" :value="0" />
        </el-select>
      </div>

      <div class="search-actions">
        <el-button class="reset-btn" @click="handleReset">
          <el-icon style="margin-right: 4px;"><RefreshLeft /></el-icon>
          重置
        </el-button>
      </div>
    </div>

    <!-- 账号列表 -->
    <div class="table-wrapper">
      <el-table :data="filteredAccountList" v-loading="loading" stripe class="modern-table" :header-cell-style="{ background: '#fafbfc', color: '#606266', fontWeight: '600' }">
        <el-table-column label="账号名称" prop="name" min-width="150" />
        <el-table-column label="云厂商" align="center" width="140">
          <template #default="{ row }">
            <el-tag :type="getProviderType(row.provider)">
              {{ row.providerText }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="专有云网关 / 区域" min-width="200" show-overflow-tooltip>
          <template #default="{ row }">
            <div v-if="row.baseUrl || row.region" class="gateway-region-cell">
              <div v-if="row.baseUrl" class="gateway-url">{{ row.baseUrl }}</div>
              <div v-if="row.region" class="region-text">{{ row.region }}</div>
            </div>
            <span v-else class="text-muted">-</span>
          </template>
        </el-table-column>
        <el-table-column label="备注" prop="description" min-width="150" show-overflow-tooltip>
          <template #default="{ row }">
            <span v-if="row.description">{{ row.description }}</span>
            <span v-else class="text-muted">-</span>
          </template>
        </el-table-column>
        <el-table-column label="Access Key" min-width="140">
          <template #default="{ row }">
            <span class="access-key">************</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" align="center" width="80">
          <template #default="{ row }">
            <el-switch
              v-model="row.status"
              :active-value="1"
              :inactive-value="0"
              @change="handleStatusChange(row)"
            />
          </template>
        </el-table-column>
        <el-table-column label="创建时间" prop="createTime" width="180" />
        <el-table-column label="操作" width="150" align="center" fixed="right">
          <template #default="{ row }">
            <el-button
              link
              type="success"
              :disabled="row.status === 0"
              :loading="syncingId === row.id"
              @click="handleSyncAccount(row)"
              title="一键同步主机"
            >
              <el-icon><Refresh /></el-icon>
            </el-button>
            <el-button
              link
              :type="row.status === 1 ? 'primary' : 'info'"
              :disabled="row.status === 0"
              @click="handleImportHost(row)"
              title="导入主机"
            >
              <el-icon><Upload /></el-icon>
            </el-button>
            <el-button link type="primary" @click="handleEdit(row)" title="编辑">
              <el-icon><Edit /></el-icon>
            </el-button>
            <el-button link type="danger" @click="handleDelete(row)" title="删除">
              <el-icon><Delete /></el-icon>
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <!-- 新增/编辑对话框 -->
    <el-dialog
      v-model="dialogVisible"
      :title="isEdit ? '编辑云账号' : '新增云账号'"
      width="70%"
      :style="{ maxWidth: '800px' }"
      @close="handleDialogClose"
      class="account-dialog"
    >
      <div class="dialog-content">
        <el-form :model="form" :rules="rules" ref="formRef" label-width="120px" class="account-form">
          <!-- 云厂商选择 -->
          <el-form-item label="云厂商" prop="provider" required>
            <div class="provider-options-inline">
              <div
                v-for="provider in providers"
                :key="provider.value"
                :class="['provider-option', { active: form.provider === provider.value }]"
                @click="form.provider = provider.value"
              >
                <span class="provider-short">{{ provider.short }}</span>
                <span class="provider-name">{{ provider.label }}</span>
              </div>
            </div>
          </el-form-item>

          <el-form-item label="账号名称" prop="name">
            <el-input v-model="form.name" placeholder="如：生产环境阿里云账号" />
          </el-form-item>

          <el-form-item v-if="form.provider === 'ucloud'" label="专有云网关" prop="baseUrl">
            <el-input v-model="form.baseUrl" placeholder="如：https://api.cacs.changan.com.cn (默认为空使用公网)" clearable />
          </el-form-item>

          <template v-if="!isEdit">
            <el-form-item label="Access Key" prop="accessKey">
              <el-input v-model="form.accessKey" placeholder="请输入 Access Key ID" />
            </el-form-item>

            <el-form-item label="Secret Key" prop="secretKey">
              <el-input v-model="form.secretKey" type="password" show-password placeholder="请输入 Access Key Secret" />
            </el-form-item>
          </template>

          <el-alert v-else type="info" :closable="false" style="margin-bottom: 20px;">
            <template #title>
              <span style="font-size: 13px;">如需修改 Access Key 或 Secret Key，请删除后重新创建账号</span>
            </template>
          </el-alert>

          <el-form-item label="默认区域">
            <el-select v-model="form.region" placeholder="选择默认区域" filterable style="width: 100%">
              <el-option v-for="region in currentRegions" :key="region.value" :label="region.label" :value="region.value" />
            </el-select>
          </el-form-item>

          <el-form-item label="备注">
            <el-input v-model="form.description" type="textarea" :rows="2" placeholder="可选，填写备注信息" />
          </el-form-item>

          <el-form-item label="状态">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">启用</el-radio>
              <el-radio :value="0">禁用</el-radio>
            </el-radio-group>
          </el-form-item>
        </el-form>
      </div>
      <template #footer>
        <div class="dialog-footer">
          <el-button @click="dialogVisible = false">取消</el-button>
          <el-button type="primary" @click="handleSubmit" :loading="submitting">
            {{ isEdit ? '保存修改' : '创建账号' }}
          </el-button>
        </div>
      </template>
    </el-dialog>

    <!-- 导入云主机对话框 -->
    <el-dialog
      v-model="importDialogVisible"
      title="导入云主机"
      width="70%"
      :style="{ maxWidth: '1200px' }"
      @close="handleImportDialogClose"
      class="import-dialog"
    >
      <el-form :model="importForm" label-width="100px" class="import-form">
        <div class="form-row">
          <el-form-item label="云账号" class="form-item-full">
            <el-select v-model="importForm.accountId" placeholder="请选择云账号" style="width: 100%" @change="handleAccountChange">
              <el-option v-for="acc in enabledAccountList" :key="acc.id" :label="acc.name" :value="acc.id">
                <span>{{ acc.name }}</span>
                <el-tag :type="getProviderType(acc.provider)" size="small" style="margin-left: 8px;">
                  {{ acc.providerText }}
                </el-tag>
              </el-option>
            </el-select>
          </el-form-item>
        </div>
        <div class="form-row">
          <el-form-item label="区域" class="form-item-half">
            <el-select v-model="importForm.region" placeholder="请选择区域" style="width: 100%" filterable>
              <el-option v-for="region in regions" :key="region.value" :label="region.label" :value="region.value" />
            </el-select>
          </el-form-item>
          <el-form-item label="所属分组" class="form-item-half">
            <el-tree-select
              v-model="importForm.groupId"
              :data="groupTreeOptions"
              :props="{ value: 'id', label: 'name', children: 'children' }"
              clearable
              check-strictly
              placeholder="可选，不选则归入未分组"
              style="width: 100%"
            />
          </el-form-item>
        </div>
      </el-form>

      <div v-loading="loadingInstances" class="instances-container">
        <el-alert v-if="!selectedAccount" title="请先选择云账号" type="info" :closable="false" />
        <el-alert v-else-if="!importForm.region" title="请选择区域" type="info" :closable="false" />
        <div v-else-if="cloudHosts.length === 0" class="empty-instances">
          <el-empty description="该区域下没有可导入的云主机" />
        </div>
        <div v-else class="instances-list">
          <div class="instances-header">
            <div class="instances-info">
              <span class="instances-count">找到 <strong>{{ filteredCloudHosts.length }}</strong> 台云主机<span v-if="instanceKeyword" class="text-muted" style="font-size: 12px; margin-left: 6px;">(共 {{ cloudHosts.length }} 台)</span></span>
              <span class="instances-region">当前范围: {{ importForm.region === 'all' ? '全部地域（已融合弹性EIP与多项目）' : importForm.region }}</span>
            </div>
            <div style="display: flex; align-items: center; gap: 12px;">
              <el-input
                v-model="instanceKeyword"
                placeholder="过滤名称 / IP / EIP / 实例ID / 业务组"
                clearable
                size="small"
                style="width: 260px;"
              >
                <template #prefix>
                  <el-icon><Search /></el-icon>
                </template>
              </el-input>
              <el-checkbox v-model="selectAll" @change="handleSelectAll" size="large">
                <span class="select-all-text">全选</span>
              </el-checkbox>
            </div>
          </div>
          <el-table
            ref="cloudHostsTableRef"
            :data="filteredCloudHosts"
            @selection-change="handleSelectionChange"
            :max-height="420"
            class="cloud-hosts-table"
            :header-cell-style="{ background: '#fafbfc', color: '#606266', fontWeight: '600' }"
            stripe
          >
            <el-table-column type="selection" width="46" align="center" />
            <el-table-column label="实例名称 / ID" min-width="200" show-overflow-tooltip>
              <template #default="{ row }">
                <div class="instance-name">
                  <el-icon class="instance-icon"><Monitor /></el-icon>
                  <div style="min-width: 0;">
                    <div style="font-weight: 500; color: #18181B;">{{ row.name || row.instanceId }}</div>
                    <div class="instance-id tabular-nums">{{ row.instanceId }}</div>
                  </div>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="IP地址（内网 / EIP）" min-width="180">
              <template #default="{ row }">
                <div class="ip-list tabular-nums">
                  <div v-if="row.privateIp" class="ip-item private-ip">
                    <el-tag size="small" type="info">内网</el-tag>
                    <span>{{ row.privateIp }}</span>
                  </div>
                  <div v-if="row.publicIp && row.publicIp !== row.privateIp" class="ip-item public-ip">
                    <el-tag size="small" type="success">EIP</el-tag>
                    <span>{{ row.publicIp }}</span>
                  </div>
                  <span v-if="!row.publicIp && !row.privateIp" class="text-muted">-</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="规格（CPU/内存/磁盘）" min-width="165">
              <template #default="{ row }">
                <div class="tabular-nums" style="font-size: 12px; color: #3F3F46; line-height: 1.5;">
                  <div v-if="row.cpu || row.memoryMb">
                    {{ row.cpu ? `${row.cpu}核` : '-' }} / {{ formatMemoryMB(row.memoryMb) }}
                  </div>
                  <div v-if="row.diskGb" style="color: #71717A;">磁盘 {{ row.diskGb }} GB</div>
                  <span v-if="!row.cpu && !row.memoryMb && !row.diskGb" class="text-muted">-</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="地域 / 业务组" min-width="150" show-overflow-tooltip>
              <template #default="{ row }">
                <div style="font-size: 12px; line-height: 1.5;">
                  <div v-if="row.zone || row.region" style="color: #3F3F46;">{{ row.zone || row.region }}</div>
                  <div v-if="row.tag || row.projectName" style="color: #71717A;">
                    {{ [row.tag, row.projectName].filter(Boolean).join(' · ') }}
                  </div>
                  <span v-if="!row.zone && !row.region && !row.tag && !row.projectName" class="text-muted">-</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="操作系统" prop="os" min-width="140" show-overflow-tooltip />
            <el-table-column label="状态" width="90" align="center">
              <template #default="{ row }">
                <el-tag :type="getStatusType(row.status)" size="small">
                  {{ getStatusText(row.status) }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="纳管状态" width="90" align="center">
              <template #default="{ row }">
                <el-tag v-if="row.imported" type="success" effect="plain" size="small">已入库</el-tag>
                <el-tag v-else type="info" effect="plain" size="small">未导入</el-tag>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </div>

      <template #footer>
        <el-button @click="importDialogVisible = false" size="large">取消</el-button>
        <el-button type="primary" @click="handleConfirmImport" :loading="importing" :disabled="selectedInstances.length === 0" size="large">
          <el-icon v-if="!importing"><Upload /></el-icon>
          <span>导入到主机管理 {{ selectedInstances.length > 0 ? `(${selectedInstances.length})` : '' }}</span>
        </el-button>
      </template>
    </el-dialog>

    <!-- 云主机同步弹窗（单账号 / 全部账号） -->
    <el-dialog
      v-model="syncDialogVisible"
      :title="syncTargetAccount ? `同步云主机 - ${syncTargetAccount.name}` : '全量同步所有云账号主机'"
      width="680px"
      :close-on-click-modal="!syncExecuting"
      @close="handleSyncDialogClose"
    >
      <div style="display: flex; flex-direction: column; gap: 16px;">
        <el-alert
          type="info"
          :closable="false"
          show-icon
          title="将自动拉取云主机名称、内网 IP、弹性 EIP、CPU/内存/磁盘规格、操作系统、运行状态与业务标签并写入「主机管理」。"
        />

        <el-form label-width="110px">
          <el-form-item label="目标资产分组">
            <el-tree-select
              v-model="syncTargetGroupId"
              :data="groupTreeOptions"
              :props="{ value: 'id', label: 'name', children: 'children' }"
              clearable
              check-strictly
              placeholder="可选：新导入主机归入该分组，已存在主机保留原分组"
              style="width: 100%"
            />
          </el-form-item>
        </el-form>

        <div v-if="syncResult" class="sync-result-box">
          <div class="sync-summary-grid">
            <div class="sync-stat-item">
              <div class="sync-stat-value tabular-nums">{{ syncResult.totalFetched ?? syncResult.syncedCount ?? 0 }}</div>
              <div class="sync-stat-label">API拉取主机</div>
            </div>
            <div class="sync-stat-item">
              <div class="sync-stat-value tabular-nums" style="color: #10B981;">{{ syncResult.createdCount ?? 0 }}</div>
              <div class="sync-stat-label">新增入库</div>
            </div>
            <div class="sync-stat-item">
              <div class="sync-stat-value tabular-nums" style="color: #0EA5E9;">{{ syncResult.updatedCount ?? 0 }}</div>
              <div class="sync-stat-label">存量更新</div>
            </div>
            <div class="sync-stat-item">
              <div class="sync-stat-value tabular-nums" :style="{ color: (syncResult.failedCount ?? 0) > 0 ? '#EF4444' : '#71717A' }">
                {{ syncResult.failedCount ?? 0 }}
              </div>
              <div class="sync-stat-label">失败数</div>
            </div>
          </div>

          <el-table
            v-if="syncResult.accounts && syncResult.accounts.length > 0"
            :data="syncResult.accounts"
            size="small"
            max-height="240"
            border
            style="margin-top: 12px;"
          >
            <el-table-column label="云账号" prop="name" min-width="140" show-overflow-tooltip />
            <el-table-column label="状态" width="76" align="center">
              <template #default="{ row }">
                <el-tag :type="row.status === '成功' ? 'success' : 'danger'" size="small">{{ row.status }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="拉取" prop="fetched" width="66" align="center" />
            <el-table-column label="新增" prop="created" width="66" align="center" />
            <el-table-column label="更新" prop="updated" width="66" align="center" />
            <el-table-column label="说明" prop="error" min-width="150" show-overflow-tooltip />
          </el-table>
        </div>
      </div>

      <template #footer>
        <div class="dialog-footer">
          <el-button @click="syncDialogVisible = false" :disabled="syncExecuting">关闭</el-button>
          <el-button v-if="syncResult" type="success" plain @click="goToHostManagement">
            前往主机管理查看
          </el-button>
          <el-button type="primary" :loading="syncExecuting" @click="executeSync">
            {{ syncResult ? '重新同步' : '开始同步到主机管理' }}
          </el-button>
        </div>
      </template>
    </el-dialog>

    <!-- 批量导入云账号 Excel 弹窗 -->
    <el-dialog
      v-model="showExcelImportDialog"
      title="批量导入云账号 (Excel)"
      width="580px"
      :close-on-click-modal="false"
      @close="handleExcelImportClose"
    >
      <div style="padding: 10px 0;">
        <el-alert
          title="自动格式识别与安全保障说明"
          type="info"
          :closable="false"
          show-icon
          style="margin-bottom: 16px;"
        >
          <template #default>
            <div>1. 自动适配包含 <code>平台地址</code>、<code>账号</code>、<code>密码</code>、<code>状态</code>、<code>备注</code>、<code>公钥</code>、<code>私钥</code> 的表格。</div>
            <div>2. <strong>安全脱敏</strong>：导入后，公钥/私钥在页面全程掩码（<code>************</code>），接口屏蔽私钥，确保他人无法通过抓包窃取。</div>
            <div>3. 导入后可在账号列表直接点击「一键同步」拉取该账号的云主机与双 IP。</div>
          </template>
        </el-alert>

        <el-upload
          ref="excelUploadRef"
          drag
          action="#"
          :auto-upload="false"
          :limit="1"
          :on-change="handleAccountFileChange"
          accept=".xlsx, .xls"
        >
          <el-icon class="el-icon--upload"><UploadFilled /></el-icon>
          <div class="el-upload__text">
            将 Excel 账号文件拖到此处，或 <em>点击上传</em>
          </div>
          <template #tip>
            <div class="el-upload__tip">支持 .xlsx / .xls 格式</div>
          </template>
        </el-upload>
      </div>

      <template #footer>
        <span class="dialog-footer">
          <el-button @click="showExcelImportDialog = false">取消</el-button>
          <el-button type="primary" :loading="excelImporting" :disabled="!selectedAccountFile" @click="handleUploadAccountExcel">
            开始导入
          </el-button>
        </span>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted, computed, watch, nextTick } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Plus,
  Edit,
  Delete,
  Upload,
  UploadFilled,
  Cloudy,
  Search,
  RefreshLeft,
  Refresh,
  Monitor
} from '@element-plus/icons-vue'
import {
  getCloudAccounts,
  createCloudAccount,
  updateCloudAccount,
  deleteCloudAccount,
  importFromCloud,
  getCloudInstances,
  getCloudRegions,
  syncCloudAccount,
  syncAllCloudAccounts,
  importCloudAccountsExcel
} from '@/api/host'
import { getGroupTree } from '@/api/assetGroup'

const router = useRouter()
const loading = ref(false)
const syncingId = ref<number | null>(null)
const syncAllLoading = ref(false)
const accountList = ref<any[]>([])

// 同步弹窗状态
const syncDialogVisible = ref(false)
const syncExecuting = ref(false)
const syncTargetAccount = ref<any>(null)
const syncTargetGroupId = ref<number | null>(null)
const syncResult = ref<any>(null)

// 批量导入账号 Excel 相关
const showExcelImportDialog = ref(false)
const excelImporting = ref(false)
const selectedAccountFile = ref<File | null>(null)
const excelUploadRef = ref()

const handleAccountFileChange = (uploadFile: any) => {
  selectedAccountFile.value = uploadFile.raw
}

const handleExcelImportClose = () => {
  selectedAccountFile.value = null
  excelUploadRef.value?.clearFiles()
}

const handleUploadAccountExcel = async () => {
  if (!selectedAccountFile.value) return
  excelImporting.value = true
  try {
    const res: any = await importCloudAccountsExcel(selectedAccountFile.value)
    ElMessage.success(res?.message || '导入成功')
    showExcelImportDialog.value = false
    handleExcelImportClose()
    loadAccountList()
  } catch (error: any) {
    ElMessage.error(`导入失败: ${error.response?.data?.message || error.message}`)
  } finally {
    excelImporting.value = false
  }
}

// 搜索表单
const searchForm = reactive({
  keyword: '',
  provider: '',
  status: ''
})

// 过滤后的账号列表
const filteredAccountList = computed(() => {
  return accountList.value.filter((account: any) => {
    const matchKeyword = !searchForm.keyword || account.name?.toLowerCase().includes(searchForm.keyword.toLowerCase())
    const matchProvider = !searchForm.provider || account.provider === searchForm.provider
    const matchStatus = searchForm.status === '' || account.status === parseInt(searchForm.status)
    return matchKeyword && matchProvider && matchStatus
  })
})

// 重置搜索
const handleReset = () => {
  searchForm.keyword = ''
  searchForm.provider = ''
  searchForm.status = ''
}

// 对话框相关
const dialogVisible = ref(false)
const isEdit = ref(false)
const submitting = ref(false)
const formRef = ref()

// 云厂商选项
const providers = [
  { value: 'aliyun', label: '阿里云', short: '阿里' },
  { value: 'tencent', label: '腾讯云', short: '腾讯' },
  { value: 'jdcloud', label: '京东云', short: '京东' },
  { value: 'ucloud', label: 'UCloud/专有云', short: 'UCloud' }
]

// 当前厂商的区域列表（新增/编辑对话框用）
const currentRegions = ref<any[]>([])

const form = reactive({
  id: 0,
  name: '',
  provider: 'aliyun',
  baseUrl: '',
  accessKey: '',
  secretKey: '',
  region: '',
  description: '',
  status: 1
})

// 动态验证规则
const rules = computed(() => {
  const baseRules: any = {
    name: [{ required: true, message: '请输入账号名称', trigger: 'blur' }],
    provider: [{ required: true, message: '请选择云厂商', trigger: 'change' }]
  }

  // 只有新增时才验证 Access Key 和 Secret Key
  if (!isEdit.value) {
    baseRules.accessKey = [{ required: true, message: '请输入Access Key', trigger: 'blur' }]
    baseRules.secretKey = [{ required: true, message: '请输入Secret Key', trigger: 'blur' }]
  }

  return baseRules
})

// 获取启用的云账号列表
const enabledAccountList = computed(() => {
  return accountList.value.filter((a: any) => a.status === 1)
})

// 导入相关
const importDialogVisible = ref(false)
const importing = ref(false)
const loadingInstances = ref(false)
const selectedAccount = ref<any>(null)
const cloudHosts = ref<any[]>([])
const selectedInstances = ref<string[]>([])
const selectAll = ref(false)
const groupTreeOptions = ref<any[]>([])
const cloudHostsTableRef = ref()
const instanceKeyword = ref('')

const filteredCloudHosts = computed(() => {
  const kw = instanceKeyword.value.trim().toLowerCase()
  if (!kw) return cloudHosts.value
  return cloudHosts.value.filter((item: any) =>
    [item.name, item.instanceId, item.privateIp, item.publicIp, item.os, item.tag, item.projectName, item.zone]
      .some((field) => String(field || '').toLowerCase().includes(kw))
  )
})

const formatMemoryMB = (mb?: number) => {
  if (!mb || mb <= 0) return '-'
  if (mb >= 1024) {
    const gb = mb / 1024
    return `${Number.isInteger(gb) ? gb : gb.toFixed(1)} GB`
  }
  return `${mb} MB`
}

const importForm = reactive({
  accountId: null as number | null,
  region: '',
  groupId: null as number | null
})

const regions = ref<any[]>([])

// 获取云厂商类型
const getProviderType = (provider: string) => {
  const typeMap: Record<string, string> = {
    aliyun: 'warning',
    tencent: 'info',
    jdcloud: 'danger',
    ucloud: 'success'
  }
  return typeMap[provider] || ''
}

// 打开单账号同步弹窗
const handleSyncAccount = (row: any) => {
  syncTargetAccount.value = row
  syncTargetGroupId.value = null
  syncResult.value = null
  syncDialogVisible.value = true
}

// 打开全量同步弹窗
const handleSyncAllAccounts = () => {
  syncTargetAccount.value = null
  syncTargetGroupId.value = null
  syncResult.value = null
  syncDialogVisible.value = true
}

const handleSyncDialogClose = () => {
  if (!syncExecuting.value) {
    syncResult.value = null
  }
}

const goToHostManagement = () => {
  syncDialogVisible.value = false
  importDialogVisible.value = false
  router.push('/asset/hosts')
}

// 执行同步
const executeSync = async () => {
  syncExecuting.value = true
  try {
    const payload = syncTargetGroupId.value ? { groupId: syncTargetGroupId.value } : undefined
    if (syncTargetAccount.value) {
      syncingId.value = syncTargetAccount.value.id
      const res: any = await syncCloudAccount(syncTargetAccount.value.id, payload)
      syncResult.value = res
      ElMessage.success(res?.message || '主机同步完成')
    } else {
      syncAllLoading.value = true
      const res: any = await syncAllCloudAccounts(payload)
      syncResult.value = {
        totalFetched: res?.totalFetched ?? res?.totalSynced ?? 0,
        createdCount: res?.totalCreated ?? 0,
        updatedCount: res?.totalUpdated ?? 0,
        failedCount: res?.totalFailed ?? 0,
        accounts: res?.accounts || []
      }
      ElMessage.success(res?.message || '全部账号主机同步完成')
    }
    loadAccountList()
  } catch (error: any) {
    ElMessage.error(`同步失败: ${error.response?.data?.message || error.message}`)
  } finally {
    syncExecuting.value = false
    syncingId.value = null
    syncAllLoading.value = false
  }
}

// 掩码Access Key
const maskAccessKey = (key: string) => {
  if (!key || key.length <= 8) return key
  return key.substring(0, 4) + '****' + key.substring(key.length - 4)
}

// 加载账号列表
const loadAccountList = async () => {
  loading.value = true
  try {
    const res = await getCloudAccounts()
    // getCloudAccounts 返回的是数组，不是 { list: [] }
    accountList.value = Array.isArray(res) ? res : []
  } catch (error) {
  } finally {
    loading.value = false
  }
}

// 加载分组树
const loadGroupTree = async () => {
  try {
    const res = await getGroupTree()
    groupTreeOptions.value = res || []
  } catch (error) {
  }
}

// 新增
const handleAdd = () => {
  Object.assign(form, {
    id: 0,
    name: '',
    provider: 'aliyun',
    baseUrl: '',
    accessKey: '',
    secretKey: '',
    region: '',
    description: '',
    status: 1
  })
  isEdit.value = false
  // 初始化区域列表
  currentRegions.value = getLocalRegions('aliyun')
  // 清除之前的验证
  nextTick(() => {
    formRef.value?.clearValidate()
  })
  dialogVisible.value = true
}

// 编辑
const handleEdit = async (row: any) => {
  isEdit.value = true // 先设置编辑状态

  Object.assign(form, {
    id: row.id,
    name: row.name,
    provider: row.provider,
    baseUrl: row.baseUrl || '',
    accessKey: '',
    secretKey: '',
    region: row.region || '',
    description: row.description || '',
    status: row.status
  })

  // 加载该账号的区域列表
  try {
    const res = await getCloudRegions(row.id)
    currentRegions.value = Array.isArray(res) ? res : []
  } catch (error) {
    currentRegions.value = getLocalRegions(row.provider)
  }

  // 清除之前的验证
  nextTick(() => {
    formRef.value?.clearValidate()
  })
  dialogVisible.value = true
}

// 删除
const handleDelete = (row: any) => {
  ElMessageBox.confirm(`确定要删除云账号"${row.name}"吗？`, '提示', {
    type: 'warning'
  }).then(async () => {
    try {
      await deleteCloudAccount(row.id)
      ElMessage.success('删除成功')
      loadAccountList()
    } catch (error: any) {
      ElMessage.error(error.message || '删除失败')
    }
  })
}

// 状态切换
const handleStatusChange = async (row: any) => {
  try {
    await updateCloudAccount(row.id, {
      id: row.id,
      name: row.name,
      provider: row.provider,
      baseUrl: row.baseUrl || '',
      region: row.region || '',
      description: row.description || '',
      status: row.status
    })
    ElMessage.success('状态更新成功')
  } catch (error: any) {
    // 恢复原状态
    row.status = row.status === 1 ? 0 : 1
    ElMessage.error(error.message || '状态更新失败')
  }
}

// 提交表单
const handleSubmit = async () => {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return

  submitting.value = true
  try {
    if (isEdit.value) {
      await updateCloudAccount(form.id, form)
      ElMessage.success('更新成功')
    } else {
      await createCloudAccount(form)
      ElMessage.success('创建成功')
    }
    dialogVisible.value = false
    loadAccountList()
  } catch (error: any) {
    ElMessage.error(error.message || '操作失败')
  } finally {
    submitting.value = false
  }
}

// 对话框关闭
const handleDialogClose = () => {
  formRef.value?.resetFields()
}

// 导入主机
const handleImportHost = (row: any) => {
  if (row.status === 0) {
    ElMessage.warning('该账号已禁用，无法导入主机')
    return
  }
  selectedAccount.value = row
  importForm.accountId = row.id
  importForm.region = row.region || ''
  importForm.groupId = null
  handleAccountChange()
  importDialogVisible.value = true
}

// 账号变化
const handleAccountChange = async () => {
  const account = accountList.value.find((a: any) => a.id === importForm.accountId)
  if (!account) return

  selectedAccount.value = account

  // 清空主机列表和区域
  cloudHosts.value = []
  selectedInstances.value = []
  selectAll.value = false
  regions.value = []
  importForm.region = ''

  // 从云API获取区域列表
  try {
    const res = await getCloudRegions(account.id)
    const apiRegions = Array.isArray(res) ? res : []
    if (account.provider === 'ucloud') {
      regions.value = [
        { value: 'all', label: '全部地域（自动扫描所有可用区与项目）' },
        ...apiRegions
      ]
      importForm.region = 'all'
    } else {
      regions.value = apiRegions
      // 设置默认区域（如果账号有默认区域且该区域在列表中）
      if (account.region) {
        const hasDefaultRegion = regions.value.some((r: any) => r.value === account.region)
        if (hasDefaultRegion) {
          importForm.region = account.region
        }
      }
    }
  } catch (error: any) {
    if (account.provider === 'ucloud') {
      regions.value = [{ value: 'all', label: '全部地域（自动扫描所有可用区与项目）' }]
      importForm.region = 'all'
    } else {
      ElMessage.error(error.message || '加载区域列表失败')
    }
  }
}

// 加载云主机实例列表
const loadCloudInstances = async () => {
  if (!importForm.accountId || !importForm.region) return

  loadingInstances.value = true
  try {
    const res = await getCloudInstances(importForm.accountId, importForm.region)
    cloudHosts.value = Array.isArray(res) ? res : []
  } catch (error: any) {
    ElMessage.error(error.message || '加载云主机列表失败')
    cloudHosts.value = []
  } finally {
    loadingInstances.value = false
  }
}

// 监听区域变化，自动加载实例列表
watch(() => importForm.region, () => {
  if (importForm.region) {
    loadCloudInstances()
  }
})

// 监听表单中的云厂商变化，更新区域列表（新增/编辑对话框用）
watch(() => form.provider, async (newProvider) => {
  if (!newProvider) return
  form.region = '' // 清空已选择的区域

  // 如果是编辑模式且有账号ID，调用云API获取区域
  if (isEdit.value && form.id > 0) {
    try {
      const res = await getCloudRegions(form.id)
      currentRegions.value = Array.isArray(res) ? res : []
    } catch (error) {
      currentRegions.value = getLocalRegions(newProvider)
    }
  } else {
    // 新增模式：使用本地常用区域列表
    currentRegions.value = getLocalRegions(newProvider)
  }
})

// 本地常用区域列表（新增账号时使用）
const getLocalRegions = (provider: string): any[] => {
  const localMap: Record<string, any[]> = {
    aliyun: [
      { value: 'cn-hangzhou', label: '华东1 (杭州)' },
      { value: 'cn-shanghai', label: '华东2 (上海)' },
      { value: 'cn-beijing', label: '华北2 (北京)' },
      { value: 'cn-shenzhen', label: '华南1 (深圳)' },
      { value: 'cn-guangzhou', label: '华南2 (广州)' },
      { value: 'cn-chengdu', label: '西南1 (成都)' }
    ],
    tencent: [
      { value: 'ap-guangzhou', label: '华南地区 (广州)' },
      { value: 'ap-shanghai', label: '华东地区 (上海)' },
      { value: 'ap-beijing', label: '华北地区 (北京)' },
      { value: 'ap-chengdu', label: '西南地区 (成都)' },
      { value: 'ap-chongqing', label: '西南地区 (重庆)' }
    ],
    ucloud: [
      { value: 'cn-cq', label: '重庆专区 (cn-cq)' },
      { value: 'cn-bj', label: '北京专区 (cn-bj)' },
      { value: 'cn-sh', label: '上海专区 (cn-sh)' },
      { value: 'cn-gd', label: '广东专区 (cn-gd)' },
      { value: 'default', label: '默认可用区 (default)' }
    ]
  }
  return localMap[provider] || []
}

// 全选
const handleSelectAll = (checked: boolean) => {
  if (cloudHostsTableRef.value) {
    filteredCloudHosts.value.forEach((row: any) => {
      cloudHostsTableRef.value.toggleRowSelection(row, checked)
    })
  }
}

// 获取状态类型
const getStatusType = (status: string) => {
  const statusLower = String(status || '').toLowerCase()
  const typeMap: Record<string, string> = {
    'running': 'success',
    'starting': 'warning',
    'stopping': 'warning',
    'stopped': 'info',
    'deleted': 'danger'
  }
  return typeMap[statusLower] || 'info'
}

// 获取状态文本
const getStatusText = (status: string) => {
  const statusLower = String(status || '').toLowerCase()
  const textMap: Record<string, string> = {
    'running': '运行中',
    'starting': '启动中',
    'stopping': '停止中',
    'stopped': '已停止',
    'deleted': '已删除'
  }
  return textMap[statusLower] || status || '未知'
}

// 选择变化
const handleSelectionChange = (selection: any[]) => {
  selectedInstances.value = selection.map((s: any) => s.instanceId)
}

// 确认导入
const handleConfirmImport = async () => {
  importing.value = true
  try {
    await importFromCloud({
      accountId: importForm.accountId,
      region: importForm.region,
      groupId: importForm.groupId || 0,
      instanceIds: selectedInstances.value
    })
    importDialogVisible.value = false
    ElMessageBox.confirm(
      `已成功导入 ${selectedInstances.value.length} 台云主机到主机管理（含双IP、规格、系统与标签信息），是否立即前往主机管理查看？`,
      '导入成功',
      {
        confirmButtonText: '前往主机管理',
        cancelButtonText: '留在当前页',
        type: 'success'
      }
    ).then(() => {
      router.push('/asset/hosts')
    }).catch(() => {})
  } catch (error: any) {
    ElMessage.error(error.message || '导入失败')
  } finally {
    importing.value = false
  }
}

// 导入对话框关闭
const handleImportDialogClose = () => {
  cloudHosts.value = []
  selectedInstances.value = []
  selectAll.value = false
  instanceKeyword.value = ''
}

onMounted(() => {
  loadAccountList()
  loadGroupTree()
})
</script>

<style scoped>
.cloud-accounts-page {
  padding: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  background-color: transparent;
}

/* 页面头部 */
.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  margin-bottom: 12px;
  padding: 16px 20px;
  background: #fff;
  border-radius: 6px;
  box-shadow: var(--shadow-xs);
}

.page-title-group {
  display: flex;
  align-items: flex-start;
  gap: 16px;
}

.page-title-icon {
  width: 48px;
  height: 48px;
  background: #F4F4F5;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #18181B;
  font-size: 22px;
  flex-shrink: 0;
  border: 1px solid #E4E4E7;
}

.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  color: #18181B;
  line-height: 1.3;
}

.page-subtitle {
  margin: 4px 0 0 0;
  font-size: 13px;
  color: #71717A;
  line-height: 1.4;
}

.header-actions {
  display: flex;
  gap: 12px;
  align-items: center;
}

/* 搜索栏 */
.search-bar {
  margin-bottom: 12px;
  padding: 12px 16px;
  background: #fff;
  border-radius: 6px;
  box-shadow: var(--shadow-xs);
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
}

.search-inputs {
  display: flex;
  gap: 12px;
  flex: 1;
}

.search-input {
  width: 280px;
}

.search-actions {
  display: flex;
  gap: 10px;
}

.reset-btn {
  background: #FAFAFA;
  border-color: #E4E4E7;
  color: #3F3F46;
}

.reset-btn:hover {
  background: #e6e8eb;
  border-color: #c0c4cc;
}

.search-bar :deep(.el-input__wrapper) {
  border-radius: 6px;
  border: 1px solid #E4E4E7;
  box-shadow: 0 2px 4px rgba(0, 0, 0, 0.08);
  transition: all 0.3s ease;
  background-color: #fff;
}

.search-bar :deep(.el-input__wrapper:hover) {
  border-color: #E4E4E7;
  box-shadow: 0 2px 8px rgba(24, 24, 27, 0.12);
}

.search-bar :deep(.el-input__wrapper.is-focus) {
  border-color: #E4E4E7;
  box-shadow: var(--shadow-xs);
}

.search-icon {
  color: #18181B;
}

/* 表格容器 */
.table-wrapper {
  flex: 1;
  background: #fff;
  border-radius: 6px;
  box-shadow: var(--shadow-xs);
  overflow: hidden;
}

.modern-table {
  width: 100%;
}

.modern-table :deep(.el-table__body-wrapper) {
  border-radius: 0 0 6px 6px;
}

.modern-table :deep(.el-table__row) {
  transition: background-color 0.2s ease;
}

.modern-table :deep(.el-table__row:hover) {
  background-color: #FAFAFA !important;
}

.access-key {
  font-family: 'Monaco', 'Menlo', monospace;
  font-size: 13px;
  color: #3F3F46;
}

.text-muted {
  color: #c0c4cc;
}

.black-button {
  background-color: #18181B !important;
  color: #FFFFFF !important;
  border-color: #18181B !important;
  border-radius: 6px;
  padding: 10px 20px;
  font-weight: 500;
}

.black-button:hover {
  background-color: #27272A !important;
}

/* 对话框样式 */
:deep(.account-dialog) {
  border-radius: 6px;
}

:deep(.account-dialog .el-dialog__header) {
  padding: 20px 24px 16px;
  border-bottom: 1px solid #f0f0f0;
}

:deep(.account-dialog .el-dialog__body) {
  padding: 24px;
}

:deep(.account-dialog .el-dialog__footer) {
  padding: 16px 24px;
  border-top: 1px solid #f0f0f0;
}

.dialog-content {
  padding: 0;
}

/* 云厂商选择器 - 内联样式 */
.provider-options-inline {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}

.provider-option {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 16px;
  border: 2px solid #E4E4E7;
  border-radius: 6px;
  cursor: pointer;
  transition: all 0.3s ease;
  background: #fafbfc;
  min-width: 100px;
  justify-content: center;
}

.provider-option:hover {
  border-color: #E4E4E7;
  background: #fffaf0;
}

.provider-option.active {
  border-color: #E4E4E7;
  background: #FAFAFA;
}

.provider-short {
  padding: 4px 10px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 700;
  color: #fff;
}

.provider-option:nth-child(1) .provider-short {
  background: #FAFAFA;
}

.provider-option:nth-child(2) .provider-short {
  background: #FAFAFA;
}

.provider-option:nth-child(3) .provider-short {
  background: #FAFAFA;
}

.provider-name {
  font-size: 14px;
  color: #3F3F46;
  font-weight: 500;
}

.provider-option.active .provider-name {
  color: #18181B;
  font-weight: 600;
}

/* 表单样式 */
.account-form :deep(.el-form-item) {
  margin-bottom: 20px;
}

.account-form :deep(.el-form-item__label) {
  font-weight: 500;
  color: #3F3F46;
  width: 120px !important;
  white-space: nowrap;
}

.account-form :deep(.el-form-item__content) {
  flex: 1;
}

.account-form :deep(.el-input),
.account-form :deep(.el-select),
.account-form :deep(.el-textarea) {
  width: 100%;
}

.account-form :deep(.el-input__wrapper),
.account-form :deep(.el-textarea__inner) {
  border-radius: 6px;
  border: 1px solid #E4E4E7;
  transition: all 0.3s ease;
}

.account-form :deep(.el-input__wrapper:hover),
.account-form :deep(.el-textarea__inner:hover) {
  border-color: #E4E4E7;
}

.account-form :deep(.el-input__wrapper.is-focus),
.account-form :deep(.el-textarea__inner:focus) {
  border-color: #E4E4E7;
  box-shadow: 0 2px 8px rgba(24, 24, 27, 0.12);
}

/* 对话框底部 */
.dialog-footer {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
}

.empty-instances {
  padding: 40px 0;
}

/* 导入对话框样式 */
:deep(.import-dialog) {
  border-radius: 6px;
}

:deep(.import-dialog .el-dialog__header) {
  padding: 20px 24px 16px;
  border-bottom: 1px solid #f0f0f0;
}

:deep(.import-dialog .el-dialog__body) {
  padding: 24px;
  max-height: 70vh;
  overflow-y: auto;
}

:deep(.import-dialog .el-dialog__footer) {
  padding: 16px 24px;
  border-top: 1px solid #f0f0f0;
}

.import-form {
  margin-bottom: 16px;
}

.form-row {
  display: flex;
  gap: 16px;
}

.form-item-full {
  flex: 1;
}

.form-item-half {
  width: 50%;
}

.instances-container {
  min-height: 200px;
}

.instances-list {
  background: #fafbfc;
  border-radius: 6px;
  padding: 16px;
}

.instances-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
  padding-bottom: 12px;
  border-bottom: 1px solid #E4E4E7;
}

.instances-info {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.instances-count {
  font-size: 15px;
  color: #18181B;
}

.instances-count strong {
  color: #18181B;
  font-size: 18px;
}

.instances-region {
  font-size: 12px;
  color: #71717A;
}

.select-all-text {
  font-size: 14px;
  font-weight: 500;
}

.cloud-hosts-table {
  background: #fff;
  border-radius: 6px;
  overflow: hidden;
}

.cloud-hosts-table :deep(.el-table__header-wrapper) {
  border-radius: 6px 6px 0 0;
}

.cloud-hosts-table :deep(.el-table__body-wrapper) {
  border-radius: 0 0 6px 6px;
}

.cloud-hosts-table :deep(.el-table__row) {
  transition: background-color 0.2s ease;
}

.cloud-hosts-table :deep(.el-table__row:hover) {
  background-color: #FAFAFA !important;
}

.instance-name {
  display: flex;
  align-items: center;
  gap: 8px;
}

.instance-icon {
  color: #18181B;
  font-size: 16px;
}

.instance-id {
  font-family: 'Monaco', 'Menlo', 'Courier New', monospace;
  font-size: 12px;
  color: #3F3F46;
  background: #FAFAFA;
  padding: 2px 8px;
  border-radius: 4px;
}

.ip-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.ip-item {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}

.ip-item span {
  font-family: 'Monaco', 'Menlo', monospace;
}

.public-ip span {
  color: #67c23a;
}

.private-ip span {
  color: #71717A;
}

/* 资产页统一视觉优化 */
.cloud-accounts-page {
  gap: 16px;
}

.page-header,
.search-bar,
.table-wrapper {
  border: 1px solid #E4E4E7;
  box-shadow: var(--shadow-xs);
}

.page-header {
  align-items: center;
  gap: 16px;
  margin-bottom: 0;
  padding: 18px 20px;
  border-radius: 6px;
}

.page-title-icon {
  width: 44px;
  height: 44px;
  border: 1px solid #E4E4E7;
  border-radius: 9px;
  color: #18181B;
  background: #F4F4F5;
}

.page-title {
  color: #18181B;
  font-size: 22px;
  font-weight: 750;
}

.page-subtitle {
  color: #71717A;
}

.header-actions,
.search-actions,
.search-inputs {
  flex-wrap: wrap;
}

.search-bar {
  margin-bottom: 0;
  padding: 14px 16px;
  border-radius: 6px;
  box-shadow: var(--shadow-xs);
}

.search-input {
  width: 240px;
}

.search-icon {
  color: #d97706;
}

.search-bar :deep(.el-input__wrapper),
.search-bar :deep(.el-select__wrapper) {
  border: 0;
  border-radius: 7px;
  box-shadow: 0 0 0 1px #E4E4E7 inset;
}

.search-bar :deep(.el-input__wrapper:hover),
.search-bar :deep(.el-select__wrapper:hover) {
  box-shadow: 0 0 0 1px #E4E4E7 inset;
}

.search-bar :deep(.el-input__wrapper.is-focus),
.search-bar :deep(.el-select__wrapper.is-focused) {
  box-shadow: 0 0 0 1px #18181B inset, 0 0 0 3px rgba(24, 24, 27, 0.12);
}

.table-wrapper {
  border-radius: 6px;
}

.modern-table :deep(.el-table__header th) {
  background: #FAFAFA !important;
  color: #3F3F46 !important;
}

.modern-table :deep(.el-table__body td) {
  border-bottom-color: #F4F4F5;
}

.access-key,
.text-muted {
  color: #71717A;
}

.black-button {
  height: 36px;
  padding: 0 14px;
  border-radius: 7px;
  box-shadow: var(--shadow-xs);
}

.reset-btn {
  background: #fff;
}

.provider-option {
  border-width: 1px;
  border-color: #E4E4E7;
  background: #FAFAFA;
}

.provider-option:hover,
.provider-option.active {
  border-color: #E4E4E7;
  background: #fffaf2;
}

.provider-option.active .provider-name {
  color: #18181B;
}

.instances-list {
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  background: #FAFAFA;
}

.instances-count strong,
.instance-icon {
  color: #d97706;
}

:deep(.account-dialog),
:deep(.import-dialog) {
  border-radius: 6px;
}

:deep(.account-dialog .el-dialog__header),
:deep(.import-dialog .el-dialog__header) {
  background: #FAFAFA;
  border-bottom: 1px solid #F4F4F5;
}

.gateway-region-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 12px;
  line-height: 1.4;
}

.gateway-url {
  color: #18181B;
  font-family: 'Monaco', 'Menlo', monospace;
}

.region-text {
  color: #71717A;
}

.sync-result-box {
  padding: 14px;
  background: #FAFAFA;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
}

.sync-summary-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
}

.sync-stat-item {
  background: #FFFFFF;
  border: 1px solid #E4E4E7;
  border-radius: 6px;
  padding: 10px 12px;
  text-align: center;
}

.sync-stat-value {
  font-size: 20px;
  font-weight: 700;
  color: #18181B;
  line-height: 1.2;
}

.sync-stat-label {
  margin-top: 4px;
  font-size: 12px;
  color: #71717A;
}

@media (max-width: 900px) {
  .page-header,
  .search-bar {
    align-items: stretch;
    flex-direction: column;
  }

  .search-input,
  .search-inputs,
  .search-actions {
    width: 100%;
  }
}
</style>
