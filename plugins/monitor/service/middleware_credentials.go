package service

import (
	"encoding/json"
	"fmt"

	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	"github.com/ydcloud-dy/opshub/plugins/monitor/mwprobe"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// MigrateMiddlewareSentinelSecrets 将已有 Redis 目标的哨兵密码移入加密凭证字段。
func MigrateMiddlewareSentinelSecrets(db *gorm.DB) error {
	var targets []model.MiddlewareTarget
	if err := db.Select("id", "secret", "params").
		Where("type = ? AND params LIKE ?", "redis", `%"sentinelPassword"%`).Find(&targets).Error; err != nil {
		return fmt.Errorf("查询旧版 Redis 目标失败")
	}
	for _, target := range targets {
		var params map[string]string
		if json.Unmarshal([]byte(target.Params), &params) != nil {
			continue
		}
		password, ok := params["sentinelPassword"]
		if !ok {
			continue
		}
		delete(params, "sentinelPassword")
		clean, _ := json.Marshal(params)
		changes := map[string]any{"params": string(clean)}
		if password != "" && password != mwprobe.MaskedSecret {
			encrypted, err := mwprobe.EncryptSecret(password)
			if err != nil {
				return fmt.Errorf("加密 Redis 目标 %d 的哨兵密码失败", target.ID)
			}
			changes["secret"] = encrypted
		}
		if err := db.Session(&gorm.Session{Logger: db.Logger.LogMode(logger.Silent)}).
			Model(&model.MiddlewareTarget{}).Where("id = ? AND params = ? AND COALESCE(secret, '') = ?", target.ID, target.Params, target.Secret).
			UpdateColumns(changes).Error; err != nil {
			return fmt.Errorf("更新 Redis 目标 %d 的哨兵密码失败", target.ID)
		}
	}
	return nil
}
