package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/biz"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	kubeadmin "github.com/ydcloud-dy/opshub/plugins/kubernetes/server"
	kube "github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"k8s.io/client-go/rest"
)

func (h *DataSourceHandler) promAdmin(c *gin.Context) bool {
	if isReadonlyContext(c) {
		c.JSON(403, gin.H{"code": 403, "message": "只读账号无法管理集群数据源"})
		return false
	}
	return kubeadmin.RequireAdmin(c, h.db)
}

type registeredRow struct {
	ID                  uint   `json:"id"`
	Name                string `json:"name"`
	MonitorDatasourceID *uint  `json:"monitorDatasourceId"`
	Status              int    `json:"status"`
}

func (h *DataSourceHandler) RegisteredPromClusters(c *gin.Context) {
	if !h.promAdmin(c) {
		return
	}
	var rows []registeredRow
	if err := h.db.WithContext(c.Request.Context()).Model(&models.Cluster{}).Select("id,name,monitor_datasource_id,status").Order("name").Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "读取已注册集群失败"})
		return
	}
	c.JSON(200, gin.H{"code": 0, "data": rows})
}

type promSelection struct {
	ID    uint   `json:"id" binding:"required"`
	Key   string `json:"key"`
	Port  int32  `json:"port"`
	Apply bool   `json:"apply"`
}

