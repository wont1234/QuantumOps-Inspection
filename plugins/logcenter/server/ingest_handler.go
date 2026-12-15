package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ydcloud-dy/opshub/internal/loggingest"
	"github.com/ydcloud-dy/opshub/pkg/response"
	logmodel "github.com/ydcloud-dy/opshub/plugins/logcenter/model"
	"gorm.io/gorm"
)

type ingestComponentResult struct {
	loggingest.ComponentStatus
	Reachable bool `json:"reachable"`
}

type ingestQueueResult struct {
	Enabled           bool   `json:"enabled"`
	Status            string `json:"status"`
	Reachable         bool   `json:"reachable"`
	Topic             string `json:"topic,omitempty"`
	ConsumerGroup     string `json:"consumerGroup,omitempty"`
	BrokerCount       int    `json:"brokerCount,omitempty"`
	Lag               int64  `json:"lag,omitempty"`
	DeadletterBatches uint64 `json:"deadletterBatches,omitempty"`
	LastError         string `json:"lastError,omitempty"`
}

type ingestStorageResult struct {
	ID            uint       `json:"id,omitempty"`
	Name          string     `json:"name,omitempty"`
	Status        string     `json:"status"`
	Reachable     bool       `json:"reachable"`
	LastTestAt    *time.Time `json:"lastTestAt,omitempty"`
	LastError     string     `json:"lastError,omitempty"`
	InitializedAt *time.Time `json:"initializedAt,omitempty"`
}

type ingestReadinessCheck struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Status         string `json:"status"`
	Description    string `json:"description"`
	Recommendation string `json:"recommendation,omitempty"`
}

type ingestReadinessSummary struct {
	Passed   int `json:"passed"`
	Warnings int `json:"warnings"`
	Failed   int `json:"failed"`
	Total    int `json:"total"`
}

func (h *Handler) GetIngestStatus(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	gatewayURL := strings.TrimRight(firstNonEmpty(os.Getenv("OPSHUB_LOG_GATEWAY_STATUS_URL"), "http://127.0.0.1:9880"), "/")
	writerURL := strings.TrimRight(firstNonEmpty(os.Getenv("OPSHUB_LOG_WRITER_STATUS_URL"), "http://127.0.0.1:9881"), "/")
	var gateway, writer ingestComponentResult
	var waitGroup sync.WaitGroup
	waitGroup.Add(2)
	go func() {
		defer waitGroup.Done()
		gateway = fetchIngestComponent(ctx, gatewayURL+"/status", "log-gateway")
	}()
	go func() {
		defer waitGroup.Done()
		writer = fetchIngestComponent(ctx, writerURL+"/status", "log-writer")
	}()
	storage := h.loadIngestStorageStatus(ctx)
	waitGroup.Wait()
	mode := strings.ToLower(firstNonEmpty(gateway.QueueMode, writer.QueueMode, os.Getenv("OPSHUB_LOG_QUEUE_MODE"), "direct"))
	if mode == "redpanda" {
		mode = "kafka"
	}
	queueEnabled := mode == "kafka"
	queueReachable := true
	queueStatus := "bypassed"
	if queueEnabled {
		queueReachable = gateway.Reachable && writer.Reachable && gateway.QueueHealthy && writer.QueueHealthy
		queueStatus = "healthy"
		if !queueReachable {
			queueStatus = "degraded"
		}
	}
	queue := ingestQueueResult{
		Enabled: queueEnabled, Status: queueStatus, Reachable: queueReachable,
		Topic: firstNonEmpty(gateway.QueueTopic, writer.QueueTopic), ConsumerGroup: writer.ConsumerGroup,
		BrokerCount: maxInt(gateway.BrokerCount, writer.BrokerCount), Lag: writer.QueueLag,
		DeadletterBatches: writer.DeadletterBatches,
		LastError:         firstNonEmpty(writer.QueueLastError, gateway.QueueLastError, gateway.LastError, writer.LastError),
	}
	publicGatewayURL := resolveAgentGatewayURL(c)
	checks := buildIngestReadiness(gateway, writer, queue, storage, publicGatewayURL)
	response.Success(c, gin.H{
		"mode": mode, "gateway": gateway, "queue": queue, "writer": writer, "storage": storage,
		"gatewayUrl": gatewayURL, "writerUrl": writerURL, "publicGatewayUrl": publicGatewayURL,
		"readiness": checks, "readinessSummary": summarizeIngestReadiness(checks), "checkedAt": time.Now(),
	})
}

