package mwprobe

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRemapperExactAndHost(t *testing.T) {
	r := NewRemapper([]AddrMap{
		{Internal: "10.244.1.5:6379", External: "10.110.177.248:34990"},
		{Internal: "10.244.1.6", External: "10.110.177.249:34991"},
	})

	got, ok := r.Rewrite("10.244.1.5:6379")
	if !ok || got != "10.110.177.248:34990" {
		t.Fatalf("精确匹配失败: got=%s ok=%v", got, ok)
	}

	got, ok = r.Rewrite("10.244.1.6:6380")
	if !ok || got != "10.110.177.249:34991" {
		t.Fatalf("host 映射应替换主机与端口: got=%s ok=%v", got, ok)
	}

	got, ok = r.Rewrite("10.244.1.9:6379")
	if ok || got != "10.244.1.9:6379" {
		t.Fatalf("未命中时应原样返回: got=%s ok=%v", got, ok)
	}
	if !r.HasMiss() {
		t.Fatal("应记录未命中地址")
	}
	if misses := r.Misses(); len(misses) != 1 || misses[0] != "10.244.1.9:6379" {
		t.Fatalf("未命中列表不符: %v", misses)
	}
}

func TestRemapperHostOnlyKeepsPortWhenSame(t *testing.T) {
	r := NewRemapper([]AddrMap{{Internal: "redis-0.redis", External: "10.110.177.248:34990"}})

	got, ok := r.Rewrite("redis-0.redis:34990")
	if !ok || got != "10.110.177.248:34990" {
		t.Fatalf("端口一致时应保留: got=%s ok=%v", got, ok)
	}
}

func TestNormalizeTarget(t *testing.T) {
	if reason := NormalizeTarget(&Target{Type: "redis"}); reason == "" {
		t.Fatal("缺少地址应报错")
	}
	if reason := NormalizeTarget(&Target{Type: "unknown", Addrs: []string{"1.2.3.4:1"}}); reason == "" {
		t.Fatal("未知类型应报错")
	}
	target := Target{Type: " Redis ", Addrs: []string{" 10.0.0.1:6379 ", ""}}
	if reason := NormalizeTarget(&target); reason != "" {
		t.Fatalf("合法目标不应报错: %s", reason)
	}
	if target.Type != "redis" {
		t.Fatalf("类型应归一化: %s", target.Type)
	}
	if len(target.Addrs) != 1 {
		t.Fatalf("空地址应被过滤: %v", target.Addrs)
	}
	if target.Timeout != 8*time.Second {
		t.Fatalf("缺省超时应为 8s: %v", target.Timeout)
	}
}

func TestRunInvalidTarget(t *testing.T) {
	report := Run(context.Background(), Target{Type: "redis"})
	if report.Success {
		t.Fatal("缺少地址不应成功")
	}
	if report.RootCode != RootInvalidTarget {
		t.Fatalf("根因代码不符: %s", report.RootCode)
	}
	if len(report.Stages) != 1 {
		t.Fatalf("应包含一个参数校验阶段: %d", len(report.Stages))
	}
}

func TestDiagnoseSentinelDataPortBlocked(t *testing.T) {
	report := Report{Stages: []Stage{
		{Key: StageKeyTCP + ":sentinel", Name: "哨兵端口探测", Status: StatusOK},
		{Key: StageKeyTCP + ":data", Name: "数据端口探测", Status: StatusFail},
	}}
	diagnose(&report)

	if report.Success {
		t.Fatal("数据端口不通不应判定成功")
	}
	if report.RootCode != RootSentinelOKDataBlocked {
		t.Fatalf("根因代码不符: %s", report.RootCode)
	}
	if !strings.Contains(report.RootCause, "数据端口") {
		t.Fatalf("根因描述不符: %s", report.RootCause)
	}
}

func TestDiagnoseAllTCPUnreachable(t *testing.T) {
	report := Report{Stages: []Stage{
		{Key: StageKeyTCP, Name: "TCP", Status: StatusFail},
	}}
	diagnose(&report)

	if report.RootCode != RootTCPUnreachable {
		t.Fatalf("根因代码不符: %s", report.RootCode)
	}
}

func TestDiagnoseAuthFailed(t *testing.T) {
	report := Report{Stages: []Stage{
		{Key: StageKeyTCP, Name: "TCP", Status: StatusOK},
		{Key: StageKeyAuth, Name: "认证", Status: StatusFail},
	}}
	diagnose(&report)

	if report.RootCode != RootAuthFailed {
		t.Fatalf("根因代码不符: %s", report.RootCode)
	}
}

func TestDiagnoseRemapMiss(t *testing.T) {
	report := Report{Stages: []Stage{
		{Key: StageKeyTCP, Name: "TCP", Status: StatusOK},
		{Key: StageKeyDiscovery, Name: "地址重映射", Status: StatusWarn, Fields: map[string]any{"remapMiss": true}},
		{Key: StageKeyRead, Name: "读取", Status: StatusFail},
	}}
	diagnose(&report)

	if report.RootCode != RootRemapMiss {
		t.Fatalf("根因代码不符: %s", report.RootCode)
	}
}

