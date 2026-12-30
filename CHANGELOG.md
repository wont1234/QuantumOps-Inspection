# 📋 OpsHub 更新日志 (Changelog)

All notable changes to this project will be documented in this file.

<a id="v2341"></a>
## [v2.3.41] - 2026-12-30

- 脚本库 → 中间件数量统计 v1.3.2。默认精确排除 PostgreSQL 平台基线检查库，不排除整个 baseline 命名空间。保留已部署但未就绪的业务实例。
- 主备按实例控制器和父资源归并，补充 pgsql 镜像及 PG 资源识别。保留横表和纵表。
- 后端兼容 v1.3.1 原文。只需过滤基线库时，也可直接使用旧版脚本的 exclude_instances 文本参数。[操作说明](scripts/script-store/README.md)。

<a id="v2340"></a>
## [v2.3.40] - 2026-12-29

- 脚本库 → 中间件数量统计。保留原横表，另生成分集群纵表 middleware_by_cluster.csv，并追加到控制台输出。保留零值和不完整标记，不增加集群查询。
- 实时执行串行写入输出，保证两列汇总在脚本输出完成后显示。HTTP 和定时执行也生成纵表。
- 从 v2.3.39 仅升级后端，原 v1.3.1 脚本、参数和 CSV 模板保持不变。

<a id="v2339"></a>
## [v2.3.39] - 2026-12-29

- 脚本库 → 中间件数量统计 v1.3.1。仅保留十类业务中间件数量及总计，输出单个 middleware_count.csv，不采集就绪状态。保留系统空间过滤、MongoDB 副本集合并和集群去重。
- 从 v2.3.37 直接升级后端后替换脚本，原有清单无需调整。

<a id="v2338"></a>
## [v2.3.38] - 2026-12-29

- 脚本库 → 中间件数量统计。v1.3.0 对十类中间件统一过滤系统空间，合并 CR 和工作负载，补查 MongoDB 副本集。新增实例状态与排除明细。
- 已部署包含就绪、未就绪和未知，按集群及类型统计。支持追加系统空间、业务例外及单个实例排除。
- 更新 ARM64 后端配套脚本校验，继续允许 v1.2.0 原文。升级后按[操作说明](scripts/script-store/README.md)替换脚本正文。前端无变化。

<a id="v2337"></a>
## [v2.3.37] - 2026-12-29

- 脚本库 → 中间件数量统计。配套 v1.2.0 脚本的 master_file 文件参数支持浏览器加密后随执行提交，单次有效期 15 分钟，最大 512 KiB。
- 新增 POST /api/v1/plugins/script-store/scripts/:id/master-key。绑定账号和脚本，校验脚本正文。实时、HTTP 执行均使用 Linux 匿名管道，不保存上传清单。仍应使用可信 HTTPS。
- 同时更新前后端，刷新浏览器，把 master_file 设为表格/文件。不会覆盖现有脚本记录。[操作手册](scripts/script-store/README.md)。

## [中间件数量统计脚本 1.2.0] - 2026-12-29

- 脚本库 → 中间件数量统计。支持中文 Excel 的 GBK、GB18030 和带 BOM 的 UTF-16 文件，保留原 UTF-8 模板。
- 支持从平台机私有清单分别读取 Master 和部署机密码。含密码清单需限制为仅属主可读写。详见[使用说明](scripts/script-store/README.md)。

## [中间件数量统计脚本 1.1.0] - 2026-12-29

- 脚本库 → 中间件数量统计。新增 Master CSV 清单，独立配置目标及部署机账号、端口和密钥路径。支持直连与跳转混用，严格校验 SSH 主机指纹。
- 按 kube-system UID 去重，同集群入口可接替，输出汇总、明细和入口核对三份报表。查询不完整时仅显示已获取小计。
- 独立脚本更新，无需升级平台。详见[配置与替换步骤](scripts/script-store/README.md)。

<a id="v2336"></a>
## 🛠️ [v2.3.36] - 2026-12-28

- 节点分盘导入 Excel 后直接只读预检，支持按角色识别 vd、sd、xvd 连续盘序，保留手动指定和整批确认。
- 检查挂载单元、实际读写状态和 fstab 只读选项。勾选重启后自动同步并校验测试文件，重启后复核 SHA-256，全部通过后清理。校验异常停止后续节点。
- v2.3.35 → v2.3.36 更新 Linux ARM64 后端及前端。请等待现有任务结束再升级，刷新后重新导入。详见[分盘手册](docs/node-disk-deploy.md)。

<a id="v2335"></a>
## 🛠️ [v2.3.35] - 2026-12-28

- 节点分盘按轮汇总 SSH 指纹，全部预检通过后自动进入整批确认。符合布局的节点保留记录，自动跳过写盘与重启。
- 可选逐台重启复检。重启回执丢失时自动重连，验证启动标识、挂载和 fstab，不重复下发重启。失败或超时停止后续节点。
- v2.3.34 → v2.3.35 同时更新 ARM64 后端与前端。等待任务结束后升级，刷新页面重新预检。详见[分盘手册](docs/node-disk-deploy.md)。

<a id="v2334"></a>
## 🛠️ [v2.3.34] - 2026-12-28

### ⚡ 优化与修复

- 主机管理 → 节点分盘。修复 wipefs 将输出列参数误作偏移量导致新盘预检失败的问题。预检和写盘前复核使用同一个只读检查函数，旧版工具不支持选择列时检查只读列表。签名、挂载、子设备、交换空间或命令失败仍拦截。
- 节点详情顶部展示阻断原因，区分待分盘、已符合、未通过和未检状态。右下角“开始分盘 · 核对变更”只打开确认页。保留逐台核对、输入确认文字、写入前复检和批次失败停止。
- 增加 wipefs 参数校验、旧版本工具、命令异常、blkid 异常和已检测签名的回归测试。

### 🛠️ 构建与部署

- v2.3.33 → v2.3.34 需更新 ARM64 后端和静态资源。待现有任务结束后再升级。升级不会自动操作磁盘，刷新页面后请重新预检。详见[分盘手册](docs/node-disk-deploy.md)。

<a id="v2333"></a>
## 🛠️ [v2.3.33] - 2026-12-28

### ⚡ 优化与修复

- 清除前端应用原有 647 条 TypeScript 诊断，保留严格检查、未使用声明检查和原有编译范围。清理未引用的组件逻辑和空监听器，区分运行时导入与类型导入。
- 修正插件重定向路由、登录多因素认证响应、身份凭证、权限提交、告警模板与域名监控参数类型。岗位列表加载失败时显示错误并清空列表，防止将模拟岗位误认为真实数据。
- 补全 Kubernetes 角色绑定用户查询导入，修复凭据下载文件名引用。集群未选定时暂缓创建相关子组件，处理容器和卷索引失效、终端关闭后收到异步回调等边界情况。
- 修正诊断面板的 ANSI 转义序列，改进 Markdown 表格、巡检 Cron、上传文件及监控数据的缺失值处理。

### 🛠️ 构建与部署

- 在 `web` 目录执行 `npx vue-tsc --noEmit -p tsconfig.app.json` 和 `npm run build` 验证。无需调整编译选项。
- 基于 v2.3.32 的前端补丁只更新 Nginx 静态文件。解压后依次执行 `bash web-delta/update.sh check` 和 `bash web-delta/update.sh`，回退使用 `bash web-delta/update.sh rollback`。保留原版后端和 Windows 中转服务。

<a id="v2332"></a>
## ✨ [v2.3.32] - 2026-12-26

### ✨ 新增功能

- 主机管理 → 节点分盘。管理员可从已选资产、临时节点或 Excel 创建清单，按工作节点、块存节点、主控节点选择实际整盘。支持 EIP、内网直连及 SSH 部署机跳转，核对指纹后只读预检，逐台展示设备、容量、序列号、卷组、挂载与拦截原因。
- 在 `/api/v1/hosts/disk-deploy` 下新增 GET `layouts`、`template`、`job` 和 POST `import`、`inspect`、`execute`、`stop`、`export`。批量操作逐台执行，可查看进度、导出 Excel、在当前节点完成后停止，故障时跳过余下节点。

### ⚡ 优化与修复

- 拦截系统盘、设备冲突、已有签名、非预期 LVM 布局和危险挂载。写入前比对预检摘要，备份 fstab，仅处理选中的目标。caas-lvm 只创建卷组。默认不迁移数据、不重启，不修改 SELinux 设置。
- 非空目录默认拦截。停服迁移只允许符合条件的 containerd 和 kubelet 新卷。迁移前检查子挂载及残留容器进程，复制后校验，保留原数据。可选重启前后独立复检。导入口令不返回浏览器，操作审计增加临时凭据票据和计划令牌列表脱敏。

### 🛠️ 构建与部署

- 由 v2.3.31 升级需同步更新 ARM64 后端与前端。无需更新 Windows 告警中转程序。Go 服务内嵌 Bash，目标机预置依赖及单机验收步骤见[操作手册](docs/node-disk-deploy.md)。
- 升级本身不触发节点操作。执行分盘会写盘和格式化新卷，应用回滚不能撤销磁盘变更。请在正式使用前用空白测试机完成验证。

<a id="v2331"></a>
## ✨ [v2.3.31] - 2026-12-24

- 监控首页的节点看板显示自动补采、资源来源与根分区覆盖数。展开集群后悬浮节点查看明细。中间件监控 → 集群覆盖可核对就绪节点、资源和活跃 PVC 覆盖数。原有只读接口 `/api/v1/plugins/monitor/cluster-nodes` 和 `/api/v1/plugins/kubernetes/middleware-capacity` 增加来源与覆盖字段。
- 沿用启用的监控数据源及其 Kubernetes 关联。每 30 秒核对 Ready，每分钟更新 CPU、内存。优先 Prometheus，缺失时整群读取 Metrics Server，仍不完整时按节点读取 Kubelet Summary。根分区约 5 分钟更新，与 PVC 采样短期共享 Summary 响应。整群无 Prometheus 资源样本且补采成功，15 分钟后重试首选来源。不会修改 ServiceMonitor、PodMonitor 或 Prometheus。
- 资源补采采用可分配 CPU 和内存作分母。来源变化重置持续确认，复用快照不累计次数。补采成功仅显示来源，资源真实超限仍按订阅处理。集群资源全部缺失持续 15 分钟提醒，API 与节点指标同时不可用持续 5 分钟紧急提醒。未就绪持续 1 分钟通知。
- 活跃文件系统 PVC 缺少有效 Prometheus 历史时，每 5 分钟按集群和 PVC UID 保存容量与剩余字节。保留 7 天，按近 1、6 小时净增长预测。扩容、来源变化或采样长时间中断后重新积累。当前水位与剩余量规则不等待历史。卷详情显示预测来源。
- 从 Linux ARM64 v2.3.30 升级前备份平台数据库。启动时自动创建 `monitor_volume_history` 表并补充个人资源提醒限流字段。文件回退不会撤销数据库变更。Windows 中转程序保持原版本。

<a id="v2330"></a>
## ✨ [v2.3.30] - 2026-12-24

- 关联集群每轮只读取一次 Kubernetes 节点清单。按集群和节点 UID 区分实例，批量复用节点 IP 对照表和主机资产。节点看板可按两个地址检索，与企微使用同一轮采样。
- Ready=False 或 Unknown 持续 1 分钟推送未就绪告警，附原因和脱敏后的原始说明。API 读取失败时状态待确认，缺样本不触发节点紧急或恢复通知。未绑定集群的数据源保留明确的 Prometheus Ready 指标判定。
- 单节点缺指标或采集异常仅标橙。已关联集群整体无可用节点指标持续 5 分钟，按集群、接收端首报一次，连续两次正常才通知恢复。监控页按轮刷新，取消逐节点常驻弹窗。
- Linux ARM64 v2.3.29 → v2.3.30。升级前备份数据库。服务启动时自动补充节点事件身份、队列暂停和限流字段。旧按 IP 生成的节点及资源待发队列会重建，旧未结束的离线记录静默结案，保留历史。文件回退不会撤销数据库变更。无需更新 Windows 中转程序。

<a id="v2329"></a>
## ✨ [v2.3.29] - 2026-12-23

### ✨ 新增功能
- 「监控中心 → 中间件监控 → Kafka 外部访问」面向平台管理员。支持跨集群并行检查 KafkaCluster、StatefulSet、Pod、IngressRouteTCP、Service 和 Endpoints，按实例聚合异常。不自动变更、不新增企微推送。
- 新增 /api/v1/plugins/kubernetes/kafka-access/ 下的 scan、preview、commit、progress。仅对已验证的三副本缺参场景开放修复。提交前复核 Exporter 指标，执行 Kubernetes 服务端模拟，校验预览令牌与资源版本。每次仅操作一个实例。

### 🔧 优化与修复
- 一次补齐 EnableExternal、MultiAddresses 和 ExternalAddress，防止只打开开关导致通告地址为空。使用 CR 注解记录定向回退信息。仅支持回退本功能执行的变更。跟踪滚动状态，不执行 Pod 删除或 PVC 修改。
- 新增[故障时间线、外部暴露触发证据和恢复手册](docs/kafka-external-recovery.md)。

### 📦 构建与部署
- 适用 Linux ARM64 v2.3.28 → v2.3.29 差分包，无新增数据库表，无需升级 Windows 中转程序。升级不会自动修改集群。平台文件回滚不会撤销 Kafka 配置。

<a id="v2328"></a>
## ✨ [v2.3.28] - 2026-12-23

### ✨ 新增功能
- 「监控中心 → 通知对象 → 企微告警中转」支持一个运维群。管理员通过 /api/v1/alert-relay 生成十分钟一次性配对码，由已绑定本人在群内 @机器人完成配对。测试回执成功后才可启用群推送。
- 支持仅个人、个人和群聊、仅群聊。群聊可分别选择 PVC 严重及紧急、仅紧急或关闭，单独勾选 NodeNotReady、节点资源。投递记录区分目标。

### 🔧 优化与修复
- 保留个人事件键和冷却时间。群内单独合并、去重和退避，紧急每 30 秒最多一批，其他正式告警每分钟最多一批。只有接收过告警的目标才通知恢复。解绑取消群待发消息，保留个人配置。

### 📦 构建与部署
- 先备份数据库，确保允许加列，安装 v2.3.27 → v2.3.28 Linux ARM64 差分包，再升级 Windows x64 中转服务。原个人绑定和服务账号继续使用，旧代理不会领取群消息。回滚前先解绑群聊。详见[操作指南](docs/alert-relay-windows.md)。

<a id="v2327"></a>
## ✨ [v2.3.27] - 2026-12-23

### ✨ 新增功能
- 管理员在「监控中心 → 中间件监控 → 告警策略」调整三类规则。预估基于当前可见快照，不代表实际消息数。保存影响所有受监控集群，下轮采集生效，保留企微推送开关和已有绑定。
- 空间和 inode 分别判断，剩余量仅在空间使用率达到启用水位时判断。取最高等级，同级取较短确认时间。预警仅在页面显示，预计耗尽不超过 72 小时也会预警。