func (h *Handler) TestIngest(c *gin.Context) {
	var input struct {
		Message string `json:"message" binding:"max=4096"`
		Level   string `json:"level" binding:"max=16"`
	}
	if err := c.ShouldBindJSON(&input); err != nil && !errors.Is(err, io.EOF) {
		response.ErrorCode(c, http.StatusBadRequest, "测试日志参数无效")
		return
	}
	token := firstNonEmpty(os.Getenv("OPSHUB_LOG_INGEST_TEST_TOKEN"), os.Getenv("OPSHUB_LOG_AGENT_INGEST_TOKEN"), os.Getenv("OPSHUB_LOG_INGEST_TOKEN"))
	if token == "" {
		response.ErrorCode(c, http.StatusServiceUnavailable, "未配置日志测试写入凭证")
		return
	}
	gatewayURL := strings.TrimRight(firstNonEmpty(os.Getenv("OPSHUB_LOG_GATEWAY_STATUS_URL"), "http://127.0.0.1:9880"), "/")
	batchID := uuid.NewString()
	now := time.Now().UnixNano()
	batch := loggingest.LogBatch{
		BatchID: batchID, AgentID: "opshub-ingest-probe", SourceType: "probe",
		AssetType: "platform", AssetID: 1, Service: "opshub", SequenceStart: 1, SequenceEnd: 1,
		Records: []loggingest.LogRecord{{
			Sequence: 1, TimestampUnixNano: now, ObservedTimestampUnixNano: now,
			Body:         firstNonEmpty(input.Message, "OpsHub 日志链路测试"),
			SeverityText: strings.ToUpper(firstNonEmpty(input.Level, "INFO")), RetentionDays: 1,
			Attributes: map[string]string{"opshub.synthetic": "true"},
		}},
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	body, _ := json.Marshal(batch)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gatewayURL+"/api/v1/logs/batches", bytes.NewReader(body))
	if err != nil || (req.URL.Scheme != "http" && req.URL.Scheme != "https") || req.URL.User != nil {
		response.ErrorCode(c, http.StatusServiceUnavailable, "日志网关地址配置无效")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		response.ErrorCode(c, http.StatusBadGateway, "无法连接日志网关")
		return
	}
	defer resp.Body.Close()
	var ack loggingest.IngestAck
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices ||
		json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&ack) != nil ||
		ack.ErrorCode != "" || ack.BatchID != batchID || ack.AcceptedRecords != 1 || ack.AcceptedSequence != 1 {
		response.ErrorCode(c, http.StatusBadGateway, "日志网关未确认接收测试记录")
		return
	}
	response.Success(c, ack)
}

func (h *Handler) loadIngestStorageStatus(ctx context.Context) ingestStorageResult {
	result := ingestStorageResult{Status: "unconfigured"}
	if h == nil || h.db == nil {
		result.Status = "error"
		result.LastError = "日志存储数据库未初始化"
		return result
	}
	var storage logmodel.StorageCluster
	if err := h.db.WithContext(ctx).Where("enabled = ?", true).Order("is_primary DESC, id ASC").First(&storage).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			result.Status = "error"
			result.LastError = err.Error()
		}
		return result
	}
	result = ingestStorageResult{
		ID: storage.ID, Name: storage.Name, Status: storage.Status,
		LastTestAt: storage.LastTestAt, LastError: storage.LastError, InitializedAt: storage.InitializedAt,
	}
	password, err := decryptStorageSecret(storage.PasswordEncrypted)
	if err == nil && h.clickhouse != nil {
		err = h.clickhouse.Ping(ctx, storage, password)
	}
	if err != nil {
		result.Status = "error"
		result.LastError = err.Error()
		return result
	}
	if h.clickhouse == nil {
		result.Status = "error"
		result.LastError = "ClickHouse 客户端未初始化"
		return result
	}
	result.Status = "healthy"
	result.Reachable = true
	result.LastError = ""
	return result
}

