package alertrelay

import (
	"github.com/ydcloud-dy/opshub/pkg/relaywire"
	"gorm.io/gorm"
	"strings"
)

const groupPrefix = "group:"

func isGroup(scope string) bool { return strings.HasPrefix(scope, groupPrefix) }

func routed(c RelayConfig, scope, kind string) bool {
	if !allowed(c, kind) {
		return false
	}
	if !isGroup(scope) {
		return kind == "test" || c.Mode != "group"
	}
	if c.GroupID == "" || c.GroupRef == "" {
		return false
	}
	if kind == "test" {
		return true
	}
	if !c.GroupTested || (c.Mode != "both" && c.Mode != "group") {
		return false
	}
	switch kind {
	case "PVC":
		return c.GroupPVC == 2 || c.GroupPVC == 3
	case "Node", "采集":
		return c.GroupNode
	case "CPU/内存":
		return c.GroupResources
	}
	return false
}
func deliverable(c RelayConfig, i RelayIncident) bool {
	if !routed(c, i.Scope, i.Kind) || i.Kind == "PVC" && i.PolicyVersion != c.PolicyVersion {
		return false
	}
	// 旧程序忽略 GroupID，禁止其领取群消息。恢复仅由有成功投递记录的事件产生。
	return !isGroup(i.Scope) || c.GroupCapable && (i.Kind != "PVC" || i.Level == 0 || i.Level >= c.GroupPVC)
}

func (c *RelayConfig) acceptGroup(p relaywire.Poll, now int64) {
	c.GroupCapable = p.GroupCapable
	if !p.GroupCapable || p.Status != "ready" || c.GroupID != "" || c.GroupExpires <= now || c.GroupCode == "" || c.GroupCode != p.GroupCode || len(p.GroupID) == 0 || len(p.GroupID) > 256 || strings.TrimSpace(p.GroupID) != p.GroupID {
		return
	}
	c.GroupID, c.GroupCode, c.GroupExpires = p.GroupID, "", 0
	c.GroupRef = relaywire.ID()
	c.GroupTested = false
	c.GroupPVC, c.GroupNode, c.GroupResources = 2, true, false
	c.Mode = "personal"
}

func clearDisabled(tx *gorm.DB, c RelayConfig) error {
	for _, kind := range []string{"PVC", "Node", "采集", "CPU/内存"} {
		for _, scope := range []string{"", groupPrefix} {
			if routed(c, scope, kind) {
				continue
			}
			op := "scope NOT LIKE ?"
			if isGroup(scope) {
				op = "scope LIKE ?"
			}
			if err := tx.Where("kind=? AND "+op, kind, groupPrefix+"%").Delete(&RelayIncident{}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
