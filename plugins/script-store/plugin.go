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

package scriptstore

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/ydcloud-dy/opshub/internal/plugin"
	"github.com/ydcloud-dy/opshub/plugins/script-store/model"
	"github.com/ydcloud-dy/opshub/plugins/script-store/server"
)

// Plugin 脚本库插件
type Plugin struct {
	db *gorm.DB
}

// New 创建插件实例
func New() *Plugin {
	return &Plugin{}
}

// Name 插件名称
func (p *Plugin) Name() string {
	return "script-store"
}

// Description 插件描述
func (p *Plugin) Description() string {
	return "Python脚本库 - 支持上传/编写Python脚本并在页面直接执行"
}

// Version 插件版本
func (p *Plugin) Version() string {
	return "1.0.0"
}

// Author 插件作者
func (p *Plugin) Author() string {
	return "J"
}

// Enable 启用插件（自动建表与表结构字段同步）
func (p *Plugin) Enable(db *gorm.DB) error {
	p.db = db
	return db.AutoMigrate(
		&model.PythonScript{},
		&model.ScriptRunLog{},
		&model.ScriptSchedule{},
	)
}

// Disable 禁用插件
func (p *Plugin) Disable(db *gorm.DB) error {
	return nil
}

// RegisterRoutes 注册路由
func (p *Plugin) RegisterRoutes(router *gin.RouterGroup, db *gorm.DB) {
	server.RegisterRoutes(router, db)
}

// GetMenus 返回菜单配置
func (p *Plugin) GetMenus() []plugin.MenuConfig {
	return []plugin.MenuConfig{
		{
			Name:       "脚本库",
			Path:       "/script-store",
			Icon:       "Cpu",
			Sort:       95,
			ParentPath: "",
		},
		{
			Name:       "脚本管理",
			Path:       "/script-store/scripts",
			Icon:       "Document",
			Sort:       1,
			ParentPath: "/script-store",
		},
		{
			Name:       "定时调度",
			Path:       "/script-store/schedules",
			Icon:       "Timer",
			Sort:       2,
			ParentPath: "/script-store",
		},
		{
			Name:       "执行历史",
			Path:       "/script-store/history",
			Icon:       "Notebook",
			Sort:       3,
			ParentPath: "/script-store",
		},
	}
}