func buildIngestReadiness(gateway, writer ingestComponentResult, queue ingestQueueResult, storage ingestStorageResult, publicGatewayURL string) []ingestReadinessCheck {
	checks := []ingestReadinessCheck{
		componentReadiness("gateway", "Log Gateway", gateway),
		componentReadiness("writer", "Log Writer", writer),
		storageReadiness(storage),
		queueReadiness(queue),
		publicGatewayReadiness(publicGatewayURL),
		secretReadiness(),
		collectorImageReadiness(strings.TrimSpace(os.Getenv("OPSHUB_LOG_AGENT_IMAGE"))),
	}
	return checks
}

func componentReadiness(id, title string, component ingestComponentResult) ingestReadinessCheck {
	if !component.Reachable {
		return ingestReadinessCheck{ID: id, Title: title, Status: "failed", Description: "控制面无法访问该服务", Recommendation: firstNonEmpty(component.LastError, "检查容器、Service 和状态地址配置")}
	}
	if component.Status != "healthy" {
		return ingestReadinessCheck{ID: id, Title: title, Status: "warning", Description: "服务可访问，但当前处于降级状态", Recommendation: firstNonEmpty(component.LastError, component.QueueLastError, "检查失败批次、队列连接和运行日志")}
	}
	return ingestReadinessCheck{ID: id, Title: title, Status: "passed", Description: "服务运行正常，状态接口可访问"}
}

func storageReadiness(storage ingestStorageResult) ingestReadinessCheck {
	if storage.ID == 0 {
		return ingestReadinessCheck{ID: "storage", Title: "ClickHouse 日志存储", Status: "failed", Description: "尚未配置可用的日志存储", Recommendation: "前往日志库添加并初始化 ClickHouse"}
	}
	if storage.InitializedAt == nil {
		return ingestReadinessCheck{ID: "storage", Title: "ClickHouse 日志存储", Status: "failed", Description: "存储已配置，但日志表尚未初始化", Recommendation: "在日志库中执行初始化，操作不会清空已有数据"}
	}
	if !storage.Reachable {
		return ingestReadinessCheck{ID: "storage", Title: "ClickHouse 日志存储", Status: "failed", Description: "实时连接检查失败", Recommendation: firstNonEmpty(storage.LastError, "检查 ClickHouse 地址、账号和网络")}
	}
	return ingestReadinessCheck{ID: "storage", Title: "ClickHouse 日志存储", Status: "passed", Description: "实时连接成功，日志表已初始化"}
}

func queueReadiness(queue ingestQueueResult) ingestReadinessCheck {
	if !queue.Enabled {
		return ingestReadinessCheck{ID: "queue", Title: "可靠消息队列", Status: "warning", Description: "当前为直写模式，ClickHouse 故障时会对 Agent 产生背压", Recommendation: "生产大规模环境建议启用 Redpanda 或 Kafka"}
	}
	if !queue.Reachable {
		return ingestReadinessCheck{ID: "queue", Title: "可靠消息队列", Status: "failed", Description: "Kafka/Redpanda 连接或消费状态异常", Recommendation: firstNonEmpty(queue.LastError, "检查 Broker、Topic 和 Consumer Group")}
	}
	return ingestReadinessCheck{ID: "queue", Title: "可靠消息队列", Status: "passed", Description: fmt.Sprintf("队列连接正常，当前消费积压 %d", queue.Lag)}
}

func publicGatewayReadiness(value string) ingestReadinessCheck {
	check := ingestReadinessCheck{ID: "public-gateway", Title: "Agent 接入地址"}
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		check.Status = "failed"
		check.Description = "没有解析出有效的 Agent 接入地址"
		check.Recommendation = "配置 OPSHUB_LOG_GATEWAY_PUBLIC_URL 或平台外部访问地址"
		return check
	}
	host := strings.ToLower(parsed.Hostname())
	ip := net.ParseIP(host)
	if host == "localhost" || (ip != nil && (ip.IsLoopback() || ip.IsUnspecified())) {
		check.Status = "failed"
		check.Description = "Agent 接入地址仍指向本机地址"
		check.Recommendation = "配置采集主机和 Kubernetes 集群可访问的域名或 IP"
		return check
	}
	check.Status = "passed"
	check.Description = strings.TrimRight(value, "/")
	return check
}

