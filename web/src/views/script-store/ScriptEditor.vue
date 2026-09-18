<template>
  <div class="editor-container">
    <!-- 头部操作栏 -->
    <div class="page-header">
      <div class="page-title-group">
        <el-button :icon="Back" text @click="$router.push('/script-store/scripts')">返回列表</el-button>
        <h2 class="page-title">{{ isEdit ? '编辑脚本' : '新建脚本' }}</h2>
      </div>
      <div class="header-actions">
        <el-button :loading="saving" @click="saveScript">保存草稿</el-button>
        <el-button type="primary" :icon="VideoPlay" :loading="saving" @click="runNow">保存并执行</el-button>
      </div>
    </div>

    <!-- 主要内容区域 -->
    <el-row :gutter="20">
      <!-- 左侧：脚本代码编辑 -->
      <el-col :span="16">
        <el-card shadow="never" class="code-card">
          <template #header>
            <div class="card-header-flex">
              <span class="card-section-title">🐍 Python 脚本代码</span>
              <el-tag size="small" type="info">Python 3</el-tag>
            </div>
          </template>
          <div class="editor-wrapper">
            <el-input
              v-model="form.content"
              type="textarea"
              :rows="22"
              placeholder="# 在此编写你的 Python 脚本...&#10;# 平台会在脚本执行前自动注入上方配置的参数为全局变量&#10;&#10;import sys&#10;import json&#10;&#10;print('Hello OpsHub!')"
              class="code-textarea"
              spellcheck="false"
            />
          </div>
        </el-card>
      </el-col>

      <!-- 右侧：元数据与参数配置 -->
      <el-col :span="8">
        <div class="right-panel">
          <!-- 基本属性 -->
          <el-card shadow="never">
            <template #header>
              <span class="card-section-title">基本信息</span>
            </template>
            <el-form :model="form" label-position="top" size="default">
              <el-form-item label="脚本名称" required>
                <el-input v-model="form.name" placeholder="例: 每日系统巡检" />
              </el-form-item>
              <el-form-item label="分类" required>
                <el-select v-model="form.category" style="width: 100%">
                  <el-option label="巡检脚本" value="inspection" />
                  <el-option label="运维脚本" value="ops" />
                  <el-option label="自定义" value="custom" />
                </el-select>
              </el-form-item>
              <el-form-item label="脚本描述">
                <el-input
                  v-model="form.description"
                  type="textarea"
                  :rows="3"
                  placeholder="描述该脚本的用途、输入和输出..."
                />
              </el-form-item>
              <el-row :gutter="12">
                <el-col :span="12">
                  <el-form-item label="版本">
                    <el-input v-model="form.version" placeholder="1.0.0" />
                  </el-form-item>
                </el-col>
                <el-col :span="12">
                  <el-form-item label="超时时间 (秒)">
                    <el-input-number
                      v-model="form.timeout"
                      :min="5"
                      :max="86400"
                      :step="30"
                      style="width: 100%"
                    />
                    <div class="timeout-hint">
                      <span>⏱️ 换算：<b>{{ formatTimeoutHint(form.timeout) }}</b> (上限 86400秒/24小时)</span>
                    </div>
                    <div class="timeout-presets">
                      <span class="preset-label">快捷：</span>
                      <el-button link type="primary" size="small" @click="form.timeout = 60">1分钟</el-button>
                      <el-button link type="primary" size="small" @click="form.timeout = 300">5分钟</el-button>
                      <el-button link type="primary" size="small" @click="form.timeout = 600">10分钟</el-button>
                      <el-button link type="primary" size="small" @click="form.timeout = 1800">30分钟</el-button>
                      <el-button link type="primary" size="small" @click="form.timeout = 3600">1小时</el-button>
                    </div>
                  </el-form-item>
                </el-col>
              </el-row>
            </el-form>
          </el-card>

          <!-- 动态参数配置 -->
          <el-card shadow="never" style="margin-top: 16px">
            <template #header>
              <div class="card-header-flex">
                <span class="card-section-title">动态参数</span>
                <el-button type="primary" link :icon="Plus" @click="addParam">添加参数</el-button>
              </div>
            </template>
            <p class="param-tip">配置后，执行时将生成表单供用户填写，并自动注入为 Python 变量。</p>

            <el-empty v-if="params.length === 0" description="暂无参数，脚本无外部输入" :image-size="40" />

            <div v-for="(p, idx) in params" :key="idx" class="param-item">
              <div class="param-row">
                <el-input
                  v-model="p.name"
                  placeholder="变量名 (如 master_ip)"
                  size="small"
                  style="width: 105px"
                  @blur="p.name = p.name.trim().replace(/[\s-]+/g, '_')"
                />
                <el-input v-model="p.label" placeholder="显示标签" size="small" style="width: 100px" />
                <el-select v-model="p.type" placeholder="类型" size="small" style="width: 95px">
                  <el-option label="文本" value="string" />
                  <el-option label="密码" value="password" />
                  <el-option label="📁 表格/文件" value="file" />
                  <el-option label="数字" value="number" />
                  <el-option label="开关" value="boolean" />
                </el-select>
                <el-button
                  type="danger"
                  link
                  :icon="Delete"
                  size="small"
                  @click="removeParam(idx)"
                />
              </div>
              <div class="param-row" style="margin-top: 6px">
                <el-input v-if="p.type !== 'file'" v-model="p.default" placeholder="默认值" size="small" style="flex: 1" />
                <span v-else class="file-hint-text">执行时支持用户上传 Excel / CSV / 配置文件</span>
                <el-checkbox v-model="p.required" size="small" style="margin-left: 8px">必填</el-checkbox>
              </div>
            </div>
          </el-card>
        </div>
      </el-col>
    </el-row>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Back, VideoPlay, Plus, Delete } from '@element-plus/icons-vue'
