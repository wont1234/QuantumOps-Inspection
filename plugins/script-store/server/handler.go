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
	"archive/zip"
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/ydcloud-dy/opshub/pkg/response"
	"github.com/ydcloud-dy/opshub/plugins/script-store/model"
	"gorm.io/gorm"
)

// Handler 脚本库处理器
type Handler struct {
	db *gorm.DB
}

// NewHandler 创建处理器并启动存储自动生命周期管理与定时任务调度引擎
func NewHandler(db *gorm.DB) *Handler {
	initStorageDirs()
	_ = db.AutoMigrate(&model.PythonScript{}, &model.ScriptRunLog{}, &model.ScriptSchedule{})
	syncDiskRunsToDB(db)
	go startAutoCleanupRoutine(db)
	go startScheduleRunnerRoutine(db)
	return &Handler{db: db}
}

// normalizeWSRequest 标准化 WebSocket 升级头，防止反向代理丢头 400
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

// wsUpgrader WebSocket 升级器
var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// ==================== 脚本 CRUD ====================

// ListScriptsRequest 查询脚本列表请求
type ListScriptsRequest struct {
	Page     int    `form:"page" json:"page"`
	PageSize int    `form:"pageSize" json:"pageSize"`
	Keyword  string `form:"keyword" json:"keyword"`
	Category string `form:"category" json:"category"`
	Status   string `form:"status" json:"status"`
}

// ListScripts 获取脚本列表
// @Summary 获取Python脚本列表
// @Tags 脚本库
// @Router /script-store/scripts [get]
func (h *Handler) ListScripts(c *gin.Context) {
	var req ListScriptsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 10
	}
	offset := (req.Page - 1) * req.PageSize

	query := h.db.Model(&model.PythonScript{}).Where("deleted_at IS NULL")
	if req.Keyword != "" {
		like := "%" + req.Keyword + "%"
		query = query.Where("name LIKE ? OR description LIKE ?", like, like)
	}
	if req.Category != "" {
		query = query.Where("category = ?", req.Category)
	}
	if req.Status != "" {
		query = query.Where("status = ?", req.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "查询失败: "+err.Error())
		return
	}

	var scripts []model.PythonScript
	if err := query.Order("sort ASC, created_at DESC").Offset(offset).Limit(req.PageSize).Find(&scripts).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "查询失败: "+err.Error())
		return
	}

	response.Success(c, gin.H{"total": total, "list": scripts})
}

// GetScript 获取脚本详情
// @Summary 获取脚本详情
// @Tags 脚本库
// @Router /script-store/scripts/:id [get]
func (h *Handler) GetScript(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	var script model.PythonScript
	if err := h.db.Where("id = ? AND deleted_at IS NULL", id).First(&script).Error; err != nil {
		response.ErrorCode(c, http.StatusNotFound, "脚本不存在")
		return
	}
	response.Success(c, script)
}

// CreateScript 创建脚本
// @Summary 创建Python脚本
// @Tags 脚本库
// @Router /script-store/scripts [post]
func (h *Handler) CreateScript(c *gin.Context) {
	var script model.PythonScript
	if err := c.ShouldBindJSON(&script); err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}
	// 设置默认值
	script.Status = "draft"
	if script.Timeout <= 0 {
		script.Timeout = 60
	}
	// 获取当前用户ID
	script.CreatedBy = getCurrentUserID(c)

	if err := h.db.Create(&script).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "创建失败: "+err.Error())
		return
	}
	response.Success(c, script)
}

// UpdateScript 更新脚本
// @Summary 更新Python脚本
// @Tags 脚本库
// @Router /script-store/scripts/:id [put]
func (h *Handler) UpdateScript(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	var existing model.PythonScript
	if err := h.db.Where("id = ? AND deleted_at IS NULL", id).First(&existing).Error; err != nil {
		response.ErrorCode(c, http.StatusNotFound, "脚本不存在")
		return
	}

	var req model.PythonScript
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	updates := map[string]interface{}{
		"name":        req.Name,
		"description": req.Description,
		"category":    req.Category,
		"content":     req.Content,
		"parameters":  req.Parameters,
		"timeout":     req.Timeout,
		"sort":        req.Sort,
	}
	if req.Timeout <= 0 {
		updates["timeout"] = 60
	}

	if err := h.db.Model(&existing).Updates(updates).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "更新失败: "+err.Error())
		return
	}
	response.Success(c, existing)
}

// DeleteScript 删除脚本（软删除）
// @Summary 删除Python脚本
// @Tags 脚本库
// @Router /script-store/scripts/:id [delete]
func (h *Handler) DeleteScript(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	now := time.Now()
	if err := h.db.Model(&model.PythonScript{}).Where("id = ?", id).Update("deleted_at", now).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "删除失败: "+err.Error())
		return
	}
	response.Success(c, nil)
}

// PublishScript 发布脚本（draft -> published）
// @Summary 发布脚本为平台功能
// @Tags 脚本库
// @Router /script-store/scripts/:id/publish [post]
func (h *Handler) PublishScript(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}
	if err := h.db.Model(&model.PythonScript{}).Where("id = ? AND deleted_at IS NULL", id).
		Update("status", "published").Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "发布失败: "+err.Error())
		return
	}
	response.Success(c, nil)
}

// UnpublishScript 撤销发布（published -> draft）
// @Summary 撤销发布脚本
// @Tags 脚本库
// @Router /script-store/scripts/:id/unpublish [post]
func (h *Handler) UnpublishScript(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}
	if err := h.db.Model(&model.PythonScript{}).Where("id = ? AND deleted_at IS NULL", id).
		Update("status", "draft").Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "操作失败: "+err.Error())
		return
	}
	response.Success(c, nil)
}

// UploadScript 上传 .py 文件内容
// @Summary 上传Python脚本文件
// @Tags 脚本库
// @Router /script-store/scripts/upload [post]
func (h *Handler) UploadScript(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "获取文件失败: "+err.Error())
		return
	}
	defer file.Close()

	// 只允许 .py 文件
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".py") {
		response.ErrorCode(c, http.StatusBadRequest, "只允许上传 .py 文件")
		return
	}

	// 限制文件大小 1MB
	if header.Size > 1*1024*1024 {
		response.ErrorCode(c, http.StatusBadRequest, "文件大小不能超过 1MB")
		return
	}

	content, err := io.ReadAll(file)
	if err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "读取文件失败: "+err.Error())
		return
	}

	response.Success(c, gin.H{
		"filename": header.Filename,
		"content":  string(content),
		"size":     header.Size,
	})
}

// ==================== 脚本执行（WebSocket 实时输出）====================

// RunScriptWS 通过 WebSocket 执行脚本，实时推送输出
// @Summary WebSocket执行脚本
// @Tags 脚本库
// @Router /script-store/scripts/:id/run/ws [get]
func (h *Handler) RunScriptWS(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的ID"})
		return
	}

	// 标准化 WebSocket 升级头，规避反向代理丢头 400
	normalizeWSRequest(c.Request)

	// 升级为 WebSocket 连接
	conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		fmt.Printf("❌ [ScriptStore] 脚本执行 WebSocket Upgrade 握手失败: %v, ClientIP: %s, Host: %s, Upgrade: %s, Connection: %s\n",
			err, c.ClientIP(), c.Request.Host, c.GetHeader("Upgrade"), c.GetHeader("Connection"))
		return
	}
	defer conn.Close()

	// 获取脚本
	var script model.PythonScript
	if err := h.db.Where("id = ? AND deleted_at IS NULL", id).First(&script).Error; err != nil {
		sendWSMsg(conn, "error", "脚本不存在")
		return
	}

	// 解析参数覆盖（前端传 JSON: {"param_name": "value"}）
	_, rawParams, err := conn.ReadMessage()
	if err != nil {
		rawParams = []byte("{}")
	}
	var paramValues map[string]string
	_ = json.Unmarshal(rawParams, &paramValues)

	// 执行脚本
	data, err := openMaster(&script, paramValues, masterOwner(c))
	if err != nil {
		sendWSMsg(conn, "error", err.Error())
		return
	}
	defer clear(data)
	h.runScript(conn, &script, paramValues, getCurrentUserID(c), data)
}

