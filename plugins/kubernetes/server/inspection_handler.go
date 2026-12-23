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
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
)

// InspectionHandler 巡检处理器
type InspectionHandler struct {
	inspectionService *service.InspectionService
	db                *gorm.DB
}

// NewInspectionHandler 创建巡检处理器
func NewInspectionHandler(clusterService *service.ClusterService, db *gorm.DB, shared ...*service.InspectionService) *InspectionHandler {
	inspectionService := service.NewInspectionService(db, clusterService)
	if len(shared) > 0 && shared[0] != nil {
		inspectionService = shared[0]
	}
	return &InspectionHandler{inspectionService: inspectionService, db: db}
}

func writeInspectionError(c *gin.Context, err error, action string) {
	status := http.StatusInternalServerError
	if errors.Is(err, service.ErrInspectionAccessDenied) || errors.Is(err, service.ErrInspectionReportAccessDenied) {
		status = http.StatusForbidden
	}
	if errors.Is(err, service.ErrInspectionScheduleConflict) {
		status = http.StatusConflict
	}
	if errors.Is(err, service.ErrInvalidInspectionSchedule) {
		status = http.StatusBadRequest
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		status = http.StatusNotFound
	}
	c.JSON(status, gin.H{"code": status, "message": action + ": " + err.Error()})
}

// StartInspectionRequest 开始巡检请求
type StartInspectionRequest struct {
	ClusterIDs []uint64                `json:"clusterIds" binding:"required"`
	Options    model.InspectionOptions `json:"options"`
}

// StartInspection 开始巡检
// @Summary 开始集群巡检
// @Tags Kubernetes巡检
// @Accept json
// @Produce json
// @Param request body StartInspectionRequest true "巡检请求"
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/plugins/kubernetes/inspection/start [post]
func (h *InspectionHandler) StartInspection(c *gin.Context) {
	var req StartInspectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "参数错误: " + err.Error(),
		})
		return
	}

	// 获取用户ID
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}

	inspectionReq := &model.StartInspectionRequest{
		ClusterIDs: req.ClusterIDs,
		Options:    req.Options,
		UserID:     uint64(userID),
	}

	inspections, err := h.inspectionService.StartInspection(c.Request.Context(), inspectionReq)
	if err != nil {
		writeInspectionError(c, err, "启动巡检失败")
		return
	}

	inspectionIDs := make([]uint64, 0, len(inspections))
	for _, inspection := range inspections {
		inspectionIDs = append(inspectionIDs, inspection.ID)
	}
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"inspectionId":  inspectionIDs[0],
			"inspectionIds": inspectionIDs,
		},
	})
}

// GetInspectionProgress 获取巡检进度
// @Summary 获取巡检进度
// @Tags Kubernetes巡检
// @Accept json
// @Produce json
// @Param inspectionId path int true "巡检ID"
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/plugins/kubernetes/inspection/progress/{inspectionId} [get]
func (h *InspectionHandler) GetInspectionProgress(c *gin.Context) {
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	inspectionID, err := strconv.ParseUint(c.Param("inspectionId"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的巡检ID",
		})
		return
	}

	progress, err := h.inspectionService.GetInspectionProgress(c.Request.Context(), inspectionID, uint64(userID))
	if err != nil {
		writeInspectionError(c, err, "获取进度失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    progress,
	})
}

// GetBatchInspectionProgress 批量获取巡检进度
// @Summary 批量获取巡检进度
// @Tags Kubernetes巡检
// @Accept json
// @Produce json
// @Param request body map[string][]uint64 true "巡检ID列表"
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/plugins/kubernetes/inspection/progress/batch [post]
func (h *InspectionHandler) GetBatchInspectionProgress(c *gin.Context) {
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	var req struct {
		InspectionIDs []uint64 `json:"inspectionIds" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "参数错误: " + err.Error()})
		return
	}
	progress, err := h.inspectionService.GetBatchInspectionProgress(c.Request.Context(), req.InspectionIDs, uint64(userID))
	if err != nil {
		writeInspectionError(c, err, "获取批量进度失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": progress})
}

// GetInspectionResult 获取巡检结果
// @Summary 获取巡检结果
// @Tags Kubernetes巡检
// @Accept json
// @Produce json
// @Param inspectionId path int true "巡检ID"
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/plugins/kubernetes/inspection/result/{inspectionId} [get]
func (h *InspectionHandler) GetInspectionResult(c *gin.Context) {
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	inspectionID, err := strconv.ParseUint(c.Param("inspectionId"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的巡检ID",
		})
		return
	}

	inspection, result, err := h.inspectionService.GetInspectionResult(c.Request.Context(), inspectionID, uint64(userID))
	if err != nil {
		writeInspectionError(c, err, "获取结果失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"inspection": inspection,
			"result":     result,
		},
	})
}

// GetInspectionHistory 获取巡检历史
// @Summary 获取巡检历史
// @Tags Kubernetes巡检
// @Accept json
// @Produce json
// @Param clusterId query int false "集群ID"
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/plugins/kubernetes/inspection/history [get]
func (h *InspectionHandler) GetInspectionHistory(c *gin.Context) {
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	clusterID, _ := strconv.ParseUint(c.Query("clusterId"), 10, 64)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	items, total, err := h.inspectionService.GetInspectionHistory(c.Request.Context(), clusterID, page, pageSize, uint64(userID))
	if err != nil {
		writeInspectionError(c, err, "获取历史失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"total":    total,
			"list":     items,
			"page":     page,
			"pageSize": pageSize,
		},
	})
}

const maxBatchDeleteInspectionIDs = 200

func normalizeBatchDeleteInspectionIDs(raw []uint64) ([]uint64, string) {
	ids := make([]uint64, 0, len(raw))
	seen := make(map[uint64]struct{}, len(raw))
	for _, id := range raw {
		if id == 0 {
			return nil, "巡检ID不能为0"
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, "请选择需要删除的巡检记录"
	}
	if len(ids) > maxBatchDeleteInspectionIDs {
		return nil, "单次最多删除200条巡检记录"
	}
	return ids, ""
}

// BatchDeleteInspections 批量删除终态巡检记录。
func (h *InspectionHandler) BatchDeleteInspections(c *gin.Context) {
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	var req struct {
		InspectionIDs []uint64 `json:"inspectionIds"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "参数错误: " + err.Error()})
		return
	}
	ids, reason := normalizeBatchDeleteInspectionIDs(req.InspectionIDs)
	if reason != "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": reason})
		return
	}
	deleted, skipped, err := h.inspectionService.BatchDeleteInspections(c.Request.Context(), ids, uint64(userID))
	if err != nil {
		writeInspectionError(c, err, "批量删除失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "批量删除成功",
		"data": gin.H{"deleted": deleted, "skipped": skipped},
	})
}

