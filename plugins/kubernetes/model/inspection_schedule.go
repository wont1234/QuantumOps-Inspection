package model

import "time"

// ClusterInspectionSchedule 持久化的多集群定时巡检计划。
type ClusterInspectionSchedule struct {
	ID         uint64     `gorm:"primaryKey" json:"id"`
	Name       string     `gorm:"type:varchar(100);not null" json:"name"`
	ClusterIDs string     `gorm:"type:json;not null" json:"-"`
	Options    string     `gorm:"type:json;not null" json:"-"`
	CronExpr   string     `gorm:"type:varchar(100);not null" json:"cronExpr"`
	Timezone   string     `gorm:"type:varchar(64);not null;default:Asia/Shanghai" json:"timezone"`
	Enabled    bool       `gorm:"not null;default:true;index:idx_inspection_schedule_due,priority:1" json:"enabled"`
	CreatedBy  uint64     `gorm:"not null;index" json:"createdBy"`
	LastRunAt  *time.Time `gorm:"type:datetime" json:"lastRunAt,omitempty"`
	NextRunAt  *time.Time `gorm:"type:datetime;index:idx_inspection_schedule_due,priority:2" json:"nextRunAt,omitempty"`
	LastStatus string     `gorm:"type:varchar(30)" json:"lastStatus"`
	LastError  string     `gorm:"type:varchar(1000)" json:"lastError"`
	CreatedAt  time.Time  `gorm:"type:datetime" json:"createdAt"`
	UpdatedAt  time.Time  `gorm:"type:datetime" json:"updatedAt"`
}

func (ClusterInspectionSchedule) TableName() string {
	return "k8s_cluster_inspection_schedules"
}

// InspectionScheduleView 将数据库JSON字段转换为API数组和对象。
type InspectionScheduleView struct {
	ID         uint64            `json:"id"`
	Name       string            `json:"name"`
	ClusterIDs []uint64          `json:"clusterIds"`
	Options    InspectionOptions `json:"options"`
	CronExpr   string            `json:"cronExpr"`
	Timezone   string            `json:"timezone"`
	Enabled    bool              `json:"enabled"`
	CreatedBy  uint64            `json:"createdBy"`
	LastRunAt  *time.Time        `json:"lastRunAt,omitempty"`
	NextRunAt  *time.Time        `json:"nextRunAt,omitempty"`
	LastStatus string            `json:"lastStatus"`
	LastError  string            `json:"lastError"`
	CreatedAt  time.Time         `json:"createdAt"`
	UpdatedAt  time.Time         `json:"updatedAt"`
}

// InspectionScheduleRequest 创建和更新定时巡检计划。
type InspectionScheduleRequest struct {
	Name       string            `json:"name" binding:"required"`
	ClusterIDs []uint64          `json:"clusterIds" binding:"required"`
	Options    InspectionOptions `json:"options"`
	CronExpr   string            `json:"cronExpr" binding:"required"`
	Timezone   string            `json:"timezone"`
	Enabled    bool              `json:"enabled"`
}
