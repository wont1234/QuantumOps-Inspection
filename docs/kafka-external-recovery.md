# Kafka 外部访问恢复手册

Stratos 云枢运维平台 · v2.3.29 · 2026-12-23

适用于 Kubernetes 1.27、kafka.middleware.hc.cn/v1alpha1、Traefik IngressRouteTCP 与三个 Broker 的现场部署。

> **处置原则**　先核对实际监听与通告，再决定是否修改。TCP 建连、Kubernetes 就绪、Kafka 认证和业务读写是四种不同的验证结果。已通过外部测试的实例无需重复修复。

## 1　现场经过与结论

现场在 Broker 初次启动后才建立外部路由。三个入口的 TCP 均可连通，Kafka 客户端在请求元数据时收到 `connection reset by peer`。从集群内直接连接三个 Pod 和 Service 的 9094 均被拒绝。Broker 配置只有 SASL_INSIDE 的 9092。

| 时间（北京时间） | 现场证据 | 判断 |
|---|---|---|
| 15:29 至 15:33 | 三份 server.properties 已生成 | 初始配置早于本次路由创建 |
| 16:17:13 | Broker-0 的 IngressRouteTCP 创建 | 入口规则已写入 Kubernetes |
| 16:30:28 | 三个入口 TCP 通，元数据请求被重置 | 入口连通不能证明下游正常 |
| 16:48:23 | 单改开关后 Broker-2 报 Unable to parse SASL_OUTSIDE:// | 开关已生效，外部通告缺少主机和端口 |
| 恢复阶段 | 回退为 false 后 3/3 就绪；对照三个同类实例，发现两个缺失变量 | 需一次补全三项参数 |
| 最终验收 | 三个 Pod 的 9094 可达，逐副本通告正确，50 组分区指标无异常，现场反馈平台测试成功 | 已验证首个实例的外部连通性，未据此认定业务生产消费已验证 |

此前的成功操作使用现场脚本。v2.3.29 平台功能基于该过程实现。第二个同类实例需要独立验收。

## 2　外部暴露如何触发

### 控制流程

1. **中间件管理平台发起外部暴露动作。** 现场路由标签为 `middleware.cn/source=actionbaseline` 和 `middleware.cn/sourcename=kafka-cluster-expose-external`。KafkaCluster 的 `middleware.cn/exposeNecessary` 注解保留了 Base64 编码的动作参数。解码后的动作名相同，`handleType=create`，`exposeType=Ingress`，`protocol=TCP`，并指定 host、三个 ports 和 traefikName。Base64 只是编码。
2. **核对资源。** 现场存在 `spec.externalEnable=true`、`spec.externalIPAddress`、每个 Broker 的 External Service 和 IngressRouteTCP。路由的 entryPoints 应与 NLB 端口对应，Service 通过 Pod 名选择单个副本。路由名称中出现 nodeport 并不代表 Service 类型为 NodePort，本例为 ClusterIP。NLB 的创建者和真实转发规则还要查负载均衡配置。
3. **核对工作负载。** KafkaCluster 是 Broker StatefulSet 的所有者。Operator 协调模板，StatefulSet 控制器在 Pod 模板发生变化时按实际更新策略更新副本。外部路由创建本身不能保证已有 Pod 重新初始化。本次出现上层开关为 true、init 开关为 false 的冲突。
4. **核对启动配置。** 此镜像的 init 容器读取 `server.properties.tmp`，实际配置文件在共享卷 `/opt/kafka-logs/config/server.properties`。对照实例与修复结果表明，init 需要完整外部参数。主容器的 `externalIpAddress` 与 init 的 `ExternalAddress` 大小写、作用域不同。直接声明 containerPort 不会打开监听。
5. **平台修复的触发点。** Stratos 只在管理员确认后修改已有 KafkaCluster 中的 init 模板。它不会触发创建 NLB、Traefik、Service 或开启一个原本关闭的外部入口。需要新开入口时，先按原管理平台的外部访问流程分配地址和端口。

**证据边界。** 现场对象证明了外部暴露动作的名称、参数和已创建的资源。确切的 UI 按钮、谁点击、是否由 API 或任务触发、哪个组件先写哪一个字段，仍需关联中间件管理平台的操作记录、actionbaseline 任务日志、Kubernetes 审计和 Operator 日志。不能仅凭标签断定某个组件有缺陷。

