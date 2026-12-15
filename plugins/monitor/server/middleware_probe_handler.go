package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	"github.com/ydcloud-dy/opshub/plugins/monitor/mwprobe"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// mwProbeRunRequest 即时测试请求体。
type mwProbeRunRequest struct {
	Name           string            `json:"name"`
	Type           string            `json:"type"`
	Addrs          []string          `json:"addrs"`
	Username       string            `json:"username"`
	Password       string            `json:"password"`
	Secret         string            `json:"secret"`
	TLS            bool              `json:"tls"`
	TLSInsecure    bool              `json:"tlsInsecure"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
	Params         map[string]string `json:"params"`
	AddrMap        []mwprobe.AddrMap `json:"addrMap"`
	AllowWrite     bool              `json:"allowWrite"`
	TestKeyPrefix  string            `json:"testKeyPrefix"`
	TargetID       uint              `json:"targetId"`
}

// mwTargetPayload 保存/更新目标的请求体。
type mwTargetPayload struct {
	Name           string            `json:"name"`
	Type           string            `json:"type"`
	Addrs          []string          `json:"addrs"`
	Username       string            `json:"username"`
	Password       string            `json:"password"`
	Secret         string            `json:"secret"`
	TLS            bool              `json:"tls"`
	TLSInsecure    bool              `json:"tlsInsecure"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
	Params         map[string]string `json:"params"`
	AddrMap        []mwprobe.AddrMap `json:"addrMap"`
	AllowWrite     bool              `json:"allowWrite"`
	TestKeyPrefix  string            `json:"testKeyPrefix"`
	Source         string            `json:"source"`
	ClusterID      uint              `json:"clusterId"`
	Namespace      string            `json:"namespace"`
	InstanceName   string            `json:"instanceName"`
	Description    string            `json:"description"`
}

// RunMiddlewareProbe 即时执行一次中间件连通性测试，不落库。
func (h *DataSourceHandler) RunMiddlewareProbe(c *gin.Context) {
	var req mwProbeRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "请求参数错误", "error": err.Error()})
		return
	}
	if req.Password == mwprobe.MaskedSecret || req.Secret == mwprobe.MaskedSecret || req.Params["sentinelPassword"] == mwprobe.MaskedSecret {
		c.JSON(400, gin.H{"code": 400, "message": "即时测试请填入口令，或直接测试已保存的目标"})
		return
	}

	target, err := h.buildProbeTarget(&req)
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": err.Error()})
		return
	}
	if target.AllowWrite && isReadonlyRequest(c) {
		c.JSON(403, gin.H{"code": 403, "message": "当前账号为只读账号，不允许执行写操作探测"})
		return
	}

	report := mwprobe.Run(c.Request.Context(), *target)
	c.JSON(200, gin.H{"code": 0, "message": "测试完成", "data": report})
}

// ListMiddlewareTargets 获取已保存的测试目标（口令脱敏）。
func (h *DataSourceHandler) ListMiddlewareTargets(c *gin.Context) {
	var targets []model.MiddlewareTarget
	query := h.db.Model(&model.MiddlewareTarget{})

	if typ := strings.TrimSpace(c.Query("type")); typ != "" {
		query = query.Where("type = ?", strings.ToLower(typ))
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR addrs LIKE ? OR description LIKE ?", like, like, like)
	}

	if err := query.Order("id DESC").Find(&targets).Error; err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "获取测试目标失败", "error": err.Error()})
		return
	}
	for i := range targets {
		maskMiddlewareTarget(&targets[i])
	}
	c.JSON(200, gin.H{"code": 0, "message": "success", "data": targets})
}

// CreateMiddlewareTarget 新建测试目标。
func (h *DataSourceHandler) CreateMiddlewareTarget(c *gin.Context) {
	var payload mwTargetPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "请求参数错误", "error": err.Error()})
		return
	}
	if payload.Password == mwprobe.MaskedSecret || payload.Secret == mwprobe.MaskedSecret || payload.Params["sentinelPassword"] == mwprobe.MaskedSecret {
		c.JSON(400, gin.H{"code": 400, "message": "请填写新目标的实际口令"})
		return
	}

	target, err := buildMiddlewareTargetModel(&payload)
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": err.Error()})
		return
	}
	if target.Password, err = mwprobe.EncryptSecret(payload.Password); err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "口令加密失败", "error": err.Error()})
		return
	}
	if target.Secret, err = mwprobe.EncryptSecret(payload.Secret); err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "凭证加密失败", "error": err.Error()})
		return
	}

	if err := h.db.Create(target).Error; err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "创建测试目标失败", "error": err.Error()})
		return
	}
	maskMiddlewareTarget(target)
	c.JSON(200, gin.H{"code": 0, "message": "创建成功", "data": target})
}

