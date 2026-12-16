// Copyright (c) 2026 DYCloud J.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy of
// this software and associated documentation files (the "Software"), to deal in
// the Software without restriction, including without limitation the rights to
// use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
// the Software, and to permit persons to whom the Software is furnished to do so,
// subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
// FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
// COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
// IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
// CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

package model

import (
	"strings"
	"time"
)

// InspectionResult 巡检结果
type InspectionResult struct {
	ClusterID   uint64            `json:"clusterId"`
	ClusterName string            `json:"clusterName"`
	Score       int               `json:"score"`
	Summary     InspectionSummary `json:"summary"`
	ClusterInfo ClusterInfoResult `json:"clusterInfo"`
	NodeHealth  NodeHealthResult  `json:"nodeHealth"`
	Components  ComponentsResult  `json:"components"`
	Workloads   WorkloadsResult   `json:"workloads"`
	Network     NetworkResult     `json:"network"`
	Storage     StorageResult     `json:"storage"`
	Security    SecurityResult    `json:"security"`
	Config      ConfigResult      `json:"config"`
	Capacity    CapacityResult    `json:"capacity"`
	Events      EventsResult      `json:"events"`

	// hc-baseCheck 集成新增分区（指针 + omitempty，旧报告数据兼容）
	Certs         *CertsResult         `json:"certs,omitempty"`
	KeyNamespaces *KeyNamespacesResult `json:"keyNamespaces,omitempty"`
	NodeOS        *NodeOSResult        `json:"nodeOS,omitempty"`
	Middleware    *MiddlewareResult    `json:"middleware,omitempty"`
	HarmonyCloud  *HarmonyCloudResult  `json:"harmonyCloud,omitempty"`
}

// InspectionSummary 巡检摘要
type InspectionSummary struct {
	TotalChecks   int `json:"totalChecks"`
	PassedChecks  int `json:"passedChecks"`
	WarningChecks int `json:"warningChecks"`
	FailedChecks  int `json:"failedChecks"`
	Duration      int `json:"duration"` // 秒
}

const (
	CheckSeverityCritical = "critical"
	CheckSeverityMajor    = "major"
	CheckSeverityMinor    = "minor"
)

// CheckItem 检查项。Severity 表示检查项重要级别，与执行状态及评分无关。
type CheckItem struct {
	Category    string        `json:"category"`   // 类别
	Name        string        `json:"name"`       // 检查项名称
	Severity    string        `json:"severity"`   // critical/major/minor
	Status      string        `json:"status"`     // success/warning/error
	Value       string        `json:"value"`      // 检查值
	Expected    string        `json:"expected"`   // 期望值
	Detail      string        `json:"detail"`     // 详细信息
	Suggestion  string        `json:"suggestion"` // 优化建议
	Targets     []CheckTarget `json:"targets,omitempty"`
	TargetTotal int           `json:"targetTotal,omitempty"`
}

// CheckTarget 是可直接定位异常资源的白名单身份，不包含原始对象或敏感字段。
type CheckTarget struct {
	Kind      string `json:"kind,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name,omitempty"`
	Node      string `json:"node,omitempty"`
	Container string `json:"container,omitempty"`
	Path      string `json:"path,omitempty"`
}

func (t CheckTarget) String() string {
	parts := make([]string, 0, 4)
	kind := strings.TrimSpace(t.Kind)
	identity := strings.TrimSpace(t.Name)
	if t.Namespace != "" {
		identity = strings.TrimSpace(t.Namespace + "/" + identity)
	}
	if kind != "" || identity != "" {
		parts = append(parts, strings.TrimSpace(kind+" "+identity))
	}
	if t.Node != "" && !(strings.EqualFold(t.Kind, "Node") && t.Name == t.Node) {
		parts = append(parts, "Node "+t.Node)
	}
	if t.Container != "" {
		parts = append(parts, "Container "+t.Container)
	}
	if t.Path != "" {
		parts = append(parts, "Path "+t.Path)
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " · ")
}

