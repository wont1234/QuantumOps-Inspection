package kafkaaccess

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	v1 "k8s.io/api/core/v1"
	apierr "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	u "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

var resource = schema.GroupVersionResource{Group: "kafka.middleware.hc.cn", Version: "v1alpha1", Resource: "kafkaclusters"}

type Client struct {
	dyn dynamic.Interface
	k   kubernetes.Interface
}

func New(cfg *rest.Config) (Client, error) {
	c := rest.CopyConfig(cfg)
	c.Timeout = 8 * time.Second
	c.QPS = 20
	c.Burst = 30
	d, e := dynamic.NewForConfig(c)
	if e != nil {
		return Client{}, e
	}
	k, e := kubernetes.NewForConfig(c)
	return Client{d, k}, e
}

func params(spec v1.PodSpec) (Values, bool) {
	var out Values
	ok := false
	for _, c := range spec.InitContainers {
		if c.Name != "init" {
			continue
		}
		if ok || !strings.HasSuffix(c.Image, "/"+initImage) {
			return out, false
		}
		ok = true
		for _, v := range c.Env {
			for i, key := range keys {
				if v.Name == key {
					if out[i] != "" || v.ValueFrom != nil || v.Value == "" || (i == 2 && !validAddress(v.Value)) || (i < 2 && v.Value != "true" && v.Value != "false") {
						return out, false
					}
					out[i] = v.Value
				}
			}
		}
	}
	return out, ok
}

