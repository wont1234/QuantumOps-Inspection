package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/ydcloud-dy/opshub/pkg/alertrelay"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// 仅使用隔离的本地测试数据库与模拟企业微信端点。
func TestRelayEndToEnd(t *testing.T) {
	if os.Getenv("OPSHUB_RELAY_TEST") != "local" {
		t.Skip("requires isolated relay_test")
	}
	db, err := gorm.Open(mysql.Open("root@tcp(127.0.0.1:34672)/relay_test?parseTime=true"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	alertrelay.Register(db, "test-jwt-key", router.Group("/api/v1"), router.Group("/api/v1/public"), func(c *gin.Context) { c.Next() })
	srv := httptest.NewServer(router)
	defer srv.Close()
	control := func(body string, code int) string {
		resp, e := http.Post(srv.URL+"/api/v1/alert-relay", "application/json", strings.NewReader(body))
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		var result struct {
			Data    struct{ Token string }
			Message string
		}
		if json.NewDecoder(resp.Body).Decode(&result) != nil || resp.StatusCode != code {
			t.Fatalf("%s %d %s", body, resp.StatusCode, result.Message)
		}
		return result.Data.Token
	}
	token := control(`{"action":"rotate"}`, 200)
	a := agent{config: config{Platform: srv.URL, Token: token, BotID: "mock", Secret: "dummy"}, pair: "bind-it", expires: time.Now().Add(time.Minute), save: func(config) error { return nil }}
	ctx, cancel := context.WithTimeout(context.Background(), 46*time.Second)
	defer cancel()
	poll := func() string {
		d, e := a.poll(ctx, "ready", true)
		if e != nil {
			t.Fatal(e)
		}
		if d.Receipt != "" {
			a.storeResult(d.Receipt, "ok")
		}
		return d.Text
	}
	enable := `{"action":"save","enabled":true,"pvc":true,"node":true}`
	control(enable, 400)
	control(`{"action":"test"}`, 400)
	received := make(chan string, 1)
	ws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, e := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer conn.Close()
		for {
			var f struct {
				Cmd     string
				Headers map[string]string
				Body    struct {
					ChatID   string
					Markdown struct{ Content string }
				}
			}
			if conn.ReadJSON(&f) != nil {
				return
			}
			conn.WriteJSON(gin.H{"headers": f.Headers, "errcode": 0})
			if f.Cmd == "aibot_subscribe" {
				for _, chat := range []string{"group", "single"} {
					conn.WriteJSON(gin.H{"cmd": "aibot_msg_callback", "body": gin.H{"chattype": chat, "from": gin.H{"userid": "user-" + chat}, "msgtype": "text", "text": gin.H{"content": "bind-it"}}})
				}
			}
			if f.Cmd == "aibot_send_msg" {
				received <- f.Body.ChatID + "/" + f.Body.Markdown.Content
			}
		}
	}))
	defer ws.Close()
	a.url = "ws" + strings.TrimPrefix(ws.URL, "http")
	sub, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- a.session(sub) }()
	for {
		var c alertrelay.RelayConfig
		if db.First(&c, 1).Error == nil && c.Status == "ready" {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("not bound")
		}
		time.Sleep(25 * time.Millisecond)
	}
	control(`{"action":"test"}`, 200)
	select {
	case s := <-received:
		if s != "user-single/test" {
			t.Fatal(s)
		}
	case e := <-done:
		t.Fatal(e)
	case <-ctx.Done():
		t.Fatal("timeout")
	}
	for {
		var cfg alertrelay.RelayConfig
		if db.First(&cfg, 1).Error == nil && cfg.Tested {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("test was not acknowledged")
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop()
	<-done
	other := a
	other.Binding = "01234567890123456789012345678901"
	if _, e := other.poll(ctx, "ready", true); e == nil {
		t.Fatal("different user accepted")
	}
	control(enable, 200)
	samples := []alertrelay.Sample{}
	for i := 0; i < 2; i++ {
		samples = append(samples, alertrelay.Sample{Kind: "PVC", Cluster: "dbs", Identity: fmt.Sprint(i), Detail: fmt.Sprintf("volume-%d", i), Level: 3, Immediate: true})
	}
	observe := func() { alertrelay.Observe(db, "pvc-test", samples) }
	observe()
	msg := poll()
	if !strings.Contains(msg, "volume-0") || !strings.Contains(msg, "volume-1") {
		t.Fatal(msg)
	}
	a.Result = "failed"
	if poll() != "" {
		t.Fatal("backoff")
	}
	db.Model(&alertrelay.RelayIncident{}).Where("scope=?", "pvc-test").Update("next_try", 0)
	if poll() != msg || poll() != "" {
		t.Fatal("retry or dedup")
	}
	for i := range samples {
		samples[i].Level = 0
	}
	observe()
	observe()
	if !strings.Contains(poll(), "恢复") || poll() != "" {
		t.Fatal("recovery")
	}
	control(`{"action":"revoke"}`, 200)
	if _, e := a.poll(ctx, "ready", true); e == nil {
		t.Fatal("revoked token accepted")
	}
}
