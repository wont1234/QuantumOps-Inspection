# hc-baseCheck 集成设计文档

> 目标：把 `hc-baseCheck`（Shell + Ansible 巡检脚本集）中**核心组件 + 集群**检查能力，迁移为 OpsHub 平台原生功能。
> 前置阅读：[01-项目概览](./01-项目概览.md)、[04-插件体系详解](./04-插件体系详解.md)、[06-巡检系统](./06-巡检系统.md)。

| 字段 | 值 |
|:-----|:---|
| 文档版本 | v1.1 |
| 状态 | 已评审，结论见 §14 |
| 涉及插件 | `plugins/kubernetes`（主）、`plugins/monitor`（次）、`plugins/script-store`（过渡） |
| 关联提交基线 | `c580045`（WebSocket 反向代理丢头修复） |

---

## 1. 背景与问题定义

### 1.1 现状

`hc-baseCheck` 是一套面向 K8s 集群的**验收巡检工具**，由 28 个 shell 脚本 + Ansible playbook 编排组成。其使用方式：

- 在**部署机**上以 ansible 向集群各节点扇出 SSH，执行 shell 脚本；
- 输出 `SUCCESS/WARN/ERROR` 三类标签文本日志，运维人员 grep 汇总。

### 1.2 痛点

| 痛点 | 根因 | 影响 |
|:-----|:-----|:-----|
| **必须放部署机执行** | 依赖 ansible inventory + 明文 SSH 密码 + 本机 jq | 只能在交付现场使用，无法集中化、定时化 |
| **节点有异常线程就卡住** | ansible 串行 + `script` 模块无超时；脚本内 `curl`/`kubectl` 无 `--max-time`；`all_status.sh` 硬编码 `sleep 30` | 单台假死节点导致整个巡检挂死，无法出报告 |
| **结果难聚合** | 纯文本日志，无结构化，无历史 | 无法做趋势对比、无法对接告警/工单 |
| **检查逻辑脆弱** | 大量 `awk`/`grep` 解析 kubectl 表格输出，依赖列位置与固定空格数 | kubectl 版本变化即误判 |

### 1.3 集成目标（按用户口径）

> "只保留核心的组件和集群检查，且功能进行删改；根据平台已有的功能所能获取到的数据直接进行功能的转移。"

明确以下原则：

1. **零 SSH 优先**：能用 client-go / PromQL 拿到的数据，绝不再起 SSH。
2. **永不卡死**：所有检查 `context.WithTimeout` 包裹，单点失败仅标 `ERROR` 不阻塞整体。
3. **删繁就简**：删除 caas 观云台、glusterfs、federation、侵入式连通性测试等交付场景特化项。
4. **结构化输出**：复用平台 `InspectionResult` 数据模型，直接进 DB、评分、Excel 导出。

---

## 2. 范围界定

### 2.1 保留并迁移（核心）

| hc-baseCheck 脚本 | 检查内容 | 迁移后归属 |
|:------------------|:---------|:-----------|
| `base.sh` | K8s 版本、节点数 | 已有 `checkClusterInfo`，强化 |
| `apiserver.sh` | apiserver pod 状态、日志 error、重启次数 | 强化 `checkComponents` |
| `controller.sh` | controller-manager 同上 | 强化 `checkComponents` |
| `scheduler.sh` | scheduler 同上 | 强化 `checkComponents` |
| `etcd.sh` | etcd pod 健康、`/health`、备份能力 | pod 健康走 client-go；备份能力改为**控制面资源备份状态**检查（velero Backup CRD，只读） |
| `coredns.sh` | coredns Deployment 副本、反亲和、日志 | 强化 `checkComponents` |
| `cert_date.sh` | apiserver/etcd 证书有效期 | **新增 `checkCerts`** |
| `all_status.sh` | 全集群异常 pod、频繁重启容器、stale token | 强化 `checkWorkloads` + 新增 stale token |
| 节点 OS 层（load/mem/disk/swap/time） | `node.sh`/`disk.sh`/`time.sh`/`limit.sh` | **新增 `checkNodeOS`**（走 PromQL） |
| `harbor/minio/es/prometheus/velero` 等组件健康 | sts/ds 副本、反亲和、PVC | **新增 `checkKeyNamespaces`**（通用化） |