func (c Client) route(ctx context.Context, p plan, i int, pod *v1.Pod) string {
	svc := fmt.Sprintf("%s-kafka-external-svc-%d", p.Name, i)
	_, port, _ := net.SplitHostPort(strings.Split(p.Address, ",")[i])
	r, e := c.dyn.Resource(schema.GroupVersionResource{Group: "traefik.containo.us", Version: "v1alpha1", Resource: "ingressroutetcps"}).Namespace(p.Namespace).Get(ctx, svc+"-nodeport", meta.GetOptions{})
	if e != nil {
		return "路由不可读或不存在"
	}
	ep, _, _ := u.NestedStringSlice(r.Object, "spec", "entryPoints")
	routes, _, _ := u.NestedSlice(r.Object, "spec", "routes")
	if len(ep) != 1 || ep[0] != "traefik-ingress-controller-p"+port || len(routes) != 1 {
		return "EntryPoint 或路由数量不符"
	}
	rt, _ := routes[0].(map[string]any)
	if strings.Join(strings.Fields(str(rt, "match")), "") != "HostSNI(`*`)" {
		return "非通配 HostSNI，请核实路由规则"
	}
	if _, hasTLS, _ := u.NestedFieldNoCopy(r.Object, "spec", "tls"); hasTLS {
		return "TLS 路由需要人工核查"
	}
	list, _, _ := u.NestedSlice(rt, "services")
	if len(list) != 1 {
		return "路由后端数量不符"
	}
	to, _ := list[0].(map[string]any)
	if str(to, "name") != svc || fmt.Sprint(to["port"]) != "9094" || (str(to, "namespace") != "" && str(to, "namespace") != p.Namespace) {
		return "路由未指向预期 Service:9094"
	}
	service, e := c.k.CoreV1().Services(p.Namespace).Get(ctx, svc, meta.GetOptions{})
	if e != nil {
		return "Service 不可读或不存在"
	}
	good := false
	for _, v := range service.Spec.Ports {
		if v.Port == 9094 && v.Protocol == v1.ProtocolTCP {
			good = true
		}
	}
	if !good {
		return "Service 缺少 TCP 9094"
	}
	endpoints, e := c.k.CoreV1().Endpoints(p.Namespace).Get(ctx, svc, meta.GetOptions{})
	if e != nil {
		return "Endpoints 读取失败"
	}
	count := 0
	for _, s := range endpoints.Subsets {
		for _, v := range s.Ports {
			if v.Port == 9094 && v.Protocol == v1.ProtocolTCP {
				for _, a := range s.Addresses {
					if a.TargetRef == nil || a.TargetRef.Name != pod.Name || a.IP != pod.Status.PodIP {
						return "后端与目标 Pod 不符"
					}
					count++
				}
			}
		}
	}
	if count != 1 {
		return "无唯一就绪的 9094 端点"
	}
	return ""
}
func (c Client) check(ctx context.Context, cr *u.Unstructured) plan {
	p := inspect(cr)
	if p.State == "未开启" || p.Address == "" {
		return p
	}
	sts, e := c.k.AppsV1().StatefulSets(p.Namespace).Get(ctx, p.Name+"-broker", meta.GetOptions{})
	if e != nil {
		p.issue("Broker StatefulSet 不可读或不存在")
		p.Action = ""
		p.State = "检查异常"
		return p
	}
	owner := meta.GetControllerOf(sts)
	if owner == nil || owner.UID != cr.GetUID() || sts.DeletionTimestamp != nil || cr.GetDeletionTimestamp() != nil {
		p.issue("资源归属异常或正在删除")
		p.Action = ""
		p.State = "检查异常"
		return p
	}
	var ok bool
	p.Actual, ok = params(sts.Spec.Template.Spec)
	// 协议和主容器的目标地址也必须与已验证的暴露方式相符。
	if p.Action == "repair" {
		var sasl, mechanism, addr bool
		for _, ic := range sts.Spec.Template.Spec.InitContainers {
			if ic.Name != "init" {
				continue
			}
			for _, v := range ic.Env {
				switch v.Name {
				case "EnableSASL":
					sasl = v.Value == "true"
				case "Mechanisms":
					mechanism = v.Value == "SCRAM-SHA-256"
				}
			}
		}
		for _, main := range sts.Spec.Template.Spec.Containers {
			if main.Name != "broker" {
				continue
			}
			for _, v := range main.Env {
				if v.Name == "externalIpAddress" && v.Value == p.Address {
					addr = true
				}
			}
		}
		if !addr || !sasl || !mechanism {
			p.issue("主容器 externalIpAddress 或 SASL 参数与已验证配置不符")
		}
	}
	p.Ready, p.Updated = sts.Status.ReadyReplicas, sts.Status.UpdatedReplicas
	if !ok || p.Actual != p.Before {
		p.issue("CR 与 StatefulSet 参数不一致或镜像不匹配")
	}
	rolling := sts.Spec.UpdateStrategy.RollingUpdate
	if sts.Spec.Replicas == nil || *sts.Spec.Replicas != 3 || sts.Spec.PodManagementPolicy != "OrderedReady" || sts.Spec.UpdateStrategy.Type != "RollingUpdate" || rolling != nil && rolling.Partition != nil && *rolling.Partition != 0 {
		p.issue("仅支持 3 副本 OrderedReady 无分区滚动更新")
	}
	if p.Ready != 3 || p.Updated != 3 || sts.Status.ObservedGeneration != sts.Generation || sts.Status.CurrentRevision == "" || sts.Status.CurrentRevision != sts.Status.UpdateRevision {
		p.issue("副本未就绪或滚动更新中")
	}
	for i := 0; i < 3; i++ {
		name := fmt.Sprintf("%s-%d", sts.Name, i)
		pod, e := c.k.CoreV1().Pods(p.Namespace).Get(ctx, name, meta.GetOptions{})
		if e != nil {
			p.issue(name + " 不可读")
			continue
		}
		ready := false
		for _, cond := range pod.Status.Conditions {
			if cond.Type == v1.PodReady && cond.Status == v1.ConditionTrue {
				ready = true
			}
		}
		values, valid := params(pod.Spec)
		if !meta.IsControlledBy(pod, sts) || !ready || pod.DeletionTimestamp != nil || !valid || values != p.Before || pod.Labels["controller-revision-hash"] != sts.Status.UpdateRevision {
			p.issue(name + " 未就绪或版本不一致")
		}
		msg := c.route(ctx, p, i, pod)
		if msg != "" {
			p.issue(fmt.Sprintf("Broker-%d %s", i, msg))
		} else {
			p.Routes = append(p.Routes, fmt.Sprintf("%s → Broker-%d:9094", strings.Split(p.Address, ",")[i], i))
		}
	}
	if len(p.Issues) > 0 {
		if p.Action != "rollback" {
			p.Action = ""
		}
		if p.State != "缺外部参数" {
			p.State = "待核查"
		}
	}
	return p
}
func (c Client) Scan(ctx context.Context) ([]Row, error) {
	rows := []Row{}
	opts := meta.ListOptions{Limit: 100}
	for {
		list, e := c.dyn.Resource(resource).List(ctx, opts)
		if apierr.IsNotFound(e) {
			return nil, errors.New("未安装受支持的 KafkaCluster CRD")
		}
		if e != nil {
			return nil, errors.New("无法列出 KafkaCluster，请核对集群连接和权限")
		}
		for i := range list.Items {
			if ctx.Err() != nil {
				return nil, errors.New("检查超时，请单独重试此集群")
			}
			rows = append(rows, c.check(ctx, &list.Items[i]).Row)
		}
		if list.GetContinue() == "" {
			return rows, nil
		}
		opts.Continue = list.GetContinue()
	}
}