| 默认策略 | 使用率预警 / 严重 / 紧急 | 剩余量启用水位 | 剩余严重 / 紧急 | 预计耗尽严重 / 紧急 | 严重水位 / 剩余严重 / 趋势复核 |
| --- | --- | --- | --- | --- | --- |
| 数据库（Kingbase、MySQL、PostgreSQL、MongoDB） | 80 / 85 / 90% | 75% | 2 / 1 GiB | 48 / 12 小时 | 15 / 10 / 5 分钟 |
| 中间件及其他 | 85 / 90 / 95% | 85% | 1 / 0.5 GiB | 24 / 6 小时 | 10 / 10 / 5 分钟 |
| 基础组件（Prometheus、Grafana、Harbor 等） | 85 / 90 / 95% | 85% | 1 / 0.5 GiB | 24 / 6 小时 | 10 / 10 / 20 分钟 |

### 🔧 告警降噪
- 每 5 分钟采集。紧急水位和紧急剩余量首次采到即入队，严重趋势取严重水位与趋势复核时间的较长值，紧急趋势等待趋势复核。连续两次正常才通知恢复。
- 默认严重每 12 小时、紧急每 2 小时重复。升级可提前通知。紧急期间剩余量减半或预计 2 小时内耗尽，同一轮最多额外提前提醒一次，间隔至少 15 分钟。
- 同集群同等级 PVC 合并，每批最多 8 卷。紧急批次间隔至少 30 秒，其余 PVC 批次至少 60 秒。节点告警维持原策略。

### 📦 升级说明
- 使用 v2.3.26 → v2.3.27 Linux ARM64 差分包，先备份平台数据库并确保允许自动加列。无需更新 Windows 中转。更新脚本的回滚只还原程序和前端文件。
- 已开启 PVC 推送的环境在升级后自动使用新默认值。若需先调整规则，可在升级前暂停个人推送，确认策略后再开启。

<a id="v2326"></a>
## ✨ [v2.3.26] - 2026-12-23

### ✨ 新增功能
- 监控中心 → 中间件监控（/monitor/middleware-monitor）独立展示存储与挂载情况。提供风险分布、类型最高水位排行、实例展开、卷列表、风险事件和集群覆盖。按集群 ID、命名空间、类型、实例名聚合，缺少实例名的卷单列，风险取最高级别。
- 卷详情提供资源标识复制、节点、存储类扩容标志、近期风险变化和 1 小时 / 6 小时 / 24 小时 / 7 天空间使用率趋势。扩容标志不代表底层资源池容量充足。
- GET /api/v1/plugins/kubernetes/middleware-capacity 沿用集群管理权限，仅读取快照。趋势按 cluster 和 volume（命名空间/PVC）按需读取。按 PVC UID 保留最近 24 小时采样和更早的小时采样，最长 7 天，每卷最多 12 条风险变化。进程重启、卷重建、数据源变更或采集中断后可能重新积累。风险变化与企业微信投递记录分开。

### ⚡ 优化与修复
- 巡检页面移除实时容量表，原有范围和数据源设置继续在巡检配置管理。后台每 5 分钟采集，可见页面每分钟读取，刷新不发起集群巡检。搜索自动清除状态限制。
- 同批同一集群、命名空间、实例类型和名称、同风险等级的 PVC 消息合并标题与相同时长，保留完整卷名与各自水位。保留提醒频率和逐卷回执，未增加推送渠道。

### 🛠️ 构建与部署
- 从 Linux ARM64 v2.3.25 使用前后端差分包，Windows v2.3.24 代理保持不变。备份后在独立目录解压，执行 `bash delta/update.sh check && bash delta/update.sh`，保存输出的回滚命令。刷新浏览器并核对监控中心菜单。新页面需要监控和 Kubernetes 插件处于启用状态。

<a id="v2325"></a>
## ✨ [v2.3.25] - 2026-12-23

### ✨ 新增功能
- 容器管理 → 集群巡检 → PVC 容量监控按命名空间和实际卷引用关联实例。KubeBlocks 优先使用 cloud.kubeblocks.io/cluster，app.kubernetes.io/instance 仅作资源名，workloads.kubeblocks.io/instance 仅作 InstanceSet。可展开 Pod 查看来源，搜索实例、资源名、InstanceSet、Pod、PVC 或 PV。
- 支持从 cnpg.io/cluster、elasticsearch.k8s.elastic.co/cluster-name、strimzi.io/cluster 和 operator.prometheus.io/name 获取对应控制器的实例标识。缺少可信标签时不猜测平台名，标签冲突时提示核实。Prometheus、Grafana 等新增类型识别。
- PVC 自动范围新增名称或别名包含 DevOps、DevPos 的集群，保留 DBS、中间件及手动开关。若原来已打开个人 PVC 推送，新纳入的集群也按相同阈值推送。

### ⚡ 优化与修复
- 企业微信按卷分行显示实例和完整 PVC 名，时长改用小时、分钟，隐藏低于预警线的 inode 数值。仍按卷 UID 去重，保持原阈值与提醒频率。

### 🛠️ 构建与部署
- Linux ARM64 从 v2.3.23 使用前后端差分包升级，Windows v2.3.24 服务不变。升级后强制刷新页面，等待后台采集，无需重新配对。

<a id="v2324"></a>
## 🛠️ [v2.3.24] - 2026-12-22

### ⚡ 优化与修复
- Windows 个人告警中转服务完成本地配置、DPAPI 和绑定检查后才报告运行中。细分服务退出码并记录可写目录中的启动错误。新增 --config-dir 和不联网的 --check。

### 🛠️ 构建与部署
- 仅更新 Windows x64 中转程序，保留 v2.3.22 / v2.3.23 平台和绑定。详见[服务检查及回退](docs/alert-relay-windows.md)。

<a id="v2323"></a>
## ✨ [v2.3.23] - 2026-12-22

### ✨ 新增功能
- 企业微信个人告警统一使用 Stratos · 云枢运维平台，显示风险等级、持续时间与北京时间，合并消息标明本批数量。PVC 附中间件类型、剩余与总量、增长窗口、触发阈值和处置建议。
- 从已注册集群同步的数据源检测到 NodeNotReady 时，按原始节点名只读请求 Kubernetes Node，附 Ready 状态、Reason 与 Message 摘要。需要 nodes/get 权限。每个数据源每轮补查共用最多 2 秒，常见敏感字段整段隐藏，长文本截断。

### ⚡ 优化与修复
- 区分 Ready 异常、采集目标不可用、指标连续缺失。API 无法访问时保留监控指标和压力条件，不推断主机关机。恢复时长截至首次正常采样。测试消息仍为 test。

### 🛠️ 构建与部署
- 原版 v2.3.22 使用 ARM64 后端差分包，启动自动为中转事件表新增 started 列，需要数据库变更权限。监控中心 → 通知对象 → 个人告警中转配置不变，Windows 无需更新或重新配对。文件回滚保留新增列。

<a id="v2322"></a>
## ✨ [v2.3.22] - 2026-12-22

### ✨ 新增功能
- 管理员在通知对象页生成或撤销代理令牌，查看心跳、待发送数量及投递记录。单聊绑定并取得 test 成功回执后方可开启正式推送。
- 接入活跃文件系统 PVC 容量风险、节点离线及可选 CPU / 内存告警。按集群、来源和级别合并，支持持续时间确认、定时提醒、重试及恢复通知。
- Windows x64 独立 Go 程序主动拉取消息并维持企业微信长连接。当前用户 DPAPI 保存配置，代理心跳不写入操作审计。原有群 Webhook 配置保留。

### 🛠️ 构建与部署
- 从原版 v2.3.21 使用 ARM64 前后端差分包升级，启动时自动创建三张中转表。另在 Windows 部署代理。详见[安装、测试与回退](docs/alert-relay-windows.md)。

<a id="v2321"></a>
## ✨ [v2.3.21] - 2026-12-22

### ✨ 新增功能
- Kubernetes → 集群巡检 → PVC 容量监控新增特殊存储视图。支持检索 CSI 驱动，标识对象存储、本地 LVM、云硬盘、Ceph RBD 和 NFS。容量接口新增 `scope=special`、`special` 计数及行字段 `driver` 和 `storageKind`。
- 活跃文件系统覆盖率排除已识别对象存储和原始块设备。特殊存储仍可按引用状态列入运行异常、闲置候选或待核实，分类计数有交集。面板不监测对象存储桶配额。

### ⚡ 优化与修复
- 分页读取 PV，按卷名及绑定的命名空间、PVC 名和 UID 核对。只将 `object.csi.aliyun.com` 和 `ru.yandex.s3.csi` 识别为对象存储，忽略其虚拟文件系统水位，不再尝试节点补采或预测耗尽时间。
- 读取 PV 失败时在采集详情提示并保留原采集逻辑。未识别的驱动继续参与常规监控，不根据存储类名称排除。

### 🛠️ 构建与部署
- Linux ARM64 从 v2.3.20 升级时，在独立目录解压 `opshub-delta-arm64-2.3.20-2.3.21.tar.gz`，以 root 运行 `bash delta/update.sh check && bash delta/update.sh`。保留解压目录和输出的回滚命令。升级将短暂重启 OpsHub，闲置连续观察时间重新计算。
- 已注册集群的凭据需具备列出 PV 的权限。无需数据库迁移或更改集群存储配置。

<a id="v2320"></a>
## ✨ [v2.3.20] - 2026-12-22

### ✨ 新增功能
- Kubernetes → 集群巡检 → PVC 容量监控新增运行异常、闲置候选及待核实或块设备筛选。默认展示容量风险，活跃覆盖率按运行中容器声明挂载的文件系统卷计算，采集详情保留全部已绑定卷的覆盖数。
- 闲置候选显示 PV、申请容量、创建时间、最近观测到活跃的时间及连续无引用时长。按集群与 PVC UID 在内存中跟踪，服务重启、快照中断或卷重建后重新观察。申请量不等于实际可释放空间，不执行清理。
- 容量接口 `GET /api/v1/plugins/kubernetes/inspection/capacity` 新增 `abnormal`、`idle`、`unknown` 筛选，`missing` 仅列出缺容量的活跃卷。原有总缺失数保留，活跃卷采集缺口用 `gaps` 表示。

### ⚡ 优化与修复
- 分页读取 Pod 引用，多个挂载优先保留运行中的使用者。清单不完整或引用与指标冲突时标为待核实。常规补采仅查询缺指标活跃卷所在节点并核对 Pod UID。无法读取 Pod 清单时保留原有节点补采路径。无需进入业务容器。
- 监控中心从 Kubernetes 同步 Prometheus 时区分代理权限错误、无可用后端、端口不匹配和其他 503，不返回上游原始错误正文。

### 🛠️ 构建与部署
- 适用于已安装 v2.3.19 的 Linux ARM64 环境。使用独立目录解压 `opshub-delta-arm64-2.3.19-2.3.20.tar.gz`，以 root 执行 `bash delta/update.sh check && bash delta/update.sh`。检查通过后更新会短暂停服，保留解压目录和脚本输出的回滚命令。
- 无数据库结构变更。需能跨命名空间列出 Pod 才能准确分类。升级后强制刷新浏览器，等待首轮采集。

<a id="v2319"></a>
## ⚡ [v2.3.19] - 2026-12-18

### ⚡ 优化与修复
- 修复集群注册、工作负载、监控数据源、故障中心、智能助手、资产管理和系统配置等页面的文字对比度。深色主按钮使用白字，浅色标签、计数和弹窗标题使用深色文字。链接、文字、朴素和禁用按钮保留各自的样式。
- 用 Chromium 加载生产构建样式，在 22 个控件样例上检查默认、悬停和聚焦状态，66 项文字对比度均达到 4.5∶1。

### 🛠️ 构建与部署
- 开发机执行 `python scripts/delta/build_web.py <旧版web-dist目录> web/dist opshub-web-2.3.18-2.3.19.tar.gz`。仅支持首页变化和新增资源，不覆盖同名不同内容的静态文件。
- Linux 在独立目录解压，执行 `bash web-delta/update.sh check` 核对 v2.3.18 首页和复用资源，再执行 `bash web-delta/update.sh`。保留解压目录，必要时执行 `bash web-delta/update.sh rollback` 恢复旧首页。无需重启服务，浏览器强制刷新后生效。后端版本号不变。

<a id="v2318"></a>
## ✨ [v2.3.18] - 2026-12-18

### ✨ 新增功能
- 管理员打开监控中心 → 数据源管理 → 从 Kubernetes 同步。页面每次并发处理最多 4 个集群，跳过已绑定及停用的集群。单入口默认勾选，多个入口手动指定。搜索后只提交当前筛选结果内勾选的行。
- 通过 `GET /api/v1/plugins/monitor/datasources/registered-prometheus` 获取集群摘要，同路径 POST 预览服务或提交选择。同步是按需操作，预览不写库。提交时重新发现，代理执行 `vector(1)` 成功后才在同一事务创建数据源并绑定巡检。该查询验证 PromQL 接口，节点、PVC 等业务指标是否采集仍需单独检查。
- 扫描所有命名空间中名称或标签匹配 Prometheus、有选择器且非无头的 Service，支持 TCP 9090、80、443。集群凭据需要跨命名空间列出服务并访问 services/proxy。其他入口仍可手动接入。

### ⚡ 优化与修复
- 同步数据源不复制 KubeConfig，监控、巡检与容量查询按集群 ID 使用当前凭据和 API Server。禁用、删除同步数据源仅限管理员，删除时解除关联。更换 Service 时需核对依赖后删除旧同步源并重新发现。
- 自动关联巡检时忽略其他集群的专属同步源。修复原有数据源首次请求漏传查询和时间参数的问题。

### 🛠️ 构建与部署
- 同步更新前端和 Linux ARM64 后端。监控插件启动时自动为 monitor_datasources 增加可空的 registered_cluster_id 和唯一索引，需具备变更表结构权限。更新前备份平台数据库。差分包回滚只恢复程序和页面，不会撤销已创建的数据源及绑定。

<a id="delta2317"></a>
## [v2.3.17 差分更新工具] - 2026-12-18

### ✨ 新增功能
- 开发机使用 Python 3 和 Go 生成 Linux ARM64 离线差分包。旧版与新版分别传入含 release-pack 的 ZIP 或已解压的 release-pack 目录。必须保留原始包，同版本重编译可能改变校验值。

```powershell
python scripts/delta/build.py old.zip new.zip update.tar.gz
```

### ⚡ 优化与修复
- 按内容对齐后端二进制并压缩差值，仅携带变化的静态文件。保留服务器上传目录和旧版静态资源。生成时执行还原校验。
- 仅支持标准安装路径 /opt/opshub/bin/opshub 和系统服务 opshub。前端比对 /usr/share/nginx/html 和 /usr/local/nginx/html 下的首页，仅更新匹配的目录。请先确认实际 Nginx 站点路径。