// DeleteInspection 删除巡检记录
// @Summary 删除巡检记录
// @Tags Kubernetes巡检
// @Accept json
// @Produce json
// @Param inspectionId path int true "巡检ID"
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/plugins/kubernetes/inspection/{inspectionId} [delete]
func (h *InspectionHandler) DeleteInspection(c *gin.Context) {
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	inspectionID, err := strconv.ParseUint(c.Param("inspectionId"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "无效的巡检ID",
		})
		return
	}

	if err := h.inspectionService.DeleteInspection(c.Request.Context(), inspectionID, uint64(userID)); err != nil {
		writeInspectionError(c, err, "删除失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
	})
}

// ExportInspection 导出单集群巡检报告，缺省保持 Excel 兼容。
func (h *InspectionHandler) ExportInspection(c *gin.Context) {
	inspectionID, err := strconv.ParseUint(c.Param("inspectionId"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的巡检ID"})
		return
	}
	h.exportInspectionReport(c, []uint64{inspectionID}, c.DefaultQuery("format", "excel"))
}

// ExportInspectionBatch 导出一份包含多个集群的总报告。
func (h *InspectionHandler) ExportInspectionBatch(c *gin.Context) {
	var req struct {
		InspectionIDs []uint64 `json:"inspectionIds" binding:"required"`
		Format        string   `json:"format"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "参数错误: " + err.Error()})
		return
	}
	if req.Format == "" {
		req.Format = "excel"
	}
	h.exportInspectionReport(c, req.InspectionIDs, req.Format)
}

func (h *InspectionHandler) exportInspectionReport(c *gin.Context, inspectionIDs []uint64, format string) {
	if format != "excel" && format != "html" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "不支持的导出格式"})
		return
	}
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	document, err := h.inspectionService.BuildReportDocument(c.Request.Context(), inspectionIDs, uint64(userID))
	if errors.Is(err, service.ErrInspectionReportAccessDenied) {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": 422, "message": "生成巡检报告失败: " + err.Error()})
		return
	}

	var data []byte
	var contentType, extension string
	switch format {
	case "excel":
		data, err = renderInspectionExcel(document)
		contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		extension = "xlsx"
	case "html":
		data, err = renderInspectionHTML(document)
		contentType = "text/html; charset=utf-8"
		extension = "html"
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "生成" + format + "报告失败: " + err.Error()})
		return
	}
	filename := fmt.Sprintf("inspection-report-%s.%s", time.Now().Format("20060102-150405"), extension)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, contentType, data)
}

// Capacity 读取后台采集快照，逐集群校验管理权限。
func (h *InspectionHandler) Capacity(c *gin.Context) {
	user, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	page, e1 := strconv.Atoi(c.DefaultQuery("page", "1"))
	id, e2 := strconv.ParseUint(c.DefaultQuery("cluster", "0"), 10, 32)
	scope := c.DefaultQuery("scope", "risk")
	if e1 != nil || page < 1 || page > 1000000 || e2 != nil || (scope != "risk" && scope != "all" && scope != "missing" && scope != "idle" && scope != "abnormal" && scope != "unknown" && scope != "special") {
		c.JSON(400, gin.H{"code": 400, "message": "容量筛选条件无效"})
		return
	}
	data, err := h.inspectionService.Capacity(c.Request.Context(), uint(user), uint(id), c.Query("q"), scope, page)
	if err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "无法读取容量监控"})
		return
	}
	c.JSON(200, gin.H{"code": 200, "data": data})
}

// VolumeMonitor 仅读后台快照，沿用集群管理员授权。
func (h *InspectionHandler) VolumeMonitor(c *gin.Context) {
	user, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	scope := "overview"
	var cluster uint64
	var err error
	key := c.Query("volume")
	if key != "" {
		scope = "trend"
		cluster, err = strconv.ParseUint(c.Query("cluster"), 10, 32)
		if err != nil || cluster == 0 || len(key) > 320 {
			c.JSON(400, gin.H{"code": 400, "message": "卷参数无效"})
			return
		}
	}
	data, err := h.inspectionService.Capacity(c.Request.Context(), uint(user), uint(cluster), key, scope, 1)
	if err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "无法读取监控快照"})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(200, gin.H{"code": 200, "data": data})
}