// UpdateMiddlewareTarget 更新测试目标，口令字段为脱敏值时保留原密文。
func (h *DataSourceHandler) UpdateMiddlewareTarget(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var existing model.MiddlewareTarget
	if err := h.db.First(&existing, id).Error; err != nil {
		c.JSON(404, gin.H{"code": 404, "message": "测试目标不存在"})
		return
	}

	var payload mwTargetPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "请求参数错误", "error": err.Error()})
		return
	}

	updated, err := buildMiddlewareTargetModel(&payload)
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": err.Error()})
		return
	}
	retainsCredentials := payload.Password == mwprobe.MaskedSecret || payload.Secret == mwprobe.MaskedSecret
	if retainsCredentials && (existing.Type != updated.Type || existing.Addrs != updated.Addrs ||
		existing.Username != updated.Username || existing.TLS != updated.TLS || existing.TLSInsecure != updated.TLSInsecure ||
		withoutSentinelPassword(existing.Params) != updated.Params || existing.AddrMap != updated.AddrMap) {
		c.JSON(400, gin.H{"code": 400, "message": "连接配置已变化，请重新填写凭证"})
		return
	}
	if payload.Secret == mwprobe.MaskedSecret && existing.Type == "redis" {
		var legacy map[string]string
		if json.Unmarshal([]byte(existing.Params), &legacy) == nil {
			if password := legacy["sentinelPassword"]; password != "" && password != mwprobe.MaskedSecret {
				payload.Secret = password
			}
		}
	}

	updates := map[string]any{
		"name":            updated.Name,
		"type":            updated.Type,
		"addrs":           updated.Addrs,
		"username":        updated.Username,
		"tls":             updated.TLS,
		"tls_insecure":    updated.TLSInsecure,
		"timeout_second":  updated.TimeoutSecond,
		"params":          updated.Params,
		"addr_map":        updated.AddrMap,
		"allow_write":     updated.AllowWrite,
		"test_key_prefix": updated.TestKeyPrefix,
		"source":          updated.Source,
		"cluster_id":      updated.ClusterID,
		"namespace":       updated.Namespace,
		"instance_name":   updated.InstanceName,
		"description":     updated.Description,
	}
	if payload.Password != mwprobe.MaskedSecret {
		encrypted, encErr := mwprobe.EncryptSecret(payload.Password)
		if encErr != nil {
			c.JSON(500, gin.H{"code": 500, "message": "口令加密失败", "error": encErr.Error()})
			return
		}
		updates["password"] = encrypted
	}
	if payload.Secret != mwprobe.MaskedSecret {
		encrypted, encErr := mwprobe.EncryptSecret(payload.Secret)
		if encErr != nil {
			c.JSON(500, gin.H{"code": 500, "message": "凭证加密失败", "error": encErr.Error()})
			return
		}
		updates["secret"] = encrypted
	}

	var result model.MiddlewareTarget
	err = h.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := lockMiddlewareTarget(tx, id, &result); err != nil {
			return err
		}
		if !sameProbeConfig(result, existing) {
			return errMiddlewareTargetChanged
		}
		if !sameProbeSettings(existing, *updated) || payload.Password != mwprobe.MaskedSecret || payload.Secret != mwprobe.MaskedSecret {
			updates["last_result"] = ""
			updates["last_test_at"] = nil
			updates["last_error"] = ""
		}
		if err := tx.Model(&result).Updates(updates).Error; err != nil {
			return err
		}
		return tx.First(&result, id).Error
	})
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(404, gin.H{"code": 404, "message": "测试目标不存在"})
		case errors.Is(err, errMiddlewareTargetChanged):
			c.JSON(409, gin.H{"code": 409, "message": "测试目标已被更新，请刷新后重试"})
		default:
			c.JSON(500, gin.H{"code": 500, "message": "更新测试目标失败"})
		}
		return
	}
	maskMiddlewareTarget(&result)
	c.JSON(200, gin.H{"code": 0, "message": "更新成功", "data": result})
}

