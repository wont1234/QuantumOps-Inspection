package mwprobe

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"
)

const (
	rocketSend          = 10
	rocketBrokerRuntime = 28
	rocketMaxOffset     = 30
	rocketTopicRoute    = 105
	rocketClusterInfo   = 106
)

type RocketMQProber struct{}

func init() { Register(&RocketMQProber{}) }

func (*RocketMQProber) Type() string { return "rocketmq" }

type rocketHeader struct {
	Code     int               `json:"code"`
	Language string            `json:"language"`
	Version  int               `json:"version"`
	Opaque   int               `json:"opaque"`
	Flag     int               `json:"flag"`
	Ext      map[string]string `json:"extFields"`
}

type rocketResponseError int

func (e rocketResponseError) Error() string { return fmt.Sprintf("RocketMQ 响应码 %d", int(e)) }

type rocketBroker struct {
	Name  string            `json:"brokerName"`
	Addrs map[string]string `json:"brokerAddrs"`
}

type rocketRoute struct {
	Brokers []rocketBroker          `json:"brokerDatas"`
	Cluster map[string]rocketBroker `json:"brokerAddrTable"`
}

// 保留 NameServer 返回的名称和编号，便于按 Service 核实映射，不能按 IP 排序猜测编号。
func rocketEndpoints(route rocketRoute) ([]string, []string, map[string]string) {
	brokers := make(map[string]string)
	for name, broker := range route.Cluster {
		if broker.Name == "" {
			broker.Name = name
		}
		route.Brokers = append(route.Brokers, broker)
	}
	var advertised, masters []string
	for _, broker := range route.Brokers {
		for id, addr := range broker.Addrs {
			if !validEndpoint(addr, true) {
				continue
			}
			advertised = append(advertised, addr)
			if broker.Name != "" && len(brokers) < 128 {
				brokers[addr] = broker.Name + " · ID " + id
			}
			if id == "0" {
				masters = append(masters, addr)
			}
		}
	}
	return advertised, masters, brokers
}

func (*RocketMQProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)
	topic := t.Param("topic")
	if t.AllowWrite && (topic == "" || topic == "TBW102") {
		c.fail(StageKeyWrite, "写入前检查", "请指定已存在的专用测试 Topic", nil, "", nil)
		return Report{}
	}
	results := probeProtocolPorts(ctx, t, normalizeAddrs(t, "9876"))
	if ok, _ := summarizeTCP(c, StageKeyTCP, "RocketMQ NameServer 端口", results); ok == 0 {
		return Report{}
	}
	code := rocketClusterInfo
	fields := map[string]string{}
	if topic != "" {
		code = rocketTopicRoute
		fields["topic"] = topic
	}
	started := time.Now()
	nameServer := firstReachable(results)
	response, data, err := rocketRequest(ctx, t, nameServer, code, fields, nil)
	var status rocketResponseError
	if err != nil && !errors.As(err, &status) {
		c.result(started, StageKeyHandshake, "NameServer 握手", "未收到有效协议响应", err, "请使用 Remoting NameServer 端口", nil)
		return Report{}
	}
	c.result(started, StageKeyHandshake, "NameServer 握手", "收到 RocketMQ 协议响应", nil, "", map[string]any{"endpoint": nameServer, "version": response.Version})
	var route rocketRoute
	if err == nil {
		err = parseRocketRoute(data, &route)
	}
	key := StageKeyDiscovery
	if status == 16 {
		key = StageKeyAuth
	}
	advertised, masters, brokers := rocketEndpoints(route)
	if !c.result(started, key, "查询 Broker 路由", "读取 NameServer 通告", err, "请核对 Topic、NameServer 路由及 ACL", map[string]any{"topic": topic, "brokers": brokers}) {
		return Report{}
	}
	slices.Sort(advertised)
	slices.Sort(masters)
	remapper := NewRemapper(t.AddrMap)
	if !checkTopologyTCP(ctx, t, c, remapper, "RocketMQ 通告 Broker 端口", advertised) {
		return Report{}
	}
	candidates := masters
	if !t.AllowWrite && len(candidates) == 0 {
		candidates = advertised
	}
	if len(candidates) == 0 {
		c.fail(StageKeyDiscovery, "选择 Broker", "Topic 路由未包含主 Broker", nil, "", nil)
		return Report{}
	}

	readCode := rocketBrokerRuntime
	readFields := map[string]string{}
	if topic != "" {
		readCode = rocketMaxOffset
		readFields = map[string]string{"topic": topic, "queueId": "0"}
	}
	started = time.Now()
	var brokerAddr string
	for _, candidate := range candidates {
		brokerAddr, _ = remapper.Rewrite(candidate)
		response, _, err = rocketRequest(ctx, t, brokerAddr, readCode, readFields, nil)
		if err == nil || errors.As(err, &status) {
			break
		}
	}
	details := map[string]any{"broker": brokerAddr, "version": response.Version}
	if offset := response.Ext["offset"]; offset != "" {
		details["maxOffset"] = offset
	}
	if !c.result(started, StageKeyRead, "Broker 协议读取", "已连接二跳 Broker 并执行只读请求", err, "请核对 Broker 映射和读取权限", details) {
		return Report{}
	}
	if !t.AllowWrite {
		c.skip(StageKeyWrite, "写入验证", "当前为只读测试", "")
		return Report{}
	}

	started = time.Now()
	testID := "opshub-probe-" + randomToken(12)
	group := t.Param("producerGroup")
	if group == "" {
		group = "OPSHUB_PROBE"
	}
	response, _, err = rocketRequest(ctx, t, brokerAddr, rocketSend, map[string]string{
		"producerGroup": group, "topic": topic, "defaultTopic": "TBW102", "defaultTopicQueueNums": "0",
		"queueId": "0", "sysFlag": "0", "bornTimestamp": strconv.FormatInt(time.Now().UnixMilli(), 10), "flag": "0",
		"properties":     "WAIT\x01true\x02TAGS\x01OPSHUB_TEST\x02KEYS\x01" + testID + "\x02",
		"reconsumeTimes": "0", "unitMode": "false", "batch": "false",
	}, []byte(testID))
	c.result(started, StageKeyWrite, "Broker 发送确认", "发送一条标记的测试消息", err, "请核对发送权限，超时后可按测试标识核查",
		map[string]any{"broker": brokerAddr, "topic": topic, "testID": testID, "msgId": response.Ext["msgId"], "queueOffset": response.Ext["queueOffset"]})
	c.skip(StageKeyCleanup, "测试消息保留", "RocketMQ 消息由服务端保留策略清理", "")
	return Report{CleanupStatus: CleanupRetained}
}