### 2.2 明确删除

| 项 | 删除理由 |
|:---|:---------|
| `caas/` 整个 role | 观云台风车项目特化，不属于"核心组件" |
| `glusterfs/` | 非核心 K8s，存储应由 CSI 指标覆盖 |
| `federation/`、`standby/` | 跨集群联邦，超出单集群巡检范畴 |
| `network/` 侵入式连通性测试 | 平台 monitor 插件已有 HTTP/ICMP 拨测 |
| `keepalived/`、`haproxy/` | LB 层，非 K8s 核心组件，删除 |
| `cert_date.sh` 的"100 年"标准 | 安全反模式，改为剩余天数阈值（默认 <90 天告警） |
| `check.sh`（ansible ping 预检） | client-go 直连无需预检 |

---

## 3. 总体架构

### 3.1 数据流向

```
                        ┌──────────────────────────────────┐
                        │   OpsHub Web (ClusterInspection) │
                        │   新增 Tab: 证书 / 关键NS / 节点OS  │
                        │   集群级配置面板（仅 admin）        │
                        └────────────┬─────────────────────┘
                                     │  HTTP / WS
                                     ▼
┌────────────────────────────────────────────────────────────────┐
│                  InspectionService (扩展)                       │
│                                                                │
│   ┌──────────────────────┐  ┌──────────────────────────────┐   │
│   │ 现有 9 项检查        │  │ 新增检查                     │   │
│   │ checkClusterInfo     │  │ checkCerts（admin.conf+TLS） │   │
│   │ checkNodes           │  │ checkKeyNamespaces（含velero）│   │
│   │ checkComponents      │  │ checkNodeOS（PromQL）        │   │
│   │ ...                  │  │                              │   │
│   └──────────┬───────────┘  └──────────────┬───────────────┘   │
│              │ context.WithTimeout + errgroup，失败仅标 ERROR │ │
└──────────────┼─────────────────────────────┼──────────────────┘
               ▼                             ▼
       ┌──────────────────┐          ┌──────────────────┐
       │ client-go        │          │ monitor 插件     │
       │ 基于 admin.conf  │          │ Prometheus/VM    │
       │ 已加密持有       │          │ 数据源 PromQL    │
       └────────┬─────────┘          └────────┬─────────┘
                ▼                             ▼
       ┌──────────────────┐          ┌──────────────────┐
       │ K8s apiserver    │          │ node_exporter /  │
       │ /metrics / CRD   │          │ kube-state-metric│
       └──────────────────┘          └──────────────────┘
```

**评审约束**：全程零 SSH，不设置节点执行通道；不新增、不修改集群本身的任何 label/annotation。etcd 备份目录检查取消，新增**控制面资源备份状态**检查（只读 velero Backup CRD；不代表 etcd snapshot 或恢复演练验证，不起新 Pod/进程）。
### 3.2 与现有代码的关系

不新建插件，**全部扩展 `plugins/kubernetes/service/inspection_service.go`**。原因：

- 数据模型（`ClusterInspection`、`InspectionResult`、`CheckItem`）已就绪；
- 异步执行 + 进度轮询 + Excel 导出 + 历史列表已就绪；
- 前端 `ClusterInspection.vue` 加 3 个 Tab 即可；
- monitor 插件里那套 `inspection_executor.go` 的占位实现（`disk_usage`/`certificate_expiry`）顺手补完，避免重复造轮子。

---

## 4. 数据模型变更

### 4.1 `InspectionOptions` 扩展

文件：`plugins/kubernetes/model/cluster_inspection.go`

