<template>
  <div class="script-list-container">
    <!-- 页面头部 -->
    <div class="page-header">
      <div class="page-title-group">
        <div class="page-title-icon">
          <el-icon><Cpu /></el-icon>
        </div>
        <div>
          <h2 class="page-title">脚本管理</h2>
          <p class="page-subtitle">管理Python脚本，在线编写或上传 .py 文件，直接在页面执行</p>
        </div>
      </div>
      <div class="header-actions">
        <el-button type="primary" :icon="Plus" @click="$router.push('/script-store/scripts/new')">
          新建脚本
        </el-button>
        <el-upload
          :show-file-list="false"
          accept=".py"
          :before-upload="handleUploadFile"
        >
          <el-button :icon="Upload">上传 .py 文件</el-button>
        </el-upload>
      </div>
    </div>

    <!-- 筛选工具栏 -->
    <div class="filter-bar">
      <el-input
        v-model="searchKeyword"
        placeholder="搜索脚本名称或描述..."
        clearable
        :prefix-icon="Search"
        style="width: 260px"
        @keyup.enter="fetchScripts"
        @clear="fetchScripts"
      />
      <el-select
        v-model="filterCategory"
        placeholder="分类筛选"
        clearable
        style="width: 140px"
        @change="fetchScripts"
      >
        <el-option label="巡检脚本" value="inspection" />
        <el-option label="运维脚本" value="ops" />
        <el-option label="自定义" value="custom" />
      </el-select>
      <el-select
        v-model="filterStatus"
        placeholder="发布状态"
        clearable
        style="width: 130px"
        @change="fetchScripts"
      >
        <el-option label="已发布" value="published" />
        <el-option label="草稿" value="draft" />
      </el-select>
      <el-button type="primary" :icon="Search" @click="fetchScripts">查询</el-button>
    </div>

    <!-- 脚本卡片列表 -->
    <div v-loading="loading" class="scripts-grid">
      <el-empty
        v-if="!loading && scripts.length === 0"
        description="暂无脚本，点击「新建脚本」或「上传 .py 文件」开始"
      >
        <template #extra>
          <el-button type="primary" @click="$router.push('/script-store/scripts/new')">新建脚本</el-button>
        </template>
      </el-empty>

      <div
        v-for="script in scripts"
        :key="script.id"
        class="script-card"
        :class="{ published: script.status === 'published' }"
      >
        <div class="card-header">
          <div class="card-title-row">
            <span class="script-name" :title="script.name">{{ script.name }}</span>
            <el-tag
              :type="script.status === 'published' ? 'success' : 'info'"
              size="small"
              effect="light"
            >
              {{ script.status === 'published' ? '已发布' : '草稿' }}
            </el-tag>
          </div>
          <div class="card-badges">
            <el-tag :type="categoryType(script.category)" size="small" effect="plain">
              {{ categoryLabel(script.category) }}
            </el-tag>
            <span class="script-version">v{{ script.version || '1.0.0' }}</span>
          </div>
        </div>

        <p class="card-desc">{{ script.description || '暂无描述' }}</p>

        <div class="card-meta">
          <span class="meta-item">
            <el-icon><Timer /></el-icon>
            {{ formatTimeoutText(script.timeout || 60) }} 超时
          </span>
          <span class="meta-item">{{ formatTime(script.createdAt) }}</span>
        </div>

        <div class="card-footer">
          <div class="footer-left">
            <el-button
              type="primary"
              size="small"
              :icon="VideoPlay"
              @click="$router.push(`/script-store/scripts/${script.id}/run`)"
            >
              执行
            </el-button>
            <el-button
              size="small"
              :icon="Edit"
              @click="$router.push(`/script-store/scripts/${script.id}/edit`)"
            >
              编辑
            </el-button>
          </div>
          <el-dropdown trigger="click" @command="(cmd: string) => handleAction(cmd, script)">
            <el-button size="small" :icon="MoreFilled" circle />
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item
                  v-if="script.status !== 'published'"
                  command="publish"
                  :icon="Promotion"
                >
                  发布为功能
                </el-dropdown-item>
                <el-dropdown-item
                  v-if="script.status === 'published'"
                  command="unpublish"
                  :icon="Bottom"
                >
                  撤销发布
                </el-dropdown-item>
                <el-dropdown-item command="run" :icon="VideoPlay">立即执行</el-dropdown-item>
                <el-dropdown-item command="schedule" :icon="Timer">定时调度</el-dropdown-item>
                <el-dropdown-item command="edit" :icon="Edit">编辑脚本</el-dropdown-item>
                <el-dropdown-item command="delete" :icon="Delete" divided style="color: var(--el-color-danger)">
                  删除
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </div>
    </div>

    <!-- 分页 -->
    <div v-if="total > 0" class="pagination-wrapper">
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        :page-sizes="[12, 24, 48]"
        :total="total"
        layout="total, sizes, prev, pager, next"
        @current-change="fetchScripts"
        @size-change="fetchScripts"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Plus, Upload, Search, MoreFilled,
  VideoPlay, Edit, Promotion, Bottom, Delete, Timer, Cpu
} from '@element-plus/icons-vue'
import {
  getScripts,
  uploadScriptFile,
  publishScript,
  unpublishScript,
  deleteScript,
} from '@/plugins/script-store/api'

