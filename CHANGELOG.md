# 📋 OpsHub 更新日志 (Changelog)

All notable changes to this project will be documented in this file.

---

## 🌟 [v1.2.0] - 2026-08-25

### ✨ 新增功能 (Features)
- **🐍 Python 脚本库全自动定时调度引擎 (Cron Scheduler)**:
  - **Cron 解析与计算引擎**: 支持标准 5 位 Cron 表达式（`分 时 日 月 周`，支持步进 `*/10`、范围 `1-5`、列表 `1,2,5`）及快捷别名（`@hourly`、`@daily`、`@weekly`、`@monthly`、`@every 30m` 等）。
  - **可视化调度管理控制台 (`/script-store/schedules`)**: 
    - 包含全局状态看板（总计划数、运行中任务、已暂停任务、最近下次调度时间）；
    - 支持按关联脚本、任务名称、启用状态筛选过滤；
    - 支持一键开关启停、立即手动触发执行、查看上次运行日志、编辑与删除。
  - **Cron 智能预览与中文语义解析**: 在配置 Cron 表达式时，实时推算接下来的 5 次执行时间点，并提供直观的中文自然语言解释（如“每天清晨 06:30 执行”）。
  - **动态参数表单自动关联**: 选择关联 Python 脚本后，自动解析并渲染该脚本定义的动态入参（如 `level=full`、`devices_file` 等）并随调度配置固化保存。
  - **后台高可用调度 Worker**: 精准周期轮询到期任务，异步拉起沙箱执行，自动记录执行日志并归档生成的报表产物（Excel/JSON）。
  - **多处快捷联动**: 在脚本卡片操作菜单中增加「定时调度」一键直达入口。

### ⚡ 优化与修复 (Improvements & Fixes)
- **Excel 产物在线预览容错机制**:
  - 增强 `ScriptRunner.vue` 与 `RunHistory.vue` 对 Excel（.xlsx/.xls）文件的预览渲染降级处理；
  - 在服务器环境缺少 `openpyxl` 解析依赖时提供清晰的友好提示与一键下载指引，杜绝展示原始 ZIP 压缩包二进制字符（`PK64...` 乱码）。
- **脚本产物提取精准化**:
  - 优化工作区产物收集逻辑，严格基于执行启动时间戳（`mtime >= start_time`）进行捕获，避免将历史旧报告冗余复制到当次运行记录中。
- **自动化建表与物理工作区同步**:
  - 启动时自动迁移 `python_script_schedules`、`python_script_run_logs` 表结构字段；
  - 自动扫描物理磁盘目录，保证执行历史与磁盘产物 100% 同步。

### 🛠️ 构建与部署 (DevOps)
- **标准化生产构建与部署路径**:
  - 统一 PowerShell 自动化构建脚本（`scripts/build-release.ps1`、`scripts/build-backend-only.ps1`、`scripts/build-frontend-only.ps1`）与部署说明文档；
  - 标准化后端二进制发布路径为 `/opt/opshub/bin/opshub`，前端静态资源发布路径为 `/usr/share/nginx/html/`。

---

## 📦 [v1.1.0] - 2026-08-22

### ✨ 新增功能 (Features)
- **Python 脚本库基础平台 (script-store)**:
  - 支持 Python 脚本在线编写、代码高亮与语法检查；
  - 支持上传本地 `.py` 脚本文件一键解析导入；
  - 支持参数动态定义（文本、密码、数字、开关、表格文件）与自动变量注入；
  - 基于 WebSocket 的流式控制台实时输出与交互式 input 输入支持；
  - 脚本生成产物（Excel/JSON/PNG）自动归档与在线多 Sheet 画廊预览；
  - 执行历史记录管理与存储空间自动/手动清理策略。

---

## 🚀 [v1.0.0] - 2026-08-05

### ✨ 核心基础功能
- 多集群 Kubernetes 容器管理（工作负载、配置存储、网络、Web 终端）；
- 主机资产管理与 Web SSH 终端会话审计录制；
- SSL 证书管理与自动续期部署；
- 平台级与 Kubernetes 级双重 RBAC 权限控制；
- Nginx 访问日志深度分析与地域解析。