func TestDiagnoseWriteDenied(t *testing.T) {
	report := Report{Stages: []Stage{
		{Key: StageKeyTCP, Name: "TCP", Status: StatusOK},
		{Key: StageKeyRead, Name: "读取", Status: StatusOK},
		{Key: StageKeyWrite, Name: "写入", Status: StatusFail, Err: "NOPERM this user has no permissions"},
	}}
	diagnose(&report)

	if report.RootCode != RootWriteDenied {
		t.Fatalf("根因代码不符: %s", report.RootCode)
	}
}

func TestDiagnoseWriteTimeoutIsNotACLDenial(t *testing.T) {
	report := Report{Stages: []Stage{{Key: StageKeyRead, Status: StatusOK},
		{Key: StageKeyWrite, Status: StatusFail, Err: "context deadline exceeded"}}}
	diagnose(&report)
	if report.RootCode != RootWriteFailed {
		t.Fatalf("写入超时的根因不正确: %+v", report)
	}
}

func TestDiagnoseSuccessWithCleanupFailure(t *testing.T) {
	report := Report{Stages: []Stage{
		{Key: StageKeyTCP, Name: "TCP", Status: StatusOK},
		{Key: StageKeyCleanup, Name: "清理", Status: StatusFail},
	}}
	diagnose(&report)

	if !report.Success {
		t.Fatal("清理失败不应影响连通性判定")
	}
	if report.RootCode != RootCleanupFailed {
		t.Fatalf("根因代码不符: %s", report.RootCode)
	}
}

func TestStagesJSONRoundTrip(t *testing.T) {
	stages := []Stage{
		{Key: StageKeyTCP, Name: "TCP 端口探测", Status: StatusOK, DurationMS: 12, Fields: map[string]any{"reachable": 2}},
		{Key: StageKeyAuth, Name: "认证", Status: StatusFail, Err: "NOAUTH", Hint: "请核对密码"},
	}
	raw, err := json.Marshal(stages)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var decoded []Stage
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	if len(decoded) != 2 || decoded[0].Key != StageKeyTCP || decoded[1].Err != "NOAUTH" {
		t.Fatalf("往返结果不符: %+v", decoded)
	}
}

func TestEncryptDecryptSecret(t *testing.T) {
	encrypted, err := EncryptSecret("s3cret-value")
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	if encrypted == "" || encrypted == "s3cret-value" {
		t.Fatalf("密文异常: %s", encrypted)
	}
	plaintext, err := DecryptSecret(encrypted)
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if plaintext != "s3cret-value" {
		t.Fatalf("解密结果不符: %s", plaintext)
	}
	if empty, err := EncryptSecret(""); err != nil || empty != "" {
		t.Fatalf("空值应保持为空: %q %v", empty, err)
	}
}

func TestEnsurePort(t *testing.T) {
	cases := map[string]string{
		"10.0.0.1":      "10.0.0.1:6379",
		"10.0.0.1:6380": "10.0.0.1:6380",
		"::1":           "[::1]:6379",
		" redis.local ": "redis.local:6379",
	}
	for input, expected := range cases {
		if got := ensurePort(input, "6379"); got != expected {
			t.Fatalf("ensurePort(%q)=%q，期望 %q", input, got, expected)
		}
	}
}

func TestTCPProberAgainstListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("启动监听失败: %v", err)
	}
	defer func() { _ = listener.Close() }()
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			_ = conn.Close()
		}
	}()

	target := Target{Type: "tcp", Addrs: []string{listener.Addr().String()}, Timeout: 2 * time.Second, Params: map[string]string{"retries": "0"}}
	report := Run(context.Background(), target)

	if !report.Success {
		t.Fatalf("监听端口应可达: %+v", report)
	}
	if len(report.Stages) == 0 || report.Stages[0].Status != StatusOK {
		t.Fatalf("TCP 阶段应成功: %+v", report.Stages)
	}
}

func TestTCPProberUnreachable(t *testing.T) {
	target := Target{
		Type:    "tcp",
		Addrs:   []string{"127.0.0.1:1"},
		Timeout: time.Second,
		Params:  map[string]string{"retries": "0", "defaultPort": "1"},
	}
	report := Run(context.Background(), target)

	if report.Success {
		t.Fatal("不可达端口不应成功")
	}
	if report.RootCode != RootTCPUnreachable {
		t.Fatalf("根因代码不符: %s", report.RootCode)
	}
}

func TestParseRedisInfo(t *testing.T) {
	info := "# Server\r\nredis_version:7.2.4\r\nredis_mode:cluster\r\nunknown_field:x\r\n"
	fields := parseRedisInfo(info)
	if fields["redis_version"] != "7.2.4" {
		t.Fatalf("版本解析失败: %+v", fields)
	}
	if fields["redis_mode"] != "cluster" {
		t.Fatalf("模式解析失败: %+v", fields)
	}
	if _, ok := fields["unknown_field"]; ok {
		t.Fatal("未知字段应被过滤")
	}
}

func TestBuildPostgresDSN(t *testing.T) {
	target := Target{Username: "postgres", Password: "p@ss word", Timeout: 5 * time.Second}
	dsn := buildPostgresDSN(target, "10.0.0.1:5432", "postgres")
	if !strings.HasPrefix(dsn, "postgres://") {
		t.Fatalf("DSN 协议头不符: %s", dsn)
	}
	if !strings.Contains(dsn, "sslmode=disable") {
		t.Fatalf("应默认关闭 TLS: %s", dsn)
	}
	if !strings.Contains(dsn, "connect_timeout=5") {
		t.Fatalf("应带上连接超时: %s", dsn)
	}
}