```go
type InspectionOptions struct {
    // 现有 9 项保持不变
    CheckCluster   bool `json:"checkCluster"`
    CheckNodes     bool `json:"checkNodes"`
    CheckWorkloads bool `json:"checkWorkloads"`
    CheckNetwork   bool `json:"checkNetwork"`
    CheckStorage   bool `json:"checkStorage"`
    CheckSecurity  bool `json:"checkSecurity"`
    CheckConfig    bool `json:"checkConfig"`
    CheckCapacity  bool `json:"checkCapacity"`
    CheckEvents    bool `json:"checkEvents"`

    // 新增 3 项
    CheckCerts          bool     `json:"checkCerts"`          // 证书有效期
    CheckKeyNamespaces  bool     `json:"checkKeyNamespaces"`  // 关键命名空间组件
    CheckNodeOS         bool     `json:"checkNodeOS"`         // 节点 OS 层（PromQL）

    // 关键命名空间列表（用户可在前端配置）
    KeyNamespaces []string `json:"keyNamespaces"`  // 默认 ["monitoring","logging","velero","harbor","minio"]

    // 阈值（默认零值表示用代码内置默认）
    CertExpiryWarnDays    int     `json:"certExpiryWarnDays"`    // 默认 90
    CertExpiryErrorDays   int     `json:"certExpiryErrorDays"`   // 默认 30
    DiskUsageWarnPercent  float64 `json:"diskUsageWarnPercent"`  // 默认 85
    NodeLoadWarnRatio     float64 `json:"nodeLoadWarnRatio"`     // load5/cores 默认 0.7
    NodeTimeOffsetWarnSec float64 `json:"nodeTimeOffsetWarnSec"` // 默认 5
}
```

### 4.2 `InspectionResult` 扩展

文件：`plugins/kubernetes/model/inspection_result.go`

```go
type InspectionResult struct {
    // 现有字段...
    Score       int              `json:"score"`
    Summary     InspectionSummary `json:"summary"`
    ClusterInfo *ClusterInfoResult `json:"clusterInfo,omitempty"`
    NodeHealth  *NodeHealthResult  `json:"nodeHealth,omitempty"`
    Components  *ComponentsResult  `json:"components,omitempty"`
    Workloads   *WorkloadsResult   `json:"workloads,omitempty"`
    Network     *NetworkResult     `json:"network,omitempty"`
    Storage     *StorageResult     `json:"storage,omitempty"`
    Security    *SecurityResult    `json:"security,omitempty"`
    Config      *ConfigResult      `json:"config,omitempty"`
    Capacity    *CapacityResult    `json:"capacity,omitempty"`
    Events      *EventsResult      `json:"events,omitempty"`

    // 新增
    Certs         *CertsResult         `json:"certs,omitempty"`
    KeyNamespaces *KeyNamespacesResult `json:"keyNamespaces,omitempty"`
    NodeOS        *NodeOSResult        `json:"nodeOS,omitempty"`
}

// ---------- 新增结构 ----------

type CertsResult struct {
    Items []CheckItem  `json:"items"`    // 每张证书一行
    Certs []CertInfo   `json:"certs"`    // 详情
}

type CertInfo struct {
    Name      string    `json:"name"`      // 如 "apiserver-server"、"kubeconfig-client"
    Source    string    `json:"source"`    // "tls-handshake" / "kubeconfig" / "node-file"
    Subject   string    `json:"subject"`
    NotBefore time.Time `json:"notBefore"`
    NotAfter  time.Time `json:"notAfter"`
    DaysLeft  int       `json:"daysLeft"`
    Endpoint  string    `json:"endpoint,omitempty"`
}

type KeyNamespacesResult struct {
    Items     []CheckItem       `json:"items"`
    Workloads []WorkloadHealth  `json:"workloads"`
}

type WorkloadHealth struct {
    Namespace      string `json:"namespace"`
    Kind           string `json:"kind"`        // StatefulSet/Deployment/DaemonSet
    Name           string `json:"name"`
    ReadyReplicas  int32  `json:"readyReplicas"`
    DesiredReplicas int32 `json:"desiredReplicas"`
    HasAntiAffinity bool  `json:"hasAntiAffinity"`
    PVCUsage       []PVCUsage `json:"pvcUsage,omitempty"`
    AbnormalPods   []PodBrief   `json:"abnormalPods,omitempty"`
}

type NodeOSResult struct {
    Items []CheckItem    `json:"items"`
    Nodes []NodeOSMetric `json:"nodes"`
}

type NodeOSMetric struct {
    NodeName       string  `json:"nodeName"`
    DiskMaxPercent float64 `json:"diskMaxPercent"`   // 最大挂载点使用率
    DiskMaxMount   string  `json:"diskMaxMount"`
    Load5          float64 `json:"load5"`
    CPUCores       int     `json:"cpuCores"`
    LoadRatio      float64 `json:"loadRatio"`        // load5/cores
    SwapTotalMB    float64 `json:"swapTotalMB"`
    TimeOffsetSec  float64 `json:"timeOffsetSec"`    // 与 NTP 偏移
    MemUsedPercent float64 `json:"memUsedPercent"`
    DataSource     string  `json:"dataSource"`       // "prometheus:<ds-name>"
    Missing        bool    `json:"missing"`          // 该节点缺指标
}
```

