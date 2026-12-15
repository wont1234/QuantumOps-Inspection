package mwprobe

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type MongoDBProber struct{}

func init() { Register(&MongoDBProber{}) }

func (*MongoDBProber) Type() string { return "mongodb" }

type mongoProbeDialer struct {
	dialer   net.Dialer
	remapper *Remapper
}

func (d *mongoProbeDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	actual, _ := d.remapper.Rewrite(addr)
	return d.dialer.DialContext(ctx, network, actual)
}

func (*MongoDBProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)
	addrs := normalizeAddrs(t, "27017")
	results := probeProtocolPorts(ctx, t, addrs)
	if ok, _ := summarizeTCP(c, StageKeyTCP, "MongoDB 入口端口", results); ok == 0 {
		return Report{}
	}
	remapper := NewRemapper(t.AddrMap)
	opts := options.Client().SetHosts(addrs).SetConnectTimeout(t.Timeout).SetServerSelectionTimeout(t.Timeout).
		SetDialer(&mongoProbeDialer{dialer: net.Dialer{Timeout: t.Timeout}, remapper: remapper}).SetAppName("opshub-probe")
	if config := tlsConfig(t); config != nil {
		opts.SetTLSConfig(config)
	}
	if t.Param("directConnection") == "true" {
		opts.SetHosts([]string{firstReachable(results)}).SetDirect(true)
	}
	if replicaSet := t.Param("replicaSet"); replicaSet != "" {
		opts.SetReplicaSet(replicaSet)
	}
	if t.Username != "" || t.Password != "" {
		authSource := t.Param("authSource")
		if authSource == "" {
			authSource = "admin"
		}
		opts.SetAuth(options.Credential{Username: t.Username, Password: t.Password, AuthSource: authSource,
			AuthMechanism: t.Param("authMechanism")})
	}
	started := time.Now()
	client, err := mongo.Connect(opts)
	if err != nil {
		c.result(started, StageKeyHandshake, "MongoDB 客户端", "连接参数无效", err, "", nil)
		return Report{}
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = client.Disconnect(closeCtx)
	}()

	admin := client.Database("admin")
	err = client.Ping(ctx, nil)
	if err != nil {
		key := StageKeyHandshake
		var commandErr mongo.CommandError
		if (errors.As(err, &commandErr) && (commandErr.Code == 18 || commandErr.Code == 13)) ||
			strings.Contains(strings.ToLower(err.Error()), "auth error") {
			key = StageKeyAuth
		}
		c.result(started, key, "MongoDB 握手与认证", "Ping 失败", err, "请核对认证库、账号、TLS 和副本集通告地址", nil)
		if hits := remapper.Hits(); len(hits) > 0 {
			c.ok(StageKeyDiscovery, "地址映射", "已尝试使用外部地址", map[string]any{"mappings": hits})
		}
		return Report{}
	}
	c.result(started, StageKeyHandshake, "MongoDB 握手与认证", "Ping 响应正常", nil, "", nil)
	var topology struct {
		SetName string   `bson:"setName"`
		Primary string   `bson:"primary"`
		Hosts   []string `bson:"hosts"`
		Msg     string   `bson:"msg"`
	}
	started = time.Now()
	err = admin.RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&topology)
	if commandErr, ok := err.(mongo.CommandError); ok && commandErr.Code == 59 {
		err = admin.RunCommand(ctx, bson.D{{Key: "isMaster", Value: 1}}).Decode(&topology)
	}
	if err == nil {
		c.result(started, StageKeyTopology, "MongoDB 拓扑", "已读取服务端通告信息", nil, "",
			map[string]any{"replicaSet": topology.SetName, "primary": topology.Primary, "hosts": topology.Hosts, "role": topology.Msg})
	} else {
		c.warn(StageKeyTopology, "MongoDB 拓扑", "查询拓扑失败", err, "", nil)
	}
	if hits := remapper.Hits(); len(hits) > 0 {
		c.ok(StageKeyDiscovery, "地址映射", "已使用外部地址连接", map[string]any{"mappings": hits})
	}

	var build struct {
		Version string `bson:"version"`
	}
	started = time.Now()
	err = admin.RunCommand(ctx, bson.D{{Key: "buildInfo", Value: 1}}).Decode(&build)
	if err != nil {
		c.warn(StageKeyRead, "读取版本", "无法执行 buildInfo", err, "请核对命令权限", nil)
	} else {
		c.result(started, StageKeyRead, "读取版本", "已读取服务端版本", nil, "", map[string]any{"version": build.Version})
	}
	return Report{}
}