// 不向用户返回原始 metrics；逐分区校验，拒绝缺样本、单副本和异常分区。
func healthy(reader io.Reader) bool {
	sc := bufio.NewScanner(reader)
	brokers := false
	parts := map[string]int{}
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "kafka_brokers ") {
			brokers = strings.TrimSpace(strings.TrimPrefix(line, "kafka_brokers ")) == "3"
			continue
		}
		idx := strings.IndexByte(line, '{')
		if idx < 0 {
			continue
		}
		var bit int
		switch line[:idx] {
		case "kafka_topic_partition_under_replicated_partition":
			bit = 1
		case "kafka_topic_partition_replicas":
			bit = 2
		case "kafka_topic_partition_leader":
			bit = 4
		default:
			continue
		}
		end := strings.LastIndexByte(line, '}')
		if end <= idx {
			return false
		}
		val, e := strconv.Atoi(strings.TrimSpace(line[end+1:]))
		if e != nil || val < 0 || bit == 1 && val != 0 || bit == 2 && val < 2 {
			return false
		}
		parts[line[idx:end+1]] |= bit
	}
	for _, bits := range parts {
		if bits != 7 {
			return false
		}
	}
	return sc.Err() == nil && brokers && len(parts) > 0
}
func (c Client) health(ctx context.Context, p plan) error {
	svc := p.Name + "-exporter-svc"
	s, e := c.k.CoreV1().Services(p.Namespace).Get(ctx, svc, meta.GetOptions{})
	if e != nil {
		return errors.New("无法读取 Kafka Exporter Service")
	}
	port := ""
	found := false
	for _, v := range s.Spec.Ports {
		if v.Port == 9308 && v.Protocol == v1.ProtocolTCP {
			found = true
			port = v.Name
		}
	}
	if !found {
		return errors.New("未找到 Exporter TCP 9308")
	}
	stream, e := c.k.CoreV1().Services(p.Namespace).ProxyGet("http", svc, port, "metrics", nil).Stream(ctx)
	if e != nil {
		return errors.New("Exporter 指标不可读，请检查 9308 与 services/proxy 权限")
	}
	defer stream.Close()
	limited := &io.LimitedReader{R: stream, N: 32 << 20}
	if !healthy(limited) || limited.N == 0 {
		return errors.New("Exporter 未通过：检查 Broker 数、单副本、URP、Leader 或缺失指标")
	}
	return nil
}

// 只跟踪当前操作的实例，避免滚动期间重复列举整个集群。
func (c Client) Progress(ctx context.Context, r Request) (Row, error) {
	if r.UID == "" || len(validation.IsDNS1123Label(r.Namespace)) > 0 || len(validation.IsDNS1123Subdomain(r.Name)) > 0 {
		return Row{}, errors.New("无效实例")
	}
	cr, e := c.dyn.Resource(resource).Namespace(r.Namespace).Get(ctx, r.Name, meta.GetOptions{})
	if e != nil || string(cr.GetUID()) != r.UID {
		return Row{}, errors.New("实例不可读或已重建")
	}
	p := c.check(ctx, cr)
	if len(p.Issues) == 0 {
		if e := c.health(ctx, p); e != nil {
			p.issue(e.Error())
			p.State = "待核查"
		}
	}
	return p.Row, nil
}