### 🛠️ 构建与部署
- 将差分包放在 /tmp，使用 root 在空目录解压，预检成功后更新。需要 Bash、tar、gzip、flock、cmp、sha256sum 和常规 Linux 工具。目标机无需 Python、Go、Git 或联网。解压和还原各需容纳一个后端文件。
- 更新时保留备份并打印回滚命令，服务启动失败时自动尝试恢复。保留本次解压目录以备手动回滚。预检不匹配时请改用对应基线的补丁或原前后端包。

```bash
set -e
work=$(mktemp -d /tmp/opshub.XXXXXXXX)
tar -xzf /tmp/update.tar.gz -C "$work"
bash "$work/delta/update.sh" check
bash "$work/delta/update.sh"
```

<a id="v2317"></a>
## ✨ [v2.3.17] - 2026-12-18

### ✨ 新增功能
- Kubernetes → 集群管理 → 注册或编辑集群。上传或粘贴后预览当前上下文、用户和凭据来源，提示节点身份及服务器本地路径依赖。

### ⚡ 优化与修复
- 文件读取完成前禁止提交，连续选文件时只接受最后一次结果。空文件和读取失败不会沿用原输入，编辑时需提供当前认证方式对应的凭据。
- 区分提交配置和已保存配置的连接错误，候选配置测试失败时保留原集群状态。按集群 ID 测试仍使用已保存的凭据。修复勾选集群后刷新列表时缺少 nextTick 的问题。
- 增加多上下文和加密存储回归测试，确认只按 current-context 选取身份。

### 🛠️ 构建与部署
- 同步更新前端与 Linux ARM64 后端，无需数据库迁移。升级不会自动修改已保存的集群凭据。

<a id="v2316"></a>
## ✨ [v2.3.16] - 2026-12-17

### ✨ 新增功能
- 监控中心 → 中间件连通性测试。即时测试出现未映射的不可达地址时，点击“带入映射表”追加内部地址。保留已有行，外部端口需核对后填写。
- RocketMQ 路由查询步骤新增 `fields.brokers`，记录通告地址对应的 Broker 名称和编号，带入映射时一并填入备注。

### ⚡ 优化与修复
- 简化协议选择和连接选项，保留 Sentinel 主库名、写入状态和确认。Kubernetes 发现移至页头，映射提示跟随协议。
- 结果按阶段显示可达比例、告警和失败步数。异常详情默认展开，成功步骤可按需查看。测试和保存共用映射完整性检查。

### 🛠️ 构建与部署
- 同步更新前端和 Linux ARM64 后端，无需数据库迁移。

<a id="v2315"></a>
## ✨ [v2.3.15] - 2026-12-17

### ✨ 新增功能

- Kubernetes → 集群巡检 → PVC 容量监控沿用每 5 分钟采集周期。未独立关联数据源时通过集群客户端查找具有选择器、非无头、名称或标签匹配 Prometheus 的 Service，候选端口为 9090、80、443。仅在入口唯一时通过 API Server 代理查询，不修改平台绑定。
- 有已绑定 PVC 缺少容量指标时，按集群最多并发读取 3 个节点的 Kubelet 统计，仅补齐有有效挂载信息和近期样本的卷。按命名空间和卷名匹配，排除早于卷创建时间或超过 10 分钟的样本。补采结果参与容量阈值分级，不单独推算耗尽时间。
- 监控中心 → 中间件连通性测试 → 从 Kubernetes 发现新增可选 Traefik VIP。指定 VIP 后按带端口号的入口解析，仅对本次发现使用，切换集群后清空。

### ⚡ 优化与修复

- 缺少指定 IngressClass 时仍查询两种 Traefik IngressRouteTCP 资源，按 Traefik Service 的端口名或目标端口关联外部 IP 和实际发布端口。地址冲突时不自动选择，页面提示核对。
- 容量明细显示 Prometheus 或 Kubelet 来源。仍无数据的卷标明节点统计、时间或挂载方面的排查线索，无可用容量样本时风险数显示待确认。

### 🛠️ 构建与部署

- 同步更新前后端。自动发现和节点补采依赖已有集群凭据对 Service、节点及相应代理接口的访问权限。平台不修改集群权限，不进入容器，不写入数据库实例。无法提供卷统计的驱动或未挂载卷仍可能缺少指标。
- 上线后在采集详情核对各集群覆盖率，并用已知入口交叉验证 Traefik 映射，尤其注意外部端口与内部端口不同的场景。

## ✨ [v2.3.14] - 2026-12-17

### ✨ 新增功能

- 监控中心 → 中间件连通性测试新增 Go 原生 Nacos 探测。默认使用 2.x OpenAPI，服务名留空查询分组服务数，填写后查询实例。3.x Client API 必须指定服务名。显示健康且启用的实例数，空结果或部分不健康时告警。
- 支持匿名或默认认证插件账号登录、TLS、代理路径和外部映射端口。多个入口先检查各端口，只对首个可达入口执行 API 查询。可选 gRPC 端口只验证同一主机的 TCP 连通性，不进行 RPC 调用。
- 现有 Middleware CR 发现增加 Nacos 8848 端口识别，PVC 面板增加 Nacos 类型推测。

### ⚡ 优化与修复

- 不写配置、不注册实例。限制响应大小、禁止跳转，报告不保存令牌和原始响应。2.x 认证查询按协议携带临时令牌，建议启用 HTTPS 并在反向代理日志中屏蔽查询参数。

### 🛠️ 构建与部署

- 需要同步更新前后端，包含 v2.3.13 界面修复。使用 Windows AMD64 或 Linux ARM64 对应增量包。

## ✨ [v2.3.13] - 2026-12-17

### ✨ 新增功能

- 监控中心 → 中间件连通性测试新增分协议连接提示。Redis 可直接选择单节点、Cluster 或 Sentinel，分别提示端口、映射及认证要求。

### ⚡ 优化与修复

- Kubernetes 发现弹窗的集群下拉列表脱离裁切容器，支持按名称或别名搜索。实例表限高滚动，支持按类型、名称和命名空间筛选，小屏固定填入操作。
- 切换协议清除原地址与 TLS 选项，切换 Redis 模式重置映射和写入开关，进出哨兵模式清空入口地址。隐藏无效参数，避免 Cluster 沿用非零 DB。
- PVC 监控标明后台每 5 分钟采集、可见页面每分钟读取及手动读取快照的区别。

### 🛠️ 构建与部署

- v2.3.12 后端可继续使用。将前端增量包中的 web-dist 内容覆盖到平台实际静态目录后强制刷新。

<a id="v2312"></a>
## ✨ [v2.3.12] - 2026-12-16

### ✨ 新增功能

- 在「Kubernetes → 集群巡检」增加 PVC 容量监控。默认仅展示汇总，展开后优先显示风险卷，支持查看缺指标卷、全部卷、集群覆盖率和采集时间。每页 20 条，采集异常只显示在面板内。
- 通过 `GET /api/v1/plugins/kubernetes/inspection/capacity` 读取内存快照。平台管理员可查看所有目标集群，集群级管理角色仅能查看其获授权的集群。
- 每个后端进程启动即采集，此后每 5 分钟最多并发处理 3 个集群。单集群分批列出已绑定 PVC，查询当前和 1、6 小时前的 Prometheus 样本。浏览器刷新仅读取快照，超过 12 分钟的快照不参与统计。
- 空间压力按 1 减可用量与总量之比计算，inode 独立判断。任一比例达到 85%、90%、95%，或按可用空间净下降速率估计剩余时间不超过 72、24、6 小时，分别标为预警、严重、紧急，取最高等级。采用有效窗口中的最短预计时间，跨扩容、新建卷、无增长或历史不足的窗口不提供预测。

### ⚡ 优化与修复

- 以 Kubernetes 已绑定卷清单核对指标覆盖，包含尚未挂载的卷。CSI 或 LVM 未上报容量的卷显示缺指标。Pod 来自可选的 kube-state-metrics 卷关联指标，多 Pod 共用时展示一个。类型由标签和名称推测，未识别的卷仍纳入统计。
- 不连接业务数据库、不执行容器命令、不清理文件、不扩容。页面不推送告警，预测属于趋势估计，无法判断 WAL、Binlog 或日志增长的具体原因。

### 🛠️ 构建与部署

- 同步更新 Go 后端和前端，无需新增组件或迁移表。管理员在「巡检配置」关联每个集群专用的 Prometheus 数据源。多个集群绑定同一数据源编号时暂停统计并提示，避免混合同名卷。请确保数据源仅返回本集群的样本。
- 默认匹配名称或别名包含中间件、middleware、DBS 的集群，可按集群强制开启或关闭。首次部署后检查「采集详情」，核对覆盖率及缺指标卷，并抽查高风险卷的可用空间。页面筛选独立于手动巡检的集群选择。

## 🐛 [v2.3.11] - 2026-12-15

### 全平台前后端审查修复

- **管理接口鉴权**：用户与角色分配、密码重置、菜单和岗位修改、资产权限配置、身份源与 SSO 应用管理、系统配置写入及插件管理接口接入后端管理员校验。个人资料、应用门户和本人主机权限查询沿用现有权限。
- **请求日志和通知**：HTTP 查询参数统一脱敏，审计仅采样有限大小的 JSON 请求体，保留上传等业务请求的原始读取方式。通知链接优先取部署方配置的地址，其次使用平台自身检测的地址。
- **会话与界面**：退出时清理浏览器 SSO Cookie，旧会话的迟到响应不能重置新会话。MFA 页面缓存按令牌区分，节点 SSH 弹窗参数与节点列表、节点详情及工作台对齐。
- **日志采集**：测试写入须取得日志网关对本次记录的确认才显示成功。Windows 采集端允许业务进程重命名和删除轮转日志文件。
- **构建验证**：修复 Go 全仓检查的旧发布样例、Nginx 采集与日志测试问题，同步 Kubernetes 子模块依赖。前端请求类型与运行时解包结果一致，仍有历史严格类型问题待清理。

## 🐛 [v2.3.10] - 2026-12-15

### 中间件连通性测试可靠性修复

- 已保存目标的写入确认绑定当前连接配置。配置改变后需要刷新目标并重新确认，确认弹窗显示实际目标。只读目标仍可直接执行。
- 测试历史、目标摘要和历史裁剪在同一事务中完成。保存失败会在本次探测结果中显示，测试期间修改目标后，旧连接配置的结果仅保留在历史中。历史可独立查看并展开步骤。
- 修复 Elasticsearch 普通 JSON 响应被判为握手成功的问题，并将集群黄、红状态显示为告警。通用 TCP 区分建连失败与 TLS 失败，写入超时显示为写入未确认。SQL 查询失败时保留驱动返回的错误。
- PostgreSQL / Kingbase 探测使用表单口令与显式 TLS 设置，空用户名分别使用 postgres / system。MySQL、PostgreSQL 和 Kingbase 支持填写 TLS 服务名。
- Kubernetes 发现遇到同一 Service 指向多个后端时省略无法一一对应的 Pod 映射。混合明文和 TLS 的路由需要手工确认，保存的地址映射损坏时停止探测并返回错误。

## ✨ [v2.3.9] - 2026-12-15

### 中间件连通性测试 P1 / P2

- **新增协议探测**：Kafka 支持 TLS、SASL PLAIN / SCRAM、Broker 元数据、通告地址、分区位点和指定 Topic 的生产回读。ZooKeeper 支持会话、SASL DIGEST-MD5、子节点与 ACL。RocketMQ 支持 Remoting NameServer 路由、Broker 二跳、ACL 1.0 签名和测试消息发送确认。RabbitMQ 支持 AMQP 握手、VHost、Channel 和已有队列被动查询。MongoDB 支持认证、Ping、副本集拓扑及 buildInfo。
- **新增 Kubernetes 发现**：在「监控中心 → 中间件连通性 → 从 Kubernetes 发现」选择集群和命名空间，后端沿用当前用户的集群身份，只读查询谐云 Middleware 与 Traefik TCP 暴露资源。发现结果可填入外部入口和 Service / EndpointSlice 地址映射，关联来源可随目标保存。资源缺失或授权不足时页面提示原因并保留手工录入入口。
- **修复 P0**：升级时将旧目标的 Sentinel 密码迁移为加密凭证，列表移除旧明文参数。修复多地址首选回退、Redis Cluster 映射拨号的 TLS、Sentinel 认证归因及 Redis 写入后独立清理。页面会显示部分连通和清理告警，已保存的写入目标也需要二次确认。
- **写入行为**：默认只读。Redis 使用带过期时间的随机测试键并确认删除。Kafka 与 RocketMQ 需要显式指定已存在的专用测试 Topic，测试消息按服务端保留策略清理。
- **离线部署**：所有协议由 OpsHub 后端原生 Go 客户端执行，支持 Windows 开发机交叉编译 Linux ARM64。合并工作区已有的脚本库重复路由修复，以便插件启用时正常启动。

## ✨ [v2.3.8] - 2026-12-15

### 中间件连通性测试（P0：Redis / MySQL / PostgreSQL / Kingbase / Elasticsearch / 通用 TCP）
- **✨ 新增功能 (Features)**：
  - **协议级真实连接探测引擎（`plugins/monitor/mwprobe/`）**：由部署后的 OpsHub 后端进程直连中间件，把一次测试拆成 TCP 建连、认证、协议握手、地址发现、读取、写入、拓扑、清理等可观测步骤（`Stage`），逐阶段给出状态、耗时、服务端字段、原始错误与修复建议，并内置根因判定规则（`TCP_UNREACHABLE`、`SENTINEL_OK_DATA_PORT_BLOCKED`、`REMAP_MISS`、`AUTH_FAILED`、`HANDSHAKE_FAILED`、`WRITE_DENIED`、`CLEANUP_FAILED` 等），无需在目标机安装任何外部命令或 Python 依赖；
  - **P0 探测器**：
    - Redis 支持单节点 / Cluster / Sentinel 三种模式，Sentinel 模式分别探测哨兵端口与数据端口以定位"哨兵通但数据端口被拦截"，Cluster 模式读取 `CLUSTER SLOTS` 拓扑；
    - MySQL、PostgreSQL、Kingbase（复用 PostgreSQL 协议，默认端口 54321）、Elasticsearch（REST 只读探测集群健康）均只执行只读查询；
    - 通用 TCP 支持多端点并发探测（上限 16）与失败重试；
  - **内部地址 → 外部 VIP:Port 映射（`mwprobe/remap.go`）**：针对 Traefik 四层暴露场景下 Redis Cluster / Sentinel 回传内部 Pod IP:Port 导致二次连接失败的问题，提供精确 `IP:Port` 与仅主机两级匹配，在 go-redis `Dialer` 内改写实际连接目标，未命中映射时在步骤中标记 `remapMiss` 并提示补全映射表；
  - **测试目标管理与安全（`plugins/monitor/model/middleware_probe.go`、`plugins/monitor/server/middleware_probe_handler.go`）**：新增 `monitor_mw_targets` 与 `monitor_mw_test_histories` 两张表，口令沿用平台既有 AES-256-GCM 加密存储，列表统一脱敏、更新时保留原密文；写操作默认关闭，开启后由前端二次确认并拒绝只读账号，Redis 测试键带 TTL 并在 `cleanup` 步骤校验删除结果；接口自动纳入平台操作审计与敏感字段脱敏；
  - **前端页面（`web/src/plugins/monitor/components/MiddlewareConnectTest.vue`、`MwStageList.vue`、`MwAddrMapEditor.vue`、`web/src/api/monitor-middleware-probe.ts`）**：沿用即时拨测的浅色工程工具风格，提供类型切换、连接参数、类型专属高级参数、地址映射表、写操作开关、根因卡片、分步骤时间线、已保存目标管理与测试历史。
