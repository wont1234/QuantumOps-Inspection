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

// PythonScript Python脚本模型
type PythonScript struct {
	ID          uint       `json:"id" gorm:"primaryKey"`
	Name        string     `json:"name" gorm:"size:255;not null" binding:"required"`
	Description string     `json:"description" gorm:"type:text"`
	Category    string     `json:"category" gorm:"size:50;not null;index" binding:"required"` // inspection / ops / custom
	Content     string     `json:"content" gorm:"type:longtext;not null" binding:"required"`
	Parameters  string     `json:"parameters,omitempty" gorm:"type:text"`                    // JSON字符串: [{name, label, default, required}]
	Status      string     `json:"status" gorm:"size:20;default:'draft';index"`              // draft / published
	Version     string     `json:"version" gorm:"size:20;default:'1.0.0'"`
	Sort        int        `json:"sort" gorm:"default:0"`
	Timeout     int        `json:"timeout" gorm:"default:60"`  // 执行超时秒数
	CreatedBy   uint       `json:"createdBy" gorm:"not null"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	DeletedAt   *time.Time `json:"deletedAt,omitempty" gorm:"index"`
}

func (PythonScript) TableName() string {
	return "python_scripts"
}

// ScriptParameter 脚本参数定义（前端用于渲染表单）
type ScriptParameter struct {
	Name     string `json:"name"`     // 参数名（变量名）
	Label    string `json:"label"`    // 显示标签
	Type     string `json:"type"`     // 参数类型: string / password / number / boolean / file / select
	Default  string `json:"default"`  // 默认值
	Required bool   `json:"required"` // 是否必填
}

