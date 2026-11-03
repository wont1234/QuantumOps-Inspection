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
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	k8smodels "github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
)

// InspectionConfigHandler 集群级巡检配置（仅 admin 可读写）
type InspectionConfigHandler struct {
	db                *gorm.DB
	inspectionService *service.InspectionService
}

func NewInspectionConfigHandler(db *gorm.DB, clusterService *service.ClusterService) *InspectionConfigHandler {
	return &InspectionConfigHandler{
		db:                db,
		inspectionService: service.NewInspectionService(db, clusterService),
	}
}

// isAdmin 仅平台 admin（sys_role.code = admin 或内置 admin 账号）可维护巡检配置
func (h *InspectionConfigHandler) isAdmin(c *gin.Context) bool {
	userID := c.GetUint("userID") // 由主框架 AuthRequired 中间件注入
	if userID == 0 {
		return false
	}
	var count int64
	if err := h.db.WithContext(c.Request.Context()).Table("sys_user_role AS ur").
		Joins("JOIN sys_role AS r ON ur.role_id = r.id").
		Where("ur.user_id = ? AND r.code = ?", userID, "admin").
		Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

type inspectionConfigResponse struct {
	Config              model.ClusterInspectionConfig `json:"config"`
	MonitorDatasourceID *uint                         `json:"monitorDatasourceId"`
}

// GetInspectionConfig GET /clusters/:id/inspection-config
func (h *InspectionConfigHandler) GetInspectionConfig(c *gin.Context) {
	if !h.isAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "仅管理员可查看巡检配置"})
		return
	}
	cluster, ok := h.loadCluster(c)
	if !ok {
		return
	}
	cfg := model.ClusterInspectionConfig{}
	if cluster.InspectionConfig != nil && *cluster.InspectionConfig != "" {
		_ = json.Unmarshal([]byte(*cluster.InspectionConfig), &cfg)
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": inspectionConfigResponse{
		Config:              cfg.WithDefaults(),
		MonitorDatasourceID: cluster.MonitorDatasourceID,
	}})
}

type updateInspectionConfigRequest struct {
	Config              model.ClusterInspectionConfig `json:"config"`
	MonitorDatasourceID *uint                         `json:"monitorDatasourceId"`
}

// UpdateInspectionConfig PUT /clusters/:id/inspection-config
func (h *InspectionConfigHandler) UpdateInspectionConfig(c *gin.Context) {
	if !h.isAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "仅管理员可修改巡检配置"})
		return
	}
	cluster, ok := h.loadCluster(c)
	if !ok {
		return
	}
	var req updateInspectionConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "参数错误: " + err.Error()})
		return
	}
	raw, err := json.Marshal(req.Config)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "配置序列化失败"})
		return
	}
	rawStr := string(raw)
	updates := map[string]interface{}{"inspection_config": rawStr}
	if req.MonitorDatasourceID != nil {
		updates["monitor_datasource_id"] = *req.MonitorDatasourceID
	} else {
		updates["monitor_datasource_id"] = nil
	}
	if err := h.db.Model(&k8smodels.Cluster{}).Where("id = ?", cluster.ID).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "保存失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "message": "巡检配置已保存"})
}

// AutoBindDatasources POST /inspection/auto-bind-datasources
// 扫描全部未关联集群，按节点 InternalIP 唯一最高命中自动绑定，不覆盖已有配置。
func (h *InspectionConfigHandler) AutoBindDatasources(c *gin.Context) {
	if !h.isAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "仅管理员可自动关联巡检数据源"})
		return
	}
	result, err := h.inspectionService.AutoBindDatasources(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "message": "自动关联完成", "data": result})
}

func (h *InspectionConfigHandler) loadCluster(c *gin.Context) (*k8smodels.Cluster, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "集群ID格式错误"})
		return nil, false
	}
	var cluster k8smodels.Cluster
	if err := h.db.First(&cluster, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "集群不存在"})
		return nil, false
	}
	return &cluster, true
}