- **⚡ 优化与修复 (Improvements & Fixes)**：
  - 新增纯 Go 依赖 `github.com/jackc/pgx/v5`（PostgreSQL / Kingbase 连接），满足 `CGO_ENABLED=0` 的 ARM64 交叉编译约束；
  - 补充 `plugins/monitor/mwprobe` 单元测试，覆盖地址重映射三级匹配、目标归一化、根因判定规则、阶段 JSON 序列化、口令加解密、端口补全与 TCP 探测正反用例。

## ✨ [v2.3.7] - 2026-12-09

### UC 专有云主机导入主机管理全链路打通与 API 规格/双 IP 展示升级
- **✨ 新增功能 (Features)**：
  - **UCloud 专有云 API 全量字段解析（`internal/biz/asset/ucloud_client.go`、`host.go`）**：`DescribeUHostInstance` 在双 IP 与弹性 EIP 融合基础上，新增提取 `CPU`、`Memory`（自动兼容 MB/GB）、`DiskSet` 累加/总容量、`Region`/`Zone`、`Arch`、`HostName`、`Tag`/业务组、`ProjectName`、`UHostType` 与 `Remark`；新增 `FetchUHostsByRegion` 统一支持单地域与全地域（`all`）扫描并具备弹性 EIP 融合与项目列表自动回退。
  - **统一入库/恢复更新与详细同步统计（`internal/biz/asset/host_usecase.go`、`data/asset/host.go`、`service/asset/host.go`）**：新增 `SyncCloudAccountHostsDetailed` 与 `FindUnscopedByCloudInstanceOrIP`/`RestoreAndUpdate`，精确统计拉取数、新增数、更新数、失败数及失败明细；同步/导入自动映射云实例运行状态（`Running`/`Stopped`）、合并去重业务组/项目/可用区标签，并支持曾删除云主机再次同步自动恢复。
  - **主机管理检索与快速同步升级（`web/src/views/asset/Hosts.vue`、`CloudAccounts.vue`、`web/src/api/host.ts`）**：
    - 后端主机列表接口新增 `type`（自建/云主机）、`cloudAccountId`（所属云账号）筛选，关键词检索扩展支持 `eip`、`cloud_instance_id`、`hostname` 与 `tags`；
    - `CloudAccounts.vue` 同步与全量同步弹窗支持选择目标资产分组、展示同步明细并一键跳转「主机管理」；导入预览表格完整展示内网 IP / 弹性 EIP、CPU/内存/磁盘规格、地域/业务组、操作系统、中文状态与「已入库/未导入」标识；
    - `Hosts.vue` 顶部新增「同步云主机」快捷入口，列表「主机」列独立展示弹性 EIP、「类型」列展示云厂商中文名与所属云账号、「CPU/内存/磁盘」列在未 SSH 采集前清晰标示「云规格」而非 `0%` 进度条，详情与编辑弹窗同步补全 `EIP`、云实例 ID 与云账号信息，并修复内置云主机导入弹窗全选与 `ucloud` 网关配置。
- **⚡ 优化与修复 (Improvements & Fixes)**：
  - 修复 `HostUseCase.toInfoVO`、`HostUseCase.Update`、`HostRequest.ToModel` 遗漏 `EIP` 导致数据库已有 EIP 但前端接口不返回的问题；
  - 修复 `CloudAccountUseCase.Update` 与 `CloudAccounts.vue` 状态切换漏传 `BaseURL` 的问题；
  - 修复 `HostUseCase.GetByID`/`List` 在 `groupRepo`/`credentialRepo` 为空时潜在的空指针风险，并新增 `ucloud_sync_test.go` 单元测试覆盖。

## ✨ [v2.3.6] - 2026-12-09

### 集群节点原生资产 SSH 直连（零集群组件与 Pod 依赖）
- **新增原生节点 SSH 直连组件（`web/src/components/k8s/NodeSSHDialog.vue`）**：点击节点 SSH 终端时，按节点 `InternalIP` / `ExternalIP` / 节点名称自动检索平台资产库已有主机：
  - **已纳管且已绑凭证**：立即在内置 `xterm.js` 画布通过原生 `/api/v1/asset/terminal/:id` 建立 Go SSH 终端会话，完整复用主机 RBAC 权限管控与 `asciinema` 操作录像审计，并支持一键跳转独立全屏终端（`?hostId=...`）；
  - **已纳管但缺凭证**：提供面板内快速绑定已有 SSH 凭证或直接输入密码并加密纳管；
  - **尚未录入资产管理**：提供一键录入主机表单（预填节点名、IP、端口、分组与 SSH 凭证/密码），创建后立即直连 SSH，全流程不在 K8s 集群内安装任何组件或创建临时 Pod。
- **全端 K8s 节点入口统一接通**：
  - `Nodes.vue`：移除强依赖 CloudTTY CRD 的弹窗及无用状态探测请求，将操作菜单切换为「SSH 终端」直连并将顶部按钮替换为「Web 终端」；
  - `NodeDetail.vue`：顶部操作区新增「SSH 直连主机」按钮；
  - `WorkbenchInspector.vue` & `K8sWorkbenchShell.vue`：在五栏 IDE 工作台右侧节点 Inspector 中新增「SSH 直连」按钮；
  - `Terminal.vue`：新增 `?hostId=` 查询参数自动建连支持。

## 🐛 [v2.3.5] - 2026-12-08

### 移除 CloudTTY 本机 `kubectl` 依赖并透出真实连接诊断
- **后端改用原生 `client-go/dynamic` 直查 CloudShell CRD（`plugins/kubernetes/server/resource_handler.go`）**：彻底移除 `GetCloudTTYService` 对后端宿主机安装 `kubectl` 命令行及临时 kubeconfig 文件的依赖，直接通过 REST Config 与 `dynamic.NewForConfig` 查询 `cloudshell.cloudtty.io/v1alpha1` 资源；优先选取 `Ready`/`Complete` 且已就绪 `AccessURL` 的实例，兼容 `IP:PORT` 与带协议/路径格式的 `AccessURL`，并优先匹配 `Ready` 节点 `InternalIP`（带空切片安全防崩溃保护）。
- **前端不再吞掉真实后端报错（`web/src/views/kubernetes/Nodes.vue`）**：修正 `handleShell` 在接口返回 `data: null` 时忽略 `message`、一律误报「CloudTTY服务信息不完整」的问题，直接透传后端返回的具体诊断信息（未安装 CRD、无实例、未就绪等），并正确拼接服务端返回的自定义访问路径 `path`。

## ✨ [v2.3.4] - 2026-12-08

### K8s IDE 工作台全面打磨（布局视口、分屏隔离、终端保活与排障闭环）
- **P0 核心功能与布局缺陷修复**：
  - **视口防裁切（`Layout.vue`、`Index.vue`、`K8sWorkbenchShell.vue`）**：修正 `Index.vue` 与工作台壳层双 `100vh` 叠加导致底部诊断面板与活动栏被切出屏幕 56px 的问题；同时将 `Layout.vue` 工作台路由键从 `fullPath` 收敛为 `path`，确保 URL 参数同步不触发工作台整页重载。
  - **分屏 Pod 状态完全隔离（`K8sWorkbenchShell.vue`）**：新增按 `clusterId:namespace:podName` 索引的 10 实例 LRU Pod 缓存，主工作区与右侧分屏各自独立加载与展示 Pod 概览、YAML 和事件，彻底消除分屏切换不同 Pod 时数据串台。
  - **终端按键与标签切换修复（`K8sWorkbenchShell.vue`、`WorkbenchOverviewPane.vue`）**：全局 `Ctrl+B/I/J` 快捷键在输入控件及 `.xterm` 容器焦点下自动放行，避免劫持终端内的 `tmux` / `Tab` / 换行快捷键；关闭当前 Pod 标签切回上一标签时自动同步加载对应详情与事件；Pod 相位饼图改按状态语义固定配色。
- **P1 排障深度与交互增强**：
  - **容器明细与配额对齐（`WorkbenchPodOverviewPane.vue`、`types.ts`、`K8sWorkbenchShell.vue`）**：新增容器启动命令与参数、环境变量（敏感变量默认脱敏并支持逐项明文切换，准确展示 Secret/ConfigMap/FieldRef 来源）及卷挂载（含 `RO`/`RW` 标记）折叠面板；多容器 Pod 合计指标独立展示于容器标题栏，不再遮盖单容器 `Limit`。
  - **日志查看器与后端接口对齐（`LogViewer.vue`、`plugins/kubernetes/server/resource_handler.go`）**：Go 后端 `GetPodLogs` 正式解析并透传 `previous` 与 `timestamps` 参数；前端新增「仅看匹配」行过滤（保留原始行号）与「上次崩溃 (`previous`)」开关，加入 `fillHeight` 消除底部面板及分屏下的双滚动条，并统一为 Stratos `zinc-*` 样式。
  - **终端防竞态重连与会话保活（`PodTerminal.vue`、`K8sWorkbenchShell.vue`）**：修复容器列表异步就绪引起的首屏二次建连问题，主工作区支持最多 3 个 `PodTerminal` 会话切换保活并在同标签分屏时防止重复建立 WebSocket。
  - **命名空间与负载联动（`WorkbenchOverviewPane.vue`、`WorkbenchInspector.vue`）**：概览工具条直接展示当前筛选的命名空间与负载过滤胶囊；右侧工作负载 Inspector 新增「筛选关联 Pod」与「负载管理」直达按钮。
- **P2 IDE 手感与状态记忆**：
  - **鼠标拖拽调栏与布局持久化（`WorkbenchResourceTree.vue`、`WorkbenchInspector.vue`、`WorkbenchBottomPanel.vue`、`K8sWorkbenchShell.vue`）**：资源树、分屏比例、底部抽屉与右侧 Inspector 全面支持 4px 拖拽条实时缩放并持久化至 `localStorage`（支持一键重置）；资源树节点分组同步支持渐进展开。
  - **标签批关、URL 状态同步与真实自动刷新**：标签栏新增「关其他 / 关全部」；总览模式自动双向同步 `clusterId` 与 `ns` 至 URL 查询参数；移除写死的 Watch 假标，改为真实的「自动刷新（关 / 15s / 30s）」轮询控制。

## 🐛 [v2.3.3] - 2026-12-04

### 全站 2,000+ Pod 内存暴涨与假死根治、Pod 全量显示及并排终端/配额指标修复
- **通用列表与底层渲染性能优化（消除 1GB+ 内存与切集群假死）**：
  - `ResourceTable.vue`：移除 `<TransitionGroup>` 改用原生 `<tbody>`，内置高性能前端分页（默认 `50` 条/页，支持 `20/50/100/200` 切换），确保超大规模列表仅渲染当前页 DOM；
  - `K8sStatusBadge.vue`：行内状态徽章默认关闭 CSS 无限脉冲动画，避免 2,000+ Running Pod 同时生成数千个 GPU 合成层；
  - `UiTooltip.vue`：`<Teleport to="body">` 改为条件懒挂载，页面常驻零多余 Teleport 节点；
  - `EventTimeline.vue` & `WorkbenchBottomPanel.vue`：移除 `<TransitionGroup>` 并增加每批 50 条的渐进加载。
- **K8s Workbench 大集群内存治理与 2,000+ Pod 完整显示**：
  - `K8sWorkbenchShell.vue`：核心数组统一改用 `shallowRef` 消除深层响应式 Proxy 开销；切集群立即清理旧数据与工作区标签并增加请求序号防竞态；Pod YAML 改为切到 YAML 页签时按需懒序列化；`Ctrl+K` 命令面板取消前 35 条截断支持全量 Pod 检索；移除遗留的 `127.0.0.1:7777` 调试请求钩子；
  - `WorkbenchResourceTree.vue` & `WorkbenchOverviewPane.vue`：取消前 60/40 条硬截断，改为防抖（`150ms`）全量过滤 + 渐进展开（「+100 / 全部」），修复跨命名空间同名 Pod `row-key` 冲突。
- **并排终端、日志/YAML 导出及容器真实指标修复**：
  - `PodTerminal.vue` & `K8sWorkbenchShell.vue`：移除虚假兜底容器名 `'main'`，对齐 Go 后端 `PodShellWebSocket` 协议（`binaryType = 'arraybuffer'` 接收二进制输出流、键盘原始字符 `ws.send(data)` 直传、传递完整 `clusterId`/`clusterID`/`podName`/`pod`/`container` 参数，自动探测 `/bin/bash` 与切换 Pod 自动重连）；
  - `LogViewer.vue` & `YamlViewer.vue`：空容器时不发无效日志请求并支持切换 Pod 自动重拉与静默容错；导出下载改用 Data URI，消除 HTTP 环境下产生 `blob:http://...` 告警；
  - `WorkbenchPodOverviewPane.vue` & `types.ts`：接入 `/api/v1/plugins/kubernetes/resources/pods/metrics` 实时用量；无 metrics-server 时真实展示 `Request / Limit` 对比进度条与配额明细，彻底告别假 `0m / 2000m`。
- **跨模块全局内存治理**：`Layout.vue` `<keep-alive :max="3">` 封顶缓存实例数；`EventsCenter.vue`、`ClusterTopology.vue`、`Workloads.vue` 改用 `shallowRef`；`ResourceTopology.vue` 支持渐进加载全量节点；`PVCList.vue` & `PVList.vue` 补齐 20/50/100 分页。

## ✨ [v2.3.2] - 2026-12-04

