package alertrelay

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"math"
	"net/http"
)

type VolumeRule struct {
	Warn           int     `json:"warn"`
	Severe         int     `json:"severe"`
	Urgent         int     `json:"urgent"`
	Floor          int     `json:"floor"`
	Free           float64 `json:"free"`
	CriticalFree   float64 `json:"criticalFree"`
	Hours          int     `json:"hours"`
	CriticalHours  int     `json:"criticalHours"`
	Delay          int     `json:"delay"`
	FreeDelay      int     `json:"freeDelay"`
	TrendDelay     int     `json:"trendDelay"`
	Repeat         int     `json:"repeat"`
	CriticalRepeat int     `json:"criticalRepeat"`
}
type VolumePolicy struct {
	Database   VolumeRule `json:"database"`
	Middleware VolumeRule `json:"middleware"`
	Platform   VolumeRule `json:"platform"`
	Version    uint64     `json:"version"`
}

func DefaultVolumePolicy() VolumePolicy {
	base := VolumeRule{Warn: 85, Severe: 90, Urgent: 95, Floor: 85, Free: 1, CriticalFree: 0.5, Hours: 24, CriticalHours: 6, Delay: 10, FreeDelay: 10, TrendDelay: 5, Repeat: 12, CriticalRepeat: 2}
	db := base
	db.Warn, db.Severe, db.Urgent = 80, 85, 90
	db.Floor, db.Free, db.CriticalFree = 75, 2, 1
	db.Hours, db.CriticalHours, db.Delay = 48, 12, 15
	platform := base
	platform.TrendDelay = 20
	return VolumePolicy{Database: db, Middleware: base, Platform: platform}
}

func (p VolumePolicy) For(engine string) (string, VolumeRule) {
	switch engine {
	case "Kingbase", "Postgres", "PostgreSQL", "MySQL", "MongoDB":
		return "数据库", p.Database
	case "Prometheus", "Grafana", "Harbor", "GitLab", "Jenkins", "Nexus", "MinIO":
		return "基础组件", p.Platform
	default:
		return "中间件", p.Middleware
	}
}

func (r VolumeRule) Valid() bool {
	if !(r.Warn >= 1 && r.Warn < r.Severe && r.Severe < r.Urgent && r.Urgent <= 100 && r.Floor >= 1 && r.Floor <= 100) {
		return false
	}
	if !(r.CriticalFree >= 0.01 && r.CriticalFree < r.Free && r.Free <= 10240 && math.Round(r.Free*100)/100 == r.Free && math.Round(r.CriticalFree*100)/100 == r.CriticalFree) {
		return false
	}
	if r.CriticalHours < 1 || r.Hours <= r.CriticalHours || r.Hours > 72 || r.CriticalRepeat < 1 || r.CriticalRepeat > r.Repeat || r.Repeat > 168 {
		return false
	}
	for _, n := range []int{r.Delay, r.FreeDelay, r.TrendDelay} {
		if n < 5 || n > 120 || n%5 != 0 {
			return false
		}
	}
	return true
}
func (p VolumePolicy) Valid() bool {
	return p.Database.Valid() && p.Middleware.Valid() && p.Platform.Valid()
}

func policyOf(c RelayConfig) (VolumePolicy, error) {
	p := DefaultVolumePolicy()
	if c.PolicyText != "" {
		p = VolumePolicy{}
		if json.Unmarshal([]byte(c.PolicyText), &p) != nil || !p.Valid() {
			return p, errors.New("容量策略无效")
		}
	}
	p.Version = c.PolicyVersion
	return p, nil
}
func LoadVolumePolicy(ctx context.Context, db *gorm.DB) (VolumePolicy, error) {
	var cfg RelayConfig
	if err := db.WithContext(ctx).Select("policy_text", "policy_version").First(&cfg, 1).Error; err != nil {
		return VolumePolicy{}, err
	}
	return policyOf(cfg)
}

func (a api) volumePolicy(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if c.Request.Method == http.MethodGet {
		p, err := LoadVolumePolicy(c.Request.Context(), a.db)
		if err != nil {
			fail(c, 500, "读取容量策略失败")
			return
		}
		c.JSON(200, gin.H{"code": 200, "data": gin.H{"policy": p, "defaults": DefaultVolumePolicy()}})
		return
	}
	var p VolumePolicy
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	if c.ShouldBindJSON(&p) != nil || !p.Valid() {
		fail(c, 400, "请检查各类阈值范围、顺序及确认时间")
		return
	}
	stale := errors.New("策略已变更，请重新打开")
	err := a.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var cfg RelayConfig
		if err := locked(tx, &cfg); err != nil {
			return err
		}
		if cfg.PolicyVersion != p.Version {
			return stale
		}
		if prev, err := policyOf(cfg); err == nil && prev == p {
			return nil
		}
		p.Version++
		data, err := json.Marshal(p)
		if err != nil {
			return err
		}
		return tx.Model(&cfg).Updates(map[string]any{"policy_text": string(data), "policy_version": p.Version}).Error
	})
	if errors.Is(err, stale) {
		fail(c, 409, stale.Error())
		return
	}
	if err != nil {
		fail(c, 500, "保存容量策略失败")
		return
	}
	c.JSON(200, gin.H{"code": 200, "data": p})
}