// RunScriptOnce 一次性执行（HTTP，适合短脚本调试）
// @Summary 快速执行脚本（HTTP同步）
// @Tags 脚本库
// @Router /script-store/scripts/:id/run [post]
func (h *Handler) RunScriptOnce(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	var script model.PythonScript
	if err := h.db.Where("id = ? AND deleted_at IS NULL", id).First(&script).Error; err != nil {
		response.ErrorCode(c, http.StatusNotFound, "脚本不存在")
		return
	}

	var paramValues map[string]string
	_ = c.ShouldBindJSON(&paramValues)
	if paramValues == nil {
		paramValues = make(map[string]string)
	}

	userID := getCurrentUserID(c)
	data, err := openMaster(&script, paramValues, masterOwner(c))
	if err != nil {
		response.ErrorCode(c, 400, err.Error())
		return
	}
	defer clear(data)
	output, exitCode, duration, artifacts, workDir, runErr := executeWithMaster(&script, paramValues, data)

	status := "success"
	errMsg := ""
	if runErr != nil {
		status = "failed"
		errMsg = runErr.Error()
	}
	if exitCode == -2 {
		status = "timeout"
	}

	// 保存执行记录
	log := model.ScriptRunLog{
		ScriptID:        uint(id),
		ScriptName:      script.Name,
		Status:          status,
		Output:          output,
		ExitCode:        exitCode,
		Duration:        duration,
		Artifacts:       artifacts,
		ArtifactsStatus: "ready",
		WorkDir:         workDir,
		CreatedBy:       userID,
	}
	if err := h.db.Create(&log).Error; err != nil {
		_ = h.db.AutoMigrate(&model.ScriptRunLog{})
		_ = h.db.Create(&log)
	}

	if artifacts != "" && artifacts != "[]" {
		artifacts = formatArtifactsWithURL(artifacts, log.ID)
		h.db.Model(&log).Update("artifacts", artifacts)
	}

	response.Success(c, gin.H{
		"logId":     log.ID,
		"status":    status,
		"output":    output,
		"exitCode":  exitCode,
		"duration":  duration,
		"artifacts": artifacts,
		"error":     errMsg,
	})
}

// ==================== 执行历史 ====================

// ListRunLogs 获取脚本执行历史
// @Summary 获取执行历史
// @Tags 脚本库
// @Router /script-store/scripts/:id/logs [get]
func (h *Handler) ListRunLogs(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}
	offset := (page - 1) * pageSize

	var total int64
	h.db.Model(&model.ScriptRunLog{}).Where("script_id = ?", id).Count(&total)

	if total == 0 {
		syncDiskRunsToDB(h.db)
		h.db.Model(&model.ScriptRunLog{}).Where("script_id = ?", id).Count(&total)
	}

	var logs []model.ScriptRunLog
	h.db.Model(&model.ScriptRunLog{}).Where("script_id = ?", id).Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&logs)

	response.Success(c, gin.H{"total": total, "list": logs})
}

// GetRunLog 获取单条执行记录详情（完整输出）
// @Summary 获取执行记录详情
// @Tags 脚本库
// @Router /script-store/logs/:logId [get]
func (h *Handler) GetRunLog(c *gin.Context) {
	logID, err := strconv.Atoi(c.Param("logId"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	var log model.ScriptRunLog
	if err := h.db.Where("id = ?", logID).First(&log).Error; err != nil {
		response.ErrorCode(c, http.StatusNotFound, "记录不存在")
		return
	}
	response.Success(c, log)
}

// ListAllRunLogs 全局执行历史（跨脚本查询，支持从物理工作区自动同步历史）
// @Summary 全局执行历史
// @Tags 脚本库
// @Router /script-store/logs [get]
func (h *Handler) ListAllRunLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "15"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	status := strings.TrimSpace(c.Query("status"))

	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 15
	}
	offset := (page - 1) * pageSize

	buildQuery := func() *gorm.DB {
		q := h.db.Model(&model.ScriptRunLog{})
		if keyword != "" {
			q = q.Where("script_name LIKE ?", "%"+keyword+"%")
		}
		if status != "" {
			q = q.Where("status = ?", status)
		}
		return q
	}

	var total int64
	buildQuery().Count(&total)

	// 如果库里记录为0，尝试从已有的物理磁盘工作区自动同步
	if total == 0 && keyword == "" && status == "" {
		syncDiskRunsToDB(h.db)
		buildQuery().Count(&total)
	}

	var logs []model.ScriptRunLog
	buildQuery().Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&logs)

	response.Success(c, gin.H{"total": total, "list": logs})
}

// syncDiskRunsToDB 自动从物理工作区扫描并同步历史运行记录到数据库（防止由于未初始化建表导致的历史遗漏）
func syncDiskRunsToDB(db *gorm.DB) {
	initStorageDirs()
	entries, err := os.ReadDir(storageRunsDir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dirName := entry.Name() // e.g. run_1_1787358094639
		var scriptID uint
		var ts int64
		n, _ := fmt.Sscanf(dirName, "run_%d_%d", &scriptID, &ts)
		if n < 2 {
			continue
		}

		workDir := filepath.Join(storageRunsDir, dirName)
		// 检查数据库是否已存在该 workDir 或包含该 dirName 的记录
		var count int64
		db.Model(&model.ScriptRunLog{}).Where("work_dir LIKE ?", "%"+dirName+"%").Count(&count)
		if count > 0 {
			continue
		}

		// 补齐脚本名称
		var scriptName string = fmt.Sprintf("脚本 #%d", scriptID)
		var script model.PythonScript
		if err := db.Where("id = ?", scriptID).First(&script).Error; err == nil && script.Name != "" {
			scriptName = script.Name
		}

		createdAt := time.Now()
		if ts > 0 {
			createdAt = time.UnixMilli(ts)
		}

		artifacts := scanArtifacts(workDir, "main.py")
		newLog := model.ScriptRunLog{
			ScriptID:        scriptID,
			ScriptName:      scriptName,
			Status:          "success",
			ExitCode:        0,
			Duration:        2500,
			Artifacts:       artifacts,
			ArtifactsStatus: "ready",
			WorkDir:         workDir,
			CreatedAt:       createdAt,
		}
		if err := db.Create(&newLog).Error; err == nil && artifacts != "" && artifacts != "[]" {
			_ = db.Model(&newLog).Update("artifacts", formatArtifactsWithURL(artifacts, newLog.ID))
		}
	}
}

// ==================== 核心执行引擎 ====================

const (
	storageBaseDir   = "data/script-store"
	storageInputsDir = "data/script-store/inputs"
	storageRunsDir   = "data/script-store/runs"
	storageCacheDir  = "data/script-store/cache"
)