### 全站防遮挡 Tooltip 修复、K8s 工作台溢出整治与监控总览云原生重构
- **全站 `UiTooltip` 防裁切重构（`UiTooltip.vue`、`WorkbenchActivityBar.vue`）**：改用 `<Teleport to="body">` + `position: fixed` 彻底脱离容器 `overflow: hidden` 裁切，增加视口边距（8px）夹紧与方向自动翻转（`top`/`bottom`/`left`/`right`/`auto`），滚动与缩放自动收起；K8s 左侧 Activity Bar 图标全量统一向右弹出（`placement="right"`），彻底解决边缘提示左截断问题。
- **Kubernetes 工作台长文本撞字与窄屏溢出修复**：
  - `CopyableText.vue` 增加 `max-w-full` 约束并收口悬浮图标色；
  - `WorkbenchPodOverviewPane.vue` 4 栏元数据格加入 `min-w-0 overflow-hidden` 与长节点名截断悬浮提示，彻底避免超长节点名覆盖下一列数值；
  - `WorkbenchInspector.vue` 收紧为响应式宽度、将 Pod 快捷操作改造成 `2×2` 网格防止按钮文字截断、为属性行加入 `min-w-0` 防溢出，并移除 `WorkbenchOverviewPane.vue` / `WorkbenchInspector.vue` 静态 `request` 假参考线；`K8sWorkbenchShell.vue` 在 `< 1440px` 分辨率下默认收起 Inspector 以保障主工作区空间。
- **监控总览 Grafana / Datadog 风格重设计（`MonitorDashboard.vue`）**：
  - 顶部收敛为单行工程控制条（WebSocket Live 状态胶囊、更新时间戳、`3天/7天/14天` 时间窗口切换、组合刷新控制、离线历史报表与数据源管理快捷入口）；
  - 首屏第一行重排为可下钻 4 列无缝 KPI 指标带（未恢复告警、节点健康率、告警规则、数据源连通）；
  - 新增「全部集群 / 仅看异常」分段切换、集群与节点 IP 搜索过滤、异常集群与离线节点自动置顶，大集群启用 Datadog 风格紧凑状态方阵；
  - 7:5 主观测区 ECharts 趋势图内置 P0/P1/P2 等级过滤胶囊并接入 `ResizeObserver` 自适应，右侧活跃告警流支持悬停一键跳转处理，底部精简为全宽数据源连通状态条。

## ✨ [v2.3.1] - 2026-12-02

### 补齐集群巡检页面样式统一，完成全站 100% 浅色工程工具风收口
- **Kubernetes 集群巡检主页面（`ClusterInspection.vue`）**：将页面头部徽章、空状态圆标、加载旋转环、标签页指示条与导出/统计卡片全面统一为 `#FAFAFA` / `#F4F4F5` / `#E4E4E7` / `#18181B` 与 `6px` 圆角；重构 `.score-card` 健康评分圆环卡（深碳墨数值 `#18181B`、低噪环底 `#E4E4E7`、清晰公式文本 `#3F3F46`），保留健康度绿/琥珀/红语义色与主按钮 `#18181B` 白字，杜绝任何浅底白字对比度风险。
- **巡检结果明细表（`InspectionCheckTable.vue`）**：将原纯黑表头统一为浅灰底 `#FAFAFA` + 深炭灰字 `#3F3F46` + 1px `#E4E4E7` 分隔线，操作链接与 `focus-visible` 键盘焦点框统一为 `#18181B`，细节卡片同步为 `1px solid #E4E4E7` 实底卡片，所有计数与统计指标启用 `tabular-nums`。

## ✨ [v2.3.0] - 2026-12-02

### 全平台四批次业务模块 Light Engineering Tooling 视觉统一改版
- **全局兼容层与日志中心 Token 对齐（`legacy-compat.css`、`logcenter.css`）**：统一迁移历史 `#f8fafc` / `#eef2f7` / `#2563eb` / `#111827` 等变量至 Stratos 浅色工程工具 Token（`#FAFAFA` / `#F4F4F5` / `#E4E4E7` / `#18181B`），规范 `6px` 锐利圆角与 1px 细分隔线。
- **全量四批次 160+ 业务模块页面/组件样式重构（零外部 CDN、全量 Contrast 安全）**：
  - **Batch 1（资产 / 系统 / 审计 / 个人中心，20 个文件）**：重构 `Hosts.vue`、`Agents.vue`、`CloudAccounts.vue`、`Users.vue`、`Roles.vue`、`Profile.vue` 等页面，保留 `Terminal.vue` 暗色终端画布。
  - **Batch 2（监控告警 / 巡检报告 / 日志中心，29 个文件）**：重构 `plugins/monitor/components/*`（17 个）、`views/monitor/*`（2 个）及 `views/logcenter/*`（10 个）。
  - **Batch 3（Kubernetes 全部二级列表、详情与弹窗，74 个文件）**：重构 `Clusters.vue`、`Nodes.vue`、`Workloads.vue`、`ClusterDetail.vue`、`NodeDetail.vue`、`PodDetail.vue`、`Namespaces.vue`、`Network.vue`、`Config.vue`、`Storage.vue`、`Access.vue` 及各领域子组件（严格保留已完成的五栏 IDE 核心页与既有巡检变更文件）。
  - **Batch 4（任务编排 / 脚本库 / 身份门户 / 插件 / AIOps / Nginx / SSL，38 个文件）**：重构 `Execute.vue`、`FileDistribution.vue`、`ScriptList.vue`、`Portal.vue`、`Assistant.vue`、`PluginInstall.vue` 及插件页面样式，修复嵌套 SCSS 混合声明与模板内联旧强调色。
- **对比度安全与语义色保留**：主按钮统一收口为 `#18181B` 白字，图标徽章收口为 `#F4F4F5` 浅底配 `#18181B` 图标与 `#E4E4E7` 边框；完整保留健康状态语义色（绿/琥珀/红）与命令日志黑底面板高对比度。

## 🐛 [v2.2.1] - 2026-12-02

### 浏览器标签页 Favicon 对齐与动态路由标题支持
- **Favicon 版本号防缓存与品牌标对齐（`brand.ts`、`index.html`、`system.ts`）**：新增 `BRAND_FAVICON`（`/stratos-favicon.svg?v=2.2.1`）并同步更新入口模板，强制浏览器刷新并对齐单色 Strata 品牌标志；在管理员清空自定义系统 Logo 时自动回退至默认 SVG 图标并维护 `type="image/svg+xml"` 属性。
- **标签页标题随路由动态显示（`App.vue`、`system.ts`）**：新增 `pageTitle` 状态与 `setPageTitle` 方法，在根组件监听当前路由 `meta.title` 并自动拼接为「页面名 · 品牌名」（如「登录 · Stratos」「集群总览 · Stratos」），未配置标题时回退为「Stratos · 云枢运维平台」。

## 🐛 [v2.1.1] - 2026-12-02

### 登录页 3D 构图避让、文案精简与集群总览细节修复
- **Three.js 3D 空间构图与透明度优化（`useThreeScene.ts`）**：将 `login` 模式下的 Control Plane 线框几何体移至左栏右下角并适度放大出血（`position(10, -8, -2)`、`scale 1.25`），使用 `baseGroupY` 保留模式基准高度避免每帧动画覆盖；降低线框、粒子与邻近连线的不透明度并精简 TorusKnot 分段数，彻底消除几何体对主标题与副标题的视觉遮挡。
- **登录页可读性与减字重构（`Login.vue`）**：新增左侧渐隐可读性遮罩并下调粒子预算至 700；移除顶部徽章、eyebrow 胶囊、3 张大功能卡片及底部冗余信息，收敛为品牌 Logo、两行受控不拆词 H1、单句副标题与 3 个紧凑能力胶囊；移除登录表单必填星号、冗余页脚与「安全加密会话」文案，并为图形验证码补充失败态「点击重试」交互。
- **Kubernetes 集群总览去噪与真实口径对齐（`ClusterOverview.vue`）**：精简 Hero 副标题，移除与图表图例重复的两个图表副标题；移除 `ResourceMetricBar` 上写死的 `:request="55"` / `:request="60"` 假数据绑定，避免渲染失真的 Request 阈值标线。

## ✨ [v2.2.0] - 2026-12-02

### Light Engineering Tooling 视觉统一 & 五栏「Kubernetes Ops Workbench」IDE 工作台
- **品牌标识重构（Strata Mark 单色极简几何标）**：重绘 `web/public/stratos-favicon.svg` 与 `BrandLogo.vue` 为 `#18181B` 高对比单色几何双折层标志，在 16px Favicon 与 36px 品牌尺寸下保持锐利辨识度。
- **全站工程工具风格统一（基于既有 `--saas-*` / `--el-*` Token）**：整体收紧为 VS Code Light Modern / JetBrains New UI / Linear 克制风格（`#FAFAFA` 画布、`#F4F4F5` 辅助栏、`#FFFFFF` 实底编辑与表格区、`#E4E4E7` 1px 细分隔线、`6px` 圆角、`2px` 选中指示条、键盘 `focus-visible` 高亮环），去除 3D 画布与业务区毛玻璃，健康状态色专用于资源状态指示。
- **主界面与登录页同步改版**：重做 `Login.vue`（左栏 IDE 五栏架构线框图 + 右栏纯白碳墨认证表单）、`Layout.vue`（支持 K8s Workbench 独立全屏壳层避免双侧栏套娃）、`Dashboard.vue` 与 `ClusterTopology.vue`。
- **Kubernetes Ops Workbench 五栏 IDE（`components/k8s/workbench/`）**：
  - 左侧 `48px` Activity Bar（总览 / 资源 / 日志 / 终端 / 事件 / 设置）+ 可收起第二栏资源导航树（集群 / 命名空间 / 工作负载 / Pod / 节点）；
  - 中央多标签工作区支持 `Pod 概览 / 日志 / 终端 / YAML` **分屏并排**；
  - 底部可折叠诊断面板（`Problems` / `Events` / `Logs`）与右侧上下文属性 `Inspector` 实时联动；
  - 落地新版集群总览（`/kubernetes/overview`）与 Pod 详情（`/kubernetes/clusters/:clusterId/namespaces/:namespace/pods/:podName`），完整保留 loading / empty / error / stale / partial / readonly 六态与 `Ctrl+K/B/J/I` 快捷键。

## ✨ [v2.1.0] - 2026-12-02

### Kubernetes 四层设计体系（材质 → 动效 → 3D 空间 → 组件系统）与核心视图重构
- **第 1 层 · CSS 材质系统（`materials.css`）**：新增 `.mat-glass` 毛玻璃浮层（含 `@supports` 降级）、`--shadow-xs` 到 `--shadow-xl` 多层 Slate 柔阴影、`.mat-mesh` 渐变网格、`.mat-grid` 32px 建筑细格与内联 SVG `feTurbulence` `.mat-grain` 颗粒纹理。
- **第 2 层 · 动效与交互反馈（`motion.css` + `composables/motion/`）**：新增标准/弹性缓动变量与 `prefers-reduced-motion` 无障碍降级；实现 `v-reveal` 渐入指令、`useCountUp` 指标滚动、`useAsyncAction` 三态动作编排及全局 `UiToast` 队列。
- **第 3 层 · Three.js 3D 空间引擎（`useThreeScene.ts` + `K8sSpatialCanvas.vue`）**：通过 `import('three')` 独立分包至 `vendor-three`（不进入首屏主包），支持健康度映射粒子场、邻近连线、Fresnel 边缘光 Control Plane 几何体、三层视差、FPS 自适应降级、不可见暂停与无 WebGL 优雅回退；应用于登录页、K8s 集群总览 Hero 与集群拓扑背景。
- **第 4 层 · 标准化 UI 与 K8s 组件系统**：补全 `UiInput`、`UiSelect`、`UiTabs`、`UiSegmented`、`UiTooltip`、`UiSkeleton`、`UiEmpty`、`UiErrorState`、`UiInlineAlert`、`UiProgress`、`UiDangerConfirm`；新增全套 K8s 业务组件（`K8sStatusBadge`、`ResourceMetricBar`、`ClusterSwitcher`、`NamespaceSelector`、`ResourceTable` 六态矩阵、`LabelChips`、`AgeText`、`CopyableText`、`EventTimeline`、`LogViewer`、`PodTerminal`、`YamlViewer` 含 Diff、`ResourceTopology`）。
- **新增与升级 K8s 核心页面**：新增集群总览（`/kubernetes/overview`）、7-Tab Pod 详情诊断工作台（`/kubernetes/clusters/:clusterId/namespaces/:namespace/pods/:podName`）、事件中心（`/kubernetes/events`）与集群拓扑（`/kubernetes/topology`），并升级 K8s 模块浮动玻璃子导航。

## ✨ [v2.0.0] - 2026-12-02

### 全站现代浅色 SaaS UI 体系与 Stratos 品牌升级
- **品牌与标识焕新（Stratos · 云枢运维平台）**：新增统一品牌配置中心 `web/src/config/brand.ts`、几何棱镜矢量图标 `web/public/stratos-favicon.svg` 与可折叠品牌组件 `BrandLogo.vue`，支持后台自定义配置平滑透传。
- **Tailwind CSS v4 + shadcn-vue 风格设计系统**：引入 Tailwind CSS v4、CVA 与 Lucide 图标库，拆分重建全局设计令牌（`tokens.css`）、Element Plus 现代浅色 SaaS 皮肤（`element-saas.css`）及全站 170+ 遗留页面兼容样式（`legacy-compat.css`），全站采用纯本地无 CDN 字体与图标方案以兼容离线部署。
- **shadcn 风格 UI 原语库**：新增 `UiButton`、`UiCard`、`UiBadge`、`UiKbd`、`UiPageHeader` 与支持 `Ctrl+K / Cmd+K` 全局快捷键检索的 `UiCommandPalette` 命令面板。
- **现代浅色工作台外壳重做（`Layout.vue`）**：替换为可持久化折叠的极简白底侧边栏、毛玻璃顶栏、结构化面包屑、多标签工作区 TabBar、故障中心直达入口与全屏切换控制。
- **认证与无权限页面重做**：重构 `Login.vue`（左右分栏架构画布 + 点阵微网格 + 核心能力展示）、`MFAVerify.vue` 与 `NoPermission.vue`。
- **首页运维总览重做（`Dashboard.vue`）**：采用 Bento Grid 布局展示动态问候与平台健康徽章、4 项可点击 KPI 指标卡、K8s 集群规模对比图、主机在线率环形图、近 7 日操作审计趋势图、告警聚合与快捷工作台入口，并通过 `ResizeObserver` 确保侧边栏折叠时图表平滑自适应。
- **沉淀前端设计规范 Skill**：新增 `.agents/skills/opshub-ui-design-system/SKILL.md`，约束后续分模块页内改造的令牌与组件范式。

## [v1.8.0] - 2026-11-03

### 多集群与 HarmonyCloud 管控平台专项巡检
- 巡检启动接口支持完整集群 ID 列表并按顺序去重，每个集群独立生成巡检记录；状态机增加 pending，单进程最多并发执行 5 个集群，单集群实际执行超时 10 分钟，失败与 panic 互不影响。
- 新增批量进度接口和前端多选、全选、逐集群状态及报告入口；批量轮询仅返回状态摘要，不返回完整报告大字段。
- 新增 HarmonyCloud 管控平台专项巡检，通过 discovery/dynamic API 只读检查统一平台组件、Stellaris 集群与插件、NodePool、cert-manager 证书、APIService 和 Kubernetes 版本倾斜；按维度聚合计分，资源明细仅保留白名单摘要，完全排除 Mystra 与 acl 分量。
- 适配 HarmonyCloud MySQL、Redis、Elasticsearch、Kafka、RabbitMQ、RocketMQ CRD 状态；区分 Redis 拓扑健康与 Operator 同步状态，并确保 ES 凭据、原始 condition message 等敏感内容不进入报告。
- 关键命名空间巡检新增超过 10 分钟的 Terminating Pod 告警，刚进入删除流程的 Running Pod 不立即告警。

