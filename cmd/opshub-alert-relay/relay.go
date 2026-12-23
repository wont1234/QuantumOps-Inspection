package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/ydcloud-dy/opshub/pkg/relaywire"
)

const endpoint = "wss://openws.work.weixin.qq.com/"

type config struct {
	Platform, Token, BotID, Secret, User, Binding string
	Receipt, Result                               string
}
type agent struct {
	config
	groupCode, groupID string
	save               func(config) error
	pair               string
	expires            time.Time
	url                string
	last               int64
}

var client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (a *agent) poll(ctx context.Context, status string, pull bool) (relaywire.Delivery, error) {
	var d relaywire.Delivery
	a.last = max(time.Now().UnixMilli(), a.last+1)
	p := relaywire.Poll{GroupCapable: true, GroupCode: a.groupCode, GroupID: a.groupID, Binding: a.Binding, ID: relaywire.ID(), Time: a.last, Status: status, Ready: pull, Receipt: a.Receipt, Result: a.Result}
	body, err := relaywire.Seal(a.Token, "poll", p)
	if err != nil {
		return d, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", a.Platform+relaywire.Path, bytes.NewReader(body))
	if err != nil {
		return d, errors.New("平台地址格式错误")
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := client.Do(req)
	if err != nil {
		return d, errors.New("无法连接平台，请检查地址、网络及证书")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 409 {
		return d, errors.New("代理绑定冲突或状态写入失败，请检查是否已绑定其他接收人，变更接收人需重置令牌")
	}
	if resp.StatusCode != 200 {
		return d, fmt.Errorf("平台 HTTP %d，请核对令牌、系统时间及版本", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32768))
	if err != nil || relaywire.Open(a.Token, "reply/"+p.ID, raw, &d) != nil || d.ID != p.ID {
		return d, errors.New("平台应答校验失败")
	}
	a.groupCode, a.groupID = "", ""
	if a.Receipt != "" {
		a.Receipt, a.Result = "", ""
		if err := a.save(a.config); err != nil {
			return d, errors.New("无法写入本地回执状态")
		}
	}
	return d, nil
}

type frame struct {
	Cmd     string `json:"cmd"`
	Headers struct {
		ID string `json:"req_id"`
	} `json:"headers"`
	Code *int `json:"errcode"`
	Body struct {
		Type   string `json:"msgtype"`
		ChatID string `json:"chatid"`
		Chat   string `json:"chattype"`
		From   struct {
			User string `json:"userid"`
		} `json:"from"`
		Text struct {
			Content string `json:"content"`
		} `json:"text"`
		Event struct {
			Type string `json:"eventtype"`
		} `json:"event"`
	} `json:"body"`
}

func (a *agent) bind(f frame) error {
	// 仅接受已绑定个人本人在群中发出的指定指令。配对码和会话 ID 不写日志。
	if a.User != "" && f.Cmd == "aibot_msg_callback" && f.Body.Chat == "group" && f.Body.Type == "text" && f.Body.From.User == a.User && len(f.Body.ChatID) > 0 && len(f.Body.ChatID) <= 256 && f.Body.ChatID != a.User {
		parts := strings.Fields(f.Body.Text.Content)
		if len(parts) == 3 && strings.HasPrefix(parts[0], "@") {
			parts = parts[1:]
		}
		if len(parts) == 2 && parts[0] == "绑定告警" && len(parts[1]) == 12 {
			a.groupID, a.groupCode = f.Body.ChatID, parts[1]
		}
		return nil
	}
	if a.User != "" || a.pair == "" || time.Now().After(a.expires) || f.Cmd != "aibot_msg_callback" || f.Body.Chat != "single" || f.Body.Type != "text" || strings.TrimSpace(f.Body.Text.Content) != a.pair || f.Body.From.User == "" {
		return nil
	}
	next := a.config
	next.User = f.Body.From.User
	next.Binding = relaywire.ID()
	if err := a.save(next); err != nil {
		return errors.New("保存个人绑定失败")
	}
	a.config = next
	a.pair = ""
	log.Print("已绑定个人单聊，请在平台发送 test")
	return nil
}

func send(conn *websocket.Conn, cmd string, body any) (string, error) {
	id := cmd + "_" + relaywire.ID()
	msg := map[string]any{"cmd": cmd, "headers": map[string]string{"req_id": id}}
	if body != nil {
		msg["body"] = body
	}
	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return id, conn.WriteJSON(msg)
}

var authError = errors.New("机器人认证失败")

func (a *agent) session(ctx context.Context) error {
	dial := websocket.Dialer{HandshakeTimeout: 10 * time.Second, Proxy: http.ProxyFromEnvironment}
	conn, resp, err := dial.DialContext(ctx, a.url, nil)
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	if err != nil {
		return errors.New("无法建立企微长连接")
	}
	defer conn.Close()
	stop := make(chan struct{})
	defer close(stop)
	conn.SetReadLimit(1 << 20)
	frames := make(chan frame, 8)
	go func() {
		defer close(frames)
		for {
			var f frame
			if conn.ReadJSON(&f) != nil {
				return
			}
			select {
			case frames <- f:
			case <-stop:
				return
			}
		}
	}()
	auth, err := send(conn, "aibot_subscribe", map[string]string{"bot_id": a.BotID, "secret": a.Secret})
	if err != nil {
		return authError
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var ping, pending, receipt string
	var nextPing, nextPoll, pingDue, ackDue time.Time
	authDue := time.Now().Add(12 * time.Second)
	// 只有企微返回匹配请求的 errcode=0 才确认投递。超时保留不确定状态。
	defer func() {
		if receipt != "" {
			a.storeResult(receipt, "uncertain")
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case f, ok := <-frames:
			if !ok || f.Body.Event.Type == "disconnected_event" {
				return errors.New("企微连接中断")
			}
			if auth != "" {
				if f.Headers.ID != auth {
					continue
				}
				if f.Code == nil || *f.Code != 0 {
					return authError
				}
				auth = ""
				log.Print("企业微信长连接认证成功")
				nextPing = time.Now().Add(20 * time.Second)
				continue
			}
			if f.Cmd == "aibot_msg_callback" {
				was := a.User
				if err := a.bind(f); err != nil {
					return err
				}
				if a.User != was || a.groupCode != "" {
					nextPoll = time.Time{}
				}
				continue
			}
			if ping != "" && f.Headers.ID == ping {
				if f.Code == nil || *f.Code != 0 {
					return errors.New("企微心跳失败")
				}
				ping = ""
			}
			if pending != "" && f.Headers.ID == pending {
				result := "failed"
				if f.Code != nil && *f.Code == 0 {
					result = "ok"
					log.Print("企微已确认投递")
				} else if f.Code != nil {
					log.Printf("企微拒绝投递，错误码 %d", *f.Code)
				}
				a.storeResult(receipt, result)
				receipt, pending = "", ""
				nextPoll = time.Time{}
			}
		case now := <-tick.C:
			if auth != "" {
				if now.After(authDue) {
					return authError
				}
				continue
			}
			if ping != "" && now.After(pingDue) {
				return errors.New("企微心跳超时")
			}
			if pending != "" && now.After(ackDue) {
				return errors.New("企微回执超时")
			}
			if ping == "" && now.After(nextPing) {
				ping, err = send(conn, "ping", nil)
				if err != nil {
					return errors.New("心跳写入失败")
				}
				pingDue = now.Add(15 * time.Second)
				nextPing = now.Add(20 * time.Second)
			}
			if pending != "" || now.Before(nextPoll) {
				continue
			}
			status := "ready"
			if a.User == "" {
				status = "binding"
			}
			nextPoll = now.Add(30 * time.Second)
			d, e := a.poll(ctx, status, a.User != "")
			if e != nil {
				log.Print(e)
				continue
			}
			if d.Receipt == "" || d.Text == "" {
				continue
			}
			target := a.User
			if d.GroupID != "" {
				target = d.GroupID
			}
			receipt = d.Receipt
			pending, err = send(conn, "aibot_send_msg", map[string]any{"chatid": target, "msgtype": "markdown", "markdown": map[string]string{"content": d.Text}})
			if err != nil {
				return errors.New("消息写入失败")
			}
			ackDue = time.Now().Add(12 * time.Second)
		}
	}
}
func (a *agent) storeResult(id, result string) {
	a.Receipt, a.Result = id, result
	if a.save(a.config) != nil {
		log.Print("回执未能持久化，下次启动可能重复投递")
	}
}

func (a *agent) run(ctx context.Context) {
	delay := 5 * time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := a.session(ctx)
		if ctx.Err() != nil {
			return
		}
		status := "offline"
		if errors.Is(err, authError) {
			status = "auth_failed"
		}
		log.Print(err)
		if _, e := a.poll(ctx, status, false); e != nil {
			log.Print(e)
		}
		if time.Since(started) > time.Minute {
			delay = 5 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 45*time.Second)
	}
}
