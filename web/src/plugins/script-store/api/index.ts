import request from '@/utils/request'

// 获取脚本列表
export function getScripts(params: {
  page?: number
  pageSize?: number
  keyword?: string
  category?: string
  status?: string
}) {
  return request({
    url: '/api/v1/plugins/script-store/scripts',
    method: 'get',
    params,
  })
}

// 获取脚本详情
export function getScript(id: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/scripts/${id}`,
    method: 'get',
  })
}

// 创建脚本
export function createScript(data: any) {
  return request({
    url: '/api/v1/plugins/script-store/scripts',
    method: 'post',
    data,
  })
}

// 更新脚本
export function updateScript(id: number | string, data: any) {
  return request({
    url: `/api/v1/plugins/script-store/scripts/${id}`,
    method: 'put',
    data,
  })
}

// 删除脚本
export function deleteScript(id: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/scripts/${id}`,
    method: 'delete',
  })
}

// 发布脚本
export function publishScript(id: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/scripts/${id}/publish`,
    method: 'post',
  })
}

// 撤销发布
export function unpublishScript(id: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/scripts/${id}/unpublish`,
    method: 'post',
  })
}

// 上传 Python 脚本文件
export function uploadScriptFile(formData: FormData) {
  return request({
    url: '/api/v1/plugins/script-store/scripts/upload',
    method: 'post',
    data: formData,
    headers: {
      'Content-Type': 'multipart/form-data',
    },
  })
}

// 同步快速执行
export function runScriptOnce(id: number | string, params: Record<string, string>) {
  return request({
    url: `/api/v1/plugins/script-store/scripts/${id}/run`,
    method: 'post',
    data: params,
  })
}

// 全局执行历史
export function getAllRunLogs(params: {
  page?: number
  pageSize?: number
  keyword?: string
  status?: string
}) {
  return request({
    url: '/api/v1/plugins/script-store/logs',
    method: 'get',
    params,
  })
}

// 单个脚本的执行历史
export function getScriptRunLogs(id: number | string, params: { page?: number; pageSize?: number }) {
  return request({
    url: `/api/v1/plugins/script-store/scripts/${id}/logs`,
    method: 'get',
    params,
  })
}

// 单条执行记录详情
export function getRunLogDetail(logId: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/logs/${logId}`,
    method: 'get',
  })
}

// 上传输入数据表格/文件 (Excel/CSV/JSON/YAML)
export function uploadInputFile(formData: FormData) {
  return request({
    url: '/api/v1/plugins/script-store/upload-input',
    method: 'post',
    data: formData,
    headers: {
      'Content-Type': 'multipart/form-data',
    },
  })
}

// 在线预览产物文件内容
export function previewArtifact(logId: number | string, filename: string) {
  return request({
    url: `/api/v1/plugins/script-store/logs/${logId}/artifacts/${encodeURIComponent(filename)}/preview`,
    method: 'get',
  })
}

// 获取产物文件直接下载 URL
export function getArtifactDownloadUrl(logId: number | string, filename: string) {
  const token = localStorage.getItem('token') || ''
  return `/api/v1/plugins/script-store/logs/${logId}/artifacts/${encodeURIComponent(filename)}?token=${token}`
}

// 获取一键打包下载全部产物 (ZIP) URL
export function getAllArtifactsZipUrl(logId: number | string) {
  const token = localStorage.getItem('token') || ''
  return `/api/v1/plugins/script-store/logs/${logId}/artifacts-zip?token=${token}`
}

// 批量删除执行历史记录及其物理产物
export function batchDeleteRunLogs(logIds: number[]) {
  return request({
    url: '/api/v1/plugins/script-store/logs/batch-delete',
    method: 'post',
    data: { logIds },
  })
}

// 切换执行记录的锁定保护状态 (Pin/Unpin)
export function togglePinRunLog(logId: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/logs/${logId}/pin`,
    method: 'post',
  })
}

// 获取产物存储占用与生命周期统计
export function getStorageStats() {
  return request({
    url: '/api/v1/plugins/script-store/storage/stats',
    method: 'get',
  })
}

// 手动触发产物存储清理
export function cleanStorage(data: {
  days?: number
  onlyFailed?: boolean
  scriptId?: number
  cleanInputs?: boolean
}) {
  return request({
    url: '/api/v1/plugins/script-store/storage/clean',
    method: 'post',
    data,
  })
}

// ==================== 定时任务 (Cron Schedule) ====================

// 获取定时任务列表
export function getSchedules(params: {
  page?: number
  pageSize?: number
  scriptId?: number | string
  keyword?: string
  enabled?: boolean
}) {
  return request({
    url: '/api/v1/plugins/script-store/schedules',
    method: 'get',
    params,
  })
}

// 获取单个定时任务详情
export function getScheduleDetail(id: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/schedules/${id}`,
    method: 'get',
  })
}

// 创建定时任务
export function createSchedule(data: {
  scriptId: number
  name: string
  description?: string
  cronExpr: string
  params?: string
  enabled?: boolean
}) {
  return request({
    url: '/api/v1/plugins/script-store/schedules',
    method: 'post',
    data,
  })
}

// 更新定时任务
export function updateSchedule(id: number | string, data: {
  name?: string
  description?: string
  cronExpr?: string
  params?: string
  enabled?: boolean
}) {
  return request({
    url: `/api/v1/plugins/script-store/schedules/${id}`,
    method: 'put',
    data,
  })
}

// 删除定时任务
export function deleteSchedule(id: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/schedules/${id}`,
    method: 'delete',
  })
}

// 启停定时任务
export function toggleSchedule(id: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/schedules/${id}/toggle`,
    method: 'post',
  })
}

// 手动立即触发定时任务
export function triggerScheduleNow(id: number | string) {
  return request({
    url: `/api/v1/plugins/script-store/schedules/${id}/run`,
    method: 'post',
  })
}

// 预览 Cron 执行时间
export function previewCronTimes(data: {
  cronExpr: string
  count?: number
}) {
  return request({
    url: '/api/v1/plugins/script-store/schedules/preview-cron',
    method: 'post',
    data,
  })
}



export function getMasterKey(id: number | string) {
  return request({ url: `/api/v1/plugins/script-store/scripts/${id}/master-key`, method: 'post' })
}