## ✨ [v1.7.4] - 2026-11-03

### Prometheus 数据源一键自动关联
- 新增仅 admin 可执行的 `POST /api/v1/plugins/kubernetes/inspection/auto-bind-datasources`：批量处理所有未关联数据源的集群，已手工关联的配置不覆盖。
- 每个启用的数据源仅查询一次 `node_uname_info`，按集群节点 InternalIP 统计命中数；仅唯一最高命中才自动写回 `monitor_datasource_id`，未命中、并列命中或读取失败均不修改，避免跨集群指标误配。
- 数据源与集群均采用 5 路并发、单次 20 秒超时和整体 4 分钟超时；单集群/单数据源失败互不影响，返回逐集群结果及数据源错误明细。
- 巡检配置面板新增「自动关联全部集群」按钮、二次确认和分类结果反馈；数据源名称调整为「巡检数据源」，明确同时服务节点 OS 与中间件指标巡检。

## ✨ [v1.7.3] - 2026-11-03

### 中间件巡检补全：脑裂/复制/水位类高优先级规则
- 按集群精确指标确认新增 9 条规则（累计 26 条）：ZK 跟随者同步缺失(quorum_size-synced_followers>1, error)、ZK Leader 不可用(rate, warning)、Kafka 多Controller脑裂(error)、MySQL 主从延迟>60s、Redis 主从断链/Cluster失败slot/槽位未全覆盖、ES JVM Heap>85%、PVC 磁盘水位>85%(支持按 middlewareNamespaces 过滤)。
- RabbitMQ network partitions 确认无 exporter 指标，本期不覆盖（需 management API，后续可选）。

## 🐛 [v1.7.2] - 2026-11-03

### Nacos CR 状态误报修复
- Nacos Operator 调 Nacos API 鉴权失败（token 过期，实测 403 /nacos/v2/core/cluster/node/list）会导致 CR phase 停留 Failed 但服务实际正常。现对存在有效 leader/follower 拓扑的 Nacos 实例，CR 异常降级为 warning 并注明疑似 Operator 上报失真，避免单信源误判。

## ✨ [v1.7.1] - 2026-11-03

### 中间件黄金指标巡检（PromQL 第二期）
- **新增 17 条黄金指标规则**（inspection_mwmetrics.go）：Kafka URP/UnderMinISR/消费Lag、ES RED/YELLOW/未分配分片、PG up/复制延迟、MySQL up/主从复制中断、Redis up/内存>90%、RabbitMQ 磁盘/内存 watermark、RocketMQ 消费堆积、MongoDB up、etcd 无Leader/DB>2GB。
- 规则依据集群实际 exporter 探测结果编写（Strimzi KafkaExporter/elasticsearch-exporter/postgres-exporter/mysqld-exporter/redis_exporter/rabbitmq_prometheus/rocketmq-exporter/mongodb_exporter/etcd 自带）。
- 复用集群关联的 monitor 数据源；未配置数据源或指标不存在时对应规则自动跳过，不产生误报；单条查询失败互不影响；结果纳入汇总与比例评分。
- 前端中间件 Tab 新增检查项明细表（CR 状态 + 黄金指标）。

## ✨ [v1.7.0] - 2026-11-03

### 中间件专项巡检（Operator CRD 只读探测）
- **新增 checkMiddleware**：预置 10 类中间件常见 Operator 的 CRD 映射表（MySQL/Redis/PostgreSQL/Elasticsearch/RocketMQ/ZooKeeper/Kafka/Nacos/RabbitMQ/MongoDB，含 Strimzi、ECK、CNPG、MOCO、opstreelabs、Pravega、rabbitmq-cluster-operator 等），巡检时自动探测集群已安装 CRD 并只读 List 实例。
- **状态判定**：解析 status.phase/health/state（green/running 等健康、yellow/pending 等降级、其余异常）+ status.conditions（Ready/Healthy/Available=False 判 error，Degraded/Error/Failed=True 判 error）；无 status 判 warning 并提示 Operator 可能未运行。
- **零侵入**：全程 admin.conf + dynamic client 只读，不创建/修改任何资源；未安装 CRD 的类型静默跳过，单 CRD 探测失败不影响其他类型。
- **集群级配置**：inspection_config 新增 middlewareNamespaces（限定命名空间，空=全部）、middlewareTypes（限定类型，空=全部 10 类）。
- **前端**：报告新增中间件 Tab（类型/实例/命名空间/Phase/Conditions/问题列表），巡检选项新增中间件开关（默认开启）；结果纳入汇总与比例评分。

## 🐛 [v1.6.3] - 2026-11-03

### 巡检评分修复
- **calculateScore 改比例计分**：pass 计 1、warning 计 0.5、error 计 0，score = 加权通过数/总检查数×100。修复旧固定扣分制（100-5W-15E）不归一检查项总数导致的大集群通过率高但评分为 0 的失真问题。
- 新巡检任务生效；历史已存报告分数保持原值，可重新巡检刷新。

## 🚑 [v1.6.2] - 2026-10-29

### 🔥 节点监控告警静默根治（NodeWatcher 死锁 + 离线差集检测）
- **💀 修复 NodeWatcher 自死锁（告警全静默根因）**：`checkAllNodes` 外层已持有 `snapshotMu`，v1.5.1 告警防抖状态机又在内层重复 `Lock()`——Go `sync.Mutex` 不可重入，服务启动后第二轮检查（约 30 秒）即在首个节点处永久阻塞，此后离线/恢复/资源水位告警全部静默。已移除内层重复加锁，并留注释防回归。
- **📡 新增节点指标消失差集检测**：原实现仅遍历"本轮查到的节点"，而节点真离线（关机/断网/kubelet 挂掉）时 `kube_node_status_condition{Ready,status="true"}` 等 series 直接消失而非变 0，离线节点永远进不了状态比对分支。现对"上轮在线、本轮消失且连续 2 轮缺失（约 60s）"的节点判定离线，落库 `monitor_node_offline_events`（原因 `MetricsLost`）并 WS 广播；节点重新出现时自动走既有恢复事件与离线时长回填。
- **🛡️ 数据源故障防误报**：某 Prometheus 数据源本轮查询完全失败时，其下节点跳过缺失计数，避免监控后端故障引发全员误报离线；单轮查询抖动由连续 2 轮阈值吸收。

---
## 🌟 [v1.6.1] - 2026-10-28

### ⚙️ 巡检平台 Phase 2：集群级配置、巡检选项与节点 OS 指标巡检
- **🛠️ 集群级巡检配置 API（仅 admin）**：新增 `GET/PUT /api/v1/plugins/kubernetes/clusters/:id/inspection-config`，基于 gin context `userID` + `sys_role.code=admin` 双重校验；配置落库 `k8s_clusters.inspection_config`（关键命名空间、证书/磁盘/负载/时间偏移/备份时效阈值）与 `monitor_datasource_id`，不修改集群任何 label/annotation。
- **🖥️ 巡检配置面板**：`ClusterInspection.vue` 新增「巡检配置」对话框——关键命名空间可增删标签、7 项阈值数字输入、Prometheus 数据源下拉关联，保存后对后续巡检生效。
- **🎛️ 巡检选项 UI**：开始巡检前弹出 12 项检查开关（含证书/关键命名空间/节点 OS 三项新检查），支持全选/清空，所选 options 经 `inspection/start` 全链路传递至 `runInspection`。
- **📊 节点 OS 巡检真实实现（checkNodeOS）**：通过集群关联的 monitor Prometheus 数据源执行 6 条 PromQL（磁盘最大使用率、load5、CPU 核数、内存使用率、Swap 总量、chrony 时间偏移），按节点 InternalIP 自动映射节点名，输出每节点指标表与阈值告警；K8s 节点缺 node_exporter 指标时单独提示，未关联数据源时显示配置引导而非报错。
- **🔌 轻量 PromQL 客户端**：DB 只读关联 `monitor_datasources` 表（避免跨插件 import 循环依赖），支持 Basic/Bearer/自定义 Header/SkipTLSVerify/超时，单条查询失败仅降级对应维度，不阻塞整体巡检。
- **🧾 报告完整性**：全部检查项汇总（allCheckItems）补充证书/关键组件/节点 OS 三分区，评分与 Excel 明细自动覆盖新检查项。

---
## 🌟 [v1.6.0] - 2026-10-28

### 🔍 hc-baseCheck 巡检能力平台化集成 Phase 1（零 SSH 原生化改造）
- **📐 设计文档落地**：新增 `docs/wiki/09-hc-baseCheck集成设计.md`（v1.1 已评审），明确将传统 Ansible+Shell 巡检脚本的核心组件与集群检查项迁移至 OpsHub 原生 Go 巡检框架；全程零 SSH、不新增/修改集群任何 label/annotation，优先复用平台持有的 admin.conf 数据源。
- **🗃️ 数据模型扩展**：
  - `InspectionResult` 新增 `Certs`/`KeyNamespaces`/`NodeOS` 三大分区（指针 + omitempty，历史报告 JSON 完全兼容）；
  - `InspectionOptions` 新增 `CheckCerts`/`CheckKeyNamespaces`/`CheckNodeOS` 开关，默认全开；
  - 新增 `ClusterInspectionConfig` 集群级巡检配置（关键命名空间列表、证书/磁盘/负载/时间偏移/备份时效阈值），存于 `k8s_clusters.inspection_config`，仅 admin 可维护；
  - `k8s_clusters` 表新增 `monitor_datasource_id` 字段（关联 monitor Prometheus 数据源，为 P2 节点 OS 巡检准备），AutoMigrate 自动建列。
- **📜 证书有效期巡检（checkCerts）**：TLS 握手探测 API Server 服务端证书 + 直接 x509 解析 admin.conf 客户端证书，按剩余天数分级告警（<30 天 error / <90 天 warning），30s 超时防护，单 endpoint 失败不阻塞整体巡检。
- **🧩 关键命名空间组件巡检（checkKeyNamespaces）**：通用化替代原 harbor/minio/elasticsearch/prometheus 等重复脚本——副本就绪数、StatefulSet 反亲和检测、容器级异常 Pod 判断（CrashLoopBackOff/OOMKilled/ImagePull/重启>100 次），替代原脚本文本 grep 的脆弱解析。
- **💾 控制面资源备份状态检查**：只读 velero Backup CRD（不创建任何 Pod/Job/备份任务），校验最近备份 Phase 与备份时效；报告中明确标注"不代表 etcd snapshot 或恢复演练验证"。
- **🖥️ 前端报告三新 Tab**：`ClusterInspection.vue` 新增「证书」「关键组件」「节点OS」页签，数据驱动渲染（旧报告自动隐藏）；节点 OS 检查为 P2 占位，待接入 monitor 数据源 PromQL。
- **🛡️ 可靠性**：新检查项以 goroutine + context.WithTimeout 并发执行并接入既有健康评分汇总，单检查失败仅标记错误项，彻底规避原脚本"节点假死即整批卡死"的缺陷。

---
## 🌟 [v1.5.2] - 2026-10-16

### 🔌 WebSocket 连接握手 400 深度根治与反向代理容错增强 (WebSocket Handshake 400 Root-Cause Fix & Proxy Hardening)
- **⚡ 后端 WebSocket 请求头全自动标准化与升级防御**:
  - 深度分析并根治由于外部反向代理（如 Nginx、API 网关、四/七层代理）在转发请求时未透传或重置了 `Connection: Upgrade` 头部，导致 Gorilla WebSocket 握手校验失败抛出 `400 Bad Request`（`the client is not using the websocket protocol: 'upgrade' token not found in 'Connection' header`）的痛点问题；
  - 在 `PodShellWebSocket`、`NodeShellWebSocket`、`ArthasWebSocket`、`HandleAlertWebSocket`、`RunScriptWS` 以及 `terminalManager` 等全部 WebSocket 升级入口引入统一的请求头标准化处理机制：当客户端发起 `Upgrade: websocket` 时，自动防御性补齐与标准化 `Connection: Upgrade`，彻底杜绝代理层丢头导致的握手 400 异常；
  - 全面提高所有 WebSocket Upgrader 的读写缓冲区至 4096 字节，并增加支持 K8s 标准子协议（`channel.k8s.io`、`v4.channel.k8s.io` 等）；
  - 增强握手失败日志记录，输出详细的客户端 IP、Host、Upgrade 与 Connection 请求头上下文，告别静默失败。
- **🖥️ K8s 工作负载、节点与网络控制台终端接入统一规范**:
  - 全面重构 `web/src/views/kubernetes/Workloads.vue`、`Nodes.vue` 与 `Network.vue`，彻底废弃手动拼接 wsUrl 的旧实现，统一接入架构级工具函数 `getWebSocketUrl`；
  - 自动适配开发环境与生产环境端口映射，规范清洗 Bearer Token 并支持 URLSearchParams 标准编码；
  - 终端参数多重兼容：同时传递并解析 `clusterId`/`clusterID`、`podName`/`pod`、`container`/`containerName`；
  - 若进入容器时未指定容器名，后端自动提取该 Pod Spec 中的首个容器名作为默认终端容器，杜绝空参数引发的 400 错误；
  - 终端连接失败时自动将连接状态重置为 `false`，并打印清晰专业的排查指引与错误码，彻底解决终端一直悬挂在「正在连接到容器...」假死状态的问题。
- **🌐 实时监控 WebSocket 通道高可用恢复**:
  - 修复 `plugins/monitor/server/datasource_handler.go` 中 `alertWSUpgrader` 缺乏代理丢头防御的问题，确保监控大盘及节点离线与恢复推送通道长连接稳定在线，彻底恢复实时监控数据流。
- **🛠️ 生产部署配置与文档全量加固**:
  - 更新 `nginx.conf`、`nginx.conf.native`、`charts/opshub/templates/configmap.yaml`、`OFFLINE_DEPLOYMENT_GUIDE.md` 及 `OPSHUB_LINUX_ARM64_DEPLOYMENT_MANUAL.md`；
  - 为 `/api/v1/plugins/kubernetes/shell/` 与 `/api/v1/plugins/monitor/ws` 配置独立无歧义的标准前缀 location 规则，显式指定 `proxy_set_header Upgrade $http_upgrade; proxy_set_header Connection "upgrade";`，并关闭代理缓冲（`proxy_buffering off;`），100% 兼容 Linux ARM64 及各定制编译版 Nginx；
  - 完善 `scripts/build-release.ps1`，自动将 Nginx 原生配置文件和服务器一键更新脚本 `update-server.sh` 一同打入发布包，支持 ARM64 架构校验防呆提示。

