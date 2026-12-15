package mwprobe

import (
	"context"
	"errors"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type RabbitMQProber struct{}

func init() { Register(&RabbitMQProber{}) }

func (*RabbitMQProber) Type() string { return "rabbitmq" }

func (*RabbitMQProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)
	port := "5672"
	if t.TLS {
		port = "5671"
	}
	results := probeProtocolPorts(ctx, t, normalizeAddrs(t, port))
	if ok, _ := summarizeTCP(c, StageKeyTCP, "RabbitMQ AMQP 端口", results); ok == 0 {
		return Report{}
	}
	addr := firstReachable(results)
	started := time.Now()
	transport, err := dialAddr(ctx, addr, t.Timeout, tlsConfig(t))
	if err != nil {
		c.result(started, StageKeyHandshake, "AMQP 握手", "传输连接失败", err, "", nil)
		return Report{}
	}
	defer transport.Close()
	stopCancel := context.AfterFunc(ctx, func() { _ = transport.Close() })
	defer stopCancel()

	username, password := t.Username, t.Password
	if username == "" && password == "" {
		username, password = "guest", "guest"
	}
	vhost := t.Param("vhost")
	if vhost == "" {
		vhost = "/"
	}
	conn, err := amqp.Open(transport, amqp.Config{
		Vhost:      vhost,
		SASL:       []amqp.Authentication{&amqp.PlainAuth{Username: username, Password: password}},
		Properties: amqp.Table{"connection_name": "opshub-probe"},
		FrameSize:  131072,
	})
	if err != nil {
		key := StageKeyHandshake
		var protocolErr *amqp.Error
		if errors.Is(err, amqp.ErrCredentials) || errors.Is(err, amqp.ErrSASL) || errors.Is(err, amqp.ErrVhost) ||
			(errors.As(err, &protocolErr) && protocolErr.Code == amqp.AccessRefused) {
			key = StageKeyAuth
		}
		c.result(started, key, "AMQP 握手与认证", "无法打开目标虚拟主机", err, "请核对用户名、密码、VHost 权限及 TLS 配置",
			map[string]any{"endpoint": addr, "vhost": vhost})
		return Report{}
	}
	defer conn.Close()
	c.result(started, StageKeyHandshake, "AMQP 握手与认证", "已打开目标虚拟主机", nil, "",
		map[string]any{"endpoint": addr, "vhost": vhost, "version": conn.Properties["version"], "product": conn.Properties["product"]})

	started = time.Now()
	channel, err := conn.Channel()
	if !c.result(started, StageKeyRead, "AMQP Channel", "打开 AMQP Channel", err, "请核对服务器连接和通道限制", nil) {
		return Report{}
	}
	defer channel.Close()
	if name := t.Param("queue"); name != "" {
		started = time.Now()
		queue, err := channel.QueueDeclarePassive(name, false, false, false, false, nil)
		c.result(started, StageKeyRead, "检查已有队列", "被动查询队列状态", err, "请核对队列名称和访问权限",
			map[string]any{"queue": name, "messages": queue.Messages, "consumers": queue.Consumers})
	}
	return Report{}
}