const router = useRouter()

const loading = ref(false)
const scripts = ref<any[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(12)
const searchKeyword = ref('')
const filterCategory = ref('')
const filterStatus = ref('')

// 获取脚本列表
async function fetchScripts() {
  loading.value = true
  try {
    const res: any = await getScripts({
      page: page.value,
      pageSize: pageSize.value,
      keyword: searchKeyword.value,
      category: filterCategory.value,
      status: filterStatus.value,
    })
    scripts.value = res?.list || []
    total.value = res?.total || 0
  } catch (e) {
    ElMessage.error('加载脚本列表失败')
  } finally {
    loading.value = false
  }
}

// 上传 .py 文件，跳转到新建脚本页面并填入内容
async function handleUploadFile(file: File) {
  const formData = new FormData()
  formData.append('file', file)
  try {
    const res: any = await uploadScriptFile(formData)
    if (res) {
      const { filename, content } = res
      sessionStorage.setItem('script_upload_content', content)
      sessionStorage.setItem('script_upload_name', filename.replace('.py', ''))
      router.push('/script-store/scripts/new')
    }
  } catch (e) {
    ElMessage.error('上传失败')
  }
  return false // 阻止自动上传
}

// 操作处理
async function handleAction(cmd: string, script: any) {
  if (cmd === 'run') {
    router.push(`/script-store/scripts/${script.id}/run`)
  } else if (cmd === 'schedule') {
    router.push(`/script-store/schedules`)
  } else if (cmd === 'edit') {
    router.push(`/script-store/scripts/${script.id}/edit`)
  } else if (cmd === 'publish') {
    await publishScript(script.id)
    ElMessage.success('发布成功')
    fetchScripts()
  } else if (cmd === 'unpublish') {
    await unpublishScript(script.id)
    ElMessage.success('已撤销发布')
    fetchScripts()
  } else if (cmd === 'delete') {
    await ElMessageBox.confirm(`确认删除脚本「${script.name}」？`, '删除确认', {
      type: 'warning',
      confirmButtonText: '删除',
      confirmButtonClass: 'el-button--danger',
    })
    await deleteScript(script.id)
    ElMessage.success('删除成功')
    fetchScripts()
  }
}

function categoryLabel(cat: string) {
  const map: Record<string, string> = { inspection: '巡检', ops: '运维', custom: '自定义' }
  return map[cat] || cat
}

function categoryType(cat: string): 'primary' | 'success' | 'warning' | 'danger' | 'info' {
  const map: Record<string, 'primary' | 'success' | 'warning' | 'danger' | 'info'> = {
    inspection: 'primary', ops: 'warning', custom: 'info',
  }
  return map[cat] || 'info'
}

function formatTime(t: string) {
  if (!t) return ''
  return t.replace('T', ' ').substring(0, 16)
}

function formatTimeoutText(seconds: number) {
  if (!seconds || seconds <= 0) return '60s'
  if (seconds < 60) return `${seconds}s`
  if (seconds < 3600) {
    const mins = Math.floor(seconds / 60)
    const secs = seconds % 60
    return secs > 0 ? `${mins}分${secs}秒` : `${mins}分钟`
  }
  const hours = Math.floor(seconds / 3600)
  const remMins = Math.floor((seconds % 3600) / 60)
  return remMins > 0 ? `${hours}小时${remMins}分` : `${hours}小时`
}

onMounted(fetchScripts)
</script>

<style scoped>
.script-list-container {
  padding: 24px;
}

.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 20px;
}

.page-title-group {
  display: flex;
  align-items: center;
  gap: 14px;
}

.page-title-icon {
  width: 44px;
  height: 44px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  border-radius: 10px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 22px;
}

.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

.header-actions {
  display: flex;
  gap: 10px;
}

.filter-bar {
  display: flex;
  gap: 12px;
  margin-bottom: 20px;
  flex-wrap: wrap;
}

.scripts-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 16px;
  min-height: 200px;
}

.script-card {
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 10px;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  transition: all 0.2s ease;
  position: relative;
}

.script-card:hover {
  border-color: var(--el-color-primary-light-5);
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.06);
  transform: translateY(-2px);
}

.script-card.published {
  border-left: 3px solid var(--el-color-success);
}

.card-header {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.card-title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.script-name {
  font-size: 15px;
  font-weight: 600;
  color: var(--el-text-color-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.card-badges {
  display: flex;
  align-items: center;
  gap: 6px;
}

.script-version {
  font-size: 11px;
  color: var(--el-text-color-placeholder);
}

.card-desc {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  line-height: 1.5;
  margin: 0;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  min-height: 36px;
}

.card-meta {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--el-text-color-placeholder);
  border-top: 1px solid var(--el-border-color-extra-light);
  padding-top: 8px;
  margin-top: auto;
}

.meta-item {
  display: flex;
  align-items: center;
  gap: 4px;
}

.card-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.footer-left {
  display: flex;
  gap: 8px;
}

.pagination-wrapper {
  margin-top: 24px;
  display: flex;
  justify-content: flex-end;
}
</style>