// Package alertrelay 只处理 PVC 和节点采样，保持已有页面广播与通知渠道独立。
package alertrelay

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/ydcloud-dy/opshub/pkg/relaywire"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RelayConfig struct {
	NextCollection, NextResource int64  `json:"-"`
	GroupID                      string `json:"-"`
	GroupCode                    string `json:"-"`
	GroupExpires                 int64  `json:"groupExpires"`
	GroupRef                     string `json:"groupRef"`
	GroupCapable                 bool   `json:"groupCapable"`
	GroupTested                  bool   `json:"groupTested"`
	Mode                         string `json:"mode"`
	GroupPVC                     int    `json:"groupPVC"`
	GroupNode                    bool   `json:"groupNode"`
	GroupResources               bool   `json:"groupResources"`
	NextGroup, NextGroupUrgent   int64  `json:"-"`
	PolicyText                   string `gorm:"type:text" json:"-"`
	PolicyVersion                uint64 `json:"-"`
	NextPVC                      int64  `json:"-"`
	NextUrgent                   int64  `json:"-"`
	Binding                      string `json:"-"`
	ID                           uint
	Salt                         string `json:"-"`
	Enabled                      bool   `json:"enabled"`
	PVC                          bool   `json:"pvc"`
	Node                         bool   `json:"node"`
	Resources                    bool   `json:"resources"`
	LastPoll                     int64  `json:"lastPoll"`
	Sequence                     int64  `json:"-"`
	Status                       string `json:"status"`
	Tested                       bool   `json:"tested"`
}
type RelayIncident struct {
	Paused        bool
	PolicyVersion uint64
	DelaySeconds  int64
	RepeatSeconds int64
	MeasuredFree  int64
	SentFree      int64
	LeasedFree    int64
	NearFull      bool
	Accelerated   bool
	LeasedNear    bool
	KeyID         string `gorm:"primaryKey;size:64"`
	Scope         string `gorm:"size:96;index"`
	Cluster       string
	Kind          string
	Detail        string `gorm:"type:text"`
	Level         int
	Started       int64
	First         int64
	Seen          int64 `gorm:"index"`
	Confirmed     int
	Sent          int
	SentAt        int64
	NextTry       int64
	Attempts      int
	LeasedLevel   int
	LeasedText    string `gorm:"type:text"`
	Lease         string `gorm:"size:32;index"`
	Until         int64
}
type RelayRecord struct {
	ToGroup bool   `json:"toGroup"`
	ID      uint   `json:"id"`
	At      int64  `json:"at" gorm:"index"`
	Cluster string `json:"cluster"`
	Kind    string `json:"kind"`
	Detail  string `json:"detail" gorm:"type:text"`
	Result  string `json:"result"`
}

type Sample struct {
	Skip                                      bool // 本轮复用快照，不重复计算确认次数
	Hold                                      bool // 缺少观测，暂停投递，保留已发送状态且不计为恢复
	PolicyVersion                             uint64
	DelaySeconds, RepeatSeconds, MeasuredFree int64
	NearFull                                  bool
	Identity, Cluster, Kind, Detail           string
	Level                                     int
	Immediate                                 bool
}

func allowed(c RelayConfig, kind string) bool {
	switch kind {
	case "test":
		return true
	case "PVC":
		return c.Enabled && c.PVC
	case "Node", "采集":
		return c.Enabled && c.Node
	case "CPU/内存":
		return c.Enabled && c.Resources
	}
	return false
}
func locked(db *gorm.DB, c *RelayConfig) error {
	return db.Clauses(clause.Locking{Strength: "UPDATE"}).First(c, 1).Error
}
func maxAge(kind string) int64 {
	switch kind {
	case "PVC":
		return 720
	case "test":
		return 300
	}
	return 150
}

