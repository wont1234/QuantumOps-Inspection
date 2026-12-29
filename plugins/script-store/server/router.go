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
	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/plugins/script-store/model"
	"gorm.io/gorm"
)

// RegisterRoutes 注册路由
func RegisterRoutes(router *gin.RouterGroup, db *gorm.DB) {
	h := NewHandler(db)

	g := router.Group("/script-store")
	{
		// 脚本 CRUD
		g.GET("/scripts", h.ListScripts)
		g.GET("/scripts/:id", h.GetScript)
		g.POST("/scripts", h.CreateScript)
		g.PUT("/scripts/:id", h.UpdateScript)
		g.DELETE("/scripts/:id", h.DeleteScript)

		// 上传 .py 文件（返回文件内容，不直接保存脚本）
		g.POST("/scripts/upload", h.UploadScript)

		// 上传输入数据文件/表格（Excel/CSV/JSON等）
		g.POST("/upload-input", h.UploadInputFile)
		g.POST("/scripts/:id/master-key", h.masterKey)

		// 发布 / 撤销发布
		g.POST("/scripts/:id/publish", h.PublishScript)
		g.POST("/scripts/:id/unpublish", h.UnpublishScript)

		// 执行
		g.POST("/scripts/:id/run", h.RunScriptOnce) // HTTP同步执行（短脚本）
		g.GET("/scripts/:id/run/ws", h.RunScriptWS) // WebSocket实时执行（推荐）

		// 产物文件下载与预览
		g.GET("/logs/:logId/artifacts/:filename", h.DownloadArtifact)
		g.GET("/logs/:logId/artifacts/:filename/preview", h.PreviewArtifact)
		g.GET("/logs/:logId/artifacts-zip", h.DownloadAllArtifactsZip)

		// 执行历史（按脚本）
		g.GET("/scripts/:id/logs", h.ListRunLogs)
		g.GET("/logs/:logId", h.GetRunLog)

		// 全局执行历史与批量管理
		g.GET("/logs", h.ListAllRunLogs)
		g.POST("/logs/batch-delete", h.BatchDeleteRunLogs)
		g.POST("/logs/:logId/pin", h.TogglePinRunLog)

		// 产物存储统计与清理
		g.GET("/storage/stats", h.GetStorageStats)
		g.POST("/storage/clean", h.CleanStorage)

		// 定时任务 (Cron Schedule)
		g.GET("/schedules", h.ListSchedules)
		g.POST("/schedules", h.CreateSchedule)
		g.GET("/schedules/:id", h.GetSchedule)
		g.PUT("/schedules/:id", h.UpdateSchedule)
		g.DELETE("/schedules/:id", h.DeleteSchedule)
		g.POST("/schedules/:id/toggle", h.ToggleSchedule)
		g.POST("/schedules/:id/run", h.TriggerSchedule)
		g.POST("/schedules/preview-cron", h.PreviewCron)
	}
}

// AutoMigrate 自动迁移数据库表
func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&model.PythonScript{},
		&model.ScriptRunLog{},
		&model.ScriptSchedule{},
	)
}