---

## 5. 核心实现：三个新检查

### 5.1 `checkCerts` —— 证书有效期

**文件**：`plugins/kubernetes/service/inspection_certs.go`（新建）

**数据源与优先级**：

| 证书 | 获取方式 | 是否需 SSH |
|:-----|:---------|:-----------|
| apiserver server cert | `tls.Dial` 集群每个 endpoint（从 kubeconfig `clusters[].server` 取），读 `tls.ConnectionState.PeerCertificates[0]` | 否 |
| kubeconfig client cert | 平台已解密持有，`x509.ParseCertificate` 直接解析 | 否 |
| etcd server/peer cert | ❌ 节点文件系统 | 是（Phase 3 可选） |

**核心逻辑**：

```go
func (s *InspectionService) checkCerts(ctx context.Context, clusterID uint) *model.CertsResult {
    ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
    defer cancel()

    result := &model.CertsResult{}

    // 1. 集群 server cert（遍历 kubeconfig 中所有 endpoint）
    restCfg, _ := s.clusterService.GetRESTConfig(clusterID, 0)
    for _, endpoint := range extractEndpoints(restCfg) {
        cert := probeTLSCert(ctx, endpoint, restCfg.TLSClientConfig)
        result.Certs = append(result.Certs, cert)
    }

    // 2. kubeconfig client cert
    if cert := parseKubeconfigClientCert(restCfg); cert != nil {
        result.Certs = append(result.Certs, *cert)
    }

    // 3. 阈值判定 → CheckItem
    warnDays := s.opts.CertExpiryWarnDays  // 默认 90
    errDays  := s.opts.CertExpiryErrorDays // 默认 30
    for _, c := range result.Certs {
        item := model.CheckItem{
            Category: "证书",
            Name:     fmt.Sprintf("%s @ %s", c.Name, c.Endpoint),
            Value:    fmt.Sprintf("剩余 %d 天", c.DaysLeft),
            Expected: fmt.Sprintf("> %d 天", warnDays),
        }
        switch {
        case c.DaysLeft < errDays:
            item.Status = model.CheckStatusError
            item.Suggestion = "立即轮换证书（kubeadm certs renew all 或重新签发）"
        case c.DaysLeft < warnDays:
            item.Status = model.CheckStatusWarning
            item.Suggestion = "计划在本维护窗口内轮换"
        default:
            item.Status = model.CheckStatusSuccess
        }
        result.Items = append(result.Items, item)
    }
    return result
}
```

**失败隔离**：单 endpoint 探测失败（网络/握手错）仅记一条 `CheckStatusError`，不影响其他 endpoint。

### 5.2 `checkKeyNamespaces` —— 关键命名空间组件

**文件**：`plugins/kubernetes/service/inspection_keyns.go`（新建）

**用途**：原脚本中 `harbor.sh`/`minio.sh`/`es.sh`/`prometheus.sh`/`velero.sh` 五份 90% 重复代码的通用化。

**核心逻辑**：

