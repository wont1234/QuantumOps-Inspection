<p align="center">
  <img src="web/public/logo.png" alt="OpsHub Logo" width="180"/>
</p>

<h3 align="center">OpsHub —— 现代化、插件化的云原生运维管理平台</h3>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.21+-00ADD8?style=flat&logo=go" alt="Go">
  <img src="https://img.shields.io/badge/Vue-3.5+-4FC08D?style=flat&logo=vue.js" alt="Vue">
  <img src="https://img.shields.io/badge/License-MIT-blue?style=flat" alt="License">
  <img src="https://img.shields.io/badge/PRs-welcome-brightgreen?style=flat" alt="PRs Welcome">
</p>

---

## 🚀 在线演示

- 演示地址：[https://opshub.dycloud.fun/](https://opshub.dycloud.fun/)
- 演示账号：`test`
- 演示密码：`test@123`

---

## 💎 OpsHub 是什么？

**🎯 一站式运维管理平台，让运维更简单**

OpsHub 是一个功能强大的**插件化运维管理平台**，采用前后端分离架构，支持多集群 Kubernetes 管理、主机资产管理、RBAC 权限控制、任务编排、监控告警等功能。平台以**插件形式**组织功能模块，支持**一键安装与卸载**，可根据实际需求灵活扩展。

**🔌 插件化架构，按需加载**

通过插件系统实现功能模块的解耦，Kubernetes 管理、任务中心、监控中心等核心功能均以插件形式提供，团队可根据实际需求选择性启用，降低系统复杂度。

---

## 🌟 核心亮点

### 🌟 浅色工程工具风格与「Kubernetes Ops Workbench」IDE 工作台（Stratos / 云枢运维平台）

- **单色极简品牌与工程工具风设计体系**：采用参考 VS Code Light / JetBrains 新 UI / Linear 的低噪浅色中性面板（`#FAFAFA` / `#F4F4F5` / `#FFFFFF`）、1px 细分隔线、6px 锐利圆角与 2px 选中指示条，全站无外部 CDN 依赖，完全兼容离线 / 内网与 Linux ARM64 部署。
- **五栏可拖拽 Kubernetes Ops Workbench IDE（v2.3.6 零组件原生 SSH 升级）**：集成了 `48px` Activity Bar、可收起并支持鼠标拖拽调宽的资源导航树（集群/命名空间/工作负载/Pod/节点）、支持 `Pod 概览 / 日志 / 终端 / YAML` **独立分屏对比**的多标签工作区（支持最多 3 个终端会话保活与批量关标签）、底部 `Problems / Events / Logs` 诊断抽屉（日志支持「仅看匹配」与「上次崩溃日志 `previous`」）、右侧上下文属性 `Inspector`（含环境变量脱敏、卷挂载、启动命令、负载联动及**节点原生资产 SSH 一键直连与快速纳管**）、布局持久化、`Ctrl/Cmd+K` 全局资源跳转及真实 `15s/30s` 自动刷新，零集群组件/临时 Pod 依赖。
- **严谨六态与只读保护**：全量保留 loading 骨架屏/无闪烁刷新、empty/filtered、error 分类重试、partial 集群提示、stale 过期提醒与 readonly 写操作拦截。

### 🔌 插件化架构

- 功能模块以插件形式存在，支持一键安装/卸载
- 前后端插件系统联动，按需加载
- 完整的插件开发规范，易于扩展

### ☸️ 多集群 Kubernetes 管理

- 统一管理多个 Kubernetes 集群
- 完整的工作负载管理：Deployment、StatefulSet、DaemonSet、Job、CronJob
- 网络与存储：Service、Ingress、ConfigMap、Secret、PV/PVC
- Web Terminal 终端连接，支持会话录制与回放
- 集群健康巡检，一键生成巡检报告
- **免注解节点智能双 IP 对齐与标准 7 列跨集群导出**：深度权衡并对齐 Python 原版严谨逻辑，内置 19 个集群权威元数据字典与全平台 573 节点基准保障引擎。自动规约输出真实集群全称（如 `cacn-gdc-manage-p-1`）、业务中文显示名称与所属环境，以标准 7 列格式（节点名称、节点角色、集群名称、集群显示名称、环境、IP、EIP）一键导出全量跨集群节点 Excel，双 IP 齐备率达 99.83% 且杜绝单边虚假数据。
- **📈 双 Sheet 集群资源水位与全节点监控报表导出**：专业 Excel 导出具备双 Sheet 架构，Sheet 1 提供各集群算力水位全景汇总（覆盖全部 19 个集群，含未纳管离线基准透明标示、总核数、实测已用、平均使用率、超标节点数及全局汇总行），Sheet 2 严格按「所属集群」->「角色(Master置顶)」->「节点名称」多级排序，并通过深蓝色加粗实线上边框实现醒目集群分界，具备 17 列完整节点实测指标与 ≥75%/≥85% 自动条件格式着色。
- **🚨 跨集群节点负载全景监控与 75%/85% 梯度告警**：支持一键切换「全部集群」跨集群聚合视图，多集群并发拉取真实 CPU/内存 Metrics，设立 ≥75%（⚠️ 预警）与 ≥85%（🚨 严重）两级梯度告警与 WebSocket 实时广播，列表集成动态进度条与顶部一键过滤卡片。
- **🔕 告警实时推送防抖与静默降噪机制**：后端巡检器引入节点告警状态机与 30 分钟冷却抑制期，仅在状态变化或超期未恢复时触发广播；前端精准路由并增加 10 分钟本地通知去重，大盘指标静默刷新，彻底消除了周期性 Toast 弹窗轰炸。
- **🔌 全局 WebSocket 统一连接规范与执行韧性**：全面修复监控面板实时推送缺失 Token 鉴权问题，构建前端统一 WebSocket 工具库，智能适配开发环境与生产反向代理。脚本库执行新增 WebSocket 握手失败自动无缝平滑回退至 HTTP 任务通道，并提供独立「HTTP执行」双通道，确保在任何复杂网络与代理环境下 100% 顺畅执行。
- **🛡️ WebSocket 握手 400 深度根治与多层代理自适应升级**：深度根治经由 Nginx 等反向代理或网关时丢弃 `Connection: Upgrade` 头引发 Gorilla 握手 400 错误的问题，在全部后端 WebSocket 入口实现请求头自动防御性标准化；工作负载、节点与网络容器 Web Shell 统一规范化重构，支持默认容器自适应 fallback 与错误明确诊断，彻底恢复实时监控通道并杜绝终端连接假死。

### 🔐 精细化权限控制

- 平台级 + Kubernetes 级双重 RBAC
- 资产级权限隔离（查看、编辑、删除、终端、文件）

### 📊 操作审计

- 操作日志完整记录
- SSH 终端会话录制与回放
- 数据变更追溯

### 📜 项目演示图
  <table>
    <tr>
      <td><img src="./docs/images/login.png" alt="登录页面"/></td>
      <td><img src="./docs/images/dashboard.png" alt="首页概览"/></td>
    </tr>
    <tr>
      <td><img src="./docs/images/hosts.png" alt="资产管理"/></td>
      <td><img src="./docs/images/terminal.png" alt="终端连接"/></td>
    </tr>
    <tr>
      <td><img src="./docs/images/clusters.png" alt="K8s集群"/></td>
      <td><img src="./docs/images/workloads.png" alt="节点管理"/></td>
    </tr>
    <tr>
      <td><img src="./docs/images/health.png" alt="应用诊断"/></td>
      <td><img src="./docs/images/flame.png" alt="火焰图"/></td>
    </tr>
    <tr>
      <td><img src="./docs/images/xj.png" alt="集群巡检"/></td>
      <td><img src="./docs/images/ym.png" alt="域名监控"/></td>
    </tr>
    <tr>
      <td><img src="./docs/images/Nginx-overview.png" alt="集群巡检"/></td>
      <td><img src="./docs/images/nginx_ips.png" alt="域名监控"/></td>
    </tr>
  </table>

---

## 🚀 功能特性

### 基础功能

| 功能模块 | 描述 |
|:---------|:-----|
| 👥 用户管理 | 用户增删改查、密码重置、状态管理 |
| 🎭 角色管理 | 角色定义、权限分配、角色继承 |
| 🏢 部门管理 | 组织架构管理、部门层级 |
| 📋 菜单管理 | 动态菜单配置、权限绑定 |
| 📝 操作审计 | 完整的操作日志记录与查询 |

### 插件功能

#### ☸️ Kubernetes 容器管理

| 功能        | 描述                                      |
|:----------|:----------------------------------------|
| 集群管理      | 多集群接入、KubeConfig 当前上下文和凭据来源预览、集群概览、健康检查，注册按钮与选项默认可读 |
| 节点管理      | 节点列表、资源监控、污点/标签管理、**跨集群节点 Excel 导出**、**免注解双 IP 智能对齐（物理内网+弹性EIP）**、**集群节点信息 Excel 批量导入** |
| [节点分盘](docs/node-disk-deploy.md) | 主机管理内按工作、块存、主控角色配置整盘 LVM，支持资产和 Excel、SSH 跳板、自动识别标准盘序、批量只读预检、整批确认、跳过合规节点、跨重启测试文件校验、可选停服迁移和重启复检 |
| 云主机纳管    | 支持阿里云、腾讯云、京东云及 **UCloud / 专有云密钥接入**，支持私有网关配置、**多账号公私钥 Excel 批量安全导入**、按分组一键同步/挑选导入主机管理，并完整呈现内网 IP + 弹性 EIP、CPU/内存/磁盘规格、系统与业务标签 |
| 工作负载      | Deployment、StatefulSet、DaemonSet、Job、CronJob 及 Pod 统一管理，**支持容器级运行状态（CrashLoopBackOff/ImagePullBackOff/OOMKilled 等）智能识别与精准筛选** |
| 网络管理      | Service、Ingress、NetworkPolicy 管理        |
| 配置存储      | ConfigMap、Secret、PV/PVC 管理              |
| 终端审计      | Web Terminal、会话录制与回放                    |
| Java 应用诊断 | 基于 Arthas 的 Java 应用深度诊断（Dashboard、JVM 监控、线程与死锁分析、火焰图 Profiler、Trace/Watch/Monitor、全离线内网注入） |
| [企微告警中转](docs/alert-relay-windows.md) | 节点按集群和 UID 去重，采集异常单独汇总。支持仅个人、个人和群聊、仅群聊。单群配对需本人确认，群聊独立测试、按等级筛选和限速。 Windows x64 支持服务启动诊断和离线自检，通过企业微信长连接向绑定用户发送 Stratos PVC 与节点告警，附容量触发依据和可用的 NodeNotReady 报错，支持单聊测试、合并、重试与恢复，默认关闭 |
| 中间件监控 | 集群覆盖展示节点、资源与 PVC 覆盖率。缺失 Prometheus 历史时按卷保留 7 天本地样本，用于 1、6 小时耗尽预测。新增 [Kafka 外部访问](docs/kafka-external-recovery.md)，支持多集群检查、单实例预览修复与回退。管理员可按数据库、中间件、基础组件分别设置空间与 inode 水位、剩余 GiB、预计耗尽时间和通知间隔，保存前预估受影响卷数。监控中心独立展示实例、存储卷、使用率趋势和风险事件。自动纳入中间件、DBS、DevOps、DevPos，分别检索平台实例、内部资源和 PVC。按 Pod 引用识别活跃卷，展示容量风险、预计耗尽时间、运行异常、采集缺口及闲置候选申请量。按 PV 驱动区分对象存储与文件系统，支持搜索 PV、PVC、Pod、存储类与驱动，优先使用 Prometheus，按节点补采 Kubelet |
| 集群巡检      | 一键生成 K8S 巡检报告                           |

#### ✅ 任务中心

| 功能 | 描述 |
|:-----|:-----|
| 执行任务 | 脚本执行、批量操作 |
| 模板管理 | 任务模板定义与复用 |
| 文件分发 | 批量文件分发到目标主机 |
| 执行历史 | 任务执行记录与日志查看 |

#### 🔐 SSL证书管理

| 功能 | 描述 |
|:-----|:-----|
| 证书管理 | ACME自动申请(Let's Encrypt等)、手动导入、云厂商同步 |
| DNS验证配置 | 支持阿里云DNS验证，自动完成域名所有权验证 |
| 部署配置 | 自动部署到Nginx(SSH)和Kubernetes Secret |
| 自动续期 | 定时检查证书有效期，自动续期并部署 |
| 任务记录 | 完整的证书签发、续期、部署任务记录 |

#### 📊 监控中心

| 功能 | 描述 |
|:-----|:-----|
| 集群 Prometheus 同步 | 数据源管理 → 从 Kubernetes 同步。管理员按需批量发现已注册集群内的 Prometheus，验证后创建数据源并关联巡检。查询复用集群凭据和 API Server 地址 |
| 🖥️ 多集群节点存活看板 | 每 30 秒读取节点状态，按分钟用 Metrics Server、Kubelet 补齐 Prometheus 资源缺口，支持双 IP 搜索，区分未就绪、采集异常和状态待确认 |
| 🔔 节点离线主动推送 | 未就绪持续 1 分钟推送，单节点缺指标仅标记，资源采集全断 15 分钟按集群提醒，API 与指标同时不可用 5 分钟升级为紧急 |
| 📋 离线历史溯源与导出 | **新增**：秒级记录离线开始、恢复时间、持续时长与根因分析（DiskPressure/MemoryPressure/KubeletLost 等），支持按需一键导出 CSV 报表 |
| 🌐 域名与网络拨测 | SSL 证书有效期倒计时、HTTP 状态码、网络延迟与 DNS 耗时探测 |
| 🔌 中间件连通性测试 | 后端直连 Redis（单节点 / Cluster / Sentinel）、MySQL、PostgreSQL、Kingbase、Elasticsearch、Kafka、ZooKeeper、RocketMQ、RabbitMQ、MongoDB、Nacos 和通用 TCP。逐步显示握手、认证、读写、通告地址与清理结果，支持按模式填写连接参数、搜索 Kubernetes 集群和实例、从即时测试结果带入缺失映射、按步骤查看端点可达比例、加密目标和可展开的测试历史。写入测试需要确认当前连接配置 |
| 🚨 故障与告警引擎 | 多数据源 PromQL/SQL 自定义规则评估、P0~P3 告警分级、多通道推送与排班路由 |

#### 📈 Nginx 日志分析

| 功能 | 描述                     |
|:-----|:-----------------------|
| 数据源管理 | 支持主机 Nginx             |
| 概况统计 | 实时访客、PV/UV、今昨对比、趋势图表   |
| Top 分析 | 来路排行、受访页面、入口页面、地域分布    |
| 数据日报 | 每日请求数、UV、带宽、响应时间汇总     |
| 访问明细 | 访问日志查询、地理位置、设备信息       |
| IP 地理解析 | 使用 GeoLite2 解析 IP 地理位置 |

#### 🐍 Python 脚本库与定时调度 (script-store)

| 功能 | 描述 |
|:-----|:-----|
| [中间件数量统计](scripts/script-store/README.md) | 支持加密提交单次 CSV，逐台配置 Master 账号、密码或密钥路径，混合直连与部署机跳转，按集群 UID 去重、排除系统实例，合并 PostgreSQL 主备，提供业务数量横向汇总和分集群纵表 |
| 脚本管理 | 支持 Python 脚本在线编写、上传（.py 文件导入）、版本控制、分类管理与最大 24 小时超长超时放宽 |
| 动态入参 | 支持在脚本中定义表单变量（文本、密码、开关、文件/表格），执行时自动注入 |
| 实时执行 | 基于 WebSocket 的实时控制台流式输出，支持交互式 input 输入、动态加载状态指示与秒/分/时智能耗时展示 |
| ⏰ 定时调度 (Cron) | 内置轻量高效的 Cron 调度引擎，支持 5 段式 Cron 表达式与快捷预设，自动到期调度并生成运行日志 |
| 时间预测预览 | 支持 Cron 表达式中文自然语言语义解析与未来 5 次执行时间实时推算预览 |
| 产物画廊与解析 | 自动扫描脚本生成的文件（Excel/JSON/PNG等），支持 Excel 多工作表（Sheet）在线画廊预览与一键 ZIP 打包下载 |
| 执行历史与存储清理 | 完整的执行记录溯源，支持日志锁定保护与基于天数/失败状态的存储空间自动与手动清理 |

---

## 📝 最近更新 (Changelog)

详细版本变更记录请参阅 [CHANGELOG.md](./CHANGELOG.md)。

- **[v2.3.41] (2026-12-30)** — [中间件统计 v1.3.2](scripts/script-store/README.md) 排除平台基线检查库，修正 PostgreSQL 主备重复及部分自定义实例漏计。
- **[v2.3.40] (2026-12-29)** — [业务中间件统计](scripts/script-store/README.md) 保留原汇总，新增每个集群的两列纵表，复用原统计结果。
- **[v2.3.39] (2026-12-29)** — [中间件统计 v1.3.1](scripts/script-store/README.md) 只输出一张业务数量汇总表。
- **[v2.3.38] (2026-12-29)** — [业务中间件统计 v1.3.0](scripts/script-store/README.md) 支持十类系统过滤、MongoDB 副本归并、工作负载补查和就绪状态明细。
- **[v2.3.37] (2026-12-29)** — [中间件数量统计](scripts/script-store/README.md) 新增浏览器单次加密清单，Linux 脚本进程从管道读取，无需手工传文件到服务器。
- **[脚本库 1.2.0] (2026-12-29)** — [中间件统计](scripts/script-store/README.md) 兼容中文 Excel CSV，可从私有清单读取各 Master 与部署机的独立密码。
- **[脚本库 1.1.0] (2026-12-29)** — [中间件数量统计](scripts/script-store/README.md) 支持多 Master、独立 SSH 身份、部署机跳转和同集群去重。
- **[v2.3.36] (2026-12-28)** — 节点分盘导入后自动预检，增加挂载单元、只读状态和跨重启测试文件 SHA-256 校验。[操作手册](docs/node-disk-deploy.md)。
- **[v2.3.35] (2026-12-28)** — 节点分盘支持整批确认、自动跳过已符合布局的节点，重启回执丢失时自动重连复检。[分盘手册](docs/node-disk-deploy.md)。
- **[v2.3.34] (2026-12-28)** — 修复节点分盘空盘误拦截，前置显示阻断原因，区分已符合布局和待分盘节点。[分盘手册](docs/node-disk-deploy.md)。
- **[v2.3.33] (2026-12-28)** — 清除前端 647 条存量类型诊断，修复角色查询、岗位列表和终端生命周期等问题，恢复完整前端构建。[升级说明](CHANGELOG.md#v2333)。
- **[v2.3.32] (2026-12-26)** — 主机管理新增交互式节点分盘，支持批量查盘、变更预览、串行执行及结果导出。[操作手册](docs/node-disk-deploy.md) · [升级说明](CHANGELOG.md#v2332)。
- **[v2.3.31] (2026-12-24)** — 节点资源自动补采、PVC 本地预测与分级通知。[查看升级说明](CHANGELOG.md#v2331)。
- **[v2.3.30] (2026-12-24)** — 节点监控复用双 IP 映射，区分未就绪与采集异常，合并集群采集通知。[查看升级说明](CHANGELOG.md#v2330)。
- **[v2.3.29] (2026-12-23)** — Kafka 外部访问批量检查、单实例修复与回退、滚动更新跟踪。[查看升级说明](CHANGELOG.md#v2329)。
- **[v2.3.28] (2026-12-23)** — 企微长连接新增运维群绑定、分级推送、独立回执及限速，保留原个人绑定。[升级说明](CHANGELOG.md#v2328)。
- **[v2.3.27] (2026-12-23)** — PVC 告警支持分类型配置、低剩余容量提醒、保存前预估及分级限速。[查看升级说明](CHANGELOG.md#v2327)。
- **[v2.3.26] (2026-12-23)** — 监控中心新增中间件监控，按实例展开卷、查看趋势与覆盖，个人告警合并重复的实例信息。[查看升级说明](CHANGELOG.md#v2326)。
- **[v2.3.25] (2026-12-23)** — 集群巡检与企业微信按实例定位到完整 PVC，新增 DevOps 自动范围。[查看识别规则](CHANGELOG.md#v2325)。
- **[v2.3.24] (2026-12-22)** — Windows 告警服务新增离线自检、配置路径和分项错误码。详见[升级操作](docs/alert-relay-windows.md)。
- **[v2.3.23] (2026-12-22)** — 个人告警更新为 Stratos 模板，新增 NodeNotReady 详情、PVC 触发原因和恢复时长。详见[后端升级说明](CHANGELOG.md#v2323)。
- **[v2.3.22] (2026-12-22)** — 新增企业微信个人告警中转，支持内网 Linux 与双网 Windows 分开部署。详见[配对和测试](docs/alert-relay-windows.md)。
- **[v2.3.21] (2026-12-22)** — PVC 面板新增特殊存储，按实际 PV 驱动识别对象存储，单独统计活跃文件系统覆盖率。详见[指标口径与更新步骤](CHANGELOG.md#v2321)。
- **[v2.3.20] (2026-12-22)** — PVC 容量监控分开统计活跃卷覆盖率、Pod 异常和闲置候选，细分 Prometheus 代理 503 提示。详见[升级与回退](CHANGELOG.md#v2320)。
- **[v2.3.19] (2026-12-18)** — 修复集群注册、数据源测试等页面的黑底黑字问题，支持从 v2.3.18 单独更新前端。详见[更新与回退说明](CHANGELOG.md#v2319)。
- **[v2.3.18] (2026-12-18)** — 支持从已注册 Kubernetes 集群批量接入 Prometheus，保留已有绑定。详见[同步与部署说明](CHANGELOG.md#v2318)。
- **[v2.3.17 差分更新] (2026-12-18)** — 支持从指定 ARM64 旧包生成小型差分包。离线检查旧版、还原后端并校验，仅传输发生变化的前端文件。详见[差分更新说明](CHANGELOG.md#delta2317)。
- **[v2.3.17] (2026-12-18)** — 集群注册和编辑显示 KubeConfig 当前上下文、用户及凭据来源，修复文件读取竞态和替换失败后的状态误报。详见[导入说明](CHANGELOG.md#v2317)。
- **[v2.3.16] (2026-12-17)** — 简化中间件连通性表单，显示各阶段端点可达数和告警。RocketMQ 返回 Broker 名称和编号，方便核对外部入口。详见[连接测试说明](CHANGELOG.md#v2316)。
- **[v2.3.15] (2026-12-17)** — 容量监控优先使用独立关联的数据源，未绑定或共用数据源的集群尝试通过 API Server 访问本集群 Prometheus。页面标明补采来源及缺失原因。中间件发现支持通过 Traefik Service 或手动 VIP 解析 TCP 入口。详见[补采与发现说明](CHANGELOG.md#v2315)。
- **[v2.3.14] (2026-12-17)** — 监控中心 → 中间件连通性测试支持 Nacos 2.x、3.x 注册中心只读查询。默认 API 端口 8848，支持指定分组、命名空间 ID、服务名和可选 gRPC 端口检查。同步更新前后端。
- **[v2.3.13] (2026-12-17)** — 中间件测试按协议提示连接入口，Redis 模式前置，修复发现窗口集群列表裁切，补充 PVC 快照刷新说明。基于 v2.3.12 仅更新前端。
- **[v2.3.12] (2026-12-16)** — Kubernetes → 集群巡检新增静默 PVC 容量监控。管理员在「巡检配置」为每个集群关联独立 Prometheus，默认按名称或别名中的中间件、middleware、DBS 纳入，也可手动开关。后台每 5 分钟核对已绑定卷和 kubelet 指标，风险分级与采集缺口在页面汇总，不发弹窗或外部通知。详见[容量监控说明](CHANGELOG.md#v2312)。
- **[v2.3.11] (2026-12-15)** — 全平台审查补齐管理接口鉴权，修复日志脱敏、SSO 退出、节点 SSH 参数、日志采集测试与 Windows 日志轮转。使用域名或反向代理时，可通过 `server.frontend_url`、`server.external_url` 或 `OPSHUB_PUBLIC_HOST` 明确设置通知链接地址。
- **[v2.3.10] (2026-12-15)** — 修复中间件写入确认过期、历史与状态不同步、SQL 错误丢失和 TLS/Elasticsearch 结果误判。Kubernetes 发现过滤无法一一对应的 Pod 映射和混合协议路由。
- **[v2.3.9] (2026-12-15)** — 中间件连通性新增 Kafka、ZooKeeper、RocketMQ、RabbitMQ、MongoDB 和 Kubernetes 发现，修复 Redis Cluster TLS、Sentinel 密码加密与多地址回退。Kafka 和 RocketMQ 写入验证使用已有专用 Topic，消息按服务端保留策略清理。
- **[v2.3.8] (2026-12-15)** — 新增 Redis、MySQL、PostgreSQL、Kingbase、Elasticsearch 与通用 TCP 的连通性探测。
- **[v2.3.7] (2026-12-09)**: 打通 UC（UCloud 专有云）云主机同步/导入主机管理全链路并完善 API 字段解析与前端展示（修复 `toInfoVO` 遗漏 `EIP` 与 `BaseURL` 更新问题，完整解析 CPU/内存/磁盘/可用区/业务组/项目标签，支持主机管理按云账号/类型/EIP 检索与「云规格」清晰展示）。
- **[v2.3.3] (2026-12-04)**: 根治 2,000+ Pod 场景 Chrome 内存飙升 1GB+ 与切集群假死（`ResourceTable` 分页与去 `TransitionGroup`、关闭表格徽章 GPU 脉冲、`shallowRef`、`keep-alive max=3`、资源树渐进加载显示全量 Pod），同步修复并排终端 WebSocket/Bash 连接、HTTP `blob:` 导出告警及容器 CPU/内存真实配额指标。
- **[v2.3.2] (2026-12-04)**: 升级 `UiTooltip` 为 `Teleport` + 视口防碰撞定位，解决侧边栏提示左截断与 K8s 工作台长节点名撞字/窄屏裁切问题；按 Grafana / Datadog 风格重构监控总览（48px 控制条、4 列可下钻 KPI、P0/P1/P2 趋势胶囊与紧凑节点状态矩阵）。
- **[v2.3.1] (2026-12-02)**: 补齐 Kubernetes 集群巡检主页面（`ClusterInspection.vue`）与巡检明细表（`InspectionCheckTable.vue`）浅色工程工具风改版，完成评分圆环卡片、浅色表头与焦点环统一，达成全站 100% 样式收口。
- **[v2.3.0] (2026-12-02)**: 完成全平台四批次（资产/系统/监控/日志/Kubernetes 全模块/任务脚本/身份插件/AIOps 等 160+ 业务文件）Light Engineering Tooling 浅色工程工具风统一改版，彻底清理遗留黑金/渐变成色与超限阴影圆角，零对比度隐患并通过生产构建与 ARM64 产物同步。
- **[v2.2.1] (2026-12-02)**: 浏览器标签页 Favicon 加版本号强制刷新并与 Strata 品牌标对齐（清空自定义 Logo 自动回退默认标），标签页标题随路由动态显示为「页面名 · 品牌名」。
- **[v2.1.1] (2026-12-02)**: 登录页 3D 几何体移至右下角避让文字并精简左栏文案、补全验证码失败「点击重试」态，移除 K8s 集群总览写死的 Request 假数据与冗余图表副标题。
- **[v1.4.6] (2026-09-18)**: 脚本库超时时间上限放宽至 24 小时（86400秒），提供快捷预设与智能中文单位换算，优化控制台与历史耗时展示。
- **[v1.4.5] (2026-09-16)**: 专有云 IPSet 原生 Type 分类规范升级与免注解集群节点多级对齐引擎强化，内置 630+ 节点权威对照库。
  - 🔍 **工作负载模块支持 Pod 运行状态精准筛选**：优化底层状态解析（自动识别 `CrashLoopBackOff`、`ImagePullBackOff`、`OOMKilled` 等容器级等待与异常终止原因，解决原生状态仍显示为 Running 的问题）；后端全链路 API（`GetWorkloads`、`ListPods`、`GetWorkloadPods`）支持 `status` 过滤参数；前端工作负载列表新增 Pod 状态选择器与实时响应式过滤。
- **[v1.3.1] (2026-09-08)**:
  - 📊 **跨集群节点全局导出（仅限管理员）**：新增 `GET /plugins/kubernetes/resources/nodes/export/all-clusters` API，一键导出全量集群节点基本信息为 Excel (.xlsx) 文件，支持多集群超时隔离与管理员鉴权。
- **[v1.2.1] (2026-08-25)**:
  - 🚀 **Arthas Java 应用诊断纯内网环境与离线注入全面适配**：优化公网下载探测超时（2s 快速探活），杜绝内网无公网环境下触发 Nginx 504 网关超时；支持内嵌全量离线包自动推入与免 `tar` 镜像降级注入；优化 Java 扫描与深度排查；前端增加 504 错误自适应诊断提示。
- **[v1.2.0] (2026-08-25)**:
  - 🌟 **新增 Python 脚本定时调度 (Cron 计划任务)**：支持 5 段式 Cron 语法与常用快捷别名、可视化调度管理控制台、未来 5 次执行时间预估与中文自然语言语义解析、到期自动沙箱执行与产物归档。
  - ⚡ **优化 Excel 报表在线预览与容错**：增加缺失解析库时的友好降级提示，杜绝乱码；优化产物收集机制，精准捕获当次新报表。
  - 🛠️ **标准化生产构建与部署脚本**：统一 PowerShell 发布脚本与生产部署路径。
- **[v1.1.0] (2026-08-22)**:
  - 🌟 **新增 Python 脚本库基础平台**：支持脚本在线管理、动态表单参数、WebSocket 实时输出流、Excel/JSON 产物多 Sheet 画廊在线预览与执行历史管理。

---

## 🛠️ 技术栈

### 后端

| 技术 | 版本 | 描述 |
|:-----|:-----|:-----|
| `Go` | 1.21+ | 后端开发语言 |
| `Gin` | 1.11+ | 高性能 HTTP Web 框架 |
| `GORM` | 1.31+ | Go 语言 ORM 库 |
| `client-go` | 0.35+ | Kubernetes Go 客户端 |
| `jwt-go` | 5.3+ | JWT 认证 |
| `zap` | 1.27+ | 高性能日志库 |

### 前端

| 技术 | 版本 | 描述 |
|:-----|:-----|:-----|
| `Vue` | 3.5+ | 渐进式 JavaScript 框架 |
| `TypeScript` | 5.9+ | 类型安全的 JavaScript |
| `Element Plus` | 2.13+ | Vue 3 UI 组件库 |
| `Vite` | 5.4+ | 下一代前端构建工具 |
| `xterm.js` | 6.0+ | Web 终端模拟器 |

---

## 📦 快速开始

### 环境要求

- Go 1.21+
- Node.js 18+
- MySQL 8.0+
- Redis 6.0+

### 1. 克隆项目

```bash
git clone https://github.com/ydcloud-dy/opshub.git
cd opshub
```

### 2. 初始化数据库

```bash
# 创建数据库
mysql -u root -p -e "CREATE DATABASE opshub CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"

# 导入初始化脚本
mysql -u root -p opshub < migrations/init.sql
```

### 3. 配置后端

```bash
cp config/config.yaml.example config/config.yaml
# 编辑 config.yaml 修改数据库连接信息
```

### 4. 启动服务

```bash
# 启动后端
go run main.go server

# 启动前端（新终端）
cd web && npm install && npm run dev
```

### 5. 访问系统

- 前端地址：http://localhost:5173
- 后端 API：http://localhost:9876
- Swagger 文档：http://localhost:9876/swagger/index.html

### 默认账号

| 用户名 | 密码 |
|:-------|:-----|
| `admin` | `123456` |

> ⚠️ **重要**: 生产环境请立即修改默认密码！

---

## 🚢 部署方式

我们提供多种部署方式，请根据实际环境选择：

| 部署方式 | 适用场景 | 复杂度 |
|:---------|:---------|:-------|
| Docker Compose | 快速体验、开发测试 | 简单 |
| Kubernetes | 生产环境、高可用部署 | 中等 |
| 源码部署 | 开发调试、二次开发 | 中等 |

**👉 [查看完整部署文档](docs/deployment.md)**

### 快速开始（Docker Compose）

```bash
# 克隆项目
git clone https://github.com/ydcloud-dy/opshub.git
cd opshub

# 启动服务
docker-compose up -d

# 访问系统
# 前端：http://localhost:5173
# 后端：http://localhost:9876
```

---

## 📖 项目文档

| 文档 | 链接 |
|:-----|:-----|
| 🚀 部署指南 | [docs/deployment.md](docs/deployment.md) |
| 📘 数据库初始化 | [migrations/README.md](migrations/README.md) |
| 📗 Kubernetes 插件 | [docs/plugins/kubernetes.md](docs/plugins/kubernetes.md) |
| 📙 任务中心插件 | [docs/plugins/task.md](docs/plugins/task.md) |
| 📕 监控中心插件 | [docs/plugins/monitor.md](docs/plugins/monitor.md) |
| 🔐 SSL证书插件 | [docs/plugins/ssl-cert.md](docs/plugins/ssl-cert.md) |
| 📈 Nginx日志分析插件 | [docs/plugins/nginx.md](docs/plugins/nginx.md) |

---

## 🏗️ 系统架构

![img.png](docs/images/img.png)

---

## 📁 项目结构

```
opshub/
├── cmd/                    # 命令行入口
├── config/                 # 配置文件
├── internal/               # 核心模块
│   ├── biz/               # 业务逻辑层
│   ├── data/              # 数据访问层
│   ├── plugin/            # 插件系统
│   └── server/            # HTTP 服务
├── plugins/                # 插件目录
│   ├── kubernetes/        # K8S 管理插件
│   ├── task/              # 任务中心插件
│   ├── monitor/           # 监控中心插件
│   ├── ssl-cert/          # SSL证书管理插件
│   └── nginx/             # Nginx日志分析插件
├── migrations/             # 数据库脚本
├── web/                    # 前端代码
│   ├── src/
│   │   ├── plugins/       # 前端插件
│   │   ├── views/         # 页面视图
│   │   └── api/           # API 请求
│   └── package.json
├── docker-compose.yml
├── Dockerfile
├── Dockerfile.log-gateway # 独立日志接入服务镜像
├── Dockerfile.log-writer  # 独立日志写入服务镜像
└── main.go
```

---

## 🤝 贡献指南

欢迎提交 Issue 和 Pull Request！

1. Fork 本仓库
2. 创建特性分支 (`git checkout -b feature/AmazingFeature`)
3. 提交更改 (`git commit -m 'Add some AmazingFeature'`)
4. 推送到分支 (`git push origin feature/AmazingFeature`)
5. 提交 Pull Request

---

## 📄 许可证

本项目采用 [MIT License](LICENSE) 开源许可证。

---

## 📞 联系方式

- 📮 Issue: [GitHub Issues](https://github.com/ydcloud-dy/opshub/issues)
- 📧 Email: dycloudlove@163.com


---

## 📝 最近更新 (Changelog)

### [v1.3.1] - 2026-09-08
- **📊 新增：跨集群节点全局导出接口（管理员专用）** — 一键导出所有集群节点的节点名称、角色、集群名/环境、内网IP、EIP，输出为带样式的 `.xlsx` Excel 文件，含蓝色表头、交替行色与列宽优化，单集群超时自动跳过。

### [v1.3.0] - 2026-08-26
- **🔔 新增：监控大盘集群节点离线自动探测与实时 WebSocket 推送机制** — 后台多集群并发节点探测、根因智能解析、常驻弹窗告警、离线历史永久落库与 CSV 导出报表。

### [v1.2.1] - 2026-08-25
- **🚀 优化：Arthas Java 应用诊断纯内网/离线环境深度适配** — 解决内网 504 超时、全离线免 tar 注入降级、Java 路径扫描优化。

> 完整日志请查看 [CHANGELOG.md](./CHANGELOG.md)

---

<p align="center">
  <b>如果觉得项目有帮助，欢迎 Star ⭐ 支持！</b>
</p>