// Fastjson 的 brokerAddrs 在部分版本中把数字 broker ID 编码为未加引号的键。
var rocketNumericKey = regexp.MustCompile(`([,{]\s*)([0-9]+)(\s*:)`)

func parseRocketRoute(data []byte, route *rocketRoute) error {
	if json.Valid(data) {
		return json.Unmarshal(data, route)
	}
	return json.Unmarshal(rocketNumericKey.ReplaceAll(data, []byte(`${1}"${2}"${3}`)), route)
}

func rocketRequest(ctx context.Context, t Target, addr string, code int, fields map[string]string, data []byte) (rocketHeader, []byte, error) {
	conn, err := dialAddr(ctx, addr, min(5*time.Second, t.Timeout/3), tlsConfig(t))
	if err != nil {
		return rocketHeader{}, nil, err
	}
	defer conn.Close()
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopCancel()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	if t.Username != "" && t.Password != "" {
		signRocketACL(fields, t.Username, t.Password, t.Secret, data)
	}
	request := rocketHeader{Code: code, Language: "GO", Version: 433, Opaque: 1, Ext: fields}
	header, err := json.Marshal(request)
	if err != nil {
		return rocketHeader{}, nil, err
	}
	// 最高字节为序列化格式（0 表示 JSON），其余三字节为头长度。
	frame := binary.BigEndian.AppendUint32(nil, uint32(len(header)))
	if err = writeWireFrame(conn, append(append(frame, header...), data...)); err != nil {
		return rocketHeader{}, nil, err
	}
	reply, err := readWireFrame(conn)
	if err != nil {
		return rocketHeader{}, nil, err
	}
	if len(reply) < 4 {
		return rocketHeader{}, nil, fmt.Errorf("RocketMQ 响应缺少头长度")
	}
	marker := binary.BigEndian.Uint32(reply[:4])
	n := int(marker & 0xffffff)
	if marker>>24 != 0 || n == 0 || n > len(reply)-4 {
		return rocketHeader{}, nil, fmt.Errorf("RocketMQ 响应 JSON 头格式或长度无效")
	}
	var response rocketHeader
	if err := json.Unmarshal(reply[4:4+n], &response); err != nil {
		return rocketHeader{}, nil, fmt.Errorf("解析 RocketMQ 响应头: %w", err)
	}
	if response.Opaque != request.Opaque || response.Flag&1 == 0 {
		return rocketHeader{}, nil, fmt.Errorf("RocketMQ 响应与请求不匹配")
	}
	if response.Code != 0 {
		return response, nil, rocketResponseError(response.Code)
	}
	return response, reply[4+n:], nil
}

func signRocketACL(fields map[string]string, accessKey, secretKey, token string, body []byte) {
	fields["AccessKey"] = accessKey
	if token != "" {
		fields["SecurityToken"] = token
	}
	delete(fields, "Signature")
	keys := make([]string, 0, len(fields))
	for key := range fields {
		if key == "SecurityToken" {
			continue // ACL 1.0 组合签名内容时排除会话令牌。
		}
		keys = append(keys, key)
	}
	slices.Sort(keys)
	mac := hmac.New(sha1.New, []byte(secretKey)) // RocketMQ ACL 1.0 签名算法。
	for _, key := range keys {
		_, _ = mac.Write([]byte(fields[key]))
	}
	_, _ = mac.Write(body)
	fields["Signature"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