```go
func (s *InspectionService) checkKeyNamespaces(ctx context.Context, clientset kubernetes.Interface) *model.KeyNamespacesResult {
    ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
    defer cancel()

    result := &model.KeyNamespacesResult{}
    for _, ns := range s.opts.KeyNamespaces {
        // 1. 命名空间存在性
        if _, err := clientset.CoreV1().Namespaces().Get(ctx, ns, metav1.GetOptions{}); err != nil {
            continue // 命名空间不存在则跳过（不同集群组件不同）
        }

        // 2. 该 ns 下所有 sts/deploy/ds 副本健康
        stsList, _ := clientset.AppsV1().StatefulSets(ns).List(ctx, metav1.ListOptions{})
        for _, sts := range stsList.Items {
            result.Workloads = append(result.Workloads, model.WorkloadHealth{
                Namespace: ns, Kind: "StatefulSet", Name: sts.Name,
                ReadyReplicas:   sts.Status.ReadyReplicas,
                DesiredReplicas: ptrInt32(sts.Spec.Replicas),
                HasAntiAffinity: hasPodAntiAffinity(sts.Spec.Template.Spec),
            })
        }
        // Deployment、DaemonSet 同理...

        // 3. 该 ns 下异常 pod（非 Running/Succeeded，或重启次数 > 100）
        pods, _ := clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
        for _, p := range pods.Items {
            if isAbnormalPod(p) || maxRestartCount(p) > 100 {
                // 加入 result.Workloads[].AbnormalPods
            }
        }

        // 4. PVC 使用率（通过 PromQL：kubelet_volume_stats_*）
        if s.promClient != nil {
            attachPVCUsage(ctx, s.promClient, ns, result)
        }
    }

    // 5. 生成 CheckItem
    for _, w := range result.Workloads {
        if w.ReadyReplicas < w.DesiredReplicas {
            result.Items = append(result.Items, model.CheckItem{
                Category: "关键组件",
                Name:     fmt.Sprintf("%s/%s", w.Namespace, w.Name),
                Status:   model.CheckStatusError,
                Value:    fmt.Sprintf("%d/%d", w.ReadyReplicas, w.DesiredReplicas),
                Expected: "全部 Ready",
            })
        }
        if w.Kind == "StatefulSet" && w.DesiredReplicas > 1 && !w.HasAntiAffinity {
            result.Items = append(result.Items, model.CheckItem{
                Category: "关键组件",
                Name:     fmt.Sprintf("%s/%s 反亲和", w.Namespace, w.Name),
                Status:   model.CheckStatusWarning,
                Suggestion: "多副本 StatefulSet 应配置 podAntiAffinity 防止单点",
            })
        }
    }
    return result
}
```

### 5.3 `checkNodeOS` —— 节点 OS 层

**文件**：`plugins/kubernetes/service/inspection_nodeos.go`（新建）

**数据源**：通过 monitor 插件的 Prometheus 数据源（`monitor.DataSource`，type=prometheus/victoriametrics），查询以下 PromQL：

| 指标 | PromQL | 检查含义 |
|:-----|:-------|:---------|
| 磁盘最大使用率 | `max by (instance) (1 - node_filesystem_avail_bytes{fstype=~"ext4\|xfs"} / node_filesystem_size_bytes{fstype=~"ext4\|xfs"})` | 任一挂载点 >85% 告警 |
| 5 分钟负载 | `node_load5` | 结合 CPU 核数算 ratio |
| CPU 核数 | `count by (instance) (node_cpu_seconds_total{mode="idle"})` | — |
| Swap 总量 | `node_memory_SwapTotal_bytes` | >0 即未关 swap |
| 内存使用率 | `1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes` | >85% 告警 |
| 时间偏移 | `abs(node_timex_offset_seconds)` | >5s 告警 |

**核心逻辑**：