func (i *RelayIncident) observe(s Sample, now int64) {
	if i.Paused {
		i.Paused = false
		i.Confirmed = 0
		i.First = now
	}
	if s.Level > 0 && (i.Started == 0 || i.Level == 0 || now-i.Seen > maxAge(s.Kind)) {
		i.Started = now
		if i.Seen > 0 && i.Level > 0 && now-i.Seen <= maxAge(s.Kind) && i.First > 0 {
			i.Started = i.First
		}
	}
	// 同等级触发原因切换时沿用连续异常时长，避免两个门槛之间反复重置计时。
	if i.Level != s.Level || now-i.Seen > maxAge(s.Kind) || i.PolicyVersion != s.PolicyVersion {
		i.First = now
		i.Attempts, i.NextTry = 0, 0
		i.Confirmed = 0
	}
	i.PolicyVersion = s.PolicyVersion
	i.DelaySeconds, i.RepeatSeconds = s.DelaySeconds, s.RepeatSeconds
	i.MeasuredFree, i.NearFull = s.MeasuredFree, s.NearFull
	i.Seen = now
	i.Level = s.Level
	i.Cluster = s.Cluster
	i.Detail = s.Detail
	i.Confirmed++
	if s.Immediate && s.Level == 3 {
		i.Confirmed = 2
	}
}

func (i RelayIncident) due(now int64) bool {
	if i.Paused || now-i.Seen > maxAge(i.Kind) || i.Until > now || i.NextTry > now {
		return false
	}
	if i.Kind == "test" {
		return true
	}
	if i.Level == 0 {
		return i.Sent > 0 && i.Confirmed >= 2
	}
	if i.Sent >= i.Level {
		interval := int64(14400)
		if i.Level == 3 || i.Kind == "Node" {
			interval = 1800
		}
		if i.Kind == "PVC" && i.RepeatSeconds > 0 {
			interval = i.RepeatSeconds
			// 同一轮风险最多一次提前提醒，且与上次推送至少间隔 15 分钟。
			if i.Level == 3 && !i.Accelerated && (i.NearFull || i.MeasuredFree >= 0 && i.SentFree > 0 && i.MeasuredFree <= i.SentFree/2) {
				interval = 900
			}
		}
		if now-i.SentAt < interval {
			return false
		}
	}
	switch i.Kind {
	case "PVC":
		if i.RepeatSeconds > 0 {
			// 必须有足够跨度的真实采样，不能仅靠队列时钟确认持续异常。
			return i.Level >= 2 && i.Confirmed >= 2 && i.Seen-i.First >= i.DelaySeconds-20 && now-i.First >= i.DelaySeconds
		}
		return i.Level == 3 && i.Confirmed >= 2 || i.Level == 2 && now-i.First >= 600 && i.Confirmed >= 2
	case "Node":
		return now-i.First >= 60 && i.Seen-i.First >= 55 && i.Confirmed >= 2
	case "采集":
		wait := max(int64(300), i.DelaySeconds)
		return i.Sent < i.Level && now-i.First >= wait && i.Seen-i.First >= wait-10 && i.Confirmed >= 2
	case "CPU/内存":
		return now-i.First >= 300 && i.Seen-i.First >= 285 && i.Confirmed >= 2
	}
	return false
}

// 同一轮只读取一次现有事件，正常对象不落库。缺失样本不作为恢复。
func Observe(db *gorm.DB, scope string, samples []Sample) {
	observeBatch(db, scope, samples, false)
}

// ObserveInventory 仅在获得完整 API 清单时静默移除已经不存在的节点。
func ObserveInventory(db *gorm.DB, id uint, samples []Sample, complete bool) {
	observeBatch(db, fmt.Sprintf("inventory/%d", id), samples, complete)
}