func initStorageDirs() {
	_ = os.MkdirAll(storageInputsDir, 0755)
	_ = os.MkdirAll(storageRunsDir, 0755)
	_ = os.MkdirAll(storageCacheDir, 0755)
}

// getDirSize 计算目录所占用的物理字节大小
func getDirSize(dirPath string) int64 {
	var totalSize int64
	_ = filepath.WalkDir(dirPath, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			totalSize += info.Size()
		}
		return nil
	})
	return totalSize
}

func formatBytesHelper(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	k := float64(1024)
	if float64(bytes) < k*1024 {
		return fmt.Sprintf("%.2f KB", float64(bytes)/k)
	}
	if float64(bytes) < k*k*1024 {
		return fmt.Sprintf("%.2f MB", float64(bytes)/(k*k))
	}
	return fmt.Sprintf("%.2f GB", float64(bytes)/(k*k*k))
}

// performStorageCleanup 执行存储清理核心逻辑（按保留天数/失败状态/未锁定标记）
func performStorageCleanup(db *gorm.DB, days int, onlyFailed bool, scriptID uint, cleanInputs bool) (cleanedCount int64, freedBytes int64) {
	initStorageDirs()
	if days <= 0 {
		days = 30
	}
	cutoffTime := time.Now().AddDate(0, 0, -days)

	query := db.Model(&model.ScriptRunLog{}).Where("is_pinned = ? AND created_at < ?", false, cutoffTime)
	if onlyFailed {
		query = query.Where("status IN ?", []string{"failed", "timeout"})
	}
	if scriptID > 0 {
		query = query.Where("script_id = ?", scriptID)
	}

	var logsToClean []model.ScriptRunLog
	if err := query.Find(&logsToClean).Error; err == nil {
		for _, log := range logsToClean {
			if log.WorkDir != "" {
				dirSize := getDirSize(log.WorkDir)
				if err := os.RemoveAll(log.WorkDir); err == nil {
					freedBytes += dirSize
					cleanedCount++
					_ = db.Model(&model.ScriptRunLog{}).Where("id = ?", log.ID).Update("artifacts_status", "cleaned")
				}
			}
		}
	}

	// 清理 inputs 目录中超过保留期的上传临时文件
	if cleanInputs {
		_ = filepath.WalkDir(storageInputsDir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if info, err := d.Info(); err == nil {
				if info.ModTime().Before(cutoffTime) {
					freedBytes += info.Size()
					_ = os.Remove(path)
				}
			}
			return nil
		})
	}

	return cleanedCount, freedBytes
}

// startAutoCleanupRoutine 后台自动定时轮转清理协程
func startAutoCleanupRoutine(db *gorm.DB) {
	time.Sleep(30 * time.Second)
	// 首次启动静默清理一次 30 天前未锁定的产物
	performStorageCleanup(db, 30, false, 0, true)

	ticker := time.NewTicker(6 * time.Hour)
	for range ticker.C {
		performStorageCleanup(db, 30, false, 0, true)
	}
}

// GetStorageStats 获取产物存储占用与生命周期统计
// @Summary 获取产物存储占用与生命周期统计
// @Tags 脚本库
// @Router /script-store/storage/stats [get]
func (h *Handler) GetStorageStats(c *gin.Context) {
	initStorageDirs()

	runsSize := getDirSize(storageRunsDir)
	inputsSize := getDirSize(storageInputsDir)

	var totalLogsCount int64
	var cleanedLogsCount int64
	var pinnedLogsCount int64
	var failedLogsCount int64

	h.db.Model(&model.ScriptRunLog{}).Count(&totalLogsCount)
	h.db.Model(&model.ScriptRunLog{}).Where("artifacts_status = ?", "cleaned").Count(&cleanedLogsCount)
	h.db.Model(&model.ScriptRunLog{}).Where("is_pinned = ?", true).Count(&pinnedLogsCount)
	h.db.Model(&model.ScriptRunLog{}).Where("status IN ?", []string{"failed", "timeout"}).Count(&failedLogsCount)

	response.Success(c, gin.H{
		"runsSize":         runsSize,
		"inputsSize":       inputsSize,
		"totalStorageSize": runsSize + inputsSize,
		"totalLogsCount":   totalLogsCount,
		"cleanedLogsCount": cleanedLogsCount,
		"pinnedLogsCount":  pinnedLogsCount,
		"failedLogsCount":  failedLogsCount,
		"defaultTTL":       30, // 默认 30 天自动轮转
	})
}

// CleanStorageReq 手动清理请求
type CleanStorageReq struct {
	Days        int  `json:"days"`
	OnlyFailed  bool `json:"onlyFailed"`
	ScriptID    uint `json:"scriptId"`
	CleanInputs bool `json:"cleanInputs"`
}

// CleanStorage 手动触发产物存储清理
// @Summary 手动触发产物存储清理
// @Tags 脚本库
// @Router /script-store/storage/clean [post]
func (h *Handler) CleanStorage(c *gin.Context) {
	var req CleanStorageReq
	_ = c.ShouldBindJSON(&req)
	if req.Days <= 0 {
		req.Days = 30
	}

	cleanedCount, freedBytes := performStorageCleanup(h.db, req.Days, req.OnlyFailed, req.ScriptID, req.CleanInputs)
	response.Success(c, gin.H{
		"cleanedCount": cleanedCount,
		"freedBytes":   freedBytes,
		"message":      fmt.Sprintf("成功清理 %d 条执行产物，释放空间 %s", cleanedCount, formatBytesHelper(freedBytes)),
	})
}

// BatchDeleteLogsReq 批量删除请求
type BatchDeleteLogsReq struct {
	LogIDs []uint `json:"logIds"`
}

// BatchDeleteRunLogs 批量删除执行日志及其物理工作区
// @Summary 批量删除执行日志及其物理产物
// @Tags 脚本库
// @Router /script-store/logs/batch-delete [post]
func (h *Handler) BatchDeleteRunLogs(c *gin.Context) {
	var req BatchDeleteLogsReq
	if err := c.ShouldBindJSON(&req); err != nil || len(req.LogIDs) == 0 {
		response.ErrorCode(c, http.StatusBadRequest, "请选择要删除的记录")
		return
	}

	var logs []model.ScriptRunLog
	if err := h.db.Where("id IN ?", req.LogIDs).Find(&logs).Error; err == nil {
		for _, log := range logs {
			if log.WorkDir != "" {
				_ = os.RemoveAll(log.WorkDir)
			}
		}
	}

	if err := h.db.Where("id IN ?", req.LogIDs).Delete(&model.ScriptRunLog{}).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "删除失败: "+err.Error())
		return
	}

	response.Success(c, gin.H{
		"deletedCount": len(req.LogIDs),
		"message":      fmt.Sprintf("成功删除 %d 条执行记录及其产物文件", len(req.LogIDs)),
	})
}

// TogglePinRunLog 切换执行记录的锁定保护状态 (Pin/Unpin)
// @Summary 切换执行记录锁定保护（豁免自动清理）
// @Tags 脚本库
// @Router /script-store/logs/:logId/pin [post]
func (h *Handler) TogglePinRunLog(c *gin.Context) {
	logID, _ := strconv.Atoi(c.Param("logId"))
	var log model.ScriptRunLog
	if err := h.db.Where("id = ?", logID).First(&log).Error; err != nil {
		response.ErrorCode(c, http.StatusNotFound, "记录不存在")
		return
	}

	newPinned := !log.IsPinned
	if err := h.db.Model(&log).Update("is_pinned", newPinned).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "更新锁定状态失败: "+err.Error())
		return
	}

	statusMsg := "已取消锁定保护"
	if newPinned {
		statusMsg = "已锁定保护，该记录及产物将豁免一切自动清理策略"
	}

	response.Success(c, gin.H{
		"id":       log.ID,
		"isPinned": newPinned,
		"message":  statusMsg,
	})
}

