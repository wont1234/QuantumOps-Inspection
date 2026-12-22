package server

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/biz"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	core "k8s.io/client-go/kubernetes/typed/core/v1"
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

// 仅对 Ready 指标异常的节点按原始节点名读取，整轮共用超时，不影响采样判定。
func (w *NodeWatcher) enrichNotReady(ctx context.Context, id uint, nodes []detectedNodeInfo) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var client core.CoreV1Interface
	for j := range nodes {
		n := &nodes[j]
		if n.Reason != "NodeNotReady" || len(validation.IsDNS1123Subdomain(n.Instance)) != 0 {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		if client == nil {
			cfg, e := biz.NewClusterBiz(w.db.WithContext(ctx)).GetClusterRESTConfig(ctx, id)
			if e != nil {
				return
			}
			client, e = core.NewForConfig(cfg)
			if e != nil {
				return
			}
		}
		node, e := client.Nodes().Get(ctx, n.Instance, metav1.GetOptions{})
		if e != nil || node.Name != n.Instance {
			continue
		}
		n.ReasonDetail = fmt.Sprintf("%s · %s", readyError(node), n.ReasonDetail)
	}
}