### 数据流

`外部客户端 → NLB VIP:端口 → Traefik TCP EntryPoint → IngressRouteTCP → Service:9094 → 就绪 Endpoint → 对应 Broker`

客户端取得元数据后会重新连接 Broker 通告的地址。外部客户端应得到能访问的 VIP 和每个副本各自的端口。内部副本通信仍使用 SASL_INSIDE。服务端开启 SASL_PLAINTEXT 时，凭据认证不等同于链路加密。

## 3　只读排查

先核对 kubectl context。下例变量请替换为目标实例，`jq` 不需要正则库。不要粘贴完整 CR、JAAS、Secret 或代理令牌。

```bash
kubectl config current-context
ns='目标命名空间'
kc='目标实例名'
sts="${kc}-broker"

kubectl get kc "$kc" -n "$ns" -o json | jq '{
  externalEnable:.spec.externalEnable,
  externalIPAddress:.spec.externalIPAddress,
  init:[.spec.statefulsetComponent.broker.spec.template.spec.initContainers[]?
  | select(.name=="init") | .env[]?
  | select(.name=="EnableExternal" or .name=="MultiAddresses" or .name=="ExternalAddress")
  | {name,value}]
}'

kubectl get kc "$kc" -n "$ns" -o json |
jq -r '.metadata.annotations["middleware.cn/exposeNecessary"] // empty' |
base64 -d | jq '.["kafka-cluster-expose-external"] |
{exposeType,handleType,host,ports,protocol,traefikName}'

kubectl get ingressroutetcp -n "$ns" -o json | jq -r --arg k "$kc" '
.items[] | select(.metadata.name|startswith($k+"-")) |
[.metadata.name,.metadata.labels["middleware.cn/sourcename"],
.spec.entryPoints[0],.spec.routes[0].services[0].name,
.spec.routes[0].services[0].port] | @tsv'
kubectl get sts "$sts" -n "$ns" -o json |
jq '{strategy:.spec.updateStrategy,ready:.status.readyReplicas,
current:.status.currentRevision,update:.status.updateRevision,
init:[.spec.template.spec.initContainers[] |select(.name=="init") |
.env[] | select(.name=="EnableExternal" or .name=="MultiAddresses" or .name=="ExternalAddress")]}'
```

逐副本核实。以下命令需要集群内可访问 Pod IP 的主机和 pods/exec 权限。平台批量检查不执行容器命令。

```bash
for i in 0 1 2; do
  pod="$sts-$i"
  svc="$kc-kafka-external-svc-$i"
  kubectl get -n "$ns" "svc/$svc" "endpoints/$svc" -o wide
  kubectl get pod "$pod" -n "$ns" -L controller-revision-hash
  kubectl exec -n "$ns" "$pod" -c broker -- grep -E \
    '^(listeners|advertised.listeners|sasl.enabled.mechanisms)=' \
    /opt/kafka-logs/config/server.properties
  ip=$(kubectl get pod "$pod" -n "$ns" -o jsonpath='{.status.podIP}')
  if [ -n "$ip" ]; then nc -vz -w 3 "$ip" 9094; fi
done
```

## 4　通过 Stratos 修复

1. 管理员进入 **监控中心 → 中间件监控 → Kafka 外部访问**。空选默认检查参与容量监控的集群，也可手动多选。点击批量检查，勾选仅看异常。客户端最多并行检查三个集群。无 CRD、权限不足和超时会单独提示。
2. 查看目标集群、命名空间、实例、三条路由和参数差异。未开启外部访问的实例跳过。配置一致代表 Kubernetes 资源匹配，不能推断 NLB、认证或真实监听正常。
3. 在维护窗口前确认业务允许滚动重建，核对复制因子、min.insync.replicas、生产者 acks 和当前 ISR。特别是复制因子为 2 时仍可能出现写入中断。不要同时操作其他副本。现场按需另存受限备份，配置备份不包含消息数据。
4. 点击 **预览修复**。平台读取 Exporter 的 9308 指标，检查 Broker 数为 3、分区副本数至少 2、无 URP 和无主分区，缺指标时阻止修复。检查依赖 KafkaCluster 读写、StatefulSet、Pod、Service、Endpoints、Traefik 路由读取和 services/proxy 权限。群聊与企业微信令牌均不参与。
5. 审核三项变更并勾选维护确认。三分钟内点击 **确认修复**。预览令牌一次有效并绑定当前管理员和目标。提交时重新校验并再次 dry-run，JSON Patch 校验 UID 和 resourceVersion。若预览失效请重新检查。
6. 监控页每 15 秒跟踪该实例，最长约 12 分钟。关闭页面、重新检查或跟踪超时均不会停止 Kubernetes 更新。等待三副本 Ready、Updated 均为 3，且两版 revision 一致。确认 Operator 没有回写旧配置。

