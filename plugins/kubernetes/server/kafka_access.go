package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/pkg/relaywire"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
	ka "github.com/ydcloud-dy/opshub/plugins/kubernetes/service/kafkaaccess"
	"gorm.io/gorm"
)

type kafkaTicket struct {
	user    uint
	stamp   string
	expires time.Time
}

func registerKafkaAccess(router *gin.RouterGroup, db *gorm.DB, clusters *service.ClusterService) {
	var mu sync.Mutex
	tickets := map[string]kafkaTicket{}
	slots := make(chan struct{}, 6)
	router.POST("/kafka-access/:operation", func(c *gin.Context) {
		if !RequireAdmin(c, db) {
			return
		}
		user, _ := GetCurrentUserID(c)
		c.Header("Cache-Control", "no-store")
		fail := func(msg string) { c.JSON(200, gin.H{"code": 400, "message": msg}) }
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		var req ka.Request
		if c.ShouldBindJSON(&req) != nil || req.Cluster == 0 {
			fail("请选择有效集群")
			return
		}
		op := c.Param("operation")
		if op != "scan" && op != "preview" && op != "commit" && op != "progress" {
			fail("操作无效")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
		defer cancel()
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-ctx.Done():
			fail("检查繁忙，请稍后重试")
			return
		}
		cfg, e := clusters.GetRESTConfig(req.Cluster, user)
		if e != nil {
			fail("无法加载该集群连接")
			return
		}
		cli, e := ka.New(cfg)
		if e != nil {
			fail("无法建立 Kubernetes 客户端")
			return
		}
		if op == "progress" {
			row, err := cli.Progress(ctx, req)
			if err != nil {
				fail(err.Error())
				return
			}
			c.JSON(200, gin.H{"code": 200, "data": row})
			return
		}
		if op == "scan" {
			rows, err := cli.Scan(ctx)
			if err != nil {
				fail(err.Error())
				return
			}
			c.JSON(200, gin.H{"code": 200, "data": rows})
			return
		}
		stamp := ""
		if op == "commit" {
			mu.Lock()
			t, ok := tickets[req.Token]
			delete(tickets, req.Token)
			mu.Unlock()
			if !ok || t.user != user || !time.Now().Before(t.expires) || t.stamp == "" {
				fail("预览失效，请重新预览")
				return
			}
			stamp = t.stamp
		}
		out, err := cli.Change(ctx, req, stamp)
		if err != nil {
			fail(err.Error())
			return
		}
		if op == "preview" {
			mu.Lock()
			defer mu.Unlock()
			for k, v := range tickets {
				if time.Now().After(v.expires) {
					delete(tickets, k)
				}
			}
			if len(tickets) >= 512 {
				fail("预览繁忙，请稍后重试")
				return
			}
			out.Token = relaywire.ID()
			tickets[out.Token] = kafkaTicket{user, out.Stamp, time.Now().Add(3 * time.Minute)}
		}
		c.JSON(200, gin.H{"code": 200, "data": out})
	})
}