func (h *DataSourceHandler) SyncRegisteredProm(c *gin.Context) {
	if !h.promAdmin(c) {
		return
	}
	var req promSelection
	if c.ShouldBindJSON(&req) != nil || req.Apply && (req.Key == "" || req.Port <= 0) {
		c.JSON(400, gin.H{"code": 400, "message": "请选择集群和 Prometheus 服务"})
		return
	}
	result := func(state, message string, options []kube.PromEndpoint) {
		c.JSON(200, gin.H{"code": 0, "data": gin.H{"state": state, "message": message, "options": options}})
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()
	db := h.db.WithContext(ctx)
	var cluster models.Cluster
	if db.First(&cluster, req.ID).Error != nil || cluster.Status == models.ClusterStatusDisabled {
		result("failed", "集群不存在或已停用", nil)
		return
	}
	if cluster.MonitorDatasourceID != nil {
		result("bound", "已有关联，保持不变", nil)
		return
	}
	cfg, err := biz.NewClusterBiz(db).GetClusterRESTConfig(ctx, cluster.ID)
	if err != nil {
		result("failed", "读取集群连接配置失败", nil)
		return
	}
	cfg.Timeout = 10 * time.Second
	options, err := kube.DiscoverPromEndpoints(ctx, cfg)
	if err != nil {
		result("failed", "无法列出服务，请检查集群连接和 Service 读取权限", nil)
		return
	}
	if len(options) == 0 {
		result("empty", "未发现符合条件的 Prometheus Service", nil)
		return
	}
	if !req.Apply {
		result("ready", "", options)
		return
	}
	// 提交时重新发现，只使用服务器核实过的入口。
	for _, option := range options {
		if option.Key != req.Key || option.Port != req.Port {
			continue
		}
		if err := verifyRegisteredProm(ctx, cfg, option.Key); err != nil {
			result("failed", err.Error(), options)
			return
		}
		if err := bindRegisteredProm(db, cluster, cfg.Host, option); err != nil {
			result("failed", err.Error(), options)
			return
		}
		invalidateClusterNodesCache()
		result("synced", "已验证并关联", nil)
		return
	}
	result("failed", "服务或端口已变化，请重新发现", options)
}

func verifyRegisteredProm(ctx context.Context, cfg *rest.Config, endpoint string) error {
	data, _, err := kube.PromProxyRequest(ctx, cfg, endpoint, "/api/v1/query", map[string]string{"query": "vector(1)"})
	if err != nil {
		return err
	}
	var reply struct {
		Data struct {
			ResultType string
			Result     []struct{ Value []any }
		}
	}
	if json.Unmarshal(data, &reply) != nil || reply.Data.ResultType != "vector" || len(reply.Data.Result) != 1 || len(reply.Data.Result[0].Value) != 2 || reply.Data.Result[0].Value[1] != "1" {
		return errors.New("PromQL 验证未返回预期的 vector(1) 样本")
	}
	return nil
}

func bindRegisteredProm(db *gorm.DB, cluster models.Cluster, host string, opt kube.PromEndpoint) error {
	changed := errors.New("集群配置或关联已变化，请重新发现")
	conflict := errors.New("已有同名或同入口数据源，请在巡检配置中核对绑定")
	inactive := errors.New("已有同步数据源已禁用或入口不同，请核对原数据源")
	err := db.Transaction(func(tx *gorm.DB) error {
		var current models.Cluster
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, cluster.ID).Error; err != nil {
			return err
		}
		if current.MonitorDatasourceID != nil || current.KubeConfig != cluster.KubeConfig || current.Status == models.ClusterStatusDisabled {
			return changed
		}
		base := strings.TrimRight(host, "/") + opt.Key
		name := "Prometheus · " + current.Name
		if len([]rune(name)) > 100 {
			name = fmt.Sprintf("Prometheus · #%d", cluster.ID)
		}
		var ds model.DataSource
		lookup := tx.Where("registered_cluster_id = ?", cluster.ID).Limit(1).Find(&ds)
		if lookup.Error != nil {
			return lookup.Error
		}
		if lookup.RowsAffected == 0 {
			var count int64
			numeric := opt.Key[:strings.LastIndex(opt.Key, ":")+1] + fmt.Sprint(opt.Port) + "/proxy"
			if err := tx.Model(&ds).Where("name = ? OR url IN ?", name, []string{base, strings.TrimRight(host, "/") + numeric}).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return conflict
			}
			now := time.Now()
			ds = model.DataSource{Name: name, Type: "prometheus", URL: base, AuthType: "none", Enabled: true, RegisteredClusterID: &cluster.ID, ClusterName: current.Name, KubeNamespace: opt.Namespace, UseKubeProxy: true, Timeout: 15, Status: "normal", LastTestAt: &now, Description: "从 Kubernetes 同步，使用集群最新凭据"}
			if err := tx.Create(&ds).Error; err != nil {
				return err
			}
		} else if !ds.Enabled || !strings.HasSuffix(ds.URL, opt.Key) {
			return inactive
		}
		update := tx.Model(&models.Cluster{}).Where("id = ? AND monitor_datasource_id IS NULL", cluster.ID).Update("monitor_datasource_id", ds.ID)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return changed
		}
		return nil
	})
	if err != nil && err != changed && err != conflict && err != inactive {
		return errors.New("保存或关联失败，已取消本次写入，请刷新重试")
	}
	return err
}

func (h *DataSourceHandler) registeredQuery(ctx context.Context, ds *model.DataSource, method, path string, params map[string]string) (any, int, error) {
	if method != http.MethodGet {
		return nil, 0, errors.New("集群同步数据源仅支持只读查询")
	}
	data, status, err := kube.RegisteredPromRequest(ctx, h.db, *ds.RegisteredClusterID, ds.URL, path, params)
	if err != nil {
		return nil, status, err
	}
	var out any
	err = json.Unmarshal(data, &out)
	return out, status, err
}

func (h *DataSourceHandler) deleteRegistered(c *gin.Context, id uint) {
	if !h.promAdmin(c) {
		return
	}
	err := h.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Cluster{}).Where("monitor_datasource_id = ?", id).Update("monitor_datasource_id", nil).Error; err != nil {
			return err
		}
		return tx.Delete(&model.DataSource{}, id).Error
	})
	if err != nil {
		c.JSON(500, gin.H{"code": 500, "message": "删除同步数据源失败"})
		return
	}
	invalidateClusterNodesCache()
	c.JSON(200, gin.H{"code": 0, "message": "已删除并解除关联"})
}
