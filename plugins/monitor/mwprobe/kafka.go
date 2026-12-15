package mwprobe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"github.com/twmb/franz-go/pkg/sasl/plain"
	"github.com/twmb/franz-go/pkg/sasl/scram"
)

type KafkaProber struct{}

func init() { Register(&KafkaProber{}) }

func (*KafkaProber) Type() string { return "kafka" }

func (*KafkaProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)
	topic := t.Param("topic")
	if t.AllowWrite && topic == "" {
		c.fail(StageKeyWrite, "写入前检查", "请指定已存在的专用测试 Topic", nil, "", nil)
		return Report{}
	}
	addrs := normalizeAddrs(t, "9092")
	if ok, _ := summarizeTCP(c, StageKeyTCP, "Kafka 引导端口", probeProtocolPorts(ctx, t, addrs)); ok == 0 {
		return Report{}
	}
	remapper := NewRemapper(t.AddrMap)
	options := []kgo.Opt{
		kgo.SeedBrokers(addrs...), kgo.ClientID("opshub-probe"),
		kgo.RequestRetries(0), kgo.RecordRetries(0), kgo.FetchMaxWait(500 * time.Millisecond),
		kgo.Dialer(func(ctx context.Context, network, addr string) (net.Conn, error) {
			actual, _ := remapper.Rewrite(addr)
			return dialAddr(ctx, actual, t.Timeout, tlsConfig(t))
		}),
	}
	mechanism := strings.ToUpper(t.Param("saslMechanism"))
	if mechanism == "" && (t.Username != "" || t.Password != "") {
		mechanism = "PLAIN"
	}
	switch mechanism {
	case "", "NONE":
	case "PLAIN":
		options = append(options, kgo.SASL(plain.Auth{User: t.Username, Pass: t.Password}.AsMechanism()))
	case "SCRAM-SHA-256":
		options = append(options, kgo.SASL(scram.Auth{User: t.Username, Pass: t.Password}.AsSha256Mechanism()))
	case "SCRAM-SHA-512":
		options = append(options, kgo.SASL(scram.Auth{User: t.Username, Pass: t.Password}.AsSha512Mechanism()))
	default:
		c.fail(StageKeyAuth, "SASL 配置", "不支持的 SASL 机制", nil, "请选择 PLAIN、SCRAM-SHA-256 或 SCRAM-SHA-512", nil)
		return Report{}
	}
	client, err := kgo.NewClient(options...)
	if err != nil {
		c.fail(StageKeyHandshake, "Kafka 客户端", "初始化失败", err, "", nil)
		return Report{}
	}
	defer client.Close()

	request := kmsg.NewPtrMetadataRequest()
	request.Topics = []kmsg.MetadataRequestTopic{}
	if topic != "" {
		request.Topics = append(request.Topics, kmsg.MetadataRequestTopic{Topic: &topic})
	}
	started := time.Now()
	metadata, err := request.RequestWith(ctx, client)
	if err != nil {
		key := StageKeyHandshake
		if errors.Is(err, kerr.SaslAuthenticationFailed) || errors.Is(err, kerr.UnsupportedSaslMechanism) ||
			strings.Contains(strings.ToLower(err.Error()), "sasl") {
			key = StageKeyAuth
		}
		c.result(started, key, "Kafka 握手与认证", "元数据请求失败", err, "请检查 Kafka 监听器、TLS 和 SASL 参数", nil)
		return Report{}
	}
	c.result(started, StageKeyHandshake, "Kafka 握手与认证", "Broker 返回有效元数据", nil, "", nil)
	brokers := make([]string, 0, len(metadata.Brokers))
	for _, broker := range metadata.Brokers {
		brokers = append(brokers, net.JoinHostPort(broker.Host, strconv.Itoa(int(broker.Port))))
	}
	if !checkTopologyTCP(ctx, t, c, remapper, "Kafka 通告 Broker 端口", brokers) {
		return Report{}
	}
	if topic == "" {
		c.skip(StageKeyRead, "分区读取", "未指定 Topic，仅验证握手和 Broker 通告地址", "填写 Topic 可读取分区末端位点")
		return Report{}
	}
	if len(metadata.Topics) != 1 {
		c.fail(StageKeyRead, "Topic 元数据", "Broker 未返回指定 Topic", nil, "", map[string]any{"topic": topic})
		return Report{}
	}
	info := metadata.Topics[0]
	if err := kerr.ErrorForCode(info.ErrorCode); err != nil || len(info.Partitions) == 0 {
		c.fail(StageKeyRead, "Topic 元数据", "指定 Topic 不可用", err, "请核对 Topic 名和 Describe 权限", map[string]any{"topic": topic})
		return Report{}
	}
	requestOffsets := kmsg.NewPtrListOffsetsRequest()
	requestOffsets.ReplicaID = -1
	partitions := make([]kmsg.ListOffsetsRequestTopicPartition, 0, len(info.Partitions))
	for _, part := range info.Partitions {
		partitions = append(partitions, kmsg.ListOffsetsRequestTopicPartition{Partition: part.Partition, CurrentLeaderEpoch: -1, Timestamp: -1})
	}
	requestOffsets.Topics = []kmsg.ListOffsetsRequestTopic{{Topic: topic, Partitions: partitions}}
	started = time.Now()
	count := 0
	for _, shard := range client.RequestSharded(ctx, requestOffsets) {
		if shard.Err != nil {
			err = shard.Err
			break
		}
		for _, entry := range shard.Resp.(*kmsg.ListOffsetsResponse).Topics {
			for _, part := range entry.Partitions {
				if partErr := kerr.ErrorForCode(part.ErrorCode); partErr != nil {
					err = partErr
				} else {
					count++
				}
			}
		}
	}
	if err == nil && count != len(partitions) {
		err = fmt.Errorf("收到 %d/%d 个分区的位点", count, len(partitions))
	}
	fields := map[string]any{"topic": topic, "partitionCount": len(partitions), "readablePartitions": count}
	if !c.result(started, StageKeyRead, "读取分区位点", "查询 Topic 各分区的末端位点", err, "请核对 Leader 端口、地址映射和 Topic 权限", fields) {
		return Report{}
	}
	if !t.AllowWrite {
		c.skip(StageKeyWrite, "写入验证", "当前为只读测试", "")
		return Report{}
	}
	probeKafkaWrite(ctx, c, client, topic)
	return Report{CleanupStatus: CleanupRetained}
}