// DeleteMiddlewareTarget 删除测试目标及其历史。
func (h *DataSourceHandler) DeleteMiddlewareTarget(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	err := h.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var target model.MiddlewareTarget
		if err := lockMiddlewareTarget(tx, id, &target); err != nil {
			return err
		}
		if err := tx.Where("target_id = ?", id).Delete(&model.MiddlewareTestHistory{}).Error; err != nil {
			return err
		}
		return tx.Delete(&target).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"code": 404, "message": "测试目标不存在"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "删除测试目标失败"})
		return
	}
	c.JSON(200, gin.H{"code": 0, "message": "删除成功"})
}

// TestMiddlewareTarget 使用已保存的目标执行测试并写入历史。
func (h *DataSourceHandler) TestMiddlewareTarget(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var request middlewareTestConfirmation
	if err := c.ShouldBindJSON(&request); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(400, gin.H{"code": 400, "message": "请求参数错误"})
		return
	}
	var saved model.MiddlewareTarget
	if err := h.db.First(&saved, id).Error; err != nil {
		c.JSON(404, gin.H{"code": 404, "message": "测试目标不存在"})
		return
	}

	target, err := mwTargetFromModel(&saved)
	if err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "解析测试目标失败", "error": err.Error()})
		return
	}
	if target.AllowWrite && isReadonlyRequest(c) {
		c.JSON(403, gin.H{"code": 403, "message": "当前账号为只读账号，不允许执行写操作探测"})
		return
	}
	if !request.permits(saved) {
		c.JSON(409, gin.H{"code": 409, "message": "目标已开启写入，请刷新列表并确认本次写入"})
		return
	}

	report := mwprobe.Run(c.Request.Context(), *target)
	if err := h.recordMiddlewareHistory(c, saved, target, &report); err != nil {
		message := "探测已完成，测试历史保存失败"
		if errors.Is(err, gorm.ErrRecordNotFound) {
			message = "探测期间目标已删除，测试历史未保存"
		}
		report.Stages = append(report.Stages, mwprobe.Stage{Key: "history", Name: "保存测试历史", Status: mwprobe.StatusWarn, Detail: message})
	} else {
		report.HistorySaved = true
	}

	c.JSON(200, gin.H{"code": 0, "message": "测试完成", "data": report})
}

// ListMiddlewareTargetHistories 获取某个目标的测试历史。
func (h *DataSourceHandler) ListMiddlewareTargetHistories(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	limit := 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}

	var histories []model.MiddlewareTestHistory
	if err := h.db.Where("target_id = ?", id).Order("id DESC").Limit(limit).Find(&histories).Error; err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "获取测试历史失败", "error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"code": 0, "message": "success", "data": histories})
}

// buildProbeTarget 由请求体构造探测目标。
func (h *DataSourceHandler) buildProbeTarget(req *mwProbeRunRequest) (*mwprobe.Target, error) {
	target := &mwprobe.Target{
		Type:        strings.ToLower(strings.TrimSpace(req.Type)),
		Addrs:       req.Addrs,
		Username:    req.Username,
		Password:    req.Password,
		Secret:      req.Secret,
		TLS:         req.TLS,
		TLSInsecure: req.TLSInsecure,
		Params:      req.Params,
		AddrMap:     req.AddrMap,
		AllowWrite:  req.AllowWrite,
		TestKey:     req.TestKeyPrefix,
	}
	if target.Type == "redis" && target.Secret == "" {
		target.Secret = target.Params["sentinelPassword"]
	}
	timeout := req.TimeoutSeconds
	if timeout <= 0 {
		timeout = 8
	}
	if timeout > 60 {
		timeout = 60
	}
	target.Timeout = time.Duration(timeout) * time.Second

	if reason := mwprobe.NormalizeTarget(target); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return target, nil
}

