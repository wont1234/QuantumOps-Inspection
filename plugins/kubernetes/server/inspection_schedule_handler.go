package server

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
)

type InspectionScheduleHandler struct {
	scheduler *service.InspectionScheduler
}

func NewInspectionScheduleHandler(scheduler *service.InspectionScheduler) *InspectionScheduleHandler {
	return &InspectionScheduleHandler{scheduler: scheduler}
}

func (h *InspectionScheduleHandler) List(c *gin.Context) {
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	items, err := h.scheduler.ListSchedules(c.Request.Context(), uint64(userID))
	if err != nil {
		writeInspectionError(c, err, "获取定时计划失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": gin.H{"list": items, "total": len(items)}})
}

func (h *InspectionScheduleHandler) Create(c *gin.Context) {
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return
	}
	var req model.InspectionScheduleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "参数错误: " + err.Error()})
		return
	}
	item, err := h.scheduler.CreateSchedule(c.Request.Context(), req, uint64(userID))
	if err != nil {
		writeInspectionError(c, err, "创建定时计划失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": item})
}

func (h *InspectionScheduleHandler) Update(c *gin.Context) {
	userID, scheduleID, ok := scheduleRequestIdentity(c)
	if !ok {
		return
	}
	var req model.InspectionScheduleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "参数错误: " + err.Error()})
		return
	}
	item, err := h.scheduler.UpdateSchedule(c.Request.Context(), scheduleID, req, userID)
	if err != nil {
		writeInspectionError(c, err, "更新定时计划失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": item})
}

func (h *InspectionScheduleHandler) Delete(c *gin.Context) {
	userID, scheduleID, ok := scheduleRequestIdentity(c)
	if !ok {
		return
	}
	if err := h.scheduler.DeleteSchedule(c.Request.Context(), scheduleID, userID); err != nil {
		writeInspectionError(c, err, "删除定时计划失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success"})
}

func (h *InspectionScheduleHandler) Toggle(c *gin.Context) {
	userID, scheduleID, ok := scheduleRequestIdentity(c)
	if !ok {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "参数错误: " + err.Error()})
		return
	}
	item, err := h.scheduler.ToggleSchedule(c.Request.Context(), scheduleID, userID, *req.Enabled)
	if err != nil {
		writeInspectionError(c, err, "更新计划状态失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": item})
}

func (h *InspectionScheduleHandler) Run(c *gin.Context) {
	userID, scheduleID, ok := scheduleRequestIdentity(c)
	if !ok {
		return
	}
	inspections, err := h.scheduler.RunSchedule(c.Request.Context(), scheduleID, userID)
	if err != nil {
		writeInspectionError(c, err, "立即执行定时计划失败")
		return
	}
	ids := make([]uint64, 0, len(inspections))
	for _, inspection := range inspections {
		ids = append(ids, inspection.ID)
	}
	if len(ids) == 0 {
		writeInspectionError(c, service.ErrInvalidInspectionSchedule, "立即执行定时计划失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": gin.H{"inspectionId": ids[0], "inspectionIds": ids}})
}

func scheduleRequestIdentity(c *gin.Context) (uint64, uint64, bool) {
	userID, ok := GetCurrentUserID(c)
	if !ok {
		return 0, 0, false
	}
	scheduleID, err := strconv.ParseUint(c.Param("scheduleId"), 10, 64)
	if err != nil || scheduleID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "无效的定时计划ID"})
		return 0, 0, false
	}
	return uint64(userID), scheduleID, true
}