import {
  getScript,
  createScript,
  updateScript,
} from '@/plugins/script-store/api'

const route = useRoute()
const router = useRouter()

const scriptId = computed(() => route.params.id as string)
const isEdit = computed(() => !!scriptId.value && scriptId.value !== 'new')

const saving = ref(false)

const form = reactive({
  name: '',
  description: '',
  category: 'inspection',
  content: '',
  version: '1.0.0',
  timeout: 60,
  sort: 0,
})

interface ParamItem {
  name: string
  label: string
  type: string
  default: string
  required: boolean
}

const params = ref<ParamItem[]>([])

function addParam() {
  params.value.push({ name: '', label: '', type: 'string', default: '', required: false })
}

function removeParam(idx: number) {
  params.value.splice(idx, 1)
}

// 保存脚本
async function saveScript() {
  if (!form.name.trim()) {
    ElMessage.warning('请填写脚本名称')
    return null
  }
  if (!form.content.trim()) {
    ElMessage.warning('请填写脚本内容')
    return null
  }

  // 规范化参数名称（防止变量名包含非法字符或空格）
  params.value.forEach(p => {
    if (p.name) {
      p.name = p.name.trim().replace(/[\s-]+/g, '_')
    }
  })

  // 序列化参数
  const paramsJSON = params.value.length > 0 ? JSON.stringify(params.value) : ''
  const payload = { ...form, parameters: paramsJSON }

  saving.value = true
  try {
    let res: any
    if (isEdit.value) {
      res = await updateScript(scriptId.value, payload)
    } else {
      res = await createScript(payload)
    }

    if (res) {
      ElMessage.success('保存成功')
      return res.id
    }
    return null
  } catch (e) {
    ElMessage.error('保存失败')
    return null
  } finally {
    saving.value = false
  }
}

// 保存并立即执行
async function runNow() {
  const id = await saveScript()
  if (id) {
    router.push(`/script-store/scripts/${id}/run`)
  }
}

// 加载脚本（编辑模式）
async function loadScript() {
  if (!isEdit.value) {
    // 检查是否有上传内容
    const uploadContent = sessionStorage.getItem('script_upload_content')
    const uploadName = sessionStorage.getItem('script_upload_name')
    if (uploadContent) {
      form.content = uploadContent
      form.name = uploadName || ''
      sessionStorage.removeItem('script_upload_content')
      sessionStorage.removeItem('script_upload_name')
    }
    return
  }

  try {
    const s: any = await getScript(scriptId.value)
    if (s) {
      Object.assign(form, {
        name: s.name,
        description: s.description,
        category: s.category,
        content: s.content,
        version: s.version,
        timeout: s.timeout,
        sort: s.sort,
      })
      if (s.parameters) {
        try {
          params.value = JSON.parse(s.parameters)
        } catch {}
      }
    }
  } catch (e) {
    ElMessage.error('加载脚本失败')
  }
}

function formatTimeoutHint(seconds: number) {
  if (!seconds || seconds <= 0) return '默认 60 秒 (1 分钟)'
  if (seconds < 60) return `${seconds} 秒`
  if (seconds < 3600) {
    const mins = Math.floor(seconds / 60)
    const secs = seconds % 60
    return secs > 0 ? `${mins} 分 ${secs} 秒` : `${mins} 分钟`
  }
  const hours = Math.floor(seconds / 3600)
  const remMins = Math.floor((seconds % 3600) / 60)
  return remMins > 0 ? `${hours} 小时 ${remMins} 分钟` : `${hours} 小时`
}

onMounted(loadScript)
</script>

<style scoped>
.editor-container {
  padding: 24px;
  min-height: 100%;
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

.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.header-actions {
  display: flex;
  gap: 10px;
}

.card-header-flex {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.card-section-title {
  font-weight: 600;
  font-size: 14px;
  color: var(--el-text-color-primary);
}

.code-card :deep(.el-card__body) {
  padding: 0;
}

.code-textarea :deep(textarea) {
  font-family: 'Fira Code', 'Cascadia Code', Consolas, Monaco, monospace;
  font-size: 13px;
  line-height: 1.6;
  background: #1e1e2e;
  color: #cdd6f4;
  border: none;
  border-radius: 0 0 8px 8px;
  padding: 16px;
}

.param-tip {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  margin: 0 0 12px;
}

.param-item {
  background: var(--el-fill-color-light);
  border-radius: 6px;
  padding: 10px;
  margin-bottom: 10px;
}

.param-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.timeout-hint {
  font-size: 12px;
  color: var(--el-color-primary);
  margin-top: 4px;
  line-height: 1.4;
}

.timeout-presets {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-top: 4px;
  flex-wrap: wrap;
}

.preset-label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.right-panel {
  display: flex;
  flex-direction: column;
}
</style>