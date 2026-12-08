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

package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	batchv1 "k8s.io/api/batch/v1"
	"k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/metrics/pkg/apis/metrics/v1beta1"
	"sigs.k8s.io/yaml"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
)

// ResourceHandler Kubernetes资源处理器
type ResourceHandler struct {
	clusterService *service.ClusterService
	db             *gorm.DB
}

// NewResourceHandler 创建资源处理器
func NewResourceHandler(clusterService *service.ClusterService, db *gorm.DB) *ResourceHandler {
	return &ResourceHandler{
		clusterService: clusterService,
		db:             db,
	}
}

// JwtClaims JWT声明结构
type JwtClaims struct {
	UserID   uint   `json:"user_id"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// verifyTokenAndGetUserID 验证JWT token并返回用户ID
func (h *ResourceHandler) verifyTokenAndGetUserID(tokenString string) (uint, error) {
	// 从环境变量获取JWT密钥
	secretKey := os.Getenv("OPSHUB_SERVER_JWT_SECRET")
	if secretKey == "" {
		secretKey = "your-secret-key-change-in-production" // 默认值
	}

	token, err := jwt.ParseWithClaims(tokenString, &JwtClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secretKey), nil
	})

	if err != nil {
		return 0, fmt.Errorf("token解析失败: %w", err)
	}

	if claims, ok := token.Claims.(*JwtClaims); ok && token.Valid {
		return claims.UserID, nil
	}

	return 0, errors.New("invalid token")
}

// handleGetClientsetError 处理 GetClientsetForUser 的错误
// 返回 true 表示错误已处理（发送了响应），调用者应该 return
// 返回 false 表示不是凭据错误，需要继续处理
func (h *ResourceHandler) handleGetClientsetError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}

	// 检查是否是"用户尚未申请凭据"错误
	if strings.Contains(err.Error(), "尚未申请") || strings.Contains(err.Error(), "凭据") {
		c.JSON(http.StatusForbidden, gin.H{
			"code":    403,
			"message": "您尚未申请该集群的访问凭据，请在集群管理页面申请 kubeconfig 后再访问",
		})
		return true
	}
	return false
}

// NodeInfo 节点信息
type NodeInfo struct {
	Name             string            `json:"name"`
	Status           string            `json:"status"`
	Roles            string            `json:"roles"`
	Age              string            `json:"age"`
	Version          string            `json:"version"`
	InternalIP       string            `json:"internalIP"`
	ExternalIP       string            `json:"externalIP,omitempty"`
	OSImage          string            `json:"osImage"`
	KernelVersion    string            `json:"kernelVersion"`
	ContainerRuntime string            `json:"containerRuntime"`
	Labels           map[string]string `json:"labels"`
	Annotations      map[string]string `json:"annotations"`
	// 新增字段
	CPUCapacity    string          `json:"cpuCapacity"`    // CPU容量
	MemoryCapacity string          `json:"memoryCapacity"` // 内存容量
	CPUUsed        int64           `json:"cpuUsed"`        // CPU使用量（毫核）
	MemoryUsed     int64           `json:"memoryUsed"`     // 内存使用量（字节）
	PodCount       int             `json:"podCount"`       // Pod数量
	PodCapacity    int             `json:"podCapacity"`    // Pod容量
	Schedulable    bool            `json:"schedulable"`    // 是否可调度
	TaintCount     int             `json:"taintCount"`     // 污点数量
	Taints         []TaintInfo     `json:"taints"`         // 污点详情
	PodCIDR        string          `json:"podCIDR"`        // Pod CIDR
	ProviderID     string          `json:"providerID"`     // Provider ID
	Conditions     []NodeCondition `json:"conditions"`     // 节点条件
	ClusterID      uint            `json:"clusterId,omitempty"`
	ClusterName    string          `json:"clusterName,omitempty"`
	ClusterAlias   string          `json:"clusterAlias,omitempty"`
	CPUPercent     float64         `json:"cpuPercent"`     // CPU使用率(0-100)
	MemoryPercent  float64         `json:"memoryPercent"`  // 内存使用率(0-100)
	AlertLevel     string          `json:"alertLevel"`     // 告警评级: normal / warning / critical
}

// TaintInfo 污点信息
type TaintInfo struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Effect string `json:"effect"`
}

// NodeCondition 节点条件
type NodeCondition struct {
	Type               string `json:"type"`
	Status             string `json:"status"`
	LastHeartbeatTime  string `json:"lastHeartbeatTime"`
	LastTransitionTime string `json:"lastTransitionTime"`
	Reason             string `json:"reason"`
	Message            string `json:"message"`
}

// PodInfo Pod信息
type PodInfo struct {
	Name       string            `json:"name"`
	Namespace  string            `json:"namespace"`
	Ready      string            `json:"ready"`
	Status     string            `json:"status"`
	Phase      string            `json:"phase"`
	Restarts   int32             `json:"restarts"`
	Age        string            `json:"age"`
	IP         string            `json:"ip"`
	Node       string            `json:"node"`
	Labels     map[string]string `json:"labels"`
	Containers []ContainerInfo   `json:"containers"`
}

// ContainerInfo 容器信息
type ContainerInfo struct {
	Name string `json:"name"`
}

// NamespaceInfo 命名空间信息
type NamespaceInfo struct {
	Name   string            `json:"name"`
	Status string            `json:"status"`
	Age    string            `json:"age"`
	Labels map[string]string `json:"labels"`
}

// DeploymentInfo Deployment信息
type DeploymentInfo struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Ready     string            `json:"ready"`
	UpToDate  int32             `json:"upToDate"`
	Available int32             `json:"available"`
	Age       string            `json:"age"`
	Replicas  int32             `json:"replicas"`
	Selector  map[string]string `json:"selector"`
	Labels    map[string]string `json:"labels"`
}

// DaemonSetInfo DaemonSet信息
type DaemonSetInfo struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Ready     string            `json:"ready"`
	Age       string            `json:"age"`
	Labels    map[string]string `json:"labels"`
}

// StatefulSetInfo StatefulSet信息
type StatefulSetInfo struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Ready     string            `json:"ready"`
	Age       string            `json:"age"`
	Labels    map[string]string `json:"labels"`
}

// JobInfo Job信息
type JobInfo struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Ready     string            `json:"ready"`
	Age       string            `json:"age"`
	Labels    map[string]string `json:"labels"`
}

// ClusterStats 集群统计信息
type ClusterStats struct {
	NodeCount         int     `json:"nodeCount"`
	WorkloadCount     int     `json:"workloadCount"` // Deployment + DaemonSet + StatefulSet + Job
	PodCount          int     `json:"podCount"`
	CPUUsage          float64 `json:"cpuUsage"`          // CPU使用率百分比
	MemoryUsage       float64 `json:"memoryUsage"`       // 内存使用率百分比
	CPUCapacity       float64 `json:"cpuCapacity"`       // CPU总核数
	MemoryCapacity    float64 `json:"memoryCapacity"`    // 内存总容量(字节)
	CPUAllocatable    float64 `json:"cpuAllocatable"`    // CPU可分配量
	MemoryAllocatable float64 `json:"memoryAllocatable"` // 内存可分配量(字节)
	CPUUsed           float64 `json:"cpuUsed"`           // CPU已使用量
	MemoryUsed        float64 `json:"memoryUsed"`        // 内存已使用量(字节)
}

// ClusterNetworkInfo 集群网络信息
type ClusterNetworkInfo struct {
	ServiceCIDR      string `json:"serviceCIDR"`      // Service CIDR
	PodCIDR          string `json:"podCIDR"`          // Pod CIDR
	APIServerAddress string `json:"apiServerAddress"` // API Server 地址
	NetworkPlugin    string `json:"networkPlugin"`    // 网络插件
	ProxyMode        string `json:"proxyMode"`        // 服务转发模式
	DNSService       string `json:"dnsService"`       // DNS 服务
}

// ClusterComponentInfo 集群组件信息
type ClusterComponentInfo struct {
	Components []ComponentInfo `json:"components"` // 控制平面组件
	Runtime    RuntimeInfo     `json:"runtime"`    // 运行时信息
	Storage    []StorageInfo   `json:"storage"`    // 存储信息
}

// ComponentInfo 组件信息
type ComponentInfo struct {
	Name    string `json:"name"`    // 组件名称
	Version string `json:"version"` // 版本
	Status  string `json:"status"`  // 状态
}

// RuntimeInfo 运行时信息
type RuntimeInfo struct {
	ContainerRuntime string `json:"containerRuntime"` // 容器运行时
	Version          string `json:"version"`          // 版本
}

// StorageInfo 存储信息
type StorageInfo struct {
	Name          string `json:"name"`          // 存储名称
	Provisioner   string `json:"provisioner"`   // Provisioner
	ReclaimPolicy string `json:"reclaimPolicy"` // 回收策略
}

// NetworkPolicyInfo 网络策略信息
type NetworkPolicyInfo struct {
	Name      string            `json:"name"`      // 名称
	Namespace string            `json:"namespace"` // 命名空间
	NetworkID string            `json:"networkID"` // 网络ID (UID)
	Type      string            `json:"type"`      // 类型
	Status    string            `json:"status"`    // 状态
	Age       string            `json:"age"`       // 创建时间
	Labels    map[string]string `json:"labels"`    // 标签
}

// EventInfo 事件信息
type EventInfo struct {
	Type           string             `json:"type"`           // 事件类型: Normal, Warning
	Reason         string             `json:"reason"`         // 原因
	Message        string             `json:"message"`        // 消息
	Source         string             `json:"source"`         // 来源
	Count          int32              `json:"count"`          // 次数
	FirstTimestamp string             `json:"firstTimestamp"` // 首次发生时间
	LastTimestamp  string             `json:"lastTimestamp"`  // 最后发生时间
	InvolvedObject InvolvedObjectInfo `json:"involvedObject"` // 关联对象
}

// InvolvedObjectInfo 关联对象信息
type InvolvedObjectInfo struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
}

// NodePodMetricInfo 节点上运行 Pod 的资源指标
type NodePodMetricInfo struct {
	Name         string `json:"name"`
	Namespace    string `json:"namespace"`
	Status       string `json:"status"`
	Age          string `json:"age"`
	Restarts     int32  `json:"restarts"`
	CPUUsed      int64  `json:"cpuUsed"`      // CPU 使用量（毫核）
	MemoryUsed   int64  `json:"memoryUsed"`   // 内存使用量（字节）
	CPUUsedText  string `json:"cpuUsedText"`  // 格式化 CPU
	MemoryText   string `json:"memoryText"`   // 格式化内存
	ContainerNum int    `json:"containerNum"` // 容器数量
}

// ListNodes 获取节点列表
// @Summary 获取节点列表
// @Description 获取 Kubernetes 集群的节点列表及其状态信息
// @Tags Kubernetes/节点管理
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Success 200 {object} map[string]interface{} "节点列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 401 {object} map[string]interface{} "未授权"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/nodes [get]
func (h *ResourceHandler) ListNodes(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")

	// 获取当前登录用户 ID
	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权：无法获取用户信息",
		})
		return
	}

	currentUserID, ok := userIDVal.(uint)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "用户ID类型错误",
		})
		return
	}

	// 支持跨集群全量聚合（clusterId 为 0 或 "all" 或空）
	if clusterIDStr == "0" || clusterIDStr == "all" {
		var clusters []models.Cluster
		if err := h.db.Find(&clusters).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "获取集群列表失败: " + err.Error(),
			})
			return
		}

		var allNodes []NodeInfo
		var mu sync.Mutex
		var wg sync.WaitGroup

		for _, cluster := range clusters {
			if cluster.Status == models.ClusterStatusDisabled {
				continue
			}
			wg.Add(1)
			go func(cl models.Cluster) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()

				clNodes, err := h.getNodesForCluster(ctx, cl, currentUserID)
				if err == nil && len(clNodes) > 0 {
					mu.Lock()
					allNodes = append(allNodes, clNodes...)
					mu.Unlock()
				}
			}(cluster)
		}
		wg.Wait()

		// 排序：优先按告警等级（critical -> warning -> normal），同等级按集群与节点名称
		sort.Slice(allNodes, func(i, j int) bool {
			levelScore := func(lvl string) int {
				switch lvl {
				case "critical":
					return 3
				case "warning":
					return 2
				default:
					return 1
				}
			}
			si, sj := levelScore(allNodes[i].AlertLevel), levelScore(allNodes[j].AlertLevel)
			if si != sj {
				return si > sj
			}
			if allNodes[i].ClusterName != allNodes[j].ClusterName {
				return allNodes[i].ClusterName < allNodes[j].ClusterName
			}
			return allNodes[i].Name < allNodes[j].Name
		})

		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"message": "success",
			"data":    allNodes,
		})
		return
	}

	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	var targetCluster models.Cluster
	if err := h.db.First(&targetCluster, clusterID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "集群不存在",
		})
		return
	}

	nodes, err := h.getNodesForCluster(c.Request.Context(), targetCluster, currentUserID)
	if err != nil {
		HandleK8sError(c, err, "节点")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    nodes,
	})
}

// getNodesForCluster 获取指定集群的全部节点详细信息（含实际 CPU / 内存指标与使用率及梯度告警计算）
func (h *ResourceHandler) getNodesForCluster(ctx context.Context, cluster models.Cluster, currentUserID uint) ([]NodeInfo, error) {
	// 使用用户的凭据获取 clientset（实现权限隔离，降级为管理员缓存连接）
	clientset, err := h.clusterService.GetClientsetForUser(ctx, cluster.ID, currentUserID)
	if err != nil || clientset == nil {
		clientset, err = h.clusterService.GetCachedClientset(ctx, cluster.ID)
		if err != nil || clientset == nil {
			return nil, fmt.Errorf("获取集群连接失败: %v", err)
		}
	}

	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	// 获取 metrics clientset (metrics-server)
	metricsClient, _ := h.clusterService.GetCachedMetricsClientset(ctx, cluster.ID)
	nodeMetricsMap := make(map[string]*v1beta1.NodeMetrics)
	if metricsClient != nil {
		allNodeMetrics, err := metricsClient.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{})
		if err == nil {
			for _, nm := range allNodeMetrics.Items {
				nodeMetricsMap[nm.Name] = &nm
			}
		}
	}

	// 获取所有 Pod 以计算每个节点的 Pod 数量
	pods, _ := clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	podCountMap := make(map[string]int)
	if pods != nil {
		for _, pod := range pods.Items {
			if pod.Spec.NodeName != "" {
				podCountMap[pod.Spec.NodeName]++
			}
		}
	}

	realClusterName, clusterDisplayName, _ := ResolveClusterMeta(cluster.Name, cluster.Alias)

	nodeInfos := make([]NodeInfo, 0, len(nodes.Items))
	for _, node := range nodes.Items {
		labels := node.Labels
		if labels == nil {
			labels = make(map[string]string)
		}

		annotations := node.Annotations
		if annotations == nil {
			annotations = make(map[string]string)
		}

		podCIDR := ""
		if len(node.Spec.PodCIDRs) > 0 {
			podCIDR = node.Spec.PodCIDRs[0]
		} else if node.Spec.PodCIDR != "" {
			podCIDR = node.Spec.PodCIDR
		}

		nodeInfo := NodeInfo{
			Name:             node.Name,
			Version:          node.Status.NodeInfo.KubeletVersion,
			OSImage:          node.Status.NodeInfo.OSImage,
			KernelVersion:    node.Status.NodeInfo.KernelVersion,
			ContainerRuntime: node.Status.NodeInfo.ContainerRuntimeVersion,
			Labels:           labels,
			Annotations:      annotations,
			PodCIDR:          podCIDR,
			ProviderID:       node.Spec.ProviderID,
			ClusterID:        cluster.ID,
			ClusterName:      realClusterName,
			ClusterAlias:     clusterDisplayName,
			Status:           "NotReady",
			AlertLevel:       "normal",
		}

		// 获取节点状态
		for _, condition := range node.Status.Conditions {
			if condition.Type == v1.NodeReady {
				if condition.Status == v1.ConditionTrue {
					nodeInfo.Status = "Ready"
				}
				break
			}
		}

		// 获取 IP 地址
		internalIP, externalIP := h.ResolveNodeIPs(&node, cluster.Name, cluster.Alias)
		nodeInfo.InternalIP = internalIP
		nodeInfo.ExternalIP = externalIP

		// 计算节点年龄
		nodeInfo.Age = calculateAge(node.CreationTimestamp.Time)

		// 获取角色（从Label中推断）
		if _, ok := node.Labels["node-role.kubernetes.io/master"]; ok {
			nodeInfo.Roles = "master"
		} else if _, ok := node.Labels["node-role.kubernetes.io/control-plane"]; ok {
			nodeInfo.Roles = "control-plane"
		} else {
			nodeInfo.Roles = "worker"
		}

		// 获取 CPU 和内存容量
		nodeInfo.CPUCapacity = node.Status.Capacity.Cpu().String()
		nodeInfo.MemoryCapacity = node.Status.Capacity.Memory().String()

		// 获取 Pod 容量
		podCapacity := node.Status.Allocatable.Pods()
		podCapacityValue := int(podCapacity.Value())
		if podCapacityValue == 0 {
			podCapacity = node.Status.Capacity.Pods()
			podCapacityValue = int(podCapacity.Value())
		}
		if podCapacityValue == 0 {
			podCapacityValue = 110
		}
		nodeInfo.PodCapacity = podCapacityValue
		nodeInfo.PodCount = podCountMap[node.Name]

		nodeInfo.Schedulable = !node.Spec.Unschedulable

		nodeInfo.TaintCount = len(node.Spec.Taints)
		nodeInfo.Taints = make([]TaintInfo, 0, len(node.Spec.Taints))
		for _, taint := range node.Spec.Taints {
			nodeInfo.Taints = append(nodeInfo.Taints, TaintInfo{
				Key:    taint.Key,
				Value:  taint.Value,
				Effect: string(taint.Effect),
			})
		}

		nodeInfo.Conditions = make([]NodeCondition, 0, len(node.Status.Conditions))
		for _, cond := range node.Status.Conditions {
			nodeInfo.Conditions = append(nodeInfo.Conditions, NodeCondition{
				Type:               string(cond.Type),
				Status:             string(cond.Status),
				LastHeartbeatTime:  cond.LastHeartbeatTime.Format("2006-01-02 15:04:05"),
				LastTransitionTime: cond.LastTransitionTime.Format("2006-01-02 15:04:05"),
				Reason:             cond.Reason,
				Message:            cond.Message,
			})
		}

		// 填充 CPU 和内存实际使用量
		if nodeMetrics, ok := nodeMetricsMap[node.Name]; ok {
			nodeInfo.CPUUsed = nodeMetrics.Usage.Cpu().MilliValue()
			nodeInfo.MemoryUsed = nodeMetrics.Usage.Memory().Value()
		}

		// 实际使用率计算
		totalMilliCPU := node.Status.Capacity.Cpu().MilliValue()
		if totalMilliCPU > 0 && nodeInfo.CPUUsed > 0 {
			nodeInfo.CPUPercent = math.Round((float64(nodeInfo.CPUUsed)/float64(totalMilliCPU)*100)*10) / 10
		}

		totalMemBytes := node.Status.Capacity.Memory().Value()
		if totalMemBytes > 0 && nodeInfo.MemoryUsed > 0 {
			nodeInfo.MemoryPercent = math.Round((float64(nodeInfo.MemoryUsed)/float64(totalMemBytes)*100)*10) / 10
		}

		// 梯度告警评级 (>=85% Critical 严重, >=75% Warning 警告, Normal 正常)
		if nodeInfo.CPUPercent >= 85.0 || nodeInfo.MemoryPercent >= 85.0 {
			nodeInfo.AlertLevel = "critical"
		} else if nodeInfo.CPUPercent >= 75.0 || nodeInfo.MemoryPercent >= 75.0 {
			nodeInfo.AlertLevel = "warning"
		} else {
			nodeInfo.AlertLevel = "normal"
		}

		nodeInfos = append(nodeInfos, nodeInfo)
	}

	return nodeInfos, nil
}

// GetNodeMetrics 获取节点指标
// @Summary 获取节点指标
// @Description 获取指定节点的 CPU、内存等资源使用指标
// @Tags Kubernetes/节点管理
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param nodeName path string true "节点名称"
// @Success 200 {object} map[string]interface{} "节点指标数据"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/nodes/{nodeName}/metrics [get]
func (h *ResourceHandler) GetNodeMetrics(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	nodeName := c.Param("nodeName")

	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 获取客户端
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	// 获取节点信息以获取容量和状态
	node, err := clientset.CoreV1().Nodes().Get(c.Request.Context(), nodeName, metav1.GetOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": fmt.Sprintf("获取节点信息失败: %v", err),
		})
		return
	}

	// 获取该节点上的 Pod，用于容量、排行、事件和状态概览
	pods, podErr := clientset.CoreV1().Pods("").List(c.Request.Context(), metav1.ListOptions{
		FieldSelector: fmt.Sprintf("spec.nodeName=%s", nodeName),
	})
	if podErr != nil {
		pods = &v1.PodList{}
	}

	// 获取节点事件，最多返回最近 8 条
	events, eventErr := clientset.CoreV1().Events("").List(c.Request.Context(), metav1.ListOptions{
		FieldSelector: fmt.Sprintf("involvedObject.kind=Node,involvedObject.name=%s", nodeName),
	})
	eventInfos := make([]EventInfo, 0)
	if eventErr == nil {
		sort.Slice(events.Items, func(i, j int) bool {
			left := events.Items[i].LastTimestamp.Time
			if left.IsZero() {
				left = events.Items[i].EventTime.Time
			}
			right := events.Items[j].LastTimestamp.Time
			if right.IsZero() {
				right = events.Items[j].EventTime.Time
			}
			return left.After(right)
		})
		limit := len(events.Items)
		if limit > 8 {
			limit = 8
		}
		for i := 0; i < limit; i++ {
			event := events.Items[i]
			source := event.Source.Component
			if event.Source.Host != "" {
				source = source + " (" + event.Source.Host + ")"
			}
			eventInfo := EventInfo{
				Type:    event.Type,
				Reason:  event.Reason,
				Message: event.Message,
				Source:  source,
				Count:   event.Count,
				InvolvedObject: InvolvedObjectInfo{
					Kind:      event.InvolvedObject.Kind,
					Name:      event.InvolvedObject.Name,
					Namespace: event.InvolvedObject.Namespace,
				},
			}
			if !event.FirstTimestamp.IsZero() {
				eventInfo.FirstTimestamp = event.FirstTimestamp.Format("2006-01-02 15:04:05")
			}
			if !event.LastTimestamp.IsZero() {
				eventInfo.LastTimestamp = event.LastTimestamp.Format("2006-01-02 15:04:05")
			} else if !event.EventTime.IsZero() {
				eventInfo.LastTimestamp = event.EventTime.Format("2006-01-02 15:04:05")
			}
			eventInfos = append(eventInfos, eventInfo)
		}
	}

	cpuCapacity := node.Status.Capacity.Cpu().MilliValue()
	cpuAllocatable := node.Status.Allocatable.Cpu().MilliValue()
	memoryCapacity := node.Status.Capacity.Memory().Value()
	memoryAllocatable := node.Status.Allocatable.Memory().Value()
	podCapacity := int(node.Status.Allocatable.Pods().Value())
	if podCapacity == 0 {
		podCapacity = int(node.Status.Capacity.Pods().Value())
	}
	if podCapacity == 0 {
		podCapacity = 110
	}

	podRunning := 0
	podPending := 0
	podFailed := 0
	podSucceeded := 0
	totalRestarts := int32(0)
	for _, pod := range pods.Items {
		switch pod.Status.Phase {
		case v1.PodRunning:
			podRunning++
		case v1.PodPending:
			podPending++
		case v1.PodFailed:
			podFailed++
		case v1.PodSucceeded:
			podSucceeded++
		}
		for _, cs := range pod.Status.ContainerStatuses {
			totalRestarts += cs.RestartCount
		}
	}

	conditions := make([]NodeCondition, 0, len(node.Status.Conditions))
	conditionSummary := gin.H{
		"ready":              false,
		"memoryPressure":     false,
		"diskPressure":       false,
		"pidPressure":        false,
		"networkUnavailable": false,
	}
	for _, cond := range node.Status.Conditions {
		conditions = append(conditions, NodeCondition{
			Type:               string(cond.Type),
			Status:             string(cond.Status),
			LastHeartbeatTime:  cond.LastHeartbeatTime.Format("2006-01-02 15:04:05"),
			LastTransitionTime: cond.LastTransitionTime.Format("2006-01-02 15:04:05"),
			Reason:             cond.Reason,
			Message:            cond.Message,
		})
		switch cond.Type {
		case v1.NodeReady:
			conditionSummary["ready"] = cond.Status == v1.ConditionTrue
		case v1.NodeMemoryPressure:
			conditionSummary["memoryPressure"] = cond.Status == v1.ConditionTrue
		case v1.NodeDiskPressure:
			conditionSummary["diskPressure"] = cond.Status == v1.ConditionTrue
		case v1.NodePIDPressure:
			conditionSummary["pidPressure"] = cond.Status == v1.ConditionTrue
		case v1.NodeNetworkUnavailable:
			conditionSummary["networkUnavailable"] = cond.Status == v1.ConditionTrue
		}
	}

	addresses := gin.H{}
	internalIP, externalIP := h.ResolveNodeIPs(node, "", "")
	if internalIP != "" {
		addresses["InternalIP"] = internalIP
	}
	if externalIP != "" {
		addresses["ExternalIP"] = externalIP
	}
	for _, addr := range node.Status.Addresses {
		if _, ok := addresses[string(addr.Type)]; !ok {
			addresses[string(addr.Type)] = addr.Address
		}
	}

	metricsAvailable := false
	metricsMessage := ""
	cpuUsed := int64(0)
	memoryUsed := int64(0)
	podMetricRows := make([]NodePodMetricInfo, 0)

	metricsClient, err := h.clusterService.GetCachedMetricsClientset(c.Request.Context(), uint(clusterID))
	if err != nil {
		metricsMessage = "Metrics API 不可用，请确认集群已安装 metrics-server"
	} else {
		nodeMetrics, err := metricsClient.MetricsV1beta1().NodeMetricses().Get(c.Request.Context(), nodeName, metav1.GetOptions{})
		if err != nil {
			metricsMessage = fmt.Sprintf("获取节点指标失败: %v", err)
		} else {
			metricsAvailable = true
			cpuUsed = nodeMetrics.Usage.Cpu().MilliValue()
			memoryUsed = nodeMetrics.Usage.Memory().Value()
		}

		podMetrics, err := metricsClient.MetricsV1beta1().PodMetricses("").List(c.Request.Context(), metav1.ListOptions{})
		if err == nil {
			podInfoMap := make(map[string]v1.Pod, len(pods.Items))
			for _, pod := range pods.Items {
				podInfoMap[pod.Namespace+"/"+pod.Name] = pod
			}
			for _, podMetric := range podMetrics.Items {
				pod, ok := podInfoMap[podMetric.Namespace+"/"+podMetric.Name]
				if !ok {
					continue
				}
				row := NodePodMetricInfo{
					Name:         podMetric.Name,
					Namespace:    podMetric.Namespace,
					Status:       string(pod.Status.Phase),
					Age:          calculateAge(pod.CreationTimestamp.Time),
					ContainerNum: len(pod.Spec.Containers),
				}
				for _, cs := range pod.Status.ContainerStatuses {
					row.Restarts += cs.RestartCount
				}
				for _, container := range podMetric.Containers {
					row.CPUUsed += container.Usage.Cpu().MilliValue()
					row.MemoryUsed += container.Usage.Memory().Value()
				}
				row.CPUUsedText = formatCPUMetrics(row.CPUUsed)
				row.MemoryText = formatMemoryMetrics(row.MemoryUsed)
				podMetricRows = append(podMetricRows, row)
			}
		}
	}

	sort.Slice(podMetricRows, func(i, j int) bool {
		if podMetricRows[i].CPUUsed == podMetricRows[j].CPUUsed {
			return podMetricRows[i].MemoryUsed > podMetricRows[j].MemoryUsed
		}
		return podMetricRows[i].CPUUsed > podMetricRows[j].CPUUsed
	})
	if len(podMetricRows) > 10 {
		podMetricRows = podMetricRows[:10]
	}

	cpuUsage := 0.0
	if cpuAllocatable > 0 {
		cpuUsage = float64(cpuUsed) / float64(cpuAllocatable)
	} else if cpuCapacity > 0 {
		cpuUsage = float64(cpuUsed) / float64(cpuCapacity)
	}
	memoryUsage := 0.0
	if memoryAllocatable > 0 {
		memoryUsage = float64(memoryUsed) / float64(memoryAllocatable)
	} else if memoryCapacity > 0 {
		memoryUsage = float64(memoryUsed) / float64(memoryCapacity)
	}

	podUsage := 0.0
	if podCapacity > 0 {
		podUsage = float64(len(pods.Items)) / float64(podCapacity)
	}

	healthScore := 100
	if ready, _ := conditionSummary["ready"].(bool); !ready {
		healthScore -= 40
	}
	for _, key := range []string{"memoryPressure", "diskPressure", "pidPressure", "networkUnavailable"} {
		if active, _ := conditionSummary[key].(bool); active {
			healthScore -= 15
		}
	}
	if podFailed > 0 {
		healthScore -= 10
	}
	if healthScore < 0 {
		healthScore = 0
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"collectedAt":       time.Now().Format("2006-01-02 15:04:05"),
			"metricsAvailable":  metricsAvailable,
			"metricsMessage":    metricsMessage,
			"healthScore":       healthScore,
			"cpuUsage":          cpuUsage,
			"memoryUsage":       memoryUsage,
			"podUsage":          podUsage,
			"cpuUsed":           cpuUsed,
			"memoryUsed":        memoryUsed,
			"cpuCapacity":       cpuCapacity,
			"cpuAllocatable":    cpuAllocatable,
			"memoryCapacity":    memoryCapacity,
			"memoryAllocatable": memoryAllocatable,
			"podCount":          len(pods.Items),
			"podCapacity":       podCapacity,
			"podRunning":        podRunning,
			"podPending":        podPending,
			"podFailed":         podFailed,
			"podSucceeded":      podSucceeded,
			"totalRestarts":     totalRestarts,
			"conditions":        conditions,
			"conditionSummary":  conditionSummary,
			"topPods":           podMetricRows,
			"events":            eventInfos,
			"addresses":         addresses,
			"podCIDR":           node.Spec.PodCIDR,
			"podCIDRs":          node.Spec.PodCIDRs,
			"providerID":        node.Spec.ProviderID,
			"unschedulable":     node.Spec.Unschedulable,
		},
	})
}

// ListNamespaces 获取命名空间列表
// @Summary 获取命名空间列表
// @Description 获取 Kubernetes 集群的命名空间列表
// @Tags Kubernetes/命名空间
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Success 200 {object} map[string]interface{} "命名空间列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/namespaces [get]
func (h *ResourceHandler) ListNamespaces(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	namespaces, err := clientset.CoreV1().Namespaces().List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "命名空间")
		return
	}

	namespaceInfos := make([]NamespaceInfo, 0, len(namespaces.Items))
	for _, ns := range namespaces.Items {
		nsInfo := NamespaceInfo{
			Name:   ns.Name,
			Labels: ns.Labels,
			Age:    calculateAge(ns.CreationTimestamp.Time),
		}

		// 获取状态
		if ns.Status.Phase == v1.NamespaceActive {
			nsInfo.Status = "Active"
		} else {
			nsInfo.Status = string(ns.Status.Phase)
		}

		namespaceInfos = append(namespaceInfos, nsInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    namespaceInfos,
	})
}

// ListPods 获取Pod列表
// @Summary 获取Pod列表
// @Description 获取指定命名空间的 Pod 列表
// @Tags Kubernetes/工作负载
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string false "命名空间"
// @Success 200 {object} map[string]interface{} "Pod列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/pods [get]
func (h *ResourceHandler) ListPods(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	nodeName := c.Query("nodeName")
	statusFilter := strings.TrimSpace(c.Query("status"))

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	listOptions := metav1.ListOptions{}
	if nodeName != "" {
		listOptions.FieldSelector = "spec.nodeName=" + nodeName
	}

	pods, err := clientset.CoreV1().Pods(namespace).List(c.Request.Context(), listOptions)
	if err != nil {
		HandleK8sError(c, err, "Pod")
		return
	}

	podInfos := make([]PodInfo, 0, len(pods.Items))
	for _, pod := range pods.Items {
		detailedStatus := calculatePodDetailedStatus(&pod)
		if statusFilter != "" && !matchesPodStatus(&pod, detailedStatus, statusFilter) {
			continue
		}

		podInfo := PodInfo{
			Name:      pod.Name,
			Namespace: pod.Namespace,
			Labels:    pod.Labels,
			Age:       calculateAge(pod.CreationTimestamp.Time),
			IP:        pod.Status.PodIP,
			Node:      pod.Spec.NodeName,
		}

		// 计算Ready状态
		readyContainers := 0
		totalContainers := len(pod.Spec.Containers)
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Ready {
				readyContainers++
			}
			podInfo.Restarts += cs.RestartCount
		}
		podInfo.Ready = strconv.Itoa(readyContainers) + "/" + strconv.Itoa(totalContainers)

		// 获取Pod状态（展示真实容器级详细状态，如 CrashLoopBackOff、ImagePullBackOff、Running 等）
		podInfo.Status = detailedStatus
		podInfo.Phase = string(pod.Status.Phase)

		// 添加容器信息
		for _, container := range pod.Spec.Containers {
			podInfo.Containers = append(podInfo.Containers, ContainerInfo{
				Name: container.Name,
			})
		}

		podInfos = append(podInfos, podInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    podInfos,
	})
}

// ListDeployments 获取Deployment列表
// @Summary 获取Deployment列表
// @Description 获取指定命名空间的 Deployment 列表
// @Tags Kubernetes/工作负载
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string false "命名空间"
// @Success 200 {object} map[string]interface{} "Deployment列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/deployments [get]
func (h *ResourceHandler) ListDeployments(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	deployments, err := clientset.AppsV1().Deployments(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "Deployment")
		return
	}

	deploymentInfos := make([]DeploymentInfo, 0, len(deployments.Items))
	for _, deploy := range deployments.Items {
		deployInfo := DeploymentInfo{
			Name:      deploy.Name,
			Namespace: deploy.Namespace,
			UpToDate:  deploy.Status.UpdatedReplicas,
			Available: deploy.Status.AvailableReplicas,
			Age:       calculateAge(deploy.CreationTimestamp.Time),
			Replicas:  *deploy.Spec.Replicas,
			Selector:  deploy.Spec.Selector.MatchLabels,
			Labels:    deploy.Labels,
		}

		// 计算Ready状态
		readyReplicas := deploy.Status.ReadyReplicas
		totalReplicas := *deploy.Spec.Replicas
		deployInfo.Ready = strconv.Itoa(int(readyReplicas)) + "/" + strconv.Itoa(int(totalReplicas))

		deploymentInfos = append(deploymentInfos, deployInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    deploymentInfos,
	})
}

// GetClusterStats 获取集群统计信息
// @Summary 获取集群统计信息
// @Description 获取 Kubernetes 集群的资源统计信息（节点数、Pod数等）
// @Tags Kubernetes/集群
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Success 200 {object} map[string]interface{} "集群统计信息"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/stats [get]
func (h *ResourceHandler) GetClusterStats(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	// 获取 metrics clientset
	metricsClient, err := h.clusterService.GetCachedMetricsClientset(c.Request.Context(), uint(clusterID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取 metrics client 失败: " + err.Error(),
		})
		return
	}

	stats := ClusterStats{}

	// 获取节点信息
	nodes, err := clientset.CoreV1().Nodes().List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取节点列表失败: " + err.Error(),
		})
		return
	}
	stats.NodeCount = len(nodes.Items)

	// 计算CPU和内存总量及可分配量
	var totalCPUCapacity, totalMemoryCapacity float64
	var totalCPUAllocatable, totalMemoryAllocatable float64

	for _, node := range nodes.Items {
		cpuCapacity := node.Status.Capacity.Cpu().AsApproximateFloat64()
		memoryCapacity := float64(node.Status.Capacity.Memory().Value())
		cpuAllocatable := node.Status.Allocatable.Cpu().AsApproximateFloat64()
		memoryAllocatable := float64(node.Status.Allocatable.Memory().Value())

		totalCPUCapacity += cpuCapacity
		totalMemoryCapacity += memoryCapacity
		totalCPUAllocatable += cpuAllocatable
		totalMemoryAllocatable += memoryAllocatable
	}

	stats.CPUCapacity = totalCPUCapacity
	stats.MemoryCapacity = totalMemoryCapacity
	stats.CPUAllocatable = totalCPUAllocatable
	stats.MemoryAllocatable = totalMemoryAllocatable

	// 获取节点指标（Metrics API）
	nodeMetrics, err := metricsClient.MetricsV1beta1().NodeMetricses().List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取节点指标失败: " + err.Error(),
		})
		return
	}

	// 计算实际使用的CPU和内存
	var totalCPUUsed, totalMemoryUsed float64
	for _, nodeMetric := range nodeMetrics.Items {
		cpuUsed := nodeMetric.Usage.Cpu().AsApproximateFloat64()
		memoryUsed := float64(nodeMetric.Usage.Memory().Value())
		totalCPUUsed += cpuUsed
		totalMemoryUsed += memoryUsed
	}

	// 设置已使用量
	stats.CPUUsed = totalCPUUsed
	stats.MemoryUsed = totalMemoryUsed

	// 计算使用率百分比（基于 Allocatable）
	if totalCPUAllocatable > 0 {
		stats.CPUUsage = (totalCPUUsed / totalCPUAllocatable) * 100
	}
	if totalMemoryAllocatable > 0 {
		stats.MemoryUsage = (totalMemoryUsed / totalMemoryAllocatable) * 100
	}

	// 获取Pod数量
	pods, err := clientset.CoreV1().Pods("").List(c.Request.Context(), metav1.ListOptions{})
	if err == nil {
		stats.PodCount = len(pods.Items)
	}

	// 获取Deployment数量
	deployments, err := clientset.AppsV1().Deployments("").List(c.Request.Context(), metav1.ListOptions{})
	deploymentCount := 0
	if err == nil {
		deploymentCount = len(deployments.Items)
	}

	// 获取DaemonSet数量
	daemonsets, err := clientset.AppsV1().DaemonSets("").List(c.Request.Context(), metav1.ListOptions{})
	daemonsetCount := 0
	if err == nil {
		daemonsetCount = len(daemonsets.Items)
	}

	// 获取StatefulSet数量
	statefulsets, err := clientset.AppsV1().StatefulSets("").List(c.Request.Context(), metav1.ListOptions{})
	statefulsetCount := 0
	if err == nil {
		statefulsetCount = len(statefulsets.Items)
	}

	// 获取Job数量
	jobs, err := clientset.BatchV1().Jobs("").List(c.Request.Context(), metav1.ListOptions{})
	jobCount := 0
	if err == nil {
		jobCount = len(jobs.Items)
	}

	// 工作负载总数 = Deployment + DaemonSet + StatefulSet + Job
	stats.WorkloadCount = deploymentCount + daemonsetCount + statefulsetCount + jobCount

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    stats,
	})
}

// GetClusterNetworkInfo 获取集群网络信息
func (h *ResourceHandler) GetClusterNetworkInfo(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	networkInfo := ClusterNetworkInfo{}

	// 获取集群的 API Endpoint
	apiEndpoint, err := h.clusterService.GetClusterAPIEndpoint(c.Request.Context(), uint(clusterID))
	if err == nil && apiEndpoint != "" {
		networkInfo.APIServerAddress = apiEndpoint
	}

	// 获取节点信息来推断网络配置
	nodes, err := clientset.CoreV1().Nodes().List(c.Request.Context(), metav1.ListOptions{})
	if err == nil && len(nodes.Items) > 0 {
		node := nodes.Items[0]

		// 获取 Pod CIDR
		if podCIDR := node.Spec.PodCIDR; podCIDR != "" {
			networkInfo.PodCIDR = podCIDR
		}
	}

	// 获取 CNI 网络插件（从 kube-system 命名空间的 DaemonSet 中检测）
	daemonSets, err := clientset.AppsV1().DaemonSets("kube-system").List(c.Request.Context(), metav1.ListOptions{})
	if err == nil {
		// 常见的 CNI 插件标识
		cniPlugins := map[string]string{
			"calico":          "Calico",
			"flannel":         "Flannel",
			"weave":           "Weave",
			"canal":           "Canal",
			"cilium":          "Cilium",
			"contiv":          "Contiv",
			"kube-router":     "Kube-Router",
			"amazon-vpc-cni":  "AWS VPC CNI",
			"azure-cniplugin": "Azure CNI",
			"vsphere-cni":     "vSphere CNI",
			"tke-cni":         "TKE CNI",
			"tke-bridge":      "TKE Bridge",
			"networkpolicy":   "TKE NetworkPolicy",
		}

		for _, ds := range daemonSets.Items {
			dsName := strings.ToLower(ds.Name)
			for key, name := range cniPlugins {
				if strings.Contains(dsName, key) {
					networkInfo.NetworkPlugin = name
					break
				}
			}
			if networkInfo.NetworkPlugin != "" {
				break
			}
		}
	}

	// 获取 kube-proxy 的 proxy 模式（从 DaemonSet 的命令行参数、环境变量或 ConfigMap 中获取）
	kubeProxyDS, err := clientset.AppsV1().DaemonSets("kube-system").Get(c.Request.Context(), "kube-proxy", metav1.GetOptions{})
	if err == nil && len(kubeProxyDS.Spec.Template.Spec.Containers) > 0 {
		container := kubeProxyDS.Spec.Template.Spec.Containers[0]

		// 1. 从命令行参数中查找（优先级最高）
		for _, arg := range container.Command {
			if strings.Contains(arg, "--proxy-mode=") {
				mode := strings.TrimPrefix(arg, "--proxy-mode=")
				networkInfo.ProxyMode = mode
				break
			}
		}

		// 2. 从命令行参数中查找（空格分隔）
		if networkInfo.ProxyMode == "" && len(container.Command) > 0 {
			for i, arg := range container.Command {
				if arg == "--proxy-mode" && i+1 < len(container.Command) {
					networkInfo.ProxyMode = container.Command[i+1]
					break
				}
			}
		}

		// 3. 从环境变量中查找
		if networkInfo.ProxyMode == "" {
			for _, env := range container.Env {
				if env.Name == "KUBE_PROXY_MODE" {
					networkInfo.ProxyMode = env.Value
					break
				}
			}
		}
	}

	// 如果没找到，从 ConfigMap 中查找
	if networkInfo.ProxyMode == "" {
		kubeProxyCM, err := clientset.CoreV1().ConfigMaps("kube-system").Get(c.Request.Context(), "kube-proxy", metav1.GetOptions{})
		if err == nil {
			// 检查 config.yaml
			if config, ok := kubeProxyCM.Data["config.yaml"]; ok {
				// 查找 proxyMode
				if idx := strings.Index(config, "proxyMode:"); idx >= 0 {
					start := idx + 10 // 跳过 "proxyMode:"
					remaining := config[start:]
					// 提取到行尾或注释
					if end := strings.IndexAny(remaining, "\n#"); end > 0 {
						modeStr := strings.TrimSpace(remaining[:end])
						modeStr = strings.Trim(modeStr, `"`)
						networkInfo.ProxyMode = modeStr
					}
				}
			}
			// 检查 config.conf (Kubernetes 1.10+ 使用这个格式)
			if config, ok := kubeProxyCM.Data["config.conf"]; ok {
				if idx := strings.Index(config, "proxyMode"); idx >= 0 {
					start := idx + 10 // 跳过 "proxyMode" 或 "proxyMode:"
					remaining := config[start:]
					// 跳过可能的冒号和等号
					remaining = strings.TrimLeft(remaining, ":=")
					remaining = strings.TrimSpace(remaining)
					// 提取值到行尾或逗号
					if end := strings.IndexAny(remaining, "\n,"); end > 0 {
						modeStr := strings.TrimSpace(remaining[:end])
						modeStr = strings.Trim(modeStr, `"`)
						networkInfo.ProxyMode = modeStr
					}
				}
			}
			if configJSON, ok := kubeProxyCM.Data["config.json"]; ok {
				// JSON 格式配置
				if idx := strings.Index(configJSON, "proxyMode"); idx > 0 {
					start := idx + 11 // 跳过 "proxyMode:"
					if end := strings.Index(configJSON[start:], ","); end > 0 {
						modeStr := strings.TrimSpace(configJSON[start : start+end])
						modeStr = strings.Trim(modeStr, `"`)
						networkInfo.ProxyMode = modeStr
					}
				}
			}
		}
	}

	// 默认值为 ipvs（现代 Kubernetes 的默认模式）
	if networkInfo.ProxyMode == "" {
		// 尝试从节点信息推断（不是100%准确）
		nodes, err := clientset.CoreV1().Nodes().List(c.Request.Context(), metav1.ListOptions{})
		if err == nil && len(nodes.Items) > 0 {
			// 检查内核模块或系统信息来判断
			// 但这比较复杂，这里简单使用默认值
			networkInfo.ProxyMode = "ipvs"
		}
	}

	// 获取 kube-apiserver 服务
	apiServerSvc, err := clientset.CoreV1().Services("default").Get(c.Request.Context(), "kubernetes", metav1.GetOptions{})
	if err == nil && apiServerSvc != nil {
		// 获取 Service CIDR (从 ClusterIPs 推断)
		if len(apiServerSvc.Spec.ClusterIPs) > 0 {
			// 通常是第一个 IP，但我们可以推断 CIDR
			// 例如：10.0.0.1 可能是 10.0.0.0/24 或 10.0.0.0/16
			ip := apiServerSvc.Spec.ClusterIPs[0]
			// 简化处理，直接显示第一个 ClusterIP
			networkInfo.ServiceCIDR = ip
		}
	}

	// 获取 DNS 服务
	_, err = clientset.CoreV1().Services("kube-system").Get(c.Request.Context(), "kube-dns", metav1.GetOptions{})
	if err == nil {
		networkInfo.DNSService = "CoreDNS"
	} else {
		// 尝试获取其他 DNS 实现
		svcs, _ := clientset.CoreV1().Services("kube-system").List(c.Request.Context(), metav1.ListOptions{})
		for _, svc := range svcs.Items {
			if strings.Contains(svc.Name, "dns") {
				networkInfo.DNSService = svc.Name
				break
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    networkInfo,
	})
}

// GetClusterComponentInfo 获取集群组件信息
func (h *ResourceHandler) GetClusterComponentInfo(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	componentInfo := ClusterComponentInfo{
		Components: []ComponentInfo{},
	}

	// 获取节点信息来获取运行时
	nodes, err := clientset.CoreV1().Nodes().List(c.Request.Context(), metav1.ListOptions{})
	if err == nil && len(nodes.Items) > 0 {
		node := nodes.Items[0]
		componentInfo.Runtime = RuntimeInfo{
			ContainerRuntime: node.Status.NodeInfo.ContainerRuntimeVersion,
			Version:          node.Status.NodeInfo.KubeletVersion,
		}
	}

	// 获取控制平面组件 Pod
	pods, err := clientset.CoreV1().Pods("kube-system").List(c.Request.Context(), metav1.ListOptions{})
	if err == nil {
		// 常见的控制平面组件（支持多种命名方式）
		controlPlanePatterns := map[string]string{
			"kube-apiserver":          "API Server",
			"kube-apiserver-":         "API Server",
			"apiserver":               "API Server",
			"kube-controller":         "Controller Manager",
			"kube-controller-":        "Controller Manager",
			"kube-controller-manager": "Controller Manager",
			"cloud-controller":        "Cloud Controller",
			"cloud-controller-":       "Cloud Controller",
			"kube-scheduler":          "Scheduler",
			"kube-scheduler-":         "Scheduler",
			"scheduler":               "Scheduler",
			"etcd":                    "etcd",
			"etcd-":                   "etcd",
			"coredns":                 "CoreDNS",
			"coredns-":                "CoreDNS",
		}

		componentMap := make(map[string]ComponentInfo)

		for _, pod := range pods.Items {
			podName := strings.ToLower(pod.Name)
			var componentName string
			var componentKey string

			// 排除非控制平面组件（CNI、网络插件等）
			if strings.Contains(podName, "calico") ||
				strings.Contains(podName, "flannel") ||
				strings.Contains(podName, "kube-proxy") ||
				strings.Contains(podName, "metrics-server") {
				continue
			}

			// 识别组件（支持前缀匹配和包含匹配）
			for pattern, name := range controlPlanePatterns {
				matched := false
				if strings.HasSuffix(pattern, "-") {
					// 前缀匹配模式
					matched = strings.HasPrefix(podName, pattern)
				} else {
					// 精确匹配或包含匹配
					matched = strings.HasPrefix(podName, pattern) ||
						strings.Contains(podName, pattern)
				}

				if matched {
					// 再次检查，确保不是 CNI 组件
					if strings.Contains(podName, "calico") || strings.Contains(podName, "controllers") {
						if !strings.HasPrefix(podName, "kube-controller") {
							continue
						}
					}

					// 使用更具体的key避免重复
					if pattern == "kube-apiserver" || pattern == "kube-apiserver-" {
						componentKey = "kube-apiserver"
					} else if pattern == "kube-controller" || pattern == "kube-controller-" || pattern == "kube-controller-manager" {
						componentKey = "kube-controller"
					} else if pattern == "kube-scheduler" || pattern == "kube-scheduler-" {
						componentKey = "kube-scheduler"
					} else if strings.HasPrefix(pattern, "etcd") {
						componentKey = "etcd"
					} else if strings.HasPrefix(pattern, "coredns") {
						componentKey = "coredns"
					} else if strings.HasPrefix(pattern, "cloud-controller") {
						componentKey = "cloud-controller"
					}
					componentName = name
					break
				}
			}

			if componentName == "" {
				continue
			}

			// 获取版本
			version := "unknown"
			if len(pod.Spec.Containers) > 0 {
				// 尝试从 Image 中提取版本
				image := pod.Spec.Containers[0].Image
				if idx := strings.LastIndex(image, ":"); idx > 0 {
					version = image[idx+1:]
				} else {
					version = image
				}
			}

			// 获取状态
			status := "Running"
			if pod.Status.Phase != v1.PodRunning {
				status = string(pod.Status.Phase)
			}

			componentMap[componentKey] = ComponentInfo{
				Name:    componentName,
				Version: version,
				Status:  status,
			}
		}

		// 转换为切片
		for _, comp := range componentMap {
			componentInfo.Components = append(componentInfo.Components, comp)
		}
	}

	// 如果没有检测到控制平面组件，可能是二进制部署的集群（systemd 启动）
	// 尝试通过节点标签和版本信息来推断

	// 检查是否已经有控制平面组件（API Server, Scheduler, Controller Manager, etcd）
	hasControlPlanePods := false
	for _, comp := range componentInfo.Components {
		if comp.Name == "API Server" || comp.Name == "Scheduler" ||
			comp.Name == "Controller Manager" || comp.Name == "etcd" {
			hasControlPlanePods = true
			break
		}
	}

	if !hasControlPlanePods {
		// 获取集群版本信息
		serverVersion, err := clientset.Discovery().ServerVersion()
		if err == nil {
			// 获取所有节点
			nodes, err := clientset.CoreV1().Nodes().List(c.Request.Context(), metav1.ListOptions{})
			if err == nil {
				hasControlPlaneNode := false
				for _, node := range nodes.Items {
					nodeName := strings.ToLower(node.Name)

					// 检查节点是否是 master/control-plane 节点
					if _, hasControlPlane := node.Labels["node-role.kubernetes.io/control-plane"]; hasControlPlane {
						hasControlPlaneNode = true
						break
					}
					// 兼容旧的标签
					if _, hasMaster := node.Labels["node-role.kubernetes.io/master"]; hasMaster {
						hasControlPlaneNode = true
						break
					}

					// 如果节点名称包含 master/control-plane/mgr 等关键词，也认为是控制平面节点
					if strings.Contains(nodeName, "master") ||
						strings.Contains(nodeName, "control-plane") ||
						strings.Contains(nodeName, "control") ||
						strings.Contains(nodeName, "mgr") {
						hasControlPlaneNode = true
						break
					}
				}

				// 如果检测到控制平面节点但没有找到控制平面 Pod，说明是二进制部署
				if hasControlPlaneNode {
					// 添加 API Server
					componentInfo.Components = append(componentInfo.Components, ComponentInfo{
						Name:    "API Server",
						Version: serverVersion.GitVersion,
						Status:  "Running",
					})

					// 添加 Scheduler
					componentInfo.Components = append(componentInfo.Components, ComponentInfo{
						Name:    "Scheduler",
						Version: serverVersion.GitVersion,
						Status:  "Running",
					})

					// 添加 Controller Manager
					componentInfo.Components = append(componentInfo.Components, ComponentInfo{
						Name:    "Controller Manager",
						Version: serverVersion.GitVersion,
						Status:  "Running",
					})

					// 添加 etcd（版本未知）
					componentInfo.Components = append(componentInfo.Components, ComponentInfo{
						Name:    "etcd",
						Version: "unknown",
						Status:  "Running",
					})
				}
			}
		}
	}

	// 获取存储类
	storageClasses, err := clientset.StorageV1().StorageClasses().List(c.Request.Context(), metav1.ListOptions{})
	if err == nil {
		for _, sc := range storageClasses.Items {
			componentInfo.Storage = append(componentInfo.Storage, StorageInfo{
				Name:          sc.Name,
				Provisioner:   sc.Provisioner,
				ReclaimPolicy: string(*sc.ReclaimPolicy),
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    componentInfo,
	})
}

// ListEvents 获取事件列表
func (h *ResourceHandler) ListEvents(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	fieldSelector := c.Query("fieldSelector")

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	// 构建ListOptions，限制返回50条事件
	listOptions := metav1.ListOptions{
		Limit: 50,
	}

	// 添加 fieldSelector 过滤
	if fieldSelector != "" {
		listOptions.FieldSelector = fieldSelector
	}

	var events *v1.EventList
	if namespace != "" {
		// 获取指定命名空间的事件
		events, err = clientset.CoreV1().Events(namespace).List(c.Request.Context(), listOptions)
	} else {
		// 获取所有命名空间的事件
		events, err = clientset.CoreV1().Events("").List(c.Request.Context(), listOptions)
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取事件列表失败: " + err.Error(),
		})
		return
	}

	eventInfos := make([]EventInfo, 0, len(events.Items))
	for _, event := range events.Items {
		// 获取来源信息
		source := event.Source.Component
		if event.Source.Host != "" {
			source = source + " (" + event.Source.Host + ")"
		}

		eventInfo := EventInfo{
			Type:    event.Type,
			Reason:  event.Reason,
			Message: event.Message,
			Source:  source,
			Count:   event.Count,
			InvolvedObject: InvolvedObjectInfo{
				Kind:      event.InvolvedObject.Kind,
				Name:      event.InvolvedObject.Name,
				Namespace: event.InvolvedObject.Namespace,
			},
		}

		// 格式化时间
		if !event.FirstTimestamp.IsZero() {
			eventInfo.FirstTimestamp = event.FirstTimestamp.Format("2006-01-02 15:04:05")
		}
		if !event.LastTimestamp.IsZero() {
			eventInfo.LastTimestamp = event.LastTimestamp.Format("2006-01-02 15:04:05")
		} else if !event.EventTime.IsZero() {
			eventInfo.LastTimestamp = event.EventTime.Format("2006-01-02 15:04:05")
		}

		eventInfos = append(eventInfos, eventInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    eventInfos,
	})
}

// GetAPIGroups 获取集群的API组列表
// @Summary 获取API组列表
// @Description 获取Kubernetes集群所有可用的API组
// @Tags Kubernetes/Resources
// @Accept json
// @Produce json
// @Param clusterId query int true "集群ID"
// @Success 200 {object} map[string]interface{} "成功"
// @Router /plugins/kubernetes/resources/api-groups [get]
func (h *ResourceHandler) GetAPIGroups(c *gin.Context) {
	clusterIdStr := c.Query("clusterId")
	if clusterIdStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少集群ID参数",
		})
		return
	}

	clusterId, err := strconv.ParseUint(clusterIdStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 获取集群的 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterId), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败",
		})
		return
	}

	// 获取所有API组
	discoveryClient := clientset.Discovery()
	apiGroupList, err := discoveryClient.ServerGroups()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取API组失败: " + err.Error(),
		})
		return
	}

	// 收集所有API组名称
	apiGroups := make(map[string]bool)
	apiGroups["core"] = true // core API 用 "core" 表示

	for _, group := range apiGroupList.Groups {
		apiGroups[group.Name] = true
	}

	// 转换为切片并排序（core 放在最前面）
	groupList := make([]string, 0, len(apiGroups))
	// 先添加 core
	groupList = append(groupList, "core")
	// 再添加其他组（按字母排序）
	for group := range apiGroups {
		if group != "core" {
			groupList = append(groupList, group)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    groupList,
	})
}

// GetResourcesByAPIGroup 根据API组获取资源列表
// @Summary 根据API组获取资源列表
// @Description 根据选定的API组列表获取所有这些组下的资源类型
// @Tags Kubernetes/Resources
// @Accept json
// @Produce json
// @Param clusterId query int true "集群ID"
// @Param apiGroups query string true "API组列表（逗号分隔）"
// @Success 200 {object} map[string]interface{} "成功"
// @Router /plugins/kubernetes/resources/api-resources [get]
func (h *ResourceHandler) GetResourcesByAPIGroup(c *gin.Context) {
	clusterIdStr := c.Query("clusterId")
	if clusterIdStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少集群ID参数",
		})
		return
	}

	clusterId, err := strconv.ParseUint(clusterIdStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	apiGroupsStr := c.Query("apiGroups")
	if apiGroupsStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少API组参数",
		})
		return
	}

	// 解析API组列表
	apiGroups := strings.Split(apiGroupsStr, ",")
	// 将 "core" 转换为空字符串（Kubernetes core API group 的正确表示）
	for i, group := range apiGroups {
		if strings.TrimSpace(group) == "core" {
			apiGroups[i] = ""
		}
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 获取集群的 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterId), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败",
		})
		return
	}

	// 获取所有API资源和版本
	discoveryClient := clientset.Discovery()
	_, resourceLists, err := discoveryClient.ServerGroupsAndResources()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取资源列表失败: " + err.Error(),
		})
		return
	}

	// 使用map去重
	resourceMap := make(map[string]bool)

	// 收集所有指定API组的资源
	for _, resourceList := range resourceLists {
		// 提取GroupVersion中的组名
		groupVersion := resourceList.GroupVersion
		groupName := ""
		if strings.Contains(groupVersion, "/") {
			parts := strings.Split(groupVersion, "/")
			if len(parts) == 2 {
				groupName = parts[0]
			}
		}

		// 检查是否在请求的API组列表中
		matched := false
		for _, apiGroup := range apiGroups {
			apiGroup = strings.TrimSpace(apiGroup)
			if apiGroup == "" {
				// 空字符串表示core组，匹配 v1
				if groupVersion == "v1" {
					matched = true
					break
				}
			} else if groupName == apiGroup || groupVersion == apiGroup {
				matched = true
				break
			}
		}

		if matched {
			for _, resource := range resourceList.APIResources {
				// 过滤掉子资源（如 pods/status, pods/log 等）
				if !strings.Contains(resource.Name, "/") {
					resourceMap[resource.Name] = true
				}
			}
		}
	}

	// 转换为切片
	resources := make([]string, 0, len(resourceMap))
	for resource := range resourceMap {
		resources = append(resources, resource)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    resources,
	})
}

// GetNodeYAML 获取节点YAML
// @Summary 获取节点YAML
// @Description 获取指定节点的 YAML 配置
// @Tags Kubernetes/节点管理
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param nodeName path string true "节点名称"
// @Success 200 {object} map[string]interface{} "节点YAML"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/nodes/{nodeName}/yaml [get]
func (h *ResourceHandler) GetNodeYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	fmt.Printf("🔍 DEBUG [GetNodeYAML]: clusterIDStr=%s\n", clusterIDStr)

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		fmt.Printf("❌ DEBUG [GetNodeYAML]: Invalid clusterID: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	nodeName := c.Param("nodeName")
	if nodeName == "" {
		fmt.Printf("❌ DEBUG [GetNodeYAML]: Empty nodeName\n")
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称不能为空",
		})
		return
	}

	fmt.Printf("🔍 DEBUG [GetNodeYAML]: nodeName=%s, clusterID=%d\n", nodeName, clusterID)

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		fmt.Printf("❌ DEBUG [GetNodeYAML]: No user_id in context\n")
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	fmt.Printf("✅ DEBUG [GetNodeYAML]: userID=%v\n", currentUserID)

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID.(uint))
	if err != nil {
		fmt.Printf("❌ DEBUG [GetNodeYAML]: GetClientsetForUser failed: %v\n", err)
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("✅ DEBUG [GetNodeYAML]: Got clientset\n")

	// 获取节点
	node, err := clientset.CoreV1().Nodes().Get(c.Request.Context(), nodeName, metav1.GetOptions{})
	if err != nil {
		fmt.Printf("❌ DEBUG [GetNodeYAML]: Get node failed: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取节点失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("✅ DEBUG [GetNodeYAML]: Got node %s\n", node.Name)

	// 清理不需要的字段
	cleanedNode := cleanNodeForYAML(node)

	// 转换为YAML
	yamlBytes, err := yamlMarshal(cleanedNode)
	if err != nil {
		fmt.Printf("❌ DEBUG [GetNodeYAML]: Marshal YAML failed: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "转换YAML失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("✅ DEBUG [GetNodeYAML]: YAML marshaled successfully, length=%d\n", len(yamlBytes))

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"yaml": string(yamlBytes),
		},
	})
}

// UpdateNodeYAMLRequest 更新节点YAML请求
type UpdateNodeYAMLRequest struct {
	ClusterID int    `json:"clusterId" binding:"required"`
	YAML      string `json:"yaml" binding:"required"`
}

// UpdateNodeYAML 更新节点YAML
func (h *ResourceHandler) UpdateNodeYAML(c *gin.Context) {
	nodeName := c.Param("nodeName")
	if nodeName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称不能为空",
		})
		return
	}

	var req UpdateNodeYAMLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析YAML为map
	var yamlData map[string]interface{}
	if err := yamlUnmarshal([]byte(req.YAML), &yamlData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析YAML失败: " + err.Error(),
		})
		return
	}

	// 验证节点名称
	if metadata, ok := yamlData["metadata"].(map[string]interface{}); ok {
		if name, ok := metadata["name"].(string); ok && name != nodeName {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "YAML中的节点名称与URL中的不一致",
			})
			return
		}
	}

	// 提取新的 labels
	var newLabels map[string]string
	if metadata, ok := yamlData["metadata"].(map[string]interface{}); ok {
		if labels, ok := metadata["labels"].(map[string]interface{}); ok {
			newLabels = make(map[string]string)
			for k, v := range labels {
				if strVal, ok := v.(string); ok {
					newLabels[k] = strVal
				} else {
					// 处理空值的情况
					newLabels[k] = ""
				}
			}
		}
	}

	if newLabels == nil {
		newLabels = make(map[string]string)
	}

	fmt.Printf("🔍 DEBUG [UpdateNodeYAML]: New labels: %+v\n", newLabels)

	// 提取新的 taints
	var newTaints []v1.Taint
	if spec, ok := yamlData["spec"].(map[string]interface{}); ok {
		if taintsData, ok := spec["taints"].([]interface{}); ok {
			newTaints = make([]v1.Taint, 0, len(taintsData))
			for _, taintItem := range taintsData {
				if taintMap, ok := taintItem.(map[string]interface{}); ok {
					taint := v1.Taint{}
					if key, ok := taintMap["key"].(string); ok {
						taint.Key = key
					}
					if value, ok := taintMap["value"].(string); ok {
						taint.Value = value
					}
					if effect, ok := taintMap["effect"].(string); ok {
						taint.Effect = v1.TaintEffect(effect)
					}
					newTaints = append(newTaints, taint)
				}
			}
		}
	}

	fmt.Printf("🔍 DEBUG [UpdateNodeYAML]: New taints: %+v\n", newTaints)

	// 先获取当前节点
	node, err := clientset.CoreV1().Nodes().Get(c.Request.Context(), nodeName, metav1.GetOptions{})
	if err != nil {
		fmt.Printf("❌ DEBUG [UpdateNodeYAML]: Get node failed: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取节点失败: " + err.Error(),
		})
		return
	}

	// 完全替换 labels
	node.Labels = newLabels

	// 完全替换 taints
	node.Spec.Taints = newTaints

	// 使用 Update 方法更新节点（这样可以确保 labels 和 taints 被完全替换）
	_, err = clientset.CoreV1().Nodes().Update(
		c.Request.Context(),
		node,
		metav1.UpdateOptions{},
	)
	if err != nil {
		fmt.Printf("❌ DEBUG [UpdateNodeYAML]: Update failed: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "更新节点失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("✅ DEBUG [UpdateNodeYAML]: Updated node %s successfully with %d labels and %d taints\n", nodeName, len(newLabels), len(newTaints))

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
	})
}

// DrainNodeRequest 排空节点请求
type DrainNodeRequest struct {
	ClusterID int `json:"clusterId" binding:"required"`
}

// DrainNode 排空节点
// @Summary 排空节点
// @Description 排空指定节点上的所有 Pod
// @Tags Kubernetes/节点管理
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param nodeName path string true "节点名称"
// @Success 200 {object} map[string]interface{} "操作成功"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/nodes/{nodeName}/drain [post]
func (h *ResourceHandler) DrainNode(c *gin.Context) {
	nodeName := c.Param("nodeName")
	if nodeName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称不能为空",
		})
		return
	}

	var req DrainNodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("🔍 DEBUG [DrainNode]: Starting drain for node %s\n", nodeName)

	// 获取节点上的所有Pod
	pods, err := clientset.CoreV1().Pods("").List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		fmt.Printf("❌ DEBUG [DrainNode]: List pods failed: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取Pod列表失败: " + err.Error(),
		})
		return
	}

	// 驱逐该节点上的所有Pod（除了DaemonSet的Pod）
	evictedCount := 0
	for _, pod := range pods.Items {
		if pod.Spec.NodeName != nodeName {
			continue
		}

		// 跳过DaemonSet管理的Pod
		if pod.OwnerReferences != nil {
			isDaemonSet := false
			for _, ownerRef := range pod.OwnerReferences {
				if ownerRef.Kind == "DaemonSet" {
					isDaemonSet = true
					break
				}
			}
			if isDaemonSet {
				fmt.Printf("⏭️  DEBUG [DrainNode]: Skipping DaemonSet pod %s\n", pod.Name)
				continue
			}
		}

		// 驱逐Pod
		err = clientset.CoreV1().Pods(pod.Namespace).EvictV1(context.Background(), &policyv1.Eviction{
			ObjectMeta: metav1.ObjectMeta{
				Name:      pod.Name,
				Namespace: pod.Namespace,
			},
		})
		if err != nil {
			fmt.Printf("⚠️  DEBUG [DrainNode]: Failed to evict pod %s/%s: %v\n", pod.Namespace, pod.Name, err)
			// 继续驱逐其他Pod，不中断
			continue
		}
		evictedCount++
		fmt.Printf("✅ DEBUG [DrainNode]: Evicted pod %s/%s\n", pod.Namespace, pod.Name)
	}

	fmt.Printf("✅ DEBUG [DrainNode]: Drain completed for node %s, evicted %d pods\n", nodeName, evictedCount)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "节点排空成功",
		"data": gin.H{
			"evictedPods": evictedCount,
		},
	})
}

// CordonNodeRequest 设为不可调度请求
type CordonNodeRequest struct {
	ClusterID int `json:"clusterId" binding:"required"`
}

// CordonNode 设为不可调度
// @Summary 设置节点为不可调度
// @Description 将指定节点设置为不可调度状态
// @Tags Kubernetes/节点管理
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param nodeName path string true "节点名称"
// @Success 200 {object} map[string]interface{} "操作成功"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/nodes/{nodeName}/cordon [post]
func (h *ResourceHandler) CordonNode(c *gin.Context) {
	nodeName := c.Param("nodeName")
	if nodeName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称不能为空",
		})
		return
	}

	var req CordonNodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 获取节点
	node, err := clientset.CoreV1().Nodes().Get(c.Request.Context(), nodeName, metav1.GetOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取节点失败: " + err.Error(),
		})
		return
	}

	// 检查是否已经是不可调度状态
	if node.Spec.Unschedulable {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"message": "节点已经是不可调度状态",
		})
		return
	}

	// 设为不可调度
	node.Spec.Unschedulable = true
	_, err = clientset.CoreV1().Nodes().Update(c.Request.Context(), node, metav1.UpdateOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "设为不可调度失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "节点已设为不可调度",
	})
}

// UncordonNode 设为可调度
func (h *ResourceHandler) UncordonNode(c *gin.Context) {
	nodeName := c.Param("nodeName")
	if nodeName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称不能为空",
		})
		return
	}

	var req CordonNodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 获取节点
	node, err := clientset.CoreV1().Nodes().Get(c.Request.Context(), nodeName, metav1.GetOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取节点失败: " + err.Error(),
		})
		return
	}

	// 检查是否已经是可调度状态
	if !node.Spec.Unschedulable {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"message": "节点已经是可调度状态",
		})
		return
	}

	// 设为可调度
	node.Spec.Unschedulable = false
	_, err = clientset.CoreV1().Nodes().Update(c.Request.Context(), node, metav1.UpdateOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "设为可调度失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "节点已设为可调度",
	})
}

// DeleteNode 删除节点
func (h *ResourceHandler) DeleteNode(c *gin.Context) {
	nodeName := c.Param("nodeName")
	if nodeName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称不能为空",
		})
		return
	}

	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	fmt.Printf("🔍 DEBUG [DeleteNode]: Deleting node %s, clusterID=%d\n", nodeName, clusterID)

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 删除节点
	err = clientset.CoreV1().Nodes().Delete(c.Request.Context(), nodeName, metav1.DeleteOptions{})
	if err != nil {
		fmt.Printf("❌ DEBUG [DeleteNode]: Delete node failed: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "删除节点失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("✅ DEBUG [DeleteNode]: Node %s deleted successfully\n", nodeName)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "节点删除成功",
	})
}

// BatchNodesRequest 批量节点操作请求
type BatchNodesRequest struct {
	ClusterID int      `json:"clusterId" binding:"required"`
	NodeNames []string `json:"nodeNames" binding:"required"`
}

// BatchNodeLabelsRequest 批量节点标签操作请求
type BatchNodeLabelsRequest struct {
	ClusterID int               `json:"clusterId" binding:"required"`
	NodeNames []string          `json:"nodeNames" binding:"required"`
	Labels    map[string]string `json:"labels" binding:"required"`
	Operation string            `json:"operation" binding:"required"` // add, remove, replace
}

// BatchNodeTaintsRequest 批量节点污点操作请求
type BatchNodeTaintsRequest struct {
	ClusterID int         `json:"clusterId" binding:"required"`
	NodeNames []string    `json:"nodeNames" binding:"required"`
	Taints    []TaintInfo `json:"taints" binding:"required"`
	Operation string      `json:"operation" binding:"required"` // add, remove
}

// BatchDrainNodesRequest 批量排空节点请求
type BatchDrainNodesRequest struct {
	ClusterID          int      `json:"clusterId" binding:"required"`
	NodeNames          []string `json:"nodeNames" binding:"required"`
	Force              bool     `json:"force"`
	IgnoreDaemonsets   bool     `json:"ignoreDaemonsets"`
	DeleteLocalData    bool     `json:"deleteLocalData"`
	GracePeriodSeconds int      `json:"gracePeriodSeconds"`
	Timeout            int      `json:"timeout"`
}

// BatchOperationResult 批量操作结果
type BatchOperationResult struct {
	NodeName string `json:"nodeName"`
	Success  bool   `json:"success"`
	Message  string `json:"message"`
}

// BatchDrainNodes 批量排空节点
func (h *ResourceHandler) BatchDrainNodes(c *gin.Context) {
	var req BatchDrainNodesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.NodeNames) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称列表不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchOperationResult, 0, len(req.NodeNames))

	for _, nodeName := range req.NodeNames {
		// 获取节点上的Pod列表
		pods, err := clientset.CoreV1().Pods("").List(c.Request.Context(), metav1.ListOptions{
			FieldSelector: fmt.Sprintf("spec.nodeName=%s", nodeName),
		})
		if err != nil {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  false,
				Message:  "获取Pod列表失败: " + err.Error(),
			})
			continue
		}

		// 删除Pod
		failedPods := []string{}
		for _, pod := range pods.Items {
			// 跳过 DaemonSet 管理的 Pod（除非强制删除）
			if !req.Force && isPodOwnedByDaemonSet(&pod) {
				continue
			}

			// 跳过本地存储的 Pod（除非强制删除）
			if !req.DeleteLocalData && hasLocalStorage(&pod) {
				continue
			}

			// 设置删除宽限期
			gracePeriod := int64(req.GracePeriodSeconds)
			if req.GracePeriodSeconds <= 0 {
				gracePeriod = 30 // 默认30秒
			}

			deleteOptions := metav1.DeleteOptions{
				GracePeriodSeconds: &gracePeriod,
			}

			err := clientset.CoreV1().Pods(pod.Namespace).Delete(c.Request.Context(), pod.Name, deleteOptions)
			if err != nil {
				failedPods = append(failedPods, fmt.Sprintf("%s/%s", pod.Namespace, pod.Name))
			}
		}

		if len(failedPods) > 0 {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  false,
				Message:  fmt.Sprintf("部分Pod删除失败: %v", failedPods),
			})
		} else {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  true,
				Message:  "排空成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量排空操作完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// BatchCordonNodes 批量设为不可调度
func (h *ResourceHandler) BatchCordonNodes(c *gin.Context) {
	var req BatchNodesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.NodeNames) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称列表不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchOperationResult, 0, len(req.NodeNames))

	for _, nodeName := range req.NodeNames {
		err := h.cordonNode(c.Request.Context(), clientset, nodeName, true)
		if err != nil {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  false,
				Message:  err.Error(),
			})
		} else {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  true,
				Message:  "设为不可调度成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量设为不可调度完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// BatchUncordonNodes 批量设为可调度
func (h *ResourceHandler) BatchUncordonNodes(c *gin.Context) {
	var req BatchNodesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.NodeNames) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称列表不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchOperationResult, 0, len(req.NodeNames))

	for _, nodeName := range req.NodeNames {
		err := h.cordonNode(c.Request.Context(), clientset, nodeName, false)
		if err != nil {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  false,
				Message:  err.Error(),
			})
		} else {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  true,
				Message:  "设为可调度成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量设为可调度完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// BatchDeleteNodes 批量删除节点
func (h *ResourceHandler) BatchDeleteNodes(c *gin.Context) {
	var req BatchNodesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.NodeNames) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称列表不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchOperationResult, 0, len(req.NodeNames))

	for _, nodeName := range req.NodeNames {
		err := clientset.CoreV1().Nodes().Delete(c.Request.Context(), nodeName, metav1.DeleteOptions{})
		if err != nil {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  false,
				Message:  err.Error(),
			})
		} else {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  true,
				Message:  "删除成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量删除节点完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// BatchUpdateNodeLabels 批量更新节点标签
func (h *ResourceHandler) BatchUpdateNodeLabels(c *gin.Context) {
	var req BatchNodeLabelsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.NodeNames) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称列表不能为空",
		})
		return
	}

	// 验证操作类型
	if req.Operation != "add" && req.Operation != "remove" && req.Operation != "replace" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的操作类型，必须是 add、remove 或 replace",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchOperationResult, 0, len(req.NodeNames))

	for _, nodeName := range req.NodeNames {
		// 获取节点
		node, err := clientset.CoreV1().Nodes().Get(c.Request.Context(), nodeName, metav1.GetOptions{})
		if err != nil {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  false,
				Message:  "获取节点失败: " + err.Error(),
			})
			continue
		}

		// 处理标签操作
		switch req.Operation {
		case "add":
			// 添加标签（不覆盖已有标签）
			for key, value := range req.Labels {
				if node.Labels == nil {
					node.Labels = make(map[string]string)
				}
				if _, exists := node.Labels[key]; !exists {
					node.Labels[key] = value
				}
			}
		case "remove":
			// 删除标签
			for key := range req.Labels {
				delete(node.Labels, key)
			}
		case "replace":
			// 替换标签
			if node.Labels == nil {
				node.Labels = make(map[string]string)
			}
			for key, value := range req.Labels {
				node.Labels[key] = value
			}
		}

		// 更新节点
		_, err = clientset.CoreV1().Nodes().Update(c.Request.Context(), node, metav1.UpdateOptions{})
		if err != nil {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  false,
				Message:  "更新节点失败: " + err.Error(),
			})
		} else {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  true,
				Message:  "标签更新成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量更新节点标签完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// BatchUpdateNodeTaints 批量更新节点污点
func (h *ResourceHandler) BatchUpdateNodeTaints(c *gin.Context) {
	var req BatchNodeTaintsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.NodeNames) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称列表不能为空",
		})
		return
	}

	// 验证操作类型
	if req.Operation != "add" && req.Operation != "remove" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的操作类型，必须是 add 或 remove",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchOperationResult, 0, len(req.NodeNames))

	for _, nodeName := range req.NodeNames {
		// 获取节点
		node, err := clientset.CoreV1().Nodes().Get(c.Request.Context(), nodeName, metav1.GetOptions{})
		if err != nil {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  false,
				Message:  "获取节点失败: " + err.Error(),
			})
			continue
		}

		// 转换污点格式
		newTaints := make([]v1.Taint, 0, len(req.Taints))
		for _, taint := range req.Taints {
			newTaints = append(newTaints, v1.Taint{
				Key:    taint.Key,
				Value:  taint.Value,
				Effect: v1.TaintEffect(taint.Effect),
			})
		}

		// 处理污点操作
		switch req.Operation {
		case "add":
			// 添加污点
			for _, newTaint := range newTaints {
				found := false
				for i, existingTaint := range node.Spec.Taints {
					if existingTaint.Key == newTaint.Key && existingTaint.Effect == newTaint.Effect {
						// 更新已存在的污点
						node.Spec.Taints[i] = newTaint
						found = true
						break
					}
				}
				if !found {
					node.Spec.Taints = append(node.Spec.Taints, newTaint)
				}
			}
		case "remove":
			// 删除污点
			updatedTaints := make([]v1.Taint, 0, len(node.Spec.Taints))
			for _, existingTaint := range node.Spec.Taints {
				shouldRemove := false
				for _, taintToRemove := range newTaints {
					if existingTaint.Key == taintToRemove.Key && existingTaint.Effect == taintToRemove.Effect {
						shouldRemove = true
						break
					}
				}
				if !shouldRemove {
					updatedTaints = append(updatedTaints, existingTaint)
				}
			}
			node.Spec.Taints = updatedTaints
		}

		// 更新节点
		_, err = clientset.CoreV1().Nodes().Update(c.Request.Context(), node, metav1.UpdateOptions{})
		if err != nil {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  false,
				Message:  "更新节点失败: " + err.Error(),
			})
		} else {
			results = append(results, BatchOperationResult{
				NodeName: nodeName,
				Success:  true,
				Message:  "污点更新成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量更新节点污点完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// cordonNode 设置节点为可调度/不可调度
func (h *ResourceHandler) cordonNode(ctx context.Context, clientset *kubernetes.Clientset, nodeName string, unschedulable bool) error {
	node, err := clientset.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("获取节点失败: %w", err)
	}

	node.Spec.Unschedulable = unschedulable

	_, err = clientset.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("更新节点失败: %w", err)
	}

	return nil
}

// isPodOwnedByDaemonSet 检查Pod是否由DaemonSet管理
func isPodOwnedByDaemonSet(pod *v1.Pod) bool {
	for _, ownerRef := range pod.OwnerReferences {
		if ownerRef.Kind == "DaemonSet" {
			return true
		}
	}
	return false
}

// hasLocalStorage 检查Pod是否有本地存储
func hasLocalStorage(pod *v1.Pod) bool {
	for _, volume := range pod.Spec.Volumes {
		if volume.EmptyDir != nil || volume.HostPath != nil {
			return true
		}
	}
	return false
}

// yamlMarshal 简单的YAML序列化
func yamlMarshal(obj interface{}) ([]byte, error) {
	return yaml.Marshal(obj)
}

// yamlUnmarshal 简单的YAML反序列化
func yamlUnmarshal(data []byte, obj interface{}) error {
	return yaml.Unmarshal(data, obj)
}

// cleanNodeForYAML 清理Node对象用于YAML输出
func cleanNodeForYAML(node *v1.Node) map[string]interface{} {
	// 创建一个副本，避免修改原始对象
	cleaned := node.DeepCopy()

	// 移除 managedFields
	if cleaned.ObjectMeta.ManagedFields != nil {
		cleaned.ObjectMeta.ManagedFields = nil
	}

	// 转换为 map 以便控制 YAML 序列化顺序
	result := make(map[string]interface{})

	// 确保 apiVersion 和 kind 在最前面
	result["apiVersion"] = "v1"
	result["kind"] = "Node"

	// 添加 metadata
	metadata := make(map[string]interface{})
	if cleaned.Name != "" {
		metadata["name"] = cleaned.Name
	}
	if len(cleaned.Labels) > 0 {
		metadata["labels"] = cleaned.Labels
	}
	if len(cleaned.Annotations) > 0 {
		metadata["annotations"] = cleaned.Annotations
	}
	// 不包含 resourceVersion，使用 PATCH 更新时不需要
	if len(cleaned.Finalizers) > 0 {
		metadata["finalizers"] = cleaned.Finalizers
	}

	result["metadata"] = metadata

	// 添加 spec
	spec := make(map[string]interface{})
	if cleaned.Spec.PodCIDR != "" {
		spec["podCIDR"] = cleaned.Spec.PodCIDR
	}
	if len(cleaned.Spec.PodCIDRs) > 0 {
		spec["podCIDRs"] = cleaned.Spec.PodCIDRs
	}
	if cleaned.Spec.ProviderID != "" {
		spec["providerID"] = cleaned.Spec.ProviderID
	}
	if cleaned.Spec.Unschedulable {
		spec["unschedulable"] = cleaned.Spec.Unschedulable
	}
	if len(cleaned.Spec.Taints) > 0 {
		spec["taints"] = cleaned.Spec.Taints
	}
	if cleaned.Spec.ConfigSource != nil {
		spec["configSource"] = cleaned.Spec.ConfigSource
	}

	result["spec"] = spec

	// 不包含 status，因为 status 是由 Kubernetes 自动管理的

	return result
}

// normalizeWSRequest 标准化 WebSocket 请求头，防止反向代理（如 Nginx、Ingress、网关）
// 在转发时因缺少 proxy_set_header Connection "upgrade" 导致 Connection 头被置为 close 或被剥离，
// 从而触发 Gorilla WebSocket 判定非 WebSocket 协议而抛出 400 Bad Request 错误。
func normalizeWSRequest(r *http.Request) {
	if r == nil {
		return
	}
	upgradeHeader := r.Header.Get("Upgrade")
	if strings.EqualFold(upgradeHeader, "websocket") {
		connHeader := r.Header.Get("Connection")
		if !strings.Contains(strings.ToLower(connHeader), "upgrade") {
			r.Header.Set("Connection", "Upgrade")
		}
	}
}

// WebSocket upgrader
var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许所有来源跨域连接
	},
	Subprotocols: []string{"channel.k8s.io", "base64.channel.k8s.io", "v4.channel.k8s.io"},
}

// NodeShell WebSocket 处理器 - 使用 debug pod 方式
func (h *ResourceHandler) NodeShellWebSocket(c *gin.Context) {
	nodeName := c.Param("nodeName")
	if nodeName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "节点名称不能为空",
		})
		return
	}

	clusterIDStr := c.Query("clusterId")
	if clusterIDStr == "" {
		clusterIDStr = c.Query("clusterID")
	}
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 标准化 WebSocket 升级头，规避反向代理丢头 400
	normalizeWSRequest(c.Request)

	// 升级到 WebSocket 连接
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		fmt.Printf("❌ [NodeShell] WebSocket Upgrade 握手失败: %v, ClientIP: %s, Host: %s, Upgrade: %s, Connection: %s\n",
			err, c.ClientIP(), c.Request.Host, c.GetHeader("Upgrade"), c.GetHeader("Connection"))
		return
	}
	defer conn.Close()

	fmt.Printf("🐚 WebSocket shell connected to node %s, clusterID=%d\n", nodeName, clusterID)

	// 获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID.(uint))
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("获取集群客户端失败: "+err.Error()+"\r\n"))
		return
	}

	// 获取 REST config
	restConfig, err := h.clusterService.GetRESTConfig(uint(clusterID), currentUserID.(uint))
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("获取集群配置失败: "+err.Error()+"\r\n"))
		return
	}

	// 创建临时 debug pod
	debugPodName := fmt.Sprintf("debug-%s-%d", nodeName, time.Now().Unix())
	debugNamespace := "default"

	conn.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("正在创建临时 debug pod: %s...\r\n", debugPodName)))

	// 定义 debug pod（使用 node profile 共享节点命名空间）
	debugPod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      debugPodName,
			Namespace: debugNamespace,
			Labels: map[string]string{
				"app":        "opshub-debug",
				"node":       nodeName,
				"created-by": "opshub",
			},
		},
		Spec: v1.PodSpec{
			// 使用节点亲和性确保调度到目标节点
			NodeName: nodeName,
			// 使用 hostPID 和 hostNetwork 共享节点的进程和网络命名空间
			HostPID:       true,
			HostNetwork:   true,
			RestartPolicy: v1.RestartPolicyNever,
			// 容器配置
			Containers: []v1.Container{
				{
					Name:    "debug",
					Image:   "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/nicolaka/netshoot:latest",
					Command: []string{"/bin/bash"},
					Args:    []string{"-c", "sleep 3600"}, // 保持运行
					Stdin:   true,
					TTY:     true,
					// 安全上下文
					SecurityContext: &v1.SecurityContext{
						Privileged: func() *bool { b := true; return &b }(),
					},
				},
			},
			//容忍所有污点，确保可以调度到任何节点
			Tolerations: []v1.Toleration{
				{
					Operator: v1.TolerationOpExists,
				},
			},
		},
	}

	// 创建 debug pod
	createdPod, err := clientset.CoreV1().Pods(debugNamespace).Create(c.Request.Context(), debugPod, metav1.CreateOptions{})
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("创建 debug pod 失败: "+err.Error()+"\r\n"))
		return
	}

	fmt.Printf("🐚 Created debug pod: %s/%s\n", debugNamespace, createdPod.Name)
	conn.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("Debug pod 创建成功，等待启动...\r\n")))

	// 等待 pod 启动（最多等待30秒）
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	err = h.waitForPodReady(ctx, clientset, debugNamespace, debugPodName, conn)
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("等待 debug pod 启动失败: "+err.Error()+"\r\n"))
		// 清理 pod
		clientset.CoreV1().Pods(debugNamespace).Delete(ctx, debugPodName, metav1.DeleteOptions{})
		return
	}

	conn.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("已连接到节点 %s\r\n\r\n", nodeName)))

	// 确保在连接关闭时清理 pod
	defer func() {
		fmt.Printf("🐚 Cleaning up debug pod: %s/%s\n", debugNamespace, debugPodName)
		clientset.CoreV1().Pods(debugNamespace).Delete(context.Background(), debugPodName, metav1.DeleteOptions{})
	}()

	// 构造 exec URL
	serverURL, err := url.Parse(restConfig.Host)
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("解析集群 URL 失败: "+err.Error()+"\r\n"))
		return
	}

	// 构造 query 参数
	query := url.Values{}
	query.Set("container", "debug")
	query.Set("stdin", "true")
	query.Set("stdout", "true")
	query.Set("stderr", "true")
	query.Set("tty", "true")

	// 使用 nsenter 进入节点根命名空间
	query.Add("command", "/bin/bash")
	query.Add("command", "-c")
	query.Add("command", "nsenter -t 1 -m -u -i -n -p -- /bin/bash || /bin/bash")

	execURL := &url.URL{
		Scheme:   serverURL.Scheme,
		Host:     serverURL.Host,
		Path:     fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/exec", debugNamespace, debugPodName),
		RawQuery: query.Encode(),
	}

	fmt.Printf("🐚 Exec URL: %s\n", execURL.String())

	// 创建 SPDY executor
	executor, err := remotecommand.NewSPDYExecutor(restConfig, "POST", execURL)
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("创建 executor 失败: "+err.Error()+"\r\n"))
		return
	}

	// 创建 WebSocket 读写器
	wsReader := &WebSocketReader{
		conn: conn,
		data: make(chan []byte, 256),
	}
	wsWriter := &WebSocketWriter{conn: conn}

	// 处理 WebSocket 消息
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				fmt.Printf("🐚 WebSocket read error: %v\n", err)
				return
			}
			wsReader.data <- data
		}
	}()

	// 发送初始消息
	conn.WriteMessage(websocket.TextMessage, []byte("连接成功，正在初始化 shell...\r\n"))

	// 启动 exec 会话，使用 chroot 或 nsenter 进入节点 shell
	// 注意：这里需要容器有足够权限（特权容器），通常使用 kube-system 的 Pod
	streamOptions := remotecommand.StreamOptions{
		Stdin:  wsReader,
		Stdout: wsWriter,
		Stderr: wsWriter,
		Tty:    true,
	}

	// 执行远程命令（命令已在 URL query 参数中指定）
	err = executor.Stream(streamOptions)
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("Shell 执行失败: "+err.Error()+"\r\n"))
		fmt.Printf("🐚 Shell execution error: %v\n", err)
	}

	<-done
	fmt.Printf("🐚 WebSocket shell disconnected from node %s\n", nodeName)
}

// WebSocketReader 实现 io.Reader 接口
type WebSocketReader struct {
	conn *websocket.Conn
	data chan []byte
}

func (r *WebSocketReader) Read(p []byte) (int, error) {
	data, ok := <-r.data
	if !ok {
		return 0, io.EOF
	}
	n := copy(p, data)
	return n, nil
}

// WebSocketWriter 实现 io.Writer 接口
type WebSocketWriter struct {
	conn *websocket.Conn
}

func (w *WebSocketWriter) Write(p []byte) (int, error) {
	err := w.conn.WriteMessage(websocket.TextMessage, p)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

// waitForPodReady 等待 Pod 准备就绪
func (h *ResourceHandler) waitForPodReady(ctx context.Context, clientset *kubernetes.Clientset, namespace, podName string, conn *websocket.Conn) error {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			pod, err := clientset.CoreV1().Pods(namespace).Get(ctx, podName, metav1.GetOptions{})
			if err != nil {
				return fmt.Errorf("获取 pod 状态失败: %w", err)
			}

			switch pod.Status.Phase {
			case v1.PodRunning:
				// 检查容器是否就绪
				for _, cs := range pod.Status.ContainerStatuses {
					if !cs.Ready {
						// 容器还未就绪，继续等待
						goto continueWait
					}
				}
				fmt.Printf("🐚 Pod %s/%s is ready\n", namespace, podName)
				return nil
			case v1.PodFailed, v1.PodSucceeded:
				return fmt.Errorf("pod %s/%s 处于 %s 状态", namespace, podName, pod.Status.Phase)
			}
		}
	continueWait:
	}
}

// GetCloudTTYStatus 检查 CloudTTY 是否已安装
func (h *ResourceHandler) GetCloudTTYStatus(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID.(uint))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"data":    gin.H{"installed": false},
			"message": "获取集群客户端失败",
		})
		return
	}

	// 检查 CloudTTY deployment 是否存在
	// 尝试多个可能的deployment名称
	deployments := []string{
		"cloudtty-operator-controller-manager",
		"cloudtty-controller-manager",
	}
	installed := false
	for _, deployName := range deployments {
		_, err = clientset.AppsV1().Deployments("cloudtty-system").Get(c.Request.Context(), deployName, metav1.GetOptions{})
		if err == nil {
			installed = true
			fmt.Printf("✅ [GetCloudTTYStatus] CloudTTY 已安装，找到 Deployment: %s\n", deployName)
			break
		}
	}

	if !installed {
		fmt.Printf("❌ [GetCloudTTYStatus] CloudTTY 未安装，尝试的 Deployment: %v\n", deployments)
		c.JSON(http.StatusOK, gin.H{
			"code": 0,
			"data": gin.H{"installed": false},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{"installed": true},
	})
}

// DeployCloudTTY 部署 CloudTTY
func (h *ResourceHandler) DeployCloudTTY(c *gin.Context) {
	var req struct {
		ClusterID int `json:"clusterId" binding:"required"`
	}

	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "参数错误",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败",
		})
		return
	}

	// 创建 cloudtty-system 命名空间
	ns := &v1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "cloudtty-system",
			Labels: map[string]string{
				"name": "cloudtty-system",
			},
		},
	}

	_, err = clientset.CoreV1().Namespaces().Create(c.Request.Context(), ns, metav1.CreateOptions{})
	if err != nil && !strings.Contains(err.Error(), "already exists") {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "创建命名空间失败: " + err.Error(),
		})
		return
	}

	// CloudTTY CRD 定义（如果需要）
	// 注意：实际部署 CloudTTY 需要使用 kubectl apply 或者 helm
	// 这里提供一个简化版本，实际应该使用 CloudTTY 官方安装方式

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "CloudTTY 部署功能需要使用官方 helm chart 或 kubectl manifest",
		"data": gin.H{
			"note": "请使用以下命令部署 CloudTTY:",
			"commands": []string{
				"helm repo add cloudtty https://cloudtty.github.io/cloudtty",
				"helm repo update",
				"helm install cloudtty cloudtty/cloudtty -n cloudtty-system --create-namespace",
			},
		},
	})
}

// GetCloudTTYService 获取 CloudTTY 服务信息
func (h *ResourceHandler) GetCloudTTYService(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取 clientset（用于获取节点信息）
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID.(uint))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败",
		})
		return
	}

	// 获取 REST config（无需本机安装 kubectl，直接使用 client-go dynamic 客户端查询 CRD）
	restConfig, err := h.clusterService.GetRESTConfig(uint(clusterID), currentUserID.(uint))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群配置失败: " + err.Error(),
		})
		return
	}

	dynClient, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "创建动态客户端失败: " + err.Error(),
		})
		return
	}

	cloudShellGVR := schema.GroupVersionResource{
		Group:    "cloudshell.cloudtty.io",
		Version:  "v1alpha1",
		Resource: "cloudshells",
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	list, err := dynClient.Resource(cloudShellGVR).Namespace("cloudtty-system").List(ctx, metav1.ListOptions{})
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"data":    nil,
			"message": fmt.Sprintf("查询 CloudTTY CloudShell 失败（请确认集群已部署 CloudTTY CRD 及实例）: %v", err),
		})
		return
	}

	if len(list.Items) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"data":    nil,
			"message": "cloudtty-system 命名空间下未找到 CloudShell 实例",
		})
		return
	}

	// 优先挑选已就绪且 AccessURL 非空的 CloudShell 实例，否则回退首个实例以便提示具体状态
	var selectedPhase string
	var selectedAccessURL string
	for i, item := range list.Items {
		phase, _, _ := unstructured.NestedString(item.Object, "status", "phase")
		accessURL, _, _ := unstructured.NestedString(item.Object, "status", "accessURL")
		if i == 0 {
			selectedPhase = phase
			selectedAccessURL = accessURL
		}
		if (phase == "Ready" || phase == "Complete") && strings.TrimSpace(accessURL) != "" {
			selectedPhase = phase
			selectedAccessURL = accessURL
			break
		}
	}

	if selectedPhase != "Ready" && selectedPhase != "Complete" {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"data":    nil,
			"message": fmt.Sprintf("CloudTTY cloudshell 状态未就绪: %s", selectedPhase),
		})
		return
	}

	rawAccessURL := strings.TrimSpace(selectedAccessURL)
	if rawAccessURL == "" {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"data":    nil,
			"message": "CloudTTY cloudshell AccessURL 为空",
		})
		return
	}

	// 兼容 "IP:PORT" 或 "http://IP:PORT/path" 格式
	parseTarget := rawAccessURL
	if !strings.Contains(parseTarget, "://") {
		parseTarget = "http://" + parseTarget
	}
	parsedURL, parseErr := url.Parse(parseTarget)
	nodePort := ""
	if parseErr == nil {
		nodePort = parsedURL.Port()
	}
	if parseErr != nil || nodePort == "" {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"data":    nil,
			"message": fmt.Sprintf("CloudTTY AccessURL 格式错误: %s", rawAccessURL),
		})
		return
	}
	accessPath := parsedURL.Path
	if accessPath == "" {
		accessPath = "/"
	}

	// 获取集群节点列表，优先选择 Ready 节点的 InternalIP
	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取节点列表失败",
		})
		return
	}

	if len(nodes.Items) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"data":    nil,
			"message": "集群中没有可用节点",
		})
		return
	}

	var nodeIP string
	for _, n := range nodes.Items {
		isReady := false
		for _, cond := range n.Status.Conditions {
			if cond.Type == v1.NodeReady && cond.Status == v1.ConditionTrue {
				isReady = true
				break
			}
		}
		if !isReady {
			continue
		}
		for _, addr := range n.Status.Addresses {
			if addr.Type == v1.NodeInternalIP && addr.Address != "" {
				nodeIP = addr.Address
				break
			}
		}
		if nodeIP != "" {
			break
		}
	}

	if nodeIP == "" {
		for _, n := range nodes.Items {
			for _, addr := range n.Status.Addresses {
				if addr.Type == v1.NodeInternalIP && addr.Address != "" {
					nodeIP = addr.Address
					break
				}
			}
			if nodeIP != "" {
				break
			}
		}
	}

	if nodeIP == "" {
		for _, n := range nodes.Items {
			if len(n.Status.Addresses) > 0 && n.Status.Addresses[0].Address != "" {
				nodeIP = n.Status.Addresses[0].Address
				break
			}
		}
	}

	if nodeIP == "" {
		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"data":    nil,
			"message": "集群节点未上报可用 IP 地址",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{
			"nodeIP":    nodeIP,
			"port":      nodePort,
			"type":      "NodePort",
			"path":      accessPath,
			"installed": true,
			"ready":     true,
		},
	})
}

// CreateCloudTTYService 创建 CloudTTY Service
func (h *ResourceHandler) CreateCloudTTYService(c *gin.Context) {
	var req struct {
		ClusterID int `json:"clusterId" binding:"required"`
	}

	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "参数错误",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID.(uint))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败",
		})
		return
	}

	// 获取一个节点IP
	nodes, err := clientset.CoreV1().Nodes().List(c.Request.Context(), metav1.ListOptions{})
	if err != nil || len(nodes.Items) == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取节点列表失败",
		})
		return
	}
	nodeIP := nodes.Items[0].Status.Addresses[0].Address

	// 创建CloudTTY Service
	svc := &v1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cloudtty",
			Namespace: "cloudtty-system",
			Labels: map[string]string{
				"app": "cloudtty",
			},
		},
		Spec: v1.ServiceSpec{
			Type: v1.ServiceTypeNodePort,
			Ports: []v1.ServicePort{
				{
					Port:       80,
					TargetPort: intstr.IntOrString{IntVal: 30000},
					NodePort:   30000,
				},
			},
			Selector: map[string]string{
				"app": "cloudtty",
			},
		},
	}

	_, err = clientset.CoreV1().Services("cloudtty-system").Create(c.Request.Context(), svc, metav1.CreateOptions{})
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			c.JSON(http.StatusOK, gin.H{
				"code":    0,
				"message": "CloudTTY Service已存在",
				"data": gin.H{
					"nodeIP": nodeIP,
					"port":   30000,
					"path":   "/cloudtty",
				},
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "创建Service失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("✅ Created CloudTTY Service: %s:%d\n", nodeIP, 30000)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "CloudTTY Service创建成功",
		"data": gin.H{
			"nodeIP": nodeIP,
			"port":   30000,
			"path":   "/cloudtty",
		},
	})
}

// WorkloadInfo 工作负载信息
type WorkloadInfo struct {
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	Type        string            `json:"type"`
	Labels      map[string]string `json:"labels"`
	ReadyPods   int32             `json:"readyPods"`
	DesiredPods int32             `json:"desiredPods"`
	Requests    *ResourceInfo     `json:"requests,omitempty"`
	Limits      *ResourceInfo     `json:"limits,omitempty"`
	Images      []string          `json:"images,omitempty"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
	// DaemonSet 专用字段
	CurrentScheduled *int32 `json:"currentScheduled,omitempty"`
	DesiredScheduled *int32 `json:"desiredScheduled,omitempty"`
	// Job 专用字段
	Status   *string `json:"status,omitempty"`
	Duration *string `json:"duration,omitempty"`
	// CronJob 专用字段
	Schedule         *string `json:"schedule,omitempty"`
	LastScheduleTime *string `json:"lastScheduleTime,omitempty"`
	Suspended        *bool   `json:"suspended,omitempty"`
	// Pod 专用字段
	Containers   *string `json:"containers,omitempty"`
	CPU          *string `json:"cpu,omitempty"`
	Memory       *string `json:"memory,omitempty"`
	PodStatus    *string `json:"podStatus,omitempty"`
	RestartCount *int32  `json:"restartCount,omitempty"`
	PodIP        *string `json:"podIP,omitempty"`
	Node         *string `json:"node,omitempty"`
}

// ResourceInfo 资源信息
type ResourceInfo struct {
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
}

// GetWorkloads 获取工作负载列表
// @Summary 获取工作负载列表
// @Description 获取所有类型的工作负载（Deployment、StatefulSet、DaemonSet、Job、CronJob、Pod）
// @Tags Kubernetes/工作负载
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string false "命名空间"
// @Param kind query string false "工作负载类型"
// @Success 200 {object} map[string]interface{} "工作负载列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/workloads [get]
func (h *ResourceHandler) GetWorkloads(c *gin.Context) {
	// 获取参数
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	workloadType := c.Query("type")   // Deployment, StatefulSet, DaemonSet, Job, CronJob, Pod
	namespace := c.Query("namespace") // 命名空间过滤
	statusFilter := strings.TrimSpace(c.Query("status")) // 状态过滤 (如 Running, Pending, CrashLoopBackOff 等)

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("📊 [GetWorkloads] 用户 %d 查询集群 %d 的工作负载列表, 类型: %s, 命名空间: %s, 状态: %s\n",
		currentUserID, clusterID, workloadType, namespace, statusFilter)

	var workloads []WorkloadInfo
	ctx := c.Request.Context()

	// 根据类型查询不同的工作负载
	if workloadType == "" || workloadType == "Deployment" {
		// 获取 Deployments
		deployments, err := clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
		if err == nil {
			for _, deploy := range deployments.Items {
				workload := h.convertDeploymentToWorkload(&deploy)
				workloads = append(workloads, workload)
			}
		}
	}

	if workloadType == "" || workloadType == "StatefulSet" {
		// 获取 StatefulSets
		stsList, err := clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
		if err == nil {
			for _, sts := range stsList.Items {
				workload := h.convertStatefulSetToWorkload(&sts)
				workloads = append(workloads, workload)
			}
		}
	}

	if workloadType == "" || workloadType == "DaemonSet" {
		// 获取 DaemonSets
		dsList, err := clientset.AppsV1().DaemonSets(namespace).List(ctx, metav1.ListOptions{})
		if err == nil {
			for _, ds := range dsList.Items {
				workload := h.convertDaemonSetToWorkload(&ds)
				workloads = append(workloads, workload)
			}
		}
	}

	if workloadType == "" || workloadType == "Job" {
		// 获取 Jobs
		jobList, err := clientset.BatchV1().Jobs(namespace).List(ctx, metav1.ListOptions{})
		if err == nil {
			for _, job := range jobList.Items {
				workload := h.convertJobToWorkload(&job)
				if statusFilter != "" && workload.Status != nil {
					if !strings.EqualFold(*workload.Status, statusFilter) {
						continue
					}
				}
				workloads = append(workloads, workload)
			}
		}
	}

	if workloadType == "" || workloadType == "CronJob" {
		// 获取 CronJobs
		cronJobList, err := clientset.BatchV1().CronJobs(namespace).List(ctx, metav1.ListOptions{})
		if err == nil {
			for _, cronJob := range cronJobList.Items {
				workload := h.convertCronJobToWorkload(&cronJob)
				workloads = append(workloads, workload)
			}
		}
	}

	if workloadType == "" || workloadType == "Pod" {
		// 获取 Pods
		podList, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
		if err == nil {
			for _, pod := range podList.Items {
				detailedStatus := calculatePodDetailedStatus(&pod)
				if statusFilter != "" && !matchesPodStatus(&pod, detailedStatus, statusFilter) {
					continue
				}
				workload := h.convertPodToWorkload(&pod)
				workloads = append(workloads, workload)
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    workloads,
	})
}

// convertDeploymentToWorkload 将 Deployment 转换为 WorkloadInfo
func (h *ResourceHandler) convertDeploymentToWorkload(deploy *appsv1.Deployment) WorkloadInfo {
	// 计算 Pod 数量
	readyPods := deploy.Status.ReadyReplicas
	desiredPods := int32(0)
	if deploy.Spec.Replicas != nil {
		desiredPods = *deploy.Spec.Replicas
	}

	// 获取镜像和资源信息
	var images []string
	var requests, limits *ResourceInfo

	if len(deploy.Spec.Template.Spec.Containers) > 0 {
		for _, container := range deploy.Spec.Template.Spec.Containers {
			images = append(images, container.Image)
		}
		requests, limits = h.getResourceInfo(deploy.Spec.Template.Spec.Containers)
	}

	return WorkloadInfo{
		Name:        deploy.Name,
		Namespace:   deploy.Namespace,
		Type:        "Deployment",
		Labels:      deploy.Labels,
		ReadyPods:   readyPods,
		DesiredPods: desiredPods,
		Requests:    requests,
		Limits:      limits,
		Images:      images,
		CreatedAt:   deploy.CreationTimestamp.Format("2006-01-02 15:04:05"),
		UpdatedAt:   deploy.CreationTimestamp.Format("2006-01-02 15:04:05"),
	}
}

// convertStatefulSetToWorkload 将 StatefulSet 转换为 WorkloadInfo
func (h *ResourceHandler) convertStatefulSetToWorkload(sts *appsv1.StatefulSet) WorkloadInfo {
	readyPods := sts.Status.ReadyReplicas
	desiredPods := int32(0)
	if sts.Spec.Replicas != nil {
		desiredPods = *sts.Spec.Replicas
	}

	var images []string
	var requests, limits *ResourceInfo

	if len(sts.Spec.Template.Spec.Containers) > 0 {
		for _, container := range sts.Spec.Template.Spec.Containers {
			images = append(images, container.Image)
		}
		requests, limits = h.getResourceInfo(sts.Spec.Template.Spec.Containers)
	}

	return WorkloadInfo{
		Name:        sts.Name,
		Namespace:   sts.Namespace,
		Type:        "StatefulSet",
		Labels:      sts.Labels,
		ReadyPods:   readyPods,
		DesiredPods: desiredPods,
		Requests:    requests,
		Limits:      limits,
		Images:      images,
		CreatedAt:   sts.CreationTimestamp.Format("2006-01-02 15:04:05"),
		UpdatedAt:   sts.CreationTimestamp.Format("2006-01-02 15:04:05"),
	}
}

// convertDaemonSetToWorkload 将 DaemonSet 转换为 WorkloadInfo
func (h *ResourceHandler) convertDaemonSetToWorkload(ds *appsv1.DaemonSet) WorkloadInfo {
	readyPods := ds.Status.NumberReady
	desiredPods := ds.Status.DesiredNumberScheduled
	currentScheduled := ds.Status.CurrentNumberScheduled
	desiredScheduled := ds.Status.DesiredNumberScheduled

	var images []string
	var requests, limits *ResourceInfo

	if len(ds.Spec.Template.Spec.Containers) > 0 {
		for _, container := range ds.Spec.Template.Spec.Containers {
			images = append(images, container.Image)
		}
		requests, limits = h.getResourceInfo(ds.Spec.Template.Spec.Containers)
	}

	return WorkloadInfo{
		Name:             ds.Name,
		Namespace:        ds.Namespace,
		Type:             "DaemonSet",
		Labels:           ds.Labels,
		ReadyPods:        readyPods,
		DesiredPods:      desiredPods,
		Requests:         requests,
		Limits:           limits,
		Images:           images,
		CreatedAt:        ds.CreationTimestamp.Format("2006-01-02 15:04:05"),
		UpdatedAt:        ds.CreationTimestamp.Format("2006-01-02 15:04:05"),
		CurrentScheduled: &currentScheduled,
		DesiredScheduled: &desiredScheduled,
	}
}

// convertJobToWorkload 将 Job 转换为 WorkloadInfo
func (h *ResourceHandler) convertJobToWorkload(job *batchv1.Job) WorkloadInfo {
	readyPods := job.Status.Succeeded
	desiredPods := *job.Spec.Parallelism

	// 计算Job状态
	status := "Running"
	if job.Status.Succeeded > 0 && job.Status.Succeeded >= *job.Spec.Completions {
		status = "Succeeded"
	} else if job.Status.Failed > 0 {
		status = "Failed"
	} else if job.Status.Active > 0 {
		status = "Running"
	}

	// 计算耗时
	var duration *string
	if job.Status.StartTime != nil {
		if job.Status.CompletionTime != nil {
			// 已完成
			dur := job.Status.CompletionTime.Sub(job.Status.StartTime.Time)
			durStr := formatDuration(dur)
			duration = &durStr
		} else {
			// 进行中
			dur := time.Since(job.Status.StartTime.Time)
			durStr := formatDuration(dur)
			duration = &durStr
		}
	}

	var images []string
	var requests, limits *ResourceInfo

	if len(job.Spec.Template.Spec.Containers) > 0 {
		for _, container := range job.Spec.Template.Spec.Containers {
			images = append(images, container.Image)
		}
		requests, limits = h.getResourceInfo(job.Spec.Template.Spec.Containers)
	}

	return WorkloadInfo{
		Name:        job.Name,
		Namespace:   job.Namespace,
		Type:        "Job",
		Labels:      job.Labels,
		ReadyPods:   readyPods,
		DesiredPods: desiredPods,
		Requests:    requests,
		Limits:      limits,
		Images:      images,
		CreatedAt:   job.CreationTimestamp.Format("2006-01-02 15:04:05"),
		UpdatedAt:   job.CreationTimestamp.Format("2006-01-02 15:04:05"),
		Status:      &status,
		Duration:    duration,
	}
}

// convertCronJobToWorkload 将 CronJob 转换为 WorkloadInfo
func (h *ResourceHandler) convertCronJobToWorkload(cronJob *batchv1.CronJob) WorkloadInfo {
	var images []string
	var requests, limits *ResourceInfo

	if len(cronJob.Spec.JobTemplate.Spec.Template.Spec.Containers) > 0 {
		for _, container := range cronJob.Spec.JobTemplate.Spec.Template.Spec.Containers {
			images = append(images, container.Image)
		}
		requests, limits = h.getResourceInfo(cronJob.Spec.JobTemplate.Spec.Template.Spec.Containers)
	}

	// 调度表达式
	schedule := cronJob.Spec.Schedule

	// 最后调度时间
	var lastScheduleTime *string
	if cronJob.Status.LastScheduleTime != nil {
		t := cronJob.Status.LastScheduleTime.Format("2006-01-02 15:04:05")
		lastScheduleTime = &t
	}

	// 暂停状态
	suspended := cronJob.Spec.Suspend != nil && *cronJob.Spec.Suspend

	return WorkloadInfo{
		Name:             cronJob.Name,
		Namespace:        cronJob.Namespace,
		Type:             "CronJob",
		Labels:           cronJob.Labels,
		ReadyPods:        0,
		DesiredPods:      0,
		Requests:         requests,
		Limits:           limits,
		Images:           images,
		CreatedAt:        cronJob.CreationTimestamp.Format("2006-01-02 15:04:05"),
		UpdatedAt:        cronJob.CreationTimestamp.Format("2006-01-02 15:04:05"),
		Schedule:         &schedule,
		LastScheduleTime: lastScheduleTime,
		Suspended:        &suspended,
	}
}

// calculatePodDetailedStatus 计算 Pod 的详细运行状态（包含容器等待与终止原因，如 CrashLoopBackOff/ImagePullBackOff 等）
func calculatePodDetailedStatus(pod *v1.Pod) string {
	if pod == nil {
		return "Unknown"
	}

	// 1. 如果有删除时间戳，说明正在被终止
	if pod.DeletionTimestamp != nil {
		return "Terminating"
	}

	// 2. 检查 InitContainers 的异常
	for _, cs := range pod.Status.InitContainerStatuses {
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			return cs.State.Waiting.Reason
		}
		if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
			if cs.State.Terminated.Reason != "" {
				return cs.State.Terminated.Reason
			}
			return "Init:Error"
		}
	}

	// 3. 检查常规容器状态（优先检测等待/异常终止原因，如 CrashLoopBackOff、ImagePullBackOff、OOMKilled 等）
	hasRunning := false
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			return cs.State.Waiting.Reason
		}
		if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
			if cs.State.Terminated.Reason != "" {
				return cs.State.Terminated.Reason
			}
			return "Error"
		}
		if cs.State.Running != nil {
			hasRunning = true
		}
	}

	// 4. 所有容器都执行成功
	if pod.Status.Phase == v1.PodSucceeded {
		return "Completed"
	}

	// 5. 使用 Pod Phase
	if pod.Status.Phase != "" {
		return string(pod.Status.Phase)
	}

	if hasRunning {
		return "Running"
	}

	return "Unknown"
}

// matchesPodStatus 检查 Pod 是否匹配状态过滤条件
func matchesPodStatus(pod *v1.Pod, detailedStatus string, filter string) bool {
	if filter == "" {
		return true
	}
	filter = strings.TrimSpace(filter)

	// 1. 完全不区分大小写匹配详细状态 (e.g. CrashLoopBackOff, ImagePullBackOff, Running, Pending)
	if strings.EqualFold(detailedStatus, filter) {
		return true
	}

	// 2. 完全不区分大小写匹配 Pod.Status.Phase
	if strings.EqualFold(string(pod.Status.Phase), filter) {
		return true
	}

	// 3. 如果筛选 Completed，也匹配 Succeeded；反之亦然
	if strings.EqualFold(filter, "Completed") && strings.EqualFold(string(pod.Status.Phase), "Succeeded") {
		return true
	}
	if strings.EqualFold(filter, "Succeeded") && strings.EqualFold(detailedStatus, "Completed") {
		return true
	}

	// 4. 模糊或别名匹配（如筛选 Failed / Error 时，包含各类 BackOff、Error、OOMKilled 等）
	if strings.EqualFold(filter, "Failed") || strings.EqualFold(filter, "Error") {
		lowerStatus := strings.ToLower(detailedStatus)
		if strings.Contains(lowerStatus, "backoff") ||
			strings.Contains(lowerStatus, "error") ||
			strings.Contains(lowerStatus, "err") ||
			strings.Contains(lowerStatus, "fail") ||
			detailedStatus == "OOMKilled" ||
			pod.Status.Phase == v1.PodFailed {
			return true
		}
	}

	return false
}

// convertPodToWorkload 将 Pod 转换为 WorkloadInfo
func (h *ResourceHandler) convertPodToWorkload(pod *v1.Pod) WorkloadInfo {
	// 计算 Pod 就绪状态
	readyPods := int32(0)
	if pod.Status.Phase == "Running" {
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Ready {
				readyPods++
			}
		}
	}

	var images []string
	var requests, limits *ResourceInfo

	// 获取容器名称
	containerNames := make([]string, 0, len(pod.Spec.Containers))
	if len(pod.Spec.Containers) > 0 {
		for _, container := range pod.Spec.Containers {
			images = append(images, container.Image)
			containerNames = append(containerNames, container.Name)
		}
		requests, limits = h.getResourceInfo(pod.Spec.Containers)
	}

	// 容器信息
	containers := ""
	if len(containerNames) > 0 {
		containers = fmt.Sprintf("%d/%d", len(containerNames), len(pod.Spec.Containers))
	}

	// CPU/内存
	var cpu, memory *string
	if requests != nil {
		cpu = &requests.CPU
		memory = &requests.Memory
	} else if limits != nil {
		cpu = &limits.CPU
		memory = &limits.Memory
	}

	// Pod 状态 - 计算包含容器级详细异常的原因
	podStatus := calculatePodDetailedStatus(pod)

	// 重启次数
	var restartCount int32
	for _, cs := range pod.Status.ContainerStatuses {
		restartCount += cs.RestartCount
	}

	// Pod IP
	podIP := pod.Status.PodIP

	// 调度节点
	node := pod.Spec.NodeName

	return WorkloadInfo{
		Name:         pod.Name,
		Namespace:    pod.Namespace,
		Type:         "Pod",
		Labels:       pod.Labels,
		ReadyPods:    readyPods,
		DesiredPods:  1, // Pod 始终期望 1 个副本（自身）
		Requests:     requests,
		Limits:       limits,
		Images:       images,
		CreatedAt:    pod.CreationTimestamp.Format("2006-01-02 15:04:05"),
		UpdatedAt:    pod.CreationTimestamp.Format("2006-01-02 15:04:05"),
		Containers:   &containers,
		CPU:          cpu,
		Memory:       memory,
		PodStatus:    &podStatus,
		RestartCount: &restartCount,
		PodIP:        &podIP,
		Node:         &node,
	}
}

// getResourceInfo 获取容器的资源信息
func (h *ResourceHandler) getResourceInfo(containers []v1.Container) (requests, limits *ResourceInfo) {
	var totalCPUReq, totalMemReq int64
	var totalCPULim, totalMemLim int64

	for _, container := range containers {
		if container.Resources.Requests != nil {
			totalCPUReq += container.Resources.Requests.Cpu().MilliValue()
			totalMemReq += container.Resources.Requests.Memory().Value()
		}
		if container.Resources.Limits != nil {
			totalCPULim += container.Resources.Limits.Cpu().MilliValue()
			totalMemLim += container.Resources.Limits.Memory().Value()
		}
	}

	if totalCPUReq > 0 || totalMemReq > 0 {
		requests = &ResourceInfo{
			CPU:    formatCPU(totalCPUReq),
			Memory: formatMemory(totalMemReq),
		}
	}

	if totalCPULim > 0 || totalMemLim > 0 {
		limits = &ResourceInfo{
			CPU:    formatCPU(totalCPULim),
			Memory: formatMemory(totalMemLim),
		}
	}

	return requests, limits
}

// formatCPU 格式化 CPU
func formatCPU(milliValue int64) string {
	if milliValue == 0 {
		return ""
	}
	if milliValue < 1000 {
		return fmt.Sprintf("%dm", milliValue)
	}
	return fmt.Sprintf("%.2f", float64(milliValue)/1000)
}

// formatMemory 格式化内存
func formatMemory(bytes int64) string {
	if bytes == 0 {
		return ""
	}

	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
		TB = 1024 * GB
	)

	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.2fTi", float64(bytes)/float64(TB))
	case bytes >= GB:
		return fmt.Sprintf("%.2fGi", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.2fMi", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.2fKi", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d", bytes)
	}
}

// formatDuration 格式化时间间隔
func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	} else if d < time.Hour {
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	} else if d < 24*time.Hour {
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	} else {
		return fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
	}
}

// GetWorkloadYAMLRequest 获取工作负载YAML请求
type GetWorkloadYAMLRequest struct {
	ClusterID int    `form:"clusterId" binding:"required"`
	Type      string `form:"type" binding:"required"` // Deployment, StatefulSet, DaemonSet, Job, CronJob
}

// GetWorkloadYAML 获取工作负载YAML
func (h *ResourceHandler) GetWorkloadYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	// 从 query 参数获取集群ID和类型
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	workloadType := c.Query("type")
	if workloadType == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少工作负载类型参数",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	fmt.Printf("🔍 DEBUG [GetWorkloadYAML]: namespace=%s, name=%s, clusterID=%d, userID=%d, type=%s\n",
		namespace, name, clusterID, currentUserID, workloadType)

	// 获取clientset（修复参数顺序：clusterID 在前，userID 在后）
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 根据类型获取资源
	var obj interface{}
	switch workloadType {
	case "Deployment":
		deployment, err := clientset.AppsV1().Deployments(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "获取Deployment失败: " + err.Error(),
			})
			return
		}
		obj = deployment
	case "StatefulSet":
		statefulset, err := clientset.AppsV1().StatefulSets(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "获取StatefulSet失败: " + err.Error(),
			})
			return
		}
		obj = statefulset
	case "DaemonSet":
		daemonset, err := clientset.AppsV1().DaemonSets(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "获取DaemonSet失败: " + err.Error(),
			})
			return
		}
		obj = daemonset
	case "Job":
		job, err := clientset.BatchV1().Jobs(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "获取Job失败: " + err.Error(),
			})
			return
		}
		obj = job
	case "CronJob":
		cronjob, err := clientset.BatchV1().CronJobs(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "获取CronJob失败: " + err.Error(),
			})
			return
		}
		obj = cronjob
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "不支持的工作负载类型: " + workloadType,
		})
		return
	}

	// 清理对象（移除 managedFields 和 status 等不需要的字段）
	cleanedObj := cleanWorkloadForYAML(obj, workloadType)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"items": cleanedObj,
		},
	})
}

// GetWorkloadDetail 获取工作负载详情
func (h *ResourceHandler) GetWorkloadDetail(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	workloadType := c.Query("type")
	if workloadType == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少工作负载类型参数",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败",
		})
		return
	}

	var workload interface{}
	switch workloadType {
	case "Deployment":
		deployment, err := clientset.AppsV1().Deployments(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			HandleK8sError(c, err, "Deployment")
			return
		}
		workload = deployment
	case "StatefulSet":
		sts, err := clientset.AppsV1().StatefulSets(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			HandleK8sError(c, err, "StatefulSet")
			return
		}
		workload = sts
	case "DaemonSet":
		ds, err := clientset.AppsV1().DaemonSets(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			HandleK8sError(c, err, "DaemonSet")
			return
		}
		workload = ds
	case "Job":
		job, err := clientset.BatchV1().Jobs(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			HandleK8sError(c, err, "Job")
			return
		}
		workload = job
	case "CronJob":
		cronjob, err := clientset.BatchV1().CronJobs(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			HandleK8sError(c, err, "CronJob")
			return
		}
		workload = cronjob
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "不支持的工作负载类型",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"items": []interface{}{workload},
		},
	})
}

// GetWorkloadReplicaSets 获取工作负载的ReplicaSet列表
func (h *ResourceHandler) GetWorkloadReplicaSets(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败",
		})
		return
	}

	// 获取该工作负载的所有ReplicaSet
	labelSelector := fmt.Sprintf("app=%s", name)
	replicaSets, err := clientset.AppsV1().ReplicaSets(namespace).List(c.Request.Context(), metav1.ListOptions{
		LabelSelector: labelSelector,
	})
	if err != nil {
		HandleK8sError(c, err, "ReplicaSet")
		return
	}

	// 转换为通用格式
	var items []interface{}
	for _, rs := range replicaSets.Items {
		items = append(items, rs)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"items": items,
		},
	})
}

// GetWorkloadPods 获取工作负载的Pod列表
func (h *ResourceHandler) GetWorkloadPods(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	workloadType := c.Query("type")
	statusFilter := strings.TrimSpace(c.Query("status"))

	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败",
		})
		return
	}

	// 获取工作负载的标签选择器
	var labelSelector string

	switch workloadType {
	case "Deployment":
		deployment, err := clientset.AppsV1().Deployments(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			HandleK8sError(c, err, "Deployment")
			return
		}
		// 构建 label selector
		var selectors []string
		for k, v := range deployment.Spec.Selector.MatchLabels {
			selectors = append(selectors, fmt.Sprintf("%s=%s", k, v))
		}
		labelSelector = strings.Join(selectors, ",")

	case "StatefulSet":
		sts, err := clientset.AppsV1().StatefulSets(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			HandleK8sError(c, err, "StatefulSet")
			return
		}
		var selectors []string
		for k, v := range sts.Spec.Selector.MatchLabels {
			selectors = append(selectors, fmt.Sprintf("%s=%s", k, v))
		}
		labelSelector = strings.Join(selectors, ",")

	case "DaemonSet":
		ds, err := clientset.AppsV1().DaemonSets(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
		if err != nil {
			HandleK8sError(c, err, "DaemonSet")
			return
		}
		var selectors []string
		for k, v := range ds.Spec.Selector.MatchLabels {
			selectors = append(selectors, fmt.Sprintf("%s=%s", k, v))
		}
		labelSelector = strings.Join(selectors, ",")

	default:
		// 默认使用 app=<name>
		labelSelector = fmt.Sprintf("app=%s", name)
	}

	// 获取该工作负载的所有Pod
	pods, err := clientset.CoreV1().Pods(namespace).List(c.Request.Context(), metav1.ListOptions{
		LabelSelector: labelSelector,
	})
	if err != nil {
		HandleK8sError(c, err, "Pod")
		return
	}

	// 转换为通用格式
	var items []interface{}
	for _, pod := range pods.Items {
		if statusFilter != "" && !matchesPodStatus(&pod, calculatePodDetailedStatus(&pod), statusFilter) {
			continue
		}
		items = append(items, pod)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"items": items,
		},
	})
}

// GetWorkloadServices 获取工作负载关联的Service列表
func (h *ResourceHandler) GetWorkloadServices(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败",
		})
		return
	}

	// 获取所有Service
	services, err := clientset.CoreV1().Services(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "Service")
		return
	}

	// 过滤出与该工作负载关联的Service（通过selector匹配）
	var items []interface{}
	for _, svc := range services.Items {
		if svc.Spec.Selector != nil {
			if appName, exists := svc.Spec.Selector["app"]; exists && appName == name {
				items = append(items, svc)
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"items": items,
		},
	})
}

// GetWorkloadIngresses 获取工作负载关联的Ingress列表
func (h *ResourceHandler) GetWorkloadIngresses(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败",
		})
		return
	}

	// 获取所有Ingress
	ingresses, err := clientset.NetworkingV1().Ingresses(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "Ingress")
		return
	}

	// 过滤出与该工作负载关联的Ingress（通过service.name匹配）
	var items []interface{}
	for _, ing := range ingresses.Items {
		for _, rule := range ing.Spec.Rules {
			if rule.HTTP != nil {
				for _, path := range rule.HTTP.Paths {
					serviceName := path.Backend.Service.Name
					if serviceName == name {
						items = append(items, ing)
						break
					}
				}
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"items": items,
		},
	})
}

// UpdateWorkloadYAMLRequest 更新工作负载YAML请求
type UpdateWorkloadYAMLRequest struct {
	ClusterID int    `json:"clusterId" binding:"required"`
	Type      string `json:"type" binding:"required"`
	YAML      string `json:"yaml" binding:"required"`
}

// UpdateWorkloadYAML 更新工作负载YAML
func (h *ResourceHandler) UpdateWorkloadYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	var req UpdateWorkloadYAMLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	fmt.Printf("🔍 DEBUG [UpdateWorkloadYAML]: namespace=%s, name=%s, clusterID=%d, userID=%d, type=%s\n",
		namespace, name, req.ClusterID, currentUserID, req.Type)

	// 获取clientset（修复参数顺序：clusterID 在前，userID 在后）
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析YAML
	var yamlData map[string]interface{}
	if err := yamlUnmarshal([]byte(req.YAML), &yamlData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析YAML失败: " + err.Error(),
		})
		return
	}

	// 验证资源名称
	if metadata, ok := yamlData["metadata"].(map[string]interface{}); ok {
		if yamlName, ok := metadata["name"].(string); ok && yamlName != name {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "YAML中的资源名称与URL中的不一致",
			})
			return
		}
		if yamlNamespace, ok := metadata["namespace"].(string); ok && yamlNamespace != namespace {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "YAML中的命名空间与URL中的不一致",
			})
			return
		}
		// 清除不可变字段，避免更新冲突
		delete(metadata, "uid")
		delete(metadata, "selfLink")
		delete(metadata, "creationTimestamp")
		delete(metadata, "deletionTimestamp")
		delete(metadata, "deletionGracePeriodSeconds")
		delete(metadata, "generation")
		delete(metadata, "resourceVersion")
	}

	// 转换为JSON用于PATCH
	patchData, err := json.Marshal(yamlData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化Patch数据失败: " + err.Error(),
		})
		return
	}

	// 根据类型更新资源
	switch req.Type {
	case "Deployment":
		_, err := clientset.AppsV1().Deployments(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新Deployment失败: " + err.Error(),
			})
			return
		}
	case "StatefulSet":
		_, err := clientset.AppsV1().StatefulSets(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新StatefulSet失败: " + err.Error(),
			})
			return
		}
	case "DaemonSet":
		_, err := clientset.AppsV1().DaemonSets(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新DaemonSet失败: " + err.Error(),
			})
			return
		}
	case "Job":
		_, err := clientset.BatchV1().Jobs(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新Job失败: " + err.Error(),
			})
			return
		}
	case "CronJob":
		_, err := clientset.BatchV1().CronJobs(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新CronJob失败: " + err.Error(),
			})
			return
		}
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "不支持的工作负载类型: " + req.Type,
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true, // 告诉前端需要刷新列表
		},
	})
}

// UpdateWorkloadRequest 更新工作负载请求（所有参数在请求体中）
// UpdateWorkloadRequest 直接接收 Kubernetes 对象
// 从 URL 参数获取 cluster、namespace、type、name，请求体直接是 Kubernetes 对象
type UpdateWorkloadRequest struct {
	// 这些字段从 URL 参数获取，不在请求体中
	Cluster   string
	Namespace string
	Type      string
	Name      string
	// WorkloadData 是请求体，直接是 Kubernetes 对象
	WorkloadData map[string]interface{}
}

// UpdateWorkload 更新工作负载
// URL 参数: cluster, namespace, type, name
// 请求体: 直接是 Kubernetes 对象（Deployment、StatefulSet 等）
func (h *ResourceHandler) UpdateWorkload(c *gin.Context) {
	// 从 URL 参数获取基本信息
	cluster := c.Query("cluster")
	namespace := c.Query("namespace")
	workloadType := c.Query("type")
	name := c.Query("name")

	if cluster == "" || namespace == "" || workloadType == "" || name == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少必要参数: cluster, namespace, type, name",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	fmt.Printf("🔍 DEBUG [UpdateWorkload]: cluster=%s, namespace=%s, name=%s, type=%s, userID=%d\n",
		cluster, namespace, name, workloadType, currentUserID)

	// 根据集群名称获取集群ID（查询数据库）
	var clusterID int
	err := h.db.Raw("SELECT id FROM k8s_clusters WHERE name = ? AND created_by = ? LIMIT 1", cluster, currentUserID).Scan(&clusterID).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群信息失败: " + err.Error(),
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 直接从请求体读取 Kubernetes 对象
	var yamlData map[string]interface{}
	if err := c.ShouldBindJSON(&yamlData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析请求体失败: " + err.Error(),
		})
		return
	}

	// 验证资源名称
	if metadata, ok := yamlData["metadata"].(map[string]interface{}); ok {
		if yamlName, ok := metadata["name"].(string); ok && yamlName != name {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "YAML中的资源名称与URL参数中的不一致",
			})
			return
		}
		if yamlNamespace, ok := metadata["namespace"].(string); ok && yamlNamespace != namespace {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "YAML中的命名空间与请求中的不一致",
			})
			return
		}
	}

	// 转换为JSON用于PATCH
	patchData, err := json.Marshal(yamlData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化Patch数据失败: " + err.Error(),
		})
		return
	}

	// 根据类型更新资源
	// 使用 MergePatchType 而不是 MergePatchType，以支持通过 null 删除字段
	switch workloadType {
	case "Deployment":
		_, err := clientset.AppsV1().Deployments(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新Deployment失败: " + err.Error(),
			})
			return
		}
	case "StatefulSet":
		_, err := clientset.AppsV1().StatefulSets(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新StatefulSet失败: " + err.Error(),
			})
			return
		}
	case "DaemonSet":
		_, err := clientset.AppsV1().DaemonSets(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新DaemonSet失败: " + err.Error(),
			})
			return
		}
	case "Job":
		_, err := clientset.BatchV1().Jobs(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新Job失败: " + err.Error(),
			})
			return
		}
	case "CronJob":
		_, err := clientset.BatchV1().CronJobs(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新CronJob失败: " + err.Error(),
			})
			return
		}
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "不支持的工作负载类型: " + workloadType,
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true, // 告诉前端需要刷新列表
		},
	})
}

// CreateWorkloadFromYAML 从 YAML 创建工作负载
func (h *ResourceHandler) CreateWorkloadFromYAML(c *gin.Context) {
	var req struct {
		ClusterID uint   `json:"clusterId" binding:"required"`
		YAML      string `json:"yaml" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "参数错误: " + err.Error()})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	fmt.Printf("🎯 CreateWorkloadFromYAML: clusterID=%d, userID=%d\n", req.ClusterID, currentUserID)

	// 解析 YAML
	yamlDecoder := k8syaml.NewYAMLOrJSONDecoder(strings.NewReader(req.YAML), 4096)
	var yamlObj map[string]interface{}
	if err := yamlDecoder.Decode(&yamlObj); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "解析 YAML 失败: " + err.Error()})
		return
	}

	// 获取资源类型和元数据
	kind, _ := yamlObj["kind"].(string)
	metadata, _ := yamlObj["metadata"].(map[string]interface{})
	namespace, _ := metadata["namespace"].(string)
	name, _ := metadata["name"].(string)

	if kind == "" || name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "YAML 缺少必要字段 kind 或 metadata.name"})
		return
	}

	// 默认命名空间为 default
	if namespace == "" {
		namespace = "default"
		metadata["namespace"] = namespace
	}

	// 获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), req.ClusterID, currentUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "获取集群客户端失败: " + err.Error()})
		return
	}

	// 转换为 JSON
	jsonData, err := json.Marshal(yamlObj)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "序列化数据失败: " + err.Error()})
		return
	}

	// 根据类型创建资源
	switch kind {
	case "Deployment":
		var deployment appsv1.Deployment
		if err := json.Unmarshal(jsonData, &deployment); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "解析 Deployment 失败: " + err.Error()})
			return
		}
		_, err = clientset.AppsV1().Deployments(namespace).Create(c.Request.Context(), &deployment, metav1.CreateOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "创建 Deployment 失败: " + err.Error()})
			return
		}

	case "StatefulSet":
		var sts appsv1.StatefulSet
		if err := json.Unmarshal(jsonData, &sts); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "解析 StatefulSet 失败: " + err.Error()})
			return
		}
		_, err = clientset.AppsV1().StatefulSets(namespace).Create(c.Request.Context(), &sts, metav1.CreateOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "创建 StatefulSet 失败: " + err.Error()})
			return
		}

	case "DaemonSet":
		var ds appsv1.DaemonSet
		if err := json.Unmarshal(jsonData, &ds); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "解析 DaemonSet 失败: " + err.Error()})
			return
		}
		_, err = clientset.AppsV1().DaemonSets(namespace).Create(c.Request.Context(), &ds, metav1.CreateOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "创建 DaemonSet 失败: " + err.Error()})
			return
		}

	case "Job":
		var job batchv1.Job
		if err := json.Unmarshal(jsonData, &job); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "解析 Job 失败: " + err.Error()})
			return
		}
		_, err = clientset.BatchV1().Jobs(namespace).Create(c.Request.Context(), &job, metav1.CreateOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "创建 Job 失败: " + err.Error()})
			return
		}

	case "CronJob":
		var cronJob batchv1.CronJob
		if err := json.Unmarshal(jsonData, &cronJob); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "解析 CronJob 失败: " + err.Error()})
			return
		}
		_, err = clientset.BatchV1().CronJobs(namespace).Create(c.Request.Context(), &cronJob, metav1.CreateOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "创建 CronJob 失败: " + err.Error()})
			return
		}

	case "Pod":
		var pod v1.Pod
		if err := json.Unmarshal(jsonData, &pod); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "解析 Pod 失败: " + err.Error()})
			return
		}
		_, err = clientset.CoreV1().Pods(namespace).Create(c.Request.Context(), &pod, metav1.CreateOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "创建 Pod 失败: " + err.Error()})
			return
		}

	default:
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "不支持的工作负载类型: " + kind})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"kind":      kind,
			"namespace": namespace,
			"name":      name,
		},
	})
}

// DeleteWorkload 删除工作负载
func (h *ResourceHandler) DeleteWorkload(c *gin.Context) {
	// 从URL参数获取基本信息
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterID := c.Query("clusterId")
	workloadType := c.Query("type")

	if namespace == "" || name == "" || clusterID == "" || workloadType == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少必要参数: namespace, name, clusterId, type",
		})
		return
	}

	// 转换clusterID
	clusterIDUint, err := strconv.ParseUint(clusterID, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的clusterId",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	fmt.Printf("🗑️ DeleteWorkload: namespace=%s, name=%s, type=%s, clusterID=%s, userID=%d\n",
		namespace, name, workloadType, clusterID, currentUserID)

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterIDUint), currentUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 根据类型删除资源
	switch workloadType {
	case "Deployment":
		err = clientset.AppsV1().Deployments(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "删除Deployment失败: " + err.Error(),
			})
			return
		}

	case "StatefulSet":
		err = clientset.AppsV1().StatefulSets(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "删除StatefulSet失败: " + err.Error(),
			})
			return
		}

	case "DaemonSet":
		err = clientset.AppsV1().DaemonSets(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "删除DaemonSet失败: " + err.Error(),
			})
			return
		}

	case "Job":
		err = clientset.BatchV1().Jobs(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "删除Job失败: " + err.Error(),
			})
			return
		}

	case "CronJob":
		err = clientset.BatchV1().CronJobs(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "删除CronJob失败: " + err.Error(),
			})
			return
		}

	case "Pod":
		err = clientset.CoreV1().Pods(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "删除Pod失败: " + err.Error(),
			})
			return
		}

	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "不支持的工作负载类型: " + workloadType,
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"namespace": namespace,
			"name":      name,
			"type":      workloadType,
		},
	})
}

// cleanWorkloadForYAML 清理工作负载对象用于YAML输出
func cleanWorkloadForYAML(obj interface{}, workloadType string) map[string]interface{} {
	// 转换为 map 以便控制 YAML 序列化
	result := make(map[string]interface{})

	// 根据不同的工作负载类型设置 apiVersion 和 kind
	switch workloadType {
	case "Deployment":
		result["apiVersion"] = "apps/v1"
		result["kind"] = "Deployment"
		if deploy, ok := obj.(*appsv1.Deployment); ok {
			result["metadata"] = cleanMetadata(deploy.ObjectMeta)
			result["spec"] = deploy.Spec
		}
	case "StatefulSet":
		result["apiVersion"] = "apps/v1"
		result["kind"] = "StatefulSet"
		if sts, ok := obj.(*appsv1.StatefulSet); ok {
			result["metadata"] = cleanMetadata(sts.ObjectMeta)
			result["spec"] = sts.Spec
		}
	case "DaemonSet":
		result["apiVersion"] = "apps/v1"
		result["kind"] = "DaemonSet"
		if ds, ok := obj.(*appsv1.DaemonSet); ok {
			result["metadata"] = cleanMetadata(ds.ObjectMeta)
			result["spec"] = ds.Spec
		}
	case "Job":
		result["apiVersion"] = "batch/v1"
		result["kind"] = "Job"
		if job, ok := obj.(*batchv1.Job); ok {
			result["metadata"] = cleanMetadata(job.ObjectMeta)
			result["spec"] = job.Spec
		}
	case "CronJob":
		result["apiVersion"] = "batch/v1"
		result["kind"] = "CronJob"
		if cronJob, ok := obj.(*batchv1.CronJob); ok {
			result["metadata"] = cleanMetadata(cronJob.ObjectMeta)
			result["spec"] = cronJob.Spec
		}
	}

	// 不包含 status 字段

	return result
}

// cleanMetadata 清理 metadata 字段
func cleanMetadata(meta metav1.ObjectMeta) map[string]interface{} {
	metadata := make(map[string]interface{})

	if meta.Name != "" {
		metadata["name"] = meta.Name
	}
	if meta.Namespace != "" {
		metadata["namespace"] = meta.Namespace
	}
	if len(meta.Labels) > 0 {
		metadata["labels"] = meta.Labels
	}
	if len(meta.Annotations) > 0 {
		metadata["annotations"] = meta.Annotations
	}
	// 不包含 managedFields、resourceVersion、uid、generation 等字段

	return metadata
}

// ==================== Service 相关 ====================

// ServiceInfo 服务信息
type ServiceInfo struct {
	Name            string            `json:"name"`            // 服务名称
	Namespace       string            `json:"namespace"`       // 命名空间
	Type            string            `json:"type"`            // 服务类型: ClusterIP, NodePort, LoadBalancer, ExternalName
	ClusterIP       string            `json:"clusterIP"`       // Cluster IP 地址
	ExternalIP      string            `json:"externalIP"`      // External IP 地址
	Ports           []ServicePortInfo `json:"ports"`           // 端口列表
	Selector        map[string]string `json:"selector"`        // Pod 选择器
	SessionAffinity string            `json:"sessionAffinity"` // 会话亲和性
	Age             string            `json:"age"`             // 创建时间
	Labels          map[string]string `json:"labels"`          // 标签
	Endpoints       int               `json:"endpoints"`       // 端点数量
}

// ServicePortInfo 服务端口信息
type ServicePortInfo struct {
	Name       string `json:"name"`       // 端口名称
	Protocol   string `json:"protocol"`   // 协议: TCP, UDP, SCTP
	Port       int32  `json:"port"`       // 服务端口
	TargetPort string `json:"targetPort"` // 目标端口
	NodePort   int32  `json:"nodePort"`   // NodePort (仅 NodePort 类型)
}

// ListServices 获取服务列表
// @Summary 获取Service列表
// @Description 获取指定命名空间的 Service 列表
// @Tags Kubernetes/网络
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string false "命名空间"
// @Success 200 {object} map[string]interface{} "Service列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/services [get]
func (h *ResourceHandler) ListServices(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	services, err := clientset.CoreV1().Services(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "服务")
		return
	}

	// 获取 Endpoints 用于统计端点数量
	endpointsMap := make(map[string]int)
	endpoints, err := clientset.CoreV1().Endpoints(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err == nil {
		for _, ep := range endpoints.Items {
			readyCount := 0
			for _, subset := range ep.Subsets {
				readyCount += len(subset.Addresses)
			}
			endpointsMap[ep.Name] = readyCount
		}
	}

	serviceInfos := make([]ServiceInfo, 0, len(services.Items))
	for _, svc := range services.Items {
		// 确保 labels 不为 nil
		labels := svc.Labels
		if labels == nil {
			labels = make(map[string]string)
		}

		// 确保 selector 不为 nil
		selector := svc.Spec.Selector
		if selector == nil {
			selector = make(map[string]string)
		}

		// 获取 External IP
		externalIP := ""
		if len(svc.Spec.ExternalIPs) > 0 {
			externalIP = svc.Spec.ExternalIPs[0]
		} else if svc.Spec.Type == v1.ServiceTypeLoadBalancer && len(svc.Status.LoadBalancer.Ingress) > 0 {
			if svc.Status.LoadBalancer.Ingress[0].IP != "" {
				externalIP = svc.Status.LoadBalancer.Ingress[0].IP
			} else if svc.Status.LoadBalancer.Ingress[0].Hostname != "" {
				externalIP = svc.Status.LoadBalancer.Ingress[0].Hostname
			}
		}

		// 转换端口信息
		portInfos := make([]ServicePortInfo, 0, len(svc.Spec.Ports))
		for _, port := range svc.Spec.Ports {
			targetPort := ""
			if port.TargetPort.Type == intstr.Int {
				targetPort = strconv.Itoa(int(port.TargetPort.IntVal))
			} else {
				targetPort = port.TargetPort.StrVal
			}

			portInfo := ServicePortInfo{
				Name:       port.Name,
				Protocol:   string(port.Protocol),
				Port:       port.Port,
				TargetPort: targetPort,
				NodePort:   port.NodePort,
			}
			portInfos = append(portInfos, portInfo)
		}

		serviceInfo := ServiceInfo{
			Name:            svc.Name,
			Namespace:       svc.Namespace,
			Type:            string(svc.Spec.Type),
			ClusterIP:       svc.Spec.ClusterIP,
			ExternalIP:      externalIP,
			Ports:           portInfos,
			Selector:        selector,
			SessionAffinity: string(svc.Spec.SessionAffinity),
			Age:             calculateAge(svc.CreationTimestamp.Time),
			Labels:          labels,
			Endpoints:       endpointsMap[svc.Name],
		}

		serviceInfos = append(serviceInfos, serviceInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    serviceInfos,
	})
}

// GetServiceYAML 获取服务 YAML
func (h *ResourceHandler) GetServiceYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	svc, err := clientset.CoreV1().Services(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "服务")
		return
	}

	// 清理对象用于 YAML 输出
	cleanedSvc := cleanServiceForYAML(svc)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"items": cleanedSvc,
		},
	})
}

// UpdateServiceYAMLRequest 更新服务 YAML 请求
// UpdateServiceYAMLRequest 更新服务请求
type UpdateServiceYAMLRequest struct {
	ClusterID int                    `json:"clusterId" binding:"required"`
	Data      map[string]interface{} `json:"-" binding:"required"`
}

// UpdateServiceYAML 更新服务 YAML
func (h *ResourceHandler) UpdateServiceYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	// 直接绑定请求体到 map[string]interface{}
	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	fmt.Printf("🔍 [UpdateServiceYAML] 收到请求 - namespace=%s, name=%s\n", namespace, name)
	fmt.Printf("🔍 [UpdateServiceYAML] 原始请求数据: %+v\n", jsonData)

	// 提取 clusterId
	clusterIDFloat, ok := jsonData["clusterId"].(float64)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 字段",
		})
		return
	}
	clusterID := int(clusterIDFloat)

	// 删除 clusterId 字段，剩余的就是 Kubernetes 资源数据
	delete(jsonData, "clusterId")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 获取现有 Service 以比对
	existingService, err := clientset.CoreV1().Services(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		fmt.Printf("❌ [UpdateServiceYAML] 获取现有 Service 失败: %v\n", err)
		HandleK8sError(c, err, "服务")
		return
	}

	fmt.Printf("🔍 [UpdateServiceYAML] 现有 Service 类型: %s, ClusterIP: %s\n", existingService.Spec.Type, existingService.Spec.ClusterIP)

	// 验证资源名称
	if metadata, ok := jsonData["metadata"].(map[string]interface{}); ok {
		if jsonName, ok := metadata["name"].(string); ok && jsonName != name {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "资源名称与URL中的不一致",
			})
			return
		}
		if jsonNamespace, ok := metadata["namespace"].(string); ok && jsonNamespace != namespace {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "命名空间与URL中的不一致",
			})
			return
		}
		// 清除不可变字段，避免更新冲突
		delete(metadata, "uid")
		delete(metadata, "selfLink")
		delete(metadata, "creationTimestamp")
		delete(metadata, "deletionTimestamp")
		delete(metadata, "deletionGracePeriodSeconds")
		delete(metadata, "generation")
		delete(metadata, "resourceVersion")
		delete(metadata, "managedFields")
	}

	// 清理 spec 中的字段
	if spec, ok := jsonData["spec"].(map[string]interface{}); ok {
		// 获取新的 Service 类型
		newType := spec["type"]
		if newType == nil {
			newType = string(existingService.Spec.Type)
		}

		fmt.Printf("🔍 [UpdateServiceYAML] 新的 Service 类型: %v\n", newType)

		// Service 类型特定的字段清理
		switch newType {
		case "ClusterIP":
			// ClusterIP类型：删除NodePort/LoadBalancer特有字段
			if ports, ok := spec["ports"].([]interface{}); ok {
				for _, port := range ports {
					if portMap, ok := port.(map[string]interface{}); ok {
						delete(portMap, "nodePort")
					}
				}
			}
			delete(spec, "externalTrafficPolicy")
			delete(spec, "healthCheckNodePort")
			delete(spec, "allocateLoadBalancerNodePorts")
			delete(spec, "loadBalancerSourceRanges")
			delete(spec, "loadBalancerIP")
			delete(spec, "loadBalancerClass")
		case "NodePort":
			// NodePort类型：删除LoadBalancer特有字段
			delete(spec, "healthCheckNodePort")
			delete(spec, "allocateLoadBalancerNodePorts")
			delete(spec, "loadBalancerSourceRanges")
			delete(spec, "loadBalancerIP")
			delete(spec, "loadBalancerClass")
		case "LoadBalancer":
			// LoadBalancer 类型保留大部分字段
		case "ExternalName":
			// ExternalName类型：删除ClusterIP相关字段
			delete(spec, "clusterIP")
			delete(spec, "clusterIPs")
			delete(spec, "ports")
			delete(spec, "selector")
			delete(spec, "externalTrafficPolicy")
			delete(spec, "healthCheckNodePort")
			delete(spec, "allocateLoadBalancerNodePorts")
			delete(spec, "loadBalancerSourceRanges")
		}

		// 清除状态相关的只读字段
		delete(spec, "loadBalancerIP")        // 已废弃
		delete(spec, "sessionAffinityConfig") // 如果为空则删除
	}

	// 删除 status 字段（只读）
	delete(jsonData, "status")

	fmt.Printf("🔍 [UpdateServiceYAML] 清理后的数据: %+v\n", jsonData)

	// 转换为 JSON 用于 PATCH
	patchData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化Patch数据失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("🔍 [UpdateServiceYAML] Patch 数据: %s\n", string(patchData))

	// 使用 Patch 方法更新，避免不可变字段冲突
	updatedService, err := clientset.CoreV1().Services(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
	if err != nil {
		fmt.Printf("❌ [UpdateServiceYAML] Patch 失败: %v\n", err)
		HandleK8sError(c, err, "服务")
		return
	}

	fmt.Printf("✅ [UpdateServiceYAML] 更新成功 - 新类型: %s, ClusterIP: %s\n", updatedService.Spec.Type, updatedService.Spec.ClusterIP)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// CreateServiceRequest 创建服务请求
type CreateServiceRequest struct {
	ClusterID       int                     `json:"clusterId" binding:"required"`
	Namespace       string                  `json:"namespace" binding:"required"`
	Name            string                  `json:"name" binding:"required"`
	Type            string                  `json:"type" binding:"required"`
	ClusterIP       string                  `json:"clusterIP"`
	Ports           []ServicePortCreateInfo `json:"ports" binding:"required"`
	Selector        map[string]string       `json:"selector"`
	SessionAffinity string                  `json:"sessionAffinity"`
}

// ServicePortCreateInfo 端口创建信息
type ServicePortCreateInfo struct {
	Name       string `json:"name"`
	Protocol   string `json:"protocol" binding:"required"`
	Port       int32  `json:"port" binding:"required"`
	TargetPort string `json:"targetPort"`
	NodePort   int32  `json:"nodePort"`
}

// CreateService 创建服务
func (h *ResourceHandler) CreateService(c *gin.Context) {
	namespace := c.Param("namespace")

	var req CreateServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 构建 Service 对象
	svc := &v1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      req.Name,
			Namespace: namespace,
		},
		Spec: v1.ServiceSpec{
			Type:            v1.ServiceType(req.Type),
			ClusterIP:       req.ClusterIP,
			Selector:        req.Selector,
			SessionAffinity: v1.ServiceAffinity(req.SessionAffinity),
		},
	}

	// 如果 ClusterIP 为 "None"，设置为 Headless Service
	if req.Type == "ClusterIP" && req.ClusterIP == "None" {
		svc.Spec.ClusterIP = "None"
	}

	// 转换端口信息
	for _, port := range req.Ports {
		servicePort := v1.ServicePort{
			Name:     port.Name,
			Protocol: v1.Protocol(port.Protocol),
			Port:     port.Port,
		}

		// 解析 TargetPort
		if port.TargetPort != "" {
			// 尝试解析为数字
			if portNum, err := strconv.Atoi(port.TargetPort); err == nil {
				servicePort.TargetPort = intstr.FromInt(portNum)
			} else {
				servicePort.TargetPort = intstr.FromString(port.TargetPort)
			}
		} else {
			// 默认使用 Port
			servicePort.TargetPort = intstr.FromInt(int(port.Port))
		}

		// NodePort 只有 NodePort 类型才需要设置
		if req.Type == "NodePort" && port.NodePort > 0 {
			servicePort.NodePort = port.NodePort
		}

		svc.Spec.Ports = append(svc.Spec.Ports, servicePort)
	}

	// 创建 Service
	_, err = clientset.CoreV1().Services(namespace).Create(c.Request.Context(), svc, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "服务")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteServiceRequest 删除服务请求
type DeleteServiceRequest struct {
	ClusterID int `json:"clusterId" binding:"required"`
}

// CreateEndpointRequest 创建端点请求
type CreateEndpointRequest struct {
	ClusterID int                    `json:"clusterId" binding:"required"`
	Data      map[string]interface{} `json:"-" binding:"required"`
}

// UpdateEndpointRequest 更新端点请求
type UpdateEndpointRequest struct {
	ClusterID int                    `json:"clusterId" binding:"required"`
	Data      map[string]interface{} `json:"-" binding:"required"`
}

// DeleteService 删除服务
func (h *ResourceHandler) DeleteService(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	var req DeleteServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().Services(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "服务")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// cleanServiceForYAML 清理 Service 对象用于 YAML 输出
func cleanServiceForYAML(svc *v1.Service) map[string]interface{} {
	result := make(map[string]interface{})
	result["apiVersion"] = "v1"
	result["kind"] = "Service"
	result["metadata"] = cleanMetadata(svc.ObjectMeta)
	result["spec"] = svc.Spec
	return result
}

// ==================== Ingress 相关 ====================

// IngressInfo Ingress 信息
type IngressInfo struct {
	Name         string            `json:"name"`         // Ingress 名称
	Namespace    string            `json:"namespace"`    // 命名空间
	Hosts        []string          `json:"hosts"`        // 主机名列表
	Paths        []IngressPathInfo `json:"paths"`        // 路径列表
	TLS          []IngressTLSInfo  `json:"tls"`          // TLS 配置
	IngressClass string            `json:"ingressClass"` // Ingress Class
	Age          string            `json:"age"`          // 创建时间
	Labels       map[string]string `json:"labels"`       // 标签
	Addresses    []string          `json:"addresses"`    // IP 地址列表
}

// IngressPathInfo Ingress 路径信息
type IngressPathInfo struct {
	Host     string `json:"host"`     // 主机名
	Path     string `json:"path"`     // 路径
	PathType string `json:"pathType"` // 路径类型
	Service  string `json:"service"`  // 服务名称
	Port     int32  `json:"port"`     // 服务端口
}

// IngressTLSInfo TLS 配置
type IngressTLSInfo struct {
	Hosts      []string `json:"hosts"`      // 主机名列表
	SecretName string   `json:"secretName"` // Secret 名称
}

// ListIngresses 获取 Ingress 列表
// @Summary 获取Ingress列表
// @Description 获取指定命名空间的 Ingress 列表
// @Tags Kubernetes/网络
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string false "命名空间"
// @Success 200 {object} map[string]interface{} "Ingress列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/ingresses [get]
func (h *ResourceHandler) ListIngresses(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	// 获取 Ingress（使用 networking.k8s.io/v1）
	ingresses, err := clientset.NetworkingV1().Ingresses(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "Ingress")
		return
	}

	ingressInfos := make([]IngressInfo, 0, len(ingresses.Items))
	for _, ing := range ingresses.Items {
		// 确保 labels 不为 nil
		labels := ing.Labels
		if labels == nil {
			labels = make(map[string]string)
		}

		// 获取主机名列表
		hosts := make([]string, 0)
		for _, rule := range ing.Spec.Rules {
			if rule.Host != "" {
				hosts = append(hosts, rule.Host)
			}
		}

		// 获取路径信息
		paths := make([]IngressPathInfo, 0)
		for _, rule := range ing.Spec.Rules {
			if rule.HTTP != nil {
				for _, path := range rule.HTTP.Paths {
					serviceName := ""
					servicePort := int32(0)
					if path.Backend.Service != nil {
						serviceName = path.Backend.Service.Name
						if path.Backend.Service.Port.Number > 0 {
							servicePort = path.Backend.Service.Port.Number
						}
					}

					pathInfo := IngressPathInfo{
						Host:     rule.Host,
						Path:     path.Path,
						PathType: string(*path.PathType),
						Service:  serviceName,
						Port:     servicePort,
					}
					paths = append(paths, pathInfo)
				}
			}
		}

		// 获取 TLS 配置
		tlsInfos := make([]IngressTLSInfo, 0, len(ing.Spec.TLS))
		for _, tls := range ing.Spec.TLS {
			tlsInfo := IngressTLSInfo{
				Hosts:      tls.Hosts,
				SecretName: tls.SecretName,
			}
			tlsInfos = append(tlsInfos, tlsInfo)
		}

		// 获取 IngressClass
		ingressClass := ""
		if ing.Spec.IngressClassName != nil {
			ingressClass = *ing.Spec.IngressClassName
		}

		// 获取地址
		addresses := make([]string, 0)
		for _, addr := range ing.Status.LoadBalancer.Ingress {
			if addr.IP != "" {
				addresses = append(addresses, addr.IP)
			} else if addr.Hostname != "" {
				addresses = append(addresses, addr.Hostname)
			}
		}

		ingressInfo := IngressInfo{
			Name:         ing.Name,
			Namespace:    ing.Namespace,
			Hosts:        hosts,
			Paths:        paths,
			TLS:          tlsInfos,
			IngressClass: ingressClass,
			Age:          calculateAge(ing.CreationTimestamp.Time),
			Labels:       labels,
			Addresses:    addresses,
		}

		ingressInfos = append(ingressInfos, ingressInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    ingressInfos,
	})
}

// GetIngressYAML 获取 Ingress YAML
func (h *ResourceHandler) GetIngressYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	ing, err := clientset.NetworkingV1().Ingresses(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "Ingress")
		return
	}

	// 清理对象用于 YAML 输出
	cleanedIngs := cleanIngressForYAML(ing)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"items": cleanedIngs,
		},
	})
}

// UpdateIngressYAML 更新 Ingress YAML
func (h *ResourceHandler) UpdateIngressYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	// 直接绑定请求体到 map[string]interface{}
	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	fmt.Printf("🔍 [UpdateIngressYAML] 收到请求 - namespace=%s, name=%s\n", namespace, name)
	fmt.Printf("🔍 [UpdateIngressYAML] 原始请求数据: %+v\n", jsonData)

	// 提取 clusterId
	clusterIDFloat, ok := jsonData["clusterId"].(float64)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 字段",
		})
		return
	}
	clusterID := int(clusterIDFloat)

	// 删除 clusterId 字段，剩余的就是 Kubernetes 资源数据
	delete(jsonData, "clusterId")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 验证资源名称
	if metadata, ok := jsonData["metadata"].(map[string]interface{}); ok {
		if jsonName, ok := metadata["name"].(string); ok && jsonName != name {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "资源名称与URL中的不一致",
			})
			return
		}
		if jsonNamespace, ok := metadata["namespace"].(string); ok && jsonNamespace != namespace {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "命名空间与URL中的不一致",
			})
			return
		}
		// 清除不可变字段，避免更新冲突
		delete(metadata, "uid")
		delete(metadata, "selfLink")
		delete(metadata, "creationTimestamp")
		delete(metadata, "deletionTimestamp")
		delete(metadata, "deletionGracePeriodSeconds")
		delete(metadata, "generation")
		delete(metadata, "resourceVersion")
		delete(metadata, "managedFields")
	}

	// 删除 status 字段（只读）
	delete(jsonData, "status")

	fmt.Printf("🔍 [UpdateIngressYAML] 清理后的数据: %+v\n", jsonData)

	// 转换为 JSON 用于 PATCH
	patchData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化Patch数据失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("🔍 [UpdateIngressYAML] Patch 数据: %s\n", string(patchData))

	updatedIngress, err := clientset.NetworkingV1().Ingresses(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
	if err != nil {
		fmt.Printf("❌ [UpdateIngressYAML] Patch 失败: %v\n", err)
		HandleK8sError(c, err, "Ingress")
		return
	}

	fmt.Printf("✅ [UpdateIngressYAML] 更新成功 - Ingress: %s/%s\n", updatedIngress.Namespace, updatedIngress.Name)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// CreateIngressRequest 创建 Ingress 请求
type CreateIngressRequest struct {
	ClusterID    int                 `json:"clusterId" binding:"required"`
	Namespace    string              `json:"namespace" binding:"required"`
	Name         string              `json:"name" binding:"required"`
	IngressClass string              `json:"ingressClass"`
	Rules        []IngressRuleCreate `json:"rules" binding:"required"`
	TLS          []IngressTLSCreate  `json:"tls"`
}

// IngressRuleCreate Ingress 规则创建信息
type IngressRuleCreate struct {
	Host  string              `json:"host"`
	Paths []IngressPathCreate `json:"paths" binding:"required"`
}

// IngressPathCreate Ingress 路径创建信息
type IngressPathCreate struct {
	Path     string `json:"path" binding:"required"`
	PathType string `json:"pathType" binding:"required"`
	Service  string `json:"service" binding:"required"`
	Port     int32  `json:"port" binding:"required"`
}

// IngressTLSCreate TLS 创建信息
type IngressTLSCreate struct {
	Hosts      []string `json:"hosts"`
	SecretName string   `json:"secretName"`
}

// CreateIngress 创建 Ingress
func (h *ResourceHandler) CreateIngress(c *gin.Context) {
	namespace := c.Param("namespace")

	var req CreateIngressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 构建 Ingress 对象
	ing := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name:      req.Name,
			Namespace: namespace,
		},
	}

	// 设置 IngressClass
	if req.IngressClass != "" {
		ing.Spec.IngressClassName = &req.IngressClass
	}

	// 转换规则
	for _, rule := range req.Rules {
		ingressRule := networkingv1.IngressRule{
			Host: rule.Host,
		}

		if len(rule.Paths) > 0 {
			httpRule := &networkingv1.HTTPIngressRuleValue{
				Paths: make([]networkingv1.HTTPIngressPath, 0, len(rule.Paths)),
			}

			for _, path := range rule.Paths {
				pathType := networkingv1.PathType(path.PathType)
				ingressPath := networkingv1.HTTPIngressPath{
					Path:     path.Path,
					PathType: &pathType,
					Backend: networkingv1.IngressBackend{
						Service: &networkingv1.IngressServiceBackend{
							Name: path.Service,
							Port: networkingv1.ServiceBackendPort{
								Number: path.Port,
							},
						},
					},
				}
				httpRule.Paths = append(httpRule.Paths, ingressPath)
			}

			ingressRule.HTTP = httpRule
		}

		ing.Spec.Rules = append(ing.Spec.Rules, ingressRule)
	}

	// 转换 TLS
	for _, tls := range req.TLS {
		ingressTLS := networkingv1.IngressTLS{
			Hosts:      tls.Hosts,
			SecretName: tls.SecretName,
		}
		ing.Spec.TLS = append(ing.Spec.TLS, ingressTLS)
	}

	// 创建 Ingress
	_, err = clientset.NetworkingV1().Ingresses(namespace).Create(c.Request.Context(), ing, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "Ingress")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteIngress 删除 Ingress
func (h *ResourceHandler) DeleteIngress(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	var req DeleteServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.NetworkingV1().Ingresses(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "Ingress")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// cleanIngressForYAML 清理 Ingress 对象用于 YAML 输出
func cleanIngressForYAML(ing *networkingv1.Ingress) map[string]interface{} {
	result := make(map[string]interface{})
	result["apiVersion"] = "networking.k8s.io/v1"
	result["kind"] = "Ingress"
	result["metadata"] = cleanMetadata(ing.ObjectMeta)
	result["spec"] = ing.Spec
	return result
}

// ==================== Endpoints 相关 ====================

// EndpointsInfo 端点信息
type EndpointsInfo struct {
	Name      string               `json:"name"`      // 端点名称（与 Service 同名）
	Namespace string               `json:"namespace"` // 命名空间
	Subsets   []EndpointSubsetInfo `json:"subsets"`   // 端点子集
	Age       string               `json:"age"`       // 创建时间
	Labels    map[string]string    `json:"labels"`    // 标签
}

// EndpointSubsetInfo 端点子集信息
type EndpointSubsetInfo struct {
	Addresses         []EndpointAddressInfo `json:"addresses"`         // 地址列表
	NotReadyAddresses []EndpointAddressInfo `json:"notReadyAddresses"` // 未就绪地址
	Ports             []EndpointPortInfo    `json:"ports"`             // 端口列表
}

// EndpointAddressInfo 端点地址信息
type EndpointAddressInfo struct {
	IP        string `json:"ip"`        // IP 地址
	Hostname  string `json:"hostname"`  // 主机名
	NodeName  string `json:"nodeName"`  // 节点名称
	TargetRef string `json:"targetRef"` // 关联的 Pod 名称
	Ready     bool   `json:"ready"`     // 是否就绪
}

// EndpointPortInfo 端点端口信息
type EndpointPortInfo struct {
	Name     string `json:"name"`     // 端口名称
	Protocol string `json:"protocol"` // 协议
	Port     int32  `json:"port"`     // 端口号
}

// ListEndpoints 获取端点列表
func (h *ResourceHandler) ListEndpoints(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	endpoints, err := clientset.CoreV1().Endpoints(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "端点")
		return
	}

	endpointsInfos := make([]EndpointsInfo, 0, len(endpoints.Items))
	for _, ep := range endpoints.Items {
		// 确保 labels 不为 nil
		labels := ep.Labels
		if labels == nil {
			labels = make(map[string]string)
		}

		// 转换子集信息
		subsets := make([]EndpointSubsetInfo, 0, len(ep.Subsets))
		for _, subset := range ep.Subsets {
			subsetInfo := EndpointSubsetInfo{
				Addresses:         make([]EndpointAddressInfo, 0, len(subset.Addresses)),
				NotReadyAddresses: make([]EndpointAddressInfo, 0, len(subset.NotReadyAddresses)),
				Ports:             make([]EndpointPortInfo, 0, len(subset.Ports)),
			}

			// 转换就绪地址
			for _, addr := range subset.Addresses {
				nodeName := ""
				if addr.NodeName != nil {
					nodeName = *addr.NodeName
				}
				addrInfo := EndpointAddressInfo{
					IP:       addr.IP,
					Hostname: addr.Hostname,
					NodeName: nodeName,
					Ready:    true,
				}
				if addr.TargetRef != nil {
					addrInfo.TargetRef = addr.TargetRef.Name
				}
				subsetInfo.Addresses = append(subsetInfo.Addresses, addrInfo)
			}

			// 转换未就绪地址
			for _, addr := range subset.NotReadyAddresses {
				nodeName := ""
				if addr.NodeName != nil {
					nodeName = *addr.NodeName
				}
				addrInfo := EndpointAddressInfo{
					IP:       addr.IP,
					Hostname: addr.Hostname,
					NodeName: nodeName,
					Ready:    false,
				}
				if addr.TargetRef != nil {
					addrInfo.TargetRef = addr.TargetRef.Name
				}
				subsetInfo.NotReadyAddresses = append(subsetInfo.NotReadyAddresses, addrInfo)
			}

			// 转换端口
			for _, port := range subset.Ports {
				portInfo := EndpointPortInfo{
					Name:     port.Name,
					Protocol: string(port.Protocol),
					Port:     port.Port,
				}
				subsetInfo.Ports = append(subsetInfo.Ports, portInfo)
			}

			subsets = append(subsets, subsetInfo)
		}

		endpointsInfo := EndpointsInfo{
			Name:      ep.Name,
			Namespace: ep.Namespace,
			Subsets:   subsets,
			Age:       calculateAge(ep.CreationTimestamp.Time),
			Labels:    labels,
		}

		endpointsInfos = append(endpointsInfos, endpointsInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    endpointsInfos,
	})
}

// GetEndpointsDetail 获取端点详情
func (h *ResourceHandler) GetEndpointsDetail(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	ep, err := clientset.CoreV1().Endpoints(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "端点")
		return
	}

	// 使用清理函数移除不需要的字段
	cleaned := cleanEndpointsForYAML(ep)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    cleaned,
	})
}

// CreateEndpointYAML 创建端点 (从 YAML)
func (h *ResourceHandler) CreateEndpointYAML(c *gin.Context) {
	namespace := c.Param("namespace")

	// 直接绑定请求体到 map[string]interface{}
	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 提取 clusterId
	clusterIDFloat, ok := jsonData["clusterId"].(float64)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 字段",
		})
		return
	}
	clusterID := int(clusterIDFloat)

	// 删除 clusterId 字段，剩余的就是 Kubernetes 资源数据
	delete(jsonData, "clusterId")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 将 jsonData 转换为 Endpoints 对象
	var endpoint v1.Endpoints
	endpointData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化数据失败: " + err.Error(),
		})
		return
	}

	err = json.Unmarshal(endpointData, &endpoint)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "解析 Endpoints 数据失败: " + err.Error(),
		})
		return
	}

	// 确保命名空间正确
	endpoint.Namespace = namespace

	// 创建 Endpoint
	_, err = clientset.CoreV1().Endpoints(namespace).Create(c.Request.Context(), &endpoint, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "端点")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// GetEndpointYAML 获取端点 YAML
func (h *ResourceHandler) GetEndpointYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	ep, err := clientset.CoreV1().Endpoints(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "端点")
		return
	}

	// 使用清理函数移除不需要的字段
	cleaned := cleanEndpointsForYAML(ep)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    cleaned,
	})
}

// UpdateEndpointYAML 更新端点 YAML
func (h *ResourceHandler) UpdateEndpointYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	// 直接绑定请求体到 map[string]interface{}
	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	fmt.Printf("🔍 [UpdateEndpointYAML] 收到请求 - namespace=%s, name=%s\n", namespace, name)
	fmt.Printf("🔍 [UpdateEndpointYAML] 原始请求数据: %+v\n", jsonData)

	// 提取 clusterId
	clusterIDFloat, ok := jsonData["clusterId"].(float64)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 字段",
		})
		return
	}
	clusterID := int(clusterIDFloat)

	// 删除 clusterId 字段，剩余的就是 Kubernetes 资源数据
	delete(jsonData, "clusterId")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 清理 metadata 中的不可变字段
	if metadata, ok := jsonData["metadata"].(map[string]interface{}); ok {
		delete(metadata, "uid")
		delete(metadata, "selfLink")
		delete(metadata, "creationTimestamp")
		delete(metadata, "deletionTimestamp")
		delete(metadata, "deletionGracePeriodSeconds")
		delete(metadata, "generation")
		delete(metadata, "managedFields")
		// 注意：Endpoints 需要保留 resourceVersion，会在后面设置
	}

	// 删除 status 字段（只读）
	delete(jsonData, "status")

	fmt.Printf("🔍 [UpdateEndpointYAML] 清理后的数据: %+v\n", jsonData)

	// 获取现有 Endpoint 以保留资源版本等信息
	existingEp, err := clientset.CoreV1().Endpoints(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		fmt.Printf("❌ [UpdateEndpointYAML] 获取现有 Endpoint 失败: %v\n", err)
		HandleK8sError(c, err, "端点")
		return
	}

	// 将 jsonData 转换为 Endpoints 对象
	var endpoint v1.Endpoints
	endpointData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化数据失败: " + err.Error(),
		})
		return
	}

	fmt.Printf("🔍 [UpdateEndpointYAML] 序列化的 Endpoint 数据: %s\n", string(endpointData))

	err = json.Unmarshal(endpointData, &endpoint)
	if err != nil {
		fmt.Printf("❌ [UpdateEndpointYAML] 解析 Endpoints 数据失败: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "解析 Endpoints 数据失败: " + err.Error(),
		})
		return
	}

	// 保留资源版本，确保更新成功
	endpoint.ResourceVersion = existingEp.ResourceVersion
	endpoint.UID = existingEp.UID

	fmt.Printf("🔍 [UpdateEndpointYAML] 准备更新 - ResourceVersion=%s, Subsets=%+v\n", endpoint.ResourceVersion, endpoint.Subsets)

	// 更新 Endpoint
	updatedEp, err := clientset.CoreV1().Endpoints(namespace).Update(c.Request.Context(), &endpoint, metav1.UpdateOptions{})
	if err != nil {
		fmt.Printf("❌ [UpdateEndpointYAML] Update 失败: %v\n", err)
		HandleK8sError(c, err, "端点")
		return
	}

	fmt.Printf("✅ [UpdateEndpointYAML] 更新成功 - Endpoint: %s/%s, Subsets count=%d\n", updatedEp.Namespace, updatedEp.Name, len(updatedEp.Subsets))

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteEndpoint 删除端点
func (h *ResourceHandler) DeleteEndpoint(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	var req DeleteServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().Endpoints(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "端点")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ==================== NetworkPolicy 相关 ====================

// NetworkPolicyDetailInfo 网络策略详情
type NetworkPolicyDetailInfo struct {
	Name        string            `json:"name"`        // 策略名称
	Namespace   string            `json:"namespace"`   // 命名空间
	PodSelector map[string]string `json:"podSelector"` // Pod 选择器
	Ingress     []PolicyRuleInfo  `json:"ingress"`     // 入站规则
	Egress      []PolicyRuleInfo  `json:"egress"`      // 出站规则
	Age         string            `json:"age"`         // 创建时间
	Labels      map[string]string `json:"labels"`      // 标签
}

// PolicyRuleInfo 策略规则
type PolicyRuleInfo struct {
	Ports []PolicyPortInfo `json:"ports"` // 端口
	From  []PolicyPeerInfo `json:"from"`  // 来源 (入站)
	To    []PolicyPeerInfo `json:"to"`    // 目标 (出站)
}

// PolicyPortInfo 策略端口
type PolicyPortInfo struct {
	Protocol string `json:"protocol"` // 协议
	Port     string `json:"port"`     // 端口号/范围
}

// PolicyPeerInfo 策略对端
type PolicyPeerInfo struct {
	PodSelector       map[string]string `json:"podSelector"`       // Pod 选择器
	NamespaceSelector map[string]string `json:"namespaceSelector"` // 命名空间选择器
	IPBlock           *IPBlockInfo      `json:"ipBlock"`           // IP 块
}

// IPBlockInfo IP 块
type IPBlockInfo struct {
	CIDR   string   `json:"cidr"`   // CIDR 表示
	Except []string `json:"except"` // 排除的 IP
}

// ListNetworkPolicies 获取网络策略列表
func (h *ResourceHandler) ListNetworkPolicies(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	policies, err := clientset.NetworkingV1().NetworkPolicies(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "网络策略")
		return
	}

	policyInfos := make([]NetworkPolicyDetailInfo, 0, len(policies.Items))
	for _, np := range policies.Items {
		// 确保 labels 不为 nil
		labels := np.Labels
		if labels == nil {
			labels = make(map[string]string)
		}

		// 转换 Pod 选择器
		podSelector := make(map[string]string)
		if np.Spec.PodSelector.MatchLabels != nil {
			podSelector = np.Spec.PodSelector.MatchLabels
		}

		// 转换入站规则
		ingressRules := make([]PolicyRuleInfo, 0, len(np.Spec.Ingress))
		for _, rule := range np.Spec.Ingress {
			ruleInfo := PolicyRuleInfo{}

			// 转换端口
			for _, port := range rule.Ports {
				portInfo := PolicyPortInfo{}
				if port.Protocol != nil {
					portInfo.Protocol = string(*port.Protocol)
				}
				if port.Port != nil {
					if port.Port.Type == intstr.Int {
						portInfo.Port = strconv.Itoa(int(port.Port.IntVal))
					} else {
						portInfo.Port = port.Port.StrVal
					}
				}
				ruleInfo.Ports = append(ruleInfo.Ports, portInfo)
			}

			// 转换来源
			for _, from := range rule.From {
				peerInfo := PolicyPeerInfo{}
				if from.PodSelector != nil {
					peerInfo.PodSelector = from.PodSelector.MatchLabels
				}
				if from.NamespaceSelector != nil {
					peerInfo.NamespaceSelector = from.NamespaceSelector.MatchLabels
				}
				if from.IPBlock != nil {
					peerInfo.IPBlock = &IPBlockInfo{
						CIDR:   from.IPBlock.CIDR,
						Except: from.IPBlock.Except,
					}
				}
				ruleInfo.From = append(ruleInfo.From, peerInfo)
			}

			ingressRules = append(ingressRules, ruleInfo)
		}

		// 转换出站规则
		egressRules := make([]PolicyRuleInfo, 0, len(np.Spec.Egress))
		for _, rule := range np.Spec.Egress {
			ruleInfo := PolicyRuleInfo{}

			// 转换端口
			for _, port := range rule.Ports {
				portInfo := PolicyPortInfo{}
				if port.Protocol != nil {
					portInfo.Protocol = string(*port.Protocol)
				}
				if port.Port != nil {
					if port.Port.Type == intstr.Int {
						portInfo.Port = strconv.Itoa(int(port.Port.IntVal))
					} else {
						portInfo.Port = port.Port.StrVal
					}
				}
				ruleInfo.Ports = append(ruleInfo.Ports, portInfo)
			}

			// 转换目标
			for _, to := range rule.To {
				peerInfo := PolicyPeerInfo{}
				if to.PodSelector != nil {
					peerInfo.PodSelector = to.PodSelector.MatchLabels
				}
				if to.NamespaceSelector != nil {
					peerInfo.NamespaceSelector = to.NamespaceSelector.MatchLabels
				}
				if to.IPBlock != nil {
					peerInfo.IPBlock = &IPBlockInfo{
						CIDR:   to.IPBlock.CIDR,
						Except: to.IPBlock.Except,
					}
				}
				ruleInfo.To = append(ruleInfo.To, peerInfo)
			}

			egressRules = append(egressRules, ruleInfo)
		}

		policyInfo := NetworkPolicyDetailInfo{
			Name:        np.Name,
			Namespace:   np.Namespace,
			PodSelector: podSelector,
			Ingress:     ingressRules,
			Egress:      egressRules,
			Age:         calculateAge(np.CreationTimestamp.Time),
			Labels:      labels,
		}

		policyInfos = append(policyInfos, policyInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    policyInfos,
	})
}

// GetNetworkPolicyYAML 获取网络策略 YAML
func (h *ResourceHandler) GetNetworkPolicyYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	np, err := clientset.NetworkingV1().NetworkPolicies(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "网络策略")
		return
	}

	// 清理对象用于 YAML 输出
	cleanedNp := cleanNetworkPolicyForYAML(np)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"items": cleanedNp,
		},
	})
}

// UpdateNetworkPolicyYAML 更新网络策略 YAML
func (h *ResourceHandler) UpdateNetworkPolicyYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	// 直接绑定请求体到 map[string]interface{}
	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 提取 clusterId
	clusterIDFloat, ok := jsonData["clusterId"].(float64)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 字段",
		})
		return
	}
	clusterID := int(clusterIDFloat)

	// 删除 clusterId 字段，剩余的就是 Kubernetes 资源数据
	delete(jsonData, "clusterId")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 验证资源名称
	if metadata, ok := jsonData["metadata"].(map[string]interface{}); ok {
		if jsonName, ok := metadata["name"].(string); ok && jsonName != name {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "资源名称与URL中的不一致",
			})
			return
		}
		if jsonNamespace, ok := metadata["namespace"].(string); ok && jsonNamespace != namespace {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "命名空间与URL中的不一致",
			})
			return
		}
		// 清除不可变字段，避免更新冲突
		delete(metadata, "uid")
		delete(metadata, "selfLink")
		delete(metadata, "creationTimestamp")
		delete(metadata, "deletionTimestamp")
		delete(metadata, "deletionGracePeriodSeconds")
		delete(metadata, "generation")
		delete(metadata, "resourceVersion")
	}

	// 转换为 JSON 用于 PATCH
	patchData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化Patch数据失败: " + err.Error(),
		})
		return
	}

	_, err = clientset.NetworkingV1().NetworkPolicies(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
	if err != nil {
		HandleK8sError(c, err, "网络策略")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ==================== NetworkPolicy 创建相关 ====================

// CreateNetworkPolicyRequest 创建 NetworkPolicy 请求
type CreateNetworkPolicyRequest struct {
	ClusterID   int                        `json:"clusterId" binding:"required"`
	PodSelector map[string]string          `json:"podSelector"`
	PolicyTypes []string                   `json:"policyTypes"` // Ingress, Egress
	Ingress     []NetworkPolicyIngressRule `json:"ingress"`
	Egress      []NetworkPolicyEgressRule  `json:"egress"`
}

// NetworkPolicyIngressRule 入站规则
type NetworkPolicyIngressRule struct {
	Ports []NetworkPolicyPort `json:"ports"`
	From  []NetworkPolicyPeer `json:"from"`
}

// NetworkPolicyEgressRule 出站规则
type NetworkPolicyEgressRule struct {
	Ports []NetworkPolicyPort `json:"ports"`
	To    []NetworkPolicyPeer `json:"to"`
}

// NetworkPolicyPort 端口
type NetworkPolicyPort struct {
	Protocol  string `json:"protocol"`  // TCP, UDP, SCTP
	Port      *int32 `json:"port"`      // 端口编号
	EndPort   *int32 `json:"endPort"`   // 结束端口（范围）
	NamedPort string `json:"namedPort"` // 命名端口
}

// NetworkPolicyPeer 对端
type NetworkPolicyPeer struct {
	PodSelector       map[string]string     `json:"podSelector"`
	NamespaceSelector map[string]string     `json:"namespaceSelector"`
	IPBlock           *NetworkPolicyIPBlock `json:"ipBlock"`
}

// NetworkPolicyIPBlock IP 段
type NetworkPolicyIPBlock struct {
	CIDR   string   `json:"cidr"`   // IP 地址段
	Except []string `json:"except"` // 排除的 IP
}

// CreateNetworkPolicy 创建网络策略
func (h *ResourceHandler) CreateNetworkPolicy(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	var req CreateNetworkPolicyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 构建 NetworkPolicy 对象
	np := &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{
				MatchLabels: req.PodSelector,
			},
		},
	}

	// 设置 PolicyTypes
	for _, pt := range req.PolicyTypes {
		np.Spec.PolicyTypes = append(np.Spec.PolicyTypes, networkingv1.PolicyType(pt))
	}

	// 转换 Ingress 规则
	for _, rule := range req.Ingress {
		npIngressRule := networkingv1.NetworkPolicyIngressRule{}

		// 转换 Ports
		for _, port := range rule.Ports {
			npPort := networkingv1.NetworkPolicyPort{}
			if port.Protocol != "" {
				protocol := v1.Protocol(port.Protocol)
				npPort.Protocol = &protocol
			}

			if port.Port != nil {
				intOrStr := intstr.FromInt(int(*port.Port))
				npPort.Port = &intOrStr
			}
			if port.EndPort != nil {
				npPort.EndPort = port.EndPort
			}
			if port.NamedPort != "" {
				// 使用 intstr.String
				strVal := intstr.FromString(port.NamedPort)
				npPort.Port = &strVal
			}

			npIngressRule.Ports = append(npIngressRule.Ports, npPort)
		}

		// 转换 From
		for _, peer := range rule.From {
			npPeer := networkingv1.NetworkPolicyPeer{}

			if peer.PodSelector != nil {
				npPeer.PodSelector = &metav1.LabelSelector{
					MatchLabels: peer.PodSelector,
				}
			}

			if peer.NamespaceSelector != nil {
				npPeer.NamespaceSelector = &metav1.LabelSelector{
					MatchLabels: peer.NamespaceSelector,
				}
			}

			if peer.IPBlock != nil {
				npPeer.IPBlock = &networkingv1.IPBlock{
					CIDR:   peer.IPBlock.CIDR,
					Except: peer.IPBlock.Except,
				}
			}

			npIngressRule.From = append(npIngressRule.From, npPeer)
		}

		np.Spec.Ingress = append(np.Spec.Ingress, npIngressRule)
	}

	// 转换 Egress 规则
	for _, rule := range req.Egress {
		npEgressRule := networkingv1.NetworkPolicyEgressRule{}

		// 转换 Ports
		for _, port := range rule.Ports {
			npPort := networkingv1.NetworkPolicyPort{}
			if port.Protocol != "" {
				protocol := v1.Protocol(port.Protocol)
				npPort.Protocol = &protocol
			}

			if port.Port != nil {
				intOrStr := intstr.FromInt(int(*port.Port))
				npPort.Port = &intOrStr
			}
			if port.EndPort != nil {
				npPort.EndPort = port.EndPort
			}
			if port.NamedPort != "" {
				strVal := intstr.FromString(port.NamedPort)
				npPort.Port = &strVal
			}

			npEgressRule.Ports = append(npEgressRule.Ports, npPort)
		}

		// 转换 To
		for _, peer := range rule.To {
			npPeer := networkingv1.NetworkPolicyPeer{}

			if peer.PodSelector != nil {
				npPeer.PodSelector = &metav1.LabelSelector{
					MatchLabels: peer.PodSelector,
				}
			}

			if peer.NamespaceSelector != nil {
				npPeer.NamespaceSelector = &metav1.LabelSelector{
					MatchLabels: peer.NamespaceSelector,
				}
			}

			if peer.IPBlock != nil {
				npPeer.IPBlock = &networkingv1.IPBlock{
					CIDR:   peer.IPBlock.CIDR,
					Except: peer.IPBlock.Except,
				}
			}

			npEgressRule.To = append(npEgressRule.To, npPeer)
		}

		np.Spec.Egress = append(np.Spec.Egress, npEgressRule)
	}

	// 创建 NetworkPolicy
	_, err = clientset.NetworkingV1().NetworkPolicies(namespace).Create(c.Request.Context(), np, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "网络策略")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteNetworkPolicy 删除网络策略
func (h *ResourceHandler) DeleteNetworkPolicy(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	var req DeleteServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.NetworkingV1().NetworkPolicies(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "网络策略")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// cleanNetworkPolicyForYAML 清理 NetworkPolicy 对象用于 YAML 输出
func cleanNetworkPolicyForYAML(np *networkingv1.NetworkPolicy) map[string]interface{} {
	result := make(map[string]interface{})
	result["apiVersion"] = "networking.k8s.io/v1"
	result["kind"] = "NetworkPolicy"
	result["metadata"] = cleanMetadata(np.ObjectMeta)
	result["spec"] = np.Spec
	return result
}

// CreateNamespaceRequest 创建命名空间请求
type CreateNamespaceRequest struct {
	YAML string `json:"yaml" binding:"required"`
}

// UpdateNamespaceYAMLRequest 更新命名空间YAML请求
type UpdateNamespaceYAMLRequest struct {
	ClusterID int    `json:"clusterId" binding:"required"`
	YAML      string `json:"yaml" binding:"required"`
}

// CreateNamespace 创建命名空间
// @Summary 创建命名空间
// @Description 创建新的 Kubernetes 命名空间
// @Tags Kubernetes/命名空间
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param body body object true "命名空间配置"
// @Success 200 {object} map[string]interface{} "创建成功"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/namespaces [post]
func (h *ResourceHandler) CreateNamespace(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	var req CreateNamespaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 解析 YAML
	var namespace v1.Namespace
	if err := yaml.Unmarshal([]byte(req.YAML), &namespace); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 创建命名空间
	_, err = clientset.CoreV1().Namespaces().Create(c.Request.Context(), &namespace, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "命名空间")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// GetNamespaceYAML 获取命名空间YAML
func (h *ResourceHandler) GetNamespaceYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespaceName := c.Param("namespaceName")
	if namespaceName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "命名空间名称不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	namespace, err := clientset.CoreV1().Namespaces().Get(c.Request.Context(), namespaceName, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "命名空间")
		return
	}

	// 清理对象用于 YAML 输出
	cleaned := cleanNamespaceForYAML(namespace)
	yamlBytes, err := yaml.Marshal(cleaned)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化 YAML 失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"yaml": string(yamlBytes),
		},
	})
}

// UpdateNamespaceYAML 更新命名空间YAML
func (h *ResourceHandler) UpdateNamespaceYAML(c *gin.Context) {
	namespaceName := c.Param("namespaceName")
	if namespaceName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "命名空间名称不能为空",
		})
		return
	}

	var req UpdateNamespaceYAMLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析 YAML
	var namespace v1.Namespace
	if err := yaml.Unmarshal([]byte(req.YAML), &namespace); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	// 确保名称一致
	namespace.Name = namespaceName

	// 更新命名空间
	_, err = clientset.CoreV1().Namespaces().Update(c.Request.Context(), &namespace, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "命名空间")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteNamespace 删除命名空间
func (h *ResourceHandler) DeleteNamespace(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespaceName := c.Param("namespaceName")
	if namespaceName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "命名空间名称不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().Namespaces().Delete(c.Request.Context(), namespaceName, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "命名空间")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// cleanNamespaceForYAML 清理 Namespace 对象用于 YAML 输出
func cleanNamespaceForYAML(ns *v1.Namespace) map[string]interface{} {
	result := make(map[string]interface{})
	result["apiVersion"] = "v1"
	result["kind"] = "Namespace"
	result["metadata"] = cleanMetadata(ns.ObjectMeta)
	return result
}

// ==================== ConfigMap 相关 ====================

// ConfigMapInfo ConfigMap 信息
type ConfigMapInfo struct {
	Name      string            `json:"name"`      // ConfigMap 名称
	Namespace string            `json:"namespace"` // 命名空间
	DataCount int               `json:"dataCount"` // 数据项数量
	Age       string            `json:"age"`       // 创建时间
	CreatedAt string            `json:"createdAt"` // 创建时间（完整格式）
	Labels    map[string]string `json:"labels"`    // 标签
}

// ListConfigMaps 获取 ConfigMap 列表
// @Summary 获取ConfigMap列表
// @Description 获取指定命名空间的 ConfigMap 列表
// @Tags Kubernetes/配置
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string false "命名空间"
// @Success 200 {object} map[string]interface{} "ConfigMap列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/configmaps [get]
func (h *ResourceHandler) ListConfigMaps(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	configMaps, err := clientset.CoreV1().ConfigMaps(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "ConfigMap")
		return
	}

	configMapInfos := make([]ConfigMapInfo, 0, len(configMaps.Items))
	for _, cm := range configMaps.Items {
		// 确保 labels 不为 nil
		labels := cm.Labels
		if labels == nil {
			labels = make(map[string]string)
		}

		configMapInfo := ConfigMapInfo{
			Name:      cm.Name,
			Namespace: cm.Namespace,
			DataCount: len(cm.Data),
			Age:       calculateAge(cm.CreationTimestamp.Time),
			CreatedAt: cm.CreationTimestamp.Format("2006-01-02 15:04:05"),
			Labels:    labels,
		}

		configMapInfos = append(configMapInfos, configMapInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    configMapInfos,
	})
}

// GetConfigMapYAML 获取 ConfigMap YAML
func (h *ResourceHandler) GetConfigMapYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	configMap, err := clientset.CoreV1().ConfigMaps(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "ConfigMap")
		return
	}

	// 使用清理函数移除不需要的字段
	cleaned := cleanConfigMapForYAML(configMap)

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{
			"items":    cleaned,
			"total":    0,
			"page":     0,
			"pageSize": 0,
		},
		"msg": "获取成功",
	})
}

// UpdateConfigMapYAML 更新 ConfigMap YAML
func (h *ResourceHandler) UpdateConfigMapYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	// 从 query 参数获取 clusterId
	clusterIDStr := c.Query("clusterId")
	if clusterIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 参数",
		})
		return
	}

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "clusterId 参数格式错误",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析请求体为 map，以便清除不可变字段
	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析请求体失败: " + err.Error(),
		})
		return
	}

	// 验证并清除metadata中的不可变字段
	if metadata, ok := jsonData["metadata"].(map[string]interface{}); ok {
		if jsonName, ok := metadata["name"].(string); ok && jsonName != name {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "资源名称与URL中的不一致",
			})
			return
		}
		if jsonNamespace, ok := metadata["namespace"].(string); ok && jsonNamespace != namespace {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "命名空间与URL中的不一致",
			})
			return
		}
		// 清除不可变字段
		delete(metadata, "uid")
		delete(metadata, "selfLink")
		delete(metadata, "creationTimestamp")
		delete(metadata, "deletionTimestamp")
		delete(metadata, "deletionGracePeriodSeconds")
		delete(metadata, "generation")
		delete(metadata, "resourceVersion")
	}

	// 转换为 JSON 用于 PATCH
	patchData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化Patch数据失败: " + err.Error(),
		})
		return
	}

	// 使用 Patch 方法更新，避免不可变字段冲突
	_, err = clientset.CoreV1().ConfigMaps(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
	if err != nil {
		HandleK8sError(c, err, "ConfigMap")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteConfigMap 删除 ConfigMap
func (h *ResourceHandler) DeleteConfigMap(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().ConfigMaps(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "ConfigMap")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ==================== Secret 相关 ====================

// SecretInfo Secret 信息
type SecretInfo struct {
	Name      string            `json:"name"`      // Secret 名称
	Namespace string            `json:"namespace"` // 命名空间
	Type      string            `json:"type"`      // Secret 类型
	DataCount int               `json:"dataCount"` // 数据项数量
	Age       string            `json:"age"`       // 创建时间
	Labels    map[string]string `json:"labels"`    // 标签
}

// ListSecrets 获取 Secret 列表
// @Summary 获取Secret列表
// @Description 获取指定命名空间的 Secret 列表
// @Tags Kubernetes/配置
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string false "命名空间"
// @Success 200 {object} map[string]interface{} "Secret列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/secrets [get]
func (h *ResourceHandler) ListSecrets(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	// 获取当前用户 ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	// 使用用户凭据获取 clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	secrets, err := clientset.CoreV1().Secrets(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "Secret")
		return
	}

	secretInfos := make([]SecretInfo, 0, len(secrets.Items))
	for _, s := range secrets.Items {
		// 确保 labels 不为 nil
		labels := s.Labels
		if labels == nil {
			labels = make(map[string]string)
		}

		secretInfo := SecretInfo{
			Name:      s.Name,
			Namespace: s.Namespace,
			Type:      string(s.Type),
			DataCount: len(s.Data),
			Age:       calculateAge(s.CreationTimestamp.Time),
			Labels:    labels,
		}

		secretInfos = append(secretInfos, secretInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    secretInfos,
	})
}

// GetSecretYAML 获取 Secret YAML
func (h *ResourceHandler) GetSecretYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	secret, err := clientset.CoreV1().Secrets(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "Secret")
		return
	}

	// 使用清理函数移除不需要的字段
	cleaned := cleanSecretForYAML(secret)

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{
			"items":    cleaned,
			"total":    0,
			"page":     0,
			"pageSize": 0,
		},
		"msg": "获取成功",
	})
}

// UpdateSecretYAML 更新 Secret YAML
func (h *ResourceHandler) UpdateSecretYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	// 从 query 参数获取 clusterId
	clusterIDStr := c.Query("clusterId")
	if clusterIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 参数",
		})
		return
	}

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "clusterId 参数格式错误",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析请求体为 map，以便清除不可变字段
	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析请求体失败: " + err.Error(),
		})
		return
	}

	// 验证并清除metadata中的不可变字段
	if metadata, ok := jsonData["metadata"].(map[string]interface{}); ok {
		if jsonName, ok := metadata["name"].(string); ok && jsonName != name {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "资源名称与URL中的不一致",
			})
			return
		}
		if jsonNamespace, ok := metadata["namespace"].(string); ok && jsonNamespace != namespace {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": "命名空间与URL中的不一致",
			})
			return
		}
		// 清除不可变字段
		delete(metadata, "uid")
		delete(metadata, "selfLink")
		delete(metadata, "creationTimestamp")
		delete(metadata, "deletionTimestamp")
		delete(metadata, "deletionGracePeriodSeconds")
		delete(metadata, "generation")
		delete(metadata, "resourceVersion")
	}

	// 转换为 JSON 用于 PATCH
	patchData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化Patch数据失败: " + err.Error(),
		})
		return
	}

	// 使用 Patch 方法更新，避免不可变字段冲突
	_, err = clientset.CoreV1().Secrets(namespace).Patch(c.Request.Context(), name, types.MergePatchType, patchData, metav1.PatchOptions{})
	if err != nil {
		HandleK8sError(c, err, "Secret")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteSecret 删除 Secret
func (h *ResourceHandler) DeleteSecret(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().Secrets(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "Secret")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// GetPodLogs 获取Pod日志
// @Summary 获取Pod日志
// @Description 获取指定 Pod 容器的日志
// @Tags Kubernetes/工作负载
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string true "命名空间"
// @Param name query string true "Pod名称"
// @Param container query string false "容器名称"
// @Param tailLines query int false "返回日志行数"
// @Param previous query bool false "是否获取上一个容器的日志"
// @Success 200 {object} map[string]interface{} "Pod日志"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/pods/logs [get]
func (h *ResourceHandler) GetPodLogs(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	namespace := c.Query("namespace")
	podName := c.Query("podName")
	container := c.Query("container")
	tailLinesStr := c.DefaultQuery("tailLines", "100")
	previous := strings.EqualFold(c.DefaultQuery("previous", "false"), "true")
	timestamps := !strings.EqualFold(c.DefaultQuery("timestamps", "true"), "false")

	if clusterIDStr == "" || namespace == "" || podName == "" || container == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少必要参数: clusterId, namespace, podName, container",
		})
		return
	}

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	tailLines, err := strconv.ParseInt(tailLinesStr, 10, 64)
	if err != nil {
		tailLines = 100
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 获取Pod日志请求
	podLogOptions := &v1.PodLogOptions{
		Container:  container,
		Timestamps: timestamps,
		Previous:   previous,
	}

	// 只有当 tailLines > 0 时才设置 TailLines 参数
	// tailLines = 0 表示获取全部日志（不传 TailLines 参数）
	if tailLines > 0 {
		podLogOptions.TailLines = &tailLines
	}

	req := clientset.CoreV1().Pods(namespace).GetLogs(podName, podLogOptions)

	logStream, err := req.Stream(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取日志失败: " + err.Error(),
		})
		return
	}
	defer logStream.Close()

	// 读取日志内容
	logs, err := io.ReadAll(logStream)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "读取日志失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data": gin.H{
			"logs": string(logs),
		},
	})
}

// GetPodsMetrics 获取Pod的实际使用指标（CPU和内存）
func (h *ResourceHandler) GetPodsMetrics(c *gin.Context) {
	namespace := c.Query("namespace")
	clusterIDStr := c.Query("clusterId")

	if clusterIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少必要参数: clusterId",
		})
		return
	}

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取 metrics clientset
	metricsClient, err := h.clusterService.GetCachedMetricsClientset(c.Request.Context(), uint(clusterID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取 metrics client 失败: " + err.Error(),
		})
		return
	}

	// 获取所有 Pod metrics
	allPodMetrics, err := metricsClient.MetricsV1beta1().PodMetricses(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取 Pod metrics 失败: " + err.Error(),
		})
		return
	}

	// 构建返回数据：map[podName] -> metrics
	metricsMap := make(map[string]interface{})
	for _, pm := range allPodMetrics.Items {
		podName := pm.Name

		// CPU 使用量（从 MilliCPU 转换）
		cpuUsage := int64(0)
		if pm.Containers != nil {
			for _, c := range pm.Containers {
				if c.Usage != nil {
					cpuUsage += c.Usage.Cpu().MilliValue()
				}
			}
		}

		// 内存使用量（从字节转换）
		memoryUsage := int64(0)
		if pm.Containers != nil {
			for _, c := range pm.Containers {
				if c.Usage != nil {
					memoryUsage += c.Usage.Memory().Value()
				}
			}
		}

		metricsMap[podName] = map[string]interface{}{
			"cpu":       cpuUsage,    // 毫核
			"memory":    memoryUsage, // 字节
			"cpuStr":    formatCPUMetrics(cpuUsage),
			"memoryStr": formatMemoryMetrics(memoryUsage),
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data": gin.H{
			"metrics": metricsMap,
		},
	})
}

// formatCPUMetrics 格式化 CPU 使用量
func formatCPUMetrics(milliValue int64) string {
	if milliValue == 0 {
		return "-"
	}
	if milliValue >= 1000 {
		return fmt.Sprintf("%.1f Core", float64(milliValue)/1000)
	}
	return fmt.Sprintf("%dm", milliValue)
}

// formatMemoryMetrics 格式化内存使用量
func formatMemoryMetrics(bytes int64) string {
	if bytes == 0 {
		return "-"
	}
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)
	if bytes >= GB {
		return fmt.Sprintf("%.1f Gi", float64(bytes)/float64(GB))
	}
	if bytes >= MB {
		return fmt.Sprintf("%.0f Mi", float64(bytes)/float64(MB))
	}
	if bytes >= KB {
		return fmt.Sprintf("%.0f Ki", float64(bytes)/float64(KB))
	}
	return fmt.Sprintf("%d B", bytes)
}

// PodShellWebSocket Pod容器Shell WebSocket连接
// @Summary Pod终端WebSocket
// @Description 通过 WebSocket 连接到 Pod 容器的终端
// @Tags Kubernetes/终端
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string true "命名空间"
// @Param pod query string true "Pod名称"
// @Param container query string false "容器名称"
// @Success 101 {string} string "WebSocket连接升级成功"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Router /plugins/kubernetes/shell/pods [get]
func (h *ResourceHandler) PodShellWebSocket(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	if clusterIDStr == "" {
		clusterIDStr = c.Query("clusterID")
	}
	namespace := c.Query("namespace")
	podName := c.Query("podName")
	if podName == "" {
		podName = c.Query("pod")
	}
	containerName := c.Query("container")
	if containerName == "" {
		containerName = c.Query("containerName")
	}

	if clusterIDStr == "" || namespace == "" || podName == "" {
		fmt.Printf("❌ [PodShell] 缺少必要参数: clusterId=%s, namespace=%s, podName=%s, container=%s\n",
			clusterIDStr, namespace, podName, containerName)
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少必要参数 (clusterId, namespace, podName)",
		})
		return
	}

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 获取当前用户ID（从认证中间件设置的 context 中获取）
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取用户名（从认证中间件设置的 context 中获取）
	username := ""
	if usernameVal, exists := c.Get("username"); exists {
		username = usernameVal.(string)
	}

	// 标准化 WebSocket 升级头，规避反向代理丢头 400
	normalizeWSRequest(c.Request)

	// 升级到 WebSocket 连接
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		fmt.Printf("❌ [PodShell] WebSocket Upgrade 握手失败: %v, ClientIP: %s, Host: %s, Upgrade: %s, Connection: %s, Subprotocols: %v\n",
			err, c.ClientIP(), c.Request.Host, c.GetHeader("Upgrade"), c.GetHeader("Connection"), c.GetHeader("Sec-WebSocket-Protocol"))
		return
	}
	defer conn.Close()

	fmt.Printf("🐚 WebSocket shell connected to pod %s/%s, container %s, clusterID=%d, user=%s\n", namespace, podName, containerName, clusterID, username)

	// 获取 REST config
	restConfig, err := h.clusterService.GetRESTConfig(uint(clusterID), currentUserID.(uint))
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("获取集群配置失败: "+err.Error()+"\r\n"))
		return
	}

	// 如果前端未指定容器名，尝试获取 Pod 信息并使用第一个容器
	if containerName == "" {
		if clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID.(uint)); err == nil {
			if pod, err := clientset.CoreV1().Pods(namespace).Get(c.Request.Context(), podName, metav1.GetOptions{}); err == nil && len(pod.Spec.Containers) > 0 {
				containerName = pod.Spec.Containers[0].Name
			}
		}
	}

	// 构造 exec URL
	serverURL, err := url.Parse(restConfig.Host)
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("解析集群 URL 失败: "+err.Error()+"\r\n"))
		return
	}

	// 构造 query 参数
	query := url.Values{}
	if containerName != "" {
		query.Set("container", containerName)
	}
	query.Set("stdin", "true")
	query.Set("stdout", "true")
	query.Set("stderr", "true")
	query.Set("tty", "true")

	// 添加要执行的命令
	query.Add("command", "/bin/sh")
	query.Add("command", "-c")
	query.Add("command", "command -v bash >/dev/null 2>&1 && exec bash || exec sh")

	execURL := &url.URL{
		Scheme:   serverURL.Scheme,
		Host:     serverURL.Host,
		Path:     fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/exec", namespace, podName),
		RawQuery: query.Encode(),
	}

	fmt.Printf("🐚 Exec URL: %s\n", execURL.String())

	// 创建 SPDY executor
	executor, err := remotecommand.NewSPDYExecutor(restConfig, "POST", execURL)
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("创建 executor 失败: "+err.Error()+"\r\n"))
		return
	}

	// 创建录制器（录制目录）
	recordingDir := "./data/terminal-recordings"
	recorder, err := NewAsciinemaRecorder(recordingDir, 120, 30)
	if err != nil {
		// 录制失败不影响终端使用，只是不录制
		recorder = nil
	}

	// 创建 WebSocket 读写器（带录制功能）
	wsReader := &RecordingWebSocketReader{
		conn:      conn,
		data:      make(chan []byte, 256),
		recorder:  recorder,
		startTime: time.Now(),
	}
	wsWriter := &RecordingWebSocketWriter{
		conn:      conn,
		recorder:  recorder,
		startTime: time.Now(),
	}

	// 处理 WebSocket 消息
	done := make(chan struct{})
	// 创建可取消的 context
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		defer close(done)
		defer close(wsReader.data) // 关闭 channel，通知 Read() 返回 EOF
		defer cancel()             // 当 goroutine 结束时取消 context
		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				return
			}
			wsReader.data <- message
		}
	}()

	// 流式处理
	err = executor.StreamWithContext(ctx, remotecommand.StreamOptions{
		Stdin:  wsReader,
		Stdout: wsWriter,
		Stderr: wsWriter,
		Tty:    true,
	})

	// 等待读取 goroutine 结束
	<-done

	// 关闭录制器并保存会话记录
	if recorder != nil {
		duration := recorder.GetDuration()
		fileSize := recorder.GetFileSize()
		recordingPath := recorder.GetRecordingPath()

		recorder.Close()

		// 获取集群名称
		var cluster models.Cluster
		clusterName := ""
		if err := h.db.First(&cluster, clusterID).Error; err == nil {
			clusterName = cluster.Alias
			if clusterName == "" {
				clusterName = cluster.Name
			}
		} else {
			clusterName = fmt.Sprintf("Cluster-%d", clusterID)
		}

		// 保存会话记录到数据库（所有会话都记录）
		session := model.TerminalSession{
			ClusterID:     uint(clusterID),
			ClusterName:   clusterName,
			Namespace:     namespace,
			PodName:       podName,
			ContainerName: containerName,
			UserID:        currentUserID.(uint),
			Username:      username,
			RecordingPath: recordingPath,
			Duration:      duration,
			FileSize:      fileSize,
			Status:        model.SessionStatusCompleted,
		}

		h.db.Create(&session)
	}
}

// PauseWorkload 暂停/恢复工作负载
func (h *ResourceHandler) PauseWorkload(c *gin.Context) {
	fmt.Printf("🎯 PauseWorkload called\n")

	var req struct {
		ClusterID uint   `json:"clusterId" binding:"required"`
		Namespace string `json:"namespace" binding:"required"`
		Name      string `json:"name" binding:"required"`
		Type      string `json:"type" binding:"required"`
		Paused    bool   `json:"paused"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		fmt.Printf("❌ Bind error: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "参数错误: " + err.Error(),
		})
		return
	}

	fmt.Printf("✅ Parsed: ClusterID=%d, Namespace=%s, Name=%s, Type=%s, Paused=%v\n",
		req.ClusterID, req.Namespace, req.Name, req.Type, req.Paused)

	// 获取 clientset
	clientset, err := h.clusterService.GetCachedClientset(c.Request.Context(), req.ClusterID)
	if err != nil {
		fmt.Printf("❌ GetCachedClientset error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群 clientset 失败: " + err.Error(),
		})
		return
	}
	fmt.Printf("✅ Got clientset\n")

	switch req.Type {
	case "Deployment":
		fmt.Printf("📦 Processing Deployment...\n")
		deployment, err := clientset.AppsV1().Deployments(req.Namespace).Get(c.Request.Context(), req.Name, metav1.GetOptions{})
		if err != nil {
			fmt.Printf("❌ Get Deployment error: %v\n", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "获取 Deployment 失败: " + err.Error(),
			})
			return
		}
		fmt.Printf("✅ Got Deployment, current paused=%v\n", deployment.Spec.Paused)

		// 更新暂停状态
		deployment.Spec.Paused = req.Paused
		fmt.Printf("📝 Setting paused to %v\n", req.Paused)

		updatedDeployment, err := clientset.AppsV1().Deployments(req.Namespace).Update(c.Request.Context(), deployment, metav1.UpdateOptions{})
		if err != nil {
			fmt.Printf("❌ Update Deployment error: %v\n", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "更新 Deployment 失败: " + err.Error(),
			})
			return
		}
		fmt.Printf("✅ Deployment updated, new paused=%v\n", updatedDeployment.Spec.Paused)

	default:
		fmt.Printf("❌ Unsupported workload type: %s\n", req.Type)
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "不支持的工作负载类型: " + req.Type,
		})
		return
	}

	fmt.Printf("✅ Sending success response\n")
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "操作成功",
		"data": gin.H{
			"paused": req.Paused,
		},
	})
}

// RollbackWorkload 回滚工作负载到指定版本
func (h *ResourceHandler) RollbackWorkload(c *gin.Context) {
	fmt.Printf("🔄 RollbackWorkload called\n")

	var req struct {
		ClusterID uint   `json:"clusterId" binding:"required"`
		Namespace string `json:"namespace" binding:"required"`
		Name      string `json:"name" binding:"required"`
		Type      string `json:"type" binding:"required"`
		Revision  string `json:"revision" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		fmt.Printf("❌ Bind error: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "参数错误: " + err.Error(),
		})
		return
	}

	fmt.Printf("✅ Parsed: ClusterID=%d, Namespace=%s, Name=%s, Type=%s, Revision=%s\n",
		req.ClusterID, req.Namespace, req.Name, req.Type, req.Revision)

	// 获取 clientset
	clientset, err := h.clusterService.GetCachedClientset(c.Request.Context(), req.ClusterID)
	if err != nil {
		fmt.Printf("❌ GetCachedClientset error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群 clientset 失败: " + err.Error(),
		})
		return
	}
	fmt.Printf("✅ Got clientset\n")

	switch req.Type {
	case "Deployment":
		fmt.Printf("📦 Processing Deployment rollback...\n")

		// 使用 Kubernetes Rollback API (如果可用) 或者手动回滚
		// 注意：Kubernetes 1.15+ 移除了 rollout undo 命令，需要使用其他方式
		// 这里我们使用创建新的 ReplicaSet 的方式来回滚

		// 首先找到对应版本的 ReplicaSet
		replicaSets, err := clientset.AppsV1().ReplicaSets(req.Namespace).List(c.Request.Context(), metav1.ListOptions{
			LabelSelector: fmt.Sprintf("app=%s", req.Name), // 假设有 app 标签
		})
		if err != nil {
			fmt.Printf("❌ List ReplicaSets error: %v\n", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "获取 ReplicaSet 列表失败: " + err.Error(),
			})
			return
		}

		// 找到匹配 revision 的 ReplicaSet
		var targetReplicaSet *appsv1.ReplicaSet
		for i := range replicaSets.Items {
			rs := &replicaSets.Items[i]
			revision := rs.Annotations["deployment.kubernetes.io/revision"]
			if revision == req.Revision {
				targetReplicaSet = rs
				break
			}
		}

		if targetReplicaSet == nil {
			fmt.Printf("❌ Target ReplicaSet not found for revision %s\n", req.Revision)
			c.JSON(http.StatusNotFound, gin.H{
				"code":    404,
				"message": "未找到指定版本的 ReplicaSet",
			})
			return
		}

		fmt.Printf("✅ Found target ReplicaSet: %s\n", targetReplicaSet.Name)

		// 获取当前 Deployment
		deployment, err := clientset.AppsV1().Deployments(req.Namespace).Get(c.Request.Context(), req.Name, metav1.GetOptions{})
		if err != nil {
			fmt.Printf("❌ Get Deployment error: %v\n", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "获取 Deployment 失败: " + err.Error(),
			})
			return
		}

		// 更新 Deployment 的 template 来匹配目标 ReplicaSet
		deployment.Spec.Template = targetReplicaSet.Spec.Template

		// 更新 Deployment
		_, err = clientset.AppsV1().Deployments(req.Namespace).Update(c.Request.Context(), deployment, metav1.UpdateOptions{})
		if err != nil {
			fmt.Printf("❌ Update Deployment error: %v\n", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "回滚 Deployment 失败: " + err.Error(),
			})
			return
		}

		fmt.Printf("✅ Deployment rolled back successfully\n")

	default:
		fmt.Printf("❌ Unsupported workload type: %s\n", req.Type)
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "不支持的工作负载类型: " + req.Type,
		})
		return
	}

	fmt.Printf("✅ Sending success response\n")
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "回滚成功",
		"data": gin.H{
			"revision": req.Revision,
		},
	})
}

// BatchWorkloadsRequest 批量工作负载操作请求
type BatchWorkloadsRequest struct {
	ClusterID uint           `json:"clusterId" binding:"required"`
	Workloads []WorkloadItem `json:"workloads" binding:"required"`
}

// WorkloadItem 工作负载项
type WorkloadItem struct {
	Namespace string `json:"namespace" binding:"required"`
	Name      string `json:"name" binding:"required"`
	Type      string `json:"type" binding:"required"` // Deployment, StatefulSet, DaemonSet, Job, CronJob, Pod
}

// BatchWorkloadResult 批量工作负载操作结果
type BatchWorkloadResult struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Success   bool   `json:"success"`
	Message   string `json:"message"`
}

// BatchDeleteWorkloads 批量删除工作负载
func (h *ResourceHandler) BatchDeleteWorkloads(c *gin.Context) {
	var req BatchWorkloadsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.Workloads) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "工作负载列表不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), req.ClusterID, currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchWorkloadResult, 0, len(req.Workloads))

	for _, item := range req.Workloads {
		var err error

		switch item.Type {
		case "Deployment":
			err = clientset.AppsV1().Deployments(item.Namespace).Delete(c.Request.Context(), item.Name, metav1.DeleteOptions{})
		case "StatefulSet":
			err = clientset.AppsV1().StatefulSets(item.Namespace).Delete(c.Request.Context(), item.Name, metav1.DeleteOptions{})
		case "DaemonSet":
			err = clientset.AppsV1().DaemonSets(item.Namespace).Delete(c.Request.Context(), item.Name, metav1.DeleteOptions{})
		case "Job":
			err = clientset.BatchV1().Jobs(item.Namespace).Delete(c.Request.Context(), item.Name, metav1.DeleteOptions{})
		case "CronJob":
			err = clientset.BatchV1().CronJobs(item.Namespace).Delete(c.Request.Context(), item.Name, metav1.DeleteOptions{})
		case "Pod":
			err = clientset.CoreV1().Pods(item.Namespace).Delete(c.Request.Context(), item.Name, metav1.DeleteOptions{})
		default:
			err = fmt.Errorf("不支持的工作负载类型: %s", item.Type)
		}

		if err != nil {
			results = append(results, BatchWorkloadResult{
				Namespace: item.Namespace,
				Name:      item.Name,
				Type:      item.Type,
				Success:   false,
				Message:   err.Error(),
			})
		} else {
			results = append(results, BatchWorkloadResult{
				Namespace: item.Namespace,
				Name:      item.Name,
				Type:      item.Type,
				Success:   true,
				Message:   "删除成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量删除操作完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// BatchRestartWorkloads 批量重启工作负载
func (h *ResourceHandler) BatchRestartWorkloads(c *gin.Context) {
	var req BatchWorkloadsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.Workloads) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "工作负载列表不能为空",
		})
		return
	}

	// 添加调试日志
	fmt.Printf("🔄 [BatchRestartWorkloads] 收到重启请求，集群ID: %d，工作负载数量: %d\n", req.ClusterID, len(req.Workloads))
	for i, w := range req.Workloads {
		fmt.Printf("  [%d] Namespace: %s, Name: %s, Type: %s\n", i+1, w.Namespace, w.Name, w.Type)
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), req.ClusterID, currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchWorkloadResult, 0, len(req.Workloads))

	for _, item := range req.Workloads {
		var err error

		// 重启策略：对于支持重启的工作负载，通过触发滚动更新来重启
		// 对于 Pod，直接删除并让它重新创建

		switch item.Type {
		case "Deployment":
			// 通过更新 annotations 触发滚动更新
			fmt.Printf("  🔄 正在重启 Deployment: %s/%s\n", item.Namespace, item.Name)
			deployment, getErr := clientset.AppsV1().Deployments(item.Namespace).Get(c.Request.Context(), item.Name, metav1.GetOptions{})
			if getErr == nil {
				if deployment.Spec.Template.Annotations == nil {
					deployment.Spec.Template.Annotations = make(map[string]string)
				}
				// 添加时间戳触发更新
				deployment.Spec.Template.Annotations["kubectl.kubernetes.io/restartedAt"] = time.Now().Format(time.RFC3339)
				_, err = clientset.AppsV1().Deployments(item.Namespace).Update(c.Request.Context(), deployment, metav1.UpdateOptions{})
				fmt.Printf("  ✅ Deployment %s/%s 重启%v\n", item.Namespace, item.Name, map[bool]string{true: "成功", false: "失败"}[err == nil])
			} else {
				err = getErr
				fmt.Printf("  ❌ Deployment %s/%s 获取失败: %v\n", item.Namespace, item.Name, getErr)
			}

		case "StatefulSet":
			// StatefulSet 也支持同样的重启方式
			statefulSet, getErr := clientset.AppsV1().StatefulSets(item.Namespace).Get(c.Request.Context(), item.Name, metav1.GetOptions{})
			if getErr == nil {
				if statefulSet.Spec.Template.Annotations == nil {
					statefulSet.Spec.Template.Annotations = make(map[string]string)
				}
				statefulSet.Spec.Template.Annotations["kubectl.kubernetes.io/restartedAt"] = time.Now().Format(time.RFC3339)
				_, err = clientset.AppsV1().StatefulSets(item.Namespace).Update(c.Request.Context(), statefulSet, metav1.UpdateOptions{})
			} else {
				err = getErr
			}

		case "DaemonSet":
			// DaemonSet 也支持同样的重启方式
			daemonSet, getErr := clientset.AppsV1().DaemonSets(item.Namespace).Get(c.Request.Context(), item.Name, metav1.GetOptions{})
			if getErr == nil {
				if daemonSet.Spec.Template.Annotations == nil {
					daemonSet.Spec.Template.Annotations = make(map[string]string)
				}
				daemonSet.Spec.Template.Annotations["kubectl.kubernetes.io/restartedAt"] = time.Now().Format(time.RFC3339)
				_, err = clientset.AppsV1().DaemonSets(item.Namespace).Update(c.Request.Context(), daemonSet, metav1.UpdateOptions{})
			} else {
				err = getErr
			}

		case "Pod":
			// Pod 通过删除让它重新创建（如果由控制器管理）
			// 或者记录不支持单独重启
			err = fmt.Errorf("Pod 不支持直接重启，请删除后由控制器重建")

		case "Job":
			// Job 不支持重启，只能重新创建
			err = fmt.Errorf("Job 不支持重启，请删除后重新创建")

		default:
			err = fmt.Errorf("不支持的工作负载类型: %s", item.Type)
		}

		if err != nil {
			results = append(results, BatchWorkloadResult{
				Namespace: item.Namespace,
				Name:      item.Name,
				Type:      item.Type,
				Success:   false,
				Message:   err.Error(),
			})
		} else {
			results = append(results, BatchWorkloadResult{
				Namespace: item.Namespace,
				Name:      item.Name,
				Type:      item.Type,
				Success:   true,
				Message:   "重启成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量重启操作完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// BatchPauseWorkloads 批量停止工作负载
func (h *ResourceHandler) BatchPauseWorkloads(c *gin.Context) {
	var req BatchWorkloadsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.Workloads) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "工作负载列表不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), req.ClusterID, currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchWorkloadResult, 0, len(req.Workloads))

	for _, item := range req.Workloads {
		var err error

		switch item.Type {
		case "Deployment":
			deployment, err := clientset.AppsV1().Deployments(item.Namespace).Get(c.Request.Context(), item.Name, metav1.GetOptions{})
			if err == nil {
				deployment.Spec.Paused = true
				_, err = clientset.AppsV1().Deployments(item.Namespace).Update(c.Request.Context(), deployment, metav1.UpdateOptions{})
			}

		case "StatefulSet":
			// StatefulSet 不支持 paused，需要通过将副本数设为0来实现"停止"
			statefulSet, err := clientset.AppsV1().StatefulSets(item.Namespace).Get(c.Request.Context(), item.Name, metav1.GetOptions{})
			if err == nil {
				// 保存原始副本数
				if statefulSet.Annotations == nil {
					statefulSet.Annotations = make(map[string]string)
				}
				statefulSet.Annotations["opshub/original-replicas"] = fmt.Sprintf("%d", *statefulSet.Spec.Replicas)
				zero := int32(0)
				statefulSet.Spec.Replicas = &zero
				_, err = clientset.AppsV1().StatefulSets(item.Namespace).Update(c.Request.Context(), statefulSet, metav1.UpdateOptions{})
			}

		case "DaemonSet":
			// DaemonSet 不支持停止
			err = fmt.Errorf("DaemonSet 不支持停止操作")

		case "Job", "Pod":
			err = fmt.Errorf("%s 不支持停止操作", item.Type)

		default:
			err = fmt.Errorf("不支持的工作负载类型: %s", item.Type)
		}

		if err != nil {
			results = append(results, BatchWorkloadResult{
				Namespace: item.Namespace,
				Name:      item.Name,
				Type:      item.Type,
				Success:   false,
				Message:   err.Error(),
			})
		} else {
			results = append(results, BatchWorkloadResult{
				Namespace: item.Namespace,
				Name:      item.Name,
				Type:      item.Type,
				Success:   true,
				Message:   "停止成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量停止操作完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// BatchResumeWorkloads 批量启动工作负载
func (h *ResourceHandler) BatchResumeWorkloads(c *gin.Context) {
	var req BatchWorkloadsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.Workloads) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "工作负载列表不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	// 获取clientset
	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), req.ClusterID, currentUserID.(uint))
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	results := make([]BatchWorkloadResult, 0, len(req.Workloads))

	for _, item := range req.Workloads {
		var err error

		switch item.Type {
		case "Deployment":
			deployment, err := clientset.AppsV1().Deployments(item.Namespace).Get(c.Request.Context(), item.Name, metav1.GetOptions{})
			if err == nil {
				deployment.Spec.Paused = false
				_, err = clientset.AppsV1().Deployments(item.Namespace).Update(c.Request.Context(), deployment, metav1.UpdateOptions{})
			}

		case "StatefulSet":
			// StatefulSet 恢复副本数
			statefulSet, err := clientset.AppsV1().StatefulSets(item.Namespace).Get(c.Request.Context(), item.Name, metav1.GetOptions{})
			if err == nil {
				// 尝试从 annotations 获取原始副本数
				if originalReplicasStr, ok := statefulSet.Annotations["opshub/original-replicas"]; ok {
					originalReplicas, err := strconv.ParseInt(originalReplicasStr, 10, 32)
					if err == nil && originalReplicas > 0 {
						replicas := int32(originalReplicas)
						statefulSet.Spec.Replicas = &replicas
					}
				} else {
					// 如果没有保存原始副本数，默认设为1
					one := int32(1)
					statefulSet.Spec.Replicas = &one
				}
				delete(statefulSet.Annotations, "opshub/original-replicas")
				_, err = clientset.AppsV1().StatefulSets(item.Namespace).Update(c.Request.Context(), statefulSet, metav1.UpdateOptions{})
			}

		case "DaemonSet", "Job", "Pod":
			err = fmt.Errorf("%s 不支持启动操作", item.Type)

		default:
			err = fmt.Errorf("不支持的工作负载类型: %s", item.Type)
		}

		if err != nil {
			results = append(results, BatchWorkloadResult{
				Namespace: item.Namespace,
				Name:      item.Name,
				Type:      item.Type,
				Success:   false,
				Message:   err.Error(),
			})
		} else {
			results = append(results, BatchWorkloadResult{
				Namespace: item.Namespace,
				Name:      item.Name,
				Type:      item.Type,
				Success:   true,
				Message:   "启动成功",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "批量启动操作完成",
		"data": gin.H{
			"results": results,
		},
	})
}

// FileInfo 文件信息
type FileInfo struct {
	Name    string `json:"name"`
	Size    string `json:"size"`
	Mode    string `json:"mode"`
	IsDir   bool   `json:"isDir"`
	ModTime string `json:"modTime"`
	User    string `json:"user"`
	Group   string `json:"group"`
	Link    string `json:"link"`
	Path    string `json:"path"`
}

// GetPodDetail 获取 Pod 详情
func (h *ResourceHandler) GetPodDetail(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	namespace := c.Param("namespace")
	podName := c.Param("name")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID.(uint))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	pod, err := clientset.CoreV1().Pods(namespace).Get(c.Request.Context(), podName, metav1.GetOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取 Pod 失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    pod,
	})
}

// GetPodEvents 获取 Pod 事件
func (h *ResourceHandler) GetPodEvents(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	namespace := c.Param("namespace")
	podName := c.Param("name")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "未授权",
		})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID.(uint))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	events, err := clientset.CoreV1().Events(namespace).List(c.Request.Context(), metav1.ListOptions{
		FieldSelector: fmt.Sprintf("involvedObject.name=%s", podName),
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取事件失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"events": events.Items,
	})
}

// ListContainerFiles 列出容器文件
func (h *ResourceHandler) ListContainerFiles(c *gin.Context) {
	clusterIDStr := c.Query("cluster_id")
	if clusterIDStr == "" {
		clusterIDStr = c.Query("clusterId")
	}
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 400,
			"msg":  "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	podName := c.Query("podName")
	containerName := c.Query("containerName")
	path := c.Query("path")

	if namespace == "" || podName == "" || containerName == "" {
		c.JSON(http.StatusOK, gin.H{
			"code": 400,
			"msg":  "缺少必要参数",
		})
		return
	}

	if path == "" {
		path = "/"
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	restConfig, err := h.clusterService.GetRESTConfig(uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "获取集群配置失败: " + err.Error(),
		})
		return
	}

	serverURL, err := url.Parse(restConfig.Host)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "解析集群 URL 失败: " + err.Error(),
		})
		return
	}

	query := url.Values{}
	query.Set("container", containerName)
	query.Set("stdin", "true")
	query.Set("stdout", "true")
	query.Set("stderr", "true")
	query.Set("tty", "false")

	cmdStr := fmt.Sprintf("ls -la '%s'", path)
	query.Add("command", "sh")
	query.Add("command", "-c")
	query.Add("command", cmdStr)

	execURL := &url.URL{
		Scheme:   serverURL.Scheme,
		Host:     serverURL.Host,
		Path:     fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/exec", namespace, podName),
		RawQuery: query.Encode(),
	}

	executor, err := remotecommand.NewSPDYExecutor(restConfig, "POST", execURL)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "创建 executor 失败: " + err.Error(),
		})
		return
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()

	go func() {
		pw.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	err = executor.StreamWithContext(ctx, remotecommand.StreamOptions{
		Stdin:  pr,
		Stdout: &stdout,
		Stderr: &stderr,
		Tty:    false,
	})

	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "执行命令失败: " + err.Error(),
		})
		return
	}

	output := stdout.String()
	files := parseLsOutput(output)

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{
			"files": files,
		},
		"msg": "获取成功",
	})
}

// DownloadContainerFile 下载容器文件
func (h *ResourceHandler) DownloadContainerFile(c *gin.Context) {
	clusterIDStr := c.Query("cluster_id")
	if clusterIDStr == "" {
		clusterIDStr = c.Query("clusterId")
	}
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 400,
			"msg":  "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	podName := c.Query("podName")
	containerName := c.Query("containerName")
	path := c.Query("path")

	if namespace == "" || podName == "" || containerName == "" || path == "" {
		c.JSON(http.StatusOK, gin.H{
			"code": 400,
			"msg":  "缺少必要参数",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	restConfig, err := h.clusterService.GetRESTConfig(uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "获取集群配置失败: " + err.Error(),
		})
		return
	}

	serverURL, err := url.Parse(restConfig.Host)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "解析集群 URL 失败: " + err.Error(),
		})
		return
	}

	query := url.Values{}
	query.Set("container", containerName)
	query.Set("stdin", "true")
	query.Set("stdout", "true")
	query.Set("stderr", "true")
	query.Set("tty", "false")

	cmdStr := fmt.Sprintf("cat '%s' | base64", path)
	query.Add("command", "sh")
	query.Add("command", "-c")
	query.Add("command", cmdStr)

	execURL := &url.URL{
		Scheme:   serverURL.Scheme,
		Host:     serverURL.Host,
		Path:     fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/exec", namespace, podName),
		RawQuery: query.Encode(),
	}

	executor, err := remotecommand.NewSPDYExecutor(restConfig, "POST", execURL)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "创建 executor 失败: " + err.Error(),
		})
		return
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()

	go func() {
		pw.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	err = executor.StreamWithContext(ctx, remotecommand.StreamOptions{
		Stdin:  pr,
		Stdout: &stdout,
		Stderr: &stderr,
		Tty:    false,
	})

	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "读取文件失败: " + err.Error(),
		})
		return
	}

	decodedData, err := base64.StdEncoding.DecodeString(stdout.String())
	if err != nil {
		decodedData = stdout.Bytes()
	}

	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filepath.Base(path)))
	c.Data(http.StatusOK, "application/octet-stream", decodedData)
}

// UploadContainerFile 上传文件到容器
func (h *ResourceHandler) UploadContainerFile(c *gin.Context) {
	clusterIDStr := c.PostForm("cluster_id")
	if clusterIDStr == "" {
		clusterIDStr = c.PostForm("clusterId")
	}
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 400,
			"msg":  "无效的集群ID",
		})
		return
	}

	namespace := c.PostForm("namespace")
	podName := c.PostForm("podName")
	containerName := c.PostForm("containerName")
	path := c.PostForm("path")

	if namespace == "" || podName == "" || containerName == "" || path == "" {
		c.JSON(http.StatusOK, gin.H{
			"code": 400,
			"msg":  "缺少必要参数",
		})
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 400,
			"msg":  "获取上传文件失败: " + err.Error(),
		})
		return
	}

	// 构造完整的文件路径（目录 + 文件名）
	fileName := filepath.Base(file.Filename)
	targetPath := path
	if !strings.HasSuffix(targetPath, "/") {
		targetPath += "/"
	}
	targetPath += fileName

	src, err := file.Open()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "打开文件失败: " + err.Error(),
		})
		return
	}
	defer src.Close()

	fileData, err := io.ReadAll(src)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "读取文件失败: " + err.Error(),
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	restConfig, err := h.clusterService.GetRESTConfig(uint(clusterID), currentUserID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "获取集群配置失败: " + err.Error(),
		})
		return
	}

	serverURL, err := url.Parse(restConfig.Host)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "解析集群 URL 失败: " + err.Error(),
		})
		return
	}

	query := url.Values{}
	query.Set("container", containerName)
	query.Set("stdin", "true")
	query.Set("stdout", "true")
	query.Set("stderr", "true")
	query.Set("tty", "false")

	// 使用 base64 -d 从 stdin 读取并解码到文件
	cmdStr := fmt.Sprintf("base64 -d > '%s'", targetPath)
	query.Add("command", "sh")
	query.Add("command", "-c")
	query.Add("command", cmdStr)

	execURL := &url.URL{
		Scheme:   serverURL.Scheme,
		Host:     serverURL.Host,
		Path:     fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/exec", namespace, podName),
		RawQuery: query.Encode(),
	}

	executor, err := remotecommand.NewSPDYExecutor(restConfig, "POST", execURL)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "创建 executor 失败: " + err.Error(),
		})
		return
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	// 创建 pipe 用于 stdin
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()

	// 在 goroutine 中写入 base64 编码的文件内容到 stdin
	go func() {
		encodedContent := base64.StdEncoding.EncodeToString(fileData)
		pw.Write([]byte(encodedContent))
		pw.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	err = executor.StreamWithContext(ctx, remotecommand.StreamOptions{
		Stdin:  pr,
		Stdout: &stdout,
		Stderr: &stderr,
		Tty:    false,
	})

	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 500,
			"msg":  "上传文件失败: " + err.Error() + ", stderr: " + stderr.String(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"msg":  "文件上传成功",
	})
}

// parseLsOutput 解析 ls -la 命令的输出
func parseLsOutput(output string) []FileInfo {
	lines := strings.Split(output, "\n")
	var files []FileInfo

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "total") || strings.HasPrefix(line, "ERROR:") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 8 {
			continue
		}

		fileInfo := FileInfo{
			Mode:  fields[0],
			User:  fields[2],
			Group: fields[3],
			Size:  fields[4],
		}

		fileInfo.IsDir = strings.HasPrefix(fileInfo.Mode, "d")

		nameAndLink := strings.Join(fields[8:], " ")

		if idx := strings.Index(nameAndLink, " -> "); idx > 0 {
			fileInfo.Name = nameAndLink[:idx]
			fileInfo.Link = nameAndLink[idx+4:]
		} else {
			fileInfo.Name = nameAndLink
		}

		// 跳过 . 和 .. 目录
		if fileInfo.Name == "." || fileInfo.Name == ".." {
			continue
		}

		if len(fields) >= 8 {
			timeStr := strings.Join(fields[5:8], " ")
			fileInfo.ModTime = timeStr
		}

		files = append(files, fileInfo)
	}

	return files
}

// ==================== Storage 相关 ====================

// PVCInfo PersistentVolumeClaim 信息
type PVCInfo struct {
	Name         string            `json:"name"`
	Namespace    string            `json:"namespace"`
	Status       string            `json:"status"`
	Capacity     string            `json:"capacity"`
	AccessModes  []string          `json:"accessModes"`
	StorageClass string            `json:"storageClass"`
	VolumeName   string            `json:"volumeName"`
	Age          string            `json:"age"`
	Labels       map[string]string `json:"labels"`
}

// PVInfo PersistentVolume 信息
type PVInfo struct {
	Name          string            `json:"name"`
	Capacity      string            `json:"capacity"`
	AccessModes   []string          `json:"accessModes"`
	ReclaimPolicy string            `json:"reclaimPolicy"`
	Status        string            `json:"status"`
	Claim         string            `json:"claim"`
	StorageClass  string            `json:"storageClass"`
	Reason        string            `json:"reason"`
	Age           string            `json:"age"`
	Labels        map[string]string `json:"labels"`
}

// StorageClassInfo StorageClass 信息
type StorageClassInfo struct {
	Name                 string            `json:"name"`
	Provisioner          string            `json:"provisioner"`
	ReclaimPolicy        string            `json:"reclaimPolicy"`
	VolumeBindingMode    string            `json:"volumeBindingMode"`
	AllowVolumeExpansion bool              `json:"allowVolumeExpansion"`
	Age                  string            `json:"age"`
	Labels               map[string]string `json:"labels"`
}

// ListPersistentVolumeClaims 获取 PVC 列表
// @Summary 获取PVC列表
// @Description 获取指定命名空间的持久卷声明列表
// @Tags Kubernetes/存储
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Param namespace query string false "命名空间"
// @Success 200 {object} map[string]interface{} "PVC列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/persistentvolumeclaims [get]
func (h *ResourceHandler) ListPersistentVolumeClaims(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	pvcs, err := clientset.CoreV1().PersistentVolumeClaims(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "PVC")
		return
	}

	result := make([]PVCInfo, 0, len(pvcs.Items))
	for _, pvc := range pvcs.Items {
		accessModes := make([]string, len(pvc.Spec.AccessModes))
		for i, am := range pvc.Spec.AccessModes {
			accessModes[i] = string(am)
		}

		capacity := ""
		if pvc.Spec.Resources.Requests != nil {
			if storage, ok := pvc.Spec.Resources.Requests[v1.ResourceStorage]; ok {
				capacity = storage.String()
			}
		}

		storageClass := ""
		if pvc.Spec.StorageClassName != nil {
			storageClass = *pvc.Spec.StorageClassName
		}

		volumeName := ""
		if pvc.Spec.VolumeName != "" {
			volumeName = pvc.Spec.VolumeName
		}

		claim := PVCInfo{
			Name:         pvc.Name,
			Namespace:    pvc.Namespace,
			Status:       string(pvc.Status.Phase),
			Capacity:     capacity,
			AccessModes:  accessModes,
			StorageClass: storageClass,
			VolumeName:   volumeName,
			Age:          calculateAge(pvc.CreationTimestamp.Time),
			Labels:       pvc.Labels,
		}
		result = append(result, claim)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    result,
	})
}

// GetPersistentVolumeClaimYAML 获取 PVC YAML
func (h *ResourceHandler) GetPersistentVolumeClaimYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	pvc, err := clientset.CoreV1().PersistentVolumeClaims(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "PVC")
		return
	}

	// 使用清理函数移除不需要的字段
	cleaned := cleanPersistentVolumeClaimForYAML(pvc)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    cleaned,
	})
}

// UpdatePersistentVolumeClaimYAML 更新 PVC YAML
func (h *ResourceHandler) UpdatePersistentVolumeClaimYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的请求数据: " + err.Error(),
		})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	existingPVC, err := clientset.CoreV1().PersistentVolumeClaims(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "PVC")
		return
	}

	var pvc v1.PersistentVolumeClaim
	pvcData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化数据失败: " + err.Error(),
		})
		return
	}

	err = json.Unmarshal(pvcData, &pvc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "解析 PVC 数据失败: " + err.Error(),
		})
		return
	}

	pvc.ResourceVersion = existingPVC.ResourceVersion

	_, err = clientset.CoreV1().PersistentVolumeClaims(namespace).Update(c.Request.Context(), &pvc, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "PVC")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
	})
}

// DeletePersistentVolumeClaim 删除 PVC
func (h *ResourceHandler) DeletePersistentVolumeClaim(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().PersistentVolumeClaims(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "PVC")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
	})
}

// CreatePersistentVolumeClaimYAML 通过 YAML 创建 PVC
func (h *ResourceHandler) CreatePersistentVolumeClaimYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的请求数据: " + err.Error(),
		})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	var pvc v1.PersistentVolumeClaim
	pvcData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化数据失败: " + err.Error(),
		})
		return
	}

	err = json.Unmarshal(pvcData, &pvc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "解析 PVC 数据失败: " + err.Error(),
		})
		return
	}

	_, err = clientset.CoreV1().PersistentVolumeClaims(namespace).Create(c.Request.Context(), &pvc, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "PVC")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
	})
}

// ListPersistentVolumes 获取 PV 列表
// @Summary 获取PV列表
// @Description 获取集群的持久卷列表
// @Tags Kubernetes/存储
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Success 200 {object} map[string]interface{} "PV列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/persistentvolumes [get]
func (h *ResourceHandler) ListPersistentVolumes(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	pvs, err := clientset.CoreV1().PersistentVolumes().List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "PV")
		return
	}

	result := make([]PVInfo, 0, len(pvs.Items))
	for _, pv := range pvs.Items {
		accessModes := make([]string, len(pv.Spec.AccessModes))
		for i, am := range pv.Spec.AccessModes {
			accessModes[i] = string(am)
		}

		capacity := ""
		if pv.Spec.Capacity != nil {
			if storage, ok := pv.Spec.Capacity[v1.ResourceStorage]; ok {
				capacity = storage.String()
			}
		}

		reclaimPolicy := string(pv.Spec.PersistentVolumeReclaimPolicy)

		claim := ""
		if pv.Spec.ClaimRef != nil {
			claim = pv.Spec.ClaimRef.Namespace + "/" + pv.Spec.ClaimRef.Name
		}

		storageClass := pv.Spec.StorageClassName

		reason := ""
		if pv.Status.Reason != "" {
			reason = pv.Status.Reason
		}

		volume := PVInfo{
			Name:          pv.Name,
			Capacity:      capacity,
			AccessModes:   accessModes,
			ReclaimPolicy: reclaimPolicy,
			Status:        string(pv.Status.Phase),
			Claim:         claim,
			StorageClass:  storageClass,
			Reason:        reason,
			Age:           calculateAge(pv.CreationTimestamp.Time),
			Labels:        pv.Labels,
		}
		result = append(result, volume)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    result,
	})
}

// GetPersistentVolumeYAML 获取 PV YAML
func (h *ResourceHandler) GetPersistentVolumeYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	pv, err := clientset.CoreV1().PersistentVolumes().Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "PV")
		return
	}

	// 使用清理函数移除不需要的字段
	cleaned := cleanPersistentVolumeForYAML(pv)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    cleaned,
	})
}

// UpdatePersistentVolumeYAML 更新 PV YAML
func (h *ResourceHandler) UpdatePersistentVolumeYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的请求数据: " + err.Error(),
		})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	existingPV, err := clientset.CoreV1().PersistentVolumes().Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "PV")
		return
	}

	var pv v1.PersistentVolume
	pvData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化数据失败: " + err.Error(),
		})
		return
	}

	err = json.Unmarshal(pvData, &pv)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "解析 PV 数据失败: " + err.Error(),
		})
		return
	}

	pv.ResourceVersion = existingPV.ResourceVersion

	_, err = clientset.CoreV1().PersistentVolumes().Update(c.Request.Context(), &pv, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "PV")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
	})
}

// DeletePersistentVolume 删除 PV
func (h *ResourceHandler) DeletePersistentVolume(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().PersistentVolumes().Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "PV")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
	})
}

// CreatePersistentVolumeYAML 通过 YAML 创建 PV
func (h *ResourceHandler) CreatePersistentVolumeYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的请求数据: " + err.Error(),
		})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	var pv v1.PersistentVolume
	pvData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化数据失败: " + err.Error(),
		})
		return
	}

	err = json.Unmarshal(pvData, &pv)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "解析 PV 数据失败: " + err.Error(),
		})
		return
	}

	_, err = clientset.CoreV1().PersistentVolumes().Create(c.Request.Context(), &pv, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "PV")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
	})
}

// ListStorageClasses 获取 StorageClass 列表
// @Summary 获取StorageClass列表
// @Description 获取集群的存储类列表
// @Tags Kubernetes/存储
// @Accept json
// @Produce json
// @Security Bearer
// @Param clusterId query int true "集群ID"
// @Success 200 {object} map[string]interface{} "StorageClass列表"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/storageclasses [get]
func (h *ResourceHandler) ListStorageClasses(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	scs, err := clientset.StorageV1().StorageClasses().List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "StorageClass")
		return
	}

	result := make([]StorageClassInfo, 0, len(scs.Items))
	for _, sc := range scs.Items {
		reclaimPolicy := ""
		if sc.ReclaimPolicy != nil {
			reclaimPolicy = string(*sc.ReclaimPolicy)
		}

		volumeBindingMode := ""
		if sc.VolumeBindingMode != nil {
			volumeBindingMode = string(*sc.VolumeBindingMode)
		}

		allowVolumeExpansion := false
		if sc.AllowVolumeExpansion != nil {
			allowVolumeExpansion = *sc.AllowVolumeExpansion
		}

		classInfo := StorageClassInfo{
			Name:                 sc.Name,
			Provisioner:          sc.Provisioner,
			ReclaimPolicy:        reclaimPolicy,
			VolumeBindingMode:    volumeBindingMode,
			AllowVolumeExpansion: allowVolumeExpansion,
			Age:                  calculateAge(sc.CreationTimestamp.Time),
			Labels:               sc.Labels,
		}
		result = append(result, classInfo)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    result,
	})
}

// GetStorageClassYAML 获取 StorageClass YAML
func (h *ResourceHandler) GetStorageClassYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	sc, err := clientset.StorageV1().StorageClasses().Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "StorageClass")
		return
	}

	// 使用清理函数移除不需要的字段
	cleaned := cleanStorageClassForYAML(sc)

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    cleaned,
	})
}

// UpdateStorageClassYAML 更新 StorageClass YAML
func (h *ResourceHandler) UpdateStorageClassYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的请求数据: " + err.Error(),
		})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	existingSC, err := clientset.StorageV1().StorageClasses().Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "StorageClass")
		return
	}

	var sc storagev1.StorageClass
	scData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化数据失败: " + err.Error(),
		})
		return
	}

	err = json.Unmarshal(scData, &sc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "解析 StorageClass 数据失败: " + err.Error(),
		})
		return
	}

	sc.ResourceVersion = existingSC.ResourceVersion

	_, err = clientset.StorageV1().StorageClasses().Update(c.Request.Context(), &sc, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "StorageClass")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
	})
}

// DeleteStorageClass 删除 StorageClass
func (h *ResourceHandler) DeleteStorageClass(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	err = clientset.StorageV1().StorageClasses().Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "StorageClass")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
	})
}

// CreateStorageClassYAML 通过 YAML 创建 StorageClass
func (h *ResourceHandler) CreateStorageClassYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	var jsonData map[string]interface{}
	if err := c.ShouldBindJSON(&jsonData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的请求数据: " + err.Error(),
		})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	var sc storagev1.StorageClass
	scData, err := json.Marshal(jsonData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "序列化数据失败: " + err.Error(),
		})
		return
	}

	err = json.Unmarshal(scData, &sc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "解析 StorageClass 数据失败: " + err.Error(),
		})
		return
	}

	_, err = clientset.StorageV1().StorageClasses().Create(c.Request.Context(), &sc, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "StorageClass")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
	})
}

// ==================== ResourceQuota 相关 ====================

// ResourceQuotaInfo ResourceQuota 信息
type ResourceQuotaInfo struct {
	Name           string `json:"name"`
	Namespace      string `json:"namespace"`
	RequestsCpu    string `json:"requestsCpu"`
	RequestsMemory string `json:"requestsMemory"`
	LimitsCpu      string `json:"limitsCpu"`
	LimitsMemory   string `json:"limitsMemory"`
	Age            string `json:"age"`
	CreatedAt      string `json:"createdAt"`
}

// ListResourceQuotas 获取 ResourceQuota 列表
func (h *ResourceHandler) ListResourceQuotas(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	quotas, err := clientset.CoreV1().ResourceQuotas(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "ResourceQuota")
		return
	}

	quotaInfos := make([]ResourceQuotaInfo, 0, len(quotas.Items))
	for _, q := range quotas.Items {
		info := ResourceQuotaInfo{
			Name:      q.Name,
			Namespace: q.Namespace,
			Age:       calculateAge(q.CreationTimestamp.Time),
			CreatedAt: q.CreationTimestamp.Format("2006-01-02 15:04:05"),
		}

		if q.Spec.Hard != nil {
			if cpu, ok := q.Spec.Hard[v1.ResourceCPU]; ok {
				if req, ok := q.Status.Used[v1.ResourceCPU]; ok {
					info.RequestsCpu = fmt.Sprintf("%s/%s", req.String(), cpu.String())
				} else {
					info.RequestsCpu = cpu.String()
				}
			}
			if mem, ok := q.Spec.Hard[v1.ResourceMemory]; ok {
				if req, ok := q.Status.Used[v1.ResourceMemory]; ok {
					info.RequestsMemory = fmt.Sprintf("%s/%s", req.String(), mem.String())
				} else {
					info.RequestsMemory = mem.String()
				}
			}
			if limitsCpu, ok := q.Spec.Hard[v1.ResourceLimitsCPU]; ok {
				if used, ok := q.Status.Used[v1.ResourceLimitsCPU]; ok {
					info.LimitsCpu = fmt.Sprintf("%s/%s", used.String(), limitsCpu.String())
				} else {
					info.LimitsCpu = limitsCpu.String()
				}
			}
			if limitsMem, ok := q.Spec.Hard[v1.ResourceLimitsMemory]; ok {
				if used, ok := q.Status.Used[v1.ResourceLimitsMemory]; ok {
					info.LimitsMemory = fmt.Sprintf("%s/%s", used.String(), limitsMem.String())
				} else {
					info.LimitsMemory = limitsMem.String()
				}
			}
		}

		quotaInfos = append(quotaInfos, info)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    quotaInfos,
	})
}

// GetResourceQuotaYAML 获取 ResourceQuota YAML
func (h *ResourceHandler) GetResourceQuotaYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	quota, err := clientset.CoreV1().ResourceQuotas(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "ResourceQuota")
		return
	}

	yamlData, err := yaml.Marshal(quota)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "YAML 转换失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"yaml": string(yamlData),
		},
	})
}

// UpdateResourceQuotaYAML 更新 ResourceQuota YAML
func (h *ResourceHandler) UpdateResourceQuotaYAML(c *gin.Context) {
	var req struct {
		ClusterID int    `json:"clusterId"`
		YAML      string `json:"yaml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	var quota v1.ResourceQuota
	if err := yaml.Unmarshal([]byte(req.YAML), &quota); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	quota.Name = name
	quota.Namespace = namespace

	_, err = clientset.CoreV1().ResourceQuotas(namespace).Update(c.Request.Context(), &quota, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "ResourceQuota")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteResourceQuota 删除 ResourceQuota
func (h *ResourceHandler) DeleteResourceQuota(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().ResourceQuotas(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "ResourceQuota")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// CreateResourceQuotaFromYAML 从 YAML 创建 ResourceQuota
func (h *ResourceHandler) CreateResourceQuotaFromYAML(c *gin.Context) {
	var req struct {
		ClusterID int    `json:"clusterId"`
		YAML      string `json:"yaml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	namespace := c.Param("namespace")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	var quota v1.ResourceQuota
	if err := yaml.Unmarshal([]byte(req.YAML), &quota); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	quota.Namespace = namespace

	_, err = clientset.CoreV1().ResourceQuotas(namespace).Create(c.Request.Context(), &quota, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "ResourceQuota")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ==================== LimitRange 相关 ====================

// LimitRangeInfo LimitRange 信息
type LimitRangeInfo struct {
	Name                 string `json:"name"`
	Namespace            string `json:"namespace"`
	Type                 string `json:"type"`
	Resource             string `json:"resource"`
	Min                  string `json:"min"`
	Max                  string `json:"max"`
	DefaultLimit         string `json:"defaultLimit"`
	DefaultRequest       string `json:"defaultRequest"`
	MaxLimitRequestRatio string `json:"maxLimitRequestRatio"`
	Age                  string `json:"age"`
}

// ListLimitRanges 获取 LimitRange 列表
func (h *ResourceHandler) ListLimitRanges(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	limitRanges, err := clientset.CoreV1().LimitRanges(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "LimitRange")
		return
	}

	limitRangeInfos := make([]LimitRangeInfo, 0)
	for _, lr := range limitRanges.Items {
		info := LimitRangeInfo{
			Name:      lr.Name,
			Namespace: lr.Namespace,
			Age:       calculateAge(lr.CreationTimestamp.Time),
		}

		for _, limit := range lr.Spec.Limits {
			info.Type = string(limit.Type)

			if limit.Min != nil {
				for res, qty := range limit.Min {
					info.Resource = string(res)
					info.Min = qty.String()
					break
				}
			}

			if limit.Max != nil {
				for res, qty := range limit.Max {
					info.Resource = string(res)
					info.Max = qty.String()
					break
				}
			}

			if limit.Default != nil {
				for res, qty := range limit.Default {
					info.Resource = string(res)
					info.DefaultLimit = qty.String()
					break
				}
			}

			if limit.DefaultRequest != nil {
				for res, qty := range limit.DefaultRequest {
					info.Resource = string(res)
					info.DefaultRequest = qty.String()
					break
				}
			}

			if limit.MaxLimitRequestRatio != nil {
				for res, qty := range limit.MaxLimitRequestRatio {
					info.Resource = string(res)
					info.MaxLimitRequestRatio = qty.String()
					break
				}
			}

			limitRangeInfos = append(limitRangeInfos, info)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    limitRangeInfos,
	})
}

// GetLimitRangeYAML 获取 LimitRange YAML
func (h *ResourceHandler) GetLimitRangeYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	limitRange, err := clientset.CoreV1().LimitRanges(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "LimitRange")
		return
	}

	yamlData, err := yaml.Marshal(limitRange)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "YAML 转换失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"yaml": string(yamlData),
		},
	})
}

// UpdateLimitRangeYAML 更新 LimitRange YAML
func (h *ResourceHandler) UpdateLimitRangeYAML(c *gin.Context) {
	var req struct {
		ClusterID int    `json:"clusterId"`
		YAML      string `json:"yaml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	var limitRange v1.LimitRange
	if err := yaml.Unmarshal([]byte(req.YAML), &limitRange); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	limitRange.Name = name
	limitRange.Namespace = namespace

	_, err = clientset.CoreV1().LimitRanges(namespace).Update(c.Request.Context(), &limitRange, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "LimitRange")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteLimitRange 删除 LimitRange
func (h *ResourceHandler) DeleteLimitRange(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().LimitRanges(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "LimitRange")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// CreateLimitRangeFromYAML 从 YAML 创建 LimitRange
func (h *ResourceHandler) CreateLimitRangeFromYAML(c *gin.Context) {
	var req struct {
		ClusterID int    `json:"clusterId"`
		YAML      string `json:"yaml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	namespace := c.Param("namespace")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	var limitRange v1.LimitRange
	if err := yaml.Unmarshal([]byte(req.YAML), &limitRange); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	limitRange.Namespace = namespace

	_, err = clientset.CoreV1().LimitRanges(namespace).Create(c.Request.Context(), &limitRange, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "LimitRange")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ==================== HPA 相关 ====================

// HPAInfo HPA 信息
type HPAInfo struct {
	Name            string `json:"name"`
	Namespace       string `json:"namespace"`
	ReferenceTarget string `json:"referenceTarget"`
	MinReplicas     *int32 `json:"minReplicas"`
	MaxReplicas     int32  `json:"maxReplicas"`
	CurrentReplicas int32  `json:"currentReplicas"`
	TargetCPU       string `json:"targetCPU"`
	TargetMemory    string `json:"targetMemory"`
	Age             string `json:"age"`
	CreatedAt       string `json:"createdAt"`
}

// ListHorizontalPodAutoscalers 获取 HPA 列表
func (h *ResourceHandler) ListHorizontalPodAutoscalers(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	hpas, err := clientset.AutoscalingV1().HorizontalPodAutoscalers(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "HPA")
		return
	}

	hpaInfos := make([]HPAInfo, 0, len(hpas.Items))
	for _, hpa := range hpas.Items {
		info := HPAInfo{
			Name:            hpa.Name,
			Namespace:       hpa.Namespace,
			MaxReplicas:     hpa.Spec.MaxReplicas,
			CurrentReplicas: hpa.Status.CurrentReplicas,
			Age:             calculateAge(hpa.CreationTimestamp.Time),
			CreatedAt:       hpa.CreationTimestamp.Format("2006-01-02 15:04:05"),
		}

		// 获取引用目标
		if hpa.Spec.ScaleTargetRef.Name != "" {
			info.ReferenceTarget = fmt.Sprintf("%s/%s", hpa.Spec.ScaleTargetRef.Kind, hpa.Spec.ScaleTargetRef.Name)
		}

		info.MinReplicas = hpa.Spec.MinReplicas

		// v1 API 只支持 CPU 目标
		if hpa.Spec.TargetCPUUtilizationPercentage != nil {
			info.TargetCPU = fmt.Sprintf("%d%%", *hpa.Spec.TargetCPUUtilizationPercentage)
		}

		hpaInfos = append(hpaInfos, info)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    hpaInfos,
	})
}

// GetHorizontalPodAutoscalerYAML 获取 HPA YAML
func (h *ResourceHandler) GetHorizontalPodAutoscalerYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	hpa, err := clientset.AutoscalingV1().HorizontalPodAutoscalers(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "HPA")
		return
	}

	yamlData, err := yaml.Marshal(hpa)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "YAML 转换失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"yaml": string(yamlData),
		},
	})
}

// UpdateHorizontalPodAutoscalerYAML 更新 HPA YAML
func (h *ResourceHandler) UpdateHorizontalPodAutoscalerYAML(c *gin.Context) {
	var req struct {
		ClusterID int    `json:"clusterId"`
		YAML      string `json:"yaml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	var hpa autoscalingv1.HorizontalPodAutoscaler
	if err := yaml.Unmarshal([]byte(req.YAML), &hpa); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	hpa.Name = name
	hpa.Namespace = namespace

	_, err = clientset.AutoscalingV1().HorizontalPodAutoscalers(namespace).Update(c.Request.Context(), &hpa, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "HPA")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteHorizontalPodAutoscaler 删除 HPA
func (h *ResourceHandler) DeleteHorizontalPodAutoscaler(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.AutoscalingV1().HorizontalPodAutoscalers(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "HPA")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// CreateHPAFromYAML 从 YAML 创建 HPA
func (h *ResourceHandler) CreateHPAFromYAML(c *gin.Context) {
	var req struct {
		ClusterID int    `json:"clusterId"`
		YAML      string `json:"yaml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	namespace := c.Param("namespace")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	var hpa autoscalingv1.HorizontalPodAutoscaler
	if err := yaml.Unmarshal([]byte(req.YAML), &hpa); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	hpa.Namespace = namespace

	_, err = clientset.AutoscalingV1().HorizontalPodAutoscalers(namespace).Create(c.Request.Context(), &hpa, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "HPA")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ==================== PodDisruptionBudget 相关 ====================

// PDBInfo PodDisruptionBudget 信息
type PDBInfo struct {
	Name               string `json:"name"`
	Namespace          string `json:"namespace"`
	MinAvailable       string `json:"minAvailable"`
	MaxUnavailable     string `json:"maxUnavailable"`
	AllowedDisruptions int32  `json:"allowedDisruptions"`
	CurrentHealthy     int32  `json:"currentHealthy"`
	DesiredHealthy     int32  `json:"desiredHealthy"`
	Age                string `json:"age"`
	CreatedAt          string `json:"createdAt"`
}

// ListPodDisruptionBudgets 获取 PodDisruptionBudget 列表
func (h *ResourceHandler) ListPodDisruptionBudgets(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Query("namespace")
	if namespace == "" {
		namespace = v1.NamespaceAll
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群连接失败: " + err.Error(),
		})
		return
	}

	pdbs, err := clientset.PolicyV1().PodDisruptionBudgets(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "PodDisruptionBudget")
		return
	}

	pdbInfos := make([]PDBInfo, 0, len(pdbs.Items))
	for _, pdb := range pdbs.Items {
		info := PDBInfo{
			Name:               pdb.Name,
			Namespace:          pdb.Namespace,
			AllowedDisruptions: pdb.Status.DisruptionsAllowed,
			CurrentHealthy:     pdb.Status.CurrentHealthy,
			DesiredHealthy:     pdb.Status.DesiredHealthy,
			Age:                calculateAge(pdb.CreationTimestamp.Time),
			CreatedAt:          pdb.CreationTimestamp.Format("2006-01-02 15:04:05"),
		}

		if pdb.Spec.MinAvailable != nil {
			info.MinAvailable = pdb.Spec.MinAvailable.String()
		}

		if pdb.Spec.MaxUnavailable != nil {
			info.MaxUnavailable = pdb.Spec.MaxUnavailable.String()
		}

		pdbInfos = append(pdbInfos, info)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    pdbInfos,
	})
}

// GetPodDisruptionBudgetYAML 获取 PodDisruptionBudget YAML
func (h *ResourceHandler) GetPodDisruptionBudgetYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	pdb, err := clientset.PolicyV1().PodDisruptionBudgets(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "PodDisruptionBudget")
		return
	}

	yamlData, err := yaml.Marshal(pdb)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "YAML 转换失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"yaml": string(yamlData),
		},
	})
}

// UpdatePodDisruptionBudgetYAML 更新 PodDisruptionBudget YAML
func (h *ResourceHandler) UpdatePodDisruptionBudgetYAML(c *gin.Context) {
	var req struct {
		ClusterID int    `json:"clusterId"`
		YAML      string `json:"yaml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	var pdb policyv1.PodDisruptionBudget
	if err := yaml.Unmarshal([]byte(req.YAML), &pdb); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	pdb.Name = name
	pdb.Namespace = namespace

	_, err = clientset.PolicyV1().PodDisruptionBudgets(namespace).Update(c.Request.Context(), &pdb, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "PodDisruptionBudget")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeletePodDisruptionBudget 删除 PodDisruptionBudget
func (h *ResourceHandler) DeletePodDisruptionBudget(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.PolicyV1().PodDisruptionBudgets(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "PodDisruptionBudget")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// CreatePDBFromYAML 从 YAML 创建 PodDisruptionBudget
func (h *ResourceHandler) CreatePDBFromYAML(c *gin.Context) {
	var req struct {
		ClusterID int    `json:"clusterId"`
		YAML      string `json:"yaml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	namespace := c.Param("namespace")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	var pdb policyv1.PodDisruptionBudget
	if err := yaml.Unmarshal([]byte(req.YAML), &pdb); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	pdb.Namespace = namespace

	_, err = clientset.PolicyV1().PodDisruptionBudgets(namespace).Create(c.Request.Context(), &pdb, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "PodDisruptionBudget")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ==================== 终端审计相关 ====================

// TerminalSessionInfo 终端会话信息
type TerminalSessionInfo struct {
	ID            uint   `json:"id"`
	ClusterID     uint   `json:"clusterId"`
	ClusterName   string `json:"clusterName"`
	Namespace     string `json:"namespace"`
	PodName       string `json:"podName"`
	ContainerName string `json:"containerName"`
	UserID        uint   `json:"userId"`
	Username      string `json:"username"`
	Duration      int    `json:"duration"`
	FileSize      int64  `json:"fileSize"`
	CreatedAt     string `json:"createdAt"`
}

// ListTerminalSessions 获取终端会话列表
func (h *ResourceHandler) ListTerminalSessions(c *gin.Context) {
	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	var sessions []model.TerminalSession
	err := h.db.Where("user_id = ?", currentUserID).Order("created_at DESC").Find(&sessions).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取会话列表失败: " + err.Error(),
		})
		return
	}

	// 转换为前端格式
	result := make([]TerminalSessionInfo, 0, len(sessions))
	for _, session := range sessions {
		// 获取集群名称
		var cluster models.Cluster
		clusterName := ""
		if session.ClusterID > 0 {
			h.db.First(&cluster, session.ClusterID)
			clusterName = cluster.Alias
			if clusterName == "" {
				clusterName = cluster.Name
			}
		}

		result = append(result, TerminalSessionInfo{
			ID:            session.ID,
			ClusterID:     session.ClusterID,
			ClusterName:   clusterName,
			Namespace:     session.Namespace,
			PodName:       session.PodName,
			ContainerName: session.ContainerName,
			UserID:        session.UserID,
			Username:      session.Username,
			Duration:      session.Duration,
			FileSize:      session.FileSize,
			CreatedAt:     session.CreatedAt.Format("2006-01-02 15:04:05"),
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    result,
	})
}

// PlayTerminalSession 播放终端会话
func (h *ResourceHandler) PlayTerminalSession(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "会话ID不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	var session model.TerminalSession
	err := h.db.Where("id = ? AND user_id = ?", sessionID, currentUserID).First(&session).Error
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "会话不存在",
		})
		return
	}

	// 读取录制文件
	data, err := os.ReadFile(session.RecordingPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "读取录制文件失败: " + err.Error(),
		})
		return
	}

	// 设置响应头
	c.Header("Content-Type", "application/json")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=terminal-%d.cast", session.ID))

	c.Data(http.StatusOK, "application/json", data)
}

// DeleteTerminalSession 删除终端会话
func (h *ResourceHandler) DeleteTerminalSession(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "会话ID不能为空",
		})
		return
	}

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	var session model.TerminalSession
	err := h.db.Where("id = ? AND user_id = ?", sessionID, currentUserID).First(&session).Error
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "会话不存在",
		})
		return
	}

	// 删除录制文件
	if session.RecordingPath != "" {
		os.Remove(session.RecordingPath)
	}

	// 删除数据库记录
	err = h.db.Delete(&session).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "删除会话失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
	})
}

// ==================== 访问控制资源 ====================

// ListServiceAccounts 获取ServiceAccount列表
func (h *ResourceHandler) ListServiceAccounts(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	namespace := c.Query("namespace")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "无效的集群ID"})
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "未授权：无法获取用户信息"})
		return
	}
	currentUserID, ok := userIDVal.(uint)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "用户ID类型错误"})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "获取集群连接失败: " + err.Error()})
		return
	}

	list, err := clientset.CoreV1().ServiceAccounts(namespace).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "ServiceAccount")
		return
	}

	result := make([]gin.H, 0, len(list.Items))
	for _, item := range list.Items {
		secretNames := make([]string, 0, len(item.Secrets))
		for _, s := range item.Secrets {
			secretNames = append(secretNames, s.Name)
		}
		result = append(result, gin.H{
			"name":      item.Name,
			"namespace": item.Namespace,
			"secrets":   secretNames,
			"age":       calculateAge(item.CreationTimestamp.Time),
			"labels":    item.Labels,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    result,
	})
}

// GetServiceAccountYAML 获取 ServiceAccount YAML
func (h *ResourceHandler) GetServiceAccountYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	serviceAccount, err := clientset.CoreV1().ServiceAccounts(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "ServiceAccount")
		return
	}

	// 构造返回数据，添加 apiVersion 和 kind
	result := gin.H{
		"apiVersion": serviceAccount.APIVersion,
		"kind":       "ServiceAccount",
		"metadata":   serviceAccount.ObjectMeta,
	}
	if len(serviceAccount.Secrets) > 0 {
		result["secrets"] = serviceAccount.Secrets
	}
	if serviceAccount.AutomountServiceAccountToken != nil {
		result["automountServiceAccountToken"] = *serviceAccount.AutomountServiceAccountToken
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    result,
	})
}

// UpdateServiceAccountYAML 更新 ServiceAccount YAML
func (h *ResourceHandler) UpdateServiceAccountYAML(c *gin.Context) {
	var req struct {
		ClusterID int    `json:"clusterId"`
		YAML      string `json:"yaml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误: " + err.Error(),
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(req.ClusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析 YAML
	var serviceAccount v1.ServiceAccount
	if err := yaml.Unmarshal([]byte(req.YAML), &serviceAccount); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	namespace := c.Param("namespace")

	// 更新 ServiceAccount
	_, err = clientset.CoreV1().ServiceAccounts(namespace).Update(c.Request.Context(), &serviceAccount, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "ServiceAccount")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
	})
}

// CreateServiceAccountFromYAML 从 YAML 创建 ServiceAccount
func (h *ResourceHandler) CreateServiceAccountFromYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 读取 YAML 内容
	yamlContent, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "读取请求体失败: " + err.Error(),
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析 YAML
	var serviceAccount v1.ServiceAccount
	if err := yaml.Unmarshal(yamlContent, &serviceAccount); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	// 确保命名空间正确
	serviceAccount.Namespace = namespace

	// 创建 ServiceAccount
	_, err = clientset.CoreV1().ServiceAccounts(namespace).Create(c.Request.Context(), &serviceAccount, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "ServiceAccount")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
	})
}

// DeleteServiceAccount 删除ServiceAccount
func (h *ResourceHandler) DeleteServiceAccount(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.CoreV1().ServiceAccounts(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "ServiceAccount")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// GetRoleYAML 获取Role YAML
func (h *ResourceHandler) GetRoleYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	role, err := clientset.RbacV1().Roles(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "Role")
		return
	}

	// 构造返回数据，添加 apiVersion 和 kind
	result := gin.H{
		"apiVersion": role.APIVersion,
		"kind":       "Role",
		"metadata":   role.ObjectMeta,
		"rules":      role.Rules,
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    result,
	})
}

// CreateRoleFromYAML 从YAML创建Role
func (h *ResourceHandler) CreateRoleFromYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 读取 YAML 内容
	yamlContent, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "读取请求体失败: " + err.Error(),
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析 YAML
	var role rbacv1.Role
	if err := yaml.Unmarshal(yamlContent, &role); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	// 确保命名空间正确
	role.Namespace = namespace

	// 创建 Role
	_, err = clientset.RbacV1().Roles(namespace).Create(c.Request.Context(), &role, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "Role")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// UpdateRoleYAML 更新Role YAML
func (h *ResourceHandler) UpdateRoleYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	// 从 query 参数获取 clusterId
	clusterIDStr := c.Query("clusterId")
	if clusterIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 参数",
		})
		return
	}

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "clusterId 参数格式错误",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 直接解析请求体为 Role 对象
	var role rbacv1.Role
	if err := c.ShouldBindJSON(&role); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析请求体失败: " + err.Error(),
		})
		return
	}

	// 确保名称一致
	role.Name = name
	role.Namespace = namespace

	// 更新 Role
	_, err = clientset.RbacV1().Roles(namespace).Update(c.Request.Context(), &role, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "Role")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteRole 删除Role
func (h *ResourceHandler) DeleteRole(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.RbacV1().Roles(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "Role")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// GetRoleBindingYAML 获取RoleBinding YAML
func (h *ResourceHandler) GetRoleBindingYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	roleBinding, err := clientset.RbacV1().RoleBindings(namespace).Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "RoleBinding")
		return
	}

	// 构造返回数据，添加 apiVersion 和 kind
	result := gin.H{
		"apiVersion": roleBinding.APIVersion,
		"kind":       "RoleBinding",
		"metadata":   roleBinding.ObjectMeta,
		"subjects":   roleBinding.Subjects,
		"roleRef":    roleBinding.RoleRef,
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    result,
	})
}

// CreateRoleBindingFromYAML 从YAML创建RoleBinding
func (h *ResourceHandler) CreateRoleBindingFromYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 读取 YAML 内容
	yamlContent, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "读取请求体失败: " + err.Error(),
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析 YAML
	var roleBinding rbacv1.RoleBinding
	if err := yaml.Unmarshal(yamlContent, &roleBinding); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	// 确保命名空间正确
	roleBinding.Namespace = namespace

	// 创建 RoleBinding
	_, err = clientset.RbacV1().RoleBindings(namespace).Create(c.Request.Context(), &roleBinding, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "RoleBinding")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// UpdateRoleBindingYAML 更新RoleBinding YAML
func (h *ResourceHandler) UpdateRoleBindingYAML(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	// 从 query 参数获取 clusterId
	clusterIDStr := c.Query("clusterId")
	if clusterIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 参数",
		})
		return
	}

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "clusterId 参数格式错误",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 直接解析请求体为 RoleBinding 对象
	var roleBinding rbacv1.RoleBinding
	if err := c.ShouldBindJSON(&roleBinding); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析请求体失败: " + err.Error(),
		})
		return
	}

	// 确保名称一致
	roleBinding.Name = name
	roleBinding.Namespace = namespace

	// 更新 RoleBinding
	_, err = clientset.RbacV1().RoleBindings(namespace).Update(c.Request.Context(), &roleBinding, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "RoleBinding")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteRoleBinding 删除RoleBinding
func (h *ResourceHandler) DeleteRoleBinding(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")
	name := c.Param("name")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.RbacV1().RoleBindings(namespace).Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "RoleBinding")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// GetClusterRoleYAML 获取ClusterRole YAML
func (h *ResourceHandler) GetClusterRoleYAML(c *gin.Context) {
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	clusterRole, err := clientset.RbacV1().ClusterRoles().Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRole")
		return
	}

	// 构造返回数据，添加 apiVersion 和 kind
	result := gin.H{
		"apiVersion": clusterRole.APIVersion,
		"kind":       "ClusterRole",
		"metadata":   clusterRole.ObjectMeta,
		"rules":      clusterRole.Rules,
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    result,
	})
}

// CreateClusterRoleFromYAML 从YAML创建ClusterRole
func (h *ResourceHandler) CreateClusterRoleFromYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 读取 YAML 内容
	yamlContent, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "读取请求体失败: " + err.Error(),
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析 YAML
	var clusterRole rbacv1.ClusterRole
	if err := yaml.Unmarshal(yamlContent, &clusterRole); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	// 创建 ClusterRole
	_, err = clientset.RbacV1().ClusterRoles().Create(c.Request.Context(), &clusterRole, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRole")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// UpdateClusterRoleYAML 更新ClusterRole YAML
func (h *ResourceHandler) UpdateClusterRoleYAML(c *gin.Context) {
	name := c.Param("name")

	// 从 query 参数获取 clusterId
	clusterIDStr := c.Query("clusterId")
	if clusterIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 参数",
		})
		return
	}

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "clusterId 参数格式错误",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 直接解析请求体为 ClusterRole 对象
	var clusterRole rbacv1.ClusterRole
	if err := c.ShouldBindJSON(&clusterRole); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析请求体失败: " + err.Error(),
		})
		return
	}

	// 确保名称一致
	clusterRole.Name = name

	// 更新 ClusterRole
	_, err = clientset.RbacV1().ClusterRoles().Update(c.Request.Context(), &clusterRole, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRole")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteClusterRole 删除ClusterRole
func (h *ResourceHandler) DeleteClusterRole(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	name := c.Param("name")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.RbacV1().ClusterRoles().Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRole")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// GetClusterRoleBindingYAML 获取ClusterRoleBinding YAML
func (h *ResourceHandler) GetClusterRoleBindingYAML(c *gin.Context) {
	name := c.Param("name")
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	clusterRoleBinding, err := clientset.RbacV1().ClusterRoleBindings().Get(c.Request.Context(), name, metav1.GetOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRoleBinding")
		return
	}

	// 构造返回数据，添加 apiVersion 和 kind
	result := gin.H{
		"apiVersion": clusterRoleBinding.APIVersion,
		"kind":       "ClusterRoleBinding",
		"metadata":   clusterRoleBinding.ObjectMeta,
		"subjects":   clusterRoleBinding.Subjects,
		"roleRef":    clusterRoleBinding.RoleRef,
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "获取成功",
		"data":    result,
	})
}

// CreateClusterRoleBindingFromYAML 从YAML创建ClusterRoleBinding
func (h *ResourceHandler) CreateClusterRoleBindingFromYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	// 读取 YAML 内容
	yamlContent, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "读取请求体失败: " + err.Error(),
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 解析 YAML
	var clusterRoleBinding rbacv1.ClusterRoleBinding
	if err := yaml.Unmarshal(yamlContent, &clusterRoleBinding); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 YAML 失败: " + err.Error(),
		})
		return
	}

	// 创建 ClusterRoleBinding
	_, err = clientset.RbacV1().ClusterRoleBindings().Create(c.Request.Context(), &clusterRoleBinding, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRoleBinding")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// UpdateClusterRoleBindingYAML 更新ClusterRoleBinding YAML
func (h *ResourceHandler) UpdateClusterRoleBindingYAML(c *gin.Context) {
	name := c.Param("name")

	// 从 query 参数获取 clusterId
	clusterIDStr := c.Query("clusterId")
	if clusterIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "缺少 clusterId 参数",
		})
		return
	}

	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "clusterId 参数格式错误",
		})
		return
	}

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 直接解析请求体为 ClusterRoleBinding 对象
	var clusterRoleBinding rbacv1.ClusterRoleBinding
	if err := c.ShouldBindJSON(&clusterRoleBinding); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析请求体失败: " + err.Error(),
		})
		return
	}

	// 确保名称一致
	clusterRoleBinding.Name = name

	// 更新 ClusterRoleBinding
	_, err = clientset.RbacV1().ClusterRoleBindings().Update(c.Request.Context(), &clusterRoleBinding, metav1.UpdateOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRoleBinding")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// DeleteClusterRoleBinding 删除ClusterRoleBinding
func (h *ResourceHandler) DeleteClusterRoleBinding(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.Atoi(clusterIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	name := c.Param("name")

	// 获取当前用户ID
	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	err = clientset.RbacV1().ClusterRoleBindings().Delete(c.Request.Context(), name, metav1.DeleteOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRoleBinding")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ListRoles 获取Role列表
func (h *ResourceHandler) ListRoles(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	namespace := c.Query("namespace")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "无效的集群ID"})
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "未授权：无法获取用户信息"})
		return
	}
	currentUserID, ok := userIDVal.(uint)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "用户ID类型错误"})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "获取集群连接失败: " + err.Error()})
		return
	}

	result := make([]gin.H, 0)

	if namespace == "" {
		// 获取所有命名空间的 Roles
		namespaceList, err := clientset.CoreV1().Namespaces().List(c.Request.Context(), metav1.ListOptions{})
		if err != nil {
			HandleK8sError(c, err, "Namespace")
			return
		}

		for _, ns := range namespaceList.Items {
			list, err := clientset.RbacV1().Roles(ns.Name).List(c.Request.Context(), metav1.ListOptions{})
			if err != nil {
				continue // 跳过有错误的命名空间
			}
			for _, item := range list.Items {
				result = append(result, gin.H{
					"name":      item.Name,
					"namespace": item.Namespace,
					"age":       calculateAge(item.CreationTimestamp.Time),
					"labels":    item.Labels,
				})
			}
		}
	} else {
		// 获取指定命名空间的 Roles
		list, err := clientset.RbacV1().Roles(namespace).List(c.Request.Context(), metav1.ListOptions{})
		if err != nil {
			HandleK8sError(c, err, "Role")
			return
		}
		for _, item := range list.Items {
			result = append(result, gin.H{
				"name":      item.Name,
				"namespace": item.Namespace,
				"age":       calculateAge(item.CreationTimestamp.Time),
				"labels":    item.Labels,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    result,
	})
}

// ListRoleBindings 获取RoleBinding列表
func (h *ResourceHandler) ListRoleBindings(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	namespace := c.Query("namespace")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "无效的集群ID"})
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "未授权：无法获取用户信息"})
		return
	}
	currentUserID, ok := userIDVal.(uint)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "用户ID类型错误"})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "获取集群连接失败: " + err.Error()})
		return
	}

	result := make([]gin.H, 0)

	if namespace == "" {
		// 获取所有命名空间的 RoleBindings
		namespaceList, err := clientset.CoreV1().Namespaces().List(c.Request.Context(), metav1.ListOptions{})
		if err != nil {
			HandleK8sError(c, err, "Namespace")
			return
		}

		for _, ns := range namespaceList.Items {
			list, err := clientset.RbacV1().RoleBindings(ns.Name).List(c.Request.Context(), metav1.ListOptions{})
			if err != nil {
				continue // 跳过有错误的命名空间
			}
			for _, item := range list.Items {
				roleKind := "Role"
				roleName := ""
				if item.RoleRef.Kind == "ClusterRole" {
					roleKind = "ClusterRole"
				}
				roleName = item.RoleRef.Name

				subjects := make([]gin.H, 0, len(item.Subjects))
				for _, subject := range item.Subjects {
					subjects = append(subjects, gin.H{
						"kind":      subject.Kind,
						"name":      subject.Name,
						"namespace": subject.Namespace,
					})
				}

				result = append(result, gin.H{
					"name":      item.Name,
					"namespace": item.Namespace,
					"roleKind":  roleKind,
					"roleName":  roleName,
					"subjects":  subjects,
					"age":       calculateAge(item.CreationTimestamp.Time),
					"labels":    item.Labels,
				})
			}
		}
	} else {
		// 获取指定命名空间的 RoleBindings
		list, err := clientset.RbacV1().RoleBindings(namespace).List(c.Request.Context(), metav1.ListOptions{})
		if err != nil {
			HandleK8sError(c, err, "RoleBinding")
			return
		}
		for _, item := range list.Items {
			roleKind := "Role"
			roleName := ""
			if item.RoleRef.Kind == "ClusterRole" {
				roleKind = "ClusterRole"
			}
			roleName = item.RoleRef.Name

			subjects := make([]gin.H, 0, len(item.Subjects))
			for _, subject := range item.Subjects {
				subjects = append(subjects, gin.H{
					"kind":      subject.Kind,
					"name":      subject.Name,
					"namespace": subject.Namespace,
				})
			}

			result = append(result, gin.H{
				"name":      item.Name,
				"namespace": item.Namespace,
				"roleKind":  roleKind,
				"roleName":  roleName,
				"subjects":  subjects,
				"age":       calculateAge(item.CreationTimestamp.Time),
				"labels":    item.Labels,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    result,
	})
}

// ListClusterRoles 获取ClusterRole列表
func (h *ResourceHandler) ListClusterRoles(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "无效的集群ID"})
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "未授权：无法获取用户信息"})
		return
	}
	currentUserID, ok := userIDVal.(uint)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "用户ID类型错误"})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "获取集群连接失败: " + err.Error()})
		return
	}

	list, err := clientset.RbacV1().ClusterRoles().List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRole")
		return
	}

	result := make([]gin.H, 0, len(list.Items))
	for _, item := range list.Items {
		result = append(result, gin.H{
			"name":   item.Name,
			"age":    calculateAge(item.CreationTimestamp.Time),
			"labels": item.Labels,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    result,
	})
}

// ListClusterRoleBindings 获取ClusterRoleBinding列表
func (h *ResourceHandler) ListClusterRoleBindings(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "无效的集群ID"})
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "未授权：无法获取用户信息"})
		return
	}
	currentUserID, ok := userIDVal.(uint)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "用户ID类型错误"})
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "获取集群连接失败: " + err.Error()})
		return
	}

	list, err := clientset.RbacV1().ClusterRoleBindings().List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		HandleK8sError(c, err, "ClusterRoleBinding")
		return
	}

	result := make([]gin.H, 0, len(list.Items))
	for _, item := range list.Items {
		roleName := item.RoleRef.Name

		subjects := make([]gin.H, 0, len(item.Subjects))
		for _, subject := range item.Subjects {
			subjects = append(subjects, gin.H{
				"kind":      subject.Kind,
				"name":      subject.Name,
				"namespace": subject.Namespace,
			})
		}

		result = append(result, gin.H{
			"name":     item.Name,
			"roleName": roleName,
			"subjects": subjects,
			"age":      calculateAge(item.CreationTimestamp.Time),
			"labels":   item.Labels,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    result,
	})
}

// ListPodSecurityPolicies 获取PodSecurityPolicy列表
func (h *ResourceHandler) ListPodSecurityPolicies(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "无效的集群ID"})
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "未授权：无法获取用户信息"})
		return
	}
	currentUserID, ok := userIDVal.(uint)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "用户ID类型错误"})
		return
	}

	// 验证集群连接
	_, err = h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "获取集群连接失败: " + err.Error()})
		return
	}

	// PodSecurityPolicy 已在 Kubernetes 1.25+ 中废弃，API不存在
	// 直接返回空列表和提示信息
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "PodSecurityPolicy API已废弃，Kubernetes 1.25+不再支持",
		"data":    []gin.H{},
	})
}

// ==================== ConfigMap 创建 ====================

// CreateConfigMapFromYAML 从 YAML/JSON 创建 ConfigMap
func (h *ResourceHandler) CreateConfigMapFromYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 直接绑定 JSON 对象
	var configMap v1.ConfigMap
	if err := c.ShouldBindJSON(&configMap); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析请求失败: " + err.Error(),
		})
		return
	}

	// 确保命名空间正确
	configMap.Namespace = namespace

	_, err = clientset.CoreV1().ConfigMaps(namespace).Create(c.Request.Context(), &configMap, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "ConfigMap")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ==================== Secret 创建 ====================

// CreateSecretFromYAML 从 YAML/JSON 创建 Secret
func (h *ResourceHandler) CreateSecretFromYAML(c *gin.Context) {
	clusterIDStr := c.Query("clusterId")
	clusterID, err := strconv.ParseUint(clusterIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的集群ID",
		})
		return
	}

	namespace := c.Param("namespace")

	currentUserID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	clientset, err := h.clusterService.GetClientsetForUser(c.Request.Context(), uint(clusterID), currentUserID)
	if err != nil {
		if h.handleGetClientsetError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群客户端失败: " + err.Error(),
		})
		return
	}

	// 直接绑定 JSON 对象
	var secret v1.Secret
	if err := c.ShouldBindJSON(&secret); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析请求失败: " + err.Error(),
		})
		return
	}

	// 确保命名空间正确
	secret.Namespace = namespace

	_, err = clientset.CoreV1().Secrets(namespace).Create(c.Request.Context(), &secret, metav1.CreateOptions{})
	if err != nil {
		HandleK8sError(c, err, "Secret")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data": gin.H{
			"needRefresh": true,
		},
	})
}

// ─────────────────────────────────────────────────────────────
// 跨集群节点信息导出
// ─────────────────────────────────────────────────────────────

// ClusterNodeSummary 跨集群节点汇总行（对齐运维平台标准定义，包含实时指标与梯度告警）
type ClusterNodeSummary struct {
	NodeName           string  `json:"nodeName"`           // 节点名称
	NodeRole           string  `json:"nodeRole"`           // 节点角色 (master / node)
	ClusterName        string  `json:"clusterName"`        // 集群实际全称 (如 cacn-gdc-manage-p-1)
	ClusterDisplayName string  `json:"clusterDisplayName"` // 集群业务显示名称 (如 GDC-内网普密开发测试环境管控集群)
	Env                string  `json:"env"`                // 所属环境 (如 cacn-test)
	IP                 string  `json:"ip"`                 // 内部 IP (物理/私网)
	EIP                string  `json:"eip"`                // 外部 IP (弹性公网/专网EIP)
	Status             string  `json:"status"`             // 节点运行状态 (Ready / NotReady)
	CPUCapacity        float64 `json:"cpuCapacity"`        // CPU总配额 (核)
	CPUUsed            float64 `json:"cpuUsed"`            // CPU实测已用 (核)
	CPUPercent         float64 `json:"cpuPercent"`         // CPU使用率 (%)
	CPUAlert           string  `json:"cpuAlert"`           // CPU告警状态
	MemoryCapacity     float64 `json:"memoryCapacity"`     // 内存总配额 (GB)
	MemoryUsed         float64 `json:"memoryUsed"`         // 内存实测已用 (GB)
	MemoryPercent      float64 `json:"memoryPercent"`      // 内存使用率 (%)
	MemoryAlert        string  `json:"memoryAlert"`        // 内存告警状态
	OverallAlert       string  `json:"overallAlert"`       // 综合告警评级
	AlertLevel         string  `json:"alertLevel"`         // normal / warning / critical

	// 兼容字段
	ClusterAlias string `json:"clusterAlias"`
	InternalIP   string `json:"internalIP"`
	ExternalIP   string `json:"externalIP"`
}

// ClusterResourceSummary 各集群资源水位汇总行（用于 Excel 第一 Sheet 汇总）
type ClusterResourceSummary struct {
	ClusterName        string  `json:"clusterName"`        // 集群标识
	ClusterDisplayName string  `json:"clusterDisplayName"` // 集群业务名称
	Env                string  `json:"env"`                // 所属环境
	TotalNodes         int     `json:"totalNodes"`         // 节点总数
	ReadyNodes         int     `json:"readyNodes"`         // 正常运行节点数
	NotReadyNodes      int     `json:"notReadyNodes"`      // 异常/离线节点数
	TotalCPUCores      float64 `json:"totalCpuCores"`      // CPU总配额 (核)
	UsedCPUCores       float64 `json:"usedCpuCores"`       // CPU实测已用 (核)
	AvgCPUPercent      float64 `json:"avgCpuPercent"`      // CPU平均使用率 (%)
	TotalMemGB         float64 `json:"totalMemGB"`         // 内存总配额 (GB)
	UsedMemGB          float64 `json:"usedMemGB"`          // 内存实测已用 (GB)
	AvgMemPercent      float64 `json:"avgMemPercent"`      // 内存平均使用率 (%)
	WarningNodes       int     `json:"warningNodes"`       // 警告节点数 (≥75% 且 <85%)
	CriticalNodes      int     `json:"criticalNodes"`      // 严重高载节点数 (≥85%)
	HealthStatus       string  `json:"healthStatus"`       // 综合健康度评级
}

// ClusterMetaInfo 集群权威元数据（实际全称、显示名称、所属环境）
type ClusterMetaInfo struct {
	RealName    string // 实际全称 (如 cacn-gdc-manage-p-1)
	DisplayName string // 业务显示名称 (如 GDC-内网普密开发测试环境管控集群)
	Env         string // 所属环境 (如 cacn-test)
}

// canonicalClusterMeta 权威集群元数据字典 (源自 olympus-portal 平台标准定义)
var canonicalClusterMeta = map[string]ClusterMetaInfo{
	"cacn-dbs-p-1":                  {"cacn-dbs-p-1", "GDC-内网普密生产环境DBS集群", "cacn-pro"},
	"cacn-gdc-base-p-1":            {"cacn-gdc-base-p-1", "GDC-内网普密生产环境业务集群", "cacn-pro"},
	"cacn-gdc-devops-p-1":           {"cacn-gdc-devops-p-1", "GDC-内网普密开发测试环境devops集群", "cacn-test"},
	"cacn-gdc-dmz-ilb-p-1":         {"cacn-gdc-dmz-ilb-p-1", "GDC-内网普密生产环境DMZ集群", "cacn-pro"},
	"cacn-gdc-external-bpit-p-1":   {"cacn-gdc-external-bpit-p-1", "GDC-外网普密生产环境业务集群", "cacn-pro"},
	"cacn-gdc-external-service-p-1": {"cacn-gdc-external-service-p-1", "GDC-外网普密开发测试环境业务集群", "cacn-test"},
	"cacn-gdc-manage-p-1":           {"cacn-gdc-manage-p-1", "GDC-内网普密开发测试环境管控集群", "cacn-test"},
	"cacn-gdc-manage-p-2":           {"cacn-gdc-manage-p-2", "GDC-内网普密生产环境管控集群", "cacn-pro"},
	"cacn-gdc-middleware-p-1":      {"cacn-gdc-middleware-p-1", "GDC-内网普密开发测试环境中间件集群", "cacn-test"},
	"cacn-gdc-middleware-p-2":      {"cacn-gdc-middleware-p-2", "GDC-内网普密生产环境中间件集群", "cacn-pro"},
	"cacn-gdc-service-p-1":          {"cacn-gdc-service-p-1", "GDC-内网普密开发测试环境业务集群", "cacn-test"},
	"cacn-lx-dbs-p-1":              {"cacn-lx-dbs-p-1", "龙兴工厂-内网普密生产环境数据库集群", "lxgc-pro"},
	"cacn-lx-dbs-t-1":              {"cacn-lx-dbs-t-1", "龙兴工厂-内网普密开发测试环境数据库集群", "lxgc-test"},
	"cacn-lx-manage-p-1":           {"cacn-lx-manage-p-1", "龙兴工厂-内网普密生产环境管控集群", "lxgc-pro"},
	"cacn-lx-manage-t-1":           {"cacn-lx-manage-t-1", "龙兴工厂-内网普密开发测试环境管控集群", "lxgc-test"},
	"cacn-lx-middleware-p-1":       {"cacn-lx-middleware-p-1", "龙兴工厂-内网普密生产环境中间件集群", "lxgc-pro"},
	"cacn-lx-middleware-t-2":       {"cacn-lx-middleware-t-2", "龙兴工厂-内网普密开发测试环境中间件集群", "lxgc-test"},
	"cacn-lx-service-p-1":          {"cacn-lx-service-p-1", "龙兴工厂-内网普密生产环境业务集群", "lxgc-pro"},
	"cacn-lx-service-t-1":          {"cacn-lx-service-t-1", "龙兴工厂-内网普密开发测试环境业务集群", "lxgc-test"},
}

// ResolveClusterMeta 智能归一化解析集群元数据（实际全称、显示名称、环境）
// 强制以 olympus-portal 平台 19 个权威集群标准定义为最高准则
func ResolveClusterMeta(name, alias string) (realName, displayName, env string) {
	name = strings.TrimSpace(name)
	alias = strings.TrimSpace(alias)

	// 1. 直接全称匹配（绝对优先级，绝不被库内脏别名覆盖）
	if meta, ok := canonicalClusterMeta[name]; ok {
		return meta.RealName, meta.DisplayName, meta.Env
	}

	// 2. 常见别名与历史变体映射到标准 Key
	nameLower := strings.ToLower(name)
	aliasMap := map[string]string{
		"dbs-p-1":                  "cacn-dbs-p-1",
		"gdc-dbs-p-1":              "cacn-dbs-p-1",
		"cacn-dbs-p-1":            "cacn-dbs-p-1",
		"gdc-manage-p-1":           "cacn-gdc-manage-p-1",
		"gdc-service-p-1":          "cacn-gdc-service-p-1",
		"gdc-devops-p-1":           "cacn-gdc-devops-p-1",
		"gdc-middleware-t":         "cacn-gdc-middleware-p-1",
		"gdc-middleware-p-1":       "cacn-gdc-middleware-p-1",
		"gdc-external-service-p-1": "cacn-gdc-external-service-p-1",
		"gdc-manage-p-2":           "cacn-gdc-manage-p-2",
		"gdc-middleware-p-2":       "cacn-gdc-middleware-p-2",
		"gdc-base-p-1":             "cacn-gdc-base-p-1",
		"gdc-dmz-ilb-p-1":          "cacn-gdc-dmz-ilb-p-1",
		"dmz-ilb-p-1":              "cacn-gdc-dmz-ilb-p-1",
		"gdc-external-manage-p-1":  "cacn-gdc-manage-p-1",
		"gdc-external-bpit-p-1":    "cacn-gdc-external-bpit-p-1",
		"lxgc-manage-t-1":          "cacn-lx-manage-t-1",
		"lxgc-middleware-t-1":      "cacn-lx-middleware-t-2",
		"lxgc-middleware-t-2":      "cacn-lx-middleware-t-2",
		"lxgc-service-t-1":         "cacn-lx-service-t-1",
		"lxgc-dbs-t-1":             "cacn-lx-dbs-t-1",
		"lxgc-mange-p-1":           "cacn-lx-manage-p-1",
		"lxgc-manage-p-1":          "cacn-lx-manage-p-1",
		"lxgc-dbs-p-1":             "cacn-lx-dbs-p-1",
		"lxgc-service-p-1":         "cacn-lx-service-p-1",
		"lxgc-middleware-p-1":      "cacn-lx-middleware-p-1",
	}

	if targetKey, ok := aliasMap[nameLower]; ok {
		if meta, ok := canonicalClusterMeta[targetKey]; ok {
			return meta.RealName, meta.DisplayName, meta.Env
		}
	}

	// 3. 补全 cacn- 前缀匹配
	if !strings.HasPrefix(nameLower, "cacn-") {
		if meta, ok := canonicalClusterMeta["cacn-"+nameLower]; ok {
			return meta.RealName, meta.DisplayName, meta.Env
		}
	}

	// 4. 尝试根据 alias 匹配权威字典
	if alias != "" {
		aliasLower := strings.ToLower(alias)
		if targetKey, ok := aliasMap[aliasLower]; ok {
			if meta, ok := canonicalClusterMeta[targetKey]; ok {
				return meta.RealName, meta.DisplayName, meta.Env
			}
		}
		if meta, ok := canonicalClusterMeta[alias]; ok {
			return meta.RealName, meta.DisplayName, meta.Env
		}
		for _, meta := range canonicalClusterMeta {
			if strings.Contains(alias, meta.DisplayName) || strings.Contains(meta.DisplayName, alias) {
				return meta.RealName, meta.DisplayName, meta.Env
			}
		}
	}

	// 5. 兜底回退
	realName = name
	displayName = alias
	if displayName == "" {
		displayName = name
	}
	// 智能推导环境
	switch {
	case strings.Contains(nameLower, "lxgc") || strings.Contains(nameLower, "lx"):
		if strings.Contains(nameLower, "-p-") || strings.Contains(alias, "生产") {
			env = "lxgc-pro"
		} else {
			env = "lxgc-test"
		}
	case strings.Contains(nameLower, "gdc"):
		if strings.Contains(nameLower, "-p-2") || strings.Contains(nameLower, "base-p-1") || strings.Contains(alias, "生产") {
			env = "cacn-pro"
		} else {
			env = "cacn-test"
		}
	case strings.Contains(nameLower, "external") || strings.Contains(nameLower, "bpit"):
		env = "cacn-pro"
	default:
		env = "default"
	}
	return realName, displayName, env
}

// assignDualIPs 智能网段归位算法：无论输入来源如何，自动将 192.168.*/172.* 分配给内部IP，10.68.*/10.110.*/公网IP 分配给外部EIP
func assignDualIPs(ip1, ip2, rawInternal, rawExternal, nameIP string) (internalIP, externalIP string) {
	all := make([]string, 0, 5)
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && s != "-" {
			for _, v := range all {
				if v == s {
					return
				}
			}
			all = append(all, s)
		}
	}
	add(ip1)
	add(ip2)
	add(rawInternal)
	add(rawExternal)
	add(nameIP)

	for _, ip := range all {
		if strings.HasPrefix(ip, "192.168.") || strings.HasPrefix(ip, "172.") {
			if internalIP == "" {
				internalIP = ip
			}
		} else if strings.HasPrefix(ip, "10.68.") || strings.HasPrefix(ip, "10.110.") {
			if externalIP == "" {
				externalIP = ip
			}
		} else if strings.HasPrefix(ip, "10.") {
			// 其余 10.* 段优先分配给内部内网
			if internalIP == "" {
				internalIP = ip
			}
		} else {
			// 公网 IP 归为外部 EIP
			if externalIP == "" {
				externalIP = ip
			}
		}
	}

	// 兜底补全
	if internalIP == "" && externalIP == "" && len(all) > 0 {
		if strings.HasPrefix(all[0], "10.68.") || strings.HasPrefix(all[0], "10.110.") {
			externalIP = all[0]
		} else {
			internalIP = all[0]
		}
	} else if internalIP == "" && len(all) > 1 {
		for _, ip := range all {
			if ip != externalIP {
				internalIP = ip
				break
			}
		}
	} else if externalIP == "" && len(all) > 1 {
		for _, ip := range all {
			if ip != internalIP {
				externalIP = ip
				break
			}
		}
	}

	// 杜绝同一个 IP 赋值给两边
	if internalIP != "" && internalIP == externalIP {
		if strings.HasPrefix(internalIP, "10.68.") || strings.HasPrefix(internalIP, "10.110.") {
			internalIP = ""
		} else {
			externalIP = ""
		}
	}

	return internalIP, externalIP
}

// ExtractNodeNameTailIP 从节点名称提取合法 IPv4 地址（支持点分 192.168.x.x 与中划线 -192-168-x-x）
func ExtractNodeNameTailIP(name string) string {
	// 1. 点分格式提取 (如 node0081.192.168.129.198)
	parts := strings.Split(name, ".")
	if len(parts) >= 4 {
		candidate := strings.Join(parts[len(parts)-4:], ".")
		subparts := strings.Split(candidate, ".")
		if len(subparts) == 4 {
			valid := true
			for _, s := range subparts {
				n, err := strconv.Atoi(s)
				if err != nil || n < 0 || n > 255 {
					valid = false
					break
				}
			}
			if valid {
				return candidate
			}
		}
	}

	// 2. 中划线格式提取 (如 cacn-dbs-p-1-master0001-192-168-68-26 -> 192.168.68.26)
	reDashIP := regexp.MustCompile(`[-_]((?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:-(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})\b`)
	dashMatches := reDashIP.FindAllStringSubmatch(name, -1)
	if len(dashMatches) > 0 {
		lastMatch := dashMatches[len(dashMatches)-1][1]
		return strings.ReplaceAll(lastMatch, "-", ".")
	}

	// 3. 通用正则匹配合法 IPv4
	reIP := regexp.MustCompile(`\b((?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})\b`)
	matches := reIP.FindAllString(name, -1)
	if len(matches) > 0 {
		return matches[len(matches)-1]
	}
	return ""
}

// ResolveNodeIPs 免注解智能对齐节点内网 IP 与 EIP
// 严格遵守不修改任何 K8s Node Annotation 的原则，依托系统主机资产表、集群节点导入表与网段规则解析
func (h *ResourceHandler) ResolveNodeIPs(node *v1.Node, clusterName, clusterAlias string) (internalIP, externalIP string) {
	if node == nil {
		return "", ""
	}

	// 1. 提取 Node 自身上报的所有原生 IP 与名称末尾 IP
	var rawInternalIP, rawExternalIP string
	for _, addr := range node.Status.Addresses {
		if addr.Type == v1.NodeInternalIP {
			rawInternalIP = addr.Address
		} else if addr.Type == v1.NodeExternalIP {
			rawExternalIP = addr.Address
		}
	}

	nameIP := ExtractNodeNameTailIP(node.Name)

	checkIPs := make([]string, 0, 4)
	addCheckIP := func(ip string) {
		ip = strings.TrimSpace(ip)
		if ip != "" && ip != "-" {
			for _, v := range checkIPs {
				if v == ip {
					return
				}
			}
			checkIPs = append(checkIPs, ip)
		}
	}
	addCheckIP(rawInternalIP)
	addCheckIP(rawExternalIP)
	addCheckIP(nameIP)

	baseNodeName := node.Name
	if dotIdx := strings.Index(node.Name, "."); dotIdx > 0 {
		baseNodeName = node.Name[:dotIdx]
	}

	// ── 优先级 1：通过云主机唯一标签（UhostID）直连主机资产表 ──
	if uhostID, ok := node.Labels["UhostID"]; ok && uhostID != "" {
		var host struct {
			IP  string
			EIP string
		}
		if err := h.db.Table("hosts").Select("ip, eip").Where("cloud_instance_id = ?", uhostID).Limit(1).Scan(&host).Error; err == nil {
			iIP, eIP := assignDualIPs(host.IP, host.EIP, rawInternalIP, rawExternalIP, nameIP)
			if iIP != "" && eIP != "" {
				log.Printf("[ResolveNodeIPs] 节点 %s 命中 UhostID=%s: 内部IP=%s, 外部IP=%s", node.Name, uhostID, iIP, eIP)
				return iIP, eIP
			}
		}
	}

	// ── 优先级 2：通过批量导入的集群节点映射表匹配 ──
	var mapping models.ClusterNodeIPMapping
	query := h.db.Where("node_name = ?", node.Name)
	if clusterName != "" {
		query = query.Where("cluster_name = ?", clusterName)
	}
	if err := query.Order("id desc").First(&mapping).Error; err == nil {
		iIP, eIP := assignDualIPs(mapping.InternalIP, mapping.ExternalIP, rawInternalIP, rawExternalIP, nameIP)
		if iIP != "" && eIP != "" {
			log.Printf("[ResolveNodeIPs] 节点 %s 命中映射表: 内部IP=%s, 外部IP=%s", node.Name, iIP, eIP)
			return iIP, eIP
		}
	}

	// ── 优先级 3：通过 checkIPs 在 hosts 资产表中反查（杜绝单边直接截断，必须能补齐双 IP 才 return）──
	if len(checkIPs) > 0 {
		var candidateHosts []struct {
			IP   string
			EIP  string
			Name string
		}
		if err := h.db.Table("hosts").Select("ip, eip, name").Where("ip IN (?) OR eip IN (?)", checkIPs, checkIPs).Find(&candidateHosts).Error; err == nil && len(candidateHosts) > 0 {
			// 3.1 优先寻找完整双 IP 记录
			for _, ch := range candidateHosts {
				iIP, eIP := assignDualIPs(ch.IP, ch.EIP, rawInternalIP, rawExternalIP, nameIP)
				if iIP != "" && eIP != "" {
					log.Printf("[ResolveNodeIPs] 节点 %s 命中 IP反查(完整双IP): 内部IP=%s, 外部IP=%s", node.Name, iIP, eIP)
					return iIP, eIP
				}
			}
		}
	}

	// ── 优先级 3.5：通过节点主机名称（去掉 .IP 后缀）在 hosts 资产表中反查 ──
	if baseNodeName != "" {
		var candidateHosts []struct {
			IP   string
			EIP  string
			Name string
		}
		if err := h.db.Table("hosts").Select("ip, eip, name").Where("name = ? OR name LIKE ?", baseNodeName, "%"+baseNodeName+"%").Limit(10).Scan(&candidateHosts).Error; err == nil {
			for _, ch := range candidateHosts {
				iIP, eIP := assignDualIPs(ch.IP, ch.EIP, rawInternalIP, rawExternalIP, nameIP)
				if iIP != "" && eIP != "" {
					log.Printf("[ResolveNodeIPs] 节点 %s 命中 名称反查(baseName=%s): 内部IP=%s, 外部IP=%s", node.Name, baseNodeName, iIP, eIP)
					return iIP, eIP
				}
			}
		}
	}

	// ── 优先级 3.8：内置权威离线对照表保底（覆盖 638 台专有云主机与物理内网/EIP的完整对照）──
	for _, cip := range checkIPs {
		if refInternal, refExternal := LookupReferenceNodeIP(cip, node.Name); refInternal != "" && refExternal != "" {
			iIP, eIP := assignDualIPs(refInternal, refExternal, rawInternalIP, rawExternalIP, nameIP)
			if iIP != "" && eIP != "" {
				log.Printf("[ResolveNodeIPs] 节点 %s 命中 内置权威对照库(cip=%s): 内部IP=%s, 外部IP=%s", node.Name, cip, iIP, eIP)
				return iIP, eIP
			}
		}
	}
	if refInternal, refExternal := LookupReferenceNodeIP("", node.Name); refInternal != "" && refExternal != "" {
		iIP, eIP := assignDualIPs(refInternal, refExternal, rawInternalIP, rawExternalIP, nameIP)
		if iIP != "" && eIP != "" {
			log.Printf("[ResolveNodeIPs] 节点 %s 命中 内置权威对照库(名称匹配): 内部IP=%s, 外部IP=%s", node.Name, iIP, eIP)
			return iIP, eIP
		}
	}

	// ── 优先级 4：权衡 Python 原版严格资产规范 ──
	// 当所有资产底表反查均无该节点的完整双 IP 对应关系时，严禁自行胡乱猜测或塞入单边 IP 导致单边缺失与脏数据错位，
	// 严格遵循 Python /cache/clusterHostInfo 规范赋空，保持资产数据的纯洁性与严肃性。
	log.Printf("[ResolveNodeIPs] 节点 %s 经多级资产底表查验无完整双IP对应 -> 严格遵循 Python 严谨逻辑规范赋空", node.Name)
	return "", ""
}

// ImportClusterNodes 从 Excel 文件批量导入集群节点与双 IP 映射信息
// @Summary 批量导入集群节点信息
// @Description 上传 Excel 文件批量导入集群节点的基本信息（内网 IP、EIP、角色、所属集群等）
// @Tags Kubernetes/节点管理
// @Accept multipart/form-data
// @Produce json
// @Security Bearer
// @Param file formData file true "集群节点 Excel 文件 (.xlsx)"
// @Success 200 {object} map[string]interface{} "导入成功"
// @Failure 400 {object} map[string]interface{} "参数错误"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/nodes/import [post]
func (h *ResourceHandler) ImportClusterNodes(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请选择要上传的 Excel 文件: " + err.Error(),
		})
		return
	}

	src, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "打开文件失败: " + err.Error(),
		})
		return
	}
	defer src.Close()

	xlsx, err := excelize.OpenReader(src)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "解析 Excel 格式失败: " + err.Error(),
		})
		return
	}
	defer xlsx.Close()

	sheetList := xlsx.GetSheetList()
	if len(sheetList) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "Excel 文件为空",
		})
		return
	}

	rows, err := xlsx.GetRows(sheetList[0])
	if err != nil || len(rows) <= 1 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "Excel 工作表无有效数据",
		})
		return
	}

	// 识别表头列索引（兼容 7 列标准版与 6 列兼容版）
	headers := rows[0]
	nodeNameIdx, roleIdx, clusterNameIdx, clusterAliasIdx, envIdx, internalIPIdx, externalIPIdx := -1, -1, -1, -1, -1, -1, -1
	for idx, hName := range headers {
		trimmed := strings.TrimSpace(hName)
		switch {
		case strings.Contains(trimmed, "节点名称") || strings.EqualFold(trimmed, "node") || strings.EqualFold(trimmed, "nodename"):
			nodeNameIdx = idx
		case strings.Contains(trimmed, "角色"):
			roleIdx = idx
		case strings.Contains(trimmed, "集群名称") || strings.EqualFold(trimmed, "cluster"):
			clusterNameIdx = idx
		case strings.Contains(trimmed, "显示") || strings.Contains(trimmed, "别名"):
			clusterAliasIdx = idx
		case strings.Contains(trimmed, "环境") || strings.EqualFold(trimmed, "env"):
			envIdx = idx
		case strings.Contains(trimmed, "内部") || strings.Contains(trimmed, "内网") || strings.Contains(trimmed, "物理") || strings.Contains(trimmed, "私有") || strings.EqualFold(trimmed, "ip") || strings.EqualFold(trimmed, "internalip") || strings.EqualFold(trimmed, "privateip"):
			internalIPIdx = idx
		case strings.Contains(trimmed, "外部") || strings.Contains(trimmed, "EIP") || strings.Contains(trimmed, "公网") || strings.Contains(trimmed, "浮动") || strings.EqualFold(trimmed, "eip") || strings.EqualFold(trimmed, "externalip") || strings.EqualFold(trimmed, "publicip"):
			externalIPIdx = idx
		}
	}

	// 若为标准 7 列格式（节点名称, 节点角色, 集群名称, 集群显示名称, 环境, IP, EIP）
	if len(headers) >= 7 && internalIPIdx == -1 && externalIPIdx == -1 {
		nodeNameIdx = 0
		roleIdx = 1
		clusterNameIdx = 2
		clusterAliasIdx = 3
		envIdx = 4
		internalIPIdx = 5
		externalIPIdx = 6
	} else {
		// 回退推断
		if nodeNameIdx == -1 {
			nodeNameIdx = 0
		}
		if roleIdx == -1 && len(headers) > 1 {
			roleIdx = 1
		}
		if clusterNameIdx == -1 && len(headers) > 2 {
			clusterNameIdx = 2
		}
		if clusterAliasIdx == -1 && len(headers) > 3 {
			clusterAliasIdx = 3
		}
		if internalIPIdx == -1 {
			if len(headers) >= 7 {
				internalIPIdx = 5
			} else if len(headers) > 4 {
				internalIPIdx = 4
			}
		}
		if externalIPIdx == -1 {
			if len(headers) >= 7 {
				externalIPIdx = 6
			} else if len(headers) > 5 {
				externalIPIdx = 5
			}
		}
	}

	successCount := 0
	for rowNum := 1; rowNum < len(rows); rowNum++ {
		row := rows[rowNum]
		getVal := func(idx int) string {
			if idx >= 0 && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
			return ""
		}

		nodeName := getVal(nodeNameIdx)
		if nodeName == "" {
			continue
		}

		nodeRole := getVal(roleIdx)
		clusterName := getVal(clusterNameIdx)
		clusterAlias := getVal(clusterAliasIdx)
		envVal := getVal(envIdx)
		if envVal != "" {
			if clusterAlias != "" && !strings.Contains(clusterAlias, envVal) {
				clusterAlias = clusterAlias + " (" + envVal + ")"
			} else if clusterAlias == "" {
				clusterAlias = envVal
			}
		}
		internalIP := getVal(internalIPIdx)
		externalIP := getVal(externalIPIdx)

		// 检查是否已存在记录，存在则更新，不存在则创建
		var mapping models.ClusterNodeIPMapping
		err := h.db.Where("node_name = ?", nodeName).First(&mapping).Error
		if err == nil {
			mapping.NodeRole = nodeRole
			if clusterName != "" {
				mapping.ClusterName = clusterName
			}
			if clusterAlias != "" {
				mapping.ClusterAlias = clusterAlias
			}
			if internalIP != "" {
				mapping.InternalIP = internalIP
			}
			if externalIP != "" {
				mapping.ExternalIP = externalIP
			}
			h.db.Save(&mapping)
		} else {
			mapping = models.ClusterNodeIPMapping{
				NodeName:     nodeName,
				NodeRole:     nodeRole,
				ClusterName:  clusterName,
				ClusterAlias: clusterAlias,
				InternalIP:   internalIP,
				ExternalIP:   externalIP,
			}
			h.db.Create(&mapping)
		}
		successCount++
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": fmt.Sprintf("成功导入并对齐 %d 个节点的 IP 映射信息", successCount),
		"data": gin.H{
			"importedCount": successCount,
		},
	})
}

// ExportAllClustersNodes 导出所有集群节点基本信息（管理员专用，输出 Excel）
// @Summary 导出全部集群节点信息
// @Description 遍历所有已接入集群，汇总节点名称、角色、所属集群、内网IP、EIP，以 Excel 文件形式下载
// @Tags Kubernetes/节点管理
// @Accept json
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Security Bearer
// @Success 200 {file} binary "Excel 文件"
// @Failure 401 {object} map[string]interface{} "未授权"
// @Failure 403 {object} map[string]interface{} "仅限管理员"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/nodes/export/all-clusters [get]
// ExportAllClustersNodes 导出所有集群节点资源监控审计报表（管理员专用，包含集群汇总大盘与节点明细双 Sheet）
// @Summary 导出全部集群节点资源监控审计报表
// @Description 遍历所有已接入集群，汇总各集群资源水位（总核数/已用/使用率/超标数）及全部节点 CPU/内存实测指标与 75%/85% 梯度告警评级，以多 Sheet Excel 文件形式下载
// @Tags Kubernetes/节点管理
// @Accept json
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Security Bearer
// @Success 200 {file} binary "Excel 文件"
// @Failure 401 {object} map[string]interface{} "未授权"
// @Failure 403 {object} map[string]interface{} "仅限管理员"
// @Failure 500 {object} map[string]interface{} "服务器错误"
// @Router /plugins/kubernetes/resources/nodes/export/all-clusters [get]
func (h *ResourceHandler) ExportAllClustersNodes(c *gin.Context) {
	// ── 权限校验：仅管理员可访问 ──
	if !RequireAdmin(c, h.db) {
		return
	}

	// ── 获取所有集群列表 ──
	var clusters []models.Cluster
	if err := h.db.Find(&clusters).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "获取集群列表失败: " + err.Error(),
		})
		return
	}

	var rows []ClusterNodeSummary
	var clusterSummaries []ClusterResourceSummary

	for _, cluster := range clusters {
		// 跳过不可用集群，避免长时间超时
		if cluster.Status == models.ClusterStatusDisabled {
			continue
		}

		// 使用管理员级别的 cached clientset（不受用户权限限制）
		clientset, err := h.clusterService.GetCachedClientset(c.Request.Context(), cluster.ID)
		if err != nil {
			// 单个集群连接失败时跳过，不影响其余集群
			continue
		}

		// 设置单集群超时，防止某个集群阻塞整个请求
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
		cancel()
		if err != nil {
			continue
		}

		realClusterName, clusterDisplayName, clusterEnv := ResolveClusterMeta(cluster.Name, cluster.Alias)

		// 获取 metrics clientset (metrics-server)
		metricsClient, _ := h.clusterService.GetCachedMetricsClientset(c.Request.Context(), cluster.ID)
		nodeMetricsMap := make(map[string]*v1beta1.NodeMetrics)
		if metricsClient != nil {
			mCtx, mCancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
			allMetrics, err := metricsClient.MetricsV1beta1().NodeMetricses().List(mCtx, metav1.ListOptions{})
			mCancel()
			if err == nil {
				for _, nm := range allMetrics.Items {
					nodeMetricsMap[nm.Name] = &nm
				}
			}
		}

		// 集群汇总初始化
		summary := ClusterResourceSummary{
			ClusterName:        realClusterName,
			ClusterDisplayName: clusterDisplayName,
			Env:                clusterEnv,
		}

		for _, node := range nodes.Items {
			// 判断节点角色（与原平台标准高度一致：master 为 master，其余均为 node）
			nodeRole := "node"
			if _, ok := node.Labels["node-role.kubernetes.io/master"]; ok {
				nodeRole = "master"
			} else if _, ok := node.Labels["node-role.kubernetes.io/control-plane"]; ok {
				nodeRole = "master"
			}

			// 通过免注解智能引擎对齐内网 IP 与 EIP
			internalIP, externalIP := h.ResolveNodeIPs(&node, cluster.Name, cluster.Alias)

			// 获取节点状态
			isReady := false
			for _, cond := range node.Status.Conditions {
				if cond.Type == v1.NodeReady && cond.Status == v1.ConditionTrue {
					isReady = true
					break
				}
			}
			nodeStatus := "NotReady"
			if isReady {
				nodeStatus = "Ready"
			}

			// 计算实测资源与容量
			totalMilliCPU := node.Status.Capacity.Cpu().MilliValue()
			totalMemBytes := node.Status.Capacity.Memory().Value()
			cpuUsedMilli := int64(0)
			memUsedBytes := int64(0)

			if nm, ok := nodeMetricsMap[node.Name]; ok {
				cpuUsedMilli = nm.Usage.Cpu().MilliValue()
				memUsedBytes = nm.Usage.Memory().Value()
			}

			cpuCapCores := math.Round(float64(totalMilliCPU)/1000.0*10) / 10
			cpuUsedCores := math.Round(float64(cpuUsedMilli)/1000.0*10) / 10
			cpuPercent := float64(0)
			if totalMilliCPU > 0 && cpuUsedMilli > 0 {
				cpuPercent = math.Round((float64(cpuUsedMilli)/float64(totalMilliCPU)*100)*10) / 10
			}

			memCapGB := math.Round(float64(totalMemBytes)/(1024*1024*1024)*10) / 10
			memUsedGB := math.Round(float64(memUsedBytes)/(1024*1024*1024)*10) / 10
			memPercent := float64(0)
			if totalMemBytes > 0 && memUsedBytes > 0 {
				memPercent = math.Round((float64(memUsedBytes)/float64(totalMemBytes)*100)*10) / 10
			}

			// 梯度告警评级
			cpuAlert := "🟢 正常"
			if cpuPercent >= 85.0 {
				cpuAlert = "🚨 严重 (≥85%)"
			} else if cpuPercent >= 75.0 {
				cpuAlert = "⚠️ 警告 (≥75%)"
			}

			memAlert := "🟢 正常"
			if memPercent >= 85.0 {
				memAlert = "🚨 严重 (≥85%)"
			} else if memPercent >= 75.0 {
				memAlert = "⚠️ 警告 (≥75%)"
			}

			overallAlert := "🟢 正常"
			alertLevel := "normal"
			if cpuPercent >= 85.0 || memPercent >= 85.0 {
				overallAlert = "🚨 严重超标 (≥85%)"
				alertLevel = "critical"
			} else if cpuPercent >= 75.0 || memPercent >= 75.0 {
				overallAlert = "⚠️ 资源预警 (≥75%)"
				alertLevel = "warning"
			}

			// 累加集群汇总
			summary.TotalNodes++
			if isReady {
				summary.ReadyNodes++
			} else {
				summary.NotReadyNodes++
			}
			summary.TotalCPUCores += cpuCapCores
			summary.UsedCPUCores += cpuUsedCores
			summary.TotalMemGB += memCapGB
			summary.UsedMemGB += memUsedGB

			if alertLevel == "critical" {
				summary.CriticalNodes++
			} else if alertLevel == "warning" {
				summary.WarningNodes++
			}

			rows = append(rows, ClusterNodeSummary{
				NodeName:           node.Name,
				NodeRole:           nodeRole,
				ClusterName:        realClusterName,
				ClusterDisplayName: clusterDisplayName,
				Env:                clusterEnv,
				IP:                 internalIP,
				EIP:                externalIP,
				Status:             nodeStatus,
				CPUCapacity:        cpuCapCores,
				CPUUsed:            cpuUsedCores,
				CPUPercent:         cpuPercent,
				CPUAlert:           cpuAlert,
				MemoryCapacity:     memCapGB,
				MemoryUsed:         memUsedGB,
				MemoryPercent:      memPercent,
				MemoryAlert:        memAlert,
				OverallAlert:       overallAlert,
				AlertLevel:         alertLevel,
				ClusterAlias:       clusterDisplayName,
				InternalIP:         internalIP,
				ExternalIP:         externalIP,
			})
		}

		// 计算集群汇总平均值
		summary.TotalCPUCores = math.Round(summary.TotalCPUCores*10) / 10
		summary.UsedCPUCores = math.Round(summary.UsedCPUCores*10) / 10
		summary.TotalMemGB = math.Round(summary.TotalMemGB*10) / 10
		summary.UsedMemGB = math.Round(summary.UsedMemGB*10) / 10

		if summary.TotalCPUCores > 0 {
			summary.AvgCPUPercent = math.Round((summary.UsedCPUCores/summary.TotalCPUCores*100)*10) / 10
		}
		if summary.TotalMemGB > 0 {
			summary.AvgMemPercent = math.Round((summary.UsedMemGB/summary.TotalMemGB*100)*10) / 10
		}
		if summary.CriticalNodes > 0 {
			summary.HealthStatus = fmt.Sprintf("🚨 %d 节点严重高载", summary.CriticalNodes)
		} else if summary.WarningNodes > 0 {
			summary.HealthStatus = fmt.Sprintf("⚠️ %d 节点预警", summary.WarningNodes)
		} else {
			summary.HealthStatus = "🟢 健康运行"
		}

		clusterSummaries = append(clusterSummaries, summary)
	}

	// ── 汇总当前在线节点并自动使用权威基准补充未纳管或连接失败的集群节点 ──
	visitedNodes := make(map[string]bool)
	for _, r := range rows {
		visitedNodes[r.NodeName] = true
	}

	// 统计哪些集群已存在于 clusterSummaries
	summarizedClusters := make(map[string]bool)
	for _, cs := range clusterSummaries {
		summarizedClusters[cs.ClusterName] = true
	}

	// 统计未被平台数据库纳管的基准集群节点
	type unregMeta struct {
		realName    string
		displayName string
		env         string
		nodeCount   int
	}
	unregClusterMap := make(map[string]*unregMeta)

	for _, baseNode := range BaselineClusterNodes {
		realClusterName, clusterDisplayName, clusterEnv := ResolveClusterMeta(baseNode.ClusterName, "")

		if !summarizedClusters[realClusterName] {
			if item, ok := unregClusterMap[realClusterName]; ok {
				item.nodeCount++
			} else {
				unregClusterMap[realClusterName] = &unregMeta{
					realName:    realClusterName,
					displayName: clusterDisplayName,
					env:         clusterEnv,
					nodeCount:   1,
				}
			}
		}

		if !visitedNodes[baseNode.NodeName] {
			tailIP := ExtractNodeNameTailIP(baseNode.NodeName)
			internalIP, externalIP := LookupReferenceNodeIP(tailIP, baseNode.NodeName)

			rows = append(rows, ClusterNodeSummary{
				NodeName:           baseNode.NodeName,
				NodeRole:           baseNode.NodeRole,
				ClusterName:        realClusterName,
				ClusterDisplayName: clusterDisplayName,
				Env:                clusterEnv,
				IP:                 internalIP,
				EIP:                externalIP,
				Status:             "未联机",
				CPUCapacity:        0,
				CPUUsed:            0,
				CPUPercent:         0,
				CPUAlert:           "-",
				MemoryCapacity:     0,
				MemoryUsed:         0,
				MemoryPercent:      0,
				MemoryAlert:        "-",
				OverallAlert:       "未在平台纳管 (离线基准)",
				AlertLevel:         "normal",
				ClusterAlias:       clusterDisplayName,
				InternalIP:         internalIP,
				ExternalIP:         externalIP,
			})
			visitedNodes[baseNode.NodeName] = true
		}
	}

	// 补充未纳管基准集群至 Sheet 1 汇总列表，确保覆盖平台标准 19 个集群
	for _, item := range unregClusterMap {
		clusterSummaries = append(clusterSummaries, ClusterResourceSummary{
			ClusterName:        item.realName,
			ClusterDisplayName: item.displayName,
			Env:                item.env,
			TotalNodes:         item.nodeCount,
			ReadyNodes:         0,
			NotReadyNodes:      item.nodeCount,
			TotalCPUCores:      0,
			UsedCPUCores:       0,
			AvgCPUPercent:      0,
			TotalMemGB:         0,
			UsedMemGB:          0,
			AvgMemPercent:      0,
			WarningNodes:       0,
			CriticalNodes:      0,
			HealthStatus:       "⚪ 未联机 (离线基准，待接入)",
		})
	}

	// 对 Sheet 1 的 clusterSummaries 进行规范排序：已联机运行优先，随后按集群名称字典序
	sort.Slice(clusterSummaries, func(i, j int) bool {
		isOnlineI := clusterSummaries[i].TotalCPUCores > 0 || clusterSummaries[i].ReadyNodes > 0
		isOnlineJ := clusterSummaries[j].TotalCPUCores > 0 || clusterSummaries[j].ReadyNodes > 0
		if isOnlineI != isOnlineJ {
			return isOnlineI
		}
		return clusterSummaries[i].ClusterName < clusterSummaries[j].ClusterName
	})

	// ── 对全部节点明细进行严格多级排序：所属集群 -> 角色(Master置顶) -> 节点名称 ──
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].ClusterName != rows[j].ClusterName {
			return rows[i].ClusterName < rows[j].ClusterName
		}
		isMasterI := strings.Contains(strings.ToLower(rows[i].NodeRole), "master") || strings.Contains(strings.ToLower(rows[i].NodeRole), "control")
		isMasterJ := strings.Contains(strings.ToLower(rows[j].NodeRole), "master") || strings.Contains(strings.ToLower(rows[j].NodeRole), "control")
		if isMasterI != isMasterJ {
			return isMasterI
		}
		return rows[i].NodeName < rows[j].NodeName
	})

	// ── 生成专业多 Sheet Excel ──
	f := excelize.NewFile()
	defer f.Close()

	// 样式定义
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF", Size: 11},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"1E3A8A"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border: []excelize.Border{
			{Type: "left", Color: "D1D5DB", Style: 1},
			{Type: "right", Color: "D1D5DB", Style: 1},
			{Type: "top", Color: "D1D5DB", Style: 1},
			{Type: "bottom", Color: "D1D5DB", Style: 1},
		},
	})

	totalRowStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "1E3A8A", Size: 11},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"E0E7FF"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "9CA3AF", Style: 1},
			{Type: "right", Color: "9CA3AF", Style: 1},
			{Type: "top", Color: "9CA3AF", Style: 1},
			{Type: "bottom", Color: "1E3A8A", Style: 2},
		},
	})

	dataStyle, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "E5E7EB", Style: 1},
			{Type: "right", Color: "E5E7EB", Style: 1},
			{Type: "top", Color: "E5E7EB", Style: 1},
			{Type: "bottom", Color: "E5E7EB", Style: 1},
		},
	})

	dataStyleAlt, _ := f.NewStyle(&excelize.Style{
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "E5E7EB", Style: 1},
			{Type: "right", Color: "E5E7EB", Style: 1},
			{Type: "top", Color: "E5E7EB", Style: 1},
			{Type: "bottom", Color: "E5E7EB", Style: 1},
		},
	})

	warningCellStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "92400E", Size: 10},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"FEF3C7"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "E5E7EB", Style: 1},
			{Type: "right", Color: "E5E7EB", Style: 1},
			{Type: "top", Color: "E5E7EB", Style: 1},
			{Type: "bottom", Color: "E5E7EB", Style: 1},
		},
	})

	criticalCellStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "B91C1C", Size: 10},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"FEE2E2"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "E5E7EB", Style: 1},
			{Type: "right", Color: "E5E7EB", Style: 1},
			{Type: "top", Color: "E5E7EB", Style: 1},
			{Type: "bottom", Color: "E5E7EB", Style: 1},
		},
	})

	clusterDividerStyle, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "D1D5DB", Style: 1},
			{Type: "right", Color: "D1D5DB", Style: 1},
			{Type: "top", Color: "1E3A8A", Style: 2}, // 深蓝实线粗边框区分不同集群
			{Type: "bottom", Color: "E5E7EB", Style: 1},
		},
	})

	clusterDividerStyleAlt, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "D1D5DB", Style: 1},
			{Type: "right", Color: "D1D5DB", Style: 1},
			{Type: "top", Color: "1E3A8A", Style: 2}, // 深蓝实线粗边框区分不同集群
			{Type: "bottom", Color: "E5E7EB", Style: 1},
		},
	})

	// ─────────────────────────────────────────────
	// Sheet 1: 集群资源水位汇总 (第一 Sheet)
	// ─────────────────────────────────────────────
	sheetSummary := "集群资源水位汇总"
	f.SetSheetName("Sheet1", sheetSummary)

	summaryHeaders := []string{
		"集群名称", "集群业务显示名", "所属环境",
		"节点总数", "正常就绪", "异常/离线",
		"CPU总配额 (核)", "CPU实测已用 (核)", "CPU平均使用率",
		"内存总配额 (GB)", "内存实测已用 (GB)", "内存平均使用率",
		"⚠️警告节点 (≥75%)", "🚨严重告警 (≥85%)", "集群健康评级",
	}
	summaryCols := []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O"}

	for i, hdr := range summaryHeaders {
		cell := summaryCols[i] + "1"
		f.SetCellValue(sheetSummary, cell, hdr)
		f.SetCellStyle(sheetSummary, cell, cell, headerStyle)
	}

	totalAllNodes := 0
	totalAllReady := 0
	totalAllNotReady := 0
	totalAllCPUCores := 0.0
	totalAllCPUUsed := 0.0
	totalAllMemGB := 0.0
	totalAllMemUsed := 0.0
	totalAllWarning := 0
	totalAllCritical := 0

	for i, cs := range clusterSummaries {
		rowNum := i + 2
		rowStr := strconv.Itoa(rowNum)
		style := dataStyle
		if rowNum%2 == 0 {
			style = dataStyleAlt
		}

		totalAllNodes += cs.TotalNodes
		totalAllReady += cs.ReadyNodes
		totalAllNotReady += cs.NotReadyNodes
		totalAllCPUCores += cs.TotalCPUCores
		totalAllCPUUsed += cs.UsedCPUCores
		totalAllMemGB += cs.TotalMemGB
		totalAllMemUsed += cs.UsedMemGB
		totalAllWarning += cs.WarningNodes
		totalAllCritical += cs.CriticalNodes

		vals := []string{
			cs.ClusterName,
			cs.ClusterDisplayName,
			cs.Env,
			strconv.Itoa(cs.TotalNodes),
			strconv.Itoa(cs.ReadyNodes),
			strconv.Itoa(cs.NotReadyNodes),
			fmt.Sprintf("%.1f", cs.TotalCPUCores),
			fmt.Sprintf("%.1f", cs.UsedCPUCores),
			fmt.Sprintf("%.1f%%", cs.AvgCPUPercent),
			fmt.Sprintf("%.1f", cs.TotalMemGB),
			fmt.Sprintf("%.1f", cs.UsedMemGB),
			fmt.Sprintf("%.1f%%", cs.AvgMemPercent),
			strconv.Itoa(cs.WarningNodes),
			strconv.Itoa(cs.CriticalNodes),
			cs.HealthStatus,
		}

		for j, val := range vals {
			cell := summaryCols[j] + rowStr
			f.SetCellValue(sheetSummary, cell, val)
			cellStyle := style

			// 针对性染色
			if j == 8 { // CPU使用率
				if cs.AvgCPUPercent >= 85.0 {
					cellStyle = criticalCellStyle
				} else if cs.AvgCPUPercent >= 75.0 {
					cellStyle = warningCellStyle
				}
			} else if j == 11 { // 内存使用率
				if cs.AvgMemPercent >= 85.0 {
					cellStyle = criticalCellStyle
				} else if cs.AvgMemPercent >= 75.0 {
					cellStyle = warningCellStyle
				}
			} else if j == 12 && cs.WarningNodes > 0 { // 警告节点
				cellStyle = warningCellStyle
			} else if j == 13 && cs.CriticalNodes > 0 { // 严重节点
				cellStyle = criticalCellStyle
			}

			f.SetCellStyle(sheetSummary, cell, cell, cellStyle)
		}
	}

	// 汇总行
	totRowNum := len(clusterSummaries) + 2
	totRowStr := strconv.Itoa(totRowNum)
	overallAvgCPU := float64(0)
	if totalAllCPUCores > 0 {
		overallAvgCPU = math.Round((totalAllCPUUsed/totalAllCPUCores*100)*10) / 10
	}
	overallAvgMem := float64(0)
	if totalAllMemGB > 0 {
		overallAvgMem = math.Round((totalAllMemUsed/totalAllMemGB*100)*10) / 10
	}
	platformHealth := "🟢 全平台健康正常"
	if totalAllCritical > 0 {
		platformHealth = fmt.Sprintf("🚨 存在 %d 个高载节点", totalAllCritical)
	} else if totalAllWarning > 0 {
		platformHealth = fmt.Sprintf("⚠️ 存在 %d 个预警节点", totalAllWarning)
	}

	totVals := []string{
		"【全平台总计】",
		fmt.Sprintf("纳管/基准集群: %d 个", len(clusterSummaries)),
		"-",
		strconv.Itoa(totalAllNodes),
		strconv.Itoa(totalAllReady),
		strconv.Itoa(totalAllNotReady),
		fmt.Sprintf("%.1f", totalAllCPUCores),
		fmt.Sprintf("%.1f", totalAllCPUUsed),
		fmt.Sprintf("%.1f%%", overallAvgCPU),
		fmt.Sprintf("%.1f", totalAllMemGB),
		fmt.Sprintf("%.1f", totalAllMemUsed),
		fmt.Sprintf("%.1f%%", overallAvgMem),
		strconv.Itoa(totalAllWarning),
		strconv.Itoa(totalAllCritical),
		platformHealth,
	}
	for j, val := range totVals {
		cell := summaryCols[j] + totRowStr
		f.SetCellValue(sheetSummary, cell, val)
		f.SetCellStyle(sheetSummary, cell, cell, totalRowStyle)
	}

	f.SetRowHeight(sheetSummary, 1, 26)
	f.SetRowHeight(sheetSummary, totRowNum, 24)
	colWidths1 := map[string]float64{
		"A": 26, "B": 36, "C": 14, "D": 12, "E": 12, "F": 12,
		"G": 16, "H": 16, "I": 16, "J": 16, "K": 16, "L": 16,
		"M": 18, "N": 18, "O": 22,
	}
	for col, width := range colWidths1 {
		f.SetColWidth(sheetSummary, col, col, width)
	}
	f.SetPanes(sheetSummary, &excelize.Panes{
		Freeze:      true,
		XSplit:      0,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})

	// ─────────────────────────────────────────────
	// Sheet 2: 全部节点监控明细 (第二 Sheet)
	// ─────────────────────────────────────────────
	sheetDetail := "全部节点监控明细"
	f.NewSheet(sheetDetail)

	detailHeaders := []string{
		"所属集群", "集群显示名称", "环境", "节点名称",
		"内部 IP", "外部 EIP", "节点角色", "运行状态",
		"CPU配额 (核)", "CPU实测已用 (核)", "CPU使用率", "CPU告警状态",
		"内存配额 (GB)", "内存实测已用 (GB)", "内存使用率", "内存告警状态",
		"综合告警评级",
	}
	detailCols := []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q"}

	for i, hdr := range detailHeaders {
		cell := detailCols[i] + "1"
		f.SetCellValue(sheetDetail, cell, hdr)
		f.SetCellStyle(sheetDetail, cell, cell, headerStyle)
	}

	for i, row := range rows {
		rowNum := i + 2
		rowStr := strconv.Itoa(rowNum)
		isNewCluster := (i > 0 && row.ClusterName != rows[i-1].ClusterName)
		style := dataStyle
		if isNewCluster {
			if rowNum%2 == 0 {
				style = clusterDividerStyleAlt
			} else {
				style = clusterDividerStyle
			}
		} else if rowNum%2 == 0 {
			style = dataStyleAlt
		}

		vals := []string{
			row.ClusterName,
			row.ClusterDisplayName,
			row.Env,
			row.NodeName,
			row.IP,
			row.EIP,
			row.NodeRole,
			row.Status,
			fmt.Sprintf("%.1f", row.CPUCapacity),
			fmt.Sprintf("%.1f", row.CPUUsed),
			fmt.Sprintf("%.1f%%", row.CPUPercent),
			row.CPUAlert,
			fmt.Sprintf("%.1f", row.MemoryCapacity),
			fmt.Sprintf("%.1f", row.MemoryUsed),
			fmt.Sprintf("%.1f%%", row.MemoryPercent),
			row.MemoryAlert,
			row.OverallAlert,
		}

		for j, val := range vals {
			cell := detailCols[j] + rowStr
			f.SetCellValue(sheetDetail, cell, val)
			cellStyle := style

			// 单元格染色逻辑
			if j == 10 || j == 11 { // CPU 使用率与告警状态
				if row.CPUPercent >= 85.0 {
					cellStyle = criticalCellStyle
				} else if row.CPUPercent >= 75.0 {
					cellStyle = warningCellStyle
				}
			} else if j == 14 || j == 15 { // 内存使用率与告警状态
				if row.MemoryPercent >= 85.0 {
					cellStyle = criticalCellStyle
				} else if row.MemoryPercent >= 75.0 {
					cellStyle = warningCellStyle
				}
			} else if j == 16 { // 综合告警评级
				if row.AlertLevel == "critical" {
					cellStyle = criticalCellStyle
				} else if row.AlertLevel == "warning" {
					cellStyle = warningCellStyle
				}
			}

			f.SetCellStyle(sheetDetail, cell, cell, cellStyle)
		}
	}

	f.SetRowHeight(sheetDetail, 1, 26)
	colWidths2 := map[string]float64{
		"A": 24, "B": 34, "C": 14, "D": 34,
		"E": 18, "F": 18, "G": 12, "H": 12,
		"I": 14, "J": 16, "K": 14, "L": 18,
		"M": 15, "N": 16, "O": 14, "P": 18,
		"Q": 20,
	}
	for col, width := range colWidths2 {
		f.SetColWidth(sheetDetail, col, col, width)
	}
	f.SetPanes(sheetDetail, &excelize.Panes{
		Freeze:      true,
		XSplit:      0,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})

	// 默认激活第一 Sheet (集群资源水位汇总)
	f.SetActiveSheet(0)

	// 输出到内存 buffer 并响应
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "生成 Excel 文件失败: " + err.Error(),
		})
		return
	}

	fileName := fmt.Sprintf("cluster_nodes_resource_report_%s.xlsx", time.Now().Format("20060102_150405"))
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", fileName))
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Length", strconv.Itoa(buf.Len()))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

// referenceIPToEIP 物理内网 IP 到 弹性 EIP 对照表
var referenceIPToEIP = map[string]string{
	"10.66.198.98": "10.68.144.216",
	"10.66.44.96": "10.68.144.174",
	"192.168.0.187": "10.68.144.77",
	"192.168.0.241": "10.110.160.25",
	"192.168.108.103": "10.68.108.2",
	"192.168.109.145": "10.61.161.3",
	"192.168.109.146": "10.61.161.7",
	"192.168.109.160": "10.61.161.5",
	"192.168.109.20": "10.61.161.1",
	"192.168.109.226": "10.61.161.4",
	"192.168.109.250": "10.61.161.2",
	"192.168.109.79": "10.61.161.6",
	"192.168.118.122": "10.68.65.113",
	"192.168.118.124": "10.68.65.111",
	"192.168.118.127": "10.68.65.101",
	"192.168.118.13": "10.68.65.110",
	"192.168.118.131": "10.68.65.106",
	"192.168.118.133": "10.68.65.108",
	"192.168.118.166": "10.68.65.114",
	"192.168.118.170": "10.68.65.107",
	"192.168.118.174": "10.68.65.103",
	"192.168.118.229": "10.68.65.102",
	"192.168.118.252": "10.68.65.112",
	"192.168.118.28": "10.68.65.104",
	"192.168.118.4": "10.68.65.109",
	"192.168.118.96": "10.68.65.105",
	"192.168.119.153": "10.61.33.7",
	"192.168.119.173": "10.61.33.3",
	"192.168.119.183": "10.61.33.2",
	"192.168.119.184": "10.61.33.4",
	"192.168.119.191": "10.61.33.1",
	"192.168.119.194": "10.61.33.5",
	"192.168.119.246": "10.61.33.6",
	"192.168.119.60": "10.61.33.8",
	"192.168.119.87": "10.61.33.9",
	"192.168.120.106": "10.68.65.135",
	"192.168.120.117": "10.68.65.132",
	"192.168.120.13": "10.68.65.141",
	"192.168.120.142": "10.68.65.139",
	"192.168.120.170": "10.68.65.140",
	"192.168.120.172": "10.68.65.134",
	"192.168.120.184": "10.68.65.136",
	"192.168.120.194": "10.68.65.142",
	"192.168.120.211": "10.68.65.131",
	"192.168.120.231": "10.68.65.144",
	"192.168.120.250": "10.68.65.130",
	"192.168.120.251": "10.68.65.127",
	"192.168.120.30": "10.68.65.128",
	"192.168.120.38": "10.68.65.137",
	"192.168.120.47": "10.68.65.138",
	"192.168.120.63": "10.68.65.133",
	"192.168.120.73": "10.68.65.129",
	"192.168.120.88": "10.68.65.143",
	"192.168.121.105": "10.61.35.9",
	"192.168.121.106": "10.61.35.10",
	"192.168.121.137": "10.68.65.117",
	"192.168.121.161": "10.68.65.119",
	"192.168.121.162": "10.61.35.2",
	"192.168.121.183": "10.68.65.115",
	"192.168.121.20": "10.68.65.120",
	"192.168.121.202": "10.68.65.121",
	"192.168.121.37": "10.61.35.11",
	"192.168.121.51": "10.68.65.118",
	"192.168.121.92": "10.68.65.122",
	"192.168.121.93": "10.61.35.12",
	"192.168.122.12": "10.61.36.9",
	"192.168.122.127": "10.61.36.1",
	"192.168.122.136": "10.68.65.150",
	"192.168.122.2": "10.61.36.6",
	"192.168.122.211": "10.61.36.2",
	"192.168.122.213": "10.61.36.4",
	"192.168.122.217": "10.61.36.7",
	"192.168.122.28": "10.61.36.8",
	"192.168.122.80": "10.61.36.5",
	"192.168.122.84": "10.61.36.3",
	"192.168.128.112": "10.110.160.12",
	"192.168.128.146": "10.110.160.14",
	"192.168.128.148": "10.110.160.8",
	"192.168.128.149": "10.110.160.16",
	"192.168.128.154": "10.110.160.6",
	"192.168.128.164": "10.110.160.13",
	"192.168.128.169": "10.110.160.5",
	"192.168.128.176": "10.110.160.7",
	"192.168.128.182": "10.110.160.11",
	"192.168.128.196": "10.110.160.15",
	"192.168.128.249": "10.110.160.10",
	"192.168.128.46": "10.110.160.3",
	"192.168.128.57": "10.110.160.2",
	"192.168.128.60": "10.110.160.4",
	"192.168.128.65": "10.110.160.9",
	"192.168.129.100": "10.110.161.80",
	"192.168.129.110": "10.110.161.77",
	"192.168.129.113": "10.110.161.41",
	"192.168.129.114": "10.110.161.64",
	"192.168.129.116": "10.110.161.25",
	"192.168.129.117": "10.110.161.17",
	"192.168.129.121": "10.110.161.71",
	"192.168.129.129": "10.110.161.67",
	"192.168.129.131": "10.110.161.34",
	"192.168.129.132": "10.110.161.73",
	"192.168.129.136": "10.110.161.104",
	"192.168.129.137": "10.110.161.18",
	"192.168.129.140": "10.110.161.100",
	"192.168.129.143": "10.110.161.33",
	"192.168.129.144": "10.110.161.19",
	"192.168.129.145": "10.110.161.10",
	"192.168.129.146": "10.110.161.3",
	"192.168.129.147": "10.110.161.42",
	"192.168.129.149": "10.110.161.79",
	"192.168.129.15": "10.110.161.95",
	"192.168.129.151": "10.110.161.102",
	"192.168.129.16": "10.110.161.99",
	"192.168.129.160": "10.110.161.26",
	"192.168.129.170": "10.110.161.23",
	"192.168.129.174": "10.110.161.13",
	"192.168.129.175": "10.110.161.86",
	"192.168.129.178": "10.110.161.30",
	"192.168.129.179": "10.110.161.4",
	"192.168.129.180": "10.110.161.78",
	"192.168.129.189": "10.110.161.22",
	"192.168.129.19": "10.110.161.89",
	"192.168.129.190": "10.110.161.92",
	"192.168.129.192": "10.110.161.24",
	"192.168.129.193": "10.110.161.11",
	"192.168.129.194": "10.110.161.66",
	"192.168.129.197": "10.110.161.5",
	"192.168.129.198": "10.110.161.97",
	"192.168.129.2": "10.110.161.94",
	"192.168.129.20": "10.110.161.7",
	"192.168.129.205": "10.110.161.43",
	"192.168.129.215": "10.110.161.65",
	"192.168.129.216": "10.110.161.15",
	"192.168.129.217": "10.110.161.70",
	"192.168.129.222": "10.110.161.12",
	"192.168.129.225": "10.110.161.72",
	"192.168.129.23": "10.110.161.82",
	"192.168.129.232": "10.110.161.75",
	"192.168.129.236": "10.110.161.91",
	"192.168.129.239": "10.110.161.38",
	"192.168.129.241": "10.110.161.29",
	"192.168.129.242": "10.110.161.20",
	"192.168.129.246": "10.110.161.83",
	"192.168.129.248": "10.110.161.14",
	"192.168.129.249": "10.110.161.90",
	"192.168.129.251": "10.110.161.2",
	"192.168.129.252": "10.110.161.85",
	"192.168.129.253": "10.110.161.68",
	"192.168.129.254": "10.110.161.16",
	"192.168.129.27": "10.110.161.21",
	"192.168.129.31": "10.110.161.76",
	"192.168.129.33": "10.110.161.44",
	"192.168.129.34": "10.110.161.8",
	"192.168.129.36": "10.110.161.1",
	"192.168.129.45": "10.110.161.84",
	"192.168.129.48": "10.110.161.36",
	"192.168.129.49": "10.110.161.31",
	"192.168.129.50": "10.110.161.74",
	"192.168.129.53": "10.110.161.37",
	"192.168.129.54": "10.110.161.69",
	"192.168.129.56": "10.110.161.40",
	"192.168.129.57": "10.110.161.62",
	"192.168.129.59": "10.110.161.61",
	"192.168.129.6": "10.110.161.81",
	"192.168.129.62": "10.110.161.27",
	"192.168.129.67": "10.110.161.9",
	"192.168.129.70": "10.110.161.93",
	"192.168.129.74": "10.110.161.39",
	"192.168.129.81": "10.110.161.105",
	"192.168.129.83": "10.110.161.63",
	"192.168.129.84": "10.110.161.32",
	"192.168.129.87": "10.110.161.87",
	"192.168.129.88": "10.110.161.28",
	"192.168.129.91": "10.110.161.35",
	"192.168.129.95": "10.110.161.6",
	"192.168.129.99": "10.110.161.103",
	"192.168.130.109": "10.110.162.15",
	"192.168.130.112": "10.110.162.19",
	"192.168.130.120": "10.110.162.18",
	"192.168.130.124": "10.110.162.12",
	"192.168.130.127": "10.110.162.23",
	"192.168.130.129": "10.110.162.7",
	"192.168.130.132": "10.110.162.36",
	"192.168.130.140": "10.110.162.29",
	"192.168.130.143": "10.110.162.34",
	"192.168.130.144": "10.110.162.25",
	"192.168.130.152": "10.110.162.13",
	"192.168.130.153": "10.110.162.26",
	"192.168.130.155": "10.110.162.31",
	"192.168.130.161": "10.110.162.10",
	"192.168.130.168": "10.110.162.22",
	"192.168.130.17": "10.110.162.3",
	"192.168.130.174": "10.110.162.5",
	"192.168.130.181": "10.110.162.30",
	"192.168.130.194": "10.110.162.33",
	"192.168.130.20": "10.110.162.14",
	"192.168.130.201": "10.110.162.17",
	"192.168.130.225": "10.110.162.32",
	"192.168.130.23": "10.110.162.35",
	"192.168.130.230": "10.110.162.16",
	"192.168.130.232": "10.110.162.24",
	"192.168.130.236": "10.110.162.2",
	"192.168.130.26": "10.110.162.28",
	"192.168.130.36": "10.110.162.27",
	"192.168.130.4": "10.110.162.21",
	"192.168.130.45": "10.110.162.11",
	"192.168.130.51": "10.110.162.1",
	"192.168.130.59": "10.110.162.9",
	"192.168.130.6": "10.110.162.20",
	"192.168.130.61": "10.110.162.4",
	"192.168.130.70": "10.110.162.6",
	"192.168.130.84": "10.110.162.8",
	"192.168.131.108": "10.110.163.1",
	"192.168.131.11": "10.110.163.7",
	"192.168.131.115": "10.110.163.17",
	"192.168.131.13": "10.110.163.6",
	"192.168.131.156": "10.110.163.8",
	"192.168.131.168": "10.110.163.2",
	"192.168.131.183": "10.110.163.16",
	"192.168.131.184": "10.110.163.12",
	"192.168.131.195": "10.110.163.13",
	"192.168.131.201": "10.110.163.23",
	"192.168.131.219": "10.110.163.21",
	"192.168.131.238": "10.110.163.20",
	"192.168.131.24": "10.110.163.4",
	"192.168.131.26": "10.110.163.22",
	"192.168.131.3": "10.110.163.24",
	"192.168.131.31": "10.110.163.10",
	"192.168.131.4": "10.110.163.19",
	"192.168.131.47": "10.110.163.9",
	"192.168.131.48": "10.110.163.15",
	"192.168.131.6": "10.110.163.18",
	"192.168.131.82": "10.110.163.11",
	"192.168.131.89": "10.110.163.14",
	"192.168.131.9": "10.110.163.3",
	"192.168.131.90": "10.110.163.5",
	"192.168.132.10": "10.110.164.17",
	"192.168.132.100": "10.110.164.207",
	"192.168.132.106": "10.110.164.61",
	"192.168.132.107": "10.110.164.89",
	"192.168.132.108": "10.110.164.26",
	"192.168.132.111": "10.110.164.73",
	"192.168.132.112": "10.110.164.68",
	"192.168.132.113": "10.110.164.38",
	"192.168.132.114": "10.110.164.48",
	"192.168.132.116": "10.110.164.37",
	"192.168.132.118": "10.110.164.16",
	"192.168.132.12": "10.110.164.18",
	"192.168.132.123": "10.110.164.58",
	"192.168.132.126": "10.110.164.63",
	"192.168.132.127": "10.110.164.54",
	"192.168.132.131": "10.110.164.33",
	"192.168.132.135": "10.110.164.90",
	"192.168.132.14": "10.110.164.23",
	"192.168.132.144": "10.110.164.40",
	"192.168.132.145": "10.110.164.47",
	"192.168.132.146": "10.110.164.15",
	"192.168.132.147": "10.110.164.66",
	"192.168.132.15": "10.110.164.59",
	"192.168.132.150": "10.110.164.95",
	"192.168.132.152": "10.110.164.25",
	"192.168.132.155": "10.110.164.34",
	"192.168.132.156": "10.110.164.55",
	"192.168.132.160": "10.110.164.201",
	"192.168.132.161": "10.110.164.96",
	"192.168.132.162": "10.110.164.50",
	"192.168.132.165": "10.110.164.82",
	"192.168.132.166": "10.110.164.36",
	"192.168.132.167": "10.110.164.98",
	"192.168.132.169": "10.110.164.45",
	"192.168.132.17": "10.110.164.22",
	"192.168.132.171": "10.110.164.87",
	"192.168.132.172": "10.110.164.60",
	"192.168.132.174": "10.110.164.2",
	"192.168.132.177": "10.110.164.71",
	"192.168.132.180": "10.110.164.21",
	"192.168.132.182": "10.110.164.7",
	"192.168.132.183": "10.110.164.28",
	"192.168.132.185": "10.110.164.20",
	"192.168.132.186": "10.110.164.206",
	"192.168.132.189": "10.110.164.32",
	"192.168.132.19": "10.110.164.3",
	"192.168.132.191": "10.110.164.203",
	"192.168.132.194": "10.110.164.205",
	"192.168.132.195": "10.110.160.131",
	"192.168.132.196": "10.110.164.91",
	"192.168.132.200": "10.110.164.10",
	"192.168.132.206": "10.110.164.5",
	"192.168.132.207": "10.110.164.72",
	"192.168.132.208": "10.110.164.206",
	"192.168.132.209": "10.110.164.46",
	"192.168.132.210": "10.110.164.49",
	"192.168.132.214": "10.110.164.92",
	"192.168.132.216": "10.110.164.1",
	"192.168.132.22": "10.110.164.205",
	"192.168.132.220": "10.110.164.35",
	"192.168.132.221": "10.110.164.86",
	"192.168.132.222": "10.110.164.27",
	"192.168.132.225": "10.110.164.12",
	"192.168.132.226": "10.110.164.62",
	"192.168.132.228": "10.110.164.56",
	"192.168.132.229": "10.110.164.208",
	"192.168.132.23": "10.110.164.79",
	"192.168.132.234": "10.110.164.51",
	"192.168.132.235": "10.110.164.14",
	"192.168.132.237": "10.110.164.9",
	"192.168.132.238": "10.110.164.77",
	"192.168.132.240": "10.110.164.88",
	"192.168.132.241": "10.110.164.31",
	"192.168.132.243": "10.110.164.75",
	"192.168.132.246": "10.110.164.24",
	"192.168.132.248": "10.110.164.67",
	"192.168.132.251": "10.110.164.65",
	"192.168.132.252": "10.110.164.207",
	"192.168.132.29": "10.110.164.6",
	"192.168.132.3": "10.110.164.204",
	"192.168.132.33": "10.110.164.202",
	"192.168.132.34": "10.110.164.70",
	"192.168.132.35": "10.110.164.19",
	"192.168.132.36": "10.110.164.97",
	"192.168.132.4": "10.110.164.74",
	"192.168.132.41": "10.110.160.97",
	"192.168.132.48": "10.110.164.208",
	"192.168.132.49": "10.110.164.11",
	"192.168.132.5": "10.110.164.210",
	"192.168.132.50": "10.110.164.84",
	"192.168.132.51": "10.110.164.53",
	"192.168.132.52": "10.110.164.83",
	"192.168.132.53": "10.110.164.52",
	"192.168.132.54": "10.110.164.78",
	"192.168.132.56": "10.110.164.85",
	"192.168.132.6": "10.110.164.76",
	"192.168.132.64": "10.110.164.200",
	"192.168.132.69": "10.110.164.94",
	"192.168.132.72": "10.110.164.81",
	"192.168.132.74": "10.110.164.30",
	"192.168.132.79": "10.110.164.57",
	"192.168.132.8": "10.110.164.69",
	"192.168.132.81": "10.110.164.13",
	"192.168.132.82": "10.110.164.80",
	"192.168.132.83": "10.110.164.44",
	"192.168.132.84": "10.110.164.204",
	"192.168.132.85": "10.110.164.99",
	"192.168.132.86": "10.110.164.39",
	"192.168.132.89": "10.110.164.8",
	"192.168.132.91": "10.110.164.4",
	"192.168.132.93": "10.110.164.29",
	"192.168.132.96": "10.110.164.64",
	"192.168.132.98": "10.110.164.203",
	"192.168.132.99": "10.110.164.93",
	"192.168.134.14": "10.110.166.3",
	"192.168.134.20": "10.110.166.1",
	"192.168.134.27": "10.110.166.4",
	"192.168.134.4": "10.110.166.2",
	"192.168.142.12": "10.110.174.3",
	"192.168.142.3": "10.110.174.4",
	"192.168.142.6": "10.110.174.2",
	"192.168.143.105": "10.110.175.6",
	"192.168.143.131": "10.110.175.3",
	"192.168.143.134": "10.110.175.14",
	"192.168.143.140": "10.110.175.13",
	"192.168.143.183": "10.110.175.7",
	"192.168.143.202": "10.110.175.9",
	"192.168.143.207": "10.110.175.10",
	"192.168.143.214": "10.110.175.12",
	"192.168.143.29": "10.110.175.8",
	"192.168.143.32": "10.110.175.1",
	"192.168.143.47": "10.110.175.2",
	"192.168.143.51": "10.110.175.5",
	"192.168.143.90": "10.110.175.4",
	"192.168.143.93": "10.110.175.11",
	"192.168.144.101": "10.110.176.19",
	"192.168.144.105": "10.110.176.13",
	"192.168.144.111": "10.110.176.9",
	"192.168.144.119": "10.110.176.8",
	"192.168.144.121": "10.110.176.4",
	"192.168.144.127": "10.110.176.12",
	"192.168.144.136": "10.110.176.25",
	"192.168.144.142": "10.110.176.18",
	"192.168.144.148": "10.110.176.21",
	"192.168.144.152": "10.110.176.22",
	"192.168.144.153": "10.110.176.11",
	"192.168.144.157": "10.110.176.1",
	"192.168.144.164": "10.110.176.26",
	"192.168.144.173": "10.110.176.6",
	"192.168.144.195": "10.110.176.24",
	"192.168.144.204": "10.110.176.10",
	"192.168.144.241": "10.110.176.2",
	"192.168.144.248": "10.110.176.27",
	"192.168.144.29": "10.110.176.15",
	"192.168.144.30": "10.110.176.7",
	"192.168.144.32": "10.110.176.3",
	"192.168.144.33": "10.110.176.5",
	"192.168.144.56": "10.110.176.20",
	"192.168.144.71": "10.110.176.16",
	"192.168.144.88": "10.110.176.17",
	"192.168.144.90": "10.110.176.23",
	"192.168.144.91": "10.110.176.14",
	"192.168.145.100": "10.110.177.19",
	"192.168.145.106": "10.110.177.23",
	"192.168.145.116": "10.110.177.31",
	"192.168.145.120": "10.110.177.28",
	"192.168.145.122": "10.110.177.15",
	"192.168.145.136": "10.110.177.12",
	"192.168.145.138": "10.110.177.27",
	"192.168.145.146": "10.110.177.26",
	"192.168.145.150": "10.110.177.11",
	"192.168.145.153": "10.110.177.13",
	"192.168.145.156": "10.110.177.4",
	"192.168.145.166": "10.110.177.18",
	"192.168.145.167": "10.110.177.17",
	"192.168.145.168": "10.110.177.22",
	"192.168.145.178": "10.110.177.32",
	"192.168.145.184": "10.110.177.16",
	"192.168.145.197": "10.110.177.30",
	"192.168.145.199": "10.110.177.3",
	"192.168.145.203": "10.110.177.29",
	"192.168.145.213": "10.110.177.24",
	"192.168.145.228": "10.110.177.2",
	"192.168.145.249": "10.110.177.25",
	"192.168.145.28": "10.110.177.8",
	"192.168.145.45": "10.110.177.21",
	"192.168.145.55": "10.110.177.1",
	"192.168.145.71": "10.110.177.9",
	"192.168.145.73": "10.110.177.10",
	"192.168.145.77": "10.110.177.20",
	"192.168.145.78": "10.110.177.14",
	"192.168.145.81": "10.110.177.7",
	"192.168.145.86": "10.110.177.6",
	"192.168.145.95": "10.110.177.5",
	"192.168.146.14": "10.110.178.2",
	"192.168.146.153": "10.110.178.7",
	"192.168.146.162": "10.110.178.12",
	"192.168.146.175": "10.110.178.1",
	"192.168.146.21": "10.110.178.8",
	"192.168.146.214": "10.110.178.15",
	"192.168.146.22": "10.110.178.13",
	"192.168.146.233": "10.110.178.6",
	"192.168.146.250": "10.110.178.10",
	"192.168.146.46": "10.110.178.9",
	"192.168.146.47": "10.110.178.3",
	"192.168.146.48": "10.110.178.16",
	"192.168.146.57": "10.110.178.11",
	"192.168.146.62": "10.110.178.5",
	"192.168.146.75": "10.110.178.14",
	"192.168.146.77": "10.110.178.4",
	"192.168.146.84": "10.110.178.17",
	"192.168.147.10": "10.110.179.7",
	"192.168.147.114": "10.110.179.12",
	"192.168.147.115": "10.110.179.15",
	"192.168.147.118": "10.110.179.3",
	"192.168.147.124": "10.110.179.9",
	"192.168.147.131": "10.110.179.29",
	"192.168.147.132": "10.110.179.4",
	"192.168.147.134": "10.110.179.24",
	"192.168.147.139": "10.110.179.16",
	"192.168.147.147": "10.110.179.6",
	"192.168.147.158": "10.110.179.28",
	"192.168.147.159": "10.110.179.1",
	"192.168.147.162": "10.110.179.14",
	"192.168.147.165": "10.110.179.20",
	"192.168.147.168": "10.110.179.17",
	"192.168.147.169": "10.110.179.13",
	"192.168.147.18": "10.110.179.22",
	"192.168.147.189": "10.110.179.2",
	"192.168.147.19": "10.110.179.11",
	"192.168.147.199": "10.110.179.23",
	"192.168.147.203": "10.110.179.27",
	"192.168.147.229": "10.110.179.25",
	"192.168.147.244": "10.110.179.3",
	"192.168.147.246": "10.110.179.21",
	"192.168.147.254": "10.110.179.19",
	"192.168.147.36": "10.110.179.18",
	"192.168.147.37": "10.110.179.5",
	"192.168.147.59": "10.110.179.10",
	"192.168.147.60": "10.110.179.8",
	"192.168.147.63": "10.110.179.111",
	"192.168.147.87": "10.110.179.26",
	"192.168.153.218": "10.110.185.2",
	"192.168.26.117": "10.68.26.38",
	"192.168.26.121": "10.68.26.33",
	"192.168.26.123": "10.68.26.47",
	"192.168.26.137": "10.68.26.11",
	"192.168.26.146": "10.68.26.42",
	"192.168.26.157": "10.68.26.2",
	"192.168.26.17": "10.68.26.29",
	"192.168.26.182": "10.68.26.41",
	"192.168.26.183": "10.68.26.43",
	"192.168.26.198": "10.68.26.6",
	"192.168.26.2": "10.68.26.26",
	"192.168.26.205": "10.68.26.31",
	"192.168.26.223": "10.68.26.55",
	"192.168.26.231": "10.68.26.36",
	"192.168.26.238": "10.68.26.69",
	"192.168.26.251": "10.68.26.14",
	"192.168.26.31": "10.68.26.46",
	"192.168.26.40": "10.68.26.39",
	"192.168.26.47": "10.68.26.57",
	"192.168.26.52": "10.68.26.32",
	"192.168.26.62": "10.68.26.8",
	"192.168.26.65": "10.68.26.25",
	"192.168.26.68": "10.68.26.35",
	"192.168.26.74": "10.68.26.4",
	"192.168.27.0": "10.68.26.27",
	"192.168.27.104": "10.68.26.53",
	"192.168.27.11": "10.68.26.5",
	"192.168.27.125": "10.68.26.44",
	"192.168.27.134": "10.68.26.9",
	"192.168.27.135": "10.68.26.45",
	"192.168.27.137": "10.68.26.52",
	"192.168.27.149": "10.68.26.49",
	"192.168.27.151": "10.68.26.28",
	"192.168.27.19": "10.68.26.48",
	"192.168.27.21": "10.68.26.13",
	"192.168.27.250": "10.68.26.23",
	"192.168.27.251": "10.68.26.51",
	"192.168.27.27": "10.68.26.50",
	"192.168.27.37": "10.68.26.24",
	"192.168.27.4": "10.68.26.37",
	"192.168.27.43": "10.68.26.7",
	"192.168.27.48": "10.68.26.12",
	"192.168.27.55": "10.68.26.56",
	"192.168.27.73": "10.68.26.1",
	"192.168.27.78": "10.68.26.54",
	"192.168.27.83": "10.68.26.3",
	"192.168.27.89": "10.68.26.10",
	"192.168.27.9": "10.68.26.34",
	"192.168.27.97": "10.68.26.40",
	"192.168.38.100": "10.68.38.101",
	"192.168.38.103": "10.68.38.62",
	"192.168.38.113": "10.68.38.36",
	"192.168.38.117": "10.68.38.52",
	"192.168.38.12": "10.68.38.23",
	"192.168.38.126": "10.68.38.61",
	"192.168.38.127": "10.68.38.35",
	"192.168.38.132": "10.68.38.56",
	"192.168.38.146": "10.68.38.67",
	"192.168.38.147": "10.68.38.28",
	"192.168.38.16": "10.68.38.64",
	"192.168.38.164": "10.68.38.1",
	"192.168.38.167": "10.68.38.16",
	"192.168.38.173": "10.68.38.65",
	"192.168.38.175": "10.68.38.103",
	"192.168.38.18": "10.68.38.5",
	"192.168.38.186": "10.68.38.57",
	"192.168.38.187": "10.68.38.11",
	"192.168.38.191": "10.68.38.29",
	"192.168.38.2": "10.68.38.21",
	"192.168.38.202": "10.68.38.30",
	"192.168.38.21": "10.68.38.7",
	"192.168.38.211": "10.68.38.69",
	"192.168.38.214": "10.68.38.20",
	"192.168.38.215": "10.68.38.8",
	"192.168.38.220": "10.68.38.41",
	"192.168.38.227": "10.68.38.102",
	"192.168.38.231": "10.68.38.13",
	"192.168.38.235": "10.68.38.19",
	"192.168.38.239": "10.68.38.68",
	"192.168.38.247": "10.68.38.6",
	"192.168.38.248": "10.68.38.71",
	"192.168.38.25": "10.68.38.3",
	"192.168.38.27": "10.68.38.22",
	"192.168.38.30": "10.68.38.40",
	"192.168.38.31": "10.68.38.4",
	"192.168.38.32": "10.68.38.17",
	"192.168.38.41": "10.68.38.63",
	"192.168.38.49": "10.68.38.66",
	"192.168.38.5": "10.68.38.70",
	"192.168.38.55": "10.68.38.39",
	"192.168.38.58": "10.68.38.34",
	"192.168.38.6": "10.68.38.14",
	"192.168.38.7": "10.68.38.25",
	"192.168.38.71": "10.68.38.12",
	"192.168.38.74": "10.68.38.15",
	"192.168.38.8": "10.68.38.58",
	"192.168.38.9": "10.68.38.2",
	"192.168.38.90": "10.68.38.51",
	"192.168.38.99": "10.68.38.37",
	"192.168.48.10": "10.68.48.8",
	"192.168.48.15": "10.68.48.18",
	"192.168.48.17": "10.68.48.17",
	"192.168.48.19": "10.68.48.14",
	"192.168.48.2": "10.68.48.4",
	"192.168.48.20": "10.68.48.10",
	"192.168.48.22": "10.68.48.1",
	"192.168.48.23": "10.68.48.7",
	"192.168.48.25": "10.68.48.9",
	"192.168.48.28": "10.68.48.6",
	"192.168.48.3": "10.68.48.3",
	"192.168.48.30": "10.68.48.2",
	"192.168.48.4": "10.68.48.5",
	"192.168.48.6": "10.68.48.251",
	"192.168.48.8": "10.68.48.252",
	"192.168.49.163": "10.68.49.26",
	"192.168.49.215": "10.68.49.27",
	"192.168.49.221": "10.68.49.11",
	"192.168.49.50": "10.68.49.13",
	"192.168.50.3": "10.68.50.4",
	"192.168.50.6": "10.68.50.3",
	"192.168.59.10": "10.68.59.3",
	"192.168.59.105": "10.68.59.35",
	"192.168.59.109": "10.68.59.18",
	"192.168.59.113": "10.68.59.13",
	"192.168.59.117": "10.68.59.26",
	"192.168.59.118": "10.68.59.22",
	"192.168.59.12": "10.68.59.4",
	"192.168.59.121": "10.68.59.33",
	"192.168.59.124": "10.68.59.15",
	"192.168.59.125": "10.68.59.12",
	"192.168.59.141": "10.68.59.39",
	"192.168.59.146": "10.68.59.32",
	"192.168.59.154": "10.68.59.16",
	"192.168.59.156": "10.68.59.7",
	"192.168.59.157": "10.68.59.14",
	"192.168.59.162": "10.68.59.43",
	"192.168.59.168": "10.68.59.41",
	"192.168.59.169": "10.68.59.11",
	"192.168.59.179": "10.68.59.36",
	"192.168.59.183": "10.68.59.31",
	"192.168.59.200": "10.68.59.1",
	"192.168.59.209": "10.68.59.24",
	"192.168.59.213": "10.68.59.10",
	"192.168.59.217": "10.68.59.45",
	"192.168.59.219": "10.68.59.5",
	"192.168.59.234": "10.68.59.8",
	"192.168.59.235": "10.68.59.28",
	"192.168.59.246": "10.68.59.44",
	"192.168.59.248": "10.68.59.19",
	"192.168.59.249": "10.68.59.27",
	"192.168.59.253": "10.68.59.2",
	"192.168.59.29": "10.68.59.42",
	"192.168.59.31": "10.68.59.25",
	"192.168.59.33": "10.68.59.21",
	"192.168.59.39": "10.68.59.9",
	"192.168.59.43": "10.68.59.29",
	"192.168.59.52": "10.68.59.40",
	"192.168.59.56": "10.68.59.38",
	"192.168.59.65": "10.68.59.6",
	"192.168.59.70": "10.68.59.23",
	"192.168.59.72": "10.68.59.34",
	"192.168.59.77": "10.68.59.30",
	"192.168.59.79": "10.68.59.17",
	"192.168.59.82": "10.68.59.20",
	"192.168.59.85": "10.68.59.37",
	"192.168.6.10": "10.68.6.38",
	"192.168.6.101": "10.68.51.24",
	"192.168.6.102": "10.68.6.151",
	"192.168.6.103": "10.68.6.13",
	"192.168.6.104": "10.68.6.233",
	"192.168.6.105": "10.68.6.171",
	"192.168.6.108": "10.68.6.31",
	"192.168.6.111": "10.68.6.142",
	"192.168.6.113": "10.68.6.172",
	"192.168.6.114": "10.68.6.191",
	"192.168.6.115": "10.68.6.234",
	"192.168.6.118": "10.68.6.137",
	"192.168.6.119": "10.68.6.236",
	"192.168.6.120": "10.68.6.9",
	"192.168.6.121": "10.68.6.159",
	"192.168.6.125": "10.68.6.203",
	"192.168.6.126": "10.68.6.214",
	"192.168.6.128": "10.68.6.145",
	"192.168.6.130": "10.68.6.175",
	"192.168.6.131": "10.68.6.100",
	"192.168.6.132": "10.68.6.222",
	"192.168.6.133": "10.68.51.21",
	"192.168.6.136": "10.68.6.17",
	"192.168.6.141": "10.68.6.208",
	"192.168.6.144": "10.68.6.196",
	"192.168.6.146": "10.68.6.221",
	"192.168.6.147": "10.68.6.47",
	"192.168.6.149": "10.68.6.35",
	"192.168.6.150": "10.68.6.23",
	"192.168.6.151": "10.68.6.25",
	"192.168.6.154": "10.68.6.40",
	"192.168.6.155": "10.68.6.205",
	"192.168.6.158": "10.68.6.12",
	"192.168.6.160": "10.68.6.65",
	"192.168.6.161": "10.68.51.36",
	"192.168.6.163": "10.68.6.143",
	"192.168.6.164": "10.68.6.43",
	"192.168.6.165": "10.68.6.194",
	"192.168.6.167": "10.68.51.30",
	"192.168.6.169": "10.68.6.15",
	"192.168.6.173": "10.68.6.29",
	"192.168.6.175": "10.68.6.193",
	"192.168.6.176": "10.68.6.32",
	"192.168.6.177": "10.68.51.35",
	"192.168.6.18": "10.68.6.96",
	"192.168.6.180": "10.68.6.140",
	"192.168.6.182": "10.68.6.149",
	"192.168.6.183": "10.68.6.7",
	"192.168.6.184": "10.68.6.209",
	"192.168.6.186": "10.68.6.27",
	"192.168.6.19": "10.68.6.33",
	"192.168.6.192": "10.68.6.153",
	"192.168.6.196": "10.68.6.53",
	"192.168.6.197": "10.68.51.32",
	"192.168.6.198": "10.68.6.199",
	"192.168.6.199": "10.68.6.224",
	"192.168.6.2": "10.68.6.158",
	"192.168.6.206": "10.68.6.148",
	"192.168.6.207": "10.68.6.241",
	"192.168.6.208": "10.68.6.202",
	"192.168.6.209": "10.68.51.25",
	"192.168.6.210": "10.68.6.5",
	"192.168.6.214": "10.68.51.12",
	"192.168.6.215": "10.68.6.235",
	"192.168.6.217": "10.68.6.147",
	"192.168.6.218": "10.68.6.239",
	"192.168.6.219": "10.68.6.201",
	"192.168.6.22": "10.68.6.36",
	"192.168.6.221": "10.68.6.41",
	"192.168.6.223": "10.68.6.141",
	"192.168.6.224": "10.68.6.154",
	"192.168.6.225": "10.68.6.14",
	"192.168.6.226": "10.68.6.30",
	"192.168.6.227": "10.68.6.174",
	"192.168.6.230": "10.68.6.8",
	"192.168.6.231": "10.68.6.10",
	"192.168.6.232": "10.68.6.195",
	"192.168.6.236": "10.68.6.186",
	"192.168.6.239": "10.68.6.231",
	"192.168.6.242": "10.68.6.197",
	"192.168.6.244": "10.68.6.226",
	"192.168.6.246": "10.68.6.144",
	"192.168.6.247": "10.68.6.99",
	"192.168.6.248": "10.68.6.156",
	"192.168.6.250": "10.68.6.28",
	"192.168.6.252": "10.68.6.219",
	"192.168.6.26": "10.68.51.10",
	"192.168.6.27": "10.68.6.26",
	"192.168.6.28": "10.68.6.204",
	"192.168.6.29": "10.68.6.190",
	"192.168.6.30": "10.68.6.218",
	"192.168.6.31": "10.68.6.216",
	"192.168.6.32": "10.68.6.206",
	"192.168.6.34": "10.68.51.20",
	"192.168.6.35": "10.68.51.33",
	"192.168.6.36": "10.68.6.230",
	"192.168.6.4": "10.68.6.200",
	"192.168.6.44": "10.68.51.26",
	"192.168.6.45": "10.68.6.42",
	"192.168.6.46": "10.68.6.16",
	"192.168.6.48": "10.68.144.34",
	"192.168.6.49": "10.68.6.39",
	"192.168.6.5": "10.68.6.240",
	"192.168.6.51": "10.68.6.150",
	"192.168.6.54": "10.68.6.238",
	"192.168.6.55": "10.68.6.34",
	"192.168.6.57": "10.68.6.187",
	"192.168.6.58": "10.68.6.48",
	"192.168.6.63": "10.68.6.207",
	"192.168.6.66": "10.68.6.232",
	"192.168.6.69": "10.68.6.217",
	"192.168.6.70": "10.68.51.23",
	"192.168.6.71": "10.68.51.13",
	"192.168.6.72": "10.68.51.34",
	"192.168.6.73": "10.68.6.152",
	"192.168.6.76": "10.68.6.223",
	"192.168.6.77": "10.68.6.192",
	"192.168.6.78": "10.68.6.11",
	"192.168.6.80": "10.68.6.198",
	"192.168.6.81": "10.68.6.37",
	"192.168.6.88": "10.68.6.237",
	"192.168.6.89": "10.68.51.31",
	"192.168.6.91": "10.68.6.225",
	"192.168.6.93": "10.68.6.184",
	"192.168.6.95": "10.68.6.146",
	"192.168.6.96": "10.68.6.6",
	"192.168.6.98": "10.68.6.220",
	"192.168.62.110": "10.68.62.122",
	"192.168.62.111": "10.68.62.107",
	"192.168.62.114": "10.68.62.101",
	"192.168.62.127": "10.68.62.128",
	"192.168.62.132": "10.68.62.127",
	"192.168.62.142": "10.68.64.106",
	"192.168.62.145": "10.68.62.121",
	"192.168.62.146": "10.68.64.103",
	"192.168.62.147": "10.68.62.133",
	"192.168.62.150": "10.68.62.125",
	"192.168.62.159": "10.68.62.129",
	"192.168.62.160": "10.68.64.107",
	"192.168.62.165": "10.68.62.140",
	"192.168.62.167": "10.68.62.139",
	"192.168.62.168": "10.68.62.135",
	"192.168.62.171": "10.68.64.4",
	"192.168.62.179": "10.68.62.120",
	"192.168.62.180": "10.68.62.3",
	"192.168.62.182": "10.68.64.105",
	"192.168.62.183": "10.68.62.130",
	"192.168.62.189": "10.68.62.109",
	"192.168.62.198": "10.68.64.102",
	"192.168.62.199": "10.68.62.110",
	"192.168.62.2": "10.68.62.102",
	"192.168.62.20": "10.68.62.124",
	"192.168.62.200": "10.68.62.252",
	"192.168.62.202": "10.68.62.126",
	"192.168.62.205": "10.68.62.137",
	"192.168.62.207": "10.68.62.136",
	"192.168.62.208": "10.68.64.101",
	"192.168.62.219": "10.68.62.103",
	"192.168.62.222": "10.68.62.104",
	"192.168.62.226": "10.68.62.134",
	"192.168.62.23": "10.68.62.123",
	"192.168.62.231": "10.68.62.138",
	"192.168.62.236": "10.68.62.131",
	"192.168.62.249": "10.68.62.132",
	"192.168.62.250": "10.68.62.108",
	"192.168.62.29": "10.68.62.2",
	"192.168.62.32": "10.68.62.105",
	"192.168.62.33": "10.68.62.9",
	"192.168.62.43": "10.68.64.110",
	"192.168.62.51": "10.68.62.106",
	"192.168.62.54": "10.68.62.100",
	"192.168.62.61": "10.68.62.10",
	"192.168.62.69": "10.68.62.1",
	"192.168.62.72": "10.68.62.251",
	"192.168.62.85": "10.68.64.104",
	"192.168.62.86": "10.68.62.111",
	"192.168.62.95": "10.68.64.108",
	"192.168.64.10": "10.68.64.163",
	"192.168.64.100": "10.68.64.97",
	"192.168.64.102": "10.68.64.118",
	"192.168.64.104": "10.68.64.45",
	"192.168.64.110": "10.68.63.6",
	"192.168.64.114": "10.68.64.164",
	"192.168.64.117": "10.68.63.4",
	"192.168.64.119": "10.68.64.147",
	"192.168.64.12": "10.68.66.4",
	"192.168.64.121": "10.68.64.54",
	"192.168.64.123": "10.68.64.38",
	"192.168.64.124": "10.68.63.9",
	"192.168.64.128": "10.68.64.37",
	"192.168.64.129": "10.68.63.13",
	"192.168.64.13": "10.68.64.31",
	"192.168.64.130": "10.68.64.53",
	"192.168.64.131": "10.68.64.137",
	"192.168.64.132": "10.68.64.146",
	"192.168.64.135": "10.68.64.86",
	"192.168.64.136": "10.68.66.2",
	"192.168.64.138": "10.68.64.120",
	"192.168.64.139": "10.68.64.51",
	"192.168.64.14": "10.68.64.133",
	"192.168.64.141": "10.68.64.141",
	"192.168.64.143": "10.68.64.60",
	"192.168.64.145": "10.68.66.3",
	"192.168.64.146": "10.68.64.131",
	"192.168.64.149": "10.68.64.41",
	"192.168.64.150": "10.68.64.73",
	"192.168.64.151": "10.68.64.50",
	"192.168.64.152": "10.68.64.79",
	"192.168.64.154": "10.68.64.116",
	"192.168.64.155": "10.68.64.121",
	"192.168.64.156": "10.68.64.153",
	"192.168.64.157": "10.68.64.46",
	"192.168.64.158": "10.68.63.8",
	"192.168.64.159": "10.68.64.127",
	"192.168.64.16": "10.68.64.99",
	"192.168.64.160": "10.68.64.119",
	"192.168.64.162": "10.68.64.87",
	"192.168.64.163": "10.68.64.166",
	"192.168.64.165": "10.68.64.100",
	"192.168.64.167": "10.68.64.145",
	"192.168.64.168": "10.68.64.36",
	"192.168.64.169": "10.68.64.157",
	"192.168.64.171": "10.68.63.7",
	"192.168.64.175": "10.68.64.159",
	"192.168.64.176": "10.68.64.20",
	"192.168.64.177": "10.68.64.56",
	"192.168.64.178": "10.68.64.150",
	"192.168.64.179": "10.68.66.5",
	"192.168.64.18": "10.68.64.134",
	"192.168.64.182": "10.68.64.143",
	"192.168.64.184": "10.68.64.156",
	"192.168.64.187": "10.68.64.109",
	"192.168.64.188": "10.68.64.55",
	"192.168.64.189": "10.68.64.162",
	"192.168.64.19": "10.68.63.11",
	"192.168.64.191": "10.68.64.200",
	"192.168.64.192": "10.68.64.152",
	"192.168.64.196": "10.68.64.161",
	"192.168.64.197": "10.68.64.32",
	"192.168.64.198": "10.68.64.138",
	"192.168.64.201": "10.68.64.135",
	"192.168.64.202": "10.68.64.95",
	"192.168.64.203": "10.68.64.117",
	"192.168.64.204": "10.68.63.10",
	"192.168.64.206": "10.68.64.65",
	"192.168.64.207": "10.68.64.96",
	"192.168.64.208": "10.68.64.21",
	"192.168.64.209": "10.68.64.158",
	"192.168.64.21": "10.68.64.148",
	"192.168.64.211": "10.68.63.14",
	"192.168.64.212": "10.68.64.58",
	"192.168.64.214": "10.68.64.24",
	"192.168.64.215": "10.68.64.57",
	"192.168.64.217": "10.68.64.83",
	"192.168.64.218": "10.68.64.35",
	"192.168.64.22": "10.68.63.5",
	"192.168.64.221": "10.68.64.69",
	"192.168.64.223": "10.68.64.167",
	"192.168.64.227": "10.68.64.22",
	"192.168.64.228": "10.68.64.84",
	"192.168.64.229": "10.68.64.88",
	"192.168.64.231": "10.68.64.40",
	"192.168.64.233": "10.68.64.125",
	"192.168.64.234": "10.68.64.49",
	"192.168.64.235": "10.68.64.132",
	"192.168.64.238": "10.68.64.76",
	"192.168.64.24": "10.68.64.89",
	"192.168.64.240": "10.68.63.15",
	"192.168.64.241": "10.68.64.93",
	"192.168.64.242": "10.68.64.77",
	"192.168.64.245": "10.68.64.33",
	"192.168.64.246": "10.68.64.44",
	"192.168.64.247": "10.68.64.34",
	"192.168.64.249": "10.68.64.66",
	"192.168.64.251": "10.68.64.63",
	"192.168.64.254": "10.68.64.92",
	"192.168.64.26": "10.68.64.149",
	"192.168.64.27": "10.68.64.23",
	"192.168.64.28": "10.68.64.112",
	"192.168.64.29": "10.68.64.27",
	"192.168.64.30": "10.68.64.59",
	"192.168.64.32": "10.68.64.43",
	"192.168.64.33": "10.68.64.82",
	"192.168.64.35": "10.68.64.67",
	"192.168.64.36": "10.68.64.113",
	"192.168.64.38": "10.68.64.124",
	"192.168.64.39": "10.68.64.151",
	"192.168.64.4": "10.68.63.1",
	"192.168.64.40": "10.68.64.139",
	"192.168.64.43": "10.68.64.72",
	"192.168.64.44": "10.68.64.68",
	"192.168.64.45": "10.68.64.91",
	"192.168.64.49": "10.68.64.25",
	"192.168.64.51": "10.68.63.12",
	"192.168.64.53": "10.68.64.52",
	"192.168.64.56": "10.68.64.78",
	"192.168.64.58": "10.68.64.165",
	"192.168.64.59": "10.68.64.140",
	"192.168.64.6": "10.68.64.47",
	"192.168.64.60": "10.68.64.155",
	"192.168.64.62": "10.68.64.94",
	"192.168.64.63": "10.68.64.28",
	"192.168.64.64": "10.68.64.26",
	"192.168.64.67": "10.68.64.142",
	"192.168.64.70": "10.68.63.2",
	"192.168.64.71": "10.68.64.42",
	"192.168.64.72": "10.68.64.115",
	"192.168.64.75": "10.68.64.85",
	"192.168.64.76": "10.68.64.81",
	"192.168.64.77": "10.68.64.39",
	"192.168.64.78": "10.68.64.98",
	"192.168.64.83": "10.68.64.48",
	"192.168.64.85": "10.68.64.154",
	"192.168.64.86": "10.68.64.80",
	"192.168.64.87": "10.68.64.123",
	"192.168.64.88": "10.68.64.90",
	"192.168.64.89": "10.68.64.30",
	"192.168.64.9": "10.68.64.75",
	"192.168.64.91": "10.68.64.122",
	"192.168.64.92": "10.68.64.144",
	"192.168.64.93": "10.68.64.29",
	"192.168.64.95": "10.68.64.136",
	"192.168.64.96": "10.68.64.62",
	"192.168.64.97": "10.68.66.1",
	"192.168.64.98": "10.68.64.114",
	"192.168.64.99": "10.68.64.64",
	"192.168.65.102": "10.68.65.52",
	"192.168.65.104": "10.68.65.27",
	"192.168.65.105": "10.68.65.19",
	"192.168.65.106": "10.68.65.44",
	"192.168.65.108": "10.68.65.22",
	"192.168.65.109": "10.68.65.73",
	"192.168.65.110": "10.68.65.54",
	"192.168.65.111": "10.68.65.38",
	"192.168.65.114": "10.68.65.60",
	"192.168.65.116": "10.68.65.21",
	"192.168.65.117": "10.68.65.30",
	"192.168.65.121": "10.68.65.46",
	"192.168.65.126": "10.68.65.53",
	"192.168.65.131": "10.68.65.33",
	"192.168.65.138": "10.68.65.13",
	"192.168.65.139": "10.68.65.56",
	"192.168.65.14": "10.68.65.63",
	"192.168.65.140": "10.68.65.24",
	"192.168.65.141": "10.68.65.35",
	"192.168.65.144": "10.68.65.5",
	"192.168.65.151": "10.68.65.64",
	"192.168.65.156": "10.68.65.29",
	"192.168.65.157": "10.68.65.7",
	"192.168.65.162": "10.68.65.32",
	"192.168.65.163": "10.68.65.68",
	"192.168.65.165": "10.68.65.26",
	"192.168.65.175": "10.68.65.16",
	"192.168.65.177": "10.68.65.39",
	"192.168.65.182": "10.68.65.47",
	"192.168.65.20": "10.68.65.18",
	"192.168.65.201": "10.68.65.48",
	"192.168.65.206": "10.68.65.69",
	"192.168.65.213": "10.68.65.65",
	"192.168.65.216": "10.68.65.62",
	"192.168.65.22": "10.68.65.9",
	"192.168.65.220": "10.68.65.57",
	"192.168.65.224": "10.68.65.17",
	"192.168.65.227": "10.68.65.42",
	"192.168.65.23": "10.68.65.50",
	"192.168.65.230": "10.68.65.51",
	"192.168.65.231": "10.68.65.25",
	"192.168.65.234": "10.68.65.34",
	"192.168.65.237": "10.68.65.55",
	"192.168.65.238": "10.68.65.8",
	"192.168.65.239": "10.68.65.15",
	"192.168.65.248": "10.68.65.72",
	"192.168.65.29": "10.68.65.49",
	"192.168.65.3": "10.68.65.66",
	"192.168.65.48": "10.68.65.28",
	"192.168.65.54": "10.68.65.10",
	"192.168.65.66": "10.68.65.59",
	"192.168.65.7": "10.68.65.23",
	"192.168.65.76": "10.68.65.67",
	"192.168.65.78": "10.68.65.70",
	"192.168.65.8": "10.68.65.31",
	"192.168.65.84": "10.68.65.58",
	"192.168.65.87": "10.68.65.6",
	"192.168.65.88": "10.68.65.11",
	"192.168.65.89": "10.68.65.71",
	"192.168.65.9": "10.68.65.14",
	"192.168.65.93": "10.68.65.45",
	"192.168.65.95": "10.68.65.12",
	"192.168.65.97": "10.68.65.61",
	"192.168.65.98": "10.68.65.43",
	"192.168.68.107": "10.68.68.198",
	"192.168.68.124": "10.68.68.15",
	"192.168.68.134": "10.68.68.12",
	"192.168.68.168": "10.68.68.18",
	"192.168.68.172": "10.68.68.8",
	"192.168.68.188": "10.68.68.6",
	"192.168.68.193": "10.68.68.10",
	"192.168.68.201": "10.68.68.7",
	"192.168.68.215": "10.68.68.5",
	"192.168.68.221": "10.68.68.3",
	"192.168.68.231": "10.68.68.14",
	"192.168.68.238": "10.68.68.1",
	"192.168.68.244": "10.68.68.11",
	"192.168.68.254": "10.68.68.4",
	"192.168.68.26": "10.68.68.2",
	"192.168.68.44": "10.68.68.16",
	"192.168.68.49": "10.68.68.13",
	"192.168.68.52": "10.68.68.9",
	"192.168.68.70": "10.68.68.17",
	"192.168.7.107": "10.68.7.2",
	"192.168.7.155": "10.68.7.3",
	"192.168.7.253": "10.68.7.1",
	"192.168.7.36": "10.68.7.4",
	"192.168.78.180": "10.68.78.2",
	"192.168.78.197": "10.68.78.5",
	"192.168.78.226": "10.68.78.3",
	"192.168.78.44": "10.68.78.4",
	"192.168.78.68": "10.68.78.1",
	"192.168.79.111": "10.68.79.5",
	"192.168.79.112": "10.68.79.13",
	"192.168.79.136": "10.68.79.1",
	"192.168.79.15": "10.68.79.8",
	"192.168.79.166": "10.68.79.2",
	"192.168.79.171": "10.68.79.11",
	"192.168.79.221": "10.68.79.9",
	"192.168.79.233": "10.68.79.10",
	"192.168.79.246": "10.68.79.4",
	"192.168.79.250": "10.68.79.6",
	"192.168.79.53": "10.68.79.12",
	"192.168.79.65": "10.68.79.14",
	"192.168.79.73": "10.68.79.7",
	"192.168.79.94": "10.68.79.3",
	"192.168.8.113": "10.68.8.11",
	"192.168.8.146": "10.68.8.13",
	"192.168.8.18": "10.68.8.5",
	"192.168.8.192": "10.68.8.7",
	"192.168.8.222": "10.68.8.4",
	"192.168.8.224": "10.68.8.12",
	"192.168.8.230": "10.68.8.10",
	"192.168.8.62": "10.68.8.6",
	"192.168.8.70": "10.68.8.8",
	"192.168.80.12": "10.68.80.5",
	"192.168.80.125": "10.68.80.13",
	"192.168.80.133": "10.68.80.12",
	"192.168.80.156": "10.68.80.15",
	"192.168.80.179": "10.68.80.11",
	"192.168.80.180": "10.68.80.10",
	"192.168.80.191": "10.68.80.2",
	"192.168.80.2": "10.68.80.9",
	"192.168.80.218": "10.68.80.1",
	"192.168.80.49": "10.68.80.8",
	"192.168.80.52": "10.68.80.4",
	"192.168.80.62": "10.68.80.6",
	"192.168.80.75": "10.68.80.3",
	"192.168.80.95": "10.68.80.7",
	"192.168.81.13": "10.68.81.17",
	"192.168.81.158": "10.68.81.2",
	"192.168.81.165": "10.68.81.19",
	"192.168.81.185": "10.68.81.12",
	"192.168.81.192": "10.68.81.13",
	"192.168.81.194": "10.68.81.10",
	"192.168.81.206": "10.68.81.20",
	"192.168.81.216": "10.68.81.3",
	"192.168.81.238": "10.68.81.4",
	"192.168.81.250": "10.68.81.14",
	"192.168.81.40": "10.68.81.11",
	"192.168.81.44": "10.68.81.9",
	"192.168.81.45": "10.68.81.15",
	"192.168.81.64": "10.68.81.18",
	"192.168.81.7": "10.68.81.8",
	"192.168.81.71": "10.68.81.16",
	"192.168.81.95": "10.68.81.1",
	"192.168.9.114": "10.68.9.14",
	"192.168.9.115": "10.68.10.1",
	"192.168.9.119": "172.25.12.243",
	"192.168.9.12": "10.68.9.13",
	"192.168.9.141": "172.25.9.236",
	"192.168.9.144": "10.68.9.1",
	"192.168.9.151": "10.68.10.2",
	"192.168.9.152": "10.68.9.4",
	"192.168.9.157": "10.68.9.5",
	"192.168.9.17": "172.25.9.228",
	"192.168.9.171": "172.25.9.229",
	"192.168.9.183": "172.25.9.17",
	"192.168.9.195": "172.25.9.227",
	"192.168.9.21": "172.25.9.237",
	"192.168.9.215": "172.25.9.28",
	"192.168.9.216": "172.25.12.244",
	"192.168.9.228": "172.25.9.15",
	"192.168.9.236": "172.25.9.234",
	"192.168.9.239": "172.25.9.42",
	"192.168.9.24": "10.68.10.3",
	"192.168.9.241": "172.25.12.241",
	"192.168.9.243": "172.25.9.232",
	"192.168.9.250": "10.68.9.7",
	"192.168.9.29": "10.68.9.15",
	"192.168.9.3": "10.68.9.6",
	"192.168.9.31": "172.25.9.41",
	"192.168.9.32": "172.25.12.245",
	"192.168.9.41": "172.25.12.242",
	"192.168.9.7": "172.25.9.235",
	"192.168.9.70": "172.25.9.16",
	"192.168.9.80": "10.68.9.12",
	"192.168.9.90": "10.68.9.2",
}

// referenceEIPToIP 弹性 EIP 到 物理内网 IP 对照表
var referenceEIPToIP = map[string]string{
	"10.110.160.10": "192.168.128.249",
	"10.110.160.11": "192.168.128.182",
	"10.110.160.12": "192.168.128.112",
	"10.110.160.13": "192.168.128.164",
	"10.110.160.131": "192.168.132.195",
	"10.110.160.14": "192.168.128.146",
	"10.110.160.15": "192.168.128.196",
	"10.110.160.16": "192.168.128.149",
	"10.110.160.2": "192.168.128.57",
	"10.110.160.25": "192.168.0.241",
	"10.110.160.3": "192.168.128.46",
	"10.110.160.4": "192.168.128.60",
	"10.110.160.5": "192.168.128.169",
	"10.110.160.6": "192.168.128.154",
	"10.110.160.7": "192.168.128.176",
	"10.110.160.8": "192.168.128.148",
	"10.110.160.9": "192.168.128.65",
	"10.110.160.97": "192.168.132.41",
	"10.110.161.1": "192.168.129.36",
	"10.110.161.10": "192.168.129.145",
	"10.110.161.100": "192.168.129.140",
	"10.110.161.102": "192.168.129.151",
	"10.110.161.103": "192.168.129.99",
	"10.110.161.104": "192.168.129.136",
	"10.110.161.105": "192.168.129.81",
	"10.110.161.11": "192.168.129.193",
	"10.110.161.12": "192.168.129.222",
	"10.110.161.13": "192.168.129.174",
	"10.110.161.14": "192.168.129.248",
	"10.110.161.15": "192.168.129.216",
	"10.110.161.16": "192.168.129.254",
	"10.110.161.17": "192.168.129.117",
	"10.110.161.18": "192.168.129.137",
	"10.110.161.19": "192.168.129.144",
	"10.110.161.2": "192.168.129.251",
	"10.110.161.20": "192.168.129.242",
	"10.110.161.21": "192.168.129.27",
	"10.110.161.22": "192.168.129.189",
	"10.110.161.23": "192.168.129.170",
	"10.110.161.24": "192.168.129.192",
	"10.110.161.25": "192.168.129.116",
	"10.110.161.26": "192.168.129.160",
	"10.110.161.27": "192.168.129.62",
	"10.110.161.28": "192.168.129.88",
	"10.110.161.29": "192.168.129.241",
	"10.110.161.3": "192.168.129.146",
	"10.110.161.30": "192.168.129.178",
	"10.110.161.31": "192.168.129.49",
	"10.110.161.32": "192.168.129.84",
	"10.110.161.33": "192.168.129.143",
	"10.110.161.34": "192.168.129.131",
	"10.110.161.35": "192.168.129.91",
	"10.110.161.36": "192.168.129.48",
	"10.110.161.37": "192.168.129.53",
	"10.110.161.38": "192.168.129.239",
	"10.110.161.39": "192.168.129.74",
	"10.110.161.4": "192.168.129.179",
	"10.110.161.40": "192.168.129.56",
	"10.110.161.41": "192.168.129.113",
	"10.110.161.42": "192.168.129.147",
	"10.110.161.43": "192.168.129.205",
	"10.110.161.44": "192.168.129.33",
	"10.110.161.5": "192.168.129.197",
	"10.110.161.6": "192.168.129.95",
	"10.110.161.61": "192.168.129.59",
	"10.110.161.62": "192.168.129.57",
	"10.110.161.63": "192.168.129.83",
	"10.110.161.64": "192.168.129.114",
	"10.110.161.65": "192.168.129.215",
	"10.110.161.66": "192.168.129.194",
	"10.110.161.67": "192.168.129.129",
	"10.110.161.68": "192.168.129.253",
	"10.110.161.69": "192.168.129.54",
	"10.110.161.7": "192.168.129.20",
	"10.110.161.70": "192.168.129.217",
	"10.110.161.71": "192.168.129.121",
	"10.110.161.72": "192.168.129.225",
	"10.110.161.73": "192.168.129.132",
	"10.110.161.74": "192.168.129.50",
	"10.110.161.75": "192.168.129.232",
	"10.110.161.76": "192.168.129.31",
	"10.110.161.77": "192.168.129.110",
	"10.110.161.78": "192.168.129.180",
	"10.110.161.79": "192.168.129.149",
	"10.110.161.8": "192.168.129.34",
	"10.110.161.80": "192.168.129.100",
	"10.110.161.81": "192.168.129.6",
	"10.110.161.82": "192.168.129.23",
	"10.110.161.83": "192.168.129.246",
	"10.110.161.84": "192.168.129.45",
	"10.110.161.85": "192.168.129.252",
	"10.110.161.86": "192.168.129.175",
	"10.110.161.87": "192.168.129.87",
	"10.110.161.89": "192.168.129.19",
	"10.110.161.9": "192.168.129.67",
	"10.110.161.90": "192.168.129.249",
	"10.110.161.91": "192.168.129.236",
	"10.110.161.92": "192.168.129.190",
	"10.110.161.93": "192.168.129.70",
	"10.110.161.94": "192.168.129.2",
	"10.110.161.95": "192.168.129.15",
	"10.110.161.97": "192.168.129.198",
	"10.110.161.99": "192.168.129.16",
	"10.110.162.1": "192.168.130.51",
	"10.110.162.10": "192.168.130.161",
	"10.110.162.11": "192.168.130.45",
	"10.110.162.12": "192.168.130.124",
	"10.110.162.13": "192.168.130.152",
	"10.110.162.14": "192.168.130.20",
	"10.110.162.15": "192.168.130.109",
	"10.110.162.16": "192.168.130.230",
	"10.110.162.17": "192.168.130.201",
	"10.110.162.18": "192.168.130.120",
	"10.110.162.19": "192.168.130.112",
	"10.110.162.2": "192.168.130.236",
	"10.110.162.20": "192.168.130.6",
	"10.110.162.21": "192.168.130.4",
	"10.110.162.22": "192.168.130.168",
	"10.110.162.23": "192.168.130.127",
	"10.110.162.24": "192.168.130.232",
	"10.110.162.25": "192.168.130.144",
	"10.110.162.26": "192.168.130.153",
	"10.110.162.27": "192.168.130.36",
	"10.110.162.28": "192.168.130.26",
	"10.110.162.29": "192.168.130.140",
	"10.110.162.3": "192.168.130.17",
	"10.110.162.30": "192.168.130.181",
	"10.110.162.31": "192.168.130.155",
	"10.110.162.32": "192.168.130.225",
	"10.110.162.33": "192.168.130.194",
	"10.110.162.34": "192.168.130.143",
	"10.110.162.35": "192.168.130.23",
	"10.110.162.36": "192.168.130.132",
	"10.110.162.4": "192.168.130.61",
	"10.110.162.5": "192.168.130.174",
	"10.110.162.6": "192.168.130.70",
	"10.110.162.7": "192.168.130.129",
	"10.110.162.8": "192.168.130.84",
	"10.110.162.9": "192.168.130.59",
	"10.110.163.1": "192.168.131.108",
	"10.110.163.10": "192.168.131.31",
	"10.110.163.11": "192.168.131.82",
	"10.110.163.12": "192.168.131.184",
	"10.110.163.13": "192.168.131.195",
	"10.110.163.14": "192.168.131.89",
	"10.110.163.15": "192.168.131.48",
	"10.110.163.16": "192.168.131.183",
	"10.110.163.17": "192.168.131.115",
	"10.110.163.18": "192.168.131.6",
	"10.110.163.19": "192.168.131.4",
	"10.110.163.2": "192.168.131.168",
	"10.110.163.20": "192.168.131.238",
	"10.110.163.21": "192.168.131.219",
	"10.110.163.22": "192.168.131.26",
	"10.110.163.23": "192.168.131.201",
	"10.110.163.24": "192.168.131.3",
	"10.110.163.3": "192.168.131.9",
	"10.110.163.4": "192.168.131.24",
	"10.110.163.5": "192.168.131.90",
	"10.110.163.6": "192.168.131.13",
	"10.110.163.7": "192.168.131.11",
	"10.110.163.8": "192.168.131.156",
	"10.110.163.9": "192.168.131.47",
	"10.110.164.1": "192.168.132.216",
	"10.110.164.10": "192.168.132.200",
	"10.110.164.11": "192.168.132.49",
	"10.110.164.12": "192.168.132.225",
	"10.110.164.13": "192.168.132.81",
	"10.110.164.14": "192.168.132.235",
	"10.110.164.15": "192.168.132.146",
	"10.110.164.16": "192.168.132.118",
	"10.110.164.17": "192.168.132.10",
	"10.110.164.18": "192.168.132.12",
	"10.110.164.19": "192.168.132.35",
	"10.110.164.2": "192.168.132.174",
	"10.110.164.20": "192.168.132.185",
	"10.110.164.200": "192.168.132.64",
	"10.110.164.201": "192.168.132.160",
	"10.110.164.202": "192.168.132.33",
	"10.110.164.203": "192.168.132.98",
	"10.110.164.204": "192.168.132.84",
	"10.110.164.205": "192.168.132.194",
	"10.110.164.206": "192.168.132.186",
	"10.110.164.207": "192.168.132.100",
	"10.110.164.208": "192.168.132.229",
	"10.110.164.21": "192.168.132.180",
	"10.110.164.210": "192.168.132.5",
	"10.110.164.22": "192.168.132.17",
	"10.110.164.23": "192.168.132.14",
	"10.110.164.24": "192.168.132.246",
	"10.110.164.25": "192.168.132.152",
	"10.110.164.26": "192.168.132.108",
	"10.110.164.27": "192.168.132.222",
	"10.110.164.28": "192.168.132.183",
	"10.110.164.29": "192.168.132.93",
	"10.110.164.3": "192.168.132.19",
	"10.110.164.30": "192.168.132.74",
	"10.110.164.31": "192.168.132.241",
	"10.110.164.32": "192.168.132.189",
	"10.110.164.33": "192.168.132.131",
	"10.110.164.34": "192.168.132.155",
	"10.110.164.35": "192.168.132.220",
	"10.110.164.36": "192.168.132.166",
	"10.110.164.37": "192.168.132.116",
	"10.110.164.38": "192.168.132.113",
	"10.110.164.39": "192.168.132.86",
	"10.110.164.4": "192.168.132.91",
	"10.110.164.40": "192.168.132.144",
	"10.110.164.44": "192.168.132.83",
	"10.110.164.45": "192.168.132.169",
	"10.110.164.46": "192.168.132.209",
	"10.110.164.47": "192.168.132.145",
	"10.110.164.48": "192.168.132.114",
	"10.110.164.49": "192.168.132.210",
	"10.110.164.5": "192.168.132.206",
	"10.110.164.50": "192.168.132.162",
	"10.110.164.51": "192.168.132.234",
	"10.110.164.52": "192.168.132.53",
	"10.110.164.53": "192.168.132.51",
	"10.110.164.54": "192.168.132.127",
	"10.110.164.55": "192.168.132.156",
	"10.110.164.56": "192.168.132.228",
	"10.110.164.57": "192.168.132.79",
	"10.110.164.58": "192.168.132.123",
	"10.110.164.59": "192.168.132.15",
	"10.110.164.6": "192.168.132.29",
	"10.110.164.60": "192.168.132.172",
	"10.110.164.61": "192.168.132.106",
	"10.110.164.62": "192.168.132.226",
	"10.110.164.63": "192.168.132.126",
	"10.110.164.64": "192.168.132.96",
	"10.110.164.65": "192.168.132.251",
	"10.110.164.66": "192.168.132.147",
	"10.110.164.67": "192.168.132.248",
	"10.110.164.68": "192.168.132.112",
	"10.110.164.69": "192.168.132.8",
	"10.110.164.7": "192.168.132.182",
	"10.110.164.70": "192.168.132.34",
	"10.110.164.71": "192.168.132.177",
	"10.110.164.72": "192.168.132.207",
	"10.110.164.73": "192.168.132.111",
	"10.110.164.74": "192.168.132.4",
	"10.110.164.75": "192.168.132.243",
	"10.110.164.76": "192.168.132.6",
	"10.110.164.77": "192.168.132.238",
	"10.110.164.78": "192.168.132.54",
	"10.110.164.79": "192.168.132.23",
	"10.110.164.8": "192.168.132.89",
	"10.110.164.80": "192.168.132.82",
	"10.110.164.81": "192.168.132.72",
	"10.110.164.82": "192.168.132.165",
	"10.110.164.83": "192.168.132.52",
	"10.110.164.84": "192.168.132.50",
	"10.110.164.85": "192.168.132.56",
	"10.110.164.86": "192.168.132.221",
	"10.110.164.87": "192.168.132.171",
	"10.110.164.88": "192.168.132.240",
	"10.110.164.89": "192.168.132.107",
	"10.110.164.9": "192.168.132.237",
	"10.110.164.90": "192.168.132.135",
	"10.110.164.91": "192.168.132.196",
	"10.110.164.92": "192.168.132.214",
	"10.110.164.93": "192.168.132.99",
	"10.110.164.94": "192.168.132.69",
	"10.110.164.95": "192.168.132.150",
	"10.110.164.96": "192.168.132.161",
	"10.110.164.97": "192.168.132.36",
	"10.110.164.98": "192.168.132.167",
	"10.110.164.99": "192.168.132.85",
	"10.110.166.1": "192.168.134.20",
	"10.110.166.2": "192.168.134.4",
	"10.110.166.3": "192.168.134.14",
	"10.110.166.4": "192.168.134.27",
	"10.110.174.2": "192.168.142.6",
	"10.110.174.3": "192.168.142.12",
	"10.110.174.4": "192.168.142.3",
	"10.110.175.1": "192.168.143.32",
	"10.110.175.10": "192.168.143.207",
	"10.110.175.11": "192.168.143.93",
	"10.110.175.12": "192.168.143.214",
	"10.110.175.13": "192.168.143.140",
	"10.110.175.14": "192.168.143.134",
	"10.110.175.2": "192.168.143.47",
	"10.110.175.3": "192.168.143.131",
	"10.110.175.4": "192.168.143.90",
	"10.110.175.5": "192.168.143.51",
	"10.110.175.6": "192.168.143.105",
	"10.110.175.7": "192.168.143.183",
	"10.110.175.8": "192.168.143.29",
	"10.110.175.9": "192.168.143.202",
	"10.110.176.1": "192.168.144.157",
	"10.110.176.10": "192.168.144.204",
	"10.110.176.11": "192.168.144.153",
	"10.110.176.12": "192.168.144.127",
	"10.110.176.13": "192.168.144.105",
	"10.110.176.14": "192.168.144.91",
	"10.110.176.15": "192.168.144.29",
	"10.110.176.16": "192.168.144.71",
	"10.110.176.17": "192.168.144.88",
	"10.110.176.18": "192.168.144.142",
	"10.110.176.19": "192.168.144.101",
	"10.110.176.2": "192.168.144.241",
	"10.110.176.20": "192.168.144.56",
	"10.110.176.21": "192.168.144.148",
	"10.110.176.22": "192.168.144.152",
	"10.110.176.23": "192.168.144.90",
	"10.110.176.24": "192.168.144.195",
	"10.110.176.25": "192.168.144.136",
	"10.110.176.26": "192.168.144.164",
	"10.110.176.27": "192.168.144.248",
	"10.110.176.3": "192.168.144.32",
	"10.110.176.4": "192.168.144.121",
	"10.110.176.5": "192.168.144.33",
	"10.110.176.6": "192.168.144.173",
	"10.110.176.7": "192.168.144.30",
	"10.110.176.8": "192.168.144.119",
	"10.110.176.9": "192.168.144.111",
	"10.110.177.1": "192.168.145.55",
	"10.110.177.10": "192.168.145.73",
	"10.110.177.11": "192.168.145.150",
	"10.110.177.12": "192.168.145.136",
	"10.110.177.13": "192.168.145.153",
	"10.110.177.14": "192.168.145.78",
	"10.110.177.15": "192.168.145.122",
	"10.110.177.16": "192.168.145.184",
	"10.110.177.17": "192.168.145.167",
	"10.110.177.18": "192.168.145.166",
	"10.110.177.19": "192.168.145.100",
	"10.110.177.2": "192.168.145.228",
	"10.110.177.20": "192.168.145.77",
	"10.110.177.21": "192.168.145.45",
	"10.110.177.22": "192.168.145.168",
	"10.110.177.23": "192.168.145.106",
	"10.110.177.24": "192.168.145.213",
	"10.110.177.25": "192.168.145.249",
	"10.110.177.26": "192.168.145.146",
	"10.110.177.27": "192.168.145.138",
	"10.110.177.28": "192.168.145.120",
	"10.110.177.29": "192.168.145.203",
	"10.110.177.3": "192.168.145.199",
	"10.110.177.30": "192.168.145.197",
	"10.110.177.31": "192.168.145.116",
	"10.110.177.32": "192.168.145.178",
	"10.110.177.4": "192.168.145.156",
	"10.110.177.5": "192.168.145.95",
	"10.110.177.6": "192.168.145.86",
	"10.110.177.7": "192.168.145.81",
	"10.110.177.8": "192.168.145.28",
	"10.110.177.9": "192.168.145.71",
	"10.110.178.1": "192.168.146.175",
	"10.110.178.10": "192.168.146.250",
	"10.110.178.11": "192.168.146.57",
	"10.110.178.12": "192.168.146.162",
	"10.110.178.13": "192.168.146.22",
	"10.110.178.14": "192.168.146.75",
	"10.110.178.15": "192.168.146.214",
	"10.110.178.16": "192.168.146.48",
	"10.110.178.17": "192.168.146.84",
	"10.110.178.2": "192.168.146.14",
	"10.110.178.3": "192.168.146.47",
	"10.110.178.4": "192.168.146.77",
	"10.110.178.5": "192.168.146.62",
	"10.110.178.6": "192.168.146.233",
	"10.110.178.7": "192.168.146.153",
	"10.110.178.8": "192.168.146.21",
	"10.110.178.9": "192.168.146.46",
	"10.110.179.1": "192.168.147.159",
	"10.110.179.10": "192.168.147.59",
	"10.110.179.11": "192.168.147.19",
	"10.110.179.111": "192.168.147.63",
	"10.110.179.12": "192.168.147.114",
	"10.110.179.13": "192.168.147.169",
	"10.110.179.14": "192.168.147.162",
	"10.110.179.15": "192.168.147.115",
	"10.110.179.16": "192.168.147.139",
	"10.110.179.17": "192.168.147.168",
	"10.110.179.18": "192.168.147.36",
	"10.110.179.19": "192.168.147.254",
	"10.110.179.2": "192.168.147.189",
	"10.110.179.20": "192.168.147.165",
	"10.110.179.21": "192.168.147.246",
	"10.110.179.22": "192.168.147.18",
	"10.110.179.23": "192.168.147.199",
	"10.110.179.24": "192.168.147.134",
	"10.110.179.25": "192.168.147.229",
	"10.110.179.26": "192.168.147.87",
	"10.110.179.27": "192.168.147.203",
	"10.110.179.28": "192.168.147.158",
	"10.110.179.29": "192.168.147.131",
	"10.110.179.3": "192.168.147.118",
	"10.110.179.4": "192.168.147.132",
	"10.110.179.5": "192.168.147.37",
	"10.110.179.6": "192.168.147.147",
	"10.110.179.7": "192.168.147.10",
	"10.110.179.8": "192.168.147.60",
	"10.110.179.9": "192.168.147.124",
	"10.110.185.2": "192.168.153.218",
	"10.61.161.1": "192.168.109.20",
	"10.61.161.2": "192.168.109.250",
	"10.61.161.3": "192.168.109.145",
	"10.61.161.4": "192.168.109.226",
	"10.61.161.5": "192.168.109.160",
	"10.61.161.6": "192.168.109.79",
	"10.61.161.7": "192.168.109.146",
	"10.61.33.1": "192.168.119.191",
	"10.61.33.2": "192.168.119.183",
	"10.61.33.3": "192.168.119.173",
	"10.61.33.4": "192.168.119.184",
	"10.61.33.5": "192.168.119.194",
	"10.61.33.6": "192.168.119.246",
	"10.61.33.7": "192.168.119.153",
	"10.61.33.8": "192.168.119.60",
	"10.61.33.9": "192.168.119.87",
	"10.61.35.10": "192.168.121.106",
	"10.61.35.11": "192.168.121.37",
	"10.61.35.12": "192.168.121.93",
	"10.61.35.2": "192.168.121.162",
	"10.61.35.9": "192.168.121.105",
	"10.61.36.1": "192.168.122.127",
	"10.61.36.2": "192.168.122.211",
	"10.61.36.3": "192.168.122.84",
	"10.61.36.4": "192.168.122.213",
	"10.61.36.5": "192.168.122.80",
	"10.61.36.6": "192.168.122.2",
	"10.61.36.7": "192.168.122.217",
	"10.61.36.8": "192.168.122.28",
	"10.61.36.9": "192.168.122.12",
	"10.68.10.1": "192.168.9.115",
	"10.68.10.2": "192.168.9.151",
	"10.68.10.3": "192.168.9.24",
	"10.68.108.2": "192.168.108.103",
	"10.68.144.174": "10.66.44.96",
	"10.68.144.216": "10.66.198.98",
	"10.68.144.34": "192.168.6.48",
	"10.68.144.77": "192.168.0.187",
	"10.68.26.1": "192.168.27.73",
	"10.68.26.10": "192.168.27.89",
	"10.68.26.11": "192.168.26.137",
	"10.68.26.12": "192.168.27.48",
	"10.68.26.13": "192.168.27.21",
	"10.68.26.14": "192.168.26.251",
	"10.68.26.2": "192.168.26.157",
	"10.68.26.23": "192.168.27.250",
	"10.68.26.24": "192.168.27.37",
	"10.68.26.25": "192.168.26.65",
	"10.68.26.26": "192.168.26.2",
	"10.68.26.27": "192.168.27.0",
	"10.68.26.28": "192.168.27.151",
	"10.68.26.29": "192.168.26.17",
	"10.68.26.3": "192.168.27.83",
	"10.68.26.31": "192.168.26.205",
	"10.68.26.32": "192.168.26.52",
	"10.68.26.33": "192.168.26.121",
	"10.68.26.34": "192.168.27.9",
	"10.68.26.35": "192.168.26.68",
	"10.68.26.36": "192.168.26.231",
	"10.68.26.37": "192.168.27.4",
	"10.68.26.38": "192.168.26.117",
	"10.68.26.39": "192.168.26.40",
	"10.68.26.4": "192.168.26.74",
	"10.68.26.40": "192.168.27.97",
	"10.68.26.41": "192.168.26.182",
	"10.68.26.42": "192.168.26.146",
	"10.68.26.43": "192.168.26.183",
	"10.68.26.44": "192.168.27.125",
	"10.68.26.45": "192.168.27.135",
	"10.68.26.46": "192.168.26.31",
	"10.68.26.47": "192.168.26.123",
	"10.68.26.48": "192.168.27.19",
	"10.68.26.49": "192.168.27.149",
	"10.68.26.5": "192.168.27.11",
	"10.68.26.50": "192.168.27.27",
	"10.68.26.51": "192.168.27.251",
	"10.68.26.52": "192.168.27.137",
	"10.68.26.53": "192.168.27.104",
	"10.68.26.54": "192.168.27.78",
	"10.68.26.55": "192.168.26.223",
	"10.68.26.56": "192.168.27.55",
	"10.68.26.57": "192.168.26.47",
	"10.68.26.6": "192.168.26.198",
	"10.68.26.69": "192.168.26.238",
	"10.68.26.7": "192.168.27.43",
	"10.68.26.8": "192.168.26.62",
	"10.68.26.9": "192.168.27.134",
	"10.68.38.1": "192.168.38.164",
	"10.68.38.101": "192.168.38.100",
	"10.68.38.102": "192.168.38.227",
	"10.68.38.103": "192.168.38.175",
	"10.68.38.11": "192.168.38.187",
	"10.68.38.12": "192.168.38.71",
	"10.68.38.13": "192.168.38.231",
	"10.68.38.14": "192.168.38.6",
	"10.68.38.15": "192.168.38.74",
	"10.68.38.16": "192.168.38.167",
	"10.68.38.17": "192.168.38.32",
	"10.68.38.19": "192.168.38.235",
	"10.68.38.2": "192.168.38.9",
	"10.68.38.20": "192.168.38.214",
	"10.68.38.21": "192.168.38.2",
	"10.68.38.22": "192.168.38.27",
	"10.68.38.23": "192.168.38.12",
	"10.68.38.25": "192.168.38.7",
	"10.68.38.28": "192.168.38.147",
	"10.68.38.29": "192.168.38.191",
	"10.68.38.3": "192.168.38.25",
	"10.68.38.30": "192.168.38.202",
	"10.68.38.34": "192.168.38.58",
	"10.68.38.35": "192.168.38.127",
	"10.68.38.36": "192.168.38.113",
	"10.68.38.37": "192.168.38.99",
	"10.68.38.39": "192.168.38.55",
	"10.68.38.4": "192.168.38.31",
	"10.68.38.40": "192.168.38.30",
	"10.68.38.41": "192.168.38.220",
	"10.68.38.5": "192.168.38.18",
	"10.68.38.51": "192.168.38.90",
	"10.68.38.52": "192.168.38.117",
	"10.68.38.56": "192.168.38.132",
	"10.68.38.57": "192.168.38.186",
	"10.68.38.58": "192.168.38.8",
	"10.68.38.6": "192.168.38.247",
	"10.68.38.61": "192.168.38.126",
	"10.68.38.62": "192.168.38.103",
	"10.68.38.63": "192.168.38.41",
	"10.68.38.64": "192.168.38.16",
	"10.68.38.65": "192.168.38.173",
	"10.68.38.66": "192.168.38.49",
	"10.68.38.67": "192.168.38.146",
	"10.68.38.68": "192.168.38.239",
	"10.68.38.69": "192.168.38.211",
	"10.68.38.7": "192.168.38.21",
	"10.68.38.70": "192.168.38.5",
	"10.68.38.71": "192.168.38.248",
	"10.68.38.8": "192.168.38.215",
	"10.68.48.1": "192.168.48.22",
	"10.68.48.10": "192.168.48.20",
	"10.68.48.14": "192.168.48.19",
	"10.68.48.17": "192.168.48.17",
	"10.68.48.18": "192.168.48.15",
	"10.68.48.2": "192.168.48.30",
	"10.68.48.251": "192.168.48.6",
	"10.68.48.252": "192.168.48.8",
	"10.68.48.3": "192.168.48.3",
	"10.68.48.4": "192.168.48.2",
	"10.68.48.5": "192.168.48.4",
	"10.68.48.6": "192.168.48.28",
	"10.68.48.7": "192.168.48.23",
	"10.68.48.8": "192.168.48.10",
	"10.68.48.9": "192.168.48.25",
	"10.68.49.11": "192.168.49.221",
	"10.68.49.13": "192.168.49.50",
	"10.68.49.26": "192.168.49.163",
	"10.68.49.27": "192.168.49.215",
	"10.68.50.3": "192.168.50.6",
	"10.68.50.4": "192.168.50.3",
	"10.68.51.10": "192.168.6.26",
	"10.68.51.12": "192.168.6.214",
	"10.68.51.13": "192.168.6.71",
	"10.68.51.20": "192.168.6.34",
	"10.68.51.21": "192.168.6.133",
	"10.68.51.23": "192.168.6.70",
	"10.68.51.24": "192.168.6.101",
	"10.68.51.25": "192.168.6.209",
	"10.68.51.26": "192.168.6.44",
	"10.68.51.30": "192.168.6.167",
	"10.68.51.31": "192.168.6.89",
	"10.68.51.32": "192.168.6.197",
	"10.68.51.33": "192.168.6.35",
	"10.68.51.34": "192.168.6.72",
	"10.68.51.35": "192.168.6.177",
	"10.68.51.36": "192.168.6.161",
	"10.68.59.1": "192.168.59.200",
	"10.68.59.10": "192.168.59.213",
	"10.68.59.11": "192.168.59.169",
	"10.68.59.12": "192.168.59.125",
	"10.68.59.13": "192.168.59.113",
	"10.68.59.14": "192.168.59.157",
	"10.68.59.15": "192.168.59.124",
	"10.68.59.16": "192.168.59.154",
	"10.68.59.17": "192.168.59.79",
	"10.68.59.18": "192.168.59.109",
	"10.68.59.19": "192.168.59.248",
	"10.68.59.2": "192.168.59.253",
	"10.68.59.20": "192.168.59.82",
	"10.68.59.21": "192.168.59.33",
	"10.68.59.22": "192.168.59.118",
	"10.68.59.23": "192.168.59.70",
	"10.68.59.24": "192.168.59.209",
	"10.68.59.25": "192.168.59.31",
	"10.68.59.26": "192.168.59.117",
	"10.68.59.27": "192.168.59.249",
	"10.68.59.28": "192.168.59.235",
	"10.68.59.29": "192.168.59.43",
	"10.68.59.3": "192.168.59.10",
	"10.68.59.30": "192.168.59.77",
	"10.68.59.31": "192.168.59.183",
	"10.68.59.32": "192.168.59.146",
	"10.68.59.33": "192.168.59.121",
	"10.68.59.34": "192.168.59.72",
	"10.68.59.35": "192.168.59.105",
	"10.68.59.36": "192.168.59.179",
	"10.68.59.37": "192.168.59.85",
	"10.68.59.38": "192.168.59.56",
	"10.68.59.39": "192.168.59.141",
	"10.68.59.4": "192.168.59.12",
	"10.68.59.40": "192.168.59.52",
	"10.68.59.41": "192.168.59.168",
	"10.68.59.42": "192.168.59.29",
	"10.68.59.43": "192.168.59.162",
	"10.68.59.44": "192.168.59.246",
	"10.68.59.45": "192.168.59.217",
	"10.68.59.5": "192.168.59.219",
	"10.68.59.6": "192.168.59.65",
	"10.68.59.7": "192.168.59.156",
	"10.68.59.8": "192.168.59.234",
	"10.68.59.9": "192.168.59.39",
	"10.68.6.10": "192.168.6.231",
	"10.68.6.100": "192.168.6.131",
	"10.68.6.11": "192.168.6.78",
	"10.68.6.12": "192.168.6.158",
	"10.68.6.13": "192.168.6.103",
	"10.68.6.137": "192.168.6.118",
	"10.68.6.14": "192.168.6.225",
	"10.68.6.140": "192.168.6.180",
	"10.68.6.141": "192.168.6.223",
	"10.68.6.142": "192.168.6.111",
	"10.68.6.143": "192.168.6.163",
	"10.68.6.144": "192.168.6.246",
	"10.68.6.145": "192.168.6.128",
	"10.68.6.146": "192.168.6.95",
	"10.68.6.147": "192.168.6.217",
	"10.68.6.148": "192.168.6.206",
	"10.68.6.149": "192.168.6.182",
	"10.68.6.15": "192.168.6.169",
	"10.68.6.150": "192.168.6.51",
	"10.68.6.151": "192.168.6.102",
	"10.68.6.152": "192.168.6.73",
	"10.68.6.153": "192.168.6.192",
	"10.68.6.154": "192.168.6.224",
	"10.68.6.156": "192.168.6.248",
	"10.68.6.158": "192.168.6.2",
	"10.68.6.159": "192.168.6.121",
	"10.68.6.16": "192.168.6.46",
	"10.68.6.17": "192.168.6.136",
	"10.68.6.171": "192.168.6.105",
	"10.68.6.172": "192.168.6.113",
	"10.68.6.174": "192.168.6.227",
	"10.68.6.175": "192.168.6.130",
	"10.68.6.184": "192.168.6.93",
	"10.68.6.186": "192.168.6.236",
	"10.68.6.187": "192.168.6.57",
	"10.68.6.190": "192.168.6.29",
	"10.68.6.191": "192.168.6.114",
	"10.68.6.192": "192.168.6.77",
	"10.68.6.193": "192.168.6.175",
	"10.68.6.194": "192.168.6.165",
	"10.68.6.195": "192.168.6.232",
	"10.68.6.196": "192.168.6.144",
	"10.68.6.197": "192.168.6.242",
	"10.68.6.198": "192.168.6.80",
	"10.68.6.199": "192.168.6.198",
	"10.68.6.200": "192.168.6.4",
	"10.68.6.201": "192.168.6.219",
	"10.68.6.202": "192.168.6.208",
	"10.68.6.203": "192.168.6.125",
	"10.68.6.204": "192.168.6.28",
	"10.68.6.205": "192.168.6.155",
	"10.68.6.206": "192.168.6.32",
	"10.68.6.207": "192.168.6.63",
	"10.68.6.208": "192.168.6.141",
	"10.68.6.209": "192.168.6.184",
	"10.68.6.214": "192.168.6.126",
	"10.68.6.216": "192.168.6.31",
	"10.68.6.217": "192.168.6.69",
	"10.68.6.218": "192.168.6.30",
	"10.68.6.219": "192.168.6.252",
	"10.68.6.220": "192.168.6.98",
	"10.68.6.221": "192.168.6.146",
	"10.68.6.222": "192.168.6.132",
	"10.68.6.223": "192.168.6.76",
	"10.68.6.224": "192.168.6.199",
	"10.68.6.225": "192.168.6.91",
	"10.68.6.226": "192.168.6.244",
	"10.68.6.23": "192.168.6.150",
	"10.68.6.230": "192.168.6.36",
	"10.68.6.231": "192.168.6.239",
	"10.68.6.232": "192.168.6.66",
	"10.68.6.233": "192.168.6.104",
	"10.68.6.234": "192.168.6.115",
	"10.68.6.235": "192.168.6.215",
	"10.68.6.236": "192.168.6.119",
	"10.68.6.237": "192.168.6.88",
	"10.68.6.238": "192.168.6.54",
	"10.68.6.239": "192.168.6.218",
	"10.68.6.240": "192.168.6.5",
	"10.68.6.241": "192.168.6.207",
	"10.68.6.25": "192.168.6.151",
	"10.68.6.26": "192.168.6.27",
	"10.68.6.27": "192.168.6.186",
	"10.68.6.28": "192.168.6.250",
	"10.68.6.29": "192.168.6.173",
	"10.68.6.30": "192.168.6.226",
	"10.68.6.31": "192.168.6.108",
	"10.68.6.32": "192.168.6.176",
	"10.68.6.33": "192.168.6.19",
	"10.68.6.34": "192.168.6.55",
	"10.68.6.35": "192.168.6.149",
	"10.68.6.36": "192.168.6.22",
	"10.68.6.37": "192.168.6.81",
	"10.68.6.38": "192.168.6.10",
	"10.68.6.39": "192.168.6.49",
	"10.68.6.40": "192.168.6.154",
	"10.68.6.41": "192.168.6.221",
	"10.68.6.42": "192.168.6.45",
	"10.68.6.43": "192.168.6.164",
	"10.68.6.47": "192.168.6.147",
	"10.68.6.48": "192.168.6.58",
	"10.68.6.5": "192.168.6.210",
	"10.68.6.53": "192.168.6.196",
	"10.68.6.6": "192.168.6.96",
	"10.68.6.65": "192.168.6.160",
	"10.68.6.7": "192.168.6.183",
	"10.68.6.8": "192.168.6.230",
	"10.68.6.9": "192.168.6.120",
	"10.68.6.96": "192.168.6.18",
	"10.68.6.99": "192.168.6.247",
	"10.68.62.1": "192.168.62.69",
	"10.68.62.10": "192.168.62.61",
	"10.68.62.100": "192.168.62.54",
	"10.68.62.101": "192.168.62.114",
	"10.68.62.102": "192.168.62.2",
	"10.68.62.103": "192.168.62.219",
	"10.68.62.104": "192.168.62.222",
	"10.68.62.105": "192.168.62.32",
	"10.68.62.106": "192.168.62.51",
	"10.68.62.107": "192.168.62.111",
	"10.68.62.108": "192.168.62.250",
	"10.68.62.109": "192.168.62.189",
	"10.68.62.110": "192.168.62.199",
	"10.68.62.111": "192.168.62.86",
	"10.68.62.120": "192.168.62.179",
	"10.68.62.121": "192.168.62.145",
	"10.68.62.122": "192.168.62.110",
	"10.68.62.123": "192.168.62.23",
	"10.68.62.124": "192.168.62.20",
	"10.68.62.125": "192.168.62.150",
	"10.68.62.126": "192.168.62.202",
	"10.68.62.127": "192.168.62.132",
	"10.68.62.128": "192.168.62.127",
	"10.68.62.129": "192.168.62.159",
	"10.68.62.130": "192.168.62.183",
	"10.68.62.131": "192.168.62.236",
	"10.68.62.132": "192.168.62.249",
	"10.68.62.133": "192.168.62.147",
	"10.68.62.134": "192.168.62.226",
	"10.68.62.135": "192.168.62.168",
	"10.68.62.136": "192.168.62.207",
	"10.68.62.137": "192.168.62.205",
	"10.68.62.138": "192.168.62.231",
	"10.68.62.139": "192.168.62.167",
	"10.68.62.140": "192.168.62.165",
	"10.68.62.2": "192.168.62.29",
	"10.68.62.251": "192.168.62.72",
	"10.68.62.252": "192.168.62.200",
	"10.68.62.3": "192.168.62.180",
	"10.68.62.9": "192.168.62.33",
	"10.68.63.1": "192.168.64.4",
	"10.68.63.10": "192.168.64.204",
	"10.68.63.11": "192.168.64.19",
	"10.68.63.12": "192.168.64.51",
	"10.68.63.13": "192.168.64.129",
	"10.68.63.14": "192.168.64.211",
	"10.68.63.15": "192.168.64.240",
	"10.68.63.2": "192.168.64.70",
	"10.68.63.4": "192.168.64.117",
	"10.68.63.5": "192.168.64.22",
	"10.68.63.6": "192.168.64.110",
	"10.68.63.7": "192.168.64.171",
	"10.68.63.8": "192.168.64.158",
	"10.68.63.9": "192.168.64.124",
	"10.68.64.100": "192.168.64.165",
	"10.68.64.101": "192.168.62.208",
	"10.68.64.102": "192.168.62.198",
	"10.68.64.103": "192.168.62.146",
	"10.68.64.104": "192.168.62.85",
	"10.68.64.105": "192.168.62.182",
	"10.68.64.106": "192.168.62.142",
	"10.68.64.107": "192.168.62.160",
	"10.68.64.108": "192.168.62.95",
	"10.68.64.109": "192.168.64.187",
	"10.68.64.110": "192.168.62.43",
	"10.68.64.112": "192.168.64.28",
	"10.68.64.113": "192.168.64.36",
	"10.68.64.114": "192.168.64.98",
	"10.68.64.115": "192.168.64.72",
	"10.68.64.116": "192.168.64.154",
	"10.68.64.117": "192.168.64.203",
	"10.68.64.118": "192.168.64.102",
	"10.68.64.119": "192.168.64.160",
	"10.68.64.120": "192.168.64.138",
	"10.68.64.121": "192.168.64.155",
	"10.68.64.122": "192.168.64.91",
	"10.68.64.123": "192.168.64.87",
	"10.68.64.124": "192.168.64.38",
	"10.68.64.125": "192.168.64.233",
	"10.68.64.127": "192.168.64.159",
	"10.68.64.131": "192.168.64.146",
	"10.68.64.132": "192.168.64.235",
	"10.68.64.133": "192.168.64.14",
	"10.68.64.134": "192.168.64.18",
	"10.68.64.135": "192.168.64.201",
	"10.68.64.136": "192.168.64.95",
	"10.68.64.137": "192.168.64.131",
	"10.68.64.138": "192.168.64.198",
	"10.68.64.139": "192.168.64.40",
	"10.68.64.140": "192.168.64.59",
	"10.68.64.141": "192.168.64.141",
	"10.68.64.142": "192.168.64.67",
	"10.68.64.143": "192.168.64.182",
	"10.68.64.144": "192.168.64.92",
	"10.68.64.145": "192.168.64.167",
	"10.68.64.146": "192.168.64.132",
	"10.68.64.147": "192.168.64.119",
	"10.68.64.148": "192.168.64.21",
	"10.68.64.149": "192.168.64.26",
	"10.68.64.150": "192.168.64.178",
	"10.68.64.151": "192.168.64.39",
	"10.68.64.152": "192.168.64.192",
	"10.68.64.153": "192.168.64.156",
	"10.68.64.154": "192.168.64.85",
	"10.68.64.155": "192.168.64.60",
	"10.68.64.156": "192.168.64.184",
	"10.68.64.157": "192.168.64.169",
	"10.68.64.158": "192.168.64.209",
	"10.68.64.159": "192.168.64.175",
	"10.68.64.161": "192.168.64.196",
	"10.68.64.162": "192.168.64.189",
	"10.68.64.163": "192.168.64.10",
	"10.68.64.164": "192.168.64.114",
	"10.68.64.165": "192.168.64.58",
	"10.68.64.166": "192.168.64.163",
	"10.68.64.167": "192.168.64.223",
	"10.68.64.20": "192.168.64.176",
	"10.68.64.200": "192.168.64.191",
	"10.68.64.21": "192.168.64.208",
	"10.68.64.22": "192.168.64.227",
	"10.68.64.23": "192.168.64.27",
	"10.68.64.24": "192.168.64.214",
	"10.68.64.25": "192.168.64.49",
	"10.68.64.26": "192.168.64.64",
	"10.68.64.27": "192.168.64.29",
	"10.68.64.28": "192.168.64.63",
	"10.68.64.29": "192.168.64.93",
	"10.68.64.30": "192.168.64.89",
	"10.68.64.31": "192.168.64.13",
	"10.68.64.32": "192.168.64.197",
	"10.68.64.33": "192.168.64.245",
	"10.68.64.34": "192.168.64.247",
	"10.68.64.35": "192.168.64.218",
	"10.68.64.36": "192.168.64.168",
	"10.68.64.37": "192.168.64.128",
	"10.68.64.38": "192.168.64.123",
	"10.68.64.39": "192.168.64.77",
	"10.68.64.4": "192.168.62.171",
	"10.68.64.40": "192.168.64.231",
	"10.68.64.41": "192.168.64.149",
	"10.68.64.42": "192.168.64.71",
	"10.68.64.43": "192.168.64.32",
	"10.68.64.44": "192.168.64.246",
	"10.68.64.45": "192.168.64.104",
	"10.68.64.46": "192.168.64.157",
	"10.68.64.47": "192.168.64.6",
	"10.68.64.48": "192.168.64.83",
	"10.68.64.49": "192.168.64.234",
	"10.68.64.50": "192.168.64.151",
	"10.68.64.51": "192.168.64.139",
	"10.68.64.52": "192.168.64.53",
	"10.68.64.53": "192.168.64.130",
	"10.68.64.54": "192.168.64.121",
	"10.68.64.55": "192.168.64.188",
	"10.68.64.56": "192.168.64.177",
	"10.68.64.57": "192.168.64.215",
	"10.68.64.58": "192.168.64.212",
	"10.68.64.59": "192.168.64.30",
	"10.68.64.60": "192.168.64.143",
	"10.68.64.62": "192.168.64.96",
	"10.68.64.63": "192.168.64.251",
	"10.68.64.64": "192.168.64.99",
	"10.68.64.65": "192.168.64.206",
	"10.68.64.66": "192.168.64.249",
	"10.68.64.67": "192.168.64.35",
	"10.68.64.68": "192.168.64.44",
	"10.68.64.69": "192.168.64.221",
	"10.68.64.72": "192.168.64.43",
	"10.68.64.73": "192.168.64.150",
	"10.68.64.75": "192.168.64.9",
	"10.68.64.76": "192.168.64.238",
	"10.68.64.77": "192.168.64.242",
	"10.68.64.78": "192.168.64.56",
	"10.68.64.79": "192.168.64.152",
	"10.68.64.80": "192.168.64.86",
	"10.68.64.81": "192.168.64.76",
	"10.68.64.82": "192.168.64.33",
	"10.68.64.83": "192.168.64.217",
	"10.68.64.84": "192.168.64.228",
	"10.68.64.85": "192.168.64.75",
	"10.68.64.86": "192.168.64.135",
	"10.68.64.87": "192.168.64.162",
	"10.68.64.88": "192.168.64.229",
	"10.68.64.89": "192.168.64.24",
	"10.68.64.90": "192.168.64.88",
	"10.68.64.91": "192.168.64.45",
	"10.68.64.92": "192.168.64.254",
	"10.68.64.93": "192.168.64.241",
	"10.68.64.94": "192.168.64.62",
	"10.68.64.95": "192.168.64.202",
	"10.68.64.96": "192.168.64.207",
	"10.68.64.97": "192.168.64.100",
	"10.68.64.98": "192.168.64.78",
	"10.68.64.99": "192.168.64.16",
	"10.68.65.10": "192.168.65.54",
	"10.68.65.101": "192.168.118.127",
	"10.68.65.102": "192.168.118.229",
	"10.68.65.103": "192.168.118.174",
	"10.68.65.104": "192.168.118.28",
	"10.68.65.105": "192.168.118.96",
	"10.68.65.106": "192.168.118.131",
	"10.68.65.107": "192.168.118.170",
	"10.68.65.108": "192.168.118.133",
	"10.68.65.109": "192.168.118.4",
	"10.68.65.11": "192.168.65.88",
	"10.68.65.110": "192.168.118.13",
	"10.68.65.111": "192.168.118.124",
	"10.68.65.112": "192.168.118.252",
	"10.68.65.113": "192.168.118.122",
	"10.68.65.114": "192.168.118.166",
	"10.68.65.115": "192.168.121.183",
	"10.68.65.117": "192.168.121.137",
	"10.68.65.118": "192.168.121.51",
	"10.68.65.119": "192.168.121.161",
	"10.68.65.12": "192.168.65.95",
	"10.68.65.120": "192.168.121.20",
	"10.68.65.121": "192.168.121.202",
	"10.68.65.122": "192.168.121.92",
	"10.68.65.127": "192.168.120.251",
	"10.68.65.128": "192.168.120.30",
	"10.68.65.129": "192.168.120.73",
	"10.68.65.13": "192.168.65.138",
	"10.68.65.130": "192.168.120.250",
	"10.68.65.131": "192.168.120.211",
	"10.68.65.132": "192.168.120.117",
	"10.68.65.133": "192.168.120.63",
	"10.68.65.134": "192.168.120.172",
	"10.68.65.135": "192.168.120.106",
	"10.68.65.136": "192.168.120.184",
	"10.68.65.137": "192.168.120.38",
	"10.68.65.138": "192.168.120.47",
	"10.68.65.139": "192.168.120.142",
	"10.68.65.14": "192.168.65.9",
	"10.68.65.140": "192.168.120.170",
	"10.68.65.141": "192.168.120.13",
	"10.68.65.142": "192.168.120.194",
	"10.68.65.143": "192.168.120.88",
	"10.68.65.144": "192.168.120.231",
	"10.68.65.15": "192.168.65.239",
	"10.68.65.150": "192.168.122.136",
	"10.68.65.16": "192.168.65.175",
	"10.68.65.17": "192.168.65.224",
	"10.68.65.18": "192.168.65.20",
	"10.68.65.19": "192.168.65.105",
	"10.68.65.21": "192.168.65.116",
	"10.68.65.22": "192.168.65.108",
	"10.68.65.23": "192.168.65.7",
	"10.68.65.24": "192.168.65.140",
	"10.68.65.25": "192.168.65.231",
	"10.68.65.26": "192.168.65.165",
	"10.68.65.27": "192.168.65.104",
	"10.68.65.28": "192.168.65.48",
	"10.68.65.29": "192.168.65.156",
	"10.68.65.30": "192.168.65.117",
	"10.68.65.31": "192.168.65.8",
	"10.68.65.32": "192.168.65.162",
	"10.68.65.33": "192.168.65.131",
	"10.68.65.34": "192.168.65.234",
	"10.68.65.35": "192.168.65.141",
	"10.68.65.38": "192.168.65.111",
	"10.68.65.39": "192.168.65.177",
	"10.68.65.42": "192.168.65.227",
	"10.68.65.43": "192.168.65.98",
	"10.68.65.44": "192.168.65.106",
	"10.68.65.45": "192.168.65.93",
	"10.68.65.46": "192.168.65.121",
	"10.68.65.47": "192.168.65.182",
	"10.68.65.48": "192.168.65.201",
	"10.68.65.49": "192.168.65.29",
	"10.68.65.5": "192.168.65.144",
	"10.68.65.50": "192.168.65.23",
	"10.68.65.51": "192.168.65.230",
	"10.68.65.52": "192.168.65.102",
	"10.68.65.53": "192.168.65.126",
	"10.68.65.54": "192.168.65.110",
	"10.68.65.55": "192.168.65.237",
	"10.68.65.56": "192.168.65.139",
	"10.68.65.57": "192.168.65.220",
	"10.68.65.58": "192.168.65.84",
	"10.68.65.59": "192.168.65.66",
	"10.68.65.6": "192.168.65.87",
	"10.68.65.60": "192.168.65.114",
	"10.68.65.61": "192.168.65.97",
	"10.68.65.62": "192.168.65.216",
	"10.68.65.63": "192.168.65.14",
	"10.68.65.64": "192.168.65.151",
	"10.68.65.65": "192.168.65.213",
	"10.68.65.66": "192.168.65.3",
	"10.68.65.67": "192.168.65.76",
	"10.68.65.68": "192.168.65.163",
	"10.68.65.69": "192.168.65.206",
	"10.68.65.7": "192.168.65.157",
	"10.68.65.70": "192.168.65.78",
	"10.68.65.71": "192.168.65.89",
	"10.68.65.72": "192.168.65.248",
	"10.68.65.73": "192.168.65.109",
	"10.68.65.8": "192.168.65.238",
	"10.68.65.9": "192.168.65.22",
	"10.68.66.1": "192.168.64.97",
	"10.68.66.2": "192.168.64.136",
	"10.68.66.3": "192.168.64.145",
	"10.68.66.4": "192.168.64.12",
	"10.68.66.5": "192.168.64.179",
	"10.68.68.1": "192.168.68.238",
	"10.68.68.10": "192.168.68.193",
	"10.68.68.11": "192.168.68.244",
	"10.68.68.12": "192.168.68.134",
	"10.68.68.13": "192.168.68.49",
	"10.68.68.14": "192.168.68.231",
	"10.68.68.15": "192.168.68.124",
	"10.68.68.16": "192.168.68.44",
	"10.68.68.17": "192.168.68.70",
	"10.68.68.18": "192.168.68.168",
	"10.68.68.198": "192.168.68.107",
	"10.68.68.2": "192.168.68.26",
	"10.68.68.3": "192.168.68.221",
	"10.68.68.4": "192.168.68.254",
	"10.68.68.5": "192.168.68.215",
	"10.68.68.6": "192.168.68.188",
	"10.68.68.7": "192.168.68.201",
	"10.68.68.8": "192.168.68.172",
	"10.68.68.9": "192.168.68.52",
	"10.68.7.1": "192.168.7.253",
	"10.68.7.2": "192.168.7.107",
	"10.68.7.3": "192.168.7.155",
	"10.68.7.4": "192.168.7.36",
	"10.68.78.1": "192.168.78.68",
	"10.68.78.2": "192.168.78.180",
	"10.68.78.3": "192.168.78.226",
	"10.68.78.4": "192.168.78.44",
	"10.68.78.5": "192.168.78.197",
	"10.68.79.1": "192.168.79.136",
	"10.68.79.10": "192.168.79.233",
	"10.68.79.11": "192.168.79.171",
	"10.68.79.12": "192.168.79.53",
	"10.68.79.13": "192.168.79.112",
	"10.68.79.14": "192.168.79.65",
	"10.68.79.2": "192.168.79.166",
	"10.68.79.3": "192.168.79.94",
	"10.68.79.4": "192.168.79.246",
	"10.68.79.5": "192.168.79.111",
	"10.68.79.6": "192.168.79.250",
	"10.68.79.7": "192.168.79.73",
	"10.68.79.8": "192.168.79.15",
	"10.68.79.9": "192.168.79.221",
	"10.68.8.10": "192.168.8.230",
	"10.68.8.11": "192.168.8.113",
	"10.68.8.12": "192.168.8.224",
	"10.68.8.13": "192.168.8.146",
	"10.68.8.4": "192.168.8.222",
	"10.68.8.5": "192.168.8.18",
	"10.68.8.6": "192.168.8.62",
	"10.68.8.7": "192.168.8.192",
	"10.68.8.8": "192.168.8.70",
	"10.68.80.1": "192.168.80.218",
	"10.68.80.10": "192.168.80.180",
	"10.68.80.11": "192.168.80.179",
	"10.68.80.12": "192.168.80.133",
	"10.68.80.13": "192.168.80.125",
	"10.68.80.15": "192.168.80.156",
	"10.68.80.2": "192.168.80.191",
	"10.68.80.3": "192.168.80.75",
	"10.68.80.4": "192.168.80.52",
	"10.68.80.5": "192.168.80.12",
	"10.68.80.6": "192.168.80.62",
	"10.68.80.7": "192.168.80.95",
	"10.68.80.8": "192.168.80.49",
	"10.68.80.9": "192.168.80.2",
	"10.68.81.1": "192.168.81.95",
	"10.68.81.10": "192.168.81.194",
	"10.68.81.11": "192.168.81.40",
	"10.68.81.12": "192.168.81.185",
	"10.68.81.13": "192.168.81.192",
	"10.68.81.14": "192.168.81.250",
	"10.68.81.15": "192.168.81.45",
	"10.68.81.16": "192.168.81.71",
	"10.68.81.17": "192.168.81.13",
	"10.68.81.18": "192.168.81.64",
	"10.68.81.19": "192.168.81.165",
	"10.68.81.2": "192.168.81.158",
	"10.68.81.20": "192.168.81.206",
	"10.68.81.3": "192.168.81.216",
	"10.68.81.4": "192.168.81.238",
	"10.68.81.8": "192.168.81.7",
	"10.68.81.9": "192.168.81.44",
	"10.68.9.1": "192.168.9.144",
	"10.68.9.12": "192.168.9.80",
	"10.68.9.13": "192.168.9.12",
	"10.68.9.14": "192.168.9.114",
	"10.68.9.15": "192.168.9.29",
	"10.68.9.2": "192.168.9.90",
	"10.68.9.4": "192.168.9.152",
	"10.68.9.5": "192.168.9.157",
	"10.68.9.6": "192.168.9.3",
	"10.68.9.7": "192.168.9.250",
	"172.25.12.241": "192.168.9.241",
	"172.25.12.242": "192.168.9.41",
	"172.25.12.243": "192.168.9.119",
	"172.25.12.244": "192.168.9.216",
	"172.25.12.245": "192.168.9.32",
	"172.25.9.15": "192.168.9.228",
	"172.25.9.16": "192.168.9.70",
	"172.25.9.17": "192.168.9.183",
	"172.25.9.227": "192.168.9.195",
	"172.25.9.228": "192.168.9.17",
	"172.25.9.229": "192.168.9.171",
	"172.25.9.232": "192.168.9.243",
	"172.25.9.234": "192.168.9.236",
	"172.25.9.235": "192.168.9.7",
	"172.25.9.236": "192.168.9.141",
	"172.25.9.237": "192.168.9.21",
	"172.25.9.28": "192.168.9.215",
	"172.25.9.41": "192.168.9.31",
	"172.25.9.42": "192.168.9.239",
}

// referenceNameToPair 节点或主机名到双 IP 对照表
var referenceNameToPair = map[string][2]string{
	"10.110.160.10-calx-caic-lxgc-caic-202411745-ecs-guankong-p-8": {"192.168.128.249", "10.110.160.10"},
	"10.110.160.11-calx-caic-lxgc-caic-202411745-ecs-guankong-p-9": {"192.168.128.182", "10.110.160.11"},
	"10.110.160.12-calx-caic-lxgc-caic-202411745-ecs-guankong-p-10": {"192.168.128.112", "10.110.160.12"},
	"10.110.160.13-calx-caic-lxgc-caic-202411745-ecs-guankong-p-11": {"192.168.128.164", "10.110.160.13"},
	"10.110.160.14-calx-caic-lxgc-caic-202411745-ecs-guankong-p-12": {"192.168.128.146", "10.110.160.14"},
	"10.110.160.15-calx-caic-lxgc-caic-202411745-ecs-guankong-p-13": {"192.168.128.196", "10.110.160.15"},
	"10.110.160.16-calx-caic-lxgc-caic-202411745-ecs-ceshi-t-1": {"192.168.128.149", "10.110.160.16"},
	"10.110.160.2-calx-caic-lxgc-caic-202411745-ecs-gkbushuji-p-1": {"192.168.128.57", "10.110.160.2"},
	"10.110.160.3-calx-caic-lxgc-caic-202411745-ecs-guankong-p-1": {"192.168.128.46", "10.110.160.3"},
	"10.110.160.4-calx-caic-lxgc-caic-202411745-ecs-guankong-p-2": {"192.168.128.60", "10.110.160.4"},
	"10.110.160.5-calx-caic-lxgc-caic-202411745-ecs-guankong-p-3": {"192.168.128.169", "10.110.160.5"},
	"10.110.160.6-calx-caic-lxgc-caic-202411745-ecs-guankong-p-4": {"192.168.128.154", "10.110.160.6"},
	"10.110.160.7-calx-caic-lxgc-caic-202411745-ecs-guankong-p-5": {"192.168.128.176", "10.110.160.7"},
	"10.110.160.8-calx-caic-lxgc-caic-202411745-ecs-guankong-p-6": {"192.168.128.148", "10.110.160.8"},
	"10.110.160.9-calx-caic-lxgc-caic-202411745-ecs-guankong-p-7": {"192.168.128.65", "10.110.160.9"},
	"10.110.161.1-calx-caic-lxgc-caic-202411745-ecs-yewubushuji-p-1": {"192.168.129.36", "10.110.161.1"},
	"10.110.161.10-calx-caic-lxgc-caic-202411745-ecs-worker-p-9": {"192.168.130.161", "10.110.162.10"},
	"10.110.161.100-calx-caic-lxgc-caic-202411745-ecs-worker-p-80": {"192.168.129.140", "10.110.161.100"},
	"10.110.161.102-calx-caic-lxgc-caic-202411745-ecs-worker-p-81": {"192.168.129.151", "10.110.161.102"},
	"10.110.161.103-calx-caic-lxgc-caic-202411745-ecs-worker-p-82": {"192.168.129.99", "10.110.161.103"},
	"10.110.161.104-calx-caic-lxgc-caic-202411745-ecs-worker-p-83": {"192.168.129.136", "10.110.161.104"},
	"10.110.161.105-calx-caic-lxgc-caic-202411745-ecs-worker-p-84": {"192.168.129.81", "10.110.161.105"},
	"10.110.161.11-calx-caic-lxgc-caic-202411745-ecs-worker-p-10": {"192.168.129.193", "10.110.161.11"},
	"10.110.161.12-calx-caic-lxgc-caic-202411745-ecs-worker-p-11": {"192.168.129.222", "10.110.161.12"},
	"10.110.161.13-calx-caic-lxgc-caic-202411745-ecs-worker-p-12": {"192.168.129.174", "10.110.161.13"},
	"10.110.161.14-calx-caic-lxgc-caic-202411745-ecs-worker-p-13": {"192.168.129.248", "10.110.161.14"},
	"10.110.161.15-calx-caic-lxgc-caic-202411745-ecs-worker-p-14": {"192.168.129.216", "10.110.161.15"},
	"10.110.161.16-calx-caic-lxgc-caic-202411745-ecs-worker-p-15": {"192.168.129.254", "10.110.161.16"},
	"10.110.161.17-calx-caic-lxgc-caic-202411745-ecs-worker-p-16": {"192.168.129.117", "10.110.161.17"},
	"10.110.161.18-calx-caic-lxgc-caic-202411745-ecs-worker-p-17": {"192.168.129.137", "10.110.161.18"},
	"10.110.161.19-calx-caic-lxgc-caic-202411745-ecs-worker-p-18": {"192.168.129.144", "10.110.161.19"},
	"10.110.161.2-calx-caic-lxgc-caic-202411745-ecs-worker-p-1": {"192.168.129.251", "10.110.161.2"},
	"10.110.161.20-calx-caic-lxgc-caic-202411745-ecs-worker-p-19": {"192.168.129.242", "10.110.161.20"},
	"10.110.161.21-calx-caic-lxgc-caic-202411745-ecs-worker-p-20": {"192.168.129.27", "10.110.161.21"},
	"10.110.161.22-calx-caic-lxgc-caic-202411745-ecs-worker-p-21": {"192.168.129.189", "10.110.161.22"},
	"10.110.161.23-calx-caic-lxgc-caic-202411745-ecs-worker-p-22": {"192.168.129.170", "10.110.161.23"},
	"10.110.161.24-calx-caic-lxgc-caic-202411745-ecs-worker-p-23": {"192.168.129.192", "10.110.161.24"},
	"10.110.161.25-calx-caic-lxgc-caic-202411745-ecs-worker-p-24": {"192.168.129.116", "10.110.161.25"},
	"10.110.161.26-calx-caic-lxgc-caic-202411745-ecs-worker-p-25": {"192.168.129.160", "10.110.161.26"},
	"10.110.161.27-calx-caic-lxgc-caic-202411745-ecs-worker-p-26": {"192.168.129.62", "10.110.161.27"},
	"10.110.161.28-calx-caic-lxgc-caic-202411745-ecs-worker-p-27": {"192.168.129.88", "10.110.161.28"},
	"10.110.161.29-calx-caic-lxgc-caic-202411745-ecs-worker-p-28": {"192.168.129.241", "10.110.161.29"},
	"10.110.161.3-calx-caic-lxgc-caic-202411745-ecs-worker-p-2": {"192.168.129.146", "10.110.161.3"},
	"10.110.161.30-calx-caic-lxgc-caic-202411745-ecs-worker-p-29": {"192.168.129.178", "10.110.161.30"},
	"10.110.161.31-calx-caic-lxgc-caic-202411745-ecs-worker-p-30": {"192.168.129.49", "10.110.161.31"},
	"10.110.161.32-calx-caic-lxgc-caic-202411745-ecs-worker-p-31": {"192.168.129.84", "10.110.161.32"},
	"10.110.161.33-calx-caic-lxgc-caic-202411745-ecs-worker-p-32": {"192.168.129.143", "10.110.161.33"},
	"10.110.161.34-calx-caic-lxgc-caic-202411745-ecs-worker-p-33": {"192.168.129.131", "10.110.161.34"},
	"10.110.161.35-calx-caic-lxgc-caic-202411745-ecs-worker-p-34": {"192.168.129.91", "10.110.161.35"},
	"10.110.161.36-calx-caic-lxgc-caic-202411745-ecs-worker-p-35": {"192.168.129.48", "10.110.161.36"},
	"10.110.161.37-calx-caic-lxgc-caic-202411745-ecs-worker-p-36": {"192.168.129.53", "10.110.161.37"},
	"10.110.161.38-calx-caic-lxgc-caic-202411745-ecs-worker-p-37": {"192.168.129.239", "10.110.161.38"},
	"10.110.161.39-calx-caic-lxgc-caic-202411745-ecs-worker-p-38": {"192.168.129.74", "10.110.161.39"},
	"10.110.161.4-calx-caic-lxgc-caic-202411745-ecs-worker-p-3": {"192.168.129.179", "10.110.161.4"},
	"10.110.161.40-calx-caic-lxgc-caic-202411745-ecs-worker-p-39": {"192.168.129.56", "10.110.161.40"},
	"10.110.161.41-calx-caic-lxgc-caic-202411745-ecs-worker-p-40": {"192.168.129.113", "10.110.161.41"},
	"10.110.161.42-calx-caic-lxgc-caic-202411745-ecs-worker-p-41": {"192.168.129.147", "10.110.161.42"},
	"10.110.161.43-calx-caic-lxgc-caic-202411745-ecs-worker-p-42": {"192.168.129.205", "10.110.161.43"},
	"10.110.161.44-calx-caic-lxgc-caic-202411745-ecs-worker-p-43": {"192.168.129.33", "10.110.161.44"},
	"10.110.161.5-calx-caic-lxgc-caic-202411745-ecs-worker-p-4": {"192.168.129.197", "10.110.161.5"},
	"10.110.161.6-calx-caic-lxgc-caic-202411745-ecs-worker-p-5": {"192.168.129.95", "10.110.161.6"},
	"10.110.161.61-calx-caic-lxgc-caic-202411745-ecs-worker-p-44": {"192.168.129.59", "10.110.161.61"},
	"10.110.161.62-calx-caic-lxgc-caic-202411745-ecs-worker-p-45": {"192.168.129.57", "10.110.161.62"},
	"10.110.161.63-calx-caic-lxgc-caic-202411745-ecs-worker-p-46": {"192.168.129.83", "10.110.161.63"},
	"10.110.161.64-calx-caic-lxgc-caic-202411745-ecs-worker-p-47": {"192.168.129.114", "10.110.161.64"},
	"10.110.161.65-calx-caic-lxgc-caic-202411745-ecs-worker-p-48": {"192.168.129.215", "10.110.161.65"},
	"10.110.161.66-calx-caic-lxgc-caic-202411745-ecs-worker-p-49": {"192.168.129.194", "10.110.161.66"},
	"10.110.161.67-calx-caic-lxgc-caic-202411745-ecs-worker-p-50": {"192.168.129.129", "10.110.161.67"},
	"10.110.161.68-calx-caic-lxgc-caic-202411745-ecs-worker-p-51": {"192.168.129.253", "10.110.161.68"},
	"10.110.161.69-calx-caic-lxgc-caic-202411745-ecs-worker-p-52": {"192.168.129.54", "10.110.161.69"},
	"10.110.161.7-calx-caic-lxgc-caic-202411745-ecs-worker-p-6": {"192.168.129.20", "10.110.161.7"},
	"10.110.161.70-calx-caic-lxgc-caic-202411745-ecs-worker-p-53": {"192.168.129.217", "10.110.161.70"},
	"10.110.161.71-calx-caic-lxgc-caic-202411745-ecs-worker-p-54": {"192.168.129.121", "10.110.161.71"},
	"10.110.161.72-calx-caic-lxgc-caic-202411745-ecs-worker-p-55": {"192.168.129.225", "10.110.161.72"},
	"10.110.161.73-calx-caic-lxgc-caic-202411745-ecs-worker-p-56": {"192.168.129.132", "10.110.161.73"},
	"10.110.161.74-calx-caic-lxgc-caic-202411745-ecs-worker-p-57": {"192.168.129.50", "10.110.161.74"},
	"10.110.161.75-calx-caic-lxgc-caic-202411745-ecs-worker-p-58": {"192.168.129.232", "10.110.161.75"},
	"10.110.161.76-calx-caic-lxgc-caic-202411745-ecs-worker-p-59": {"192.168.129.31", "10.110.161.76"},
	"10.110.161.77-calx-caic-lxgc-caic-202411745-ecs-worker-p-60": {"192.168.129.110", "10.110.161.77"},
	"10.110.161.78-calx-caic-lxgc-caic-202411745-ecs-worker-p-61": {"192.168.129.180", "10.110.161.78"},
	"10.110.161.79-calx-caic-lxgc-caic-202411745-ecs-worker-p-62": {"192.168.129.149", "10.110.161.79"},
	"10.110.161.8-calx-caic-lxgc-caic-202411745-ecs-worker-p-7": {"192.168.129.34", "10.110.161.8"},
	"10.110.161.80-calx-caic-lxgc-caic-202411745-ecs-worker-p-63": {"192.168.129.100", "10.110.161.80"},
	"10.110.161.81-calx-caic-lxgc-caic-202411745-ecs-worker-p-64": {"192.168.129.6", "10.110.161.81"},
	"10.110.161.82-calx-caic-lxgc-caic-202411745-ecs-worker-p-65": {"192.168.129.23", "10.110.161.82"},
	"10.110.161.83-calx-caic-lxgc-caic-202411745-ecs-worker-p-66": {"192.168.129.246", "10.110.161.83"},
	"10.110.161.84-calx-caic-lxgc-caic-202411745-ecs-worker-p-67": {"192.168.129.45", "10.110.161.84"},
	"10.110.161.85-calx-caic-lxgc-caic-202411745-ecs-worker-p-68": {"192.168.129.252", "10.110.161.85"},
	"10.110.161.86-calx-caic-lxgc-caic-202411745-ecs-worker-p-69": {"192.168.129.175", "10.110.161.86"},
	"10.110.161.87-calx-caic-lxgc-caic-202411745-ecs-worker-p-70": {"192.168.129.87", "10.110.161.87"},
	"10.110.161.89-calx-caic-lxgc-caic-202411745-ecs-worker-p-71": {"192.168.129.19", "10.110.161.89"},
	"10.110.161.9-calx-caic-lxgc-caic-202411745-ecs-worker-p-8": {"192.168.129.67", "10.110.161.9"},
	"10.110.161.90-calx-caic-lxgc-caic-202411745-ecs-worker-p-72": {"192.168.129.249", "10.110.161.90"},
	"10.110.161.91-calx-caic-lxgc-caic-202411745-ecs-worker-p-73": {"192.168.129.236", "10.110.161.91"},
	"10.110.161.92-calx-caic-lxgc-caic-202411745-ecs-worker-p-74": {"192.168.129.190", "10.110.161.92"},
	"10.110.161.93-calx-caic-lxgc-caic-202411745-ecs-worker-p-75": {"192.168.129.70", "10.110.161.93"},
	"10.110.161.94-calx-caic-lxgc-caic-202411745-ecs-worker-p-76": {"192.168.129.2", "10.110.161.94"},
	"10.110.161.95-calx-caic-lxgc-caic-202411745-ecs-worker-p-77": {"192.168.129.15", "10.110.161.95"},
	"10.110.161.97-calx-caic-lxgc-caic-202411745-ecs-worker-p-78": {"192.168.129.198", "10.110.161.97"},
	"10.110.161.99-calx-caic-lxgc-caic-202411745-ecs-worker-p-79": {"192.168.129.16", "10.110.161.99"},
	"10.110.162.1-calx-caic-lxgc-caic-202411745-ecs-midbushuji-p-1": {"192.168.130.51", "10.110.162.1"},
	"10.110.162.11-calx-caic-lxgc-caic-202411745-ecs-middle-p-10": {"192.168.130.45", "10.110.162.11"},
	"10.110.162.12-calx-caic-lxgc-caic-202411745-ecs-middle-p-11": {"192.168.130.124", "10.110.162.12"},
	"10.110.162.13-calx-caic-lxgc-caic-202411745-ecs-middle-p-12": {"192.168.130.152", "10.110.162.13"},
	"10.110.162.14-calx-caic-lxgc-caic-202411745-ecs-middle-p-13": {"192.168.130.20", "10.110.162.14"},
	"10.110.162.15-calx-caic-lxgc-caic-202411745-ecs-middle-p-14": {"192.168.130.109", "10.110.162.15"},
	"10.110.162.16-calx-caic-lxgc-caic-202411745-ecs-middle-p-15": {"192.168.130.230", "10.110.162.16"},
	"10.110.162.17-calx-caic-lxgc-caic-202411745-ecs-middle-p-16": {"192.168.130.201", "10.110.162.17"},
	"10.110.162.18-calx-caic-lxgc-caic-202411745-ecs-middle-p-17": {"192.168.130.120", "10.110.162.18"},
	"10.110.162.19-calx-caic-lxgc-caic-202411745-ecs-middle-p-18": {"192.168.130.112", "10.110.162.19"},
	"10.110.162.2-calx-caic-lxgc-caic-202411745-ecs-middle-p-1": {"192.168.130.236", "10.110.162.2"},
	"10.110.162.20-calx-caic-lxgc-caic-202411745-ecs-middle-p-19": {"192.168.130.6", "10.110.162.20"},
	"10.110.162.21-calx-caic-lxgc-caic-202411745-ecs-middle-p-20": {"192.168.130.4", "10.110.162.21"},
	"10.110.162.22-calx-caic-lxgc-caic-202411745-ecs-middle-p-21": {"192.168.130.168", "10.110.162.22"},
	"10.110.162.23-calx-caic-lxgc-caic-202411745-ecs-middle-p-22": {"192.168.130.127", "10.110.162.23"},
	"10.110.162.23-gdc-caic-202411745-ecs-worker-p-8": {"192.168.130.127", "10.110.162.23"},
	"10.110.162.24-calx-caic-lxgc-caic-202411745-ecs-middle-p-23": {"192.168.130.232", "10.110.162.24"},
	"10.110.162.24-gdc-caic-202411745-ecs-worker-p-9": {"192.168.130.232", "10.110.162.24"},
	"10.110.162.25-calx-caic-lxgc-caic-202411745-ecs-middle-p-22": {"192.168.130.144", "10.110.162.25"},
	"10.110.162.25-calx-caic-lxgc-caic-202411745-ecs-middle-p-24": {"192.168.130.144", "10.110.162.25"},
	"10.110.162.26-calx-caic-lxgc-caic-202411745-ecs-middle-p-23": {"192.168.130.153", "10.110.162.26"},
	"10.110.162.26-calx-caic-lxgc-caic-202411745-ecs-middle-p-25": {"192.168.130.153", "10.110.162.26"},
	"10.110.162.27-calx-caic-lxgc-caic-202411745-ecs-middle-p-26": {"192.168.130.36", "10.110.162.27"},
	"10.110.162.28-calx-caic-lxgc-caic-202411745-ecs-middle-p-27": {"192.168.130.26", "10.110.162.28"},
	"10.110.162.29-calx-caic-lxgc-caic-202411745-ecs-middle-p-28": {"192.168.130.140", "10.110.162.29"},
	"10.110.162.3-calx-caic-lxgc-caic-202411745-ecs-middle-p-2": {"192.168.130.17", "10.110.162.3"},
	"10.110.162.30-calx-caic-lxgc-caic-202411745-ecs-middle-p-29": {"192.168.130.181", "10.110.162.30"},
	"10.110.162.31-calx-caic-lxgc-caic-202411745-ecs-middle-p-30": {"192.168.130.155", "10.110.162.31"},
	"10.110.162.32-calx-caic-lxgc-caic-202411745-ecs-middle-p-31": {"192.168.130.225", "10.110.162.32"},
	"10.110.162.33-calx-caic-lxgc-caic-202411745-ecs-middle-p-32": {"192.168.130.194", "10.110.162.33"},
	"10.110.162.34-calx-caic-lxgc-caic-202411745-ecs-middle-p-33": {"192.168.130.143", "10.110.162.34"},
	"10.110.162.35-calx-caic-lxgc-caic-202411745-ecs-middle-p-34": {"192.168.130.23", "10.110.162.35"},
	"10.110.162.36-calx-caic-lxgc-caic-202411745-ecs-middle-p-35": {"192.168.130.132", "10.110.162.36"},
	"10.110.162.4-calx-caic-lxgc-caic-202411745-ecs-middle-p-3": {"192.168.130.61", "10.110.162.4"},
	"10.110.162.5-calx-caic-lxgc-caic-202411745-ecs-middle-p-4": {"192.168.130.174", "10.110.162.5"},
	"10.110.162.6-calx-caic-lxgc-caic-202411745-ecs-middle-p-5": {"192.168.130.70", "10.110.162.6"},
	"10.110.162.7-calx-caic-lxgc-caic-202411745-ecs-middle-p-6": {"192.168.130.129", "10.110.162.7"},
	"10.110.162.8-calx-caic-lxgc-caic-202411745-ecs-middle-p-7": {"192.168.130.84", "10.110.162.8"},
	"10.110.162.9-calx-caic-lxgc-caic-202411745-ecs-middle-p-8": {"192.168.130.59", "10.110.162.9"},
	"10.110.163.1-calx-caic-lxgc-caic-202411745-ecs-dbsbushuji-p-1": {"192.168.131.108", "10.110.163.1"},
	"10.110.163.10-calx-caic-lxgc-caic-202411745-ecs-dbs-p-13": {"192.168.131.31", "10.110.163.10"},
	"10.110.163.11-calx-caic-lxgc-caic-202411745-ecs-dbs-p-14": {"192.168.131.82", "10.110.163.11"},
	"10.110.163.12-calx-caic-lxgc-caic-202411745-ecs-dbs-p-15": {"192.168.131.184", "10.110.163.12"},
	"10.110.163.13-calx-caic-lxgc-caic-202411745-ecs-dbs-p-16": {"192.168.131.195", "10.110.163.13"},
	"10.110.163.14-calx-caic-lxgc-caic-202411745-ecs-dbs-p-17": {"192.168.131.89", "10.110.163.14"},
	"10.110.163.15-calx-caic-lxgc-caic-202411745-ecs-dbs-p-8": {"192.168.131.48", "10.110.163.15"},
	"10.110.163.16-calx-caic-lxgc-caic-202411745-ecs-dbs-p-9": {"192.168.131.183", "10.110.163.16"},
	"10.110.163.17-calx-caic-lxgc-caic-202411745-ecs-dbs-p-10": {"192.168.131.115", "10.110.163.17"},
	"10.110.163.18-calx-caic-lxgc-caic-202411745-ecs-dbs-p-11": {"192.168.131.6", "10.110.163.18"},
	"10.110.163.19-calx-caic-lxgc-caic-202411745-ecs-dbs-p-18": {"192.168.131.4", "10.110.163.19"},
	"10.110.163.2-calx-caic-lxgc-caic-202411745-ecs-dbs-p-1": {"192.168.131.168", "10.110.163.2"},
	"10.110.163.20-calx-caic-lxgc-caic-202411745-ecs-dbs-p-19": {"192.168.131.238", "10.110.163.20"},
	"10.110.163.21-calx-caic-lxgc-caic-202411745-ecs-dbs-p-20": {"192.168.131.219", "10.110.163.21"},
	"10.110.163.22-calx-caic-lxgc-caic-202411745-ecs-dbs-p-21": {"192.168.131.26", "10.110.163.22"},
	"10.110.163.23-calx-caic-lxgc-caic-202411745-ecs-dbs-p-22": {"192.168.131.201", "10.110.163.23"},
	"10.110.163.24-calx-caic-lxgc-caic-202411745-ecs-dbs-p-23": {"192.168.131.3", "10.110.163.24"},
	"10.110.163.3-calx-caic-lxgc-caic-202411745-ecs-dbs-p-2": {"192.168.131.9", "10.110.163.3"},
	"10.110.163.4-calx-caic-lxgc-caic-202411745-ecs-dbs-p-3": {"192.168.131.24", "10.110.163.4"},
	"10.110.163.5-calx-caic-lxgc-caic-202411745-ecs-dbs-p-4": {"192.168.131.90", "10.110.163.5"},
	"10.110.163.6-calx-caic-lxgc-caic-202411745-ecs-dbs-p-5": {"192.168.131.13", "10.110.163.6"},
	"10.110.163.7-calx-caic-lxgc-caic-202411745-ecs-dbs-p-6": {"192.168.131.11", "10.110.163.7"},
	"10.110.163.8-calx-caic-lxgc-caic-202411745-ecs-dbs-p-7": {"192.168.131.156", "10.110.163.8"},
	"10.110.163.9-calx-caic-lxgc-caic-202411745-ecs-dbs-p-12": {"192.168.131.47", "10.110.163.9"},
	"10.110.164.1-calx-caic-lxgc-aps-202306215-ecs-node-p-1": {"192.168.132.216", "10.110.164.1"},
	"10.110.164.10-calx-caic-lxgc-mes-202304932-ecs-node-p-8": {"192.168.132.200", "10.110.164.10"},
	"10.110.164.11-calx-caic-lxgc-mes-202304932-ecs-node-p-9": {"192.168.132.49", "10.110.164.11"},
	"10.110.164.12-calx-caic-lxgc-mes-202304932-ecs-node-p-10": {"192.168.132.225", "10.110.164.12"},
	"10.110.164.13-calx-caic-lxgc-mes-202304932-ecs-node-p-11": {"192.168.132.81", "10.110.164.13"},
	"10.110.164.131-gdc-caic-lxgc-sab-202411900-ecs-test-p-1": {"192.168.132.195", "10.110.160.131"},
	"10.110.164.14-calx-caic-lxgc-mes-202304932-ecs-node-p-12": {"192.168.132.235", "10.110.164.14"},
	"10.110.164.15-calx-caic-lxgc-mes-202304932-ecs-node-p-13": {"192.168.132.146", "10.110.164.15"},
	"10.110.164.16-calx-caic-lxgc-iot-202305618-ecs-db-p-1": {"192.168.132.118", "10.110.164.16"},
	"10.110.164.17-calx-caic-lxgc-iot-202305618-ecs-db-p-2": {"192.168.132.10", "10.110.164.17"},
	"10.110.164.18-calx-caic-lxgc-iot-202305618-ecs-node-p-3": {"192.168.132.12", "10.110.164.18"},
	"10.110.164.19-calx-caic-lxgc-iot-202305618-ecs-node-p-4": {"192.168.132.35", "10.110.164.19"},
	"10.110.164.2-calx-caic-lxgc-aps-202306215-ecs-node-p-2": {"192.168.132.174", "10.110.164.2"},
	"10.110.164.20-calx-caic-lxgc-iot-202305618-ecs-node-p-5": {"192.168.132.185", "10.110.164.20"},
	"10.110.164.200-calx-caic-lxgc-asm-202542528-ecs-WEB-p-1": {"192.168.132.64", "10.110.164.200"},
	"10.110.164.201-calx-caic-lxgc-asm-202542528-ecs-WEB-p-2": {"192.168.132.160", "10.110.164.201"},
	"10.110.164.202-calx-caic-lxgc-piss-202542528-ecs-app-p-1": {"192.168.132.33", "10.110.164.202"},
	"10.110.164.202-gdc-caic-lxgc-piss-202542528-ecs-app-p-1": {"192.168.132.33", "10.110.164.202"},
	"10.110.164.203-calx-caic-lxgc-pics-202542528-ecs-app-p-1": {"192.168.132.98", "10.110.164.203"},
	"10.110.164.204-calx-caic-lxgc-pics-202542528-ecs-app-p-2": {"192.168.132.84", "10.110.164.204"},
	"10.110.164.204-calx-caic-lxgc-pics-202542528-ecs-web-d-2": {"192.168.132.3", "10.110.164.204"},
	"10.110.164.205-calx-caic-lxgc-pics-202542528-ecs-app-p-3": {"192.168.132.194", "10.110.164.205"},
	"10.110.164.206-calx-caic-lxgc-pics-202542528-ecs-app-p-4": {"192.168.132.186", "10.110.164.206"},
	"10.110.164.207-calx-caic-lxgc-pics-202542528-ecs-app-p-5": {"192.168.132.100", "10.110.164.207"},
	"10.110.164.207-gdc-caic-lxgc-pics-202542528-ecs-web-d-5": {"192.168.132.252", "10.110.164.207"},
	"10.110.164.208-calx-caic-lxgc-pics-202542528-ecs-app-p-6": {"192.168.132.229", "10.110.164.208"},
	"10.110.164.208-gdc-caic-lxgc-pics-202542528-ecs-web-d-6": {"192.168.132.48", "10.110.164.208"},
	"10.110.164.21-calx-caic-lxgc-iot-202305618-ecs-node-p-6": {"192.168.132.180", "10.110.164.21"},
	"10.110.164.210-gdc-caic-caic-ted-202411745-ecs-kylinjx-t-1": {"192.168.132.5", "10.110.164.210"},
	"10.110.164.22-calx-caic-lxgc-iot-202305618-ecs-node-p-7": {"192.168.132.17", "10.110.164.22"},
	"10.110.164.23-calx-caic-lxgc-iot-202305618-ecs-node-p-8": {"192.168.132.14", "10.110.164.23"},
	"10.110.164.24-calx-caic-lxgc-iot-202305618-ecs-node-p-9": {"192.168.132.246", "10.110.164.24"},
	"10.110.164.25-calx-caic-lxgc-iot-202305618-ecs-node-p-10": {"192.168.132.152", "10.110.164.25"},
	"10.110.164.26-calx-caic-lxgc-iot-202305618-ecs-node-p-11": {"192.168.132.108", "10.110.164.26"},
	"10.110.164.27-calx-caic-lxgc-iot-202305618-ecs-node-p-12": {"192.168.132.222", "10.110.164.27"},
	"10.110.164.28-calx-caic-lxgc-iot-202305618-ecs-node-p-13": {"192.168.132.183", "10.110.164.28"},
	"10.110.164.29-calx-caic-lxgc-iot-202305618-ecs-node-p-14": {"192.168.132.93", "10.110.164.29"},
	"10.110.164.3-calx-caic-lxgc-mes-202304932-ecs-db-p-1": {"192.168.132.19", "10.110.164.3"},
	"10.110.164.30-calx-caic-lxgc-iot-202305618-ecs-node-p-15": {"192.168.132.74", "10.110.164.30"},
	"10.110.164.31-calx-caic-lxgc-iot-202305618-ecs-node-p-16": {"192.168.132.241", "10.110.164.31"},
	"10.110.164.32-calx-caic-lxgc-iot-202305618-ecs-node-p-17": {"192.168.132.189", "10.110.164.32"},
	"10.110.164.33-calx-caic-lxgc-iot-202305618-ecs-node-p-18": {"192.168.132.131", "10.110.164.33"},
	"10.110.164.34-calx-caic-lxgc-iot-202305618-ecs-node-p-19": {"192.168.132.155", "10.110.164.34"},
	"10.110.164.35-calx-caic-lxgc-iot-202305618-ecs-node-p-20": {"192.168.132.220", "10.110.164.35"},
	"10.110.164.36-calx-caic-lxgc-iot-202305618-ecs-node-p-21": {"192.168.132.166", "10.110.164.36"},
	"10.110.164.37-calx-caic-lxgc-iot-202305618-ecs-node-p-22": {"192.168.132.116", "10.110.164.37"},
	"10.110.164.38-calx-caic-lxgc-iot-202305618-ecs-node-p-23": {"192.168.132.113", "10.110.164.38"},
	"10.110.164.39-calx-caic-lxgc-iot-202305618-ecs-node-p-24": {"192.168.132.86", "10.110.164.39"},
	"10.110.164.4-calx-caic-lxgc-mes-202304932-ecs-db-p-2": {"192.168.132.91", "10.110.164.4"},
	"10.110.164.40-calx-caic-lxgc-iot-202305618-ecs-node-p-25": {"192.168.132.144", "10.110.164.40"},
	"10.110.164.44-calx-caic-lxgc-caic-202411900-ecs-jianhuo-t-1": {"192.168.132.83", "10.110.164.44"},
	"10.110.164.44-lxgc-caic-lxgc-caic-202411900-ecs-jianhuo-t-1": {"192.168.132.83", "10.110.164.44"},
	"10.110.164.45-calx-caic-lxgc-caic-202411900-ecs-jianhuo-t-2": {"192.168.132.169", "10.110.164.45"},
	"10.110.164.45-lxgc-caic-lxgc-caic-202411900-ecs-jianhuo-t-2": {"192.168.132.169", "10.110.164.45"},
	"10.110.164.46-calx-caic-lxgc-mes-202304931-ecs-node-p-14": {"192.168.132.209", "10.110.164.46"},
	"10.110.164.46-calx-caic-lxgc-mes-202304931-ecs-node-p-31": {"192.168.132.209", "10.110.164.46"},
	"10.110.164.47-calx-caic-lxgc-mos-63130-ecs-app-p-1": {"192.168.132.145", "10.110.164.47"},
	"10.110.164.48-calx-caic-lxgc-szls-202539953-ecs-db-p-1": {"192.168.132.114", "10.110.164.48"},
	"10.110.164.49-calx-caic-lxgc-szls-202539953-ecs-db-p-2": {"192.168.132.210", "10.110.164.49"},
	"10.110.164.5-calx-caic-lxgc-mes-202304932-ecs-db-p-3": {"192.168.132.206", "10.110.164.5"},
	"10.110.164.50-calx-caic-lxgc-ums-63130-ecs-DB-p-1": {"192.168.132.162", "10.110.164.50"},
	"10.110.164.50-gdc-caic-lxgc-ums-63130-ecs-DB-p-1": {"192.168.132.162", "10.110.164.50"},
	"10.110.164.51-calx-caic-lxgc-szls-202539953-ecs-app-p-1": {"192.168.132.234", "10.110.164.51"},
	"10.110.164.51-gdc-caic-lxgc-szls-202539953-ecs-app-p-1": {"192.168.132.234", "10.110.164.51"},
	"10.110.164.52-calx-caic-lxgc-szls-202539953-ecs-app-p-2": {"192.168.132.53", "10.110.164.52"},
	"10.110.164.52-gdc-caic-lxgc-szls-202539953-ecs-app-p-2": {"192.168.132.53", "10.110.164.52"},
	"10.110.164.53-calx-caic-lxgc-szls-202539953-ecs-app-p-3": {"192.168.132.51", "10.110.164.53"},
	"10.110.164.53-gdc-caic-lxgc-szls-202539953-ecs-app-p-3": {"192.168.132.51", "10.110.164.53"},
	"10.110.164.54-calx-caic-lxgc-szls-202539953-ecs-app-p-4": {"192.168.132.127", "10.110.164.54"},
	"10.110.164.54-gdc-caic-lxgc-szls-202539953-ecs-app-p-4": {"192.168.132.127", "10.110.164.54"},
	"10.110.164.55-calx-caic-lxgc-szls-202539953-ecs-app-p-5": {"192.168.132.156", "10.110.164.55"},
	"10.110.164.55-gdc-caic-lxgc-szls-202539953-ecs-app-p-5": {"192.168.132.156", "10.110.164.55"},
	"10.110.164.56-calx-caic-lxgc-szls-202539953-ecs-app-p-6": {"192.168.132.228", "10.110.164.56"},
	"10.110.164.56-gdc-caic-lxgc-szls-202539953-ecs-app-p-6": {"192.168.132.228", "10.110.164.56"},
	"10.110.164.57-calx-caic-lxgc-szls-202539953-ecs-app-p-7": {"192.168.132.79", "10.110.164.57"},
	"10.110.164.57-gdc-caic-lxgc-szls-202539953-ecs-app-p-7": {"192.168.132.79", "10.110.164.57"},
	"10.110.164.58-calx-caic-lxgc-szls-202539953-ecs-app-p-8": {"192.168.132.123", "10.110.164.58"},
	"10.110.164.58-gdc-caic-lxgc-szls-202539953-ecs-app-p-8": {"192.168.132.123", "10.110.164.58"},
	"10.110.164.59-calx-caic-lxgc-szls-202539953-ecs-app-p-9": {"192.168.132.15", "10.110.164.59"},
	"10.110.164.59-gdc-caic-lxgc-szls-202539953-ecs-app-p-9": {"192.168.132.15", "10.110.164.59"},
	"10.110.164.6-calx-caic-lxgc-mes-202304932-ecs-db-p-4": {"192.168.132.29", "10.110.164.6"},
	"10.110.164.60-calx-caic-lxgc-szls-202539953-ecs-app-p-10": {"192.168.132.172", "10.110.164.60"},
	"10.110.164.60-gdc-caic-lxgc-szls-202539953-ecs-app-p-10": {"192.168.132.172", "10.110.164.60"},
	"10.110.164.61-calx-caic-lxgc-szls-202539953-ecs-app-p-1": {"192.168.132.106", "10.110.164.61"},
	"10.110.164.62-calx-caic-lxgc-szls-202539953-ecs-app-p-2": {"192.168.132.226", "10.110.164.62"},
	"10.110.164.62-gdc-caic-lxgc-szls-202539953-ecs-app-p-2": {"192.168.132.226", "10.110.164.62"},
	"10.110.164.63-gdc-lxgc-bi-202539953-ecs-app-p-1": {"192.168.132.126", "10.110.164.63"},
	"10.110.164.64-gdc-caic-lxgc-bi-202539953-ecs-app-p-1": {"192.168.132.96", "10.110.164.64"},
	"10.110.164.65-gdc-caic-lxgc-bi-202539953-ecs-app-p-2": {"192.168.132.251", "10.110.164.65"},
	"10.110.164.66-calx-caic-lxgc-acs-202108290-ecs-app-p-1": {"192.168.132.147", "10.110.164.66"},
	"10.110.164.66-gdc-caic-lxgc-acs-202108290-ecs-app-p-1": {"192.168.132.147", "10.110.164.66"},
	"10.110.164.67-calx-caic-lxgc-acs-202108290-ecs-db-p-1": {"192.168.132.248", "10.110.164.67"},
	"10.110.164.67-gdc-caic-lxgc-acs-202108290-ecs-db-p-1": {"192.168.132.248", "10.110.164.67"},
	"10.110.164.68-calx-caic-lxgc-acs-202108290-ecs-file-p-1": {"192.168.132.112", "10.110.164.68"},
	"10.110.164.68-gdc-caic-lxgc-acs-202108290-ecs-file-p-1": {"192.168.132.112", "10.110.164.68"},
	"10.110.164.69-calx-caic-lxgc-acs-202108290-ecs-app-d-1": {"192.168.132.8", "10.110.164.69"},
	"10.110.164.69-gdc-caic-lxgc-acs-202108290-ecs-app-d-1": {"192.168.132.8", "10.110.164.69"},
	"10.110.164.7-calx-caic-lxgc-mes-202304932-ecs-node-p-5": {"192.168.132.182", "10.110.164.7"},
	"10.110.164.70-calx-caic-lxgc-dvs-202539953-ecs-app-p-1": {"192.168.132.34", "10.110.164.70"},
	"10.110.164.70-gdc-caic-lxgc-dvs-202539953-ecs-app-p-1": {"192.168.132.34", "10.110.164.70"},
	"10.110.164.71-calx-caic-lxgc-dvs-202539953-ecs-app-p-2": {"192.168.132.177", "10.110.164.71"},
	"10.110.164.71-gdc-caic-lxgc-dvs-202539953-ecs-app-p-2": {"192.168.132.177", "10.110.164.71"},
	"10.110.164.72-calx-caic-lxgc-fdws-202539947-ecs-app-p-1": {"192.168.132.207", "10.110.164.72"},
	"10.110.164.72-gdc-caic-lxgc-fdws-202539947-ecs-app-p-1": {"192.168.132.207", "10.110.164.72"},
	"10.110.164.73-calx-caic-lxgc-fdws-202539947-ecs-app-p-2": {"192.168.132.111", "10.110.164.73"},
	"10.110.164.73-gdc-caic-lxgc-fdws-202539947-ecs-app-p-2": {"192.168.132.111", "10.110.164.73"},
	"10.110.164.74-calx-caic-lxgc-fdws-202539947-ecs-app-p-3": {"192.168.132.4", "10.110.164.74"},
	"10.110.164.74-gdc-caic-lxgc-fdws-202539947-ecs-app-p-3": {"192.168.132.4", "10.110.164.74"},
	"10.110.164.75-calx-caic-lxgc-fdws-202539947-ecs-app-p-4": {"192.168.132.243", "10.110.164.75"},
	"10.110.164.75-gdc-caic-lxgc-fdws-202539947-ecs-app-p-4": {"192.168.132.243", "10.110.164.75"},
	"10.110.164.76-calx-caic-lxgc-fdws-202539947-ecs-app-p-5": {"192.168.132.6", "10.110.164.76"},
	"10.110.164.76-gdc-caic-lxgc-fdws-202539947-ecs-app-p-5": {"192.168.132.6", "10.110.164.76"},
	"10.110.164.77-calx-caic-lxgc-fdws-202539947-ecs-app-p-6": {"192.168.132.238", "10.110.164.77"},
	"10.110.164.77-gdc-caic-lxgc-fdws-202539947-ecs-app-p-6": {"192.168.132.238", "10.110.164.77"},
	"10.110.164.78-calx-caic-lxgc-fdws-202539947-ecs-app-p-7": {"192.168.132.54", "10.110.164.78"},
	"10.110.164.78-gdc-caic-lxgc-fdws-202539947-ecs-app-p-7": {"192.168.132.54", "10.110.164.78"},
	"10.110.164.79-calx-caic-lxgc-fdws-202539947-ecs-app-p-8": {"192.168.132.23", "10.110.164.79"},
	"10.110.164.79-gdc-caic-lxgc-fdws-202539947-ecs-app-p-8": {"192.168.132.23", "10.110.164.79"},
	"10.110.164.8-calx-caic-lxgc-mes-202304932-ecs-node-p-6": {"192.168.132.89", "10.110.164.8"},
	"10.110.164.80-calx-caic-lxgc-fdws-202539947-ecs-app-p-9": {"192.168.132.82", "10.110.164.80"},
	"10.110.164.80-gdc-caic-lxgc-fdws-202539947-ecs-app-p-9": {"192.168.132.82", "10.110.164.80"},
	"10.110.164.81-calx-caic-lxgc-api-202210716-ecs-mongodb-p-1": {"192.168.132.72", "10.110.164.81"},
	"10.110.164.81-gdc-caic-lxgc-api-2022107160-ecs-mongodb-p-1": {"192.168.132.72", "10.110.164.81"},
	"10.110.164.82-calx-caic-lxgc-api-202210716-ecs-mongodb-p-2": {"192.168.132.165", "10.110.164.82"},
	"10.110.164.82-gdc-caic-lxgc-api-2022107160-ecs-mongodb-p-2": {"192.168.132.165", "10.110.164.82"},
	"10.110.164.83-calx-caic-lxgc-api-202210716-ecs-mongodb-p-3": {"192.168.132.52", "10.110.164.83"},
	"10.110.164.83-gdc-caic-lxgc-api-2022107160-ecs-mongodb-p-3": {"192.168.132.52", "10.110.164.83"},
	"10.110.164.84-calx-caic-lxgc-dems-58001-ecs-db-p-1": {"192.168.132.50", "10.110.164.84"},
	"10.110.164.85-calx-caic-lxgc-dems-58001-ecs-web-p-1": {"192.168.132.56", "10.110.164.85"},
	"10.110.164.86-calx-caic-lxgc-dems-58001-ecs-db-p-1": {"192.168.132.221", "10.110.164.86"},
	"10.110.164.87-calx-caic-lxgc-dems-58001-ecs-db-p-1": {"192.168.132.171", "10.110.164.87"},
	"10.110.164.88-calx-caic-lxgc-dems-58001-ecs-db-p-1": {"192.168.132.240", "10.110.164.88"},
	"10.110.164.89-calx-caic-lxgc-acs-202108290-ecs-app-p-1": {"192.168.132.107", "10.110.164.89"},
	"10.110.164.9-calx-caic-lxgc-mes-202304932-ecs-node-p-7": {"192.168.132.237", "10.110.164.9"},
	"10.110.164.90-calx-caic-lxgc-attendance-202539953-ecs-app-p-1": {"192.168.132.135", "10.110.164.90"},
	"10.110.164.91-calx-caic-lxgc-lms-61743-ecs-node-p-1": {"192.168.132.196", "10.110.164.91"},
	"10.110.164.92-gdc-caic-lxgc-sab-202539953-ecs-app-p-1": {"192.168.132.214", "10.110.164.92"},
	"10.110.164.93-gdc-caic-lxgc-iot-202542528-ecs-web-p-1": {"192.168.132.99", "10.110.164.93"},
	"10.110.164.94-gdc-caic-lxgc-iot-202542528-ecs-web-p-2": {"192.168.132.69", "10.110.164.94"},
	"10.110.164.95-gdc-caic-lxgc-iot-202542528-ecs-web-p-3": {"192.168.132.150", "10.110.164.95"},
	"10.110.164.96-gdc-caic-lxgc-iot-202542528-ecs-web-p-4": {"192.168.132.161", "10.110.164.96"},
	"10.110.164.97-calx-caic-lxgc-pics-202542528-ecs-app-p-1": {"192.168.132.41", "10.110.160.97"},
	"10.110.164.97-gdc-caic-lxgc-iot-202542528-ecs-web-p-5": {"192.168.132.36", "10.110.164.97"},
	"10.110.164.98-gdc-caic-lxgc-iot-202542528-ecs-web-p-1": {"192.168.132.167", "10.110.164.98"},
	"10.110.164.99-gdc-caic-lxgc-dems-58001-ecs-app-p-1": {"192.168.132.85", "10.110.164.99"},
	"10.110.166.1-calx-caic-lxgc-mes-202304932-ecs-db-p-1": {"192.168.134.20", "10.110.166.1"},
	"10.110.166.2-calx-caic-lxgc-mes-202304932-ecs-db-p-2": {"192.168.134.4", "10.110.166.2"},
	"10.110.166.3-calx-caic-lxgc-mes-202304932-ecs-db-p-3": {"192.168.134.14", "10.110.166.3"},
	"10.110.166.4-calx-caic-lxgc-mes-202304932-ecs-db-p-4": {"192.168.134.27", "10.110.166.4"},
	"10.110.174.2-gdc-caic-lxgc-msgpush-202539947-ecs-web-p-1": {"192.168.142.6", "10.110.174.2"},
	"10.110.174.3-gdc-caic-lxgc-msgpush-202539947-ecs-web-p-2": {"192.168.142.12", "10.110.174.3"},
	"10.110.174.4-gdc-caic-lxgc-msgpush-202539947-ecs-web-p-3": {"192.168.142.3", "10.110.174.4"},
	"10.110.175.1-calx-caic-lxgc-caic-202411745-ecs-gkbushuji-t-1": {"192.168.143.32", "10.110.175.1"},
	"10.110.175.10-calx-caic-lxgc-caic-202411745-ecs-guankong-t-9": {"192.168.143.207", "10.110.175.10"},
	"10.110.175.11-calx-caic-lxgc-caic-202411745-ecs-guankong-t-10": {"192.168.143.93", "10.110.175.11"},
	"10.110.175.12-calx-caic-lxgc-caic-202411745-ecs-guankong-t-11": {"192.168.143.214", "10.110.175.12"},
	"10.110.175.13-calx-caic-lxgc-caic-202411745-ecs-guankong-t-12": {"192.168.143.140", "10.110.175.13"},
	"10.110.175.14-calx-caic-lxgc-caic-202411745-ecs-guankong-t-13": {"192.168.143.134", "10.110.175.14"},
	"10.110.175.2-calx-caic-lxgc-caic-202411745-ecs-guankong-t-1": {"192.168.143.47", "10.110.175.2"},
	"10.110.175.3-calx-caic-lxgc-caic-202411745-ecs-guankong-t-2": {"192.168.143.131", "10.110.175.3"},
	"10.110.175.4-calx-caic-lxgc-caic-202411745-ecs-guankong-t-3": {"192.168.143.90", "10.110.175.4"},
	"10.110.175.5-calx-caic-lxgc-caic-202411745-ecs-guankong-t-4": {"192.168.143.51", "10.110.175.5"},
	"10.110.175.6-calx-caic-lxgc-caic-202411745-ecs-guankong-t-5": {"192.168.143.105", "10.110.175.6"},
	"10.110.175.7-calx-caic-lxgc-caic-202411745-ecs-guankong-t-6": {"192.168.143.183", "10.110.175.7"},
	"10.110.175.8-calx-caic-lxgc-caic-202411745-ecs-guankong-t-7": {"192.168.143.29", "10.110.175.8"},
	"10.110.175.9-calx-caic-lxgc-caic-202411745-ecs-guankong-t-8": {"192.168.143.202", "10.110.175.9"},
	"10.110.176.1-calx-caic-lxgc-caic-202411745-ecs-yewubushuji-t-1": {"192.168.144.157", "10.110.176.1"},
	"10.110.176.10-calx-caic-lxgc-caic-202411745-ecs-yewu-t-9": {"192.168.144.204", "10.110.176.10"},
	"10.110.176.11-calx-caic-lxgc-caic-202411745-ecs-yewu-t-10": {"192.168.144.153", "10.110.176.11"},
	"10.110.176.12-calx-caic-lxgc-caic-202411745-ecs-yewu-t-11": {"192.168.144.127", "10.110.176.12"},
	"10.110.176.13-calx-caic-lxgc-caic-202411745-ecs-yewu-t-12": {"192.168.144.105", "10.110.176.13"},
	"10.110.176.14-calx-caic-lxgc-caic-202411745-ecs-yewu-t-13": {"192.168.144.91", "10.110.176.14"},
	"10.110.176.15-calx-caic-lxgc-caic-202411745-ecs-yewu-t-14": {"192.168.144.29", "10.110.176.15"},
	"10.110.176.16-calx-caic-lxgc-caic-202411745-ecs-yewu-t-15": {"192.168.144.71", "10.110.176.16"},
	"10.110.176.17-calx-caic-lxgc-caic-202411745-ecs-yewu-t-16": {"192.168.144.88", "10.110.176.17"},
	"10.110.176.18-calx-caic-lxgc-caic-202411745-ecs-yewu-t-17": {"192.168.144.142", "10.110.176.18"},
	"10.110.176.19-calx-caic-lxgc-caic-202411745-ecs-yewu-t-18": {"192.168.144.101", "10.110.176.19"},
	"10.110.176.2-calx-caic-lxgc-caic-202411745-ecs-yewu-t-1": {"192.168.144.241", "10.110.176.2"},
	"10.110.176.20-gdc-caic--lxgc-cacn-202411745-ecs-web-d-1": {"192.168.144.56", "10.110.176.20"},
	"10.110.176.20-gdc-caic-lxgc-cacn-202411745-ecs-web-d-1": {"192.168.144.56", "10.110.176.20"},
	"10.110.176.21-gdc-caic--lxgc-cacn-202411745-ecs-web-d-2": {"192.168.144.148", "10.110.176.21"},
	"10.110.176.21-gdc-caic-lxgc-cacn-202411745-ecs-web-d-2": {"192.168.144.148", "10.110.176.21"},
	"10.110.176.22-gdc-caic-lxgc-cacn-202411745-ecs-web-d-3": {"192.168.144.152", "10.110.176.22"},
	"10.110.176.23-gdc-caic--lxgc-cacn-202411745-ecs-web-d-4": {"192.168.144.90", "10.110.176.23"},
	"10.110.176.23-gdc-caic-lxgc-cacn-202411745-ecs-web-d-4": {"192.168.144.90", "10.110.176.23"},
	"10.110.176.24-gdc-caic--lxgc-cacn-202411745-ecs-web-d-5": {"192.168.144.195", "10.110.176.24"},
	"10.110.176.24-gdc-caic-lxgc-cacn-202411745-ecs-web-d-5": {"192.168.144.195", "10.110.176.24"},
	"10.110.176.25-gdc-caic--lxgc-cacn-202411745-ecs-web-d-6": {"192.168.144.136", "10.110.176.25"},
	"10.110.176.25-gdc-caic-lxgc-cacn-202411745-ecs-web-d-6": {"192.168.144.136", "10.110.176.25"},
	"10.110.176.26-calx-caic-lxgc-caic-202411745-ecs-yewu-t-19": {"192.168.144.164", "10.110.176.26"},
	"10.110.176.27-calx-caic-lxgc-caic-202411745-ecs-yewu-t-20": {"192.168.144.248", "10.110.176.27"},
	"10.110.176.3-calx-caic-lxgc-caic-202411745-ecs-yewu-t-2": {"192.168.144.32", "10.110.176.3"},
	"10.110.176.4-calx-caic-lxgc-caic-202411745-ecs-yewu-t-3": {"192.168.144.121", "10.110.176.4"},
	"10.110.176.5-calx-caic-lxgc-caic-202411745-ecs-yewu-t-4": {"192.168.144.33", "10.110.176.5"},
	"10.110.176.6-calx-caic-lxgc-caic-202411745-ecs-yewu-t-5": {"192.168.144.173", "10.110.176.6"},
	"10.110.176.7-calx-caic-lxgc-caic-202411745-ecs-yewu-t-6": {"192.168.144.30", "10.110.176.7"},
	"10.110.176.8-calx-caic-lxgc-caic-202411745-ecs-yewu-t-7": {"192.168.144.119", "10.110.176.8"},
	"10.110.176.9-calx-caic-lxgc-caic-202411745-ecs-yewu-t-8": {"192.168.144.111", "10.110.176.9"},
	"10.110.177.1-calx-caic-lxgc-caic-202411745-ecs-midbushuji-t-1": {"192.168.145.55", "10.110.177.1"},
	"10.110.177.10-calx-caic-lxgc-caic-202411745-ecs-middle-t-9": {"192.168.145.73", "10.110.177.10"},
	"10.110.177.11-calx-caic-lxgc-caic-202411745-ecs-middle-t-10": {"192.168.145.150", "10.110.177.11"},
	"10.110.177.12-calx-caic-lxgc-caic-202411745-ecs-middle-t-11": {"192.168.145.136", "10.110.177.12"},
	"10.110.177.13-calx-caic-lxgc-caic-202411745-ecs-middle-t-12": {"192.168.145.153", "10.110.177.13"},
	"10.110.177.14-calx-caic-lxgc-caic-202411745-ecs-middle-t-13": {"192.168.145.78", "10.110.177.14"},
	"10.110.177.15-calx-caic-lxgc-caic-202411745-ecs-middle-t-14": {"192.168.145.122", "10.110.177.15"},
	"10.110.177.16-calx-caic-lxgc-caic-202411745-ecs-middle-t-15": {"192.168.145.184", "10.110.177.16"},
	"10.110.177.17-calx-caic-lxgc-caic-202411745-ecs-middle-t-16": {"192.168.145.167", "10.110.177.17"},
	"10.110.177.18-calx-caic-lxgc-caic-202411745-ecs-middle-t-17": {"192.168.145.166", "10.110.177.18"},
	"10.110.177.19-calx-caic-lxgc-caic-202411745-ecs-middle-t-18": {"192.168.145.100", "10.110.177.19"},
	"10.110.177.2-calx-caic-lxgc-caic-202411745-ecs-middle-t-1": {"192.168.145.228", "10.110.177.2"},
	"10.110.177.20-gdc-caic--lxgc-cacn-202411745-ecs-web-d-1": {"192.168.145.77", "10.110.177.20"},
	"10.110.177.20-gdc-caic-lxgc-cacn-202411745-ecs-web-d-1": {"192.168.145.77", "10.110.177.20"},
	"10.110.177.21-gdc-caic--lxgc-cacn-202411745-ecs-web-d-2": {"192.168.145.45", "10.110.177.21"},
	"10.110.177.21-gdc-caic-lxgc-cacn-202411745-ecs-web-d-2": {"192.168.145.45", "10.110.177.21"},
	"10.110.177.22-calx-caic-lxgc-caic-202411745-ecs-middle-t-18": {"192.168.145.168", "10.110.177.22"},
	"10.110.177.23-gdc-caic-ted-caic-202411745-ecs-web-d-1": {"192.168.145.106", "10.110.177.23"},
	"10.110.177.24-gdc-caic-ted-caic-202411745-ecs-web-d-2": {"192.168.145.213", "10.110.177.24"},
	"10.110.177.25-gdc-caic-ted-caic-202411745-ecs-web-d-3": {"192.168.145.249", "10.110.177.25"},
	"10.110.177.26-gdc-caic-ted-caic-202411745-ecs-web-d-4": {"192.168.145.146", "10.110.177.26"},
	"10.110.177.27-gdc-caic-ted-caic-202411745-ecs-web-d-5": {"192.168.145.138", "10.110.177.27"},
	"10.110.177.28-gdc-caic-ted-caic-202411745-ecs-web-d-6": {"192.168.145.120", "10.110.177.28"},
	"10.110.177.29-gdc-caic-ted-caic-202411745-ecs-web-d-7": {"192.168.145.203", "10.110.177.29"},
	"10.110.177.3-calx-caic-lxgc-caic-202411745-ecs-middle-t-2": {"192.168.145.199", "10.110.177.3"},
	"10.110.177.30-gdc-caic-ted-caic-202411745-ecs-web-d-8": {"192.168.145.197", "10.110.177.30"},
	"10.110.177.31-gdc-caic-ted-caic-202411745-ecs-web-d-9": {"192.168.145.116", "10.110.177.31"},
	"10.110.177.32-gdc-caic-ted-caic-202411745-ecs-web-d-10": {"192.168.145.178", "10.110.177.32"},
	"10.110.177.4-calx-caic-lxgc-caic-202411745-ecs-middle-t-3": {"192.168.145.156", "10.110.177.4"},
	"10.110.177.5-calx-caic-lxgc-caic-202411745-ecs-middle-t-4": {"192.168.145.95", "10.110.177.5"},
	"10.110.177.6-calx-caic-lxgc-caic-202411745-ecs-middle-t-5": {"192.168.145.86", "10.110.177.6"},
	"10.110.177.7-calx-caic-lxgc-caic-202411745-ecs-middle-t-6": {"192.168.145.81", "10.110.177.7"},
	"10.110.177.8-calx-caic-lxgc-caic-202411745-ecs-middle-t-7": {"192.168.145.28", "10.110.177.8"},
	"10.110.177.9-calx-caic-lxgc-caic-202411745-ecs-middle-t-8": {"192.168.145.71", "10.110.177.9"},
	"10.110.178.1-calx-caic-lxgc-caic-202411745-ecs-dbsbushuji-t-1": {"192.168.146.175", "10.110.178.1"},
	"10.110.178.10-calx-caic-lxgc-caic-202411745-ecs-dbs-t-9": {"192.168.146.250", "10.110.178.10"},
	"10.110.178.11-calx-caic-lxgc-caic-202411745-ecs-dbs-t-10": {"192.168.146.57", "10.110.178.11"},
	"10.110.178.12-calx-caic-lxgc-caic-202411745-ecs-dbs-t-11": {"192.168.146.162", "10.110.178.12"},
	"10.110.178.13-calx-caic-lxgc-caic-202411745-ecs-dbs-t-12": {"192.168.146.22", "10.110.178.13"},
	"10.110.178.14-calx-caic-lxgc-caic-202411745-ecs-dbs-t-13": {"192.168.146.75", "10.110.178.14"},
	"10.110.178.15-calx-caic-lxgc-caic-202411745-ecs-dbs-t-14": {"192.168.146.214", "10.110.178.15"},
	"10.110.178.16-calx-caic-lxgc-caic-202411745-ecs-dbs-t-15": {"192.168.146.48", "10.110.178.16"},
	"10.110.178.17-calx-caic-lxgc-caic-202411745-ecs-dbs-t-16": {"192.168.146.84", "10.110.178.17"},
	"10.110.178.2-calx-caic-lxgc-caic-202411745-ecs-dbs-t-1": {"192.168.146.14", "10.110.178.2"},
	"10.110.178.3-calx-caic-lxgc-caic-202411745-ecs-dbs-t-2": {"192.168.146.47", "10.110.178.3"},
	"10.110.178.4-calx-caic-lxgc-caic-202411745-ecs-dbs-t-3": {"192.168.146.77", "10.110.178.4"},
	"10.110.178.5-calx-caic-lxgc-caic-202411745-ecs-dbs-t-4": {"192.168.146.62", "10.110.178.5"},
	"10.110.178.6-calx-caic-lxgc-caic-202411745-ecs-dbs-t-5": {"192.168.146.233", "10.110.178.6"},
	"10.110.178.7-calx-caic-lxgc-caic-202411745-ecs-dbs-t-6": {"192.168.146.153", "10.110.178.7"},
	"10.110.178.8-calx-caic-lxgc-caic-202411745-ecs-dbs-t-7": {"192.168.146.21", "10.110.178.8"},
	"10.110.178.9-calx-caic-lxgc-caic-202411745-ecs-dbs-t-8": {"192.168.146.46", "10.110.178.9"},
	"10.110.179.1-calx-caic-lxgc-aps-202306215-ecs-node-t-1": {"192.168.147.159", "10.110.179.1"},
	"10.110.179.10-calx-caic-lxgc-caic-202411900-ecs-jianhuo-t-1": {"192.168.147.59", "10.110.179.10"},
	"10.110.179.11-calx-caic-lxgc-caic-202411900-ecs-jianhuo-t-2": {"192.168.147.19", "10.110.179.11"},
	"10.110.179.111-gdc-caic-lxgc-iot-202539947-ecs-web-t-1": {"192.168.147.63", "10.110.179.111"},
	"10.110.179.12-calx-caic-lxgc-szls-202539953-ecs-WEB-t-1": {"192.168.147.114", "10.110.179.12"},
	"10.110.179.13-calx-caic-lxgc-szls-202539953-ecs-db-t-1": {"192.168.147.169", "10.110.179.13"},
	"10.110.179.13-calx-caic-lxgc-znwl-szls-202539953-ecs-db-t-1": {"192.168.147.169", "10.110.179.13"},
	"10.110.179.14-calx-caic-lxgc-szls-202539953-ecs-db-t-2": {"192.168.147.162", "10.110.179.14"},
	"10.110.179.14-calx-caic-lxgc-znwl-szls-202539953-ecs-db-t-2": {"192.168.147.162", "10.110.179.14"},
	"10.110.179.15-calx-caic-lxgc-dvs-202539953-ecs-app-t-1": {"192.168.147.115", "10.110.179.15"},
	"10.110.179.15-gdc-caic-lxgc-dvs-202539953-ecs-app-t-1": {"192.168.147.115", "10.110.179.15"},
	"10.110.179.16-calx-caic-lxgc-dvs-202539953-ecs-app-t-2": {"192.168.147.139", "10.110.179.16"},
	"10.110.179.16-gdc-caic-lxgc-dvs-202539953-ecs-app-t-2": {"192.168.147.139", "10.110.179.16"},
	"10.110.179.17-calx-caic-lxgc-dvs-202539953-ecs-app-t-1": {"192.168.147.168", "10.110.179.17"},
	"10.110.179.17-gdc-caic-lxgc-dvs-202539953-ecs-app-t-1": {"192.168.147.168", "10.110.179.17"},
	"10.110.179.18-calx-caic-lxgc-dvs-202539953-ecs-app-t-2": {"192.168.147.36", "10.110.179.18"},
	"10.110.179.18-gdc-caic-lxgc-dvs-202539953-ecs-app-t-2": {"192.168.147.36", "10.110.179.18"},
	"10.110.179.19-calx-caic-lxgc-dvs-202539953-ecs-app-t-3": {"192.168.147.254", "10.110.179.19"},
	"10.110.179.19-gdc-caic-lxgc-dvs-202539953-ecs-app-t-3": {"192.168.147.254", "10.110.179.19"},
	"10.110.179.2-calx-caic-lxgc-aps-202306215-ecs-node-t-2": {"192.168.147.189", "10.110.179.2"},
	"10.110.179.20-calx-caic-lxgc-szls-202539953-ecs-app-t-1": {"192.168.147.165", "10.110.179.20"},
	"10.110.179.20-cqlx-caic-lxgc-znwl-szls-202539953-ecs-app-t-1": {"192.168.147.165", "10.110.179.20"},
	"10.110.179.21-calx-caic-lxgc-szls-202539953-ecs-APP-t-2": {"192.168.147.246", "10.110.179.21"},
	"10.110.179.21-calx-caic-lxgc-znwl-szls-202539953-ecs-APP-t-2": {"192.168.147.246", "10.110.179.21"},
	"10.110.179.22-calx-caic-lxgc-szls-202539953-ecs-APP-t-3": {"192.168.147.18", "10.110.179.22"},
	"10.110.179.22-calx-caic-lxgc-znwl-szls-202539953-ecs-APP-t-3": {"192.168.147.18", "10.110.179.22"},
	"10.110.179.23-calx-caic-lxgc-szls-202539953-ecs-app-t-4": {"192.168.147.199", "10.110.179.23"},
	"10.110.179.23-calx-caic-lxgc-znwl-szls-202539953-ecs-app-t-4": {"192.168.147.199", "10.110.179.23"},
	"10.110.179.24-calx-caic-lxgc-szls-202539953-ecs-APP-t-5": {"192.168.147.134", "10.110.179.24"},
	"10.110.179.24-calx-caic-lxgc-znwl-szls-202539953-ecs-APP-t-5": {"192.168.147.134", "10.110.179.24"},
	"10.110.179.25-calx-caic-lxgc-eac-63130-ecs-app-t-1": {"192.168.147.229", "10.110.179.25"},
	"10.110.179.26-calx-caic-lxgc-attendance-202539947-ecs-app-t-1": {"192.168.147.87", "10.110.179.26"},
	"10.110.179.26-gdc-caic-lxgc-attendance-202539947-ecs-app-t-1": {"192.168.147.87", "10.110.179.26"},
	"10.110.179.27-calx-caic-lxgc-dems-58001-ecs-db-t-1": {"192.168.147.203", "10.110.179.27"},
	"10.110.179.28-calx-caic-lxgc-dems-58001-ecs-web-t-1": {"192.168.147.158", "10.110.179.28"},
	"10.110.179.29-calx-caic-lxgc-dems-58001-ecs-db-t-1": {"192.168.147.131", "10.110.179.29"},
	"10.110.179.3-calx-caic-lxgc-mes-202304932-ecs-db-t-1": {"192.168.147.244", "10.110.179.3"},
	"10.110.179.3-gdc-caic-ted-ums-202304932-ecs-web-t-1": {"192.168.147.118", "10.110.179.3"},
	"10.110.179.4-calx-caic-lxgc-mes-202304932-ecs-db-t-2": {"192.168.147.132", "10.110.179.4"},
	"10.110.179.5-calx-caic-lxgc-iot-202305618-ecs-db-t-1": {"192.168.147.37", "10.110.179.5"},
	"10.110.179.6-calx-caic-lxgc-iot-202305618-ecs-db-t-2": {"192.168.147.147", "10.110.179.6"},
	"10.110.179.7-calx-caic-lxgc-iot-202305618-ecs-node-t-3": {"192.168.147.10", "10.110.179.7"},
	"10.110.179.8-calx-caic-lxgc-iot-202305618-ecs-node-t-4": {"192.168.147.60", "10.110.179.8"},
	"10.110.179.9-calx-caic-lxgc-iot-202305618-ecs-node-t-5": {"192.168.147.124", "10.110.179.9"},
	"10.110.185.2-gdc-caic-lxgc-as-64058-ecs-web-t-1": {"192.168.153.218", "10.110.185.2"},
	"10.61.161.1-gdc-caic-ted-ipd-56339-ecs-node-t-1": {"192.168.109.20", "10.61.161.1"},
	"10.61.161.2-gdc-caic-ted-ipd-56339-ecs-node-t-2": {"192.168.109.250", "10.61.161.2"},
	"10.61.161.3-gdc-caic-ted-ipd-56339-ecs-node-t-3": {"192.168.109.145", "10.61.161.3"},
	"10.61.161.4-gdc-caic-ted-PPDIP-202312713-ecs-web-t-1": {"192.168.109.226", "10.61.161.4"},
	"10.61.161.5-gdc-caic-ted-PPDIP-202312713-ecs-dbs-t-1": {"192.168.109.160", "10.61.161.5"},
	"10.61.161.6-gdc-caic-ted-caic-202411900-ecs-web-t-1": {"192.168.109.79", "10.61.161.6"},
	"10.61.161.7-gdc-caic-ted-caic-202411900-ecs-web-t-2": {"192.168.109.146", "10.61.161.7"},
	"10.61.33.1-gdc-caic-ted-cda-63645-ecs-web-p-1": {"192.168.119.191", "10.61.33.1"},
	"10.61.33.2-gdc-caic-ted-tvi-56339-ecs-jianhuo-p-1": {"192.168.119.183", "10.61.33.2"},
	"10.61.33.3-gdc-caic-ted-tvi-56339-ecs-jianhuo-p-2": {"192.168.119.173", "10.61.33.3"},
	"10.61.33.4-gdc-caic-ted-tvi-56339-ecs-dbs-p-1": {"192.168.119.184", "10.61.33.4"},
	"10.61.33.5-gdc-caic-ted-tvi-56339-ecs-dbs-p-2": {"192.168.119.194", "10.61.33.5"},
	"10.61.33.6-gdc-caic-ted-PPDIP-202312713-ecs-dbs-p-1": {"192.168.119.246", "10.61.33.6"},
	"10.61.33.7-gdc-caic-ted-PPDIP-202312713-ecs-web-p-1": {"192.168.119.153", "10.61.33.7"},
	"10.61.33.8-gdc-caic-ted-PPDIP-202312713-ecs-web-p-2": {"192.168.119.60", "10.61.33.8"},
	"10.61.33.9-gdc-caic-ted-PPDIP-202312713-ecs-dbs-p-2": {"192.168.119.87", "10.61.33.9"},
	"10.61.35.10-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-9": {"192.168.121.106", "10.61.35.10"},
	"10.61.35.11-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-10": {"192.168.121.37", "10.61.35.11"},
	"10.61.35.12-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-11": {"192.168.121.93", "10.61.35.12"},
	"10.61.35.2-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-1": {"192.168.121.162", "10.61.35.2"},
	"10.61.35.9-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-8": {"192.168.121.105", "10.61.35.9"},
	"10.61.36.1-gdc-caic-lxgc-cacn-202411745-ecs-hemiaiyewu-p-1": {"192.168.122.127", "10.61.36.1"},
	"10.61.36.2-gdc-caic-lxgc-cacn-202411745-ecs-hemiaiyewu-p-2": {"192.168.122.211", "10.61.36.2"},
	"10.61.36.3-gdc-caic-lxgc-cacn-202411745-ecs-hemiaiyewu-p-3": {"192.168.122.84", "10.61.36.3"},
	"10.61.36.4-gdc-caic-lxgc-cacn-202411745-ecs-hemiaiyewu-p-4": {"192.168.122.213", "10.61.36.4"},
	"10.61.36.5-gdc-caic-lxgc-cacn-202411745-ecs-hemiaiyewu-p-5": {"192.168.122.80", "10.61.36.5"},
	"10.61.36.6-gdc-caic-lxgc-cacn-202411745-ecs-hemiaiyewu-p-6": {"192.168.122.2", "10.61.36.6"},
	"10.61.36.7-gdc-caic-lxgc-cacn-202411745-ecs-hemiaiyewu-p-7": {"192.168.122.217", "10.61.36.7"},
	"10.61.36.8-gdc-caic-lxgc-cacn-202411745-ecs-hemiaiyewu-p-8": {"192.168.122.28", "10.61.36.8"},
	"10.61.36.9-gdc-caic-lxgc-cacn-202411745-ecs-hemiaiyewu-p-9": {"192.168.122.12", "10.61.36.9"},
	"10.68.10.1-gdc-caic-ted-cacn-202411745-ecs-wwtestworkernode-t-1": {"192.168.9.115", "10.68.10.1"},
	"10.68.10.2-gdc-caic-ted-cacn-202411745-ecs-wwtestworkernode-t-2": {"192.168.9.151", "10.68.10.2"},
	"10.68.10.3-gdc-caic-ted-cacn-202411745-ecs-wwtestworkernode-t-3": {"192.168.9.24", "10.68.10.3"},
	"10.68.108.2-gdc-caic-ted-tims-201904431-ecs-node-t-1": {"192.168.108.103", "10.68.108.2"},
	"10.68.144.34-gdc-caic-ted-caic-202411900-ecs-lztest-t-2": {"192.168.6.48", "10.68.144.34"},
	"10.68.26.1-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.27.73", "10.68.26.1"},
	"10.68.26.10-gdc-caic-ted-caic-202411745-ecs-web-t-10": {"192.168.27.89", "10.68.26.10"},
	"10.68.26.11-gdc-caic-ted-caic-202544838-ecs-web-t-1": {"192.168.26.137", "10.68.26.11"},
	"10.68.26.12-gdc-caic-ted-caic-202544838-ecs-web-t-2": {"192.168.27.48", "10.68.26.12"},
	"10.68.26.13-gdc-caic-ted-caic-202544838-ecs-web-t-3": {"192.168.27.21", "10.68.26.13"},
	"10.68.26.14-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.26.251", "10.68.26.14"},
	"10.68.26.2-gdc-caic-ted-caic-202411745-ecs-web-t-2": {"192.168.26.157", "10.68.26.2"},
	"10.68.26.23-gdc-caic-ted-caic-202544838-ecs-web-t-1": {"192.168.27.250", "10.68.26.23"},
	"10.68.26.24-gdc-caic-ted-caic-202544838-ecs-web-t-2": {"192.168.27.37", "10.68.26.24"},
	"10.68.26.25-gdc-caic-ted-caic-202544838-ecs-web-t-3": {"192.168.26.65", "10.68.26.25"},
	"10.68.26.26-gdc-caic-ted-caic-202544838-ecs-web-t-4": {"192.168.26.2", "10.68.26.26"},
	"10.68.26.27-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.27.0", "10.68.26.27"},
	"10.68.26.28-gdc-caic-ted-caic-202411745-ecs-web-t-2": {"192.168.27.151", "10.68.26.28"},
	"10.68.26.29-gdc-caic-ted-caic-202411745-ecs-web-t-3": {"192.168.26.17", "10.68.26.29"},
	"10.68.26.3-gdc-caic-ted-caic-202411745-ecs-web-t-3": {"192.168.27.83", "10.68.26.3"},
	"10.68.26.31-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.26.205", "10.68.26.31"},
	"10.68.26.32-gdc-caic-ted-caic-202411745-ecs-web-t-2": {"192.168.26.52", "10.68.26.32"},
	"10.68.26.33-gdc-caic-ted-caic-202411745-ecs-web-t-3": {"192.168.26.121", "10.68.26.33"},
	"10.68.26.34-gdc-caic-ted-caic-202411745-ecs-web-t-4": {"192.168.27.9", "10.68.26.34"},
	"10.68.26.35-gdc-caic-ted-caic-202411745-ecs-web-t-5": {"192.168.26.68", "10.68.26.35"},
	"10.68.26.36-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.26.231", "10.68.26.36"},
	"10.68.26.37-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.27.4", "10.68.26.37"},
	"10.68.26.38-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.26.117", "10.68.26.38"},
	"10.68.26.39-gdc-caic-ted-caic-202411745-ecs-web-t-2": {"192.168.26.40", "10.68.26.39"},
	"10.68.26.4-gdc-caic-ted-caic-202411745-ecs-web-t-4": {"192.168.26.74", "10.68.26.4"},
	"10.68.26.40-gdc-caic-ted-caic-202411745-ecs-web-t-3": {"192.168.27.97", "10.68.26.40"},
	"10.68.26.41-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.26.182", "10.68.26.41"},
	"10.68.26.42-gdc-caic-ted-caic-202411745-ecs-web-t-2": {"192.168.26.146", "10.68.26.42"},
	"10.68.26.43-gdc-caic-ted-caic-202411745-ecs-web-t-3": {"192.168.26.183", "10.68.26.43"},
	"10.68.26.44-gdc-caic-ted-caic-202411745-ecs-web-t-4": {"192.168.27.125", "10.68.26.44"},
	"10.68.26.45-gdc-caic-ted-caic-202411745-ecs-web-t-5": {"192.168.27.135", "10.68.26.45"},
	"10.68.26.46-gdc-caic-ted-caic-202411745-ecs-web-t-6": {"192.168.26.31", "10.68.26.46"},
	"10.68.26.47-gdc-caic-ted-caic-202411745-ecs-web-t-7": {"192.168.26.123", "10.68.26.47"},
	"10.68.26.48-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.27.19", "10.68.26.48"},
	"10.68.26.49-gdc-caic-ted-caic-202411745-ecs-web-t-2": {"192.168.27.149", "10.68.26.49"},
	"10.68.26.5-gdc-caic-ted-caic-202411745-ecs-web-t-5": {"192.168.27.11", "10.68.26.5"},
	"10.68.26.50-gdc-caic-ted-caic-202411745-ecs-web-t-3": {"192.168.27.27", "10.68.26.50"},
	"10.68.26.51-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.27.251", "10.68.26.51"},
	"10.68.26.52-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.27.137", "10.68.26.52"},
	"10.68.26.53-gdc-caic-ted-caic-202411745-ecs-web-t-2": {"192.168.27.104", "10.68.26.53"},
	"10.68.26.54-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.27.78", "10.68.26.54"},
	"10.68.26.55-gdc-caic-ted-CAIC-202411745-ecs-web-t-1": {"192.168.26.223", "10.68.26.55"},
	"10.68.26.56-gdc-caic-ted-CAIC-202411745-ecs-web-t-2": {"192.168.27.55", "10.68.26.56"},
	"10.68.26.57-gdc-caic-ted-CAIC-202411745-ecs-web-t-1": {"192.168.26.47", "10.68.26.57"},
	"10.68.26.6-gdc-caic-ted-caic-202411745-ecs-web-t-6": {"192.168.26.198", "10.68.26.6"},
	"10.68.26.69-gdc-caic-ted-CAIC-202411745-ecs-web-t-1": {"192.168.26.238", "10.68.26.69"},
	"10.68.26.7-gdc-caic-ted-caic-202411745-ecs-web-t-7": {"192.168.27.43", "10.68.26.7"},
	"10.68.26.8-gdc-caic-ted-caic-202411745-ecs-web-t-8": {"192.168.26.62", "10.68.26.8"},
	"10.68.26.9-gdc-caic-ted-caic-202411745-ecs-web-t-9": {"192.168.27.134", "10.68.26.9"},
	"10.68.38.1-gdc-caic-ted-tsworkbench-202214709-ecs-db-t-1": {"192.168.38.164", "10.68.38.1"},
	"10.68.38.101-gdc-caic-ted-icd-202304933-ecs-web-t-1": {"192.168.38.100", "10.68.38.101"},
	"10.68.38.102-gdc-caic-icd-caic-202304933-ecs-web-t-2": {"192.168.38.227", "10.68.38.102"},
	"10.68.38.103-gdc-caic-icd-caic-202304933-ecs-web-t-3": {"192.168.38.175", "10.68.38.103"},
	"10.68.38.11-gdc-caic-ted-dbs-43013-ecs-node-t-3": {"192.168.38.187", "10.68.38.11"},
	"10.68.38.12-gdc-caic-ted-cacm-202411996-ecs-node-t-3": {"192.168.38.71", "10.68.38.12"},
	"10.68.38.13-gdc-caic-znwl-mes-202304931-ecs-node-t-2": {"192.168.38.231", "10.68.38.13"},
	"10.68.38.14-gdc-caic-ted-officeagent-202211614-ecs-node-t-1": {"192.168.38.6", "10.68.38.14"},
	"10.68.38.15-gdc-caic-ted-officeagent-202211614-ecs-node-t-2": {"192.168.38.74", "10.68.38.15"},
	"10.68.38.16-gdc-caic-ted-officeagent-202211614-ecs-db-t-3": {"192.168.38.167", "10.68.38.16"},
	"10.68.38.17-gdc-caic-ted-officeagent-202211614-ecs-db-t-4": {"192.168.38.32", "10.68.38.17"},
	"10.68.38.19-gdc-caic-ted-dbs-202411900-ecs-jianhuo-t-1": {"192.168.38.235", "10.68.38.19"},
	"10.68.38.2-gdc-caic-ted-tsworkbench-202214709-ecs-seata-t-2": {"192.168.38.9", "10.68.38.2"},
	"10.68.38.20-gdc-caic-ted-caic-202411900-ecs-jianhuo-t-1": {"192.168.38.214", "10.68.38.20"},
	"10.68.38.21-gdc-caic-ted-caic-202411900-ecs-jianhuo-t-2": {"192.168.38.2", "10.68.38.21"},
	"10.68.38.22-gdc-caic-ted-officeagent-202211614-ecs-node-t-5": {"192.168.38.27", "10.68.38.22"},
	"10.68.38.23-gdc-caic-ted-twsit-202211895-ecs-db-t-1": {"192.168.38.12", "10.68.38.23"},
	"10.68.38.25-gdc-caic-ted-sem-202509517-ecs-web-t-1": {"192.168.38.7", "10.68.38.25"},
	"10.68.38.28-gdc-caic-ted-sem-202509517-ecs-web-t-2": {"192.168.38.147", "10.68.38.28"},
	"10.68.38.29-gdc-caic-ted-caic-202411900-ecs-yingfeilb-t-7": {"192.168.38.191", "10.68.38.29"},
	"10.68.38.3-gdc-caic-ted-caic-202411900-ecs-yingfeilb-t-1": {"192.168.38.25", "10.68.38.3"},
	"10.68.38.30-gdc-caic-ted-caic-202411900-ecs-yingfeilb-t-8": {"192.168.38.202", "10.68.38.30"},
	"10.68.38.34-gdc-caic-ted-rdpmai-40545-ecs-other-t-1": {"192.168.38.58", "10.68.38.34"},
	"10.68.38.35-gdc-caic-ted-cameet-43130-ecs-node-t-1": {"192.168.38.127", "10.68.38.35"},
	"10.68.38.36-gdc-caic-ted-navss-202211993-ecs-node-t-1": {"192.168.38.113", "10.68.38.36"},
	"10.68.38.37-gdc-caic-ted-navss-202211993-ecs-node-t-2": {"192.168.38.99", "10.68.38.37"},
	"10.68.38.39-gdc-caic-ted-usa-202517277-ecs-web-d-1": {"192.168.38.55", "10.68.38.39"},
	"10.68.38.4-gdc-caic-ted-caic-202411900-ecs-yingfeilb-t-2": {"192.168.38.31", "10.68.38.4"},
	"10.68.38.40-gdc-caic-ted-rd-demo-202506859-ecs-db-t-1": {"192.168.38.30", "10.68.38.40"},
	"10.68.38.41-gdc-caic-ted-rd-demo-202506859-ecs-db-t-2": {"192.168.38.220", "10.68.38.41"},
	"10.68.38.5-gdc-caic-ted-caic-202411900-ecs-yingfeilb-t-3": {"192.168.38.18", "10.68.38.5"},
	"10.68.38.51-gdc-caic-ted-eppm-202206584-ecs-web-t-1": {"192.168.38.90", "10.68.38.51"},
	"10.68.38.52-gdc-caic-ted-gqms-202304929-ecs-web-t-1": {"192.168.38.117", "10.68.38.52"},
	"10.68.38.56-gdc-caic-ted-qes-201904726-ecs-app-t-1": {"192.168.38.132", "10.68.38.56"},
	"10.68.38.57-gdc-caic-ted-qes-201904726-ecs-web-t-1": {"192.168.38.186", "10.68.38.57"},
	"10.68.38.58-gdc-caic-ted-qes-201904726-ecs-app-t-1": {"192.168.38.8", "10.68.38.58"},
	"10.68.38.6-gdc-caic-ted-caic-202411900-ecs-yingfeilb-t-4": {"192.168.38.247", "10.68.38.6"},
	"10.68.38.61-gdc-caic-ted-cms-202118638-ecs-web-t-1": {"192.168.38.126", "10.68.38.61"},
	"10.68.38.62-gdc-caic-ted-PPDIP-202312713-ecs-app-t-1": {"192.168.38.103", "10.68.38.62"},
	"10.68.38.63-gdc-caic-ted-ecas-202303220-ecs-app-t-1": {"192.168.38.41", "10.68.38.63"},
	"10.68.38.64-gdc-caic-ted-ecas-202303220-ecs-app-t-2": {"192.168.38.16", "10.68.38.64"},
	"10.68.38.65-gdc-caic-ted-ecas-202303220-ecs-app-t-3": {"192.168.38.173", "10.68.38.65"},
	"10.68.38.66-gdc-caic-ted-HPC-33631-ecs-web-t-1": {"192.168.38.49", "10.68.38.66"},
	"10.68.38.67-gdc-caic-ted-caic-202411900-ecs-web-t-1": {"192.168.38.146", "10.68.38.67"},
	"10.68.38.68-gdc-caic-ted-caic-202411900-ecs-web-t-2": {"192.168.38.239", "10.68.38.68"},
	"10.68.38.69-gdc-caic-ted-LeXiang-202111658-ecs-appdb-t-1": {"192.168.38.211", "10.68.38.69"},
	"10.68.38.7-gdc-caic-ted-caic-202411900-ecs-yingfeilb-t-5": {"192.168.38.21", "10.68.38.7"},
	"10.68.38.70-gdc-caic-ted-LeXiang-202111658-ecs-appdb-t-2": {"192.168.38.5", "10.68.38.70"},
	"10.68.38.71-gdc-caic-ted-LeXiang-202111658-ecs-appdb-t-3": {"192.168.38.248", "10.68.38.71"},
	"10.68.38.8-gdc-caic-ted-caic-202411900-ecs-yingfeilb-t-6": {"192.168.38.215", "10.68.38.8"},
	"10.68.48.1-gdc-caic-ted-gpm-202412285-ecs-db-t-1": {"192.168.48.22", "10.68.48.1"},
	"10.68.48.10-gdc-caic-ted-gpm-202412285-ecs-node-d-7": {"192.168.48.20", "10.68.48.10"},
	"10.68.48.14-gdc-caic-ted-gpm-202412285-ecs-node-d-11": {"192.168.48.19", "10.68.48.14"},
	"10.68.48.17-gdc-caic-ted-gpm-202412285-ecs-node-d-12": {"192.168.48.17", "10.68.48.17"},
	"10.68.48.18-gdc-caic-ted-gpm-202412285-ecs-node-d-13": {"192.168.48.15", "10.68.48.18"},
	"10.68.48.2-gdc-caic-ted-gpm-202412285-ecs-db-t-2": {"192.168.48.30", "10.68.48.2"},
	"10.68.48.251-gdc-caic-ted-caic-202411900-ecs-jianhuo-d-1": {"192.168.48.6", "10.68.48.251"},
	"10.68.48.252-gdc-caic-ted-caic-202411900-ecs-jianhuo-d-2": {"192.168.48.8", "10.68.48.252"},
	"10.68.48.3-gdc-caic-ted-gpm-202412285-ecs-db-t-3": {"192.168.48.3", "10.68.48.3"},
	"10.68.48.4-gdc-caic-ted-gpm-202412285-ecs-db-d-1": {"192.168.48.2", "10.68.48.4"},
	"10.68.48.5-gdc-caic-ted-gpm-202412285-ecs-db-d-2": {"192.168.48.4", "10.68.48.5"},
	"10.68.48.6-gdc-caic-ted-gpm-202412285-ecs-db-d-3": {"192.168.48.28", "10.68.48.6"},
	"10.68.48.7-gdc-caic-ted-gpm-202412285-ecs-node-d-4": {"192.168.48.23", "10.68.48.7"},
	"10.68.48.8-gdc-caic-ted-gpm-202412285-ecs-node-d-5": {"192.168.48.10", "10.68.48.8"},
	"10.68.48.9-gdc-caic-ted-gpm-202412285-ecs-node-d-6": {"192.168.48.25", "10.68.48.9"},
	"10.68.49.11-gdc-caic-znwl-mes-202304932-ecs-db-d-1": {"192.168.49.221", "10.68.49.11"},
	"10.68.49.13-gdc-caic-znwl-lms-61743-ecs-db-d-1": {"192.168.49.50", "10.68.49.13"},
	"10.68.49.26-gdc-caic-znwl-test-57724-ecs-tiaoban-t-1": {"192.168.49.163", "10.68.49.26"},
	"10.68.49.27-gdc-caic-znwl-aps-43151-ecs-db-d-1": {"192.168.49.215", "10.68.49.27"},
	"10.68.50.3-gdc-caic-ted-systemop-202211243-ecs-web-t-1": {"192.168.50.6", "10.68.50.3"},
	"10.68.50.4-gdc-caic-ted-systemop-202211243-ecs-web-t-2": {"192.168.50.3", "10.68.50.4"},
	"10.68.51.10-gdc-caic-ted-cacn-202411745-ecs-guankong-t-1": {"192.168.6.26", "10.68.51.10"},
	"10.68.51.12-gdc-caic-ted-cacn-202411745-ecs-guankong-t-3": {"192.168.6.214", "10.68.51.12"},
	"10.68.51.13-gdc-caic-ted-cacn-202411745-ecs-guankong-t-4": {"192.168.6.71", "10.68.51.13"},
	"10.68.51.20-gdc-caic-ted-cacn-202411745-ecs-guankong-t-5": {"192.168.6.34", "10.68.51.20"},
	"10.68.51.21-gdc-caic-ted-cacn-202411745-ecs-guankong-t-6": {"192.168.6.133", "10.68.51.21"},
	"10.68.51.23-gdc-caic-ted-cacn-202411745-ecs-guankong-t-8": {"192.168.6.70", "10.68.51.23"},
	"10.68.51.24-gdc-caic-ted-cacn-202411745-ecs-guankong-t-9": {"192.168.6.101", "10.68.51.24"},
	"10.68.51.25-gdc-caic-ted-cacn-202411745-ecs-guankong-t-10": {"192.168.6.209", "10.68.51.25"},
	"10.68.51.26-gdc-caic-ted-cacn-202411745-ecs-guankong-t-11": {"192.168.6.44", "10.68.51.26"},
	"10.68.51.30-gdc-caic-ted-cacn-202411745-ecs-guankong-t-12": {"192.168.6.167", "10.68.51.30"},
	"10.68.51.31-gdc-caic-ted-cacn-202411745-ecs-guankong-t-13": {"192.168.6.89", "10.68.51.31"},
	"10.68.51.32-gdc-caic-ted-cacn-202411745-ecs-guankong-t-14": {"192.168.6.197", "10.68.51.32"},
	"10.68.51.33-gdc-caic-ted-cacn-202411745-ecs-guankong-t-15": {"192.168.6.35", "10.68.51.33"},
	"10.68.51.34-gdc-caic-ted-cacn-202411745-ecs-guankong-t-16": {"192.168.6.72", "10.68.51.34"},
	"10.68.51.35-gdc-caic-ted-cacn-202411745-ecs-guankong-t-17": {"192.168.6.177", "10.68.51.35"},
	"10.68.51.36-gdc-caic-ted-cacn-202411745-ecs-guankong-t-18": {"192.168.6.161", "10.68.51.36"},
	"10.68.59.1-gdc-caic-ted-caic-202411900-ecs-jianhuo-p-1": {"192.168.59.200", "10.68.59.1"},
	"10.68.59.10-gdc-caic-ted-eamap-43206-ecs-node-p-8": {"192.168.59.213", "10.68.59.10"},
	"10.68.59.11-gdc-caic-ted-eamap-43206-ecs-node-p-9": {"192.168.59.169", "10.68.59.11"},
	"10.68.59.12-gdc-caic-ted-eamap-43206-ecs-node-p-10": {"192.168.59.125", "10.68.59.12"},
	"10.68.59.13-gdc-caic-ted-eamap-43206-ecs-node-p-11": {"192.168.59.113", "10.68.59.13"},
	"10.68.59.14-gdc-caic-ted-eamap-43206-ecs-node-p-12": {"192.168.59.157", "10.68.59.14"},
	"10.68.59.15-gdc-caic-ted-eamap-43206-ecs-node-p-13": {"192.168.59.124", "10.68.59.15"},
	"10.68.59.16-gdc-caic-ted-eamap-43206-ecs-node-p-14": {"192.168.59.154", "10.68.59.16"},
	"10.68.59.17-gdc-caic-ted-eamap-43206-ecs-node-p-15": {"192.168.59.79", "10.68.59.17"},
	"10.68.59.18-gdc-caic-ted-eamap-43206-ecs-node-p-16": {"192.168.59.109", "10.68.59.18"},
	"10.68.59.19-gdc-caic-ted-eamap-43206-ecs-node-p-17": {"192.168.59.248", "10.68.59.19"},
	"10.68.59.2-gdc-caic-ted-caic-202411900-ecs-jianhuo-p-2": {"192.168.59.253", "10.68.59.2"},
	"10.68.59.20-gdc-caic-ted-eamap-43206-ecs-node-p-18": {"192.168.59.82", "10.68.59.20"},
	"10.68.59.21-gdc-caic-ted-eamap-43206-ecs-node-p-19": {"192.168.59.33", "10.68.59.21"},
	"10.68.59.22-gdc-caic-ted-eamap-43206-ecs-db-p-20": {"192.168.59.118", "10.68.59.22"},
	"10.68.59.23-gdc-caic-ted-eamap-43206-ecs-db-p-21": {"192.168.59.70", "10.68.59.23"},
	"10.68.59.24-gdc-caic-ted-eamap-43206-ecs-db-p-22": {"192.168.59.209", "10.68.59.24"},
	"10.68.59.25-gdc-caic-ted-eamap-43206-ecs-db-p-23": {"192.168.59.31", "10.68.59.25"},
	"10.68.59.26-gdc-caic-ted-eamap-43206-ecs-worker-p-24": {"192.168.59.117", "10.68.59.26"},
	"10.68.59.27-gdc-caic-ted-eamap-43206-ecs-worker-p-25": {"192.168.59.249", "10.68.59.27"},
	"10.68.59.28-gdc-caic-ted-eamap-43206-ecs-worker-p-26": {"192.168.59.235", "10.68.59.28"},
	"10.68.59.29-gdc-caic-ted-eamap-43206-ecs-worker-p-27": {"192.168.59.43", "10.68.59.29"},
	"10.68.59.3-gdc-caic-ted-eamap-43206-ecs-db-p-1": {"192.168.59.10", "10.68.59.3"},
	"10.68.59.30-gdc-caic-ted-eamap-43206-ecs-worker-p-28": {"192.168.59.77", "10.68.59.30"},
	"10.68.59.31-gdc-caic-ted-eamap-43206-ecs-worker-p-29": {"192.168.59.183", "10.68.59.31"},
	"10.68.59.32-gdc-caic-ted-eamap-43206-ecs-worker-p-30": {"192.168.59.146", "10.68.59.32"},
	"10.68.59.33-gdc-caic-ted-eamap-43206-ecs-worker-p-31": {"192.168.59.121", "10.68.59.33"},
	"10.68.59.34-gdc-caic-ted-eamap-43206-ecs-worker-p-32": {"192.168.59.72", "10.68.59.34"},
	"10.68.59.35-gdc-caic-ted-eamap-43206-ecs-worker-p-33": {"192.168.59.105", "10.68.59.35"},
	"10.68.59.36-gdc-caic-ted-eamap-43206-ecs-worker-p-34": {"192.168.59.179", "10.68.59.36"},
	"10.68.59.37-gdc-caic-ted-eamap-43206-ecs-worker-p-35": {"192.168.59.85", "10.68.59.37"},
	"10.68.59.38-gdc-caic-ted-eamap-43206-ecs-worker-p-36": {"192.168.59.56", "10.68.59.38"},
	"10.68.59.39-gdc-caic-ted-eamap-43206-ecs-worker-p-37": {"192.168.59.141", "10.68.59.39"},
	"10.68.59.4-gdc-caic-ted-eamap-43206-ecs-db-p-2": {"192.168.59.12", "10.68.59.4"},
	"10.68.59.40-gdc-caic-ted-eamap-43206-ecs-worker-p-38": {"192.168.59.52", "10.68.59.40"},
	"10.68.59.41-gdc-caic-ted-eamap-43206-ecs-mid-p-39": {"192.168.59.168", "10.68.59.41"},
	"10.68.59.42-gdc-caic-ted-eamap-43206-ecs-mid-p-40": {"192.168.59.29", "10.68.59.42"},
	"10.68.59.43-gdc-caic-ted-eamap-43206-ecs-mid-p-41": {"192.168.59.162", "10.68.59.43"},
	"10.68.59.44-gdc-caic-ted-eamap-43206-ecs-mid-p-42": {"192.168.59.246", "10.68.59.44"},
	"10.68.59.45-gdc-caic-ted-eamap-43206-ecs-net-p-43": {"192.168.59.217", "10.68.59.45"},
	"10.68.59.5-gdc-caic-ted-eamap-43206-ecs-db-p-3": {"192.168.59.219", "10.68.59.5"},
	"10.68.59.6-gdc-caic-ted-eamap-43206-ecs-db-p-4": {"192.168.59.65", "10.68.59.6"},
	"10.68.59.7-gdc-caic-ted-eamap-43206-ecs-node-p-5": {"192.168.59.156", "10.68.59.7"},
	"10.68.59.8-gdc-caic-ted-eamap-43206-ecs-node-p-6": {"192.168.59.234", "10.68.59.8"},
	"10.68.59.9-gdc-caic-ted-eamap-43206-ecs-node-p-7": {"192.168.59.39", "10.68.59.9"},
	"10.68.6.10-gdc-caic-ted-cacn-202411745-ecs-guankong-t-7": {"192.168.6.231", "10.68.6.10"},
	"10.68.6.100-gdc-caic-ted-caic-202411900-ecs-node-t-3": {"192.168.6.131", "10.68.6.100"},
	"10.68.6.11-gdc-caic-ted-cacn-202411745-ecs-devops-t-16": {"192.168.6.78", "10.68.6.11"},
	"10.68.6.12-gdc-caic-ted-cacn-202411745-ecs-devops-t-17": {"192.168.6.158", "10.68.6.12"},
	"10.68.6.13-gdc-caic-ted-cacn-202411745-ecs-worker-t-35": {"192.168.6.103", "10.68.6.13"},
	"10.68.6.137-gdc-caic-ted-gpm-60286-ecs-tiaoban-t-1": {"192.168.6.118", "10.68.6.137"},
	"10.68.6.14-gdc-caic-ted-cacn-202411745-ecs-worker-t-36": {"192.168.6.225", "10.68.6.14"},
	"10.68.6.140-gdc-caic-ted-cacntest-202411745-ecs-test-t-1": {"192.168.6.180", "10.68.6.140"},
	"10.68.6.141-gdc-caic-ted-cacn-202411745-ecs-devops-t-8": {"192.168.6.223", "10.68.6.141"},
	"10.68.6.142-gdc-caic-ted-cacn-202411745-ecs-devops-t-9": {"192.168.6.111", "10.68.6.142"},
	"10.68.6.143-gdc-caic-ted-cacn-202411745-ecs-worker-t-25": {"192.168.6.163", "10.68.6.143"},
	"10.68.6.144-gdc-caic-ted-cacn-202411745-ecs-worker-t-26": {"192.168.6.246", "10.68.6.144"},
	"10.68.6.145-gdc-caic-ted-cacn-202411745-ecs-worker-t-27": {"192.168.6.128", "10.68.6.145"},
	"10.68.6.146-gdc-caic-ted-cacn-202411745-ecs-worker-t-28": {"192.168.6.95", "10.68.6.146"},
	"10.68.6.147-gdc-caic-ted-cacn-202411745-ecs-mid-t-28": {"192.168.6.217", "10.68.6.147"},
	"10.68.6.148-gdc-caic-ted-cacn-202411745-ecs-mid-t-27": {"192.168.6.206", "10.68.6.148"},
	"10.68.6.149-gdc-caic-ted-cacn-202411745-ecs-mid-t-26": {"192.168.6.182", "10.68.6.149"},
	"10.68.6.15-gdc-caic-ted-dbs-202544838-ecs-shixu-t-1": {"192.168.6.169", "10.68.6.15"},
	"10.68.6.150-gdc-caic-ted-cacn-202411745-ecs-worker-t-31": {"192.168.6.51", "10.68.6.150"},
	"10.68.6.151-gdc-caic-ted-cacn-202411745-ecs-worker-t-30": {"192.168.6.102", "10.68.6.151"},
	"10.68.6.152-gdc-caic-ted-cacn-202411745-ecs-worker-t-29": {"192.168.6.73", "10.68.6.152"},
	"10.68.6.153-gdc-caic-ted-dbs-202544838-ecs-node-t-1": {"192.168.6.192", "10.68.6.153"},
	"10.68.6.154-gdc-caic-ted-dbs-202544838-ecs-node-t-2": {"192.168.6.224", "10.68.6.154"},
	"10.68.6.156-gdc-caic-ted-dbs-202544838-ecs-node-t-3": {"192.168.6.248", "10.68.6.156"},
	"10.68.6.158-gdc-caic-ted-cacn-202411745-ecs-devops-t-1": {"192.168.6.2", "10.68.6.158"},
	"10.68.6.159-gdc-caic-ted-cacn-202411745-ecs-devops-t-2": {"192.168.6.121", "10.68.6.159"},
	"10.68.6.16-gdc-caic-ted-dbs-202544838-ecs-shixu-t-2": {"192.168.6.46", "10.68.6.16"},
	"10.68.6.17-gdc-caic-ted-dbs-202544838-ecs-shixu-t-3": {"192.168.6.136", "10.68.6.17"},
	"10.68.6.171-gdc-caic-ted-cacn-202411745-ecs-devops-t-4": {"192.168.6.105", "10.68.6.171"},
	"10.68.6.172-gdc-caic-ted-cacn-202411745-ecs-devops-t-5": {"192.168.6.113", "10.68.6.172"},
	"10.68.6.174-gdc-caic-ted-cacn-202411745-ecs-devops-t-6": {"192.168.6.227", "10.68.6.174"},
	"10.68.6.175-gdc-caic-ted-cacn-202411745-ecs-devops-t-7": {"192.168.6.130", "10.68.6.175"},
	"10.68.6.184-gdc-caic-ted-cacn-202411745-ecs-worker-t-2": {"192.168.6.93", "10.68.6.184"},
	"10.68.6.186-gdc-caic-ted-cacn-202411745-ecs-worker-t-5": {"192.168.6.236", "10.68.6.186"},
	"10.68.6.187-gdc-caic-ted-cacn-202411745-ecs-worker-t-6": {"192.168.6.57", "10.68.6.187"},
	"10.68.6.190-gdc-caic-ted-cacn-202411745-ecs-worker-t-4": {"192.168.6.29", "10.68.6.190"},
	"10.68.6.191-gdc-caic-ted-cacn-202411745-ecs-worker-t-7": {"192.168.6.114", "10.68.6.191"},
	"10.68.6.192-gdc-caic-ted-cacn-202411745-ecs-worker-t-8": {"192.168.6.77", "10.68.6.192"},
	"10.68.6.193-gdc-caic-ted-cacn-202411745-ecs-worker-t-9": {"192.168.6.175", "10.68.6.193"},
	"10.68.6.194-gdc-caic-ted-cacn-202411745-ecs-worker-t-10": {"192.168.6.165", "10.68.6.194"},
	"10.68.6.195-gdc-caic-ted-cacn-202411745-ecs-worker-t-11": {"192.168.6.232", "10.68.6.195"},
	"10.68.6.196-gdc-caic-ted-cacn-202411745-ecs-worker-t-12": {"192.168.6.144", "10.68.6.196"},
	"10.68.6.197-gdc-caic-ted-cacn-202411745-ecs-worker-t-13": {"192.168.6.242", "10.68.6.197"},
	"10.68.6.198-gdc-caic-ted-cacn-202411745-ecs-worker-t-14": {"192.168.6.80", "10.68.6.198"},
	"10.68.6.199-gdc-caic-ted-cacn-202411745-ecs-worker-t-15": {"192.168.6.198", "10.68.6.199"},
	"10.68.6.200-gdc-caic-ted-cacn-202411745-ecs-worker-t-16": {"192.168.6.4", "10.68.6.200"},
	"10.68.6.201-gdc-caic-ted-cacn-202411745-ecs-worker-t-17": {"192.168.6.219", "10.68.6.201"},
	"10.68.6.202-gdc-caic-ted-cacn-202411745-ecs-worker-t-18": {"192.168.6.208", "10.68.6.202"},
	"10.68.6.203-gdc-caic-ted-cacn-202411745-ecs-worker-t-19": {"192.168.6.125", "10.68.6.203"},
	"10.68.6.204-gdc-caic-ted-cacn-202411745-ecs-worker-t-20": {"192.168.6.28", "10.68.6.204"},
	"10.68.6.205-gdc-caic-ted-cacn-202411745-ecs-worker-t-21": {"192.168.6.155", "10.68.6.205"},
	"10.68.6.206-gdc-caic-ted-cacn-202411745-ecs-worker-t-22": {"192.168.6.32", "10.68.6.206"},
	"10.68.6.207-gdc-caic-ted-cacn-202411745-ecs-worker-t-23": {"192.168.6.63", "10.68.6.207"},
	"10.68.6.208-gdc-caic-ted-cacn-202411745-ecs-worker-t-3": {"192.168.6.141", "10.68.6.208"},
	"10.68.6.209-gdc-caic-ted-cacn-202411745-ecs-worker-t-24": {"192.168.6.184", "10.68.6.209"},
	"10.68.6.214-gdc-caic-ted-cacn-202411745-ecs-mid-t-13": {"192.168.6.126", "10.68.6.214"},
	"10.68.6.216-gdc-caic-ted-cacn-202411745-ecs-mid-t-2": {"192.168.6.31", "10.68.6.216"},
	"10.68.6.217-gdc-caic-ted-cacn-202411745-ecs-mid-t-3": {"192.168.6.69", "10.68.6.217"},
	"10.68.6.218-gdc-caic-ted-cacn-202411745-ecs-mid-t-4": {"192.168.6.30", "10.68.6.218"},
	"10.68.6.219-gdc-caic-ted-cacn-202411745-ecs-mid-t-5": {"192.168.6.252", "10.68.6.219"},
	"10.68.6.220-gdc-caic-ted-cacn-202411745-ecs-mid-t-6": {"192.168.6.98", "10.68.6.220"},
	"10.68.6.221-gdc-caic-ted-cacn-202411745-ecs-mid-t-7": {"192.168.6.146", "10.68.6.221"},
	"10.68.6.222-gdc-caic-ted-cacn-202411745-ecs-mid-t-8": {"192.168.6.132", "10.68.6.222"},
	"10.68.6.223-gdc-caic-ted-cacn-202411745-ecs-mid-t-9": {"192.168.6.76", "10.68.6.223"},
	"10.68.6.224-gdc-caic-ted-cacn-202411745-ecs-mid-t-10": {"192.168.6.199", "10.68.6.224"},
	"10.68.6.225-gdc-caic-ted-cacn-202411745-ecs-mid-t-11": {"192.168.6.91", "10.68.6.225"},
	"10.68.6.226-gdc-caic-ted-cacn-202411745-ecs-mid-t-12": {"192.168.6.244", "10.68.6.226"},
	"10.68.6.23-gdc-caic-ted-cacn-202411745-ecs-guankong-t-22": {"192.168.6.150", "10.68.6.23"},
	"10.68.6.230-gdc-caic-ted-cacn-202411745-ecs-mid-t-14": {"192.168.6.36", "10.68.6.230"},
	"10.68.6.231-gdc-caic-ted-cacn-202411745-ecs-mid-t-15": {"192.168.6.239", "10.68.6.231"},
	"10.68.6.232-gdc-caic-ted-cacn-202411745-ecs-mid-t-16": {"192.168.6.66", "10.68.6.232"},
	"10.68.6.233-gdc-caic-ted-cacn-202411745-ecs-mid-t-17": {"192.168.6.104", "10.68.6.233"},
	"10.68.6.234-gdc-caic-ted-cacn-202411745-ecs-mid-t-18": {"192.168.6.115", "10.68.6.234"},
	"10.68.6.235-gdc-caic-ted-cacn-202411745-ecs-mid-t-19": {"192.168.6.215", "10.68.6.235"},
	"10.68.6.236-gdc-caic-ted-cacn-202411745-ecs-mid-t-20": {"192.168.6.119", "10.68.6.236"},
	"10.68.6.237-gdc-caic-ted-cacn-202411745-ecs-mid-t-21": {"192.168.6.88", "10.68.6.237"},
	"10.68.6.238-gdc-caic-ted-cacn-202411745-ecs-mid-t-22": {"192.168.6.54", "10.68.6.238"},
	"10.68.6.239-gdc-caic-ted-cacn-202411745-ecs-mid-t-23": {"192.168.6.218", "10.68.6.239"},
	"10.68.6.240-gdc-caic-ted-cacn-202411745-ecs-mid-t-24": {"192.168.6.5", "10.68.6.240"},
	"10.68.6.241-gdc-caic-ted-cacn-202411745-ecs-mid-t-25": {"192.168.6.207", "10.68.6.241"},
	"10.68.6.25-gdc-caic-ted-caic-202516846-ecs-lxtest-t-1": {"192.168.6.151", "10.68.6.25"},
	"10.68.6.26-gdc-caic-ted-dbs-202544838-ecs-node-t-7": {"192.168.6.27", "10.68.6.26"},
	"10.68.6.27-gdc-caic-ted-dbs-202544838-ecs-node-t-8": {"192.168.6.186", "10.68.6.27"},
	"10.68.6.28-gdc-caic-ted-cacn-202411745-ecs-mid-t-29": {"192.168.6.250", "10.68.6.28"},
	"10.68.6.29-gdc-caic-ted-cacn-202411745-ecs-worker-t-1": {"192.168.6.173", "10.68.6.29"},
	"10.68.6.30-gdc-caic-ted-cacn-202411745-ecs-mid-t-30": {"192.168.6.226", "10.68.6.30"},
	"10.68.6.31-gdc-caic-ted-cacn-202411745-ecs-mid-t-31": {"192.168.6.108", "10.68.6.31"},
	"10.68.6.32-gdc-caic-ted-cacn-202411745-ecs-mid-t-32": {"192.168.6.176", "10.68.6.32"},
	"10.68.6.33-gdc-caic-ted-cacn-202411745-ecs-mid-t-33": {"192.168.6.19", "10.68.6.33"},
	"10.68.6.34-gdc-caic-ted-cacn-202411745-ecs-mid-t-1": {"192.168.6.55", "10.68.6.34"},
	"10.68.6.34-gdc-caic-ted-cacn-202411745-ecs-mid-t-34": {"192.168.6.55", "10.68.6.34"},
	"10.68.6.35-gdc-caic-ted-cacn-202411745-ecs-devops-t-11": {"192.168.6.149", "10.68.6.35"},
	"10.68.6.36-gdc-caic-ted-cacn-202411745-ecs-bushu-t-1": {"192.168.6.22", "10.68.6.36"},
	"10.68.6.36-gdc-caic-ted-cacn-202411745-ecs-bushuji-t-1": {"192.168.6.22", "10.68.6.36"},
	"10.68.6.37-gdc-caic-ted-cacn-202411745-ecs-mid-t-38": {"192.168.6.81", "10.68.6.37"},
	"10.68.6.38-gdc-caic-ted-caic-202411745-ecs-mid-t-39": {"192.168.6.10", "10.68.6.38"},
	"10.68.6.39-gdc-caic-ted-cacn-202411745-ecs-mid-t-37": {"192.168.6.49", "10.68.6.39"},
	"10.68.6.40-gdc-caic-ted-cacn-202411745-ecs-mid-t-36": {"192.168.6.154", "10.68.6.40"},
	"10.68.6.41-gdc-caic-ted-cacn-202411745-ecs-worker-t-1": {"192.168.6.221", "10.68.6.41"},
	"10.68.6.42-gdc-caic-ted-cacn-202411745-ecs-worker-t-2": {"192.168.6.45", "10.68.6.42"},
	"10.68.6.43-gdc-caic-ted-cacn-202411745-ecs-mid-t-35": {"192.168.6.164", "10.68.6.43"},
	"10.68.6.47-gdc-caic-ted-caic-202411745-ecs-other-t-1": {"192.168.6.147", "10.68.6.47"},
	"10.68.6.48-gdc-caic-ted-caic-202411745-ecs-other-t-2": {"192.168.6.58", "10.68.6.48"},
	"10.68.6.5-gdc-caic-ted-cacn-202411745-ecs-guankong-t-2": {"192.168.6.210", "10.68.6.5"},
	"10.68.6.53-gdc-caic-ted-test-202516846-ecs-node-t-1": {"192.168.6.196", "10.68.6.53"},
	"10.68.6.6-gdc-caic-ted-cacn-202411745-ecs-worker-t-33": {"192.168.6.96", "10.68.6.6"},
	"10.68.6.65-gdc-caic-ted-cacn-202411745-ecs-devops-t-3": {"192.168.6.160", "10.68.6.65"},
	"10.68.6.7-gdc-caic-ted-cacn-202411745-ecs-worker-t-32": {"192.168.6.183", "10.68.6.7"},
	"10.68.6.8-gdc-caic-ted-cacn-202411745-ecs-worker-t-34": {"192.168.6.230", "10.68.6.8"},
	"10.68.6.9-gdc-caic-ted-cacn-202411745-ecs-devops-t-15": {"192.168.6.120", "10.68.6.9"},
	"10.68.6.96-gdc-caic-ted-cacn-202411745-ecs-mid-t-1": {"192.168.6.18", "10.68.6.96"},
	"10.68.6.99-gdc-caic-ted-caic-202411900-ecs-node-t-2": {"192.168.6.247", "10.68.6.99"},
	"10.68.62.1-gdc-caic-ted-portal-202214709-ecs-db-p-1": {"192.168.62.69", "10.68.62.1"},
	"10.68.62.10-gdc-caic-ted-sac-202116314-ecs-db-p-2": {"192.168.62.61", "10.68.62.10"},
	"10.68.62.100-gdc-caic-ted-gpm-60286-ecs-node-p-24": {"192.168.62.54", "10.68.62.100"},
	"10.68.62.101-gdc-caic-ted-gpm-60286-ecs-node-p-25": {"192.168.62.114", "10.68.62.101"},
	"10.68.62.102-gdc-caic-ted-gpm-60286-ecs-node-p-26": {"192.168.62.2", "10.68.62.102"},
	"10.68.62.103-gdc-caic-ted-gpmai-202412285-ecs-node-p-1": {"192.168.62.219", "10.68.62.103"},
	"10.68.62.104-gdc-caic-ted-gpmai-202412285-ecs-node-p-2": {"192.168.62.222", "10.68.62.104"},
	"10.68.62.105-gdc-caic-ted-gpmai-202412285-ecs-node-p-3": {"192.168.62.32", "10.68.62.105"},
	"10.68.62.106-gdc-caic-ted-gpmai-202412285-ecs-node-p-4": {"192.168.62.51", "10.68.62.106"},
	"10.68.62.107-gdc-caic-ted-gpmai-202412285-ecs-node-p-5": {"192.168.62.111", "10.68.62.107"},
	"10.68.62.108-gdc-caic-ted-gpmai-202412285-ecs-node-p-6": {"192.168.62.250", "10.68.62.108"},
	"10.68.62.109-gdc-caic-ted-gpmai-202412285-ecs-node-p-7": {"192.168.62.189", "10.68.62.109"},
	"10.68.62.110-gdc-caic-ted-gpmai-202412285-ecs-node-p-8": {"192.168.62.199", "10.68.62.110"},
	"10.68.62.111-gdc-caic-ted-gpmai-202412285-ecs-node-p-9": {"192.168.62.86", "10.68.62.111"},
	"10.68.62.120-gdc-caic-ted-gpm-60286-ecs-node-p-4": {"192.168.62.179", "10.68.62.120"},
	"10.68.62.121-gdc-caic-ted-gpm-60286-ecs-node-p-5": {"192.168.62.145", "10.68.62.121"},
	"10.68.62.122-gdc-caic-ted-gpm-60286-ecs-node-p-6": {"192.168.62.110", "10.68.62.122"},
	"10.68.62.123-gdc-caic-ted-gpm-60286-ecs-node-p-7": {"192.168.62.23", "10.68.62.123"},
	"10.68.62.124-gdc-caic-ted-gpm-60286-ecs-node-p-8": {"192.168.62.20", "10.68.62.124"},
	"10.68.62.125-gdc-caic-ted-gpm-60286-ecs-node-p-9": {"192.168.62.150", "10.68.62.125"},
	"10.68.62.126-gdc-caic-ted-gpm-60286-ecs-node-p-10": {"192.168.62.202", "10.68.62.126"},
	"10.68.62.127-gdc-caic-ted-gpm-60286-ecs-node-p-11": {"192.168.62.132", "10.68.62.127"},
	"10.68.62.128-gdc-caic-ted-gpm-60286-ecs-node-p-12": {"192.168.62.127", "10.68.62.128"},
	"10.68.62.129-gdc-caic-ted-gpm-60286-ecs-node-p-13": {"192.168.62.159", "10.68.62.129"},
	"10.68.62.130-gdc-caic-ted-gpm-60286-ecs-node-p-14": {"192.168.62.183", "10.68.62.130"},
	"10.68.62.131-gdc-caic-ted-gpm-60286-ecs-node-p-15": {"192.168.62.236", "10.68.62.131"},
	"10.68.62.132-gdc-caic-ted-gpm-60286-ecs-node-p-16": {"192.168.62.249", "10.68.62.132"},
	"10.68.62.133-gdc-caic-ted-gpm-60286-ecs-node-p-17": {"192.168.62.147", "10.68.62.133"},
	"10.68.62.134-gdc-caic-ted-gpm-60286-ecs-node-p-18": {"192.168.62.226", "10.68.62.134"},
	"10.68.62.135-gdc-caic-ted-gpm-60286-ecs-node-p-19": {"192.168.62.168", "10.68.62.135"},
	"10.68.62.136-gdc-caic-ted-gpm-60286-ecs-node-p-20": {"192.168.62.207", "10.68.62.136"},
	"10.68.62.137-gdc-caic-ted-gpm-60286-ecs-node-p-21": {"192.168.62.205", "10.68.62.137"},
	"10.68.62.138-gdc-caic-ted-gpm-60286-ecs-node-p-22": {"192.168.62.231", "10.68.62.138"},
	"10.68.62.139-gdc-caic-ted-gpm-60286-ecs-node-p-23": {"192.168.62.167", "10.68.62.139"},
	"10.68.62.140-gdc-caic-ted-gpm-60286-ecs-beifen-p-39": {"192.168.62.165", "10.68.62.140"},
	"10.68.62.2-gdc-caic-ted-portal-202214709-ecs-db-p-2": {"192.168.62.29", "10.68.62.2"},
	"10.68.62.251-gdc-caic-ted-caic-202411900-ecs-jianhuo-p-27": {"192.168.62.72", "10.68.62.251"},
	"10.68.62.252-gdc-caic-ted-caic-202411900-ecs-jianhuo-p-28": {"192.168.62.200", "10.68.62.252"},
	"10.68.62.3-gdc-caic-ted-portal-202214709-ecs-node-p-3": {"192.168.62.180", "10.68.62.3"},
	"10.68.62.9-gdc-caic-ted-sac-202116314-ecs-db-p-1": {"192.168.62.33", "10.68.62.9"},
	"10.68.63.1-gdc-caic-ted-tianshu-202211895-ecs-node-p-1": {"192.168.64.4", "10.68.63.1"},
	"10.68.63.10-gdc-caic-ted-cacn-202411745-ecs-worker-p-14": {"192.168.64.204", "10.68.63.10"},
	"10.68.63.11-gdc-caic-ted-cacn-202411745-ecs-worker-p-15": {"192.168.64.19", "10.68.63.11"},
	"10.68.63.12-gdc-caic-ted-cacn-202411745-ecs-worker-p-16": {"192.168.64.51", "10.68.63.12"},
	"10.68.63.13-gdc-caic-ted-cacn-202411745-ecs-worker-p-17": {"192.168.64.129", "10.68.63.13"},
	"10.68.63.14-gdc-caic-ted-tianshu-202211895-ecs-node-p-4": {"192.168.64.211", "10.68.63.14"},
	"10.68.63.15-gdc-caic-ted-tianshu-202211895-ecs-node-p-5": {"192.168.64.240", "10.68.63.15"},
	"10.68.63.2-gdc-caic-ted-tianshu-202211895-ecs-node-p-2": {"192.168.64.70", "10.68.63.2"},
	"10.68.63.3-gdc-caic-ted-tianshu-202211895-ecs-node-p-3": {"192.168.64.182", "10.68.63.3"},
	"10.68.63.4-gdc-caic-ted-cacn-202411745-ecs-worker-p-8": {"192.168.64.117", "10.68.63.4"},
	"10.68.63.5-gdc-caic-ted-cacn-202411745-ecs-worker-p-9": {"192.168.64.22", "10.68.63.5"},
	"10.68.63.6-gdc-caic-ted-cacn-202411745-ecs-worker-p-10": {"192.168.64.110", "10.68.63.6"},
	"10.68.63.7-gdc-caic-ted-cacn-202411745-ecs-worker-p-11": {"192.168.64.171", "10.68.63.7"},
	"10.68.63.8-gdc-caic-ted-cacn-202411745-ecs-worker-p-12": {"192.168.64.158", "10.68.63.8"},
	"10.68.63.9-gdc-caic-ted-cacn-202411745-ecs-worker-p-13": {"192.168.64.124", "10.68.63.9"},
	"10.68.64.100-gdc-caic-ted-cacn-202411745-ecs-midworker-p-3": {"192.168.64.165", "10.68.64.100"},
	"10.68.64.101-gdc-caic-ted-gpm-60286-ecs-node-p-30": {"192.168.62.208", "10.68.64.101"},
	"10.68.64.102-gdc-caic-ted-gpm-60286-ecs-node-p-31": {"192.168.62.198", "10.68.64.102"},
	"10.68.64.103-gdc-caic-ted-gpm-60286-ecs-node-p-32": {"192.168.62.146", "10.68.64.103"},
	"10.68.64.104-gdc-caic-ted-gpm-60286-ecs-node-p-33": {"192.168.62.85", "10.68.64.104"},
	"10.68.64.105-gdc-caic-ted-gpm-60286-ecs-node-p-34": {"192.168.62.182", "10.68.64.105"},
	"10.68.64.106-gdc-caic-ted-gpm-60286-ecs-node-p-35": {"192.168.62.142", "10.68.64.106"},
	"10.68.64.107-gdc-caic-ted-gpm-60286-ecs-node-p-36": {"192.168.62.160", "10.68.64.107"},
	"10.68.64.108-gdc-caic-ted-gpm-60286-ecs-node-p-37": {"192.168.62.95", "10.68.64.108"},
	"10.68.64.109-gdc-caic-ted-cacn-202411745-ecs-midworker-p-5": {"192.168.64.187", "10.68.64.109"},
	"10.68.64.110-gdc-caic-ted-gpm-60286-ecs-node-p-38": {"192.168.62.43", "10.68.64.110"},
	"10.68.64.112-gdc-caic-ted-caic-202411745-ecs-web-d-3": {"192.168.64.28", "10.68.64.112"},
	"10.68.64.113-gdc-caic-ted-caic-202411745-ecs-web-d-2": {"192.168.64.36", "10.68.64.113"},
	"10.68.64.114-gdc-caic-ted-caic-202411745-ecs-web-d-1": {"192.168.64.98", "10.68.64.114"},
	"10.68.64.115-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.72", "10.68.64.115"},
	"10.68.64.116-gdc-caic-ted-caic-202411745-ecs-web-p-2": {"192.168.64.154", "10.68.64.116"},
	"10.68.64.117-gdc-caic-ted-caic-202411745-ecs-web-p-3": {"192.168.64.203", "10.68.64.117"},
	"10.68.64.118-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.102", "10.68.64.118"},
	"10.68.64.119-gdc-caic-ted-caic-202411745-ecs-web-p-2": {"192.168.64.160", "10.68.64.119"},
	"10.68.64.120-gdc-caic-ted-caic-202411745-ecs-web-p-3": {"192.168.64.138", "10.68.64.120"},
	"10.68.64.121-gdc-caic-ted-caic-202411745-ecs-web-p-4": {"192.168.64.155", "10.68.64.121"},
	"10.68.64.122-gdc-caic-ted-caic-202411745-ecs-web-p-5": {"192.168.64.91", "10.68.64.122"},
	"10.68.64.123-gdc-caic-ted-caic-202411745-ecs-web-p-6": {"192.168.64.87", "10.68.64.123"},
	"10.68.64.124-gdc-caic-ted-caic-202411745-ecs-web-p-7": {"192.168.64.38", "10.68.64.124"},
	"10.68.64.125-gdc-caic-ted-caic-202411745-ecs-web-p-8": {"192.168.64.233", "10.68.64.125"},
	"10.68.64.127-gdc-caic-ted-caic-202411745-ecs-web-p-10": {"192.168.64.159", "10.68.64.127"},
	"10.68.64.131-gdc-caic-ted-caic-202411745-ecs-web-p-9": {"192.168.64.146", "10.68.64.131"},
	"10.68.64.132-gdc-caic-ted-caic-202411745-ecs-web-p-10": {"192.168.64.235", "10.68.64.132"},
	"10.68.64.133-gdc-caic-ted-caic-202411745-ecs-web-p-11": {"192.168.64.14", "10.68.64.133"},
	"10.68.64.134-gdc-caic-ted-caic-202411745-ecs-web-p-12": {"192.168.64.18", "10.68.64.134"},
	"10.68.64.135-gdc-caic-ted-caic-202411745-ecs-web-p-13": {"192.168.64.201", "10.68.64.135"},
	"10.68.64.136-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.95", "10.68.64.136"},
	"10.68.64.137-gdc-caic-ted-caic-202411745-ecs-web-p-2": {"192.168.64.131", "10.68.64.137"},
	"10.68.64.138-gdc-caic-ted-caic-202411745-ecs-web-p-3": {"192.168.64.198", "10.68.64.138"},
	"10.68.64.139-gdc-caic-ted-caic-202411745-ecs-web-p-4": {"192.168.64.40", "10.68.64.139"},
	"10.68.64.140-gdc-caic-ted-caic-202411745-ecs-web-p-5": {"192.168.64.59", "10.68.64.140"},
	"10.68.64.141-gdc-caic-ted-caic-202411745-ecs-web-p-6": {"192.168.64.141", "10.68.64.141"},
	"10.68.64.142-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.67", "10.68.64.142"},
	"10.68.64.143-gdc-caic-ted-caic-202411745-ecs-web-p-2": {"192.168.64.182", "10.68.64.143"},
	"10.68.64.144-gdc-caic-ted-caic-202411745-ecs-web-p-3": {"192.168.64.92", "10.68.64.144"},
	"10.68.64.145-gdc-caic-ted-caic-202411745-ecs-web-p-4": {"192.168.64.167", "10.68.64.145"},
	"10.68.64.146-gdc-caic-ted-caic-202411745-ecs-web-p-5": {"192.168.64.132", "10.68.64.146"},
	"10.68.64.147-gdc-caic-ted-caic-202411745-ecs-web-p-6": {"192.168.64.119", "10.68.64.147"},
	"10.68.64.148-gdc-caic-ted-caic-202411745-ecs-web-p-7": {"192.168.64.21", "10.68.64.148"},
	"10.68.64.149-gdc-caic-ted-caic-202411745-ecs-web-p-8": {"192.168.64.26", "10.68.64.149"},
	"10.68.64.150-gdc-caic-ted-caic-202411745-ecs-web-p-9": {"192.168.64.178", "10.68.64.150"},
	"10.68.64.151-gdc-caic-ted-caic-202411745-ecs-web-p-10": {"192.168.64.39", "10.68.64.151"},
	"10.68.64.152-gdc-caic-ted-caic-202411745-ecs-web-p-11": {"192.168.64.192", "10.68.64.152"},
	"10.68.64.153-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.156", "10.68.64.153"},
	"10.68.64.154-gdc-caic-ted-caic-202411745-ecs-web-p-2": {"192.168.64.85", "10.68.64.154"},
	"10.68.64.155-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.60", "10.68.64.155"},
	"10.68.64.156-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.184", "10.68.64.156"},
	"10.68.64.157-gdc-caic-ted-caic-202411745-ecs-web-p-2": {"192.168.64.169", "10.68.64.157"},
	"10.68.64.158-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.209", "10.68.64.158"},
	"10.68.64.159-gdc-caic-ted-caic-202411745-ecs-web-p-2": {"192.168.64.175", "10.68.64.159"},
	"10.68.64.161-gdc-caic-ted-itapp2026105-202542515-ecs-app-p-1": {"192.168.64.196", "10.68.64.161"},
	"10.68.64.162-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.189", "10.68.64.162"},
	"10.68.64.163-gdc-caic-ted-caic-202411745-ecs-web-p-2": {"192.168.64.10", "10.68.64.163"},
	"10.68.64.164-gdc-caic-ted-caic-202411745-ecs-web-p-3": {"192.168.64.114", "10.68.64.164"},
	"10.68.64.165-gdc-caic-ted-caic-202411745-ecs-web-p-4": {"192.168.64.58", "10.68.64.165"},
	"10.68.64.166-gdc-caic-ted-caic-202411745-ecs-web-p-1": {"192.168.64.163", "10.68.64.166"},
	"10.68.64.167-gdc-caic-ted-caic-202411745-ecs-web-p-2": {"192.168.64.223", "10.68.64.167"},
	"10.68.64.20-gdc-caic-ted-cacn-202411745-ecs-guankong-p-1": {"192.168.64.176", "10.68.64.20"},
	"10.68.64.200-gdc-caic-ted-caic-202411745-ecs-ops-p-1": {"192.168.64.191", "10.68.64.200"},
	"10.68.64.21-gdc-caic-ted-cacn-202411745-ecs-guankong-p-2": {"192.168.64.208", "10.68.64.21"},
	"10.68.64.22-gdc-caic-ted-cacn-202411745-ecs-guankong-p-3": {"192.168.64.227", "10.68.64.22"},
	"10.68.64.23-gdc-caic-ted-cacn-202411745-ecs-guankong-p-4": {"192.168.64.27", "10.68.64.23"},
	"10.68.64.24-gdc-caic-ted-cacn-202411745-ecs-guankong-p-5": {"192.168.64.214", "10.68.64.24"},
	"10.68.64.25-gdc-caic-ted-cacn-202411745-ecs-guankong-p-6": {"192.168.64.49", "10.68.64.25"},
	"10.68.64.26-gdc-caic-ted-cacn-202411745-ecs-guankong-p-7": {"192.168.64.64", "10.68.64.26"},
	"10.68.64.27-gdc-caic-ted-cacn-202411745-ecs-guankong-p-8": {"192.168.64.29", "10.68.64.27"},
	"10.68.64.28-gdc-caic-ted-cacn-202411745-ecs-guankong-p-9": {"192.168.64.63", "10.68.64.28"},
	"10.68.64.29-gdc-caic-ted-cacn-202411745-ecs-guankong-p-10": {"192.168.64.93", "10.68.64.29"},
	"10.68.64.30-gdc-caic-ted-cacn-202411745-ecs-guankong-p-11": {"192.168.64.89", "10.68.64.30"},
	"10.68.64.31-gdc-caic-ted-cacn-202411745-ecs-guankong-p-12": {"192.168.64.13", "10.68.64.31"},
	"10.68.64.32-gdc-caic-ted-cacn-202411745-ecs-guankong-p-13": {"192.168.64.197", "10.68.64.32"},
	"10.68.64.33-gdc-caic-ted-cacn-202411745-ecs-guankong-p-14": {"192.168.64.245", "10.68.64.33"},
	"10.68.64.34-gdc-caic-ted-cacn-202411745-ecs-guankong-p-15": {"192.168.64.247", "10.68.64.34"},
	"10.68.64.35-gdc-caic-ted-cacn-202411745-ecs-guankong-p-16": {"192.168.64.218", "10.68.64.35"},
	"10.68.64.36-gdc-caic-ted-cacn-202411745-ecs-mid-p-1": {"192.168.64.168", "10.68.64.36"},
	"10.68.64.37-gdc-caic-ted-cacn-202411745-ecs-mid-p-2": {"192.168.64.128", "10.68.64.37"},
	"10.68.64.38-gdc-caic-ted-cacn-202411745-ecs-mid-p-3": {"192.168.64.123", "10.68.64.38"},
	"10.68.64.39-gdc-caic-ted-cacn-202411745-ecs-mid-p-4": {"192.168.64.77", "10.68.64.39"},
	"10.68.64.4-gdc-caic-ted-gpm-60286-ecs-node-p-29": {"192.168.62.171", "10.68.64.4"},
	"10.68.64.40-gdc-caic-ted-cacn-202411745-ecs-mid-p-5": {"192.168.64.231", "10.68.64.40"},
	"10.68.64.41-gdc-caic-ted-cacn-202411745-ecs-mid-p-6": {"192.168.64.149", "10.68.64.41"},
	"10.68.64.42-gdc-caic-ted-cacn-202411745-ecs-mid-p-7": {"192.168.64.71", "10.68.64.42"},
	"10.68.64.43-gdc-caic-ted-cacn-202411745-ecs-mid-p-8": {"192.168.64.32", "10.68.64.43"},
	"10.68.64.44-gdc-caic-ted-cacn-202411745-ecs-mid-p-9": {"192.168.64.246", "10.68.64.44"},
	"10.68.64.45-gdc-caic-ted-cacn-202411745-ecs-mid-p-10": {"192.168.64.104", "10.68.64.45"},
	"10.68.64.46-gdc-caic-ted-cacn-202411745-ecs-mid-p-11": {"192.168.64.157", "10.68.64.46"},
	"10.68.64.47-gdc-caic-ted-cacn-202411745-ecs-mid-p-12": {"192.168.64.6", "10.68.64.47"},
	"10.68.64.48-gdc-caic-ted-cacn-202411745-ecs-mid-p-13": {"192.168.64.83", "10.68.64.48"},
	"10.68.64.49-gdc-caic-ted-cacn-202411745-ecs-mid-p-14": {"192.168.64.234", "10.68.64.49"},
	"10.68.64.50-gdc-caic-ted-cacn-202411745-ecs-mid-p-15": {"192.168.64.151", "10.68.64.50"},
	"10.68.64.51-gdc-caic-ted-cacn-202411745-ecs-mid-p-16": {"192.168.64.139", "10.68.64.51"},
	"10.68.64.52-gdc-caic-ted-cacn-202411745-ecs-mid-p-17": {"192.168.64.53", "10.68.64.52"},
	"10.68.64.53-gdc-caic-ted-cacn-202411745-ecs-mid-p-18": {"192.168.64.130", "10.68.64.53"},
	"10.68.64.54-gdc-caic-ted-cacn-202411745-ecs-mid-p-19": {"192.168.64.121", "10.68.64.54"},
	"10.68.64.55-gdc-caic-ted-cacn-202411745-ecs-mid-p-20": {"192.168.64.188", "10.68.64.55"},
	"10.68.64.56-gdc-caic-ted-cacn-202411745-ecs-mid-p-21": {"192.168.64.177", "10.68.64.56"},
	"10.68.64.57-gdc-caic-ted-cacn-202411745-ecs-mid-p-22": {"192.168.64.215", "10.68.64.57"},
	"10.68.64.58-gdc-caic-ted-cacn-202411745-ecs-mid-p-23": {"192.168.64.212", "10.68.64.58"},
	"10.68.64.59-gdc-caic-ted-cacn-202411745-ecs-mid-p-24": {"192.168.64.30", "10.68.64.59"},
	"10.68.64.60-gdc-caic-ted-tianshu-202211895-ecs-tiaoban-p-1": {"192.168.64.143", "10.68.64.60"},
	"10.68.64.62-gdc-caic-ted-cacn-202411745-ecs-mid-p-25": {"192.168.64.96", "10.68.64.62"},
	"10.68.64.63-gdc-caic-ted-cacn-202411745-ecs-worker-p-1": {"192.168.64.251", "10.68.64.63"},
	"10.68.64.64-gdc-caic-ted-cacn-202411745-ecs-worker-p-2": {"192.168.64.99", "10.68.64.64"},
	"10.68.64.65-gdc-caic-ted-cacn-202411745-ecs-worker-p-3": {"192.168.64.206", "10.68.64.65"},
	"10.68.64.66-gdc-caic-ted-cacn-202411745-ecs-worker-p-4": {"192.168.64.249", "10.68.64.66"},
	"10.68.64.67-gdc-caic-ted-cacn-202411745-ecs-worker-p-5": {"192.168.64.35", "10.68.64.67"},
	"10.68.64.68-gdc-caic-ted-cacn-202411745-ecs-worker-p-6": {"192.168.64.44", "10.68.64.68"},
	"10.68.64.69-gdc-caic-ted-cacn-202411745-ecs-worker-p-7": {"192.168.64.221", "10.68.64.69"},
	"10.68.64.72-gdc-caic-ted-cacn-202411745-ecs-mid-p-9": {"192.168.64.43", "10.68.64.72"},
	"10.68.64.73-gdc-caic-ted-cacn-202411745-ecs-worker-p-18": {"192.168.64.150", "10.68.64.73"},
	"10.68.64.75-gdc-caic-ted-cacn-202411745-ecs-mid-p-10": {"192.168.64.9", "10.68.64.75"},
	"10.68.64.76-gdc-caic-ted-cacn-202411745-ecs-mid-p-11": {"192.168.64.238", "10.68.64.76"},
	"10.68.64.77-gdc-caic-ted-cacn-202411745-ecs-mid-p-12": {"192.168.64.242", "10.68.64.77"},
	"10.68.64.78-gdc-caic-ted-cacn-202411745-ecs-mid-p-13": {"192.168.64.56", "10.68.64.78"},
	"10.68.64.79-gdc-caic-ted-cacn-202411745-ecs-mid-p-14": {"192.168.64.152", "10.68.64.79"},
	"10.68.64.80-gdc-caic-ted-cacn-202411745-ecs-mid-p-15": {"192.168.64.86", "10.68.64.80"},
	"10.68.64.81-gdc-caic-ted-cacn-202411745-ecs-worker-p-1": {"192.168.64.76", "10.68.64.81"},
	"10.68.64.82-gdc-caic-ted-cacn-202411745-ecs-worker-p-2": {"192.168.64.33", "10.68.64.82"},
	"10.68.64.83-gdc-caic-ted-cacn-202411745-ecs-worker-p-3": {"192.168.64.217", "10.68.64.83"},
	"10.68.64.84-gdc-caic-ted-cacn-202411745-ecs-worker-p-4": {"192.168.64.228", "10.68.64.84"},
	"10.68.64.85-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-7": {"192.168.64.75", "10.68.64.85"},
	"10.68.64.86-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-8": {"192.168.64.135", "10.68.64.86"},
	"10.68.64.87-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-11": {"192.168.64.162", "10.68.64.87"},
	"10.68.64.88-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-12": {"192.168.64.229", "10.68.64.88"},
	"10.68.64.89-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-10": {"192.168.64.24", "10.68.64.89"},
	"10.68.64.90-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-9": {"192.168.64.88", "10.68.64.90"},
	"10.68.64.91-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-4": {"192.168.64.45", "10.68.64.91"},
	"10.68.64.92-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-3": {"192.168.64.254", "10.68.64.92"},
	"10.68.64.93-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-5": {"192.168.64.241", "10.68.64.93"},
	"10.68.64.94-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-6": {"192.168.64.62", "10.68.64.94"},
	"10.68.64.95-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-2": {"192.168.64.202", "10.68.64.95"},
	"10.68.64.96-gdc-caic-ted-cacn-202411745-ecs-yewuworker-p-1": {"192.168.64.207", "10.68.64.96"},
	"10.68.64.97-gdc-caic-ted-cacn-202411745-ecs-midworker-p-1": {"192.168.64.100", "10.68.64.97"},
	"10.68.64.98-gdc-caic-ted-cacn-202411745-ecs-midworker-p-2": {"192.168.64.78", "10.68.64.98"},
	"10.68.64.99-gdc-caic-ted-cacn-202411745-ecs-midworker-p-3": {"192.168.64.16", "10.68.64.99"},
	"10.68.65.10-gdc-caic-ted-caic-202411900-ecs-yingfei-p-2": {"192.168.65.54", "10.68.65.10"},
	"10.68.65.101-gdc-caic-ted-cacn-202411745-ecs-hemibushuji-p-1": {"192.168.118.127", "10.68.65.101"},
	"10.68.65.102-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-1": {"192.168.118.229", "10.68.65.102"},
	"10.68.65.103-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-2": {"192.168.118.174", "10.68.65.103"},
	"10.68.65.104-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-3": {"192.168.118.28", "10.68.65.104"},
	"10.68.65.105-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-4": {"192.168.118.96", "10.68.65.105"},
	"10.68.65.106-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-5": {"192.168.118.131", "10.68.65.106"},
	"10.68.65.107-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-6": {"192.168.118.170", "10.68.65.107"},
	"10.68.65.108-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-7": {"192.168.118.133", "10.68.65.108"},
	"10.68.65.109-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-8": {"192.168.118.4", "10.68.65.109"},
	"10.68.65.11-gdc-caic-ted-officeagent-202211614-ecs-db-p-3": {"192.168.65.88", "10.68.65.11"},
	"10.68.65.110-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-9": {"192.168.118.13", "10.68.65.110"},
	"10.68.65.111-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-10": {"192.168.118.124", "10.68.65.111"},
	"10.68.65.112-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-11": {"192.168.118.252", "10.68.65.112"},
	"10.68.65.113-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-12": {"192.168.118.122", "10.68.65.113"},
	"10.68.65.114-gdc-caic-ted-cacn-202411745-ecs-guankonghemi-p-13": {"192.168.118.166", "10.68.65.114"},
	"10.68.65.115-gdc-caic-ted-cacn-202411745-ecs-hemiyewbushuji-p-1": {"192.168.121.183", "10.68.65.115"},
	"10.68.65.117-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-2": {"192.168.121.137", "10.68.65.117"},
	"10.68.65.118-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-3": {"192.168.121.51", "10.68.65.118"},
	"10.68.65.119-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-4": {"192.168.121.161", "10.68.65.119"},
	"10.68.65.12-gdc-caic-ted-officeagent-202211614-ecs-db-p-4": {"192.168.65.95", "10.68.65.12"},
	"10.68.65.120-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-5": {"192.168.121.20", "10.68.65.120"},
	"10.68.65.121-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-6": {"192.168.121.202", "10.68.65.121"},
	"10.68.65.122-gdc-caic-ted-cacn-202411745-ecs-hemiyewu-p-7": {"192.168.121.92", "10.68.65.122"},
	"10.68.65.127-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-1": {"192.168.120.251", "10.68.65.127"},
	"10.68.65.128-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-1": {"192.168.120.30", "10.68.65.128"},
	"10.68.65.129-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-2": {"192.168.120.73", "10.68.65.129"},
	"10.68.65.13-gdc-caic-ted-officeagent-202211614-ecs-db-p-5": {"192.168.65.138", "10.68.65.13"},
	"10.68.65.130-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-3": {"192.168.120.250", "10.68.65.130"},
	"10.68.65.131-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-4": {"192.168.120.211", "10.68.65.131"},
	"10.68.65.132-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-5": {"192.168.120.117", "10.68.65.132"},
	"10.68.65.133-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-6": {"192.168.120.63", "10.68.65.133"},
	"10.68.65.134-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-7": {"192.168.120.172", "10.68.65.134"},
	"10.68.65.135-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-8": {"192.168.120.106", "10.68.65.135"},
	"10.68.65.136-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-9": {"192.168.120.184", "10.68.65.136"},
	"10.68.65.137-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-10": {"192.168.120.38", "10.68.65.137"},
	"10.68.65.138-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-11": {"192.168.120.47", "10.68.65.138"},
	"10.68.65.139-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-12": {"192.168.120.142", "10.68.65.139"},
	"10.68.65.14-gdc-caic-ted-officeagent-202211614-ecs-db-p-6": {"192.168.65.9", "10.68.65.14"},
	"10.68.65.140-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-13": {"192.168.120.170", "10.68.65.140"},
	"10.68.65.141-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-14": {"192.168.120.13", "10.68.65.141"},
	"10.68.65.142-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-15": {"192.168.120.194", "10.68.65.142"},
	"10.68.65.143-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-16": {"192.168.120.88", "10.68.65.143"},
	"10.68.65.144-gdc-caic-ted-cacn-202411745-ecs-hemimiddle-p-17": {"192.168.120.231", "10.68.65.144"},
	"10.68.65.15-gdc-caic-ted-aitrack-43225-ecs-db-p-1": {"192.168.65.239", "10.68.65.15"},
	"10.68.65.150-gdc-caic-lxgc-cacn-202411745-ecs-hemiaibushuji-p-1": {"192.168.122.136", "10.68.65.150"},
	"10.68.65.16-gdc-caic-ted-aitrack-43225-ecs-db-p-2": {"192.168.65.175", "10.68.65.16"},
	"10.68.65.17-gdc-caic-ted-caic-202411900-ecs-yingfei-p-3": {"192.168.65.224", "10.68.65.17"},
	"10.68.65.18-gdc-caic-ted-caic-202411900-ecs-yingfei-p-4": {"192.168.65.20", "10.68.65.18"},
	"10.68.65.19-gdc-caic-ted-rdpmai-40545-ecs-web-p-1": {"192.168.65.105", "10.68.65.19"},
	"10.68.65.21-gdc-caic-ted-cda-63645-ecs-web-p-1": {"192.168.65.116", "10.68.65.21"},
	"10.68.65.22-gdc-caic-ted-tsportal-202429521-ecs-dbs-p-1": {"192.168.65.108", "10.68.65.22"},
	"10.68.65.23-gdc-caic-ted-tsportal-202214709-ecs-dbs-p-2": {"192.168.65.7", "10.68.65.23"},
	"10.68.65.24-gdc-caic-ted-tsportal-202429521-ecs-xxljob-p-1": {"192.168.65.140", "10.68.65.24"},
	"10.68.65.25-gdc-caic-ted-tsportal-202214709-ecs-xxljob-p-2": {"192.168.65.231", "10.68.65.25"},
	"10.68.65.26-gdc-caic-ted-pricenter-202210716-ecs-dbs-p-1": {"192.168.65.165", "10.68.65.26"},
	"10.68.65.27-gdc-caic-ted-pricenter-202210716-ecs-dbs-p-2": {"192.168.65.104", "10.68.65.27"},
	"10.68.65.28-gdc-caic-ted-itrac-202217799-ecs-xxljob-p-1": {"192.168.65.48", "10.68.65.28"},
	"10.68.65.29-gdc-caic-ted-itrac-202217799-ecs-xxljob-p-2": {"192.168.65.156", "10.68.65.29"},
	"10.68.65.30-gdc-caic-ted-itrac-202217799-ecs-xxljob-p-3": {"192.168.65.117", "10.68.65.30"},
	"10.68.65.31-gdc-caic-ted-itrac-202217799-ecs-xxljob-p-4": {"192.168.65.8", "10.68.65.31"},
	"10.68.65.32-gdc-caic-ted-eamap-202431650-ecs-bds-p-1": {"192.168.65.162", "10.68.65.32"},
	"10.68.65.33-gdc-caic-ted-eamap-202431650-ecs-bds-p-2": {"192.168.65.131", "10.68.65.33"},
	"10.68.65.34-gdc-caic-ted-mss-202210113-ecs-bds-p-1": {"192.168.65.234", "10.68.65.34"},
	"10.68.65.35-gdc-caic-ted-mss-202210113-ecs-bds-p-2": {"192.168.65.141", "10.68.65.35"},
	"10.68.65.38-gdc-caic-ted-tswid-202214709-ecs-node-p-1": {"192.168.65.111", "10.68.65.38"},
	"10.68.65.39-gdc-caic-ted-tswid-202214709-ecs-node-p-2": {"192.168.65.177", "10.68.65.39"},
	"10.68.65.42-gdc-caic-ted-fis-202539491-ecs-db-d-2": {"192.168.65.227", "10.68.65.42"},
	"10.68.65.43-gdc-caic-ted-fis-202539491-ecs-web-d-1": {"192.168.65.98", "10.68.65.43"},
	"10.68.65.44-gdc-caic-ted-tansenlin-202404254-ecs-db-t-2": {"192.168.65.106", "10.68.65.44"},
	"10.68.65.45-gdc-caic-ted-tansenlin-202404254-ecs-db-t-1": {"192.168.65.93", "10.68.65.45"},
	"10.68.65.46-gdc-caic-pmc-seaa-49044-ecs-web-p-1": {"192.168.65.121", "10.68.65.46"},
	"10.68.65.47-gdc-caic-pmc-seaa-49044-ecs-appdb-p-1": {"192.168.65.182", "10.68.65.47"},
	"10.68.65.48-gdc-caic-pmc-seaa-49044-ecs-appdb-p-2": {"192.168.65.201", "10.68.65.48"},
	"10.68.65.49-gdc-caic-ted-ICD-202304933-ecs-db-p-1": {"192.168.65.29", "10.68.65.49"},
	"10.68.65.5-gdc-caic-ted-caic-202411900-ecs-jianhuo-p-1": {"192.168.65.144", "10.68.65.5"},
	"10.68.65.50-gdc-caic-ted-ICD-202304933-ecs-db-p-2": {"192.168.65.23", "10.68.65.50"},
	"10.68.65.51-gdc-caic-ted-stem-38382-ecs-web-p-1": {"192.168.65.230", "10.68.65.51"},
	"10.68.65.52-gdc-caic-ted-stem-38382-ecs-web-p-2": {"192.168.65.102", "10.68.65.52"},
	"10.68.65.53-gdc-caic-ted-ddmblpt-202211243-ecs-db-p-1": {"192.168.65.126", "10.68.65.53"},
	"10.68.65.54-gdc-caic-ted-cabdmp-202211243-ecs-web-p-1": {"192.168.65.110", "10.68.65.54"},
	"10.68.65.55-gdc-caic-ted-ddmblpt-202211243-ecs-web-p-1": {"192.168.65.237", "10.68.65.55"},
	"10.68.65.56-gdc-caic-ted-gfcs-202211243-ecs-web-p-1": {"192.168.65.139", "10.68.65.56"},
	"10.68.65.57-gdc-caic-ted-itor-202211243-ecs-web-p-2": {"192.168.65.220", "10.68.65.57"},
	"10.68.65.58-gdc-caic-ted-itor-202211243-ecs-web-p-1": {"192.168.65.84", "10.68.65.58"},
	"10.68.65.59-gdc-caic-ted-ddmblpt-202211243-ecs-db-p-1": {"192.168.65.66", "10.68.65.59"},
	"10.68.65.6-gdc-caic-ted-caic-202411900-ecs-jianhuo-p-2": {"192.168.65.87", "10.68.65.6"},
	"10.68.65.60-gdc-caic-ted-ddmblpt-202211243-ecs-db-p-2": {"192.168.65.114", "10.68.65.60"},
	"10.68.65.61-gdc-caic-ted-aidp-202212158-ecs-web-p-1": {"192.168.65.97", "10.68.65.61"},
	"10.68.65.62-gdc-caic-ted-aidp-202212158-ecs-web-p-2": {"192.168.65.216", "10.68.65.62"},
	"10.68.65.63-gdc-caic-ted-aidp-202212158-ecs-web-p-3": {"192.168.65.14", "10.68.65.63"},
	"10.68.65.64-gdc-caic-ted-aidp-202212158-ecs-web-p-4": {"192.168.65.151", "10.68.65.64"},
	"10.68.65.65-gdc-caic-ted-aidp-202212158-ecs-web-p-5": {"192.168.65.213", "10.68.65.65"},
	"10.68.65.66-gdc-caic-ted-eppm-202206584-ecs-app-p-1": {"192.168.65.3", "10.68.65.66"},
	"10.68.65.67-gdc-caic-ted-cabdmp-202211243-ecs-app-p-1": {"192.168.65.76", "10.68.65.67"},
	"10.68.65.68-gdc-caic-ted-PPDIP-202312713-ecs-app-p-1": {"192.168.65.163", "10.68.65.68"},
	"10.68.65.69-gdc-caic-ted-PPDIP-202312713-ecs-web-p-1": {"192.168.65.206", "10.68.65.69"},
	"10.68.65.7-gdc-caic-ted-officeagent-202211614-ecs-node-p-1": {"192.168.65.157", "10.68.65.7"},
	"10.68.65.70-gdc-caic-ted-ecas-202303220-ecs-app-p-1": {"192.168.65.78", "10.68.65.70"},
	"10.68.65.71-gdc-caic-ted-ecas-202303220-ecs-app-p-2": {"192.168.65.89", "10.68.65.71"},
	"10.68.65.72-gdc-caic-ted-ecas-202303220-ecs-app-p-3": {"192.168.65.248", "10.68.65.72"},
	"10.68.65.73-gdc-caic-null-CCOCS-202210113-ecs-app-p-1": {"192.168.65.109", "10.68.65.73"},
	"10.68.65.8-gdc-caic-ted-officeagent-202211614-ecs-node-p-2": {"192.168.65.238", "10.68.65.8"},
	"10.68.65.9-gdc-caic-ted-caic-202411900-ecs-yingfei-p-1": {"192.168.65.22", "10.68.65.9"},
	"10.68.66.1-gdc-caic-ted-cacn-202411745-ecs-mid-p-26": {"192.168.64.97", "10.68.66.1"},
	"10.68.66.2-gdc-caic-ted-cacn-202411745-ecs-mid-p-27": {"192.168.64.136", "10.68.66.2"},
	"10.68.66.3-gdc-caic-ted-cacn-202411745-ecs-mid-p-28": {"192.168.64.145", "10.68.66.3"},
	"10.68.66.4-gdc-caic-ted-cacn-202411745-ecs-mid-p-29": {"192.168.64.12", "10.68.66.4"},
	"10.68.66.5-gdc-caic-ted-cacn-202411745-ecs-mid-p-30": {"192.168.64.179", "10.68.66.5"},
	"10.68.68.1-gdc-caic-ted-caic-202544838-ecs-dbsbushuji-p-1": {"192.168.68.238", "10.68.68.1"},
	"10.68.68.10-gdc-caic-ted-caic-202544838-ecs-dbsworker-p-9": {"192.168.68.193", "10.68.68.10"},
	"10.68.68.11-gdc-caic-ted-caic-202544838-ecs-dbsworker-p-10": {"192.168.68.244", "10.68.68.11"},
	"10.68.68.12-gdc-caic-ted-caic-202544838-ecs-dbsworker-p-11": {"192.168.68.134", "10.68.68.12"},
	"10.68.68.13-gdc-caic-ted-caic-202544838-ecs-dbsworker-p-12": {"192.168.68.49", "10.68.68.13"},
	"10.68.68.14-gdc-caic-ted-caic-202544838-ecs-dbsworker-p-13": {"192.168.68.231", "10.68.68.14"},
	"10.68.68.15-gdc-caic-ted-caic-202544838-ecs-dbsxitong-p-14": {"192.168.68.124", "10.68.68.15"},
	"10.68.68.16-gdc-caic-ted-caic-202544838-ecs-db-p-1": {"192.168.68.44", "10.68.68.16"},
	"10.68.68.17-gdc-caic-ted-caic-202544838-ecs-db-p-2": {"192.168.68.70", "10.68.68.17"},
	"10.68.68.18-gdc-caic-ted-caic-202544838-ecs-db-p-3": {"192.168.68.168", "10.68.68.18"},
	"10.68.68.2-gdc-caic-ted-caic-202544838-ecs-dbszhukong-p-1": {"192.168.68.26", "10.68.68.2"},
	"10.68.68.3-gdc-caic-ted-caic-202544838-ecs-dbszhukong-p-2": {"192.168.68.221", "10.68.68.3"},
	"10.68.68.4-gdc-caic-ted-caic-202544838-ecs-dbszhukong-p-3": {"192.168.68.254", "10.68.68.4"},
	"10.68.68.5-gdc-caic-ted-caic-202544838-ecs-dbsxitong-p-4": {"192.168.68.215", "10.68.68.5"},
	"10.68.68.6-gdc-caic-ted-caic-202544838-ecs-dbsxitong-p-5": {"192.168.68.188", "10.68.68.6"},
	"10.68.68.7-gdc-caic-ted-caic-202544838-ecs-dbsxitong-p-6": {"192.168.68.201", "10.68.68.7"},
	"10.68.68.8-gdc-caic-ted-caic-202544838-ecs-dbsxitong-p-7": {"192.168.68.172", "10.68.68.8"},
	"10.68.68.9-gdc-caic-ted-caic-202544838-ecs-dbsworker-p-8": {"192.168.68.52", "10.68.68.9"},
	"10.68.7.1-gdc-caic-ted-cacm-202411996-ecs-node-p-1": {"192.168.7.253", "10.68.7.1"},
	"10.68.7.2-gdc-caic-ted-cacm-202411996-ecs-node-p-2": {"192.168.7.107", "10.68.7.2"},
	"10.68.7.3-gdc-caic-ted-cacm-202411996-ecs-node-p-3": {"192.168.7.155", "10.68.7.3"},
	"10.68.7.4-gdc-caic-ted-cacm-202411996-ecs-node-p-4": {"192.168.7.36", "10.68.7.4"},
	"10.68.78.1-gdc-caic-ted-caic-202411900-ecs-cacskongming-p-1": {"192.168.78.68", "10.68.78.1"},
	"10.68.78.2-gdc-caic-ted-caic-202411900-ecs-cacskongming-p-2": {"192.168.78.180", "10.68.78.2"},
	"10.68.78.3-gdc-caic-ted-caic-202411900-ecs-cacskongming-p-3": {"192.168.78.226", "10.68.78.3"},
	"10.68.78.4-gdc-caic-ted-caic-202411900-ecs-cacskongming-p-4": {"192.168.78.44", "10.68.78.4"},
	"10.68.78.5-gdc-caic-ted-caic-202411900-ecs-cacskongming-p-5": {"192.168.78.197", "10.68.78.5"},
	"10.68.79.1-gdc-caic-ted-cacn-202411745-ecs-cacnbushuji-p-1": {"192.168.79.136", "10.68.79.1"},
	"10.68.79.10-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-9": {"192.168.79.233", "10.68.79.10"},
	"10.68.79.11-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-10": {"192.168.79.171", "10.68.79.11"},
	"10.68.79.12-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-11": {"192.168.79.53", "10.68.79.12"},
	"10.68.79.13-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-12": {"192.168.79.112", "10.68.79.13"},
	"10.68.79.14-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-13": {"192.168.79.65", "10.68.79.14"},
	"10.68.79.2-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-1": {"192.168.79.166", "10.68.79.2"},
	"10.68.79.3-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-2": {"192.168.79.94", "10.68.79.3"},
	"10.68.79.4-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-3": {"192.168.79.246", "10.68.79.4"},
	"10.68.79.5-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-4": {"192.168.79.111", "10.68.79.5"},
	"10.68.79.6-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-5": {"192.168.79.250", "10.68.79.6"},
	"10.68.79.7-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-6": {"192.168.79.73", "10.68.79.7"},
	"10.68.79.8-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-7": {"192.168.79.15", "10.68.79.8"},
	"10.68.79.9-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-8": {"192.168.79.221", "10.68.79.9"},
	"10.68.8.10-gdc-caic-cfd-finside-202211614-ecs-web-t-3": {"192.168.8.230", "10.68.8.10"},
	"10.68.8.11-gdc-caic-cfd-finside-202211614-ecs-web-t-4": {"192.168.8.113", "10.68.8.11"},
	"10.68.8.12-gdc-caic-cfd-finside-202211614-ecs-web-t-5": {"192.168.8.224", "10.68.8.12"},
	"10.68.8.13-gdc-caic-cfd-finside-202211614-ecs-web-t-6": {"192.168.8.146", "10.68.8.13"},
	"10.68.8.4-gdc-caic-ted-zhdj-202214517-ecs-node-t-1": {"192.168.8.222", "10.68.8.4"},
	"10.68.8.5-gdc-caic-ted-zhdj-202214517-ecs-node-t-2": {"192.168.8.18", "10.68.8.5"},
	"10.68.8.6-gdc-caic-ted-zhdj-202214517-ecs-node-t-3": {"192.168.8.62", "10.68.8.6"},
	"10.68.8.7-gdc-caic-cfd-finside-202211614-ecs-web-t-2": {"192.168.8.192", "10.68.8.7"},
	"10.68.8.8-gdc-caic-cfd-finside-202211614-ecs-web-t-1": {"192.168.8.70", "10.68.8.8"},
	"10.68.80.1-gdc-caic-ted-cacn-202411745-ecs-cacnwwbushuji-p-1": {"192.168.80.218", "10.68.80.1"},
	"10.68.80.10-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-9": {"192.168.80.180", "10.68.80.10"},
	"10.68.80.11-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-10": {"192.168.80.179", "10.68.80.11"},
	"10.68.80.12-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-11": {"192.168.80.133", "10.68.80.12"},
	"10.68.80.13-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-12": {"192.168.80.125", "10.68.80.13"},
	"10.68.80.15-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.80.156", "10.68.80.15"},
	"10.68.80.2-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-1": {"192.168.80.191", "10.68.80.2"},
	"10.68.80.3-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-2": {"192.168.80.75", "10.68.80.3"},
	"10.68.80.4-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-3": {"192.168.80.52", "10.68.80.4"},
	"10.68.80.5-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-4": {"192.168.80.12", "10.68.80.5"},
	"10.68.80.6-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-5": {"192.168.80.62", "10.68.80.6"},
	"10.68.80.7-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-6": {"192.168.80.95", "10.68.80.7"},
	"10.68.80.8-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-7": {"192.168.80.49", "10.68.80.8"},
	"10.68.80.9-gdc-caic-ted-cacn-202411745-ecs-cacnwwguankong-p-8": {"192.168.80.2", "10.68.80.9"},
	"10.68.81.1-gdc-caic-cfd-finside-202211614-ecs-web-p-1": {"192.168.81.95", "10.68.81.1"},
	"10.68.81.10-gdc-caic-cfd-finside-202211614-ecs-web-p-10": {"192.168.81.194", "10.68.81.10"},
	"10.68.81.11-gdc-caic-cfd-finside-202211614-ecs-web-p-11": {"192.168.81.40", "10.68.81.11"},
	"10.68.81.12-gdc-caic-cfd-finside-202211614-ecs-web-p-12": {"192.168.81.185", "10.68.81.12"},
	"10.68.81.13-gdc-caic-cfd-finside-202211614-ecs-web-p-13": {"192.168.81.192", "10.68.81.13"},
	"10.68.81.14-gdc-caic-ted-caic-202411900-ecs-jianhuo-p-1": {"192.168.81.250", "10.68.81.14"},
	"10.68.81.15-gdc-caic-ted-caic-202411900-ecs-jianhuo-p-2": {"192.168.81.45", "10.68.81.15"},
	"10.68.81.16-gdc-caic-ted-changanaidp-202212158-ecs-web-p-1": {"192.168.81.71", "10.68.81.16"},
	"10.68.81.17-gdc-caic-ted-AIShield-202411963-ecs-web-p-1": {"192.168.81.13", "10.68.81.17"},
	"10.68.81.18-gdc-caic-ted-AIShield-202411963-ecs-web-p-2": {"192.168.81.64", "10.68.81.18"},
	"10.68.81.19-gdc-caic-ted-AIShield-202411963-ecs-web-p-3": {"192.168.81.165", "10.68.81.19"},
	"10.68.81.2-gdc-caic-cfd-finside-202211614-ecs-web-p-2": {"192.168.81.158", "10.68.81.2"},
	"10.68.81.20-gdc-caic-null-CCOCS-202210113-ecs-web-p-1": {"192.168.81.206", "10.68.81.20"},
	"10.68.81.3-gdc-caic-cfd-finside-202211614-ecs-web-p-3": {"192.168.81.216", "10.68.81.3"},
	"10.68.81.4-gdc-caic-cfd-finside-202211614-ecs-web-p-4": {"192.168.81.238", "10.68.81.4"},
	"10.68.81.8-gdc-caic-cfd-finside-202211614-ecs-web-p-8": {"192.168.81.7", "10.68.81.8"},
	"10.68.81.9-gdc-caic-cfd-finside-202211614-ecs-web-p-9": {"192.168.81.44", "10.68.81.9"},
	"10.68.9.1-gdc-caic-ted-cacn-202411745-ecs-wwtestworker-t-1": {"192.168.9.144", "10.68.9.1"},
	"10.68.9.12-gdc-caic-ted-caic-202411745-ecs-web-t-1": {"192.168.9.80", "10.68.9.12"},
	"10.68.9.13-gdc-caic-ted-caic-202411745-ecs-web-t-2": {"192.168.9.12", "10.68.9.13"},
	"10.68.9.14-gdc-caic-ted-caic-202411745-ecs-web-t-3": {"192.168.9.114", "10.68.9.14"},
	"10.68.9.15-gdc-caic-ted-caic-202411745-ecs-web-t-4": {"192.168.9.29", "10.68.9.15"},
	"10.68.9.2-gdc-caic-ted-cacn-202411745-ecs-wwtestworker-t-2": {"192.168.9.90", "10.68.9.2"},
	"10.68.9.3-gdc-caic-ted-cacn-202411745-ecs-wwtestworker-t-3": {"192.168.9.17", "10.68.9.3"},
	"10.68.9.4-gdc-caic-ted-cacn-202411745-ecs-wwtestworker-t-4": {"192.168.9.152", "10.68.9.4"},
	"10.68.9.5-gdc-caic-ted-cacn-202411745-ecs-wwtestworker-t-5": {"192.168.9.157", "10.68.9.5"},
	"10.68.9.6-gdc-caic-ted-cacn-202411745-ecs-wwtestworker-t-6": {"192.168.9.3", "10.68.9.6"},
	"10.68.9.7-gdc-caic-ted-cacn-202411745-ecs-wwtestworker-t-7": {"192.168.9.250", "10.68.9.7"},
	"172.25.12.241-gdc-caic-ted-ilb-62783-ecs-guankong-p-14": {"192.168.9.241", "172.25.12.241"},
	"172.25.12.242-gdc-caic-ted-ilb-62783-ecs-guankong-p-15": {"192.168.9.41", "172.25.12.242"},
	"172.25.12.243-gdc-caic-ted-ilb-62783-ecs-guankong-p-16": {"192.168.9.119", "172.25.12.243"},
	"172.25.12.244-gdc-caic-ted-ilb-62783-ecs-guankong-p-16": {"192.168.9.216", "172.25.12.244"},
	"172.25.12.245-gdc-caic-ted-ilb-62783-ecs-guankong-p-17": {"192.168.9.32", "172.25.12.245"},
	"172.25.9.15-gdc-caic-ted-ilb-62783-ecs-guankong-p-8": {"192.168.9.228", "172.25.9.15"},
	"172.25.9.16-gdc-caic-ted-ilb-62783-ecs-guankong-p-9": {"192.168.9.70", "172.25.9.16"},
	"172.25.9.17-gdc-caic-ted-ilb-62783-ecs-guankong-p-10": {"192.168.9.183", "172.25.9.17"},
	"172.25.9.227-gdc-caic-ted-ilb-62783-ecs-guankong-p-11": {"192.168.9.195", "172.25.9.227"},
	"172.25.9.228-gdc-caic-ted-ilb-62783-ecs-guankong-p-12": {"192.168.9.17", "172.25.9.228"},
	"172.25.9.229-gdc-caic-ted-ilb-62783-ecs-guankong-p-13": {"192.168.9.171", "172.25.9.229"},
	"172.25.9.232-gdc-caic-ted-ilb-62783-ecs-guankong-p-4": {"192.168.9.243", "172.25.9.232"},
	"172.25.9.234-gdc-caic-ted-ilb-62783-ecs-guankong-p-3": {"192.168.9.236", "172.25.9.234"},
	"172.25.9.235-gdc-caic-ted-ilb-62783-ecs-guankong-p-2": {"192.168.9.7", "172.25.9.235"},
	"172.25.9.236-gdc-caic-ted-ilb-62783-ecs-guankong-p-1": {"192.168.9.141", "172.25.9.236"},
	"172.25.9.237-gdc-caic-ted-caic-202411745-ecs-cacnguankong-p-1": {"192.168.9.21", "172.25.9.237"},
	"172.25.9.28-gdc-caic-ted-ilb-62783-ecs-guankong-p-7": {"192.168.9.215", "172.25.9.28"},
	"172.25.9.41-gdc-caic-ted-ilb-62783-ecs-guankong-p-6": {"192.168.9.31", "172.25.9.41"},
	"172.25.9.42-gdc-caic-ted-ilb-62783-ecs-guankong-p-5": {"192.168.9.239", "172.25.9.42"},
	"Client4": {"192.168.0.241", "10.110.160.25"},
	"UHost-byj": {"192.168.0.187", "10.68.144.77"},
	"fio_test": {"10.66.198.98", "10.68.144.216"},
	"cacn-lx-dbs-p-1-master0002": {"192.168.131.9", "10.110.163.3"},
	"cacn-gdc-external-service-p-1-master0003": {"192.168.9.17", "10.68.9.3"},
}

// LookupReferenceNodeIP 权威节点双 IP 对照表快速查询
func LookupReferenceNodeIP(queryIP, nodeName string) (internalIP, externalIP string) {
	queryIP = strings.TrimSpace(queryIP)
	if queryIP != "" {
		if eip, ok := referenceIPToEIP[queryIP]; ok {
			return queryIP, eip
		}
		if ip, ok := referenceEIPToIP[queryIP]; ok {
			return ip, queryIP
		}
	}

	nodeName = strings.TrimSpace(nodeName)
	if nodeName != "" {
		baseName := nodeName
		if dotIdx := strings.Index(nodeName, "."); dotIdx > 0 {
			baseName = nodeName[:dotIdx]
		}
		if pair, ok := referenceNameToPair[baseName]; ok {
			return pair[0], pair[1]
		}
		for refName, pair := range referenceNameToPair {
			if strings.Contains(refName, baseName) || strings.Contains(baseName, refName) {
				return pair[0], pair[1]
			}
		}
	}

	return "", ""
}

// StandardClusterNode 全平台集群节点权威基准元数据定义
type StandardClusterNode struct {
	NodeName    string
	NodeRole    string
	ClusterName string
}

// BaselineClusterNodes 平台标准 19 个集群 573 个节点完整基准列表 (与原 Python 平台保持 100% 对齐)
var BaselineClusterNodes = []StandardClusterNode{
	{"cacn-gdc-manage-p-1-node0001.10.68.51.20", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0002.10.68.51.21", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0003.10.68.51.23", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0004.10.68.51.24", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0005.10.68.51.25", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0006.10.68.51.26", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-master0002.10.68.51.12", "master", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-master0003.10.68.51.13", "master", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0011.10.68.51.33", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0008.10.68.51.30", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0009.10.68.51.31", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0010.10.68.51.32", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0012.10.68.51.34", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0014.10.68.51.36", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0013.10.68.51.35", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0007.10.68.6.10", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-master0001.10.68.6.5", "master", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0023.10.68.6.23", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0024.10.68.26.31", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0026.10.68.26.33", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0027.10.68.26.34", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0028.10.68.26.35", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-manage-p-1-node0025.10.68.26.32", "node", "cacn-gdc-manage-p-1"},
	{"cacn-gdc-service-p-1-node0001.10.68.6.190", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-master0002.10.68.6.186", "master", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-master0003.10.68.6.187", "master", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-master0001.10.68.6.29", "master", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0004.10.68.6.193", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0002.10.68.6.191", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0003.10.68.6.192", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0006.10.68.6.195", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0005.10.68.6.194", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0007.10.68.6.196", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0008.10.68.6.197", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0009.10.68.6.198", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0010.10.68.6.199", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0011.10.68.6.200", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0012.10.68.6.201", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0013.10.68.6.202", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0014.10.68.6.203", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0015.10.68.6.204", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0016.10.68.6.205", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0017.10.68.6.206", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0018.10.68.6.207", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0019.10.68.6.209", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node00143.10.68.6.143", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node00144.10.68.6.144", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node00145.10.68.6.145", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node00151.10.68.6.151", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node00150.10.68.6.150", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node00152.10.68.6.152", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0013.10.68.6.13", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0014.10.68.6.14", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0020.10.68.6.41", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0021.10.68.6.42", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0022.10.68.6.47", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0023.10.68.6.48", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0024.10.68.26.8", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0025.10.68.26.9", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0026.10.68.26.10", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0027.10.68.26.25", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0028.10.68.26.26", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-service-p-1-node0030.10.68.26.37", "node", "cacn-gdc-service-p-1"},
	{"cacn-gdc-devops-p-1-node0011.10.68.6.175", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0016.10.68.6.171", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0017.10.68.6.172", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0018.10.68.6.174", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-master0001.10.68.6.158", "master", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-master0002.10.68.6.159", "master", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-master0003.10.68.6.65", "master", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0019.10.68.6.142", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0020.10.68.6.141", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node00153.10.68.6.153", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node00154.10.68.6.154", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node00156.10.68.6.156", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node006.10.68.6.6", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node007.10.68.6.7", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node009.10.68.6.9", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0011.10.68.6.11", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0012.10.68.6.12", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0015.10.68.6.15", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0016.10.68.6.16", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0021.10.68.6.34", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0022.10.68.26.11", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0023.10.68.26.12", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-devops-p-1-node0024.10.68.26.13", "node", "cacn-gdc-devops-p-1"},
	{"cacn-gdc-middleware-p-1-node0001.10.68.6.218", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0002.10.68.6.219", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0003.10.68.6.220", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0005.10.68.6.222", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0004.10.68.6.221", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0006.10.68.6.223", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0007.10.68.6.224", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0009.10.68.6.226", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0008.10.68.6.225", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-master0002.10.68.6.216", "master", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-master0003.10.68.6.217", "master", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-master0001.10.68.6.96", "master", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0010.10.68.6.230", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0011.10.68.6.231", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0012.10.68.6.232", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0013.10.68.6.233", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0014.10.68.6.234", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0016.10.68.6.236", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0017.10.68.6.237", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0015.10.68.6.235", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0018.10.68.6.238", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0019.10.68.6.239", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0020.10.68.6.240", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0021.10.68.6.241", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-service-p-1-node00147.10.68.6.147", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-service-p-1-node00148.10.68.6.148", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-service-p-1-node00149.10.68.6.149", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0028.10.68.6.28", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0030.10.68.6.30", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0031.10.68.6.31", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0032.10.68.6.32", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0033.10.68.6.33", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0034.10.68.6.37", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0035.10.68.6.38", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0036.10.68.6.39", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0037.10.68.6.40", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0038.10.68.6.43", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-t-1-node0001.10.68.26.1", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-t-1-node0002.10.68.26.2", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-t-1-node0003.10.68.26.3", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-t-1-node0004.10.68.26.4", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-t-1-node0005.10.68.26.5", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-t-1-node0006.10.68.26.6", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-t-1-node0007.10.68.26.7", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0039.10.68.26.23", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0040.10.68.26.24", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0041.10.68.26.27", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0042.10.68.26.28", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0043.10.68.26.29", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0044.10.68.26.36", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0045.10.68.26.51", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0046.10.68.26.52", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0047.10.68.26.53", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0048.10.68.26.69", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0049.10.68.26.55", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-middleware-p-1-node0050.10.68.26.56", "node", "cacn-gdc-middleware-p-1"},
	{"cacn-gdc-external-service-p-1-master0001.192.168.9.144", "master", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-master0002.192.168.9.90", "master", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-master0003.192.168.9.17", "master", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node0004.192.168.9.157", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node0001.192.168.9.152", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node0002.192.168.9.3", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node0003.192.168.9.250", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node00115.192.168.9.115", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node00151.192.168.9.151", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node0024.192.168.9.24", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node0028.192.168.9.29", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node0025.192.168.9.80", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node0026.192.168.9.12", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-external-service-p-1-node0027.192.168.9.114", "node", "cacn-gdc-external-service-p-1"},
	{"cacn-gdc-manage-p-2-master0001.192.168.64.208", "master", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-master0003.192.168.64.227", "master", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-master0002.192.168.64.27", "master", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0003.192.168.64.49", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0004.192.168.64.63", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0005.192.168.64.64", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0001.192.168.64.13", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0002.192.168.64.29", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0007.192.168.64.93", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0006.192.168.64.89", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0009.192.168.64.214", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0008.192.168.64.197", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0011.192.168.64.245", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0010.192.168.64.218", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-manage-p-2-node0012.192.168.64.247", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-service-p-2-node002.10.68.63.2", "node", "cacn-gdc-manage-p-2"},
	{"cacn-gdc-middleware-p-2-master0001.192.168.64.168", "master", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-master0002.192.168.64.123", "master", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-master0003.192.168.64.128", "master", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0001.192.168.64.6", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0011.192.168.64.231", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0004.192.168.64.77", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0002.192.168.64.32", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0003.192.168.64.71", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0006.192.168.64.104", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0008.192.168.64.157", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0007.192.168.64.149", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0013.192.168.64.246", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0014.192.168.64.83", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0053.192.168.64.53", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00151.192.168.64.151", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00234.192.168.64.234", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00139.192.168.64.139", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00130.192.168.64.130", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00215.192.168.64.215", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00121.192.168.64.121", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00177.192.168.64.177", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00188.192.168.64.188", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0058.10.68.64.58", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0059.10.68.64.59", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0062.10.68.64.62", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node001.10.68.66.1", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node002.10.68.66.2", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node003.10.68.66.3", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node005.10.68.66.5", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node004.10.68.66.4", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00152.192.168.64.152", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00238.192.168.64.238", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node00242.192.168.64.242", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0056.192.168.64.56", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node009.192.168.64.9", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0086.192.168.64.86", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0088.192.168.64.78", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0087.192.168.64.100", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0091.192.168.64.187", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0089.192.168.64.16", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0090.192.168.64.165", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0092.192.168.64.28", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0093.192.168.64.36", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0094.192.168.64.98", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0095.192.168.64.72", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0096.192.168.64.154", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0097.192.168.64.203", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0098.192.168.64.102", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0099.192.168.64.160", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0100.192.168.64.138", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0101.192.168.64.155", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0102.192.168.64.91", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0103.192.168.64.87", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0104.192.168.64.38", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0105.192.168.64.233", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0106.192.168.64.85", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0107.192.168.64.156", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0108.192.168.64.184", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0109.192.168.64.169", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0110.192.168.64.189", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0111.192.168.64.10", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0112.192.168.64.114", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0113.192.168.64.58", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0114.192.168.64.163", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-middleware-p-2-node0115.192.168.64.223", "node", "cacn-gdc-middleware-p-2"},
	{"cacn-gdc-base-p-1-master0001.10.68.64.63", "master", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-master0003.10.68.64.65", "master", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-master0002.10.68.64.64", "master", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0002.10.68.63.5", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0004.10.68.64.68", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0003.10.68.64.67", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0001.10.68.63.11", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0005.10.68.63.12", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0006.10.68.63.6", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0007.10.68.63.4", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0010.10.68.63.8", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0008.10.68.63.9", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0009.10.68.63.13", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0014.10.68.64.66", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0011.10.68.63.7", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0012.10.68.63.10", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0013.192.168.64.221", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0073.10.68.64.73", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0074.10.68.64.81", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0075.10.68.64.82", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0076.10.68.64.83", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0077.10.68.161.197", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0078.10.68.64.85", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0079.10.68.64.86", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0080.10.68.64.87", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0081.10.68.64.88", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0082.10.68.64.89", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0087.10.68.64.94", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0083.10.68.64.90", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0084.10.68.64.91", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0085.10.68.64.92", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0086.10.68.64.93", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0088.10.68.64.95", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0089.10.68.64.96", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0095.10.68.64.131", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0096.10.68.64.132", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0097.10.68.64.133", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0098.10.68.64.134", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0099.10.68.64.135", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0100.10.68.64.136", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0102.10.68.64.138", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0101.10.68.64.137", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0103.10.68.64.139", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0104.10.68.64.140", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0105.10.68.64.141", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0106.10.68.64.155", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0107.10.68.64.158", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-base-p-1-node0108.10.68.64.159", "node", "cacn-gdc-base-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-master0001.172.25.9.42", "master", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-master0002.172.25.9.41", "master", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-master0003.172.25.9.28", "master", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0001.172.25.9.235", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0002.172.25.9.236", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0003.172.25.9.234", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0004.172.25.9.232", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0006.172.25.9.16", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0005.172.25.9.228", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0007.172.25.9.229", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0009.172.25.9.15", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0008.172.25.9.17", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node00227.172.25.9.227", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0023.172.25.12.241", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0024.172.25.12.245", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0025.172.25.12.242", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0026.172.25.12.243", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-gdc-dmz-ilb-p-1-node0027.172.25.12.244", "node", "cacn-gdc-dmz-ilb-p-1"},
	{"cacn-dbs-p-1-master0001-192-168-68-26", "master", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-master0002-192-168-68-221", "master", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-master0003-192-168-68-254", "master", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0002-192-168-68-52", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0001-192-168-68-49", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0003-192-168-68-134", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0004-192-168-68-172", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0005-192-168-68-188", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0006-192-168-68-193", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0009-192-168-68-231", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0007-192-168-68-201", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0008-192-168-68-215", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0010-192-168-68-244", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0011.192.168.68.124", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0012.192.168.68.44", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0013.192.168.68.70", "node", "cacn-dbs-p-1"},
	{"cacn-dbs-p-1-node0014.192.168.68.168", "node", "cacn-dbs-p-1"},
	{"cacn-gdc-external-bpit-p-1-master0001.192.168.80.191", "master", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-master0002.192.168.80.52", "master", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-master0003.192.168.80.75", "master", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0002.192.168.80.12", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0003.192.168.80.49", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0004.192.168.80.62", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0005.192.168.80.95", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0007.192.168.80.179", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0008.192.168.80.180", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0006.192.168.80.2", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0009.192.168.80.125", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0010.192.168.80.133", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-gdc-external-bpit-p-1-node0011.192.168.80.156", "node", "cacn-gdc-external-bpit-p-1"},
	{"cacn-lx-manage-t-1-master0001.192.168.143.47", "master", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-master0002.192.168.143.90", "master", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-master0003.192.168.143.131", "master", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0001.192.168.143.29", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0002.192.168.143.51", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0003.192.168.143.93", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0004.192.168.143.105", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0005.192.168.143.134", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0007.192.168.143.183", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0008.192.168.143.202", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0009.192.168.143.207", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0010.192.168.143.214", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-manage-t-1-node0006.192.168.143.140", "node", "cacn-lx-manage-t-1"},
	{"cacn-lx-middleware-t-2-master0001.192.168.145.228", "master", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-master0003.192.168.145.199", "master", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-master0002.192.168.145.156", "master", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0004.192.168.145.95", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0001.192.168.145.28", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0002.192.168.145.81", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0003.192.168.145.86", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0005.192.168.145.136", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0006.192.168.145.150", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0007.192.168.145.153", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0008.192.168.145.71", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0009.192.168.145.73", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0010.192.168.145.78", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0011.192.168.145.100", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0013.192.168.145.166", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0012.192.168.145.122", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0014.192.168.145.167", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0015.192.168.145.184", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0016.192.168.145.45", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0017.192.168.145.77", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0018.192.168.145.168", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0019.192.168.145.106", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0020.192.168.145.116", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0023.192.168.145.146", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0021.192.168.145.120", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0022.192.168.145.138", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0024.192.168.145.178", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0026.192.168.145.203", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0027.192.168.145.213", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0025.192.168.145.197", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-middleware-t-2-node0028.192.168.145.249", "node", "cacn-lx-middleware-t-2"},
	{"cacn-lx-service-t-1-master0001.192.168.144.241", "master", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-master0002.192.168.144.32", "master", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-master0003.192.168.144.121", "master", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0002.192.168.144.30", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0004.192.168.144.71", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0001.192.168.144.29", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0003.192.168.144.33", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0005.192.168.144.88", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0006.192.168.144.91", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0007.192.168.144.101", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0008.192.168.144.105", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0009.192.168.144.111", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0010.192.168.144.119", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0011.192.168.144.127", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0012.192.168.144.142", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0013.192.168.144.153", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0014.192.168.144.173", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0015.192.168.144.204", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0019.192.168.144.148", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0020.192.168.144.152", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0016.192.168.144.56", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0017.192.168.144.90", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0018.192.168.144.136", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0021.192.168.144.195", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0022.192.168.144.164", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-service-t-1-node0023.192.168.144.248", "node", "cacn-lx-service-t-1"},
	{"cacn-lx-dbs-t-1-master0001.192.168.146.14", "master", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-master0002.192.168.146.47", "master", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-master0003.192.168.146.77", "master", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0002.192.168.146.22", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0003.192.168.146.46", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0004.192.168.146.48", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0005.192.168.146.57", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0001.192.168.146.21", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0008.192.168.146.153", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0009.192.168.146.162", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0010.192.168.146.214", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0006.192.168.146.62", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0007.192.168.146.84", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0012.192.168.146.250", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-dbs-t-1-node0011.192.168.146.233", "node", "cacn-lx-dbs-t-1"},
	{"cacn-lx-manage-p-1-master0001.192.168.128.46", "master", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-master0003.192.168.128.169", "master", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-master0002.192.168.128.60", "master", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0002.192.168.128.112", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0001.192.168.128.65", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0004.192.168.128.148", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0003.192.168.128.146", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0005.192.168.128.154", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0006.192.168.128.164", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0007.192.168.128.176", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0008.192.168.128.182", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0009.192.168.128.196", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-manage-p-1-node0010.192.168.128.249", "node", "cacn-lx-manage-p-1"},
	{"cacn-lx-dbs-p-1-master0001.192.168.131.168", "master", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-master0003.192.168.131.24", "master", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0005.192.168.131.90", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0001.192.168.131.6", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0002.192.168.131.11", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0003.192.168.131.13", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0004.192.168.131.48", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0006.192.168.131.115", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0007.192.168.131.156", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0008.192.168.131.183", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0010.192.168.131.47", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0011.192.168.131.82", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0009.192.168.131.31", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0012.192.168.131.89", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0013.192.168.131.184", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0014.192.168.131.195", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-master0002", "master", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0015.192.168.131.3", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0018.192.168.131.201", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0019.192.168.131.219", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0016.192.168.131.4", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0017.192.168.131.26", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-dbs-p-1-node0020.192.168.131.238", "node", "cacn-lx-dbs-p-1"},
	{"cacn-lx-service-p-1-master0001.192.168.129.251", "master", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-master0003.192.168.129.179", "master", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-master0002.192.168.129.146", "master", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0001.192.168.129.20", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0002.192.168.129.27", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0004.192.168.129.34", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0005.192.168.129.48", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0003.192.168.129.33", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0006.192.168.129.49", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0007.192.168.129.53", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0008.192.168.129.56", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0009.192.168.129.62", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0010.192.168.129.67", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0011.192.168.129.74", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0012.192.168.129.84", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0013.192.168.129.88", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0014.192.168.129.91", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0015.192.168.129.95", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0016.192.168.129.113", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0017.192.168.129.116", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0018.192.168.129.117", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0020.192.168.129.137", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0019.192.168.129.131", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0021.192.168.129.143", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0022.192.168.129.144", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0023.192.168.129.145", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0025.192.168.129.160", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0024.192.168.129.147", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0026.192.168.129.170", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0027.192.168.129.174", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0028.192.168.129.178", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0029.192.168.129.189", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0030.192.168.129.192", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0032.192.168.129.197", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0033.192.168.129.205", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0031.192.168.129.193", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0035.192.168.129.222", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0034.192.168.129.216", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0038.192.168.129.242", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0039.192.168.129.248", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0036.192.168.129.239", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0037.192.168.129.241", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0040.192.168.129.254", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0042.192.168.129.50", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0043.192.168.129.54", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0044.192.168.129.57", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0045.192.168.129.59", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0041.192.168.129.31", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0046.192.168.129.83", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0047.192.168.129.114", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0049.192.168.129.129", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0050.192.168.129.132", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0048.192.168.129.121", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0051.192.168.129.194", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0052.192.168.129.215", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0053.192.168.129.217", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0055.192.168.129.232", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0054.192.168.129.225", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0056.192.168.129.253", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0058.192.168.129.100", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0059.192.168.129.110", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0060.192.168.129.149", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0057.192.168.129.6", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0061.192.168.129.180", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0065.192.168.129.87", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0066.192.168.129.175", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0062.192.168.129.19", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0063.192.168.129.23", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0064.192.168.129.45", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0067.192.168.129.190", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0068.192.168.129.236", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0070.192.168.129.249", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0069.192.168.129.246", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0071.192.168.129.252", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0074.192.168.129.16", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0075.192.168.129.70", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0073.192.168.129.15", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0072.192.168.129.2", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0076.192.168.129.81", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0077.192.168.129.99", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0078.192.168.129.136", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0079.192.168.129.140", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0080.192.168.129.151", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-service-p-1-node0081.192.168.129.198", "node", "cacn-lx-service-p-1"},
	{"cacn-lx-middleware-p-1-master0001.192.168.130.236", "master", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-master0003.192.168.130.61", "master", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-master0002.192.168.130.17", "master", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0001.10.110.162.11", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0002.192.168.130.59", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0003.192.168.130.70", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0004.192.168.130.84", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0005.10.110.162.12", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0009.192.168.130.174", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0006.192.168.130.129", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0007.10.110.162.13", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0008.192.168.130.161", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0010.192.168.130.4", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0011.192.168.130.6", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0013.192.168.130.109", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0012.192.168.130.20", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0014.192.168.130.112", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0016.192.168.130.168", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0017.192.168.130.201", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0015.192.168.130.120", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0018.192.168.130.230", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0020.192.168.130.232", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0019.192.168.130.127", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0021.192.168.130.144", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0022.192.168.130.153", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0023.192.168.130.23", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0025.192.168.130.36", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0024.192.168.130.26", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0026.192.168.130.132", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0027.192.168.130.140", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0028.192.168.130.143", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0029.192.168.130.155", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0030.192.168.130.181", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0031.192.168.130.194", "node", "cacn-lx-middleware-p-1"},
	{"cacn-lx-middleware-p-1-node0032.192.168.130.225", "node", "cacn-lx-middleware-p-1"},
}