// ArtifactInfo 产物信息
type ArtifactInfo struct {
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	Ext      string `json:"ext"`
	URL      string `json:"url"`
}

// UploadInputFile 上传输入文件/表格
// @Summary 上传输入数据文件
// @Tags 脚本库
// @Router /script-store/upload-input [post]
func (h *Handler) UploadInputFile(c *gin.Context) {
	initStorageDirs()
	if id, err := strconv.ParseUint(c.PostForm("script_id"), 10, 32); err == nil {
		var s model.PythonScript
		if h.db.Where("id = ?", id).First(&s).Error == nil && officialCount(s.Content) && hasMasterFile(&s) {
			response.ErrorCode(c, 400, "请刷新页面后使用加密清单上传")
			return
		}
	}

	file, err := c.FormFile("file")
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "请选择要上传的文件: "+err.Error())
		return
	}

	scriptID := c.DefaultPostForm("script_id", "common")
	targetDir := filepath.Join(storageInputsDir, fmt.Sprintf("script_%s", scriptID))
	_ = os.MkdirAll(targetDir, 0755)

	// 文件名防重
	safeFilename := fmt.Sprintf("%d_%s", time.Now().Unix(), filepath.Base(file.Filename))
	savePath := filepath.Join(targetDir, safeFilename)

	if err := c.SaveUploadedFile(file, savePath); err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "保存文件失败: "+err.Error())
		return
	}

	absPath, _ := filepath.Abs(savePath)

	response.Success(c, gin.H{
		"filename":  file.Filename,
		"savedPath": savePath,
		"absPath":   absPath,
		"size":      file.Size,
		"ext":       strings.ToLower(filepath.Ext(file.Filename)),
	})
}

// findArtifactPath 多级智能寻址定位产物文件（支持 logID、scriptID、模糊匹配与目录兜底扫描）
func (h *Handler) findArtifactPath(logID int, filename string) (string, *model.ScriptRunLog, error) {
	initStorageDirs()
	cleanFilename := filepath.Clean(filename)

	var log model.ScriptRunLog
	foundLog := false

	// 1. 优先按执行日志 ID 查找
	if err := h.db.Where("id = ?", logID).First(&log).Error; err == nil {
		foundLog = true
	} else {
		// 2. 尝试按 script_id 查找最新的一条日志
		if err := h.db.Where("script_id = ?", logID).Order("created_at DESC").First(&log).Error; err == nil {
			foundLog = true
		}
	}

	// 如果找到日志记录，先检查其绑定的 WorkDir
	if foundLog && log.WorkDir != "" {
		p := filepath.Join(log.WorkDir, cleanFilename)
		if _, err := os.Stat(p); err == nil {
			return p, &log, nil
		}
	}

	// 3. 兜底扫描：在 storageRunsDir 下所有目录中匹配文件名
	entries, err := os.ReadDir(storageRunsDir)
	if err == nil {
		// 倒序遍历（优先最新运行的目录）
		for i := len(entries) - 1; i >= 0; i-- {
			entry := entries[i]
			if entry.IsDir() {
				candidate := filepath.Join(storageRunsDir, entry.Name(), cleanFilename)
				if _, err := os.Stat(candidate); err == nil {
					return candidate, &log, nil
				}
			}
		}
	}

	return "", nil, fmt.Errorf("产物文件不存在或已被清理")
}

// DownloadArtifact 下载执行生成的产物文件
// @Summary 下载执行产物文件
// @Tags 脚本库
// @Router /script-store/logs/:logId/artifacts/:filename [get]
func (h *Handler) DownloadArtifact(c *gin.Context) {
	logID, _ := strconv.Atoi(c.Param("logId"))
	filename := c.Param("filename")

	filePath, _, err := h.findArtifactPath(logID, filename)
	if err != nil {
		response.ErrorCode(c, http.StatusNotFound, "产物文件不存在: "+filename)
		return
	}

	c.FileAttachment(filePath, filepath.Base(filePath))
}

// DownloadAllArtifactsZip 一键打包下载本次执行的所有产物文件 (ZIP)
// @Summary 一键打包下载全部产物
// @Tags 脚本库
// @Router /script-store/logs/:logId/artifacts-zip [get]
func (h *Handler) DownloadAllArtifactsZip(c *gin.Context) {
	logID, _ := strconv.Atoi(c.Param("logId"))
	var log model.ScriptRunLog
	found := false
	if err := h.db.Where("id = ?", logID).First(&log).Error; err == nil {
		found = true
	} else if err := h.db.Where("script_id = ?", logID).Order("created_at DESC").First(&log).Error; err == nil {
		found = true
	}
	if !found || log.WorkDir == "" {
		response.ErrorCode(c, http.StatusNotFound, "未找到相关的执行工作区")
		return
	}

	zipFilename := fmt.Sprintf("artifacts_run_%d_%s.zip", log.ID, time.Now().Format("20060102150405"))
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", zipFilename))

	zw := zip.NewWriter(c.Writer)
	defer zw.Close()

	_ = filepath.WalkDir(log.WorkDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(log.WorkDir, path)
		if err != nil || rel == "main.py" {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()

		w, err := zw.Create(rel)
		if err != nil {
			return nil
		}
		_, _ = io.Copy(w, f)
		return nil
	})
}

// parseExcelFile 使用系统 Python 快速解析 Excel 结构为多 Sheet 的 JSON 数据
func parseExcelFile(filePath string) string {
	pyScript := `import sys, json
path = sys.argv[1]
result = []
try:
    import openpyxl
    wb = openpyxl.load_workbook(path, data_only=True)
    for name in wb.sheetnames:
        ws = wb[name]
        raw_rows = list(ws.iter_rows(values_only=True))
        if not raw_rows:
            continue
        first_row = raw_rows[0]
        cols = [str(c) if c is not None and str(c).strip() != "" else f"列{i+1}" for i, c in enumerate(first_row)]
        rows = []
        for r in raw_rows[1:]:
            if any(c is not None and str(c).strip() != "" for c in r):
                row_obj = {}
                for i, col in enumerate(cols):
                    val = r[i] if i < len(r) and r[i] is not None else ""
                    row_obj[col] = str(val)
                rows.append(row_obj)
        result.append({"name": name, "cols": cols, "rows": rows})
except Exception as e:
    pass
print(json.dumps(result, ensure_ascii=False))
`
	cmd := exec.Command(getPythonCmd(), "-c", pyScript, filePath)
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	out, err := cmd.Output()
	if err != nil {
		return "[]"
	}
	return strings.TrimSpace(string(out))
}