func observeBatch(db *gorm.DB, scope string, samples []Sample, complete bool) {
	if db == nil || len(samples) == 0 && !complete {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cfg RelayConfig
		if err := locked(tx, &cfg); err != nil {
			return err
		}
		if !cfg.Enabled {
			return nil
		}
		now := time.Now().Unix()
		var items []RelayIncident
		if err := tx.Where("scope IN ?", []string{scope, groupPrefix + scope}).Find(&items).Error; err != nil {
			return err
		}
		old := map[string]RelayIncident{}
		for _, i := range items {
			old[i.KeyID] = i
		}
		var changes []RelayIncident
		var remove []string
		// 保留原有个人事件键。每个目标独立确认、退避、恢复和去重。
		for _, dest := range []string{scope, groupPrefix + scope} {
			for _, s := range samples {
				if !routed(cfg, dest, s.Kind) || s.Kind == "PVC" && cfg.PolicyVersion != s.PolicyVersion {
					continue
				}
				key := fmt.Sprintf("%x", sha256.Sum256([]byte(dest+"\x00"+s.Kind+"\x00"+s.Identity)))
				i, found := old[key]
				delete(old, key)
				if s.Skip {
					continue
				}
				if s.Hold {
					if found && !i.Paused {
						i.Paused = true
						changes = append(changes, i)
					}
					continue
				}
				if !found {
					if s.Level == 0 || s.Kind == "PVC" && s.Level == 1 {
						continue
					}
					i = RelayIncident{KeyID: key, Scope: dest, Kind: s.Kind}
				}
				i.observe(s, now)
				if (i.Level == 0 || i.Kind == "PVC" && i.Level == 1) && i.Sent == 0 && i.Until <= now {
					remove = append(remove, key)
					continue
				}
				changes = append(changes, i)
			}
		}
		if strings.HasPrefix(scope, "inventory/") {
			for key, i := range old {
				if complete {
					remove = append(remove, key)
				} else if !i.Paused {
					i.Paused = true
					changes = append(changes, i)
				}
			}
		}
		if len(remove) > 0 {
			if err := tx.Delete(&RelayIncident{}, "key_id IN ?", remove).Error; err != nil {
				return err
			}
		}
		if len(changes) > 0 {
			return tx.Clauses(clause.OnConflict{UpdateAll: true}).CreateInBatches(changes, 100).Error
		}
		return nil
	})
	if err != nil {
		log.Print("告警中转采样写入失败，请检查数据库")
	}
}

func safeText(s string) string {
	v := strings.NewReplacer("\n", " ", "\r", " ", "@", "＠", "<", "＜", ">", "＞", "[", "［", "]", "］", "`", "'").Replace(s)
	// PVC 名最长 253 字符，保留完整标识以便精确检索。
	if strings.HasPrefix(v, "PVC ") && len([]rune(v)) <= 257 {
		return v
	}
	if a := []rune(v); len(a) > 220 {
		return string(a[:217]) + "…"
	}
	return v
}

func incidentDuration(v RelayIncident, now int64) string {
	if v.Level == 0 {
		now = v.First
	}
	if v.Started <= 0 || now <= v.Started {
		return ""
	}
	minutes := (now - v.Started) / 60
	if minutes >= 60 {
		return fmt.Sprintf("持续 %d 小时 %d 分钟", minutes/60, minutes%60)
	}
	return fmt.Sprintf("持续 %d 分钟", minutes)
}

// 相同实例合并标题，完整保留每条 PVC。旧版本和未识别实例按卷独立呈现。
func volumeBlocks(items []RelayIncident, now int64) string {
	type block struct {
		header string
		lines  []string
		times  []string
	}
	var blocks []*block
	byName := map[string]*block{}
	for _, v := range items {
		parts := strings.Split(v.Detail, "\n")
		for j := range parts {
			parts[j] = safeText(parts[j])
		}
		header := ""
		if len(parts) >= 3 && strings.HasPrefix(parts[0], "实例 ") && strings.HasPrefix(parts[1], "命名空间 ") && strings.HasPrefix(parts[2], "PVC ") {
			header = strings.TrimPrefix(parts[0], "实例 ") + "\n" + parts[1]
			parts = parts[2:]
		}
		b := byName[header]
		if b == nil {
			b = &block{header: header}
			blocks = append(blocks, b)
			if header != "" {
				byName[header] = b
			}
		}
		b.lines = append(b.lines, strings.Join(parts, "\n"))
		b.times = append(b.times, incidentDuration(v, now))
	}
	var out strings.Builder
	for _, b := range blocks {
		if b.header != "" {
			out.WriteString("\n\n实例 " + b.header)
		}
		same := true
		for _, t := range b.times {
			if t != b.times[0] {
				same = false
			}
		}
		if same && b.times[0] != "" {
			out.WriteString("\n" + b.times[0])
		}
		for j, line := range b.lines {
			out.WriteString("\n\n")
			if len(b.lines) > 1 {
				fmt.Fprintf(&out, "%d. ", j+1)
			}
			out.WriteString(line)
			if !same && b.times[j] != "" {
				out.WriteString("\n" + b.times[j])
			}
		}
	}
	return out.String()
}