// buildMiddlewareTargetModel 由请求体构造保存用的模型。
func buildMiddlewareTargetModel(payload *mwTargetPayload) (*model.MiddlewareTarget, error) {
	name := strings.TrimSpace(payload.Name)
	if name == "" {
		return nil, fmt.Errorf("目标名称不能为空")
	}
	typ := strings.ToLower(strings.TrimSpace(payload.Type))
	if typ == "redis" && payload.Secret == "" {
		payload.Secret = payload.Params["sentinelPassword"]
	}
	payload.Params = maps.Clone(payload.Params)
	delete(payload.Params, "sentinelPassword")
	target := mwprobe.Target{Type: typ, Addrs: payload.Addrs, AddrMap: payload.AddrMap, Params: payload.Params, AllowWrite: payload.AllowWrite}
	if reason := mwprobe.NormalizeTarget(&target); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}

	paramsJSON := "{}"
	if len(payload.Params) > 0 {
		if raw, err := json.Marshal(payload.Params); err == nil {
			paramsJSON = string(raw)
		}
	}
	addrMapJSON := "[]"
	if len(payload.AddrMap) > 0 {
		if raw, err := json.Marshal(payload.AddrMap); err == nil {
			addrMapJSON = string(raw)
		}
	}

	timeout := payload.TimeoutSeconds
	if timeout <= 0 {
		timeout = 8
	}
	if timeout > 60 {
		timeout = 60
	}
	source := strings.TrimSpace(payload.Source)
	if source == "" {
		source = "manual"
	}

	return &model.MiddlewareTarget{
		Name:          name,
		Type:          typ,
		Addrs:         strings.Join(target.Addrs, "\n"),
		Username:      payload.Username,
		TLS:           payload.TLS,
		TLSInsecure:   payload.TLSInsecure,
		TimeoutSecond: timeout,
		Params:        paramsJSON,
		AddrMap:       addrMapJSON,
		AllowWrite:    payload.AllowWrite,
		TestKeyPrefix: payload.TestKeyPrefix,
		Source:        source,
		ClusterID:     payload.ClusterID,
		Namespace:     payload.Namespace,
		InstanceName:  payload.InstanceName,
		Description:   payload.Description,
	}, nil
}

// mwTargetFromModel 把保存的目标还原成探测目标（解密口令）。
func mwTargetFromModel(saved *model.MiddlewareTarget) (*mwprobe.Target, error) {
	target := &mwprobe.Target{
		Type:        saved.Type,
		Username:    saved.Username,
		TLS:         saved.TLS,
		TLSInsecure: saved.TLSInsecure,
		AllowWrite:  saved.AllowWrite,
		TestKey:     saved.TestKeyPrefix,
	}
	for _, addr := range strings.Split(saved.Addrs, "\n") {
		addr = strings.TrimSpace(addr)
		if addr != "" {
			target.Addrs = append(target.Addrs, addr)
		}
	}
	timeout := saved.TimeoutSecond
	if timeout <= 0 {
		timeout = 8
	}
	target.Timeout = time.Duration(timeout) * time.Second

	password, err := mwprobe.DecryptSecret(saved.Password)
	if err != nil {
		return nil, fmt.Errorf("解密口令失败: %w", err)
	}
	target.Password = password
	secret, err := mwprobe.DecryptSecret(saved.Secret)
	if err != nil {
		return nil, fmt.Errorf("解密凭证失败: %w", err)
	}
	target.Secret = secret

	if strings.TrimSpace(saved.Params) != "" {
		params := map[string]string{}
		if err := json.Unmarshal([]byte(saved.Params), &params); err != nil {
			return nil, fmt.Errorf("目标高级参数损坏")
		}
		if password := params["sentinelPassword"]; target.Type == "redis" && password != "" && password != mwprobe.MaskedSecret {
			target.Secret = password
		}
		delete(params, "sentinelPassword")
		target.Params = params
	}
	if strings.TrimSpace(saved.AddrMap) != "" {
		addrMap := []mwprobe.AddrMap{}
		if err := json.Unmarshal([]byte(saved.AddrMap), &addrMap); err != nil {
			return nil, fmt.Errorf("目标地址映射损坏")
		}
		target.AddrMap = addrMap
	}

	if reason := mwprobe.NormalizeTarget(target); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return target, nil
}

var errMiddlewareTargetChanged = errors.New("middleware target changed")

type middlewareTestConfirmation struct {
	ConfirmWrite  bool   `json:"confirmWrite"`
	ProbeRevision string `json:"probeRevision"`
}

func (confirmation middlewareTestConfirmation) permits(saved model.MiddlewareTarget) bool {
	return !saved.AllowWrite || confirmation.ConfirmWrite && confirmation.ProbeRevision == middlewareProbeRevision(saved)
}

// middlewareProbeRevision 覆盖执行测试所用的连接配置，口令以存储中的密文参与计算。
func middlewareProbeRevision(target model.MiddlewareTarget) string {
	config, _ := json.Marshal([]any{
		target.ID, target.Type, target.Addrs, target.Username, target.Password, target.Secret, target.TLS,
		target.TLSInsecure, target.TimeoutSecond, withoutSentinelPassword(target.Params), target.AddrMap, target.AllowWrite, target.TestKeyPrefix,
	})
	return fmt.Sprintf("%x", sha256.Sum256(config))
}

