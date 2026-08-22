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

// ScriptRunLog 脚本执行日志
type ScriptRunLog struct {
	ID        uint       `json:"id" gorm:"primaryKey"`
	ScriptID  uint       `json:"scriptId" gorm:"index;not null"`
	ScriptName string    `json:"scriptName" gorm:"size:255"`
	Status    string     `json:"status" gorm:"size:20;default:'running';index"` // running / success / failed / timeout
	Output    string     `json:"output" gorm:"type:longtext"`
	ExitCode  int        `json:"exitCode" gorm:"default:-1"`
	Duration  int64      `json:"duration"` // 执行耗时 ms
	Artifacts string     `json:"artifacts" gorm:"type:text"` // JSON 产物文件列表
	ArtifactsStatus string `json:"artifactsStatus" gorm:"size:20;default:'ready';index"` // ready / cleaned
	IsPinned  bool       `json:"isPinned" gorm:"default:false;index"` // 关键报表锁定保护（豁免自动清理）
	WorkDir   string     `json:"workDir" gorm:"size:500"`    // 实际执行工作区路径
	CreatedBy uint       `json:"createdBy"`
	CreatedAt time.Time  `json:"createdAt"`
}

func (ScriptRunLog) TableName() string {
	return "python_script_run_logs"
}
