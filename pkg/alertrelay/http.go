package alertrelay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/pkg/relaywire"
	"gorm.io/gorm"
)

type api struct {
	db     *gorm.DB
	secret string
}

func Register(db *gorm.DB, secret string, private, public *gin.RouterGroup, admin gin.HandlerFunc) {
	if err := db.AutoMigrate(&RelayConfig{}, &RelayRecord{}, &RelayIncident{}); err != nil {
		log.Print("告警中转表初始化失败")
		return
	}
	// 旧版按 IP 产生的事件不再投递，避免升级后发送积压的 MetricsLost 或虚假恢复。
	if err := db.Where("scope IN ?", []string{"nodes", groupPrefix + "nodes"}).Delete(&RelayIncident{}).Error; err != nil {
		log.Print("旧节点告警清理失败")
	}
	config := RelayConfig{ID: 1, PVC: true, Node: true}
	if err := db.FirstOrCreate(&config, 1).Error; err != nil {
		log.Print("告警中转配置初始化失败")
		return
	}
	a := api{db, secret}
	g := private.Group("/alert-relay", admin)
	g.GET("/volume-policy", a.volumePolicy)
	g.POST("/volume-policy", a.volumePolicy)
	g.GET("", a.status)
	g.POST("", a.control)
	public.POST("/alert-relay/exchange", a.exchange)
}

func (a api) token(c RelayConfig) string {
	mac := hmac.New(sha256.New, []byte(a.secret))
	mac.Write([]byte("opshub/alert-relay/v1/" + c.Salt))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func fail(c *gin.Context, code int, msg string) { c.JSON(code, gin.H{"code": code, "message": msg}) }
func (a api) status(c *gin.Context) {
	var cfg RelayConfig
	var records []RelayRecord
	var items []RelayIncident
	now := time.Now().Unix()
	if a.db.First(&cfg, 1).Error != nil || a.db.Order("id desc").Limit(40).Find(&records).Error != nil || a.db.Where("seen >= ?", now-720).Find(&items).Error != nil {
		fail(c, 500, "读取中转状态失败")
		return
	}
	n := 0
	for _, i := range items {
		if !deliverable(cfg, i) {
			continue
		}
		if now-i.Seen <= maxAge(i.Kind) && (i.due(now) || i.Until > now || i.NextTry > now) {
			n++
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"code": 200, "data": gin.H{"config": cfg, "paired": cfg.Salt != "", "online": now-cfg.LastPoll < 95, "pending": n, "records": records}})
}
func (a api) control(c *gin.Context) {
	var req struct {
		Action                        string
		Mode, GroupRef                string
		GroupPVC                      int
		GroupNode, GroupResources     bool
		Enabled, PVC, Node, Resources bool
	}
	if c.ShouldBindJSON(&req) != nil {
		fail(c, 400, "参数错误")
		return
	}
	token, code := "", ""
	now := time.Now().Unix()
	var reason string
	reject := func(s string) error { reason = s; return errors.New(s) }
	err := a.db.Transaction(func(tx *gorm.DB) error {
		var cfg RelayConfig
		if e := locked(tx, &cfg); e != nil {
			return e
		}
		switch req.Action {
		case "rotate", "revoke":
			cfg = RelayConfig{ID: 1, PVC: true, Node: true, PolicyText: cfg.PolicyText, PolicyVersion: cfg.PolicyVersion}
			if req.Action == "rotate" {
				cfg.Salt = relaywire.ID()
				token = a.token(cfg)
			}
			if e := tx.Where("1 = 1").Delete(&RelayIncident{}).Error; e != nil {
				return e
			}
		case "pairGroup":
			if !cfg.GroupCapable || cfg.Status != "ready" || now-cfg.LastPoll >= 95 || !cfg.Tested || cfg.GroupID != "" {
				return reject("请确认新版代理在线、个人测试成功且尚未绑定群聊")
			}
			code = relaywire.ID()[:12]
			cfg.GroupCode, cfg.GroupExpires = code, now+600
		case "unbindGroup":
			if req.GroupRef != cfg.GroupRef {
				return reject("绑定已变化，请刷新")
			}
			cfg.GroupID, cfg.GroupRef, cfg.GroupCode, cfg.GroupExpires = "", "", "", 0
			cfg.Mode, cfg.GroupTested = "personal", false
			if e := tx.Where("scope LIKE ?", groupPrefix+"%").Delete(&RelayIncident{}).Error; e != nil {
				return e
			}
		case "test", "testGroup":
			if cfg.Salt == "" || now-cfg.LastPoll >= 95 || cfg.Status != "ready" {
				return reject("中转机尚未完成机器人认证和个人绑定")
			}
			scope, label := "", "个人单聊"
			if req.Action == "testGroup" {
				if cfg.GroupID == "" || !cfg.GroupCapable || req.GroupRef != cfg.GroupRef {
					return reject("请检查群绑定和代理版本")
				}
				scope, label = groupPrefix, "运维群"
			}
			var n int64
			if e := tx.Model(&RelayIncident{}).Where("kind=? AND seen>=? AND scope=?", "test", now-300, scope).Count(&n).Error; e != nil {
				return e
			}
			if n > 0 {
				return reject("已有测试消息等待回执")
			}
			return tx.Create(&RelayIncident{KeyID: relaywire.ID(), Kind: "test", Scope: scope, Cluster: label, First: now, Seen: now}).Error
		case "save":
			if req.Enabled && (!cfg.Tested || cfg.Status != "ready" || now-cfg.LastPoll >= 95) {
				return reject("请先完成在线测试并确认收到 test")
			}
			if req.Enabled && !(req.PVC || req.Node || req.Resources) {
				return reject("请至少选择一个告警来源")
			}
			if req.Mode != "" {
				if req.Mode != "personal" && req.Mode != "group" && req.Mode != "both" {
					return reject("无效推送模式")
				}
				if cfg.GroupRef != req.GroupRef {
					return reject("群绑定已变化，请刷新后重试")
				}
				if req.Mode != "personal" {
					if cfg.GroupID == "" || !cfg.GroupTested || !cfg.GroupCapable {
						return reject("请先完成群聊测试并确认代理版本")
					}
					if req.GroupPVC != 0 && req.GroupPVC != 2 && req.GroupPVC != 3 {
						return reject("无效群告警等级")
					}
					if !(req.PVC && req.GroupPVC != 0 || req.Node && req.GroupNode || req.Resources && req.GroupResources) {
						return reject("请至少选择一项已开启的群告警来源")
					}
				}
				cfg.Mode, cfg.GroupPVC, cfg.GroupNode, cfg.GroupResources = req.Mode, req.GroupPVC, req.GroupNode, req.GroupResources
			} else if cfg.Mode == "both" || cfg.Mode == "group" {
				return reject("请刷新平台后再修改推送配置")
			}
			cfg.Enabled, cfg.PVC, cfg.Node, cfg.Resources = req.Enabled, req.PVC, req.Node, req.Resources
			if e := clearDisabled(tx, cfg); e != nil {
				return e
			}
		default:
			return reject("操作无效")
		}
		return tx.Save(&cfg).Error
	})
	if err != nil {
		if reason != "" {
			fail(c, 400, reason)
		} else {
			fail(c, 500, "更新中转配置失败")
		}
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"code": 200, "data": gin.H{"token": token, "pairCode": code}})
}

