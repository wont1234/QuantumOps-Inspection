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
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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

// NewHandler 创建处理器
func NewHandler(db *gorm.DB) *Handler {
	return &Handler{db: db}
}

// wsUpgrader WebSocket 升级器
var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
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

	// 升级为 WebSocket 连接
	conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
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
	h.runScript(conn, &script, paramValues, getCurrentUserID(c))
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
	output, exitCode, duration, runErr := executeScript(&script, paramValues)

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
		ScriptID:   uint(id),
		ScriptName: script.Name,
		Status:     status,
		Output:     output,
		ExitCode:   exitCode,
		Duration:   duration,
		CreatedBy:  userID,
	}
	h.db.Create(&log)

	response.Success(c, gin.H{
		"status":   status,
		"output":   output,
		"exitCode": exitCode,
		"duration": duration,
		"error":    errMsg,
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

	var logs []model.ScriptRunLog
	h.db.Where("script_id = ?", id).Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&logs)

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

// ListAllRunLogs 全局执行历史（跨脚本查询）
// @Summary 全局执行历史
// @Tags 脚本库
// @Router /script-store/logs [get]
func (h *Handler) ListAllRunLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "15"))
	keyword := c.Query("keyword")
	status := c.Query("status")

	if page <= 0 { page = 1 }
	if pageSize <= 0 || pageSize > 100 { pageSize = 15 }
	offset := (page - 1) * pageSize

	query := h.db.Model(&model.ScriptRunLog{})
	if keyword != "" {
		query = query.Where("script_name LIKE ?", "%"+keyword+"%")
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}

	var total int64
	query.Count(&total)

	var logs []model.ScriptRunLog
	query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&logs)

	response.Success(c, gin.H{"total": total, "list": logs})
}

// ==================== 核心执行引擎 ====================

// runScript 通过 WebSocket 流式执行脚本
func (h *Handler) runScript(conn *websocket.Conn, script *model.PythonScript, paramValues map[string]string, userID uint) {
	startTime := time.Now()

	// 注入参数到脚本内容
	content := injectParams(script.Content, paramValues)

	// 创建临时文件
	tmpFile, err := os.CreateTemp(os.TempDir(), fmt.Sprintf("opshub_script_%d_*.py", script.ID))
	if err != nil {
		sendWSMsg(conn, "error", "创建临时文件失败: "+err.Error())
		return
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.WriteString(content); err != nil {
		tmpFile.Close()
		sendWSMsg(conn, "error", "写入脚本失败: "+err.Error())
		return
	}
	tmpFile.Close()

	// 设置执行超时
	timeout := time.Duration(script.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// 构造命令
	cmd := exec.CommandContext(ctx, getPythonCmd(), tmpPath)
	cmd.Dir = filepath.Dir(tmpPath)

	// 获取 stdout / stderr 管道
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

	// 发送开始信号
	sendWSMsg(conn, "start", fmt.Sprintf("🚀 开始执行脚本: %s\n", script.Name))

	if err := cmd.Start(); err != nil {
		sendWSMsg(conn, "error", "启动脚本失败: "+err.Error())
		return
	}

	// 收集全部输出（用于存库）
	var fullOutput strings.Builder

	// 实时推送 stdout
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := scanner.Text() + "\n"
			fullOutput.WriteString(line)
			sendWSMsg(conn, "stdout", line)
		}
	}()

	// 实时推送 stderr
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := scanner.Text() + "\n"
			fullOutput.WriteString("[stderr] " + line)
			sendWSMsg(conn, "stderr", line)
		}
	}()

	// 等待执行完成
	waitErr := cmd.Wait()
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

	// 存执行记录
	log := model.ScriptRunLog{
		ScriptID:   script.ID,
		ScriptName: script.Name,
		Status:     status,
		Output:     fullOutput.String(),
		ExitCode:   exitCode,
		Duration:   duration,
		CreatedBy:  userID,
	}
	h.db.Create(&log)

	// 发送结束帧
	sendWSEnd(conn, exitCode, duration, status)
}

// executeScript 同步执行脚本（用于 HTTP 接口）
func executeScript(script *model.PythonScript, paramValues map[string]string) (output string, exitCode int, duration int64, runErr error) {
	startTime := time.Now()
	content := injectParams(script.Content, paramValues)

	tmpFile, err := os.CreateTemp(os.TempDir(), fmt.Sprintf("opshub_script_%d_*.py", script.ID))
	if err != nil {
		return "", -1, 0, err
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.WriteString(content); err != nil {
		tmpFile.Close()
		return "", -1, 0, err
	}
	tmpFile.Close()

	timeout := time.Duration(script.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, getPythonCmd(), tmpPath)
	out, err := cmd.CombinedOutput()
	duration = time.Since(startTime).Milliseconds()

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return string(out), -2, duration, fmt.Errorf("执行超时")
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return string(out), exitErr.ExitCode(), duration, err
		}
		return string(out), -1, duration, err
	}

	return string(out), 0, duration, nil
}

// injectParams 将参数注入到脚本头部（以变量赋值的形式）
func injectParams(content string, params map[string]string) string {
	if len(params) == 0 {
		return content
	}
	var sb strings.Builder
	sb.WriteString("# --- 参数注入（由平台自动生成）---\n")
	for k, v := range params {
		// 简单字符串注入，单引号转义
		escaped := strings.ReplaceAll(v, "'", "\\'")
		sb.WriteString(fmt.Sprintf("%s = '%s'\n", k, escaped))
	}
	sb.WriteString("# --- 参数注入结束 ---\n\n")
	sb.WriteString(content)
	return sb.String()
}

// ==================== WebSocket 消息 ====================

type wsMsg struct {
	Type    string `json:"type"`   // start / stdout / stderr / error / done / end
	Content string `json:"content"`
}

type wsEndMsg struct {
	Type     string `json:"type"`
	ExitCode int    `json:"exitCode"`
	Duration int64  `json:"duration"`
	Status   string `json:"status"`
}

func sendWSMsg(conn *websocket.Conn, msgType, content string) {
	msg, _ := json.Marshal(wsMsg{Type: msgType, Content: content})
	_ = conn.WriteMessage(websocket.TextMessage, msg)
}

func sendWSEnd(conn *websocket.Conn, exitCode int, duration int64, status string) {
	msg, _ := json.Marshal(wsEndMsg{
		Type:     "end",
		ExitCode: exitCode,
		Duration: duration,
		Status:   status,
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
