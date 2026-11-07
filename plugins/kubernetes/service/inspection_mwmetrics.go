package service

import (
	"context"
	"fmt"
	"strings"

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
	NSFilter  bool    // 是否按 cfg.MiddlewareNamespaces 注入 namespace 过滤（通用指标如 PVC）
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

	// 20261103 精确指标确认后补充（脑裂/复制/水位类高优先级）
	{Type: "zookeeper", Name: "ZK 跟随者同步缺失", Query: `max(zk_quorum_size - zk_synced_followers)`, Threshold: 1, Level: "error",
		HitDetail: "leader 同步的 follower 数不足 quorum-1，存在掉队节点，警惕脑裂风险", OkDetail: "quorum 同步完整"},
	{Type: "zookeeper", Name: "ZK Leader 不可用", Query: `max(rate(zk_leader_unavailable_time[5m]))`, Threshold: 0, Level: "warning",
		HitDetail: "近 5 分钟出现 Leader 不可用，检查选举与节点存活", OkDetail: "Leader 稳定"},

	{Type: "mysql", Name: "MySQL 主从延迟>60s", Query: `max(mysql_slave_status_seconds_behind_master or mysql_slave_status_seconds_behind_source)`, Threshold: 60, Level: "warning",
		HitDetail: "主从延迟超过 60 秒，检查大事务/网络/备机性能", OkDetail: "主从延迟正常"},

	{Type: "redis", Name: "Redis 主从断链", Query: `redis_master_link_up == 0`, Threshold: 0, Level: "error",
		HitDetail: "replica 与 master 链接断开", OkDetail: "主从链接正常"},
	{Type: "redis", Name: "Redis Cluster 失败分片", Query: `max(redis_cluster_slots_fail or redis_cluster_slots_pfail)`, Threshold: 0, Level: "error",
		HitDetail: "存在 fail/pfail 状态的 slot，部分 key 不可用", OkDetail: "无失败 slot"},
	{Type: "redis", Name: "Redis Cluster 槽位未全覆盖", Query: `16384 - max(redis_cluster_slots_ok)`, Threshold: 0, Level: "warning",
		HitDetail: "slots_ok 小于 16384，集群槽位覆盖不完整", OkDetail: "16384 槽位全覆盖"},

	{Type: "elasticsearch", Name: "ES JVM Heap>85%", Query: `max(elasticsearch_jvm_memory_used_bytes{area="heap"} / elasticsearch_jvm_memory_max_bytes{area="heap"})`, Threshold: 0.85, Level: "warning",
		HitDetail: "JVM 堆使用超过 85%，警惕 GC 频繁与 OOM", OkDetail: "JVM 堆使用正常"},

	{Type: "kafka", Name: "Kafka 多Controller脑裂", Query: `max(kafka_controller_kafkacontroller_activecontrollercount)`, Threshold: 1, Level: "error",
		HitDetail: "active controller 数大于 1，存在脑裂，立即排查 ZK/KRaft 会话", OkDetail: "controller 唯一"},

	{Type: "middleware", Name: "PVC 磁盘水位>85%", Query: `max by (namespace, persistentvolumeclaim) (kubelet_volume_stats_used_bytes / kubelet_volume_stats_capacity_bytes)`, Threshold: 0.85, Level: "warning", NSFilter: true,
		HitDetail: "PVC 使用超过 85%，中间件写盘型服务有只读/宕机风险", OkDetail: "PVC 水位正常"},
}

// checkMiddlewareMetrics 执行中间件黄金指标巡检，结果追加到中间件分区。
// 未关联 Prometheus 数据源时整体跳过（节点 OS 检查已给出关联引导）。
func (s *InspectionService) checkMiddlewareMetrics(ctx context.Context, clusterID uint, cfg model.ClusterInspectionConfig, result *model.MiddlewareResult) {
	var cluster models.Cluster
	if err := s.db.WithContext(ctx).Select("monitor_datasource_id").First(&cluster, clusterID).Error; err != nil {
		return
	}
	if cluster.MonitorDatasourceID == nil {
		return
	}
	dsID := *cluster.MonitorDatasourceID

	for _, rule := range mwMetricRules {
		query := rule.Query
		if rule.NSFilter && len(cfg.MiddlewareNamespaces) > 0 {
			ns := strings.Join(cfg.MiddlewareNamespaces, "|")
			query = strings.ReplaceAll(query, "kubelet_volume_stats_used_bytes", `kubelet_volume_stats_used_bytes{namespace=~"`+ns+`"}`)
			query = strings.ReplaceAll(query, "kubelet_volume_stats_capacity_bytes", `kubelet_volume_stats_capacity_bytes{namespace=~"`+ns+`"}`)
		}
		samples, err := s.queryPromQL(ctx, dsID, query)
		if err != nil || len(samples) == 0 {
			continue // 指标不存在或查询失败：跳过，不误报
		}
		maxV := 0.0
		targets := []model.CheckTarget{}
		for _, sm := range samples {
			if sm.Value > maxV {
				maxV = sm.Value
			}
			if sm.Value <= rule.Threshold {
				continue
			}
			namespace := sm.Metric["namespace"]
			if name := sm.Metric["persistentvolumeclaim"]; name != "" {
				targets = append(targets, model.CheckTarget{Kind: "PersistentVolumeClaim", Namespace: namespace, Name: name})
			} else if name := sm.Metric["pod"]; name != "" {
				targets = append(targets, model.CheckTarget{Kind: "Pod", Namespace: namespace, Name: name})
			} else if name := sm.Metric["service"]; name != "" {
				targets = append(targets, model.CheckTarget{Kind: "Service", Namespace: namespace, Name: name})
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
			Detail:   detail, Targets: targets, TargetTotal: len(targets),
		})
	}
}