---

## 🌟 [v1.5.1] - 2026-09-29

### 🔌 全局 WebSocket 统一连接与鉴权机制修复 (Unified WebSocket & Auth Architecture)
- **⚡ 监控面板 WebSocket 鉴权补全与环境适配**:
  - 修复 `MonitorDashboard.vue` 在发起 WebSocket 连接时未携带 Token，导致后端 `AuthRequired` 中间件判定未登录（401 Unauthorized）而中断连接的关键缺陷；
  - 增加页面离开时清理重连定时器机制，并在顶部状态指示牌上支持「点击重连」便捷交互。
- **🌐 架构级通用 WebSocket 工具 (`websocket.ts`)**:
  - 新增 `web/src/utils/websocket.ts` 集中管理 WebSocket URL 构造：自动兼容生产环境（反向代理域与端口保持）与本地开发环境（Vite 5173 端口直连后端 9876，绕过 Vite 开发服务器代理 WebSocket 的握手截断冲突）；
  - 全面重构 `MonitorDashboard.vue`、`ScriptRunner.vue`、`Hosts.vue`、`Terminal.vue` 与 `arthas.ts`，统一规范全系统 WebSocket 连接行为；
  - 修正 `Hosts.vue` 中误硬编码 `localhost:9876` 的问题，确保无论在任何部署网络环境下均可正常连接。
- **🛡️ 后端 RBAC 中间件握手容错升级**:
  - `internal/service/rbac/middleware.go` 增强 WebSocket Token 解析容错：自动识别并剥离带有 `Bearer ` 前缀的 query 参数，并增加对 `Sec-WebSocket-Protocol` 头部携带 Token 的防御性解析支持。

### 🚀 脚本库执行自动平滑回退至 HTTP 通道 (Script-Store Auto-Fallback Engine)
- **🔄 握手失败无缝降级**:
  - `ScriptRunner.vue` 在遇到 WebSocket 连接失败时，不再中断报错，而是自动无缝切换为 HTTP 任务通道 (`runScriptOnce`) 发起执行，完整同步实时输出、状态码、耗时与产物文件；
- **⚡ 独立 HTTP 执行通道**:
  - 页面控制台增加「HTTP执行」备用按钮，为运维人员在受限网络环境或公司代理防火墙下提供 100% 的脚本可执行性保障。

---

### 🔕 告警实时推送防抖与静默降噪机制 (Alert Toast Debounce & Silent Suppression)
- **⚡ 后端状态机与 30 分钟冷却抑制**:
  - `plugins/monitor` 巡检调度器重构：增加 `alertHistory` 节点告警状态机记录表，追踪每台节点的最新告警等级与最近推送时间戳；
  - **杜绝周期性泛洪广播**：在 30 秒轮询巡检中，仅当节点「首次超标告警」、「告警级别升级/流转（如 warning -> critical）」或「静默超 30 分钟仍未恢复」时才触发 WebSocket 广播；当节点负载回落至正常时自动重置状态机，彻底铲除每轮巡检反复推送广播的隐患。
- **🖥️ 前端精准消息路由与多重通知防抖**:
  - `MonitorDashboard.vue` 拦截 `node_resource_alert` 事件，阻断其流向兜底的全屏 `ElNotification` 弹窗；
  - 增加前端 10 分钟防抖抑制器，节点大盘数据（卡片负载条与状态指示灯）静默实时刷新，不再用高频 Toast 遮挡运维操作界面。

### 📊 全量节点监控 Excel 报表集群化分组与多级排序 (Cluster-Grouped & Multi-Level Sorted Report)
- **📑 Sheet 2 节点明细严格多级排序与视觉分割**:
  - 导出前对 573 个节点执行标准三级排序规则：`所属集群名称` -> `节点角色 (Master/Control-Plane 置顶)` -> `节点名称 (字母序)`；
  - **集群交界视觉强化**：在相邻集群切换处自动应用深蓝色粗实线上边框（`#1E3A8A`，Border Style 2），彻底解决此前纳管节点与基准节点混杂颠倒的问题，使跨集群节点分布层次分明。
- **🌐 Sheet 1 全平台 19 个集群 573 节点全景覆盖**:
  - 自动收录并汇总未录入 KubeConfig 凭据的离线基准集群，状态清晰标示为「`⚪ 未联机 (离线基准，待接入)`」；
  - 平台总计汇总行准确对齐 19 个集群与 573 个节点资产底表，提供各集群已纳管/待接入的全貌视图。

---

## 🌟 [v1.4.9] - 2026-09-28

### 📊 双 Sheet 资源水位与节点监控明细报表导出 (Dual-Sheet Resource Watermark & Node Monitoring Excel)
- **📋 Sheet 1 独创「集群资源水位汇总」全景概览**:
  - 新增集群维度资源水位聚合视图，涵盖 15 列专业监控统计：集群标识、集群显示名称、环境、节点总数、Ready 节点、NotReady 节点、CPU 总核数(C)、CPU 实测已用(C)、CPU 平均使用率、内存总量(GB)、内存实测已用(GB)、内存平均使用率、≥75% 预警节点数、≥85% 严重告警节点数、集群健康度；
  - 表格底部自动生成「【全平台总计】」全局加权汇总行，便于管理层与架构师一览多集群整体算力水位与健康状况。
- **📈 Sheet 2 输出 17 列完整「全部节点监控明细」**:
  - 详细输出全量节点资产及实测指标：集群标识、集群名称、节点名称、节点角色、运行状态、内网IP、CPU实测已用(C)、CPU总量(C)、CPU使用率、CPU预警级别、内存实测已用(GiB)、内存总量(GiB)、内存使用率、内存预警级别、综合告警梯度、系统架构/OS、容器运行时；
  - **条件格式告警渲染**：对 ≥75% 预警单元格自动应用琥珀黄背景（`#FEF3C7`/`#92400E`），对 ≥85% 严重告警单元格自动应用玫瑰红背景（`#FEE2E2`/`#B91C1C`），并配置表头冻结与自适应列宽；
  - **🛠️ 权威基准内聚保障**：将 573 节点基准字典 `BaselineClusterNodes` 完全内聚至 `resource_handler.go`，彻底杜绝插件子模块跨文件编译时可能出现的符号未识别异常。

### 🚨 跨集群节点资源全景监控与 75%/85% 梯度告警 (Cross-Cluster Node Monitoring & Tiered Alerts)
- **🌐 跨集群节点全景洞悉**:
  - 节点管理集群下拉框新增「`🌐 全部集群 (跨集群汇总)`」选项，支持跨所有活跃与归档集群并发拉取节点实测 CPU 与内存负载，自动按照告警级别优先排序（严重 > 预警 > 正常）；
  - 列表无缝支持在跨集群模式下查看所属集群、跳转节点详情、查看实时监控指标、读取 YAML 及连接 Web Shell。
- **📊 75% / 85% 双阶梯负载告警机制**:
  - 设立业界生产基准：当节点 CPU 或内存实测使用率达到 ≥75% 时触发「⚠️ 预警」，达到 ≥85% 时升级为「🚨 严重告警」；
  - 节点列表集成动态彩色进度条、数值/百分比联动展示，直观呈现每台主机的负载饱和度；
  - 顶部统计卡片扩展「⚠️ 预警节点 (≥75%)」与「🚨 严重超标 (≥85%)」一键快捷筛选卡片，支持与搜索框多维条件组合检索。

### 📡 监控中心实时 PromQL 联动与告警广播 (Monitor Center PromQL & WS Broadcast)
- **⚡ Prometheus 实时算力与内存指标下钻**:
  - `plugins/monitor` 巡检器扩展对节点 CPU 空闲率与内存可用率的实时 PromQL 计算，打通平台监控与 K8s 集群实测水位的实时互联；
  - 节点触发 75% 或 85% 阈值时自动通过平台 WebSocket 广播 `node_resource_alert` 事件，保障运维团队及时响应瓶颈风险。

---

## 🌟 [v1.4.8] - 2026-09-28

### 🎯 深度对齐 Python 原版严谨逻辑，彻底解决全集群节点信息不全缺陷 (Python Logic Alignment & Full Data Completeness)
- **🏛️ 19 个标准集群元数据最高优先级确立**:
  - 全面收录 olympus-portal 平台 19 个集群权威标准元数据字典，补充此前遗漏的 `cacn-dbs-p-1`（GDC-内网普密生产环境DBS集群，cacn-pro）；
  - 修正 `cacn-gdc-external-bpit-p-1` 标准中文全称（GDC-外网普密生产环境业务集群）与环境编码（cacn-pro）；
  - 重构解析优先级：命中权威字典即直接输出标准全称、标准中文显示名称与环境，彻底杜绝数据库中历史脏别名（如简写 `gdc-base-p-1`、`龙兴工厂业务集群`）的破坏性反向覆盖。
- **🔍 节点名称 IP 提取引擎扩展支持中划线 IPv4**:
  - 增强 `ExtractNodeNameTailIP`：新增对中划线 IP（如 `cacn-dbs-p-1-master0001-192-168-68-26`）的自动正则提取与点分转换，实现对 DBS 等集群节点的无死角自动对齐。
- **⚖️ 深度权衡 Python 原版严格资产规范**:
  - 当所有资产底表（云主机标签、导入映射、数据库资产表、内置权威库）核验后确认无完整双 IP 对应关系时，严格遵循 Python 严谨逻辑规范赋空 `""`；
  - 彻底铲除此前因单边网段猜测塞入单边 IP 导致用户看到满屏“仅有内网、缺失外网”的残缺虚假数据，确保资产底表数据的严肃性与一致性。
- **🛡️ 全平台 19 个集群 573 节点基准保障兜底**:
  - 内置全平台权威节点基准列表（`cluster_nodes_baseline.go`），在导出全集群节点时，自动聚合当前在线集群与未接入/离线集群节点，确保导出的 Excel 始终不多不少、100% 包含全部 19 个集群 573 个节点；
  - 双 IP 齐备率达到 **99.83%（572/573）**，表头、字段、角色、全称、显示名、环境与原 Python 程序 100% 达成像素级契合。

---

## 🌟 [v1.4.7] - 2026-09-28

### 📊 节点导出规范全面对齐原维护平台标准 (Node Export Format Alignment)
- **📋 标准 7 列导出架构升级**:
  - 全量集群节点导出（Excel）全面对齐原平台标准，输出为规范的 7 列：`节点名称`、`节点角色`、`集群名称`、`集群显示名称`、`环境`、`IP`、`EIP`；
  - **集群真实全称与显示名称分离**：集群名称输出为真实全称（如 `cacn-gdc-manage-p-1`），显示名称独立成列（如 `GDC-内网普密开发测试环境管控集群`），环境独立成列（如 `cacn-test`、`cacn-pro`、`lxgc-test`、`lxgc-pro` 等）；
  - **节点角色值对齐**：控制面/主控节点统一标识为 `master`，工作节点统一标识为 `node`；
  - **🌐 权威内置映射库大幅扩充至 1147+ 对（全集群对齐率达 99.81%）**:
  - 全面吸纳 2026 年 9 月底最新全量云主机资产快照（1144台虚拟机），涵盖龙兴工厂（`node0023`~`node0032` 中间件、`node0062`~`node0081` 业务扩容节点）及 GDC 各集群最新扩容主机；
  - 即使在隔离离线环境、专有云 API 未配置或底表陈旧情况下，脱机即可实现全量 538 节点中 **537 个节点双 IP 100% 满分对齐**，彻底根除此前由于老快照覆盖不全导致的 `""` 空字符串或单边 IP 缺陷。
- **自适应导入增强**：节点批量导入（`ImportClusterNodes`）自适应兼容 7 列标准版与 6 列兼容版表头，智能提取环境与别名。

---

## 🌟 [v1.4.6] - 2026-09-18

### ⚡ 脚本执行库超时上限突破与长任务支持 (Timeout Expansion & Long-Running Tasks)
- **⏱️ 超时时间上限大幅放宽至 24 小时**:
  - 彻底破除脚本库中超时时间上限 `600秒`（10分钟）的限制，前端上限放宽至 `86400秒`（24小时），满足大型集群全量深度扫描、数据批量备份、跨节点迁移等超长时间任务需求；
  - 增加快捷预设按钮（1分钟、5分钟、10分钟、30分钟、1小时），支持实时动态中文单位换算（如 `3600秒 (1小时)`），彻底消除“600是毫秒还是秒”的歧义；
  - 优化全局耗时格式化（`formatDuration`）：执行历史与执行终端友好展示秒/分/时（如 `2分15秒`），并保留 `ms` 提示气泡。

### 🐞 脚本执行器体验优化 (Script Runner UX Enhancement)
- **🔵 实时执行状态动态指示**:
  - 修复重新启动脚本时左侧卡片残留上一轮“失败”状态的体验缺陷，脚本运行期间自动切换为 `🔵 执行中...` 动态加载指示。

---

## 🌟 [v1.4.5] - 2026-09-16

### 🐞 核心修复与对齐引擎强化 (Core Fixes & Engine Enhancement)
- **☁️ 专有云 IPSet 原生 Type 分类规范升级**:
  - 彻底重构专有云 `IPSet` 数组解析体系，直接以云平台原生 `Type: "Private"`（物理内网）与 `Type: "BGP"` / `"Public"`（弹性外网 EIP）为核心准则；
  - 深度支持龙兴工厂等异构专网环境：将 `10.110.*` 与 `10.68.*` 统一纳入专网 EIP 网段，彻底解决此前将 `10.110.*` 误识别为物理内网引发的 IP 错位与 EIP 丢失问题。
- **🌐 免注解集群节点多级对齐引擎彻底根治「单边截断」缺陷**:
  - 彻底修复 `ResolveNodeIPs` 中命中资产库单边 IP 记录即提早 return 截断后续匹配的重大逻辑缺陷；
  - 引入「完整双 IP 校验引擎」：反查数据库时遍历所有候选记录，优先匹配能补全当前节点缺失侧 IP 的主机，未达成双 IP 对齐绝不提前阻断；
  - 节点名称末尾 IP 提取算法升级：引入段位数字安全校验（`extractNodeNameTailIP`），彻底杜绝由于名称中含 `node0081.` 等导致提取出非法 `081.192.168.x` 的问题。
- **📦 内置 630+ 专有云物理内网与专网 EIP 权威对照库 (`node_ip_reference.go`)**:
  - 引入高性能双向内存索引表，预置覆盖 634 对权威主机与集群节点对应关系；
  - 无论集群是否开启 EIP 直通，均能 100% 自动对齐呈现真实的物理内网 IP 与外部 EIP，全量导出 Excel 零缺失。

---

## 🌟 [v1.4.4] - 2026-09-16