func secretReadiness() ingestReadinessCheck {
	values := map[string]string{
		"日志写入 Token": firstNonEmpty(os.Getenv("OPSHUB_LOG_AGENT_INGEST_TOKEN"), os.Getenv("OPSHUB_LOG_INGEST_TOKEN"), os.Getenv("OPSHUB_LOG_INGEST_TEST_TOKEN")),
		"日志凭据加密密钥":   os.Getenv("OPSHUB_LOGCENTER_ENCRYPTION_KEY"),
	}
	missing := make([]string, 0)
	defaults := make([]string, 0)
	for name, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			missing = append(missing, name)
			continue
		}
		lower := strings.ToLower(value)
		if strings.Contains(lower, "change-in-production") || lower == "opshub-local-ingest-token" {
			defaults = append(defaults, name)
		}
	}
	if len(missing) > 0 {
		return ingestReadinessCheck{ID: "secrets", Title: "生产密钥", Status: "failed", Description: strings.Join(missing, "、") + "未配置", Recommendation: "生成独立随机值并通过环境变量或 Kubernetes Secret 注入"}
	}
	if len(defaults) > 0 {
		return ingestReadinessCheck{ID: "secrets", Title: "生产密钥", Status: "warning", Description: strings.Join(defaults, "、") + "仍在使用默认值", Recommendation: "正式接入采集器前更换默认密钥并滚动更新相关服务"}
	}
	return ingestReadinessCheck{ID: "secrets", Title: "生产密钥", Status: "passed", Description: "日志 Token 与凭据加密密钥已显式配置"}
}

func collectorImageReadiness(image string) ingestReadinessCheck {
	check := ingestReadinessCheck{ID: "collector-image", Title: "Collector 镜像"}
	if image == "" {
		check.Status = "failed"
		check.Description = "未配置 Kubernetes Collector 镜像"
		check.Recommendation = "配置与当前控制面兼容的 opshub-log-agent 镜像"
		return check
	}
	lower := strings.ToLower(image)
	if strings.HasSuffix(lower, ":latest") || (!strings.Contains(image[strings.LastIndex(image, "/")+1:], ":") && !strings.Contains(lower, "@sha256:")) {
		check.Status = "warning"
		check.Description = image
		check.Recommendation = "生产环境请使用不可变版本标签或镜像摘要"
		return check
	}
	check.Status = "passed"
	check.Description = image
	return check
}

func fetchIngestComponent(ctx context.Context, endpoint, name string) ingestComponentResult {
	result := ingestComponentResult{Reachable: true, ComponentStatus: loggingest.ComponentStatus{Name: name, Status: "failed"}}

	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		result.LastError = fmt.Sprintf("创建请求失败: %v", err)
		return result
	}

	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		result.Reachable = false
		result.LastError = fmt.Sprintf("请求失败: %v", err)
		return result
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		result.Reachable = false
		result.LastError = fmt.Sprintf("状态码非 200: %d", resp.StatusCode)
		return result
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		result.LastError = fmt.Sprintf("读取响应体失败: %v", err)
		return result
	}

	if err := json.Unmarshal(body, &result.ComponentStatus); err != nil {
		result.LastError = fmt.Sprintf("解析响应体失败: %v", err)
		return result
	}

	result.Reachable = true
	return result
}

func summarizeIngestReadiness(checks []ingestReadinessCheck) ingestReadinessSummary {
	summary := ingestReadinessSummary{Total: len(checks)}
	for _, check := range checks {
		switch check.Status {
		case "passed":
			summary.Passed++
		case "warning":
			summary.Warnings++
		case "failed":
			summary.Failed++
		}
	}
	return summary
}

func findIngestReadinessCheck(checks []ingestReadinessCheck, id string) (ingestReadinessCheck, bool) {
	for _, check := range checks {
		if check.ID == id {
			return check, true
		}
	}
	return ingestReadinessCheck{}, false
}

func newIngestReadinessCheck(id, title, status, description, recommendation string) ingestReadinessCheck {
	return ingestReadinessCheck{ID: id, Title: title, Status: status, Description: description, Recommendation: recommendation}
}

func ingestReadinessCheckFailed(check ingestReadinessCheck) bool {
	return check.Status == "failed"
}