```go
func (s *InspectionService) checkNodeOS(ctx context.Context, clusterID uint) *model.NodeOSResult {
    ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
    defer cancel()

    // 1. 找到该集群对应的 Prometheus 数据源
    ds := s.findDataSourceForCluster(clusterID)
    if ds == nil {
        return &model.NodeOSResult{
            Items: []model.CheckItem{{
                Category: "节点OS", Name: "数据源",
                Status: model.CheckStatusWarning,
                Detail: "未配置该集群的 Prometheus 数据源，跳过节点 OS 检查",
            }},
        }
    }

    // 2. 批量查询（一次 PromQL 拿所有节点）
    diskMap := promQueryMap(ctx, ds, diskMaxPromQL)
    loadMap := promQueryMap(ctx, ds, "node_load5")
    coresMap := promQueryMap(ctx, ds, "count by (instance) (node_cpu_seconds_total{mode=\"idle\"})")
    swapMap := promQueryMap(ctx, ds, "node_memory_SwapTotal_bytes")
    memMap := promQueryMap(ctx, ds, memUsedPromQL)
    offsetMap := promQueryMap(ctx, ds, "abs(node_timex_offset_seconds)")

    // 3. 聚合 + 判定
    result := &model.NodeOSResult{}
    allInstances := unionKeys(diskMap, loadMap, swapMap, memMap, offsetMap)
    for _, inst := range allInstances {
        node := model.NodeOSMetric{
            NodeName: inst, DataSource: ds.Name,
            DiskMaxPercent: diskMap[inst] * 100,
            Load5: loadMap[inst], CPUCores: int(coresMap[inst]),
            SwapTotalMB: swapMap[inst] / 1024 / 1024,
            TimeOffsetSec: offsetMap[inst],
            MemUsedPercent: memMap[inst] * 100,
        }
        node.LoadRatio = node.Load5 / float64(max(node.CPUCores, 1))

        if node.DiskMaxPercent > s.opts.DiskUsageWarnPercent {
            result.Items = append(result.Items, model.CheckItem{
                Category: "节点OS", Name: inst + " 磁盘",
                Status: model.CheckStatusWarning,
                Value: fmt.Sprintf("%.1f%%", node.DiskMaxPercent),
                Expected: "< 85%",
            })
        }
        // 其他阈值判定同理...
        result.Nodes = append(result.Nodes, node)
    }
    return result
}
```

**关键设计**：

- **不直接 import monitor 插件的包**（避免循环依赖），而是定义接口 `type MetricsQuerier interface { Query(ctx, dsID, promql string) (map[string]float64, error) }`，由 cmd/server 在组装时注入 monitor 插件的实现。
- **数据源 → 集群映射**：复用 monitor 插件已有的 `cluster-nodes` 接口的 instance 命名约定，或在 `k8s_clusters` 表加 `monitor_datasource_id` 外键（DDL 见 §7）。
- **失败处理**：单条 PromQL 失败仅该维度缺失，标 `Missing=true`，不影响其他维度。

---

## 6. 永不卡死：超时与并发模型

### 6.1 三层防护

```go
// 第 1 层：单个检查项
func (s *InspectionService) runOneCheck(ctx context.Context, name string, fn checkFunc) {
    ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
    defer cancel()
    defer func() {
        if r := recover(); r != nil {
            // panic 兜底，标记该项 ERROR，不影响其他
        }
    }()
    fn(ctx)
}

// 第 2 层：单集群巡检总时长
func (s *InspectionService) runInspection(ctx context.Context, id uint) {
    ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
    defer cancel()

    g, ctx := errgroup.WithContext(ctx)
    g.SetLimit(5) // 最多 5 个检查并发
    for _, check := range s.buildCheckList() {
        check := check
        g.Go(func() error {
            s.runOneCheck(ctx, check.Name, check.Fn)
            return nil // 永不返回 error，失败已写入 result
        })
    }
    _ = g.Wait()
}

// 第 3 层：client-go 调用本身
// restCfg.Timeout = 15 * time.Second  (cluster_service.go GetCachedClientset 注入)
// restCfg.Dial 自定义 dialer 带 timeout
```

### 6.2 与原 hc-baseCheck 对比

