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

package model

import (
	"time"
)

// InspectionSchedule 巡检调度配置
type InspectionSchedule struct {
	ID              uint       `gorm:"primarykey" json:"id"`
	Name            string     `gorm:"type:varchar(100);not null" json:"name"`                 // 调度名称
	Description     string     `gorm:"type:varchar(500)" json:"description"`                   // 描述
	Enabled         bool       `gorm:"type:tinyint(1);default:1;index:idx_enabled_next_run,priority:1" json:"enabled"` // 是否启用
	ScheduleType    string     `gorm:"type:varchar(20);not null" json:"scheduleType"`          // 调度类型: quick(5分钟)/hourly(1小时)/daily(每天)
	CronExpression  string     `gorm:"type:varchar(50)" json:"cronExpression"`                 // Cron表达式（可选，覆盖默认）
	ClusterIDs      string     `gorm:"type:text" json:"clusterIds"`                            // 集群ID列表(JSON数组)
	HostIDs         string     `gorm:"type:text" json:"hostIds"`                               // 主机ID列表(JSON数组)
	CheckItems      string     `gorm:"type:text" json:"checkItems"`                            // 检查项配置(JSON)
	NoticeObjectIDs string     `gorm:"type:text" json:"noticeObjectIds"`                       // 通知对象ID列表(JSON数组)
	LastRunTime     *time.Time `gorm:"type:datetime" json:"lastRunTime"`                      // 上次执行时间
	NextRunTime     *time.Time `gorm:"type:datetime;index:idx_enabled_next_run,priority:2" json:"nextRunTime"` // 下次执行时间
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// TableName 指定表名
func (InspectionSchedule) TableName() string {
	return "inspection_schedules"
}

// InspectionReport 巡检报告
type InspectionReport struct {
	ID              uint       `gorm:"primarykey" json:"id"`
	ScheduleID      *uint      `gorm:"index" json:"scheduleId"`                                // 关联的调度ID（可为空，表示手动触发）
	ScheduleType    string     `gorm:"type:varchar(20);index" json:"scheduleType"`             // 调度类型
	ClusterIDs      string     `gorm:"type:text" json:"clusterIds"`                            // 集群ID列表
	HostIDs         string     `gorm:"type:text" json:"hostIds"`                               // 主机ID列表
	Status          string     `gorm:"type:varchar(20);not null;index" json:"status"`          // 状态: running/completed/failed
	Score           int        `gorm:"type:int" json:"score"`                                  // 健康评分(0-100)
	TotalChecks     int        `gorm:"type:int" json:"totalChecks"`                            // 检查项总数
	PassedChecks    int        `gorm:"type:int" json:"passedChecks"`                           // 通过项数
	WarningChecks   int        `gorm:"type:int" json:"warningChecks"`                          // 警告项数
	FailedChecks    int        `gorm:"type:int" json:"failedChecks"`                           // 失败项数
	Duration        int        `gorm:"type:int" json:"duration"`                               // 执行耗时(秒)
	ReportData      string     `gorm:"type:longtext" json:"reportData"`                        // 报告JSON数据
	StartTime       time.Time  `gorm:"type:datetime;index" json:"startTime"`                   // 开始时间
	EndTime         *time.Time `gorm:"type:datetime" json:"endTime"`                          // 结束时间
	CreatedAt       time.Time  `gorm:"index" json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// TableName 指定表名
func (InspectionReport) TableName() string {
	return "inspection_reports"
}

// InspectionCheckItem 巡检检查项配置
type InspectionCheckItem struct {
	Category    string `json:"category"`    // 类别: cluster/node/service/host
	Name        string `json:"name"`        // 检查项名称
	Enabled     bool   `json:"enabled"`     // 是否启用
	Threshold   string `json:"threshold"`   // 阈值配置(JSON)
	Severity    string `json:"severity"`    // 严重级别: info/warning/critical
	Description string `json:"description"` // 描述
}

// InspectionScheduleStatus 调度状态常量
const (
	ScheduleTypeQuick  = "quick"  // 1小时快速检查
	ScheduleTypeHourly = "hourly" // 6小时深度检查
	ScheduleTypeDaily  = "daily"  // 每天日报
)

// InspectionReportStatus 报告状态常量
const (
	InspectionReportRunning   = "running"
	InspectionReportCompleted = "completed"
	InspectionReportFailed    = "failed"
)

// DefaultQuickCheckItems 默认快速检查项（1小时）
var DefaultQuickCheckItems = []InspectionCheckItem{
	{Category: "cluster", Name: "node_status", Enabled: true, Severity: "critical", Description: "节点状态检查"},
	{Category: "cluster", Name: "pod_status", Enabled: true, Severity: "warning", Description: "Pod异常状态检查"},
	{Category: "cluster", Name: "component_status", Enabled: true, Severity: "critical", Description: "核心组件状态检查"},
	{Category: "service", Name: "probe_connectivity", Enabled: true, Severity: "critical", Description: "关键服务连通性检查"},
}

// DefaultHourlyCheckItems 默认深度检查项（6小时）
var DefaultHourlyCheckItems = []InspectionCheckItem{
	{Category: "cluster", Name: "node_status", Enabled: true, Severity: "critical", Description: "节点状态检查"},
	{Category: "cluster", Name: "pod_status", Enabled: true, Severity: "warning", Description: "Pod异常状态检查"},
	{Category: "cluster", Name: "component_status", Enabled: true, Severity: "critical", Description: "核心组件状态检查"},
	{Category: "cluster", Name: "resource_usage", Enabled: true, Severity: "warning", Description: "资源使用率检查"},
	{Category: "cluster", Name: "disk_usage", Enabled: true, Severity: "warning", Description: "磁盘使用率检查"},
	{Category: "cluster", Name: "certificate_expiry", Enabled: true, Severity: "warning", Description: "证书过期检查"},
	{Category: "service", Name: "probe_connectivity", Enabled: true, Severity: "critical", Description: "关键服务连通性检查"},
	{Category: "service", Name: "error_rate", Enabled: true, Severity: "warning", Description: "错误率检查"},
}

// DefaultDailyCheckItems 默认日报检查项（每天）
var DefaultDailyCheckItems = []InspectionCheckItem{
	{Category: "cluster", Name: "node_status", Enabled: true, Severity: "critical", Description: "节点状态检查"},
	{Category: "cluster", Name: "pod_status", Enabled: true, Severity: "warning", Description: "Pod异常状态检查"},
	{Category: "cluster", Name: "component_status", Enabled: true, Severity: "critical", Description: "核心组件状态检查"},
	{Category: "cluster", Name: "resource_usage", Enabled: true, Severity: "warning", Description: "资源使用率检查"},
	{Category: "cluster", Name: "disk_usage", Enabled: true, Severity: "warning", Description: "磁盘使用率检查"},
	{Category: "cluster", Name: "certificate_expiry", Enabled: true, Severity: "warning", Description: "证书过期检查"},
	{Category: "cluster", Name: "capacity_trend", Enabled: true, Severity: "info", Description: "容量趋势分析"},
	{Category: "cluster", Name: "security_audit", Enabled: true, Severity: "info", Description: "安全审计"},
	{Category: "service", Name: "probe_connectivity", Enabled: true, Severity: "critical", Description: "关键服务连通性检查"},
	{Category: "service", Name: "error_rate", Enabled: true, Severity: "warning", Description: "错误率检查"},
	{Category: "service", Name: "response_time", Enabled: true, Severity: "warning", Description: "响应时间检查"},
}