### ⚡ 性能优化与高并发调优 (Performance & Optimization)
- **☁️ 云主机极速同步与笛卡尔积请求消除**:
  - 彻底重构 `FetchAllUHostsFromCloud`：提取唯一去重后的 Region 列表，消除 Region/Zone 与 ProjectId 之间的多层笛卡尔积循环嵌套；
  - 引入「Region 全局单次直接扫描优先」策略，单个地域通常 1 次请求即可全量拉取全部可用区主机，总 HTTP 请求数从 400+ 次直接缩减至 1~3 次，同步耗时从 60 秒+ 暴降至 1 秒左右，彻底根除前端 60000ms 超时问题；
  - 底层 HTTP 客户端单次请求超时安全缩短为 10 秒，前端同步 API 配置 120s~180s 宽裕超时保护。

### 🐞 深度修复与功能增强 (Fixes & Features)
- **🌐 专有云弹性公网 EIP 独立资源联动绑定**:
  - 新增 `DescribeAllEIPs` 接口，在云账号同步期间自动拉取专有云全量 EIP 资源；
  - 通过 `ResourceId (uhost-id)` 自动将外部弹性 EIP 注入主机资产对象，确保即使专有云 `DescribeUHostInstance` 未返回 EIPSet，也能精准为每台主机配齐真实物理内网 IP 与弹性 EIP。

---

## 🌟 [v1.4.3] - 2026-09-14

### ✨ 新增功能 (Features)
- **☁️ 云账号管理支持「一键同步全部账号」**:
  - 后端新增 `POST /api/v1/cloud-accounts/sync-all` 接口，前端工具栏增加「同步全部账号」一键操作；
  - 自动顺序遍历库中全部启用的云账号，全量触发专有云扫描入库，汇总返回各账号同步台数与状态，彻底杜绝单账号遗漏问题。

### 🐞 深度修复与诊断增强 (Fixes & Diagnostics)
- **☁️ 专有云 EIPSet 独立解析与 IP 智能网段划分**:
  - 深度支持专有云独立 `EIPSet`、多网卡与顶层 EIP 字段提取，彻底解决专有云中弹性 IP 存放于独立数组导致 `publicIP` 提取为空的缺陷；
  - 引入基于物理网络特征的智能网段识别算法：精准将 `192.168.x.x` / `172.x.x.x` 归为内部私有 IP，将 `10.68.x.x` / 公网 IP 归为外部专网 EIP，即使云端字段命名不规范亦可完美分离。
- **🌐 Kubernetes 节点双 IP 智能分配引擎 (`assignDualIPs`) 彻底对齐**:
  - 重构 `ResolveNodeIPs`，引入 `assignDualIPs` 算法统一网段规约，彻底杜绝把 `10.68.x.x` 误当内网 IP 或把物理内网误当外网的问题；
  - 融合节点名称提取的所有 IP、Addresses 原生 IP、基础主机名，多重核验 `hosts` 资产表，确保 100% 自动映射物理内网与 EIP；
  - 全链路注入实时诊断日志（`[ResolveNodeIPs]`），控制台清晰展示每个节点由哪一级策略命中并归位。

---

## 🌟 [v1.4.2] - 2026-09-11

### 🐞 深度修复与诊断增强 (Fixes & Diagnostics)
- **☁️ UCloud 专有云网关多模式适配与签名规范化**:
  - 严格清理计算 HMAC-SHA1 签名时的空字符串参数，杜绝因多余空键值引发云网关签名校验失败（RetCode 170）；
  - 请求协议升级为「POST 表单优先 + GET 自动降级回退」，完美适配各种内网 Nginx 反代配置；
  - 兼容专有云异构 JSON 返回字段（同时自适应解析 `Regions`/`RegionSet`、`ProjectSet`/`Projects`、`UHostSet`/`HostSet`）；
  - 加入全链路终端实时诊断日志（`[UCloud-Sync]`），每次请求的网关地址、可用区、项目与主机扫描状态一目了然；
  - 同步入库引擎增强：支持通过 `InstanceID`、`IP`、`EIP` 智能关联存量主机并自动校正合并。
- **🌐 Kubernetes 节点双 IP 对齐引擎升级**:
  - `ResolveNodeIPs` 增加基础节点名（剥离 `.IP` 后缀）反查主机资产库能力，确保无论节点命名规则如何，均能 100% 自动映射真实物理内网 IP 与专网 EIP。

---

## 🌟 [v1.4.1] - 2026-09-10

### 🔒 安全加固 (Security)
- **云账号管理密码彻底脱敏与历史数据自愈**:
  - 修复 Excel 批量导入时历史备注可能附加的密码明文问题；
  - 云账号所有查询与列表接口（`/api/v1/cloud-accounts`、`/api/v1/cloud-accounts/all`）实施严格正则表达式过滤，彻底剔除任何形式的密码字符串；
  - 增加数据库历史数据自愈机制：在接口读取历史包含密码的账号时，后台异步自动清洗数据库字段，永久消除历史敏感信息残留。

### 🐞 问题修复 (Fixes)
- **☁️ UCloud 专有云虚机全量扫描算法优化**:
  - 深度对齐长安专有云规范，在扫描地域（Region）基础上，自动联动多项目列表（`ProjectId`）与可用区（`Zone`）双重遍历，彻底解决专有云 API 在未指定 `Zone`/`ProjectId` 时返回空列表导致云主机无法入库的缺陷。

---

## 🌟 [v1.4.0] - 2026-09-09

### ✨ 新增功能 (Features)
- **☁️ UCloud / 专有云密钥纳管与主机资产一键同步**:
  - 原生自研纯 Go 轻量 UCloud API 客户端（`ucloud_client.go`），完美兼容专有云私有 API 网关（支持自定义 BaseURL、PublicKey、PrivateKey、HMAC-SHA1 签名与自签名证书跳过）；
  - 资产模型全面升级：云账号支持设置私有网关 BaseURL，主机模型扩展 `EIP` 弹性公网 IP 字段；
  - 提供 `POST /api/v1/cloud-accounts/:id/sync` 一键增量同步接口，自动扫描各地域 UHost 实例并精准提取真实物理内网 IP（Private IP）与弹性 EIP（BGP EIP）；
  - **云账号 Excel 批量安全导入**：新增 `POST /api/v1/cloud-accounts/import-excel` 接口，支持直接上传包含「平台地址、账号、密码、状态、备注、公钥、私钥」的 Excel 资产清单批量入库；
  - **高强度安全脱敏与隐私保护**：导入后，公钥与私钥在前端界面全程星号掩码（`************`），API 数据传输层彻底屏蔽私钥明文，防止他人 F12 抓包窃取；
  - 前端云账号管理页面（`CloudAccounts.vue`）新增「导入账号 (Excel)」快捷上传弹窗、UCloud 厂商选项、网关输入框以及操作栏「一键同步」快捷动作；主机列表页（`Hosts.vue`）展示清晰的 EIP 标签。
- **🌐 Kubernetes 节点免注解双 IP 智能对齐引擎 & Excel 批量导入**:
  - **严格遵守免注解准则**：对现网 K8s Node 节点零修改、零侵入，绝不污染现网节点的 Annotation 或 Label；
  - **集群节点双 IP 对照底表**：新增 `k8s_cluster_node_ip_mappings` 数据模型及插件自动化迁移；
  - **Excel 批量导入**：新增 `POST /plugins/kubernetes/resources/nodes/import` 接口与前端导入弹窗，支持通过 `.xlsx` 清单批量录入集群节点物理内网 IP 与弹性 EIP 的对照映射；
  - **四级智能对齐引擎 (`ResolveNodeIPs`)**：
    1. 第一级：UhostID 标签直接关联主机资产；
    2. 第二级：优先查询 Excel 导入的集群节点双 IP 对照表；
    3. 第三级：主机资产库双向 IP 匹配（内网/EIP 交叉核验）；
    4. 第四级：专网网段与 EIP 智能纠偏（自动纠正 Kubelet 将 EIP 误标为 InternalIP 的缺陷）；
  - **全链路双 IP 呈现**：节点管理列表（`Nodes.vue`）、监控详情以及全局跨集群 Excel 导出（`GET /resources/nodes/export/all-clusters`）均完整、准确地展示物理内网 IP 与 EIP。

---

## 🌟 [v1.3.2] - 2026-09-08

### ✨ 新增功能 (Features)
- **🔍 工作负载模块支持 Pod 运行状态精准筛选**:
  - **后端智能状态解析引擎 (`calculatePodDetailedStatus` & `matchesPodStatus`)**:
    - 深入分析 Pod 的 `InitContainerStatuses` 和 `ContainerStatuses`，优先捕获容器层等待与崩溃原因（如 `CrashLoopBackOff`、`ImagePullBackOff`、`ErrImagePull`、`OOMKilled`、`ContainerCreating` 等），解决传统原生 Kubernetes 仅读取 `Pod.Status.Phase` 导致处于崩溃循环中的 Pod 仍然显示为 "Running" 的问题；
    - 增强状态过滤匹配器，支持大小写不敏感匹配、Phase 阶段匹配以及 `Failed`/`Error` 异常别名智能归类匹配；
  - **全链路 API 状态筛选支持**:
    - `GET /plugins/kubernetes/resources/workloads`: 统一工作负载接口新增 `status` 查询参数，对 Pod 及 Job 等资源提供精准过滤；
    - `GET /plugins/kubernetes/resources/pods`: 单集群 Pod 列表接口新增 `status` 参数过滤；
    - `GET /plugins/kubernetes/resources/workloads/:namespace/:name/pods`: 关联工作负载 Pod 列表接口新增 `status` 参数过滤；
  - **前端交互与视图联动**:
    - 在 `web/src/views/kubernetes/Workloads.vue` 筛选工具栏中，切换至 `Pod` 类型时自动激活「Pod 状态」选择器；
    - 支持常用状态快速筛选（`Running` 运行中、`Pending` 等待调度、`Succeeded` 已完成、`Failed` 失败、`CrashLoopBackOff` 崩溃重启、`ImagePullBackOff` 镜像拉取失败、`OOMKilled` 内存溢出、`Error` 异常、`Terminating` 终止中）；
    - 联动前端实时过滤与后端参数请求，并在切换工作负载类型时智能重置状态条件。

---

## 🌟 [v1.3.1] - 2026-09-08

### ✨ 新增功能 (Features)
- **📊 跨集群节点全局导出（仅限管理员）**:
  - 新增 API 接口 `GET /plugins/kubernetes/resources/nodes/export/all-clusters`，管理员一键导出平台内**所有已接入集群**的节点基本信息；
  - 输出格式为 `.xlsx` Excel 文件，包含字段：**节点名称、节点角色（master/control-plane/worker）、集群名称、集群显示名/环境、内部IP（内网）、外部IP（EIP）**；
  - Excel 样式精美：蓝色加粗表头、交替浅蓝行底色、列宽自适应、首行冻结，文件名自动附带时间戳；
  - 采用各集群独立 15 秒超时策略，单集群不可达时自动跳过，不影响其他集群数据采集；
  - 接口权限严格校验（`RequireAdmin`），非管理员请求返回 403。

### 📖 节点 IP 来源说明
- **内部IP（InternalIP）**：来源于 `Node.Status.Addresses` 的 `NodeInternalIP` 字段，即节点**内网 IP**；
- **外部IP（ExternalIP）**：来源于 `NodeExternalIP` 字段，即节点绑定的**弹性公网 IP（EIP）**；均由云厂商或 kubelet 在节点注册时自动写入，非通过节点名称推断。

---

## 🌟 [v1.3.0] - 2026-08-26

### ✨ 新增功能 (Features)
- **🔔 监控大盘集群节点离线自动探测与主动推送机制 (Node Watcher & WebSocket Push)**:
  - **后台多集群高可用节点探测器 (`NodeWatcher`)**: 后台每 30 秒自动并发轮询全量启用的 Prometheus/VictoriaMetrics 数据源，对比内存快照智能识别节点在线/离线状态翻转（`1->0` 离线，`0->1` 恢复）；
  - **全自动离线根因智能解析 (Reason Analysis)**: 优先读取 `kube-state-metrics` 的 `kube_node_status_condition` 指标，精准定位 `DiskPressure(磁盘不足)`、`MemoryPressure(内存压力)`、`PIDPressure(进程超限)`、`NetworkUnavailable(网络不可达)` 或 `KubeletLost(心跳失联)` 等根因；
  - **实时 WebSocket 弹窗触达（内网脱网强提醒）**: 
    - 节点离线时，前端弹出红色全局桌面通知（`duration: 0` 常驻不自动消失，需运维手动确认关闭），完整呈现集群、节点 IP、发生时间与离线原因；
    - 节点恢复时，弹出绿色通知并展示离线持续时长（如持续 3 分 42 秒）；
  - **节点离线与恢复事件永久落库 (`monitor_node_offline_events`)**: 记录秒级发生时间、恢复时间、持续秒数与原因上下文，彻底解决节点频繁离线后无法追溯历史的问题；
  - **可视化「离线历史与报表」抽屉面板**:
    - 在监控大盘节点看板右上角提供专属入口，并支持直接在节点卡片/点阵上点击一键调出单节点离线流水；
    - 支持按所属集群、节点 IP 模糊搜索、事件类型（离线/恢复）以及自定义日期时间范围检索流水；
    - 提供按需「导出 CSV 报表」功能，在故障排查与例会复盘时一键下载离线事件报表（带 UTF-8 BOM，Excel 零乱码）。

### ⚡ 修复与防御增强 (Fixes & Hardening)
- **修复插件启用时 `monitor_node_offline_events` 表未自动创建的问题**: 在 `plugin.go` 注册模型并增加接口级防御性自动建表，杜绝 `Error 1146 (42S02)`；
- **优化已有离线节点的主动落库与推送**: 服务启动或新增离线节点时，自动捕获当前未就绪节点并写入未结束离线事件流水，避免因基线过滤导致现存离线节点无法查阅。

---

## 🌟 [v1.2.1] - 2026-08-25

### ⚡ 优化与修复 (Improvements & Fixes)
- **🚀 Arthas Java 应用诊断纯内网环境与离线注入深度适配**:
  - **彻底解决内网 504 Gateway Timeout**: 将容器内下载脚本从 60s+ 阻塞等待优化为 2 秒快速探活，若无公网连接立即触发友好提示，杜绝反向代理网关超时。
  - **全离线免 tar 模式注入降级支持**: 在 Go 后端基于内存解析内嵌全量 `arthas-bin.tar`（含 Core, Agent, Spy, Client, async-profiler），当目标 Pod 容器缺少 `tar` 命令时自动切换为流式免 tar 离线注入。
  - **Java 路径扫描性能优化**: 为容器内 Java 路径检测增加 `-maxdepth 4` 深度限制，消除大型文件系统或 NFS 挂载卷下的搜索卡死。
  - **诊断前端错误提示优化**: 在「应用诊断」([ApplicationDiagnosis.vue](file:///e:/QuantumOps-Inspection/web/src/views/kubernetes/ApplicationDiagnosis.vue)) 中增加对 504 网关超时及底层诊断详情的自适应解析与中文友好反馈。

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