func (a api) exchange(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var cfg RelayConfig
	raw, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 2048))
	if e != nil || len(raw) < 28 || a.db.First(&cfg, 1).Error != nil || cfg.Salt == "" {
		c.Status(401)
		return
	}
	token := a.token(cfg)
	var p relaywire.Poll
	now := time.Now()
	if relaywire.Open(token, "poll", raw, &p) != nil || len(p.ID) != 32 || p.Time < now.UnixMilli()-90000 || p.Time > now.UnixMilli()+90000 || p.Time <= cfg.Sequence {
		c.Status(401)
		return
	}
	switch p.Status {
	case "ready", "binding", "offline", "auth_failed":
	default:
		c.Status(400)
		return
	}
	out := relaywire.Delivery{ID: p.ID}
	err := a.db.Transaction(func(tx *gorm.DB) error {
		var active RelayConfig
		if e := locked(tx, &active); e != nil {
			return e
		}
		if active.Salt != cfg.Salt || active.Sequence >= p.Time {
			return errors.New("stale")
		}
		// 首次单聊绑定后固定接收端，重新配对必须由管理员重置令牌。
		if active.Binding != "" && p.Binding != active.Binding {
			return errors.New("different binding")
		}
		if p.Status == "ready" {
			if len(p.Binding) != 32 {
				return errors.New("missing binding")
			}
			active.Binding = p.Binding
			active.acceptGroup(p, now.Unix())
		}
		active.LastPoll, active.Sequence, active.Status = now.Unix(), p.Time, p.Status
		if e := tx.Save(&active).Error; e != nil {
			return e
		}
		if e := acknowledge(tx, p, now.Unix()); e != nil {
			return e
		}
		if cfg.LastPoll/3600 != now.Unix()/3600 {
			if e := tx.Where("seen < ?", now.Unix()-86400).Delete(&RelayIncident{}).Error; e != nil {
				return e
			}
			if e := tx.Where("at < ?", now.Unix()-30*86400).Delete(&RelayRecord{}).Error; e != nil {
				return e
			}
		}
		if p.Ready && p.Status == "ready" {
			return lease(tx, active, now.Unix(), &out)
		}
		return nil
	})
	if err != nil {
		c.Status(409)
		return
	}
	data, err := relaywire.Seal(token, "reply/"+p.ID, out)
	if err != nil {
		c.Status(500)
		return
	}
	c.Data(200, "application/octet-stream", data)
}