// PreviewArtifact 在线预览产物文件内容（支持 Excel、CSV、JSON、图片、文本全格式）
// @Summary 在线预览产物数据
// @Tags 脚本库
// @Router /script-store/logs/:logId/artifacts/:filename/preview [get]
func (h *Handler) PreviewArtifact(c *gin.Context) {
	logID, _ := strconv.Atoi(c.Param("logId"))
	filename := c.Param("filename")

	filePath, _, err := h.findArtifactPath(logID, filename)
	if err != nil {
		response.ErrorCode(c, http.StatusNotFound, "产物文件不存在: "+filename)
		return
	}

	fileBytes, err := os.ReadFile(filePath)
	if err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "读取产物文件失败: "+err.Error())
		return
	}

	ext := strings.ToLower(filepath.Ext(filename))
	isBinary := ext == ".xlsx" || ext == ".xls" || ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".pdf"

	respData := gin.H{
		"filename": filepath.Base(filePath),
		"ext":      ext,
		"size":     len(fileBytes),
		"isBinary": isBinary,
	}

	if ext == ".xlsx" || ext == ".xls" {
		sheetsJSON := parseExcelFile(filePath)
		if sheetsJSON != "" && sheetsJSON != "[]" {
			var sheets []map[string]interface{}
			if json.Unmarshal([]byte(sheetsJSON), &sheets) == nil {
				respData["sheets"] = sheets
			}
		}
		respData["base64"] = base64.StdEncoding.EncodeToString(fileBytes)
	} else if isBinary {
		respData["base64"] = base64.StdEncoding.EncodeToString(fileBytes)
	} else {
		respData["content"] = string(fileBytes)
	}

	response.Success(c, respData)
}

// runScript 通过 WebSocket 流式执行脚本（支持工作区隔离、双向 Stdin 输入与产物收集）
func (h *Handler) runScript(conn *websocket.Conn, script *model.PythonScript, paramValues map[string]string, userID uint, data []byte) {
	startTime := time.Now()
	initStorageDirs()

	// 1. 创建独立执行工作区目录
	runDirName := fmt.Sprintf("run_%d_%d", script.ID, time.Now().UnixMilli())
	workDir := filepath.Join(storageRunsDir, runDirName)
	if err := os.MkdirAll(workDir, 0755); err != nil {
		sendWSMsg(conn, "error", "创建执行工作目录失败: "+err.Error())
		return
	}

	// 2. 注入参数并写入脚本文件
	content := injectParams(script.Content, paramValues)
	scriptPath := filepath.Join(workDir, "main.py")
	if err := os.WriteFile(scriptPath, []byte(content), 0644); err != nil {
		sendWSMsg(conn, "error", "写入脚本失败: "+err.Error())
		return
	}

	// 3. 设置执行超时
	timeout := time.Duration(script.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// 4. 构造命令
	cmd := exec.CommandContext(ctx, getPythonCmd(), "main.py")
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1", "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")

	release, err := attachMaster(cmd, data)
	if err != nil {
		sendWSMsg(conn, "error", "清单内存传递失败")
		return
	}
	defer release()
	// 5. 获取 stdout / stderr / stdin 管道
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		sendWSMsg(conn, "error", "创建输出管道失败: "+err.Error())
		return
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		sendWSMsg(conn, "error", "创建错误管道失败: "+err.Error())
		return
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		sendWSMsg(conn, "error", "创建输入管道失败: "+err.Error())
		return
	}

	absWorkDir, _ := filepath.Abs(workDir)
	sendWSMsg(conn, "start", fmt.Sprintf("🚀 开始执行脚本: %s (工作区: %s)\n", script.Name, absWorkDir))

	if err := cmd.Start(); err != nil {
		sendWSMsg(conn, "error", "启动脚本失败: "+err.Error())
		return
	}

	// 6. 双向 Stdin 交互监听：接收来自 WebSocket 的输入并写入 Python 进程
	stdinDone := make(chan struct{})
	go func() {
		defer close(stdinDone)
		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var clientMsg struct {
				Type string `json:"type"`
				Data string `json:"data"`
			}
			if err := json.Unmarshal(message, &clientMsg); err == nil {
				if clientMsg.Type == "stdin" {
					_, _ = stdin.Write([]byte(clientMsg.Data))
				}
			}
		}
	}()

	// 收集全部输出（用于存库）
	var fullOutput strings.Builder

	// 同一 WebSocket 和日志只允许单个写入者，避免纵表与脚本末尾输出交错。
	var readers sync.WaitGroup
	var outputMu sync.Mutex
	stream := func(src io.Reader, kind, prefix string) {
		defer readers.Done()
		scanner := bufio.NewScanner(src)
		scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
		for scanner.Scan() {
			line := scanner.Text() + "\n"
			outputMu.Lock()
			fullOutput.WriteString(prefix + line)
			sendWSMsg(conn, kind, line)
			outputMu.Unlock()
		}
		if scanner.Err() != nil {
			_, _ = io.Copy(io.Discard, src)
		}
	}
	stopPipes := context.AfterFunc(ctx, func() { _ = stdout.Close(); _ = stderr.Close() })
	defer stopPipes()
	readers.Add(2)
	go stream(stdout, "stdout", "")
	go stream(stderr, "stderr", "[stderr] ")
	readers.Wait()
	waitErr := cmd.Wait()
	if extra := clusterCounts(script, workDir); extra != "" {
		fullOutput.WriteString(extra)
		sendWSMsg(conn, "stdout", extra)
	}
	duration := time.Since(startTime).Milliseconds()

	exitCode := 0
	status := "success"
	if waitErr != nil {
		if ctx.Err() == context.DeadlineExceeded {
			exitCode = -2
			status = "timeout"
			sendWSMsg(conn, "error", fmt.Sprintf("⏰ 执行超时（超过 %d 秒）\n", script.Timeout))
		} else {
			if exitErr, ok := waitErr.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = -1
			}
			status = "failed"
			sendWSMsg(conn, "error", "❌ 脚本执行失败: "+waitErr.Error()+"\n")
		}
	} else {
		sendWSMsg(conn, "done", fmt.Sprintf("✅ 执行成功，耗时 %dms\n", duration))
	}

	// 7. 扫描工作区生成的新文件（产物）
	artifacts := scanArtifacts(workDir, "main.py")

	// 8. 存执行记录
	log := model.ScriptRunLog{
		ScriptID:        script.ID,
		ScriptName:      script.Name,
		Status:          status,
		Output:          fullOutput.String(),
		ExitCode:        exitCode,
		Duration:        duration,
		Artifacts:       artifacts,
		ArtifactsStatus: "ready",
		WorkDir:         workDir,
		CreatedBy:       userID,
	}
	if err := h.db.Create(&log).Error; err != nil {
		_ = h.db.AutoMigrate(&model.ScriptRunLog{})
		_ = h.db.Create(&log)
	}

	// 9. 更新产物 URL 并推送到前端
	if artifacts != "" && artifacts != "[]" {
		artifactsWithURL := formatArtifactsWithURL(artifacts, log.ID)
		log.Artifacts = artifactsWithURL
		h.db.Model(&log).Update("artifacts", artifactsWithURL)
		sendWSMsg(conn, "artifacts", artifactsWithURL)
	}

	// 发送结束帧
	sendWSEnd(conn, exitCode, duration, status, log.ID)
}