func FormatCheckTargets(targets []CheckTarget) string {
	if len(targets) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(targets))
	for _, target := range targets {
		parts = append(parts, target.String())
	}
	return strings.Join(parts, "；")
}

// ClusterInfoResult 集群信息检查结果
type ClusterInfoResult struct {
	Version         string      `json:"version"`
	Platform        string      `json:"platform"`
	GitVersion      string      `json:"gitVersion"`
	GoVersion       string      `json:"goVersion"`
	BuildDate       string      `json:"buildDate"`
	ConnectionState string      `json:"connectionState"` // connected/failed
	ConnectionDelay int64       `json:"connectionDelay"` // 连接延迟(毫秒)
	Items           []CheckItem `json:"items"`
}

// NodeHealthResult 节点健康检查结果
type NodeHealthResult struct {
	TotalNodes      int            `json:"totalNodes"`
	ReadyNodes      int            `json:"readyNodes"`
	NotReadyNodes   int            `json:"notReadyNodes"`
	PressureNodes   int            `json:"pressureNodes"` // 有资源压力的节点数
	TaintedNodes    int            `json:"taintedNodes"`  // 有污点的节点数
	NodeUtilization []NodeResource `json:"nodeUtilization"`
	Items           []CheckItem    `json:"items"`
}

// NodeResource 节点资源使用情况
type NodeResource struct {
	Name                 string  `json:"name"`
	CPUCapacity          string  `json:"cpuCapacity"`
	CPUUsed              string  `json:"cpuUsed"`
	CPUUsagePercent      float64 `json:"cpuUsagePercent"`
	CPUUsageCollected    bool    `json:"cpuUsageCollected"`
	MemoryCapacity       string  `json:"memoryCapacity"`
	MemoryUsed           string  `json:"memoryUsed"`
	MemoryPercent        float64 `json:"memoryPercent"`
	MemoryUsageCollected bool    `json:"memoryUsageCollected"`
	DiskMaxPercent       float64 `json:"diskMaxPercent"`
	DiskMaxMount         string  `json:"diskMaxMount"`
	DiskUsageCollected   bool    `json:"diskUsageCollected"`
	PodCount             int     `json:"podCount"`
	PodCapacity          int     `json:"podCapacity"`
	Status               string  `json:"status"` // Ready/NotReady
}

// ComponentsResult 组件检查结果
type ComponentsResult struct {
	ControlPlane []ComponentStatus `json:"controlPlane"`
	Addons       []ComponentStatus `json:"addons"`
	Items        []CheckItem       `json:"items"`
}

// ComponentStatus 组件状态
type ComponentStatus struct {
	Name      string `json:"name"`
	PodName   string `json:"podName"`
	NodeName  string `json:"nodeName"`
	Namespace string `json:"namespace"`
	Status    string `json:"status"` // Healthy/Unhealthy
	Ready     string `json:"ready"`
	Restarts  int    `json:"restarts"`
	Age       string `json:"age"`
}

// WorkloadsResult 工作负载检查结果
type WorkloadsResult struct {
	TotalDeployments    int            `json:"totalDeployments"`
	HealthyDeployments  int            `json:"healthyDeployments"`
	TotalDaemonSets     int            `json:"totalDaemonSets"`
	HealthyDaemonSets   int            `json:"healthyDaemonSets"`
	TotalStatefulSets   int            `json:"totalStatefulSets"`
	HealthyStatefulSets int            `json:"healthyStatefulSets"`
	TotalPods           int            `json:"totalPods"`
	RunningPods         int            `json:"runningPods"`
	PendingPods         int            `json:"pendingPods"`
	FailedPods          int            `json:"failedPods"`
	HighRestartPods     int            `json:"highRestartPods"` // 重启次数>5的Pod数
	ImagePullErrors     int            `json:"imagePullErrors"` // 镜像拉取错误数
	PodsByPhase         map[string]int `json:"podsByPhase"`
	Items               []CheckItem    `json:"items"`
	UnhealthyWorkloads  []WorkloadInfo `json:"unhealthyWorkloads"`
}

