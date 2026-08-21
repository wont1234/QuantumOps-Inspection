# OpsHub 监控中心完整产品介绍

> 版本：v1.0.0 ｜ 更新日期：2026-07-30 ｜ 适用平台：OpsHub

---

## 一、产品定位与核心价值

### 1.1 监控中心是什么

OpsHub 监控中心是一个**插件化的可观测性中枢**，借鉴 [WatchAlert](https://github.com/opsre/watchalert) 的设计理念，将"数据源接入 → 告警规则评估 → 事件聚合 → 通知分发 → 值班调度"全链路打通，形成一套开箱即用、可扩展的告警平台。

它不替代 Prometheus/Loki 等专业采集存储组件，而是**作为它们的上层消费方**：从这些数据源中查询指标/日志，按规则评估是否触发告警，再把告警事件路由到合适的通知渠道和值班人。

### 1.2 监控中心解决什么问题

| 痛点 | 监控中心的解法 |
|------|---------------|
| Prometheus 告警规则散落在各处，没有统一面板 | 集中化的"告警规则"页面，支持批量导入/导出 |
| 告警漫天飞，没有分级、聚合 | "故障中心"按规则/等级聚合事件，避免告警风暴 |
| 通知方式割裂，飞书/钉钉/邮件各搞各的 | "通知对象 + 通知模板"统一抽象，一套模板多渠道渲染 |
| 没有值班机制，半夜谁接电话靠口头约定 | "值班表 + 值班日程"，自动识别当天值班人，精准 @ |
| 告警发了就完事，没人跟进 | 事件全生命周期管理：触发 → 待恢复 → 已恢复 → 已认领 → 已静默 |
| 多套 Prometheus/Loki 数据分散 | "数据源管理"统一接入、统一健康检查 |

### 1.3 与 Kubernetes 插件的关系

很多用户会问：Kubernetes 插件不是也有"节点资源监控"、"集群巡检"吗？为什么还要监控中心？

| 维度 | Kubernetes 插件 | 监控中心 |
|------|----------------|----------|
| 数据来源 | 直连 K8s API / metrics-server | 通用数据源（Prometheus/Loki 等） |
| 触发方式 | 用户主动点击查看 | 后台调度器持续评估 |
| 告警能力 | ❌ 巡检只生成报告 | ✅ 完整告警链路 |
| 监控对象 | 仅 K8s 集群 | 任何能被 Prometheus 采集的对象 |
| 定位 | 运维操作工具 | 监控告警中枢 |

**结论**：Kubernetes 插件是"手"，用于操作 K8s；监控中心是"眼"，用于持续监控并告警。两者互补：可以在 K8s 集群里部署 Prometheus 采集节点/Pod 指标，再在监控中心配置告警规则，实现 K8s 集群的持续监控+告警。

---

## 二、整体架构

### 2.1 模块拓扑

```
┌─────────────────────────────────────────────────────────────┐
│                      监控中心前端                            │
│  监控面板 │ 故障中心 │ 告警规则 │ 数据源 │ 拨测 │ 通知 │ 值班  │
└─────────────────────────┬───────────────────────────────────┘
                          │ HTTP API
┌─────────────────────────┴───────────────────────────────────┐
│                     后端 Gin 路由 (router.go)                │
└─────────────────────────┬───────────────────────────────────┘
                          │
        ┌─────────────────┼──────────────────────┐
        │                 │                      │
┌───────▼─────┐  ┌────────▼─────────┐  ┌────────▼──────────┐
│ 域名监控    │  │ DataSourceHandler │  │  AlertHandler     │
│ Handler     │  │ (规则/拨测/事件)  │  │  (通道/接收人/日志) │
└─────────────┘  └────────┬─────────┘  └───────────────────┘
                          │
            ┌─────────────┼─────────────┐
            │             │             │
   ┌────────▼──────┐ ┌────▼─────┐ ┌────▼─────────┐
   │ AlertRule     │ │ Probe    │ │ FaultCenter  │
   │ Scheduler     │ │ Scheduler│ │ Aggregator   │
   │ (5秒)         │ │ (5秒)    │ │              │
   └────────┬──────┘ └────┬─────┘ └────┬─────────┘
            │             │            │
            ▼             ▼            ▼
   ┌──────────────────────────────────────────┐
   │        外部观测数据源                     │
   │  Prometheus / VictoriaMetrics /          │
   │  Loki / Elasticsearch                    │
   └──────────────────────────────────────────┘
            │
            ▼
   ┌──────────────────────────────────────────┐
   │       通知对象 (路由 + 模板 + 值班人)      │
   │  飞书 / 钉钉 / 企业微信 / 邮件 / Webhook  │
   └──────────────────────────────────────────┘
```

### 2.2 后台调度器

监控中心的核心是一个**常驻后台调度器**，在插件启用时启动（[plugin.go:155](file:///Volumes/work/opshub/plugins/monitor/plugin.go#L155) `startBackgroundScheduler`）。

**调度器配置**（[plugin.go:43-47](file:///Volumes/work/opshub/plugins/monitor/plugin.go#L43-L47)）：

```go
const (
    alertRuleSchedulerInterval          = 5 * time.Second   // 规则评估触发间隔
    monitorMaintenanceSchedulerInterval = 1 * time.Minute   // 域名监控巡检间隔
    alertRuleSchedulerTimeout           = 4 * time.Minute   // 单轮规则评估最长耗时
    probeTaskSchedulerTimeout           = 2 * time.Minute    // 单轮拨测最长耗时
)
```

**调度循环**（[plugin.go:178-200](file:///Volumes/work/opshub/plugins/monitor/plugin.go#L178-L200)）：

```go
for {
    select {
    case <-ctx.Done():
        return
    case <-alertTicker.C:  // 每 5 秒
        p.runAlertRuleScheduler(ctx, dataSourceHandler)  // 评估到期规则
        p.runProbeTaskScheduler(ctx, dataSourceHandler)  // 执行到期拨测
    case <-maintenanceTicker.C:  // 每 1 分钟
        p.checkDueDomains(handler)  // 检查到期域名
    }
}
```

**多实例 Leader 选举**：调度器支持多副本部署，通过 `monitorLeaderElector` 选举出唯一 leader 运行调度，避免重复告警（[plugin.go:170-184](file:///Volumes/work/opshub/plugins/monitor/plugin.go#L170-L184)）。

---

## 三、十大核心功能详解

### 3.1 监控面板（MonitorDashboard）

**作用**：监控中心的"首页驾驶舱"，聚合展示整个监控系统的关键指标。

**展示内容**（[MonitorDashboard.vue](file:///Volumes/work/opshub/web/src/plugins/monitor/components/MonitorDashboard.vue)）：

| 卡片 | 数据来源 | 说明 |
|------|---------|------|
| 告警规则数 | `getMonitorAlertRules` | 总规则数 + 启用数 |
| 故障中心数 | `getMonitorFaultCenters` | 总数 + 存在活跃事件的数 |
| 数据源数 | `getMonitorDataSources` | 总数 + 连接正常的数 |
| 告警分布 | `getMonitorAlertEventStats` | P0/P1/P2 各等级事件数 |
| 告警通知趋势 | `getMonitorAlertEventTrend` | 最近 7 天的告警事件数（按等级堆叠） |
| 最近活跃告警 | `getMonitorAlertEvents` | 未恢复的告警事件列表 |
| 数据源状态 | `getMonitorDataSources` | 各数据源连接健康度 |
| 等级分布 | `getMonitorAlertEventStats` | P0/P1/P2 占比进度条 |

**典型使用**：打开监控中心第一眼就能看到"今天有没有告警、哪些规则在触发、数据源是否健康"。

### 3.2 故障中心（FaultCenter）

**作用**：告警事件的**汇聚和治理中心**。所有规则触发的事件都路由到这里，按策略聚合、去重、升级、通知。

**核心模型**（[datasource.go:191-209](file:///Volumes/work/opshub/plugins/monitor/model/datasource.go#L191-L209)）：

```go
type FaultCenter struct {
    Name                  string  // 故障中心名称
    NoticeObjectIDs       string  // 关联的通知对象 ID 列表
    NoticeChannelIDs      string  // 关联的通知通道 ID 列表
    NoticeRoutes          string  // 通知路由规则
    RepeatNoticeInterval  string  // 各等级重复通知间隔: {"p0":30,"p1":60,"p2":120}
    RecoverNotify         bool    // 恢复时是否通知
    AggregationType       string  // 聚合方式: Rule（按规则）/ Severity（按等级）
    SilenceEnabled        bool    // 是否启用静默
    SilenceRules          string  // 静默规则
    RecoverWaitSeconds    int     // 恢复等待时间（避免抖动）
    UpgradeEnabled        bool    // 是否启用升级
    UpgradableSeverities  string  // 可升级的等级
    UpgradeStrategy       string  // 升级策略
}
```

**工作流程**：

```
告警规则触发
    ↓
生成 AlertEvent（含 fingerprint 指纹去重）
    ↓
路由到对应 FaultCenter
    ↓
按 AggregationType 聚合（Rule/Severity）
    ↓
应用 SilenceRules 过滤（静默期内不通知）
    ↓
按 RepeatNoticeInterval 重复通知（避免漏告）
    ↓
触发通知对象 → 渲染通知模板 → 发送到飞书/钉钉/邮件/Webhook
    ↓
若超时未恢复，按 UpgradeStrategy 升级（提高等级/换通知对象）
    ↓
规则恢复正常 → 等待 RecoverWaitSeconds → 标记恢复 → 发送恢复通知
```

**典型使用**：
- 创建"生产环境故障中心"和"测试环境故障中心"，规则按环境路由到不同中心
- P0 告警 30 秒重复通知一次，P2 告警 2 分钟一次，避免告警风暴
- 升级策略：P0 告警 30 分钟未认领 → 升级通知到主管

### 3.3 告警规则（AlertRule）

**作用**：定义"什么条件触发告警"。这是监控中心的核心引擎。

**核心模型**（[datasource.go:98-135](file:///Volumes/work/opshub/plugins/monitor/model/datasource.go#L98-L135)）：

```go
type AlertRule struct {
    Name             string   // 规则名称
    RuleGroupID      uint     // 所属规则组
    FaultCenterID    uint     // 路由到的故障中心
    DataSourceID     uint     // 数据源 ID
    DataSourceType   string   // prometheus/loki/elasticsearch
    Query            string   // 查询语句（PromQL/LogQL/ES DSL）
    QueryMode        string   // instant（即时）/ range（范围）
    Condition        string   // gt（大于）/lt（小于）/gte/lte/eq
    Threshold        float64  // 阈值
    SeverityRules    string   // 分级阈值: [{"severity":"P0","threshold":90},{"severity":"P1","threshold":80}]
    ForSeconds       int      // 持续多久才触发（避免抖动）
    EvaluateInterval int      // 评估间隔（秒）
    Severity         string   // 默认等级: P0/P1/P2
    Enabled          bool     // 是否启用
    ChannelIDs       string   // 通知通道
    NotifyRecovery   bool     // 恢复是否通知
    RepeatInterval   int      // 重复通知间隔（秒）
    Labels           string   // 标签
    Annotations      string   // 注释
    DetailTemplate   string   // 详情模板
    CallbackQueries  string   // 回调查询（点击查看时执行）
    EffectiveTime    string   // 生效时间段
}
```

**规则评估流程**（[plugin.go:206-218](file:///Volumes/work/opshub/plugins/monitor/plugin.go#L206-L218)）：

```
每 5 秒调度一次 EvaluateDueAlertRules
    ↓
筛选 evalInterval 到期的启用规则
    ↓
对每条规则：
  1. 向数据源发起查询（PromQL/LogQL/ES DSL）
  2. 解析返回值，与 Threshold 按 Condition 比较
  3. 如果触发：
     - 首次触发 → 进入 Pending（等待 ForSeconds）
     - 持续触发到 ForSeconds → 进入 Firing 状态
     - 生成 AlertEvent，路由到 FaultCenter
  4. 如果恢复：
     - 等待 RecoverWaitSeconds → 标记恢复
     - 生成恢复事件
```

**支持的查询语言**：
- **Prometheus/VictoriaMetrics**：PromQL（如 `node_cpu_seconds_total{mode!="idle"}`）
- **Loki**：LogQL（如 `{app="nginx"} |= "ERROR" | json | line_format "{{.message}}"`）
- **Elasticsearch**：ES DSL JSON

**典型使用**：
```
规则名：节点 CPU 使用率 > 80%
数据源：Prometheus (production)
查询：100 - (avg by(instance) (rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100)
条件：> 80
等级：P1
持续 60 秒
评估间隔：60 秒
路由到：生产故障中心
通知间隔：300 秒（5 分钟重复一次）
```

### 3.4 数据源管理（DataSource）

**作用**：统一接入外部可观测性数据源。

**支持的数据源类型**（[DataSources.vue:722-727](file:///Volumes/work/opshub/web/src/plugins/monitor/components/DataSources.vue#L722-L727)）：

| 类型 | 标识 | 用途 |
|------|------|------|
| Prometheus | `prometheus` | PromQL 指标查询 + 远程写入 |
| VictoriaMetrics | `victoriametrics` | 兼容 Prometheus 的高性能时序库 |
| Loki | `loki` | 日志查询 |
| Elasticsearch | `elasticsearch` | 日志/全文检索 |

**数据源模型**（[datasource.go:10-32](file:///Volumes/work/opshub/plugins/monitor/model/datasource.go#L10-L32)）支持：
- URL、认证（用户名密码/Token/自定义 Headers）
- 超时配置、TLS 跳过
- **远程写入（Remote Write）**：拨测结果可写入 Prometheus 形成时序数据

**典型使用**：
1. 在集群内部署 Prometheus（可用 kube-prometheus-stack Helm chart）
2. 在"数据源管理"页面添加该 Prometheus 地址
3. 点击"测试连通性"确认接入正常
4. 之后告警规则就能用 PromQL 查询这个数据源

### 3.5 拨测任务（ProbeTask）

**作用**：周期性主动探测目标端点的可用性，支持 4 种协议。

**协议支持**（[probe_handler.go](file:///Volumes/work/opshub/plugins/monitor/server/probe_handler.go)）：

| 协议 | 实现 | 典型用途 |
|------|------|---------|
| HTTP | Go net/http | 网站可用性、API 健康检查 |
| TCP  | Go net.Dialer | 端口连通性（数据库、Redis） |
| SSL  | Go crypto/tls | 证书有效期检测 |
| ICMP | 系统 ping 命令 | 主机存活检测 |

**拨测任务模型**（[datasource.go:58-87](file:///Volumes/work/opshub/plugins/monitor/model/datasource.go#L58-L87)）：

```go
type ProbeTask struct {
    Name             string  // 任务名
    Protocol         string  // http/tcp/ssl/icmp
    Endpoint         string  // 目标地址
    Method           string  // HTTP 方法
    FrequencySeconds int     // 拨测频率（秒）
    TimeoutSeconds   int     // 单次超时
    DataSourceID     uint    // 写入哪个 Prometheus
    WriteRuleEnabled bool     // 是否将结果写入 Prometheus
    Enabled          bool    // 是否启用
}
```

**两种使用方式**：
1. **即时拨测**：前端手动触发一次，立即看结果（[InstantProbe.vue](file:///Volumes/work/opshub/web/src/plugins/monitor/components/InstantProbe.vue)）
2. **拨测任务**：创建周期任务，结果写入 Prometheus 时序，可配置告警规则

**典型使用**：每 60 秒拨测一次 `https://api.example.com/health`，失败率写入 Prometheus，配置告警规则"5 分钟内失败率 > 30% → P1 告警"。

### 3.6 通知对象（NoticeObject）

**作用**：定义"告警通知发给谁、用什么模板、走哪个值班表"。

**通知对象模型**（[datasource.go:251-265](file:///Volumes/work/opshub/plugins/monitor/model/datasource.go#L251-L265)）：

```go
type NoticeObject struct {
    Name        string  // 通知对象名："生产告警-飞书群"
    DutyTableID uint    // 关联的值班表
    Routes      string  // 路由规则（按等级/标签分发）
}
```

**通知渠道**：每个通知对象可关联多个通知通道（飞书/钉钉/企微/邮件/Webhook），通过 `NoticeChannelIDs` 配置。

### 3.7 通知模板（NoticeTemplate）

**作用**：为每种通知渠道定义消息模板，支持变量替换。

**支持的渠道和默认模板**（[plugin.go:defaultNoticeTemplates](file:///Volumes/work/opshub/plugins/monitor/plugin.go)）：

| 渠道 | 模板特点 |
|------|---------|
| 飞书 | JSON 卡片（支持高级交互） |
| 钉钉 | Markdown 格式 |
| 企业微信 | Markdown 格式 |
| 邮件 | HTML 卡片（精美样式） |
| Webhook | JSON 格式 |

**变量替换**：
- `${rule_name}` - 规则名
- `${severity}` - 等级
- `${value}` - 当前值
- `${labels.instance}` - 标签
- `${annotations}` - 注释
- `${duty_user}` - 当前值班人
- `${event_url}` - 事件详情链接
- `${matched_logs_block}` - 匹配的日志块

### 3.8 值班表（DutyTable + DutySchedule）

**作用**：按天配置值班人，告警通知自动 @ 当天值班人。

**模型**：
- `DutyTable` - 值班表（如"后端组值班表"）
- `DutySchedule` - 值班日程（按天关联值班人）

**值班人信息**（[datasource.go:267-280](file:///Volumes/work/opshub/plugins/monitor/model/datasource.go#L267-L280)）：

```go
type DutyUser struct {
    Username       string  // 平台用户名
    RealName       string  // 真实姓名
    Email          string  // 邮箱
    Phone          string  // 手机
    FeishuUserID   string  // 飞书 user_id（用于 @）
    FeishuOpenID   string  // 飞书 open_id
    DingTalkUserID string  // 钉钉 user_id
    WeComUserID    string  // 企微 user_id
}
```

**典型使用**：周一到周五工作日值班人 A，周末值班人 B。告警通知飞书群时自动 @ 当天值班人。

### 3.9 告警事件（AlertEvent）

**作用**：记录每一条告警的完整生命周期。

**事件状态机**（[datasource.go:166-191](file:///Volumes/work/opshub/plugins/monitor/model/datasource.go#L166-L191)）：

```
Pending（等待）→ Firing（触发）→ Resolved（恢复）
                ↓
            Acknowledged（已认领）
                ↓
            Silenced（已静默）
```

**事件字段**：
- `RuleID` - 触发的规则
- `FaultCenterID` - 所属故障中心
- `Severity` - 等级（P0/P1/P2）
- `State` - 状态（pending/firing/resolved）
- `Value` - 触发时的值
- `Fingerprint` - 指纹（用于去重）
- `Acknowledged` - 是否已认领
- `StartedAt` / `EndedAt` - 开始/结束时间
- `Escalated` - 是否已升级

**事件操作**：
- 认领（Acknowledge）：标记有人在处理
- 静默（Silence）：临时不通知
- 查看回调查询：点击查看告警上下文（执行的查询语句和返回数据）

### 3.10 告警日志与统计

**作用**：记录所有通知发送记录，便于追溯。

**字段**：
- 通知时间、通知渠道、接收人
- 通知是否成功、失败原因
- 关联的告警事件

**统计**：按时间段、等级、渠道等维度统计告警数量。

---

## 四、代码结构总览

### 4.1 后端代码组织

```
plugins/monitor/
├── plugin.go                          # 插件主入口、调度器启动、Leader 选举
├── monitor_leader.go                   # 多实例 Leader 选举
├── model/
│   ├── datasource.go                   # 核心数据模型（DataSource/AlertRule/FaultCenter 等）
│   ├── domain_monitor.go              # 域名监控模型
│   └── alert_config.go                # 告警通道/接收人模型
├── server/
│   ├── router.go                       # 路由注册（所有 API）
│   ├── handler.go                      # 域名监控 handler
│   ├── alert_handler.go               # 告警通道/接收人 handler
│   ├── datasource_handler.go          # 数据源/规则/事件/故障中心 handler（核心）
│   ├── probe_handler.go               # 即时拨测/拨测任务 handler
│   ├── fault_center_handler.go        # 故障中心独立 handler
│   ├── notice_handler.go              # 通知对象/模板/值班 handler
│   ├── datasource_suggestion_handler.go  # 数据源建议
│   └── opshub_log_datasource.go       # 平台日志数据源
├── service/
│   └── alert_service.go                # 告警发送服务
└── repository/
    └── domain_monitor_repository.go    # 域名监控仓储
```

### 4.2 前端代码组织

```
web/src/plugins/monitor/
├── index.ts                            # 插件定义、菜单、路由注册
├── components/
│   ├── MonitorDashboard.vue            # 监控面板（首页）
│   ├── FaultCenters.vue                # 故障中心列表
│   ├── FaultCenterDetail.vue          # 故障中心详情
│   ├── AlertRules.vue                  # 告警规则管理
│   ├── DataSources.vue                 # 数据源管理
│   ├── ProbeTasks.vue                  # 拨测任务
│   ├── InstantProbe.vue                # 即时拨测
│   ├── NoticeObjects.vue               # 通知对象
│   ├── NoticeTemplates.vue             # 通知模板
│   ├── DutyTables.vue                  # 值班表
│   ├── AlertLogs.vue                   # 告警日志
│   └── CallbackMetricChart.vue         # 回调指标图表
```

### 4.3 数据库表（共 18 张）

| 表名 | 模型 | 用途 |
|------|------|------|
| `monitor_datasources` | DataSource | 数据源 |
| `monitor_probe_tasks` | ProbeTask | 拨测任务 |
| `monitor_probe_histories` | ProbeHistory | 拨测历史 |
| `monitor_alert_rules` | AlertRule | 告警规则 |
| `monitor_alert_events` | AlertEvent | 告警事件 |
| `monitor_fault_centers` | FaultCenter | 故障中心 |
| `monitor_rule_groups` | AlertRuleGroup | 规则组 |
| `monitor_notice_templates` | NoticeTemplate | 通知模板 |
| `monitor_notice_objects` | NoticeObject | 通知对象 |
| `monitor_duty_tables` | DutyTable | 值班表 |
| `monitor_duty_schedules` | DutySchedule | 值班日程 |
| `domain_monitors` | DomainMonitor | 域名监控 |
| `domain_check_histories` | DomainCheckHistory | 域名检查历史 |
| `alert_configs` | AlertConfig | 旧版告警配置 |
| `alert_channels` | AlertChannel | 旧版告警通道 |
| `alert_receivers` | AlertReceiver | 旧版告警接收人 |
| `alert_receiver_channels` | AlertReceiverChannel | 旧版接收人-通道关联 |
| `alert_logs` | AlertLog | 告警日志 |

---

## 五、使用方法（从零开始）

### 5.1 准备：部署数据源

监控中心本身不采集指标，需要先有数据源。以 Prometheus 为例：

```bash
# 在 K8s 集群里部署 Prometheus（推荐用 kube-prometheus-stack）
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm install kube-prometheus-stack prometheus-community/kube-prometheus-stack -n monitoring --create-namespace

# 获取 Prometheus 地址（通常是 NodePort 或 Ingress）
kubectl get svc -n monitoring kube-prometheus-stack-prometheus
# 假设地址是 http://192.168.1.100:30090
```

### 5.2 步骤 1：添加数据源

1. 进入"监控中心 → 数据源管理"
2. 点击"新增数据源"
3. 填写：
   - 名称：`生产 Prometheus`
   - 类型：`Prometheus`
   - URL：`http://192.168.1.100:30090`
4. 点击"测试连通性"，确认通过
5. 保存

### 5.3 步骤 2：创建故障中心

1. 进入"监控中心 → 故障中心"
2. 点击"新建"
3. 填写：
   - 名称：`生产告警中心`
   - 聚合方式：`Rule`（按规则聚合）
   - 恢复通知：`开启`
   - 重复通知间隔：`{"p0":30,"p1":60,"p2":120}`（P0 每 30 秒重复）
4. 关联通知对象（下一步创建）
5. 保存

### 5.4 步骤 3：创建通知对象

1. 进入"监控中心 → 通知对象"
2. 点击"新建"
3. 填写：
   - 名称：`生产告警-飞书群`
   - 通知通道：选择飞书机器人（需在"告警通道"里先配置）
   - 关联值班表（可选）
4. 保存

### 5.5 步骤 4：创建告警规则

1. 进入"监控中心 → 告警规则"
2. 点击"新建规则"
3. 填写：

```
规则名：节点 CPU > 80%
数据源：生产 Prometheus
查询：100 - (avg by(instance) (rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100)
查询模式：instant
条件：> (大于)
阈值：80
等级：P1
持续 60 秒
评估间隔：60 秒
路由到：生产告警中心
通知间隔：300 秒
```

4. 保存并启用

### 5.6 步骤 5：观察告警

1. 进入"监控中心 → 监控面板"看整体状态
2. 进入"监控中心 → 故障中心 → 生产告警中心"看具体事件
3. 事件触发后会自动通知到飞书群

### 5.7 步骤 6：认领和恢复

1. 在故障中心详情页，点击事件"认领"按钮 → 标记有人在处理
2. 等指标恢复正常，事件自动转为"已恢复"状态
3. 如果需要临时屏蔽，点击"静默"

---

## 六、如何设计"每 5 分钟巡检集群/主机状态"

用户提出的具体需求是："每 5 分钟检测一次整个集群或主机状态"。下面给出**三种实现方案**，从简到繁。

### 方案 A：对接 Prometheus（推荐，最简单）

**适用场景**：已有 Prometheus 在采集 K8s/主机指标。

**步骤**：

1. **在 K8s 集群里部署 Prometheus + node-exporter + kube-state-metrics**（用 `kube-prometheus-stack` 一键装）

2. **在监控中心添加 Prometheus 数据源**（见 5.2）

3. **创建告警规则**，评估间隔设为 `300` 秒（5 分钟）：

```
# 节点 CPU > 80%
查询：100 - (avg by(instance) (rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100)
阈值：> 80
评估间隔：300 秒

# 节点内存 > 80%
查询：(1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes) * 100
阈值：> 80
评估间隔：300 秒

# 节点 NotReady
查询：kube_node_status_condition{condition="Ready",status!="true"}
阈值：> 0
评估间隔：300 秒

# Pod 重启次数 > 3（1 小时内）
查询：increase(kube_pod_container_status_restarts_total[1h])
阈值：> 3
评估间隔：300 秒

# Pod Pending > 5 分钟
查询：kube_pod_status_phase{phase="Pending"}
阈值：> 0
持续：300 秒（5 分钟）
评估间隔：60 秒
```

4. **路由到故障中心 + 通知对象**，完成。

**优点**：
- 完全利用平台已有能力，无需写代码
- Prometheus 持续采集，告警规则每 5 分钟评估一次
- 支持复杂 PromQL，灵活度高

**缺点**：
- 需要在集群内部署 Prometheus 栈（一次性工作）

### 方案 B：用拨测任务做主动探测

**适用场景**：没有 Prometheus，只想做"端点是否可达"级别的监控。

**步骤**：

1. **创建拨测任务**（每 300 秒一次）：

```
任务 1：K8s API Server 可达性
协议：TCP
目标：192.168.1.100:6443
频率：300 秒

任务 2：K8s Dashboard 可达性
协议：HTTP
目标：https://k8s-dashboard.example.com/healthz
频率：300 秒

任务 3：节点存活
协议：ICMP
目标：192.168.1.100
频率：300 秒
```

2. **将拨测结果写入 Prometheus**（需先配置 Prometheus 数据源，拨测任务勾选"远程写入"）

3. **创建告警规则**：基于拨测结果指标 `opshub_probe_success` 做判断

```
查询：opshub_probe_success{task="K8s API Server"} == 0
阈值：> 0（即失败）
持续：300 秒
```

**优点**：
- 不依赖 Prometheus 采集 agent
- 主动探测，更贴近"用户视角"

**缺点**：
- 只能做端点可达性，不能监控 CPU/内存等细粒度指标

### 方案 C：扩展插件实现原生巡检（工作量大）

**适用场景**：希望平台自带巡检能力，不依赖外部 Prometheus。

**设计思路**：在 Kubernetes 插件里新增"定时巡检"模块，周期性调用 K8s metrics API，异常时调用监控中心 API 触发告警。

**代码骨架**（伪代码）：

```go
// plugins/kubernetes/service/monitor_scheduler.go
type MonitorScheduler struct {
    clusterService *ClusterService
    monitorClient  *http.Client  // 调用监控中心 API
    interval       time.Duration
}

func (s *MonitorScheduler) Run(ctx context.Context) {
    ticker := time.NewTicker(5 * time.Minute)
    defer ticker.Stop()
    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            s.checkAllClusters(ctx)
        }
    }
}

func (s *MonitorScheduler) checkAllClusters(ctx context.Context) {
    clusters, _ := s.clusterService.ListClusters(ctx)
    for _, cluster := range clusters {
        nodes, _ := s.clusterService.GetNodeMetrics(ctx, cluster.ID)
        for _, node := range nodes {
            if node.CPUUsage > 80 {
                // 调用监控中心 API 触发告警事件
                s.monitorClient.Post("/api/v1/plugins/monitor/alert-events/external", Event{
                    RuleName:   fmt.Sprintf("节点 %s CPU 高", node.Name),
                    Severity:   "P1",
                    Value:      node.CPUUsage,
                    Message:    fmt.Sprintf("节点 %s CPU 使用率 %.2f%%", node.Name, node.CPUUsage),
                })
            }
        }
    }
}
```

**优点**：
- 开箱即用，用户无需部署 Prometheus
- 深度集成 K8s，能拿到原生 metrics

**缺点**：
- 开发工作量大（约 1-2 周）
- 重新实现了 Prometheus 已有的能力
- 告警规则灵活性不如 PromQL

### 推荐选择

| 场景 | 推荐方案 |
|------|---------|
| 已有 Prometheus 或愿意部署 | **方案 A** |
| 只想做端点监控，无 Prometheus | **方案 B** |
| 强需求"平台原生 K8s 监控" | **方案 C**（需开发投入） |

**最务实的选择**：先用方案 A。在集群里部署 Prometheus（`kube-prometheus-stack` 一键搞定），然后在监控中心配置数据源+规则，**零代码**即可实现 5 分钟巡检+告警通知。

---

## 七、附录

### 7.1 常用 PromQL 告警规则模板

```yaml
# 节点 CPU > 80%
- name: 节点CPU高
  query: 100 - (avg by(instance) (rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100)
  condition: gt
  threshold: 80
  severity: P1
  for_seconds: 300

# 节点内存 > 80%
- name: 节点内存高
  query: (1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes) * 100
  condition: gt
  threshold: 80
  severity: P1

# 节点磁盘 > 85%
- name: 节点磁盘高
  query: 100 - (node_filesystem_avail_bytes{fstype!~"tmpfs|overlay"} / node_filesystem_size_bytes{fstype!~"tmpfs|overlay"}) * 100
  condition: gt
  threshold: 85
  severity: P1

# 节点 NotReady
- name: 节点NotReady
  query: kube_node_status_condition{condition="Ready",status!="true"}
  condition: gt
  threshold: 0
  severity: P0

# Pod 重启 > 3 次（1h）
- name: Pod频繁重启
  query: increase(kube_pod_container_status_restarts_total[1h])
  condition: gt
  threshold: 3
  severity: P2

# Pod Pending
- name: PodPending
  query: kube_pod_status_phase{phase="Pending"}
  condition: gt
  threshold: 0
  for_seconds: 300
  severity: P2

# Deployment 副本不足
- name: 副本数不足
  query: kube_deployment_status_replicas_available - kube_deployment_spec_replicas
  condition: lt
  threshold: 0
  severity: P1

# PVC 容量 > 85%
- name: PVC容量高
  query: 100 - (kubelet_volume_stats_available_bytes / kubelet_volume_stats_capacity_bytes) * 100
  condition: gt
  threshold: 85
  severity: P2
```

### 7.2 关键 API 接口一览

| 接口 | 方法 | 说明 |
|------|------|------|
| `/api/v1/plugins/monitor/datasources` | GET/POST | 数据源 CRUD |
| `/api/v1/plugins/monitor/datasources/:id/test` | POST | 测试数据源连通性 |
| `/api/v1/plugins/monitor/rules` | GET/POST | 告警规则 CRUD |
| `/api/v1/plugins/monitor/rules/import-prometheus-yaml` | POST | 导入 Prometheus 规则 YAML |
| `/api/v1/plugins/monitor/rules/:id/evaluate` | POST | 手动评估规则 |
| `/api/v1/plugins/monitor/fault-centers` | GET/POST | 故障中心 CRUD |
| `/api/v1/plugins/monitor/alert-events` | GET | 告警事件列表 |
| `/api/v1/plugins/monitor/alert-events/:id/ack` | POST | 认领事件 |
| `/api/v1/plugins/monitor/alert-events/:id/silence` | POST | 静默事件 |
| `/api/v1/plugins/monitor/probe-tasks` | GET/POST | 拨测任务 CRUD |
| `/api/v1/plugins/monitor/instant-probe` | POST | 即时拨测 |
| `/api/v1/plugins/monitor/notice-objects` | GET/POST | 通知对象 CRUD |
| `/api/v1/plugins/monitor/notice-templates` | GET/POST | 通知模板 CRUD |
| `/api/v1/plugins/monitor/duty-tables` | GET/POST | 值班表 CRUD |
| `/api/v1/plugins/monitor/scheduler/status` | GET | 调度器状态 |

### 7.3 部署注意事项

1. **数据库**：需要 MySQL，18 张表会自动迁移
2. **多副本部署**：调度器有 Leader 选举，多副本不会重复告警
3. **外部数据源**：Prometheus/Loki 等需要用户自行部署
4. **ICMP 拨测**：需要操作系统 ping 命令 + CAP_NET_RAW 权限（容器部署时需注意）

---

## 八、总结

OpsHub 监控中心是一个**完整的企业级告警平台**，核心能力：

1. **数据源中立**：支持 Prometheus/VictoriaMetrics/Loki/Elasticsearch
2. **规则引擎**：基于 PromQL/LogQL 的灵活告警规则
3. **事件治理**：故障中心聚合、去重、升级、静默
4. **通知分发**：多渠道通知 + 模板渲染 + 值班调度
5. **主动探测**：4 协议拨测任务
6. **可视化**：监控面板驾驶舱

**它能做什么**：
- 监控 K8s 集群、节点、Pod 状态（对接 Prometheus）
- 监控域名/SSL 证书可用性
- 监控任意端点可达性（拨测）
- 监控日志中的错误（对接 Loki/ES）
- 告警通知到飞书/钉钉/企微/邮件/Webhook
- 按值班表精准通知

**它不能做什么**：
- 不能替代 Prometheus 采集指标（它是消费者，不是生产者）
- 不能直接监控 K8s（需要 K8s 插件或 Prometheus 配合）
- 不能做 APM 应用性能监控（那是另一个领域）

正确使用方式：**让 Prometheus 采集数据，让监控中心评估规则和分发告警**。
