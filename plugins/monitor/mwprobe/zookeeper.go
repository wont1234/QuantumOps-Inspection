package mwprobe

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	zkGetACL   int32 = 6
	zkChildren int32 = 8
	zkSASL     int32 = 102
	zkClose    int32 = -11
)

type ZooKeeperProber struct{}

func init() { Register(&ZooKeeperProber{}) }

func (*ZooKeeperProber) Type() string { return "zookeeper" }

func (*ZooKeeperProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)
	results := probeProtocolPorts(ctx, t, normalizeAddrs(t, "2181"))
	if ok, _ := summarizeTCP(c, StageKeyTCP, "ZooKeeper 客户端端口", results); ok == 0 {
		return Report{}
	}
	addr := firstReachable(results)
	started := time.Now()
	conn, err := dialAddr(ctx, addr, t.Timeout, tlsConfig(t))
	if err != nil {
		c.result(started, StageKeyHandshake, "ZooKeeper 会话", "建立连接失败", err, "", nil)
		return Report{}
	}
	defer conn.Close()
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopCancel()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	client := zkWire{conn: conn}
	session, timeout, err := client.connect(int32(t.Timeout.Milliseconds()))
	if !c.result(started, StageKeyHandshake, "ZooKeeper 会话", "协商会话", err, "请核对端口与 TLS 配置",
		map[string]any{"endpoint": addr, "sessionID": fmt.Sprintf("%x", session), "sessionTimeoutMs": timeout}) {
		return Report{}
	}
	defer func() { _ = client.send(zkClose, nil) }()
	if t.Username != "" || t.Password != "" {
		started = time.Now()
		host, _, _ := net.SplitHostPort(addr)
		digestURI := t.Param("digestURI")
		if digestURI == "" {
			digestURI = "zookeeper/" + host
		}
		err := client.digestMD5(t.Username, t.Password, t.Param("realm"), digestURI)
		if !c.result(started, StageKeyAuth, "SASL DIGEST-MD5", "校验客户端及服务端凭据", err, "请核对 JAAS、用户名、密码、realm 和 digest-uri", nil) {
			return Report{}
		}
	}
	path := t.Param("path")
	if path == "" {
		path = "/"
	}
	started = time.Now()
	payload := append(zkBuffer([]byte(path)), 0) // watch=false
	reply, err := client.request(zkChildren, payload)
	count := int32(0)
	if err == nil {
		count, err = zkVectorCount(reply)
	}
	if !c.result(started, StageKeyRead, "列出子节点", "读取 znode 的子节点数量", err, "请核对路径和读权限", map[string]any{"path": path, "children": count}) {
		return Report{}
	}
	started = time.Now()
	reply, err = client.request(zkGetACL, zkBuffer([]byte(path)))
	if err == nil {
		count, err = zkVectorCount(reply)
	}
	if err != nil {
		c.add(Stage{Key: StageKeyRead, Name: "读取 ACL", Status: StatusWarn, DurationMS: elapsedMS(started),
			Detail: "未能读取 ACL", Err: err.Error(), Hint: "受限账号可能缺少 ACL 查看权限"})
	} else {
		c.result(started, StageKeyRead, "读取 ACL", "已读取 znode 权限条目数量", nil, "", map[string]any{"aclCount": count})
	}
	return Report{}
}

type zkWire struct {
	conn net.Conn
	xid  int32
}

func (z *zkWire) connect(timeout int32) (uint64, int32, error) {
	// protocolVersion, lastZxidSeen, timeOut, sessionId, passwd, readOnly
	request := make([]byte, 24)
	binary.BigEndian.PutUint32(request[12:16], uint32(timeout))
	request = append(request, zkBuffer(make([]byte, 16))...)
	request = append(request, 0)
	if err := writeWireFrame(z.conn, request); err != nil {
		return 0, 0, err
	}
	reply, err := readWireFrame(z.conn)
	if err != nil {
		return 0, 0, err
	}
	if len(reply) < 20 || binary.BigEndian.Uint32(reply[:4]) != 0 {
		return 0, 0, fmt.Errorf("无效的 ZooKeeper 会话响应")
	}
	session, accepted := binary.BigEndian.Uint64(reply[8:16]), int32(binary.BigEndian.Uint32(reply[4:8]))
	if session == 0 || accepted <= 0 {
		return 0, 0, fmt.Errorf("ZooKeeper 拒绝创建会话")
	}
	return session, accepted, nil
}

func (z *zkWire) send(op int32, payload []byte) error {
	z.xid++
	request := make([]byte, 8, 8+len(payload))
	binary.BigEndian.PutUint32(request[:4], uint32(z.xid))
	binary.BigEndian.PutUint32(request[4:8], uint32(op))
	return writeWireFrame(z.conn, append(request, payload...))
}

func (z *zkWire) request(op int32, payload []byte) ([]byte, error) {
	if err := z.send(op, payload); err != nil {
		return nil, err
	}
	for {
		reply, err := readWireFrame(z.conn)
		if err != nil {
			return nil, err
		}
		if len(reply) < 16 {
			return nil, fmt.Errorf("无效的 ZooKeeper 响应头")
		}
		xid := int32(binary.BigEndian.Uint32(reply[:4]))
		if xid == -1 { // 会话通知没有普通请求 ID。
			continue
		}
		if xid != z.xid {
			return nil, fmt.Errorf("ZooKeeper 响应请求 ID 不匹配")
		}
		if code := int32(binary.BigEndian.Uint32(reply[12:16])); code != 0 {
			return nil, fmt.Errorf("ZooKeeper 返回错误码 %d", code)
		}
		return reply[16:], nil
	}
}

func (z *zkWire) sasl(token string) (string, error) {
	reply, err := z.request(zkSASL, zkBuffer([]byte(token)))
	if err != nil {
		return "", err
	}
	n, err := zkVectorCount(reply)
	if err != nil || int(n) != len(reply)-4 {
		return "", fmt.Errorf("无效的 ZooKeeper SASL token 长度")
	}
	return string(reply[4:]), nil
}

func zkVectorCount(data []byte) (int32, error) {
	if len(data) < 4 {
		return 0, io.ErrUnexpectedEOF
	}
	n := int32(binary.BigEndian.Uint32(data[:4]))
	if n < 0 || int(n) > len(data)-4 {
		return 0, fmt.Errorf("无效的 ZooKeeper 向量长度")
	}
	return n, nil
}

func zkBuffer(value []byte) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(value))), value...)
}