// executeScript 同步执行脚本（用于 HTTP 接口）
func executeScript(script *model.PythonScript, paramValues map[string]string) (output string, exitCode int, duration int64, artifacts string, runDir string, runErr error) {
	return executeWithMaster(script, paramValues, nil)
}
func executeWithMaster(script *model.PythonScript, paramValues map[string]string, data []byte) (output string, exitCode int, duration int64, artifacts string, runDir string, runErr error) {
	startTime := time.Now()
	initStorageDirs()

	runDirName := fmt.Sprintf("run_%d_%d", script.ID, time.Now().UnixMilli())
	workDir := filepath.Join(storageRunsDir, runDirName)
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return "", -1, 0, "", "", err
	}

	content := injectParams(script.Content, paramValues)
	scriptPath := filepath.Join(workDir, "main.py")
	if err := os.WriteFile(scriptPath, []byte(content), 0644); err != nil {
		return "", -1, 0, "", "", err
	}

	timeout := time.Duration(script.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, getPythonCmd(), "main.py")
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1", "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")

	release, err := attachMaster(cmd, data)
	if err != nil {
		return "", -1, 0, "", "", err
	}
	defer release()
	out, err := cmd.CombinedOutput()
	out = append(out, clusterCounts(script, workDir)...)
	duration = time.Since(startTime).Milliseconds()

	artifacts = scanArtifacts(workDir, "main.py")

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return string(out), -2, duration, artifacts, workDir, fmt.Errorf("执行超时")
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return string(out), exitErr.ExitCode(), duration, artifacts, workDir, err
		}
		return string(out), -1, duration, artifacts, workDir, err
	}

	return string(out), 0, duration, artifacts, workDir, nil
}

// scanArtifacts 递归扫描工作区生成的所有新文件（排除 main.py）
func scanArtifacts(dir, excludeMain string) string {
	var list []ArtifactInfo
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil || rel == excludeMain {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		// 统一使用正斜杠路径
		normalizedName := filepath.ToSlash(rel)
		list = append(list, ArtifactInfo{
			Filename: normalizedName,
			Size:     info.Size(),
			Ext:      strings.ToLower(filepath.Ext(rel)),
			URL:      "",
		})
		return nil
	})
	if len(list) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(list)
	return string(b)
}

func formatArtifactsWithURL(artifactsJSON string, logID uint) string {
	var list []ArtifactInfo
	if err := json.Unmarshal([]byte(artifactsJSON), &list); err != nil {
		return artifactsJSON
	}
	for i := range list {
		list[i].URL = fmt.Sprintf("/api/v1/plugins/script-store/logs/%d/artifacts/%s", logID, list[i].Filename)
	}
	b, _ := json.Marshal(list)
	return string(b)
}

var pythonKeywords = map[string]bool{
	"False": true, "None": true, "True": true, "and": true, "as": true, "assert": true,
	"async": true, "await": true, "break": true, "class": true, "continue": true, "def": true,
	"del": true, "elif": true, "else": true, "except": true, "finally": true, "for": true,
	"from": true, "global": true, "if": true, "import": true, "in": true, "is": true,
	"lambda": true, "nonlocal": true, "not": true, "or": true, "pass": true, "raise": true,
	"return": true, "try": true, "while": true, "with": true, "yield": true,
}

// sanitizePythonVarName 将任意用户输入的参数名（包含空格、连字符、中文等）转为合法的 Python 变量名
func sanitizePythonVarName(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	var sb strings.Builder
	for i, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' {
			sb.WriteRune(r)
		} else if r >= '0' && r <= '9' {
			if i == 0 {
				sb.WriteString("param_")
			}
			sb.WriteRune(r)
		} else {
			sb.WriteRune('_')
		}
	}
	clean := sb.String()
	clean = strings.Trim(clean, "_")
	if clean == "" {
		clean = "param"
	}
	if clean[0] >= '0' && clean[0] <= '9' {
		clean = "param_" + clean
	}
	if pythonKeywords[clean] {
		clean = "param_" + clean
	}

	variants := []string{
		clean,
		strings.ToUpper(clean),
		strings.ToLower(clean),
	}

	// 去重
	seen := make(map[string]bool)
	var result []string
	for _, v := range variants {
		if !seen[v] && v != "" {
			seen[v] = true
			result = append(result, v)
		}
	}
	return result
}

// injectParams 将参数注入到脚本头部（以安全变量赋值、结构化字典及 input/getpass 智能自动供给的形式）
func injectParams(content string, params map[string]string) string {
	if len(params) == 0 {
		return content
	}

	jsonBytes, err := json.Marshal(params)
	if err != nil {
		jsonBytes = []byte("{}")
	}

	var sb strings.Builder
	sb.WriteString("# --- 参数注入（由平台自动生成）---\n")
	sb.WriteString("import builtins as _opshub_builtins, getpass as _opshub_getpass, os as _opshub_os, json as _opshub_json\n\n")
	sb.WriteString(fmt.Sprintf("PARAMS = _opshub_json.loads(%q)\n", string(jsonBytes)))
	sb.WriteString(`for _k, _v in PARAMS.items():
    _opshub_os.environ[_k] = str(_v)
    _clean_k = "".join([c if (c.isalnum() or c == '_') else "_" for c in _k]).upper()
    if _clean_k:
        _opshub_os.environ[_clean_k] = str(_v)

# 自动桥接 input() 与 getpass.getpass()，实现表单参数自动无感供给
_opshub_orig_input = _opshub_builtins.input
_opshub_orig_getpass = _opshub_getpass.getpass

_opshub_param_queue = list(PARAMS.values())
_opshub_param_map = {str(k).lower(): str(v) for k, v in PARAMS.items()}

def _opshub_find_param_val(prompt):
    p_lower = str(prompt).lower()
    if any(w in p_lower for w in ["ip", "host", "master", "主机", "节点", "addr", "server"]):
        for k, v in _opshub_param_map.items():
            if any(w in k for w in ["ip", "host", "master", "addr", "node", "server"]):
                return v
    if any(w in p_lower for w in ["user", "name", "用户", "账号", "登录", "root", "admin", "login"]):
        for k, v in _opshub_param_map.items():
            if any(w in k for w in ["user", "name", "root", "admin", "account", "login"]):
                return v
    if any(w in p_lower for w in ["pass", "pwd", "密", "token", "key", "口令", "auth"]):
        for k, v in _opshub_param_map.items():
            if any(w in k for w in ["pass", "pwd", "secret", "token", "key", "auth"]):
                return v
    for k, v in _opshub_param_map.items():
        if k in p_lower:
            return v
    if _opshub_param_queue:
        return _opshub_param_queue.pop(0)
    return None

def _opshub_smart_input(prompt=""):
    print(prompt, end="", flush=True)
    val = _opshub_find_param_val(prompt)
    if val is not None and str(val).strip():
        print(val)
        return str(val)
    try:
        return _opshub_orig_input()
    except EOFError:
        return ""

def _opshub_smart_getpass(prompt="Password: ", stream=None):
    print(prompt, end="", flush=True)
    val = _opshub_find_param_val(prompt)
    if val is not None and str(val).strip():
        print("********")
        return str(val)
    try:
        return _opshub_orig_getpass("", stream)
    except EOFError:
        return ""

_opshub_builtins.input = _opshub_smart_input
_opshub_getpass.getpass = _opshub_smart_getpass
`)
	sb.WriteString("\n")

	for k, v := range params {
		varNames := sanitizePythonVarName(k)
		escapedVal := fmt.Sprintf("%q", v) // 安全的双引号转义，兼容所有特殊字符与换行
		for _, varName := range varNames {
			sb.WriteString(fmt.Sprintf("%s = %s\n", varName, escapedVal))
		}
	}
	sb.WriteString("# --- 参数注入结束 ---\n\n")
	sb.WriteString(content)
	return sb.String()
}

// ==================== WebSocket 消息 ====================