| 维度 | hc-baseCheck | OpsHub |
|:-----|:-------------|:-------|
| 节点异常线程 | ansible SSH 卡死整个 playbook | client-go 调用 15s 超时，errgroup 隔离 |
| 单个组件假死 | 后续检查全部无法执行 | 单项标 ERROR，其他继续 |
| 总耗时 | 不可控（可能数小时） | 硬上限 5 分钟 |
| 失败可见性 | 文本日志中难以发现 | `CheckItem.Status=error` + 前端红色高亮 |

---

## 7. 数据库变更

在 `k8s_clusters` 表加两列。**评审约束：不新增、不修改集群本身的任何 label/annotation，数据源关联只走数据库字段。**

```sql
ALTER TABLE k8s_clusters
  ADD COLUMN monitor_datasource_id BIGINT NULL COMMENT '关联 monitor.DataSource.ID，用于 checkNodeOS',
  ADD COLUMN inspection_config JSON NULL COMMENT '集群级巡检配置：keyNamespaces、各项阈值，仅 admin 可维护';
```

GORM 模型对应：

```go
// plugins/kubernetes/model/cluster.go
type Cluster struct {
    // 现有字段...
    MonitorDatasourceID *uint   `gorm:"column:monitor_datasource_id" json:"monitorDatasourceId,omitempty"`
    InspectionConfig    *string `gorm:"column:inspection_config;type:json" json:"inspectionConfig,omitempty"`
}
```

其他表无需变更（`InspectionResult` 是 JSON 字段，新分区直接写入）。

`inspection_config` 示例：

```json
{
  "keyNamespaces": ["monitoring", "logging", "velero", "harbor", "minio"],
  "certExpiryWarnDays": 90,
  "certExpiryErrorDays": 30,
  "diskUsageWarnPercent": 85,
  "nodeLoadWarnRatio": 0.7,
  "nodeTimeOffsetWarnSec": 5
}
```

**配置优先级**：`POST /inspection/start` 请求中的 options > 集群 `inspection_config` > 代码内置默认值。集群级配置的读写接口仅向 admin 开放。

---

## 8. API 变更

复用现有路由（`plugins/kubernetes/server/router.go:317-325`），**无新增端点**。仅：

- `POST /inspection/start` 请求体扩展 `options` 字段（见 §4.1）。
- `GET /inspection/result/:id` 响应体自动包含新分区（`certs`/`keyNamespaces`/`nodeOS`）。
- `GET /inspection/export/:id` Excel 新增 3 个 sheet（见 §9）。

---

## 9. 前端变更

**文件**：`web/src/views/kubernetes/ClusterInspection.vue`

1. **开始巡检对话框**：新增 3 个开关 + 关键命名空间多选（默认 `["monitoring","logging","velero"]`）+ 阈值输入。
2. **结果展示**：新增 3 个 Tab：
   - **证书**：表格（证书名/endpoint/剩余天数/状态），剩余 <30 天红色高亮；
   - **关键命名空间**：按命名空间分组的折叠面板，每组列出 sts/ds/deploy 副本状态；
   - **节点 OS**：表格（节点/磁盘%/负载/核数/swap/内存/时间偏移），异常字段红色。
3. **导出按钮**：`exportExcel` 自动包含新 sheet。

---

## 10. 实施分阶段

| 阶段 | 交付物 | 依赖 |
|:-----|:-------|:-----|
| **P0** | `InspectionOptions`/`InspectionResult` 模型扩展 + 前端开关/Tab 占位 | 无 |
| **P1** | `checkCerts` 实现 + 测试（server cert + kubeconfig client cert） | P0 |
| **P1** | `checkKeyNamespaces` 实现 + 测试 | P0 |
| **P2** | `checkNodeOS` 实现 + monitor 数据源关联（DDL + 接口） | P0、monitor 插件 PromQL 接口 |
| **P2** | 强化 `checkComponents`：容器级状态（CrashLoopBackOff/OOMKilled）+ 24h 日志 error 采样 + stale token | 无 |
| **P2** | 填掉 monitor 插件 `inspection_executor.go` 中 `disk_usage`/`certificate_expiry` 占位实现 | P1 |
| **P2** | 控制面资源备份状态检查（只读 velero Backup CRD：存在备份、最新备份 Phase=Completed、备份时效；报告中标注不代表 etcd snapshot/恢复演练） | P1 |
| **P2** | 集群级 `inspection_config` 读写 API（仅 admin）+ 前端配置面板 | P0 |

