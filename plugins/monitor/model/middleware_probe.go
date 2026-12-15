package model

import "time"

// MiddlewareTarget 保存的中间件连通性测试目标。
type MiddlewareTarget struct {
	ID            uint       `gorm:"primarykey" json:"id"`
	Name          string     `gorm:"type:varchar(120);not null" json:"name"`
	Type          string     `gorm:"type:varchar(30);not null;index" json:"type"`
	Addrs         string     `gorm:"type:text;not null" json:"addrs"`
	Username      string     `gorm:"type:varchar(120)" json:"username"`
	Password      string     `gorm:"type:text" json:"password"`
	Secret        string     `gorm:"type:text" json:"secret"`
	TLS           bool       `gorm:"type:tinyint(1);not null;default:0" json:"tls"`
	TLSInsecure   bool       `gorm:"type:tinyint(1);not null;default:0" json:"tlsInsecure"`
	TimeoutSecond int        `gorm:"type:int;not null;default:8" json:"timeoutSeconds"`
	Params        string     `gorm:"type:text" json:"params"`
	AddrMap       string     `gorm:"type:text" json:"addrMap"`
	AllowWrite    bool       `gorm:"type:tinyint(1);not null;default:0" json:"allowWrite"`
	TestKeyPrefix string     `gorm:"type:varchar(120)" json:"testKeyPrefix"`
	Source        string     `gorm:"type:varchar(20);not null;default:'manual'" json:"source"`
	ClusterID     uint       `gorm:"index;default:0" json:"clusterId"`
	Namespace     string     `gorm:"type:varchar(120)" json:"namespace"`
	InstanceName  string     `gorm:"type:varchar(120)" json:"instanceName"`
	LastResult    string     `gorm:"type:varchar(20)" json:"lastResult"`
	LastTestAt    *time.Time `gorm:"type:datetime" json:"lastTestAt"`
	LastError     string     `gorm:"type:text" json:"lastError"`
	Description   string     `gorm:"type:varchar(500)" json:"description"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	ProbeRevision string     `gorm:"-" json:"probeRevision,omitempty"`
}

// TableName 表名
func (MiddlewareTarget) TableName() string {
	return "monitor_mw_targets"
}

// MiddlewareTestHistory 中间件连通性测试历史。
type MiddlewareTestHistory struct {
	ID            uint      `gorm:"primarykey" json:"id"`
	TargetID      uint      `gorm:"index;default:0" json:"targetId"`
	TargetName    string    `gorm:"type:varchar(120)" json:"targetName"`
	Type          string    `gorm:"type:varchar(30);not null;index" json:"type"`
	Endpoint      string    `gorm:"type:text" json:"endpoint"`
	Success       bool      `gorm:"type:tinyint(1);not null;default:0;index" json:"success"`
	RootCode      string    `gorm:"type:varchar(60)" json:"rootCode"`
	RootCause     string    `gorm:"type:text" json:"rootCause"`
	FailedStage   string    `gorm:"type:varchar(60)" json:"failedStage"`
	StageCount    int       `gorm:"type:int;not null;default:0" json:"stageCount"`
	DurationMS    int64     `gorm:"type:bigint;not null;default:0" json:"durationMs"`
	Stages        string    `gorm:"type:text" json:"stages"`
	CleanupStatus string    `gorm:"type:varchar(20)" json:"cleanupStatus"`
	Operator      string    `gorm:"type:varchar(80)" json:"operator"`
	CheckedAt     time.Time `gorm:"type:datetime;index" json:"checkedAt"`
}

// TableName 表名
func (MiddlewareTestHistory) TableName() string {
	return "monitor_mw_test_histories"
}
