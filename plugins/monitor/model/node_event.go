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

import (
	"time"
)

// NodeOfflineEvent 节点状态变更/离线事件历史模型
type NodeOfflineEvent struct {
	NodeKey         string     `gorm:"size:180;index" json:"-"`
	ID              uint       `gorm:"primarykey" json:"id"`
	DataSourceID    uint       `gorm:"index;default:0" json:"dataSourceId"`
	Cluster         string     `gorm:"type:varchar(120);not null;index" json:"cluster"`
	NodeIP          string     `gorm:"type:varchar(64);not null;index" json:"nodeIP"`
	Instance        string     `gorm:"type:varchar(200)" json:"instance"`
	Job             string     `gorm:"type:varchar(100)" json:"job"`
	EventType       string     `gorm:"type:varchar(20);not null;index" json:"eventType"` // "offline" 或 "recovered"
	Reason          string     `gorm:"type:varchar(120);not null" json:"reason"`         // 离线原因：KubeletLost / DiskPressure / MemoryPressure / PIDPressure / NetworkUnavailable / Unknown
	ReasonDetail    string     `gorm:"type:text" json:"reasonDetail"`                    // 详细原因/指标上下文
	StartedAt       time.Time  `gorm:"type:datetime;not null;index" json:"startedAt"`    // 状态开始时间
	EndedAt         *time.Time `gorm:"type:datetime" json:"endedAt"`                     // 状态结束时间（恢复后填充）
	DurationSeconds int64      `gorm:"type:bigint;default:0" json:"durationSeconds"`     // 持续秒数
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// TableName 指定表名
func (NodeOfflineEvent) TableName() string {
	return "monitor_node_offline_events"
}