func message(items []RelayIncident, now int64) string {
	i := items[0]
	if i.Kind == "test" {
		return "test"
	}
	kind, advice := "存储容量", "核对写入增速、保留策略与扩容能力"
	switch i.Kind {
	case "采集":
		kind, advice = "节点采集异常", "检查集群 API 权限、Prometheus 和节点采集链路"
	case "Node":
		kind, advice = "节点状态", "检查节点 Ready 条件、kubelet 日志与网络"
	case "CPU/内存":
		kind, advice = "节点资源", "检查高负载工作负载和资源限制"
	}
	label := []string{"🟢 已恢复", "🟡 预警", "🟠 严重", "🔴 紧急"}[i.Level]
	text := fmt.Sprintf("**%s｜Stratos · %s**\n集群 %s", label, kind, safeText(i.Cluster))
	multi := len(items) > 1
	if multi {
		text += fmt.Sprintf(" · %d 项", len(items))
	}
	if i.Kind == "PVC" {
		text += volumeBlocks(items, now)
	} else {
		for _, v := range items {
			lines := strings.Split(v.Detail, "\n")
			for j := range lines {
				lines[j] = safeText(lines[j])
			}
			sep := "\n"
			if multi {
				sep = " · "
				text += "\n- "
			} else {
				text += "\n"
			}
			text += strings.Join(lines, sep)
			if duration := incidentDuration(v, now); duration != "" {
				text += sep + duration
			}
		}
	}
	if i.Level > 0 {
		if i.Kind == "PVC" && !multi && strings.Contains(i.Detail, "· Elasticsearch") {
			advice = "检查日志写入、索引保留策略及扩容能力"
		}
		text += "\n建议 " + advice
	}
	return text + "\n云枢运维平台 · " + time.Unix(now, 0).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04") + " 北京时间"
}