// WorkloadInfo 工作负载信息
type WorkloadInfo struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Ready     string `json:"ready"`
	Status    string `json:"status"`
	Reason    string `json:"reason"`
}

// NetworkResult 网络检查结果
type NetworkResult struct {
	TotalServices        int         `json:"totalServices"`
	ClusterIPServices    int         `json:"clusterIPServices"`
	NodePortServices     int         `json:"nodePortServices"`
	LoadBalancerServices int         `json:"loadBalancerServices"`
	NoEndpointServices   int         `json:"noEndpointServices"`
	TotalIngresses       int         `json:"totalIngresses"`
	NetworkPolicies      int         `json:"networkPolicies"`
	Items                []CheckItem `json:"items"`
}

// StorageResult 存储检查结果
type StorageResult struct {
	TotalPVs       int         `json:"totalPVs"`
	AvailablePVs   int         `json:"availablePVs"`
	BoundPVs       int         `json:"boundPVs"`
	ReleasedPVs    int         `json:"releasedPVs"`
	FailedPVs      int         `json:"failedPVs"`
	TotalPVCs      int         `json:"totalPVCs"`
	BoundPVCs      int         `json:"boundPVCs"`
	PendingPVCs    int         `json:"pendingPVCs"`
	StorageClasses int         `json:"storageClasses"`
	DefaultSC      string      `json:"defaultSC"` // 默认StorageClass名称
	Items          []CheckItem `json:"items"`
}

// SecurityResult 安全检查结果
type SecurityResult struct {
	ServiceAccounts      int         `json:"serviceAccounts"`
	Roles                int         `json:"roles"`
	ClusterRoles         int         `json:"clusterRoles"`
	RoleBindings         int         `json:"roleBindings"`
	ClusterRoleBindings  int         `json:"clusterRoleBindings"`
	PrivilegedPods       int         `json:"privilegedPods"`       // 特权Pod数
	PrivilegedContainers int         `json:"privilegedContainers"` // 特权容器数
	HostNetworkPods      int         `json:"hostNetworkPods"`      // 使用hostNetwork的Pod数
	RootUserContainers   int         `json:"rootUserContainers"`   // 以root用户运行的容器数
	ClusterAdminBindings int         `json:"clusterAdminBindings"` // cluster-admin绑定数
	Items                []CheckItem `json:"items"`
}

// ConfigResult 配置检查结果
type ConfigResult struct {
	TotalConfigMaps    int         `json:"totalConfigMaps"`
	TotalSecrets       int         `json:"totalSecrets"`
	NamespaceCount     int         `json:"namespaceCount"`
	ResourceQuotaCount int         `json:"resourceQuotaCount"`
	LimitRangeCount    int         `json:"limitRangeCount"`
	NoRequestLimitPods int         `json:"noRequestLimitPods"` // 未设置资源限制的Pod数
	Items              []CheckItem `json:"items"`
}

// CapacityResult 容量检查结果
type CapacityResult struct {
	TotalCPU              string      `json:"totalCPU"`              // 总CPU
	AllocatedCPU          string      `json:"allocatedCPU"`          // 已分配CPU
	CPUAllocatePercent    float64     `json:"cpuAllocatePercent"`    // CPU分配比例
	TotalMemory           string      `json:"totalMemory"`           // 总内存
	AllocatedMemory       string      `json:"allocatedMemory"`       // 已分配内存
	MemoryAllocatePercent float64     `json:"memoryAllocatePercent"` // 内存分配比例
	TotalPodCapacity      int         `json:"totalPodCapacity"`      // 总Pod容量
	CurrentPodCount       int         `json:"currentPodCount"`       // 当前Pod数
	PodDensityPercent     float64     `json:"podDensityPercent"`     // Pod密度
	Items                 []CheckItem `json:"items"`
}