type wsMsg struct {
	Type    string `json:"type"` // start / stdout / stderr / error / done / end / artifacts
	Content string `json:"content"`
}

type wsEndMsg struct {
	Type     string `json:"type"`
	ExitCode int    `json:"exitCode"`
	Duration int64  `json:"duration"`
	Status   string `json:"status"`
	LogID    uint   `json:"logId"`
}

func sendWSMsg(conn *websocket.Conn, msgType, content string) {
	msg, _ := json.Marshal(wsMsg{Type: msgType, Content: content})
	_ = conn.WriteMessage(websocket.TextMessage, msg)
}

func sendWSEnd(conn *websocket.Conn, exitCode int, duration int64, status string, logID uint) {
	msg, _ := json.Marshal(wsEndMsg{
		Type:     "end",
		ExitCode: exitCode,
		Duration: duration,
		Status:   status,
		LogID:    logID,
	})
	_ = conn.WriteMessage(websocket.TextMessage, msg)
}

// ==================== 辅助函数 ====================

func getCurrentUserID(c *gin.Context) uint {
	if userID, exists := c.Get("user_id"); exists {
		if uid, ok := userID.(uint); ok {
			return uid
		}
	}
	return 1
}

// getPythonCmd 动态检测系统支持的 Python 命令 (python3 或 python)
func getPythonCmd() string {
	if _, err := exec.LookPath("python3"); err == nil {
		return "python3"
	}
	return "python"
}

// ==================== 定时任务 (Cron Schedule) 管理 ====================

// ListSchedulesReq 查询定时任务请求
type ListSchedulesReq struct {
	Page     int    `form:"page" json:"page"`
	PageSize int    `form:"pageSize" json:"pageSize"`
	ScriptID uint   `form:"scriptId" json:"scriptId"`
	Keyword  string `form:"keyword" json:"keyword"`
	Enabled  *bool  `form:"enabled" json:"enabled"`
}

// ListSchedules 获取定时任务调度列表
// @Summary 获取定时任务列表
// @Tags 脚本库
// @Router /script-store/schedules [get]
func (h *Handler) ListSchedules(c *gin.Context) {
	var req ListSchedulesReq
	_ = c.ShouldBindQuery(&req)

	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 100 {
		req.PageSize = 10
	}
	offset := (req.Page - 1) * req.PageSize

	query := h.db.Model(&model.ScriptSchedule{}).Where("deleted_at IS NULL")
	if req.ScriptID > 0 {
		query = query.Where("script_id = ?", req.ScriptID)
	}
	if req.Keyword != "" {
		query = query.Where("name LIKE ? OR script_name LIKE ? OR cron_expr LIKE ?", "%"+req.Keyword+"%", "%"+req.Keyword+"%", "%"+req.Keyword+"%")
	}
	if req.Enabled != nil {
		query = query.Where("enabled = ?", *req.Enabled)
	}

	var total int64
	query.Count(&total)

	var schedules []model.ScriptSchedule
	query.Order("created_at DESC").Offset(offset).Limit(req.PageSize).Find(&schedules)

	response.Success(c, gin.H{"total": total, "list": schedules})
}

// GetSchedule 获取单个定时任务详情
// @Summary 获取定时任务详情
// @Tags 脚本库
// @Router /script-store/schedules/:id [get]
func (h *Handler) GetSchedule(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	var schedule model.ScriptSchedule
	if err := h.db.Where("id = ? AND deleted_at IS NULL", id).First(&schedule).Error; err != nil {
		response.ErrorCode(c, http.StatusNotFound, "定时任务不存在")
		return
	}

	response.Success(c, schedule)
}

// CreateScheduleReq 创建定时任务请求
type CreateScheduleReq struct {
	ScriptID    uint   `json:"scriptId" binding:"required"`
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
	CronExpr    string `json:"cronExpr" binding:"required"`
	Params      string `json:"params"`
	Enabled     *bool  `json:"enabled"`
}

// CreateSchedule 创建定时任务
// @Summary 创建定时任务
// @Tags 脚本库
// @Router /script-store/schedules [post]
func (h *Handler) CreateSchedule(c *gin.Context) {
	var req CreateScheduleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	var script model.PythonScript
	if err := h.db.Where("id = ? AND deleted_at IS NULL", req.ScriptID).First(&script).Error; err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "关联的脚本不存在")
		return
	}

	// 校验并计算首次下次执行时间
	now := time.Now()
	nextRunAt, err := ParseNextRunTime(req.CronExpr, now)
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的 Cron 表达式: "+err.Error())
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	schedule := model.ScriptSchedule{
		ScriptID:    script.ID,
		ScriptName:  script.Name,
		Name:        req.Name,
		Description: req.Description,
		CronExpr:    strings.TrimSpace(req.CronExpr),
		Params:      req.Params,
		Enabled:     enabled,
		NextRunAt:   &nextRunAt,
		CreatedBy:   getCurrentUserID(c),
	}

	if err := h.db.Create(&schedule).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "创建定时任务失败: "+err.Error())
		return
	}

	response.Success(c, schedule)
}

// UpdateScheduleReq 更新定时任务请求
type UpdateScheduleReq struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	CronExpr    string `json:"cronExpr"`
	Params      string `json:"params"`
	Enabled     *bool  `json:"enabled"`
}

// UpdateSchedule 修改定时任务
// @Summary 更新定时任务
// @Tags 脚本库
// @Router /script-store/schedules/:id [put]
func (h *Handler) UpdateSchedule(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	var schedule model.ScriptSchedule
	if err := h.db.Where("id = ? AND deleted_at IS NULL", id).First(&schedule).Error; err != nil {
		response.ErrorCode(c, http.StatusNotFound, "定时任务不存在")
		return
	}

	var req UpdateScheduleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}

	updates := map[string]interface{}{}
	if req.Name != "" {
		updates["name"] = req.Name
	}
	updates["description"] = req.Description
	updates["params"] = req.Params

	if req.CronExpr != "" && req.CronExpr != schedule.CronExpr {
		now := time.Now()
		nextRunAt, err := ParseNextRunTime(req.CronExpr, now)
		if err != nil {
			response.ErrorCode(c, http.StatusBadRequest, "无效的 Cron 表达式: "+err.Error())
			return
		}
		updates["cron_expr"] = strings.TrimSpace(req.CronExpr)
		updates["next_run_at"] = &nextRunAt
	}

	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
		if *req.Enabled && schedule.NextRunAt == nil {
			nextRunAt, _ := ParseNextRunTime(schedule.CronExpr, time.Now())
			updates["next_run_at"] = &nextRunAt
		}
	}

	if err := h.db.Model(&schedule).Updates(updates).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "更新定时任务失败: "+err.Error())
		return
	}

	h.db.Where("id = ?", id).First(&schedule)
	response.Success(c, schedule)
}

// DeleteSchedule 删除定时任务
// @Summary 删除定时任务
// @Tags 脚本库
// @Router /script-store/schedules/:id [delete]
func (h *Handler) DeleteSchedule(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	now := time.Now()
	if err := h.db.Model(&model.ScriptSchedule{}).Where("id = ?", id).Update("deleted_at", now).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "删除失败: "+err.Error())
		return
	}

	response.Success(c, nil)
}