**里程碑对齐**：

- P0+P1 完成 = 核心组件 + 集群检查 90% 覆盖，可上线试用；
- P2 完成 = 与原 hc-baseCheck 保留项等价，**全程零 SSH**。

---

## 11. 与原方案的取舍说明

| 原检查项 | 决策 | 理由 |
|:---------|:-----|:-----|
| etcd 备份目录/cron | 删除节点检查，改为“控制面资源备份状态”（velero CRD，只读） | 评审结论：接受资源级备份可见性检查，取消节点 SSH；非 etcd snapshot 等价替代 |
| kubelet 配置/独立挂盘 | 删除 | 节点 FS，主链路零 SSH |
| 证书 100 年标准 | 改为剩余天数阈值 | 安全最佳实践 |
| `kubectl get cs` | 删除 | 1.19+ 已废弃，改用 pods API |
| `sleep 30` 采样 stale token | 改为读 `/metrics` 当前值 | 无意义等待 |
| `caas/` 观云台 | 通用化为 `checkKeyNamespaces` | 业务特化 → 通用能力 |
| `network/` 侵入式连通性 | 删除 | monitor 拨测已覆盖 |
| `keepalived`/`haproxy` | 删除 | 非 K8s 核心组件 |

---

## 12. 测试策略

| 类型 | 覆盖点 |
|:-----|:-------|
| 单元测试 | `checkCerts` 阈值判定、`checkKeyNamespaces` 副本/反亲和判定、`checkNodeOS` PromQL 结果聚合 |
| 集成测试 | 用 `envtest`（controller-runtime）起一个真实 apiserver，跑 `checkCerts` 与 `checkKeyNamespaces` 全链路 |
| 超时测试 | 注入一个永不返回的 fake clientset，验证 `runOneCheck` 30s 后正确标 ERROR 且不影响其他检查 |
| 多集群 | 同时巡检 2 个集群，一个集群 apiserver 不可达，验证另一个集群正常出报告 |

---

## 13. 回滚方案

- 所有改动均在 `inspection_service.go` 及新增文件中，不动现有 9 项检查逻辑；
- 若新版本异常，回滚到 `c580045` 即可，无需回滚 DB（`monitor_datasource_id` 字段加列不影响旧代码读取）；
- 前端新 Tab 用 `v-if="result.certs"` 渲染，旧数据（无新分区）自动隐藏。

---

## 14. 评审结论（v1.1 已确认）

1. **数据源关联**：采用 `k8s_clusters.monitor_datasource_id` 数据库字段关联 monitor 数据源。**不新增、不修改集群本身的任何 label/annotation**。
2. **etcd 备份**：原节点备份目录/cron 检查取消，改为**控制面资源备份状态**检查：只读 velero Backup CRD，检查是否存在备份、最新备份 `Phase=Completed`、备份时效。不产生新 Pod/进程，不主动触发备份。**注意：velero 资源备份不等同 etcd snapshot**，报告中须明确标注“不代表 etcd snapshot 或恢复演练验证”。**取消 P3 节点 SSH 通道**，本方案全程零 SSH。
3. **关键命名空间与阈值**：做成**集群级配置**（`k8s_clusters.inspection_config`），各集群可按自身标准部署形态维护；配置读写**仅 admin 开放**。
4. **数据来源**：优先复用平台已持有的 **admin.conf（kubeconfig）** 可获取的数据进行优化——client-go 全量资源查询、apiserver `/metrics`、`rest.Config` 中的 server endpoint 与客户端证书（直接 `x509` 解析有效期），无需登录任何节点。

---

**按 §10 分阶段实施，全程零 SSH、不动集群 label。**