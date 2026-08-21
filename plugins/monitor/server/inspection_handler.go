// Copyright (c) 2026 YDCloud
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
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	"github.com/ydcloud-dy/opshub/plugins/monitor/service"
)

// InspectionHandler 巡检调度处理器
type InspectionHandler struct {
	db        *gorm.DB
	scheduler *service.InspectionScheduler
}

// NewInspectionHandler 创建巡检处理器
func NewInspectionHandler(db *gorm.DB) *InspectionHandler {
	return &InspectionHandler{
		db:        db,
		scheduler: service.NewInspectionScheduler(db),
	}
}

// GetScheduler 获取调度器实例
func (h *InspectionHandler) GetScheduler() *service.InspectionScheduler {
	return h.scheduler
}

// ListSchedules 获取调度列表
func (h *InspectionHandler) ListSchedules(c *gin.Context) {
	schedules, err := h.scheduler.GetSchedules()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "获取调度列表失败", "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"schedules": schedules,
		},
	})
}

// GetSchedule 获取单个调度
func (h *InspectionHandler) GetSchedule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的ID"})
		return
	}

	schedule, err := h.scheduler.GetSchedule(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "调度不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    schedule,
	})
}

// CreateSchedule 创建调度
func (h *InspectionHandler) CreateSchedule(c *gin.Context) {
	var req struct {
		Name            string                      `json:"name" binding:"required"`
		Description     string                      `json:"description"`
		Enabled         bool                        `json:"enabled"`
		ScheduleType    string                      `json:"scheduleType" binding:"required"`
		ClusterIDs      []uint64                    `json:"clusterIds"`
		HostIDs         []uint64                    `json:"hostIds"`
		CheckItems      []model.InspectionCheckItem `json:"checkItems"`
		NoticeObjectIDs []uint                      `json:"noticeObjectIds"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": err.Error()})
		return
	}

	// 验证调度类型
	if req.ScheduleType != model.ScheduleTypeQuick &&
		req.ScheduleType != model.ScheduleTypeHourly &&
		req.ScheduleType != model.ScheduleTypeDaily {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的调度类型"})
		return
	}

	// 序列化JSON字段
	clusterIDsJSON, _ := json.Marshal(req.ClusterIDs)
	hostIDsJSON, _ := json.Marshal(req.HostIDs)
	checkItemsJSON, _ := json.Marshal(req.CheckItems)
	noticeObjectIDsJSON, _ := json.Marshal(req.NoticeObjectIDs)

	schedule := &model.InspectionSchedule{
		Name:            req.Name,
		Description:     req.Description,
		Enabled:         req.Enabled,
		ScheduleType:    req.ScheduleType,
		ClusterIDs:      string(clusterIDsJSON),
		HostIDs:         string(hostIDsJSON),
		CheckItems:      string(checkItemsJSON),
		NoticeObjectIDs: string(noticeObjectIDsJSON),
	}

	if err := h.scheduler.CreateSchedule(schedule); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "创建成功",
		"data":    schedule,
	})
}

// UpdateSchedule 更新调度
func (h *InspectionHandler) UpdateSchedule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的ID"})
		return
	}

	schedule, err := h.scheduler.GetSchedule(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "调度不存在"})
		return
	}

	var req struct {
		Name            string                      `json:"name"`
		Description     string                      `json:"description"`
		Enabled         *bool                       `json:"enabled"`
		ScheduleType    string                      `json:"scheduleType"`
		ClusterIDs      []uint64                    `json:"clusterIds"`
		HostIDs         []uint64                    `json:"hostIds"`
		CheckItems      []model.InspectionCheckItem `json:"checkItems"`
		NoticeObjectIDs []uint                      `json:"noticeObjectIds"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": err.Error()})
		return
	}

	// 更新字段
	if req.Name != "" {
		schedule.Name = req.Name
	}
	if req.Description != "" {
		schedule.Description = req.Description
	}
	if req.Enabled != nil {
		schedule.Enabled = *req.Enabled
	}
	if req.ScheduleType != "" {
		if req.ScheduleType != model.ScheduleTypeQuick &&
			req.ScheduleType != model.ScheduleTypeHourly &&
			req.ScheduleType != model.ScheduleTypeDaily {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的调度类型"})
			return
		}
		schedule.ScheduleType = req.ScheduleType
	}
	if req.ClusterIDs != nil {
		clusterIDsJSON, _ := json.Marshal(req.ClusterIDs)
		schedule.ClusterIDs = string(clusterIDsJSON)
	}
	if req.HostIDs != nil {
		hostIDsJSON, _ := json.Marshal(req.HostIDs)
		schedule.HostIDs = string(hostIDsJSON)
	}
	if req.CheckItems != nil {
		checkItemsJSON, _ := json.Marshal(req.CheckItems)
		schedule.CheckItems = string(checkItemsJSON)
	}
	if req.NoticeObjectIDs != nil {
		noticeObjectIDsJSON, _ := json.Marshal(req.NoticeObjectIDs)
		schedule.NoticeObjectIDs = string(noticeObjectIDsJSON)
	}

	if err := h.scheduler.UpdateSchedule(schedule); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "更新成功",
		"data":    schedule,
	})
}

