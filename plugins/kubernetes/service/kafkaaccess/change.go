package kafkaaccess

import (
	"context"
	"errors"

	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
)

type Request struct {
	Cluster   uint   `json:"cluster"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	UID       string `json:"uid"`
	Action    string `json:"action"`
	Token     string `json:"token"`
}
type Preview struct {
	Row   Row    `json:"row"`
	Token string `json:"token"`
	Stamp string `json:"-"`
}

func (c Client) Change(ctx context.Context, r Request, expected string) (Preview, error) {
	var out Preview
	if r.UID == "" || len(validation.IsDNS1123Label(r.Namespace)) > 0 || len(validation.IsDNS1123Subdomain(r.Name)) > 0 || (r.Action != "repair" && r.Action != "rollback") {
		return out, errors.New("无效实例或操作")
	}
	api := c.dyn.Resource(resource).Namespace(r.Namespace)
	cr, e := api.Get(ctx, r.Name, meta.GetOptions{})
	if e != nil || string(cr.GetUID()) != r.UID {
		return out, errors.New("实例不可读或已重建，请重新检查")
	}
	p := c.check(ctx, cr)
	if p.Action != r.Action {
		return out, errors.New("当前状态不再允许此操作，请重新检查")
	}
	if r.Action == "repair" {
		if e = c.health(ctx, p); e != nil {
			return out, e
		}
	}
	out.Row = p.Row
	out.Stamp = digest([]any{r.Cluster, p.UID, cr.GetGeneration(), p.Address, p.Before, p.After, p.Action, p.index, p.pos})
	if expected != "" && out.Stamp != expected {
		return Preview{}, errors.New("配置已变化，请重新预览")
	}
	patch, e := p.patch(cr)
	if e != nil {
		return out, e
	}
	// 每次提交均重新读取、检查并执行服务端模拟。仅在确认后发送第二次写请求。
	for _, dry := range []bool{true, false} {
		opts := meta.PatchOptions{FieldManager: "stratos-kafka-external"}
		if dry {
			opts.DryRun = []string{meta.DryRunAll}
		}
		result, err := api.Patch(ctx, p.Name, types.JSONPatchType, patch, opts)
		if err != nil {
			if !dry {
				return Preview{}, errors.New("提交未确认，先重新检查实例，避免重复提交")
			}
			return Preview{}, errors.New("服务端预检未通过，请检查权限、资源版本及准入策略")
		}
		after := inspect(result)
		if after.Before != p.After || after.UID != p.UID || after.Address != p.Address || (p.Action == "repair" && after.Action != "rollback") || (p.Action == "rollback" && after.Action != "repair") {
			return Preview{}, errors.New("返回配置与目标不一致，请重新检查")
		}
		if expected == "" {
			break
		}
	}
	return out, nil
}