| init 环境变量 | 修复前 | 修复后 |
|---|---|---|
| EnableExternal | 字符串 false | 字符串 true |
| MultiAddresses | 缺失 | 字符串 false |
| ExternalAddress | 缺失 | 原样取 CR 的三个 VIP:端口，保持副本顺序 |

仅支持已验证的三副本、同一 IPv4 VIP、三个独立端口、kafka-init:45c18d、SCRAM-SHA-256、OrderedReady 和无分区 RollingUpdate。路由及服务命名遵从本次现场规范。镜像、机制、端口、归属或参数状态存在其他差异时，先人工核查。不会自动给多个实例批量写配置。

## 5　故障处理和回退

| 现象 | 处理 |
|---|---|
| 入口 TCP 可达，协议连接被重置 | 先核对 Service 对应的 Pod IP:9094 是否拒绝连接，不凭端口号猜测中间件 |
| SASL_OUTSIDE:// 为空，CrashLoopBackOff | 先取上一次崩溃日志，保留健康副本，检查 init 的 ExternalAddress |
| CR 和 StatefulSet 不一致 | 核对 Operator 日志、资源版本及任务记录，勿同时手改下游 StatefulSet |
| 预览未通过或提交结果不明 | 重新检查目标，避免盲目重试。服务端 dry-run 不能证明 init 脚本会成功 |
| 外部握手成功，二次连接失败 | 核实三个 advertised.listeners 对外地址、NLB 端口及客户端实际网络路径 |

**平台回退。** 只对本版本成功写入并保留 `opshub.io/kafka-external-repair` 注解的实例开放。该注解记录已知修复前状态与 UID、地址校验信息。选择预览回退，核对变更后确认。平台将 EnableExternal 还原为 false，移除本次增加的两个变量和标记。外部访问会中断。回退允许在 Pod 或指标异常时执行，仍校验 CR、归属及当前参数。手工或旧脚本修复的实例不会自动拥有回退入口。不要手工伪造标记。

```bash
kubectl get pod -n "$ns" -L controller-revision-hash | grep -F "$sts-"
# 将序号替换为实际失败副本
kubectl logs -n "$ns" "$sts-2" -c broker --previous --tail=80
kubectl get sts "$sts" -n "$ns" -o json |
jq '{current:.status.currentRevision,update:.status.updateRevision,ready:.status.readyReplicas}'
```

如果旧模板恢复后仍有失败版本的 Pod，先确认目标 revision 已恢复、健康副本和 ISR 足够，再由值班管理员按变更流程仅重建卡住的失败副本。不要删除 PVC、清空日志数据目录或强制删除所有 Broker。Stratos 不执行删除。平台软件回滚和 Kafka 配置回退相互独立。

## 6　最终验收

- 在 Master 上复查三个 Pod 的 9094 以及通告地址，检查没有新增重启，Exporter 无副本不足、无 Leader 缺失。
- 在 Stratos 的中间件连通性页面选择 Kafka。每行填一个实际外部入口，选择 SCRAM-SHA-256，使用该实例凭据，按现场协议关闭 TLS。首次留空 Topic 和地址映射，关闭写入。确认握手、元数据、三个通告端口均通过。
- 涉及业务验收时，用已授权的专用测试 Topic 另行核实位点和生产消费。未获授权不要写入业务 Topic。
- 记录时间、集群、实例、版本、操作者及验证结果。页面只按实例汇总，检查和跟踪都不新增企业微信消息。既有 PVC 和节点通知继续按原规则运行。

参考资料：[Kubernetes StatefulSet 更新及回退](https://kubernetes.io/docs/concepts/workloads/controllers/statefulset/) · [Kubernetes API 服务端模拟](https://kubernetes.io/docs/reference/using-api/api-concepts/#dry-run) · [Kafka 3.9 Broker 配置](https://kafka.apache.org/39/configuration/broker-configs/)
