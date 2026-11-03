package model

// MiddlewareInstance 一个中间件 Operator CR 实例的巡检视图
type MiddlewareInstance struct {
	Type       string   `json:"type"` // mysql/redis/postgresql/...
	Name       string   `json:"name"`
	Namespace  string   `json:"namespace"`
	Kind       string   `json:"kind"`       // 实际命中的 CR Kind
	Phase      string   `json:"phase"`      // status.phase/health/state 原值
	Conditions string   `json:"conditions"` // 关键 condition 摘要
	Status     string   `json:"status"`
	Issues     []string `json:"issues,omitempty"`
}

// MiddlewareResult 中间件集群巡检结果（Operator CRD 只读探测）
type MiddlewareResult struct {
	Instances []MiddlewareInstance `json:"instances"`
	Items     []CheckItem          `json:"items"`
}