// EventsResult 事件检查结果
type EventsResult struct {
	WarningEvents  int         `json:"warningEvents"`
	ErrorEvents    int         `json:"errorEvents"`
	RecentEvents   []EventInfo `json:"recentEvents"`
	HighFreqEvents []EventInfo `json:"highFreqEvents"` // 高频事件
	Items          []CheckItem `json:"items"`
}

// EventInfo 事件信息
type EventInfo struct {
	Type      string `json:"type"`
	Reason    string `json:"reason"`
	Message   string `json:"message"`
	Object    string `json:"object"`
	Namespace string `json:"namespace"`
	Count     int    `json:"count"`
	LastSeen  string `json:"lastSeen"`
}

// StartInspectionRequest 开始巡检请求
type StartInspectionRequest struct {
	ClusterIDs []uint64          `json:"clusterIds"`
	Options    InspectionOptions `json:"options"`
	UserID     uint64            `json:"userId"`
}

// InspectionOptions 巡检选项
type InspectionOptions struct {
	CheckCluster   bool `json:"checkCluster"`
	CheckNodes     bool `json:"checkNodes"`
	CheckWorkloads bool `json:"checkWorkloads"`
	CheckNetwork   bool `json:"checkNetwork"`
	CheckStorage   bool `json:"checkStorage"`
	CheckSecurity  bool `json:"checkSecurity"`
	CheckConfig    bool `json:"checkConfig"`
	CheckCapacity  bool `json:"checkCapacity"`
	CheckEvents    bool `json:"checkEvents"`

	// hc-baseCheck 集成新增开关
	CheckCerts         bool `json:"checkCerts"`         // 证书有效期
	CheckKeyNamespaces bool `json:"checkKeyNamespaces"` // 关键命名空间组件
	CheckNodeOS        bool `json:"checkNodeOS"`        // 节点 OS 层（PromQL）
	CheckMiddleware    bool `json:"checkMiddleware"`    // 中间件 Operator CRD 巡检
	CheckHarmonyCloud  bool `json:"checkHarmonyCloud"`  // HarmonyCloud 管控平台专项巡检
}

// ClusterInspectionConfig 集群级巡检配置（存于 k8s_clusters.inspection_config，仅 admin 可维护）
type ClusterInspectionConfig struct {
	CapacityMode            string   `json:"capacityMode,omitempty"` // on/off，默认按集群名和别名识别
	KeyNamespaces           []string `json:"keyNamespaces"`
	MiddlewareNamespaces    []string `json:"middlewareNamespaces"` // 中间件巡检限定命名空间，空=全部
	MiddlewareTypes         []string `json:"middlewareTypes"`      // 限定中间件类型，空=全部 10 类
	CertExpiryWarnDays      int      `json:"certExpiryWarnDays"`
	CertExpiryErrorDays     int      `json:"certExpiryErrorDays"`
	DiskUsageWarnPercent    float64  `json:"diskUsageWarnPercent"`
	NodeLoadWarnRatio       float64  `json:"nodeLoadWarnRatio"`
	NodeTimeOffsetWarnSec   float64  `json:"nodeTimeOffsetWarnSec"`
	CPUUsageWarnPercent     float64  `json:"cpuUsageWarnPercent"`
	CPUUsageErrorPercent    float64  `json:"cpuUsageErrorPercent"`
	MemoryUsageWarnPercent  float64  `json:"memoryUsageWarnPercent"`
	MemoryUsageErrorPercent float64  `json:"memoryUsageErrorPercent"`
	BackupMaxAgeHours       int      `json:"backupMaxAgeHours"`
}