// 同集群同类型同等级合并，租约过期后可重新领取。
func lease(tx *gorm.DB, c RelayConfig, now int64, out *relaywire.Delivery) error {
	var list []RelayIncident
	if err := tx.Where("seen >= ? AND `until` <= ? AND next_try <= ?", now-720, now, now).Find(&list).Error; err != nil {
		return err
	}
	sort.Slice(list, func(a, b int) bool {
		x, y := list[a], list[b]
		if (x.Kind == "test") != (y.Kind == "test") {
			return x.Kind == "test"
		}
		if x.Level != y.Level {
			return x.Level > y.Level
		}
		if x.First != y.First {
			return x.First < y.First
		}
		return x.KeyID < y.KeyID
	})
	var keys []string
	var group []RelayIncident
	var first RelayIncident
	for _, i := range list {
		if !deliverable(c, i) {
			continue
		}
		if isGroup(i.Scope) {
			if i.Kind != "test" && (i.Level == 3 && now < c.NextGroupUrgent || i.Level != 3 && now < c.NextGroup) {
				continue
			}
		} else if i.Kind == "CPU/内存" && now < c.NextResource {
			continue
		} else if i.Kind == "采集" && now < c.NextCollection {
			continue
		} else if i.Kind == "PVC" && (i.Level == 3 && now < c.NextUrgent || i.Level != 3 && now < c.NextPVC) {
			continue
		}
		if !i.due(now) {
			continue
		}
		if len(keys) == 0 {
			first = i
		}
		if i.Scope != first.Scope || i.Cluster != first.Cluster || i.Kind != first.Kind || i.Level != first.Level {
			continue
		}
		group = append(group, i)
		body := message(group, now)
		if len(body) > 3500 && len(keys) > 0 {
			break
		}
		out.Text = body
		keys = append(keys, i.KeyID)
		if len(keys) == 8 || i.Kind == "test" {
			break
		}
	}
	if len(keys) == 0 {
		return nil
	}
	if isGroup(first.Scope) {
		out.GroupID = c.GroupID
		if first.Kind != "test" {
			field, delay := "next_group", int64(60)
			if first.Level == 3 {
				field, delay = "next_group_urgent", 30
			}
			if err := tx.Model(&RelayConfig{}).Where("id = ?", 1).Update(field, now+delay).Error; err != nil {
				return err
			}
		}
	} else if first.Kind == "CPU/内存" {
		if err := tx.Model(&RelayConfig{}).Where("id = ?", 1).Update("next_resource", now+60).Error; err != nil {
			return err
		}
	} else if first.Kind == "采集" {
		if err := tx.Model(&RelayConfig{}).Where("id = ?", 1).Update("next_collection", now+60).Error; err != nil {
			return err
		}
	} else if first.Kind == "PVC" && first.RepeatSeconds > 0 {
		field, delay := "next_pvc", int64(60)
		if first.Level == 3 {
			field, delay = "next_urgent", 30
		}
		if err := tx.Model(&RelayConfig{}).Where("id = ?", 1).Update(field, now+delay).Error; err != nil {
			return err
		}
	}
	out.Receipt = relaywire.ID()
	return tx.Model(&RelayIncident{}).Where("key_id IN ?", keys).Updates(map[string]any{"lease": out.Receipt, "until": now + 120, "leased_level": first.Level, "leased_text": out.Text, "leased_free": gorm.Expr("measured_free"), "leased_near": gorm.Expr("near_full")}).Error
}

func acknowledge(tx *gorm.DB, p relaywire.Poll, now int64) error {
	if p.Receipt == "" {
		return nil
	}
	var items []RelayIncident
	if err := tx.Where("lease = ?", p.Receipt).Find(&items).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	first := items[0]
	result := "发送失败，等待重试"
	for _, i := range items {
		i.Lease, i.Until = "", 0
		if p.Result == "ok" {
			result = "企微已确认"
			if i.Kind == "PVC" {
				if i.LeasedLevel == 0 {
					i.Accelerated = false
				} else if i.LeasedLevel == 3 && (i.LeasedNear || i.Sent == 3 && i.SentFree > 0 && i.LeasedFree >= 0 && i.LeasedFree <= i.SentFree/2) {
					i.Accelerated = true
				}
				i.SentFree = i.LeasedFree
			}
			i.Sent, i.SentAt = i.LeasedLevel, now
			i.Attempts, i.NextTry = 0, 0
			if i.Kind == "test" {
				field := "tested"
				if isGroup(i.Scope) {
					field = "group_tested"
				}
				if err := tx.Model(&RelayConfig{}).Where("id=1").Update(field, true).Error; err != nil {
					return err
				}
			}
			if i.Kind == "test" || i.Level == 0 && i.Sent == 0 {
				if err := tx.Delete(&i).Error; err != nil {
					return err
				}
				continue
			}
		} else {
			i.Attempts++
			i.NextTry = now + int64(30<<min(5, i.Attempts-1))
			if p.Result == "uncertain" {
				result = "企微回执超时，可能重复投递"
			}
		}
		i.LeasedText = ""
		if err := tx.Save(&i).Error; err != nil {
			return err
		}
	}
	return tx.Create(&RelayRecord{ToGroup: isGroup(first.Scope), At: now, Cluster: first.Cluster, Kind: first.Kind, Detail: first.LeasedText, Result: result}).Error
}
