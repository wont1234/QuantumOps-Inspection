package server

import (
	"context"
	"regexp"
	"strings"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/biz"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	core "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/rest"
)

var sensitiveNodeText = regexp.MustCompile(`(?i)(bearer\s|authorization|password|passwd|secret|token|private.key|access.key|api.key|://[^/\s]+@|[?&][^\s=]+=)`)

func nodeField(s string) string {
	if sensitiveNodeText.MatchString(s) {
		return "含敏感字段，详情请在集群内查看"
	}
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 280 {
		return string(r[:277]) + "…"
	}
	return s
}

func readyError(n *v1.Node) string {
	for _, c := range n.Status.Conditions {
		if c.Type != v1.NodeReady {
			continue
		}
		if c.Status == v1.ConditionTrue {
			return "当前 API 显示 Ready=True，与监控采样不一致，请核对采集延迟"
		}
		detail := "Ready=" + string(c.Status)
		if c.Reason != "" {
			detail += " · " + nodeField(c.Reason)
		}
		if c.Message != "" {
			detail += " · " + nodeField(c.Message)
		}
		return detail
	}
	return "API 未返回 Ready 条件"
}

func (w *NodeWatcher) listNodes(ctx context.Context, id uint) (*v1.NodeList, rest.Interface) {
	cfg, err := biz.NewClusterBiz(w.db.WithContext(ctx)).GetClusterRESTConfig(ctx, id)
	if err != nil {
		return nil, nil
	}
	cfg.QPS, cfg.Burst = 15, 15
	client, err := core.NewForConfig(cfg)
	if err != nil {
		return nil, nil
	}
	nodes, err := client.Nodes().List(ctx, metav1.ListOptions{})
	if err != nil || nodes.Continue != "" {
		return nil, nil
	}
	return nodes, client.RESTClient()
}