// ToggleSchedule 启停定时任务
// @Summary 启停定时任务
// @Tags 脚本库
// @Router /script-store/schedules/:id/toggle [post]
func (h *Handler) ToggleSchedule(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	var schedule model.ScriptSchedule
	if err := h.db.Where("id = ? AND deleted_at IS NULL", id).First(&schedule).Error; err != nil {
		response.ErrorCode(c, http.StatusNotFound, "定时任务不存在")
		return
	}

	newEnabled := !schedule.Enabled
	updates := map[string]interface{}{
		"enabled": newEnabled,
	}

	if newEnabled {
		nextRunAt, err := ParseNextRunTime(schedule.CronExpr, time.Now())
		if err == nil {
			updates["next_run_at"] = &nextRunAt
		}
	}

	if err := h.db.Model(&schedule).Updates(updates).Error; err != nil {
		response.ErrorCode(c, http.StatusInternalServerError, "更新状态失败: "+err.Error())
		return
	}

	schedule.Enabled = newEnabled
	response.Success(c, schedule)
}

// TriggerSchedule 手动立即触发一次定时任务
// @Summary 立即触发定时任务
// @Tags 脚本库
// @Router /script-store/schedules/:id/run [post]
func (h *Handler) TriggerSchedule(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的ID")
		return
	}

	var schedule model.ScriptSchedule
	if err := h.db.Where("id = ? AND deleted_at IS NULL", id).First(&schedule).Error; err != nil {
		response.ErrorCode(c, http.StatusNotFound, "定时任务不存在")
		return
	}

	var script model.PythonScript
	if err := h.db.Where("id = ? AND deleted_at IS NULL", schedule.ScriptID).First(&script).Error; err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "关联的脚本不存在")
		return
	}

	var paramValues map[string]string
	if schedule.Params != "" {
		_ = json.Unmarshal([]byte(schedule.Params), &paramValues)
	}
	if paramValues == nil {
		paramValues = make(map[string]string)
	}

	userID := getCurrentUserID(c)

	// 异步执行
	go func(s model.ScriptSchedule, sc model.PythonScript, params map[string]string, uid uint) {
		output, exitCode, duration, artifacts, workDir, runErr := executeScript(&sc, params)

		status := "success"
		if runErr != nil {
			status = "failed"
		}
		if exitCode == -2 {
			status = "timeout"
		}

		log := model.ScriptRunLog{
			ScriptID:        sc.ID,
			ScriptName:      sc.Name + " (手动触发调度)",
			Status:          status,
			Output:          fmt.Sprintf("⚡ [手动即时触发] 计划任务: %s (Cron: %s)\n\n%s", s.Name, s.CronExpr, output),
			ExitCode:        exitCode,
			Duration:        duration,
			Artifacts:       artifacts,
			ArtifactsStatus: "ready",
			WorkDir:         workDir,
			CreatedBy:       uid,
		}
		if err := h.db.Create(&log).Error; err != nil {
			_ = h.db.AutoMigrate(&model.ScriptRunLog{})
			_ = h.db.Create(&log)
		}

		if artifacts != "" && artifacts != "[]" {
			artifactsWithURL := formatArtifactsWithURL(artifacts, log.ID)
			h.db.Model(&log).Update("artifacts", artifactsWithURL)
		}

		now := time.Now()
		h.db.Model(&model.ScriptSchedule{}).Where("id = ?", s.ID).Updates(map[string]interface{}{
			"last_run_at": &now,
			"last_status": status,
			"last_log_id": log.ID,
		})
	}(schedule, script, paramValues, userID)

	response.Success(c, gin.H{"message": "定时任务已成功触发并在后台运行"})
}

// PreviewCronReq 预览 Cron 请求
type PreviewCronReq struct {
	CronExpr string `json:"cronExpr" binding:"required"`
	Count    int    `json:"count"`
}

// PreviewCron 预览 Cron 表达式接下来的执行时间点与中文解释
// @Summary 预览 Cron 执行时间
// @Tags 脚本库
// @Router /script-store/schedules/preview-cron [post]
func (h *Handler) PreviewCron(c *gin.Context) {
	var req PreviewCronReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "请输入 Cron 表达式")
		return
	}

	count := req.Count
	if count <= 0 {
		count = 5
	}

	times, err := GetNextRunTimes(req.CronExpr, time.Now(), count)
	if err != nil {
		response.ErrorCode(c, http.StatusBadRequest, "无效的 Cron 表达式: "+err.Error())
		return
	}

	var formattedTimes []string
	for _, t := range times {
		formattedTimes = append(formattedTimes, t.Format("2006-01-02 15:04:05"))
	}

	response.Success(c, gin.H{
		"explanation": ExplainCron(req.CronExpr),
		"nextTimes":   formattedTimes,
	})
}

// startScheduleRunnerRoutine 启动后台定时任务调度引擎
func startScheduleRunnerRoutine(db *gorm.DB) {
	time.Sleep(5 * time.Second)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		now := time.Now()
		var schedules []model.ScriptSchedule
		if err := db.Where("enabled = ? AND next_run_at IS NOT NULL AND next_run_at <= ? AND deleted_at IS NULL", true, now).Find(&schedules).Error; err != nil || len(schedules) == 0 {
			continue
		}

		for _, sched := range schedules {
			// 立即推算并更新下一次执行时间，防止重复触发
			nextTime, err := ParseNextRunTime(sched.CronExpr, now)
			if err != nil {
				nextTime = now.Add(1 * time.Hour)
			}
			db.Model(&model.ScriptSchedule{}).Where("id = ?", sched.ID).Updates(map[string]interface{}{
				"next_run_at": nextTime,
				"last_status": "running",
			})

			// 异步执行该任务
			go func(s model.ScriptSchedule) {
				var script model.PythonScript
				if err := db.Where("id = ? AND deleted_at IS NULL", s.ScriptID).First(&script).Error; err != nil {
					db.Model(&model.ScriptSchedule{}).Where("id = ?", s.ID).Update("last_status", "failed")
					return
				}

				var paramValues map[string]string
				if s.Params != "" {
					_ = json.Unmarshal([]byte(s.Params), &paramValues)
				}
				if paramValues == nil {
					paramValues = make(map[string]string)
				}

				output, exitCode, duration, artifacts, workDir, runErr := executeScript(&script, paramValues)

				status := "success"
				if runErr != nil {
					status = "failed"
				}
				if exitCode == -2 {
					status = "timeout"
				}

				log := model.ScriptRunLog{
					ScriptID:        script.ID,
					ScriptName:      script.Name + " (定时调度)",
					Status:          status,
					Output:          fmt.Sprintf("⏰ [定时计划触发] 任务名称: %s | Cron: %s\n\n%s", s.Name, s.CronExpr, output),
					ExitCode:        exitCode,
					Duration:        duration,
					Artifacts:       artifacts,
					ArtifactsStatus: "ready",
					WorkDir:         workDir,
					CreatedBy:       s.CreatedBy,
				}
				if err := db.Create(&log).Error; err != nil {
					_ = db.AutoMigrate(&model.ScriptRunLog{})
					_ = db.Create(&log)
				}

				if artifacts != "" && artifacts != "[]" {
					artifactsWithURL := formatArtifactsWithURL(artifacts, log.ID)
					db.Model(&log).Update("artifacts", artifactsWithURL)
				}

				runNow := time.Now()
				db.Model(&model.ScriptSchedule{}).Where("id = ?", s.ID).Updates(map[string]interface{}{
					"last_run_at": &runNow,
					"last_status": status,
					"last_log_id": log.ID,
				})
			}(sched)
		}
	}
}