// WithDefaults 填充默认值
func (c ClusterInspectionConfig) WithDefaults() ClusterInspectionConfig {
	if len(c.KeyNamespaces) == 0 {
		c.KeyNamespaces = []string{"monitoring", "logging", "velero"}
	}
	if c.CertExpiryWarnDays <= 0 {
		c.CertExpiryWarnDays = 90
	}
	if c.CertExpiryErrorDays <= 0 {
		c.CertExpiryErrorDays = 30
	}
	if c.DiskUsageWarnPercent <= 0 {
		c.DiskUsageWarnPercent = 85
	}
	if c.NodeLoadWarnRatio <= 0 {
		c.NodeLoadWarnRatio = 0.7
	}
	if c.NodeTimeOffsetWarnSec <= 0 {
		c.NodeTimeOffsetWarnSec = 5
	}
	if c.CPUUsageWarnPercent <= 0 {
		c.CPUUsageWarnPercent = 75
	}
	if c.CPUUsageErrorPercent <= 0 {
		c.CPUUsageErrorPercent = 85
	}
	if c.MemoryUsageWarnPercent <= 0 {
		c.MemoryUsageWarnPercent = 75
	}
	if c.MemoryUsageErrorPercent <= 0 {
		c.MemoryUsageErrorPercent = 85
	}
	if c.BackupMaxAgeHours <= 0 {
		c.BackupMaxAgeHours = 24
	}
	return c
}

// InspectionProgress 巡检进度
type InspectionProgress struct {
	InspectionID      uint64 `json:"inspectionId"`
	Status            string `json:"status"`
	Progress          int    `json:"progress"` // 0-100
	CurrentStep       string `json:"currentStep"`
	CompletedClusters int    `json:"completedClusters"`
	TotalClusters     int    `json:"totalClusters"`
}

// BatchInspectionProgress 批量巡检进度
// 只包含状态摘要，不返回可能较大的 ReportData。
type BatchInspectionProgress struct {
	Total     int                           `json:"total"`
	Pending   int                           `json:"pending"`
	Running   int                           `json:"running"`
	Completed int                           `json:"completed"`
	Failed    int                           `json:"failed"`
	Progress  int                           `json:"progress"`
	Items     []BatchInspectionProgressItem `json:"items"`
}

// BatchInspectionProgressItem 单集群巡检进度摘要
type BatchInspectionProgressItem struct {
	InspectionID uint64 `json:"inspectionId"`
	ClusterID    uint64 `json:"clusterId"`
	ClusterName  string `json:"clusterName"`
	Status       string `json:"status"`
	Score        int    `json:"score"`
	Duration     int    `json:"duration"`
}

// InspectionHistoryItem 巡检历史记录项
type InspectionHistoryItem struct {
	ID           uint64     `json:"id"`
	ClusterID    uint64     `json:"clusterId"`
	ClusterName  string     `json:"clusterName"`
	Score        int        `json:"score"`
	Status       string     `json:"status"`
	CheckCount   int        `json:"checkCount"`
	PassCount    int        `json:"passCount"`
	WarningCount int        `json:"warningCount"`
	FailCount    int        `json:"failCount"`
	Duration     int        `json:"duration"`
	StartTime    string     `json:"startTime"`
	EndTime      string     `json:"endTime"`
	CreatedAt    string     `json:"createdAt"`
	Source       string     `json:"source"`
	ScheduleID   *uint64    `json:"scheduleId,omitempty"`
	ScheduleName string     `json:"scheduleName,omitempty"`
	ScheduledFor *time.Time `json:"scheduledFor,omitempty"`
}

// HarmonyCloudResult 管控平台专项巡检结果。
// Resources 仅保存白名单标量摘要，评分只使用 Items 中的维度聚合结果。
type HarmonyCloudResult struct {
	Items     []CheckItem            `json:"items"`
	Resources []HarmonyCloudResource `json:"resources"`
}