func probeKafkaWrite(ctx context.Context, c *collector, client *kgo.Client, topic string) {
	token := "opshub-probe-" + randomToken(12)
	record := &kgo.Record{Topic: topic, Key: []byte(token), Value: []byte(token)}
	started := time.Now()
	acked, err := client.ProduceSync(ctx, record).First()
	defer c.skip(StageKeyCleanup, "测试消息保留", "Kafka 消息由专用 Topic 的保留策略清理", "")
	if !c.result(started, StageKeyWrite, "生产测试消息", "等待 Broker 确认", err, "请核对写权限及副本状态，超时后可按测试标识核查", map[string]any{"topic": topic, "testID": token}) {
		return
	}
	client.AddConsumePartitions(map[string]map[int32]kgo.Offset{
		topic: {acked.Partition: kgo.NewOffset().At(acked.Offset)},
	})
	started = time.Now()
	fields := map[string]any{"partition": acked.Partition, "offset": acked.Offset}
	for ctx.Err() == nil {
		fetches := client.PollFetches(ctx)
		for _, fetched := range fetches.Records() {
			if fetched.Partition == acked.Partition && fetched.Offset == acked.Offset && string(fetched.Value) == token {
				c.result(started, StageKeyRead, "消费回读", "已读取对应分区与位点的测试消息", nil, "", fields)
				return
			}
		}
		if err = fetches.Err(); err != nil {
			break
		}
	}
	if err == nil {
		err = ctx.Err()
	}
	c.result(started, StageKeyRead, "消费回读", "未读取到匹配的测试消息", err, "请核对 Topic 的消费权限", fields)
}
