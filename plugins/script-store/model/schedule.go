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

import "time"

// ScriptSchedule 定时调度任务模型
type ScriptSchedule struct {
	ID          uint       `json:"id" gorm:"primaryKey"`
	ScriptID    uint       `json:"scriptId" gorm:"not null;index"`
	ScriptName  string     `json:"scriptName" gorm:"size:255;not null"`
	Name        string     `json:"name" gorm:"size:255;not null"`             // 任务名称，如"每日巡检 06:30"
	Description string     `json:"description" gorm:"type:text"`              // 任务描述
	CronExpr    string     `json:"cronExpr" gorm:"size:100;not null"`         // Cron 表达式，如 "30 6 * * *"
	Params      string     `json:"params,omitempty" gorm:"type:text"`         // 预设参数JSON: {"level": "full"}
	Enabled     bool       `json:"enabled" gorm:"default:true;index"`         // 是否启用
	LastRunAt   *time.Time `json:"lastRunAt,omitempty"`                       // 上次执行时间
	NextRunAt   *time.Time `json:"nextRunAt,omitempty" gorm:"index"`         // 下次执行时间
	LastStatus  string     `json:"lastStatus,omitempty" gorm:"size:20"`       // 上次执行状态: success / failed / timeout / running
	LastLogID   uint       `json:"lastLogId,omitempty"`                       // 上次关联的执行日志ID
	CreatedBy   uint       `json:"createdBy" gorm:"not null"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	DeletedAt   *time.Time `json:"deletedAt,omitempty" gorm:"index"`
}

func (ScriptSchedule) TableName() string {
	return "python_script_schedules"
}