// HarmonyCloudResource 管控资源白名单摘要，不包含原始 Object/status/annotations/凭据。
type HarmonyCloudResource struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
	Phase     string `json:"phase,omitempty"`
	Ready     string `json:"ready,omitempty"`
	Status    string `json:"status"`
	Detail    string `json:"detail,omitempty"`
}

// ---------- hc-baseCheck 集成新增结构 ----------

// CertsResult 证书有效期检查结果
type CertsResult struct {
	Items []CheckItem `json:"items"`
	Certs []CertInfo  `json:"certs"`
}

// CertInfo 证书信息
type CertInfo struct {
	Name     string    `json:"name"`
	Source   string    `json:"source"`
	Subject  string    `json:"subject"`
	Issuer   string    `json:"issuer"`
	NotAfter time.Time `json:"notAfter"`
	DaysLeft int       `json:"daysLeft"`
	Endpoint string    `json:"endpoint,omitempty"`
}

// KeyNamespacesResult 关键命名空间组件检查结果
type KeyNamespacesResult struct {
	Items     []CheckItem      `json:"items"`
	Workloads []WorkloadHealth `json:"workloads"`
	Backups   []BackupStatus   `json:"backups"`
}

// WorkloadHealth 工作负载健康
type WorkloadHealth struct {
	Namespace       string     `json:"namespace"`
	Kind            string     `json:"kind"`
	Name            string     `json:"name"`
	ReadyReplicas   int32      `json:"readyReplicas"`
	DesiredReplicas int32      `json:"desiredReplicas"`
	HasAntiAffinity bool       `json:"hasAntiAffinity"`
	AbnormalPods    []PodBrief `json:"abnormalPods,omitempty"`
}

// PodBrief 异常 Pod 摘要
type PodBrief struct {
	Name          string `json:"name"`
	Phase         string `json:"phase"`
	Reason        string `json:"reason"`
	Restarts      int32  `json:"restarts"`
	NodeName      string `json:"nodeName,omitempty"`
	ContainerName string `json:"containerName,omitempty"`
}

// BackupStatus 控制面资源备份状态（只读 velero Backup CRD；不代表 etcd snapshot 或恢复演练验证）
type BackupStatus struct {
	Name       string `json:"name"`
	Namespace  string `json:"namespace"`
	Phase      string `json:"phase"`
	Completion string `json:"completion,omitempty"`
	Expiration string `json:"expiration,omitempty"`
	AgeHours   int    `json:"ageHours"`
}

// NodeOSResult 节点 OS 层检查结果（P2 经 monitor 数据源 PromQL）
type NodeOSResult struct {
	Items []CheckItem    `json:"items"`
	Nodes []NodeOSMetric `json:"nodes"`
	Note  string         `json:"note,omitempty"`
}

// NodeOSMetric 节点 OS 指标
type NodeOSMetric struct {
	NodeName             string  `json:"nodeName"`
	DiskMaxPercent       float64 `json:"diskMaxPercent"`
	DiskMaxMount         string  `json:"diskMaxMount"`
	DiskUsageCollected   bool    `json:"diskUsageCollected"`
	Load5                float64 `json:"load5"`
	CPUCores             int     `json:"cpuCores"`
	CPUUsedCores         float64 `json:"cpuUsedCores"`
	CPUUsedCollected     bool    `json:"cpuUsedCollected"`
	CPUUsagePercent      float64 `json:"cpuUsagePercent"`
	CPUUsageCollected    bool    `json:"cpuUsageCollected"`
	LoadRatio            float64 `json:"loadRatio"`
	SwapTotalMB          float64 `json:"swapTotalMB"`
	TimeOffsetSec        float64 `json:"timeOffsetSec"`
	MemUsedPercent       float64 `json:"memUsedPercent"`
	MemoryUsed           string  `json:"memoryUsed"`
	MemoryTotal          string  `json:"memoryTotal"`
	MemoryUsageCollected bool    `json:"memoryUsageCollected"`
	Missing              bool    `json:"missing"`
}