// DeleteSchedule 删除调度
func (h *InspectionHandler) DeleteSchedule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的ID"})
		return
	}

	if err := h.scheduler.DeleteSchedule(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "删除成功",
	})
}

// RunManualInspection 手动执行巡检
func (h *InspectionHandler) RunManualInspection(c *gin.Context) {
	var req struct {
		ClusterIDs []uint64                    `json:"clusterIds"`
		CheckItems []model.InspectionCheckItem `json:"checkItems"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": err.Error()})
		return
	}

	// 如果没有指定检查项，使用默认检查项
	if len(req.CheckItems) == 0 {
		req.CheckItems = model.DefaultQuickCheckItems
	}

	report, err := h.scheduler.RunManualInspection(req.ClusterIDs, req.CheckItems)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "巡检已启动",
		"data": gin.H{
			"report": report,
		},
	})
}

// ListReports 获取报告列表 (支持 scheduleType 类型过滤、onlyIssues 过滤以及分页 page 与 pageSize)
func (h *InspectionHandler) ListReports(c *gin.Context) {
	pageStr := c.DefaultQuery("page", "1")
	pageSizeStr := c.DefaultQuery("pageSize", c.DefaultQuery("limit", "20"))
	scheduleType := c.Query("scheduleType")
	onlyIssuesStr := c.Query("onlyIssues")

	page, _ := strconv.Atoi(pageStr)
	pageSize, _ := strconv.Atoi(pageSizeStr)
	onlyIssues := onlyIssuesStr == "true" || onlyIssuesStr == "1"

	reports, total, err := h.scheduler.GetReportsPage(page, pageSize, scheduleType, onlyIssues)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"reports":  reports,
			"total":    total,
			"page":     page,
			"pageSize": pageSize,
		},
	})
}

// GetReportStats 获取报告统计面板指标数据
func (h *InspectionHandler) GetReportStats(c *gin.Context) {
	stats, err := h.scheduler.GetReportStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    stats,
	})
}

// GetReport 获取单个报告
func (h *InspectionHandler) GetReport(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的ID"})
		return
	}

	report, err := h.scheduler.GetReport(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "报告不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    report,
	})
}

// GetReportDetail 获取报告详情（包含完整的检查结果）
func (h *InspectionHandler) GetReportDetail(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的ID"})
		return
	}

	report, err := h.scheduler.GetReport(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "报告不存在"})
		return
	}

	// 解析报告数据
	var result service.InspectionResult
	if report.ReportData != "" {
		if err := json.Unmarshal([]byte(report.ReportData), &result); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "解析报告数据失败"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"report": report,
			"result": result,
		},
	})
}

// ExportReportCSV 将巡检报告导出为规范的 CSV 电子表格
func (h *InspectionHandler) ExportReportCSV(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的ID"})
		return
	}

	report, err := h.scheduler.GetReport(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "报告不存在"})
		return
	}

	var result service.InspectionResult
	if report.ReportData != "" {
		_ = json.Unmarshal([]byte(report.ReportData), &result)
	}

	// 生成带 UTF-8 BOM 标头的 CSV 内容，保证 Excel 直接打开正常无乱码
	var csvBuilder strings.Builder
	csvBuilder.WriteString("\xEF\xBB\xBF") // UTF-8 BOM

	// 计算通过率
	passRate := 100
	if report.TotalChecks > 0 {
		passRate = int(float64(report.PassedChecks) / float64(report.TotalChecks) * 100)
	}

	// 表头
	csvBuilder.WriteString("巡检ID,调度类型,状态,健康得分,检查开始时间,检查总项数,通过项数,警告项数,失败项数,通过率(%)\n")
	csvBuilder.WriteString(fmt.Sprintf("%d,\"%s\",\"%s\",%d,\"%s\",%d,%d,%d,%d,%d%%\n\n",
		report.ID,
		report.ScheduleType,
		report.Status,
		report.Score,
		report.StartTime.Format("2006-01-02 15:04:05"),
		report.TotalChecks,
		report.PassedChecks,
		report.WarningChecks,
		report.FailedChecks,
		passRate,
	))

	// 详细检查项表格
	csvBuilder.WriteString("检查分类,检查项名称,结果状态,严重级别,描述与诊断详情,阈值定义\n")
	if len(result.Clusters) > 0 {
		for _, clusterRes := range result.Clusters {
			for _, item := range clusterRes.Checks {
				statusText := "通过"
				if item.Status == "warning" {
					statusText = "警告"
				} else if item.Status == "failed" || item.Status == "critical" {
					statusText = "失败"
				}
				csvBuilder.WriteString(fmt.Sprintf("\"%s\",\"[%s] %s\",\"%s\",\"%s\",\"%s\",\"%s\"\n",
					item.Category,
					clusterRes.ClusterName,
					item.Name,
					statusText,
					item.Severity,
					strings.ReplaceAll(item.Message, "\"", "\"\""),
					strings.ReplaceAll(item.Threshold, "\"", "\"\""),
				))
			}
		}
	}

	fileName := fmt.Sprintf("inspection_report_%d_%s.csv", report.ID, report.StartTime.Format("20060102_150405"))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))
	c.String(http.StatusOK, csvBuilder.String())
}

// GetLatestReport 获取最新报告
func (h *InspectionHandler) GetLatestReport(c *gin.Context) {
	reports, err := h.scheduler.GetReports(1)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	if len(reports) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "暂无报告"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"report": reports[0],
		},
	})
}

// RunSchedule 立即运行指定调度
func (h *InspectionHandler) RunSchedule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的ID"})
		return
	}

	if err := h.scheduler.TriggerSchedule(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "巡检已启动",
	})
}

// DeleteReport 删除单个巡检报告
func (h *InspectionHandler) DeleteReport(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的ID"})
		return
	}

	if err := h.scheduler.DeleteReport(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "报告已成功删除",
	})
}

// ClearReports 清空历史报告 (支持按 scheduleType 清理与按 keepDays 保留天数清理)
func (h *InspectionHandler) ClearReports(c *gin.Context) {
	keepDaysStr := c.DefaultQuery("keepDays", "0")
	scheduleType := c.Query("scheduleType")
	keepDays, _ := strconv.Atoi(keepDaysStr)

	if err := h.scheduler.ClearReports(keepDays, scheduleType); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	msg := "已成功清理历史巡检报告"
	if keepDays > 0 {
		msg = fmt.Sprintf("已成功清理 %d 天前的历史巡检报告", keepDays)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": msg,
	})
}
