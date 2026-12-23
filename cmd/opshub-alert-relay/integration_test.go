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
			Data    struct{ Token, PairCode string }
			Message string
		}
		if json.NewDecoder(resp.Body).Decode(&result) != nil || resp.StatusCode != code {
			t.Fatalf("%s %d %s", body, resp.StatusCode, result.Message)
		}
		if result.Data.PairCode != "" {
			return result.Data.PairCode
		}
		return result.Data.Token
	}
	policyURL := srv.URL + "/api/v1/alert-relay/volume-policy"
	readPolicy := func() alertrelay.VolumePolicy {
		resp, e := http.Get(policyURL)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		var current struct {
			Data struct{ Policy alertrelay.VolumePolicy }
		}
		if json.NewDecoder(resp.Body).Decode(&current) != nil || !current.Data.Policy.Valid() {
			t.Fatal("policy read")
		}
		return current.Data.Policy
	}
	savePolicy := func(p alertrelay.VolumePolicy, code int) {
		b, _ := json.Marshal(p)
		resp, e := http.Post(policyURL, "application/json", strings.NewReader(string(b)))
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		if resp.StatusCode != code {
			t.Fatalf("policy save %d expected %d", resp.StatusCode, code)
		}
	}
	old := readPolicy()
	next := old
	next.Database.Severe = next.Database.Urgent
	savePolicy(next, 400)
	next = old
	next.Database.Delay = 20
	if old.Database.Delay == 20 {
		next.Database.Delay = 15
	}
	savePolicy(next, 200)
	savePolicy(old, 409)
	active := readPolicy()
	if active.Version != old.Version+1 || active.Database.Delay != next.Database.Delay {
		t.Fatal("policy not persisted")
	}
	token := control(`{"action":"rotate"}`, 200)
	a := agent{config: config{Platform: srv.URL, Token: token, BotID: "mock", Secret: "dummy"}, pair: "bind-it", expires: time.Now().Add(time.Minute), save: func(config) error { return nil }}
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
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
		samples = append(samples, alertrelay.Sample{Kind: "PVC", PolicyVersion: active.Version, RepeatSeconds: 7200, Cluster: "dbs", Identity: fmt.Sprint(i), Detail: fmt.Sprintf("volume-%d", i), Level: 3, Immediate: true})
	}
	observe := func() { alertrelay.Observe(db, "pvc-test", samples) }
	observe()
	msg := poll()
	if !strings.Contains(msg, "volume-0") || !strings.Contains(msg, "volume-1") {
		t.Fatal(msg)
	}
	var cfg alertrelay.RelayConfig
	if db.First(&cfg, 1).Error != nil || cfg.NextUrgent == 0 {
		t.Fatal("missing urgent rate limit")
	}
	a.Result = "failed"
	if poll() != "" {
		t.Fatal("backoff")
	}
	db.Model(&alertrelay.RelayIncident{}).Where("scope=?", "pvc-test").Update("next_try", 0)
	if poll() != "" {
		t.Fatal("rate limit")
	}
	db.Model(&alertrelay.RelayConfig{}).Where("id=1").Update("next_urgent", 0)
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
	code := control(`{"action":"pairGroup"}`, 200)
	var f frame
	f.Cmd = "aibot_msg_callback"
	f.Body.Chat, f.Body.ChatID, f.Body.Type = "group", "chat-a", "text"
	f.Body.Text.Content = "@哈基米一号 绑定告警 " + code
	f.Body.From.User = "stranger"
	a.bind(f)
	if a.groupCode != "" {
		t.Fatal("stranger accepted")
	}
	f.Body.From.User = a.User
	a.bind(f)
	if poll() != "" {
		t.Fatal("unexpected delivery on binding")
	}
	readCfg := func() alertrelay.RelayConfig {
		var c alertrelay.RelayConfig
		if err := db.First(&c, 1).Error; err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := readCfg()
	if c.GroupRef == "" || c.GroupID != "chat-a" || c.GroupTested || c.Mode != "personal" || c.GroupCode != "" {
		t.Fatal("binding not isolated")
	}
	both := fmt.Sprintf(`{"action":"save","enabled":true,"pvc":true,"node":true,"mode":"both","groupPVC":3,"groupNode":true,"groupRef":"%s"}`, c.GroupRef)
	control(both, 400)
	control(fmt.Sprintf(`{"action":"testGroup","groupRef":"%s"}`, c.GroupRef), 200)
	sub2, stop2 := context.WithCancel(ctx)
	defer stop2()
	go func() { done <- a.session(sub2) }()
	select {
	case got := <-received:
		if got != "chat-a/test" {
			t.Fatal(got)
		}
	case e := <-done:
		t.Fatal(e)
	case <-ctx.Done():
		t.Fatal("no group test")
	}
	for !readCfg().GroupTested {
		if ctx.Err() != nil {
			t.Fatal("missing group acknowledgement")
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop2()
	<-done
	control(both, 200)
	for i := range samples {
		samples[i].Level = 3
	}
	db.Model(&alertrelay.RelayConfig{}).Where("id=1").Updates(map[string]any{"next_urgent": 0, "next_pvc": 0})
	observe()
	take := func(result string) string {
		d, e := a.poll(ctx, "ready", true)
		if e != nil || d.Receipt == "" || !strings.Contains(d.Text, "volume-1") {
			t.Fatalf("missing alert %v %v", e, d.Text)
		}
		a.storeResult(d.Receipt, result)
		return d.GroupID
	}
	first := take("ok")
	second := take("failed")
	if first == second || first+second != "chat-a" || poll() != "" {
		t.Fatal("destinations or dedup")
	}
	db.Model(&alertrelay.RelayIncident{}).Where("next_try>0").Update("next_try", 0)
	if poll() != "" {
		t.Fatal("retry bypassed throttle")
	}
	db.Model(&alertrelay.RelayConfig{}).Where("id=1").Updates(map[string]any{"next_urgent": 0, "next_group_urgent": 0})
	if take("ok") != second || poll() != "" {
		t.Fatal("retry duplicated successful destination")
	}
	for i := range samples {
		samples[i].Level = 2
		samples[i].Immediate = false
	}
	observe()
	observe()
	if poll() != "" {
		t.Fatal("unexpected downgrade")
	}
	for i := range samples {
		samples[i].Level = 0
	}
	observe()
	observe()
	if take("ok") == take("ok") || poll() != "" {
		t.Fatal("recovery")
	}
	control(strings.Replace(both, "both", "group", 1), 200)
	for i := range samples {
		samples[i].Level = 2
	}
	observe()
	observe()
	if poll() != "" {
		t.Fatal("group severity filter")
	}
	control(fmt.Sprintf(`{"action":"unbindGroup","groupRef":"%s"}`, c.GroupRef), 200)
	if readCfg().Binding != a.Binding || readCfg().Mode != "personal" || !readCfg().Enabled {
		t.Fatal("lost personal binding")
	}
	control(`{"action":"revoke"}`, 200)
	if readPolicy() != active {
		t.Fatal("policy lost on revoke")
	}
	old.Version = active.Version
	savePolicy(old, 200)
	if _, e := a.poll(ctx, "ready", true); e == nil {
		t.Fatal("revoked token accepted")
	}
}
