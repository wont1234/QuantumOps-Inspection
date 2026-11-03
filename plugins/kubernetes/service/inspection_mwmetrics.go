package service

import (
	"context"
	"fmt"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

// mwMetricRule 一条中间件黄金指标巡检规则（数据来自集群关联的 monitor Prometheus 数据源）。
// 查询无样本（指标不存在/exporter 未部署）自动跳过，不产生误报；单条查询失败不影响其他规则。
type mwMetricRule struct {
	Type      string  // kafka/elasticsearch/...
	Name      string  // 检查项名称
	Query     string  // PromQL，任一样本值 > Threshold 即命中
	Threshold float64 //
	Level     string  // 命中级别: error / warning
	HitDetail string  // 命中说明
	OkDetail  string  // 正常说明
}

// 规则依据集群实际指标探测结果编写（mw_discovery 20261103）：
// Kafka=Strimzi KafkaExporter、ES=elasticsearch-exporter、PG=postgres-exporter、
// MySQL=mysqld-exporter、Redis=redis_exporter、RabbitMQ=自带 rabbitmq_prometheus、
// RocketMQ=rocketmq-exporter、MongoDB=mongodb_exporter、etcd=控制面自带。
var mwMetricRules = []mwMetricRule{
	{Type: "kafka", Name: "Kafka 欠复制分区(URP)", Query: `sum(kafka_cluster_partition_underreplicated)`, Threshold: 0, Level: "error",
		HitDetail: "存在欠复制分区，副本同步落后，数据可靠性下降，需检查 broker 状态与网络", OkDetail: "无欠复制分区"},
	{Type: "kafka", Name: "Kafka 低于最小ISR分区", Query: `sum(kafka_cluster_partition_underminisr)`, Threshold: 0, Level: "error",
		HitDetail: "存在低于 min.insync.replicas 的分区，acks=all 写入将受影响", OkDetail: "无 UnderMinISR 分区"},
	{Type: "kafka", Name: "Kafka 消费组最大Lag", Query: `max(kafka_consumergroup_lag_sum)`, Threshold: 10000, Level: "warning",
		HitDetail: "消费组堆积超过 10000 条，检查消费者处理能力与分区数", OkDetail: "消费组 Lag 正常"},

	{Type: "elasticsearch", Name: "ES 集群 RED", Query: `max(elasticsearch_cluster_health_status) == 2`, Threshold: 0, Level: "error",
		HitDetail: "集群 RED，存在未分配主分片，数据不可用", OkDetail: "集群非 RED"},
	{Type: "elasticsearch", Name: "ES 集群 YELLOW", Query: `max(elasticsearch_cluster_health_status) == 1`, Threshold: 0, Level: "warning",
		HitDetail: "集群 YELLOW，存在未分配副本分片", OkDetail: "集群 GREEN"},
	{Type: "elasticsearch", Name: "ES 未分配分片", Query: `max(elasticsearch_cluster_health_unassigned_shards)`, Threshold: 0, Level: "warning",
		HitDetail: "存在未分配分片，检查节点磁盘水位与分片分配策略", OkDetail: "无未分配分片"},

	{Type: "postgresql", Name: "PG 实例不可用", Query: `pg_up == 0`, Threshold: 0, Level: "error",
		HitDetail: "postgres-exporter 无法连接实例，检查实例存活与连接配置", OkDetail: "实例连接正常"},
	{Type: "postgresql", Name: "PG 复制延迟", Query: `max(pg_replication_lag)`, Threshold: 30, Level: "warning",
		HitDetail: "主备复制延迟超过 30 秒，检查备机回放与网络", OkDetail: "复制延迟正常"},

	{Type: "mysql", Name: "MySQL 实例不可用", Query: `mysql_up == 0`, Threshold: 0, Level: "error",
		HitDetail: "mysqld-exporter 无法连接实例", OkDetail: "实例连接正常"},
	{Type: "mysql", Name: "MySQL 主从复制中断", Query: `mysql_slave_status_slave_io_running == 0 or mysql_slave_status_slave_sql_running == 0`, Threshold: 0, Level: "error",
		HitDetail: "Slave IO/SQL 线程停止，主从复制中断", OkDetail: "主从复制线程正常"},

	{Type: "redis", Name: "Redis 实例不可用", Query: `redis_up == 0`, Threshold: 0, Level: "error",
		HitDetail: "redis-exporter 无法连接实例", OkDetail: "实例连接正常"},
	{Type: "redis", Name: "Redis 内存使用率>90%", Query: `max(redis_memory_used_bytes / (redis_memory_max_bytes > 0))`, Threshold: 0.9, Level: "warning",
		HitDetail: "内存使用超过 maxmemory 的 90%，关注淘汰策略与扩容", OkDetail: "内存使用正常"},

	{Type: "rabbitmq", Name: "RabbitMQ 磁盘水位告警", Query: `max(rabbitmq_alarms_free_disk_space_watermark)`, Threshold: 0, Level: "error",
		HitDetail: "磁盘触发 watermark，生产者将被流控阻塞", OkDetail: "磁盘水位正常"},
	{Type: "rabbitmq", Name: "RabbitMQ 内存水位告警", Query: `max(rabbitmq_alarms_memory_used_watermark)`, Threshold: 0, Level: "warning",
		HitDetail: "内存触发 watermark，关注消息堆积与消费者", OkDetail: "内存水位正常"},

	{Type: "rocketmq", Name: "RocketMQ 消费堆积", Query: `max(rocketmq_group_diff)`, Threshold: 1000, Level: "warning",
		HitDetail: "消费组堆积超过 1000 条", OkDetail: "消费堆积正常"},

	{Type: "mongodb", Name: "MongoDB 实例不可用", Query: `mongodb_up == 0`, Threshold: 0, Level: "error",
		HitDetail: "mongodb-exporter 无法连接实例", OkDetail: "实例连接正常"},

	{Type: "etcd", Name: "etcd 无 Leader", Query: `1 - max(etcd_server_has_leader)`, Threshold: 0, Level: "error",
		HitDetail: "etcd 集群失去 Leader，控制面写操作不可用", OkDetail: "etcd Leader 正常"},
	{Type: "etcd", Name: "etcd DB 大小>2GB", Query: `max(etcd_mvcc_db_total_size_in_bytes)`, Threshold: 2147483648, Level: "warning",
		HitDetail: "etcd DB 超过 2GB，检查碎片率并考虑 compact+defrag", OkDetail: "etcd DB 大小正常"},
}

// checkMiddlewareMetrics 执行中间件黄金指标巡检，结果追加到中间件分区。
// 未关联 Prometheus 数据源时整体跳过（节点 OS 检查已给出关联引导）。
func (s *InspectionService) checkMiddlewareMetrics(ctx context.Context, clusterID uint, result *model.MiddlewareResult) {
	var cluster models.Cluster
	if err := s.db.WithContext(ctx).Select("monitor_datasource_id").First(&cluster, clusterID).Error; err != nil {
		return
	}
	if cluster.MonitorDatasourceID == nil {
		return
	}
	dsID := *cluster.MonitorDatasourceID

	for _, rule := range mwMetricRules {
		samples, err := s.queryPromQL(ctx, dsID, rule.Query)
		if err != nil || len(samples) == 0 {
			continue // 指标不存在或查询失败：跳过，不误报
		}
		maxV := 0.0
		for _, sm := range samples {
			if sm.Value > maxV {
				maxV = sm.Value
			}
		}
		status := model.CheckStatusSuccess
		detail := rule.OkDetail
		if maxV > rule.Threshold {
			status = rule.Level
			detail = fmt.Sprintf("%s（当前值 %.4g，阈值 %.4g）", rule.HitDetail, maxV, rule.Threshold)
		}
		result.Items = append(result.Items, model.CheckItem{
			Category: "middleware",
			Name:     rule.Name,
			Status:   status,
			Value:    fmt.Sprintf("%.4g", maxV),
			Detail:   detail,
		})
	}
}