func lockMiddlewareTarget(tx *gorm.DB, id uint, target *model.MiddlewareTarget) error {
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(target, id).Error
}

func sameProbeConfig(a, b model.MiddlewareTarget) bool {
	return sameProbeSettings(a, b) && a.Password == b.Password && a.Secret == b.Secret
}

func sameProbeSettings(a, b model.MiddlewareTarget) bool {
	return a.Type == b.Type && a.Addrs == b.Addrs && a.Username == b.Username &&
		a.TLS == b.TLS && a.TLSInsecure == b.TLSInsecure &&
		a.TimeoutSecond == b.TimeoutSecond && a.Params == b.Params && a.AddrMap == b.AddrMap &&
		a.AllowWrite == b.AllowWrite && a.TestKeyPrefix == b.TestKeyPrefix
}

// recordMiddlewareHistory 在同一事务中写入历史、更新摘要和裁剪旧记录。
func (h *DataSourceHandler) recordMiddlewareHistory(c *gin.Context, saved model.MiddlewareTarget, target *mwprobe.Target, report *mwprobe.Report) error {
	stagesJSON, err := json.Marshal(report.Stages)
	if err != nil {
		return err
	}
	history := model.MiddlewareTestHistory{
		TargetID:      saved.ID,
		TargetName:    saved.Name,
		Type:          report.Type,
		Endpoint:      strings.Join(target.Addrs, ","),
		Success:       report.Success,
		RootCode:      report.RootCode,
		RootCause:     report.RootCause,
		FailedStage:   report.FailedStage,
		StageCount:    len(report.Stages),
		DurationMS:    report.TotalMS,
		Stages:        string(stagesJSON),
		CleanupStatus: report.CleanupStatus,
		Operator:      c.GetString("username"),
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
	defer cancel()
	return h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current model.MiddlewareTarget
		if err := lockMiddlewareTarget(tx, saved.ID, &current); err != nil {
			return err
		}
		history.CheckedAt = time.Now()
		if err := tx.Create(&history).Error; err != nil {
			return err
		}
		if sameProbeConfig(current, saved) {
			result := "normal"
			if !report.Success {
				result = "abnormal"
			} else if report.HasWarnings() {
				result = "warning"
			}
			err := tx.Model(&current).UpdateColumns(map[string]any{
				"last_result": result, "last_test_at": history.CheckedAt, "last_error": report.RootCause,
			}).Error
			if err != nil {
				return err
			}
		}
		var oldestKept model.MiddlewareTestHistory
		query := tx.Select("id").Where("target_id = ?", saved.ID).Order("id DESC").Offset(49).Take(&oldestKept)
		if errors.Is(query.Error, gorm.ErrRecordNotFound) {
			return nil
		}
		if query.Error != nil {
			return query.Error
		}
		return tx.Where("target_id = ? AND id < ?", saved.ID, oldestKept.ID).Delete(&model.MiddlewareTestHistory{}).Error
	})
}

// maskMiddlewareTarget 列表展示时把口令替换成脱敏值。
func maskMiddlewareTarget(target *model.MiddlewareTarget) {
	target.ProbeRevision = middlewareProbeRevision(*target)
	if params := withoutSentinelPassword(target.Params); params != target.Params {
		target.Params = params
		target.Secret = mwprobe.MaskedSecret
	}
	if strings.TrimSpace(target.Password) != "" {
		target.Password = mwprobe.MaskedSecret
	}
	if strings.TrimSpace(target.Secret) != "" {
		target.Secret = mwprobe.MaskedSecret
	}
}

func withoutSentinelPassword(raw string) string {
	var params map[string]string
	if json.Unmarshal([]byte(raw), &params) != nil {
		return "{}"
	}
	if _, exists := params["sentinelPassword"]; !exists {
		return raw
	}
	delete(params, "sentinelPassword")
	clean, _ := json.Marshal(params)
	return string(clean)
}

// isReadonlyRequest 判断当前请求是否来自只读账号。
func isReadonlyRequest(c *gin.Context) bool {
	if v, ok := c.Get("readonly_user"); ok {
		if flag, ok := v.(bool); ok && flag {
			return true
		}
	}
	return false
}
