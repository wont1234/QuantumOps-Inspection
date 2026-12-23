// Package kafkaaccess 限于 middleware.hc.cn 的 KafkaCluster 外部访问模板。
package kafkaaccess

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	u "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const marker = "opshub.io/kafka-external-repair"
const initImage = "kafka-init:45c18d"
const envRoot = "/spec/statefulsetComponent/broker/spec/template/spec/initContainers/"

var keys = []string{"EnableExternal", "MultiAddresses", "ExternalAddress"}

type Values [3]string
type Row struct {
	Namespace string   `json:"namespace"`
	Name      string   `json:"name"`
	UID       string   `json:"uid"`
	Address   string   `json:"address"`
	Before    Values   `json:"before"`
	Actual    Values   `json:"actual"`
	After     Values   `json:"after"`
	State     string   `json:"state"`
	Action    string   `json:"action"`
	Ready     int32    `json:"ready"`
	Updated   int32    `json:"updated"`
	Issues    []string `json:"issues"`
	Routes    []string `json:"routes"`
}
type plan struct {
	Row
	index  int
	pos    [3]int
	backup string
}

func digest(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func validAddress(s string) bool {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return false
	}
	seen := map[int]bool{}
	var vip string
	for _, item := range parts {
		h, p, e := net.SplitHostPort(item)
		ip := net.ParseIP(h)
		n, err := strconv.Atoi(p)
		if e != nil || err != nil || ip.To4() == nil || !ip.IsGlobalUnicast() || (vip != "" && vip != h) || n < 1 || n > 65535 || strconv.Itoa(n) != p || seen[n] {
			return false
		}
		vip = h
		seen[n] = true
	}
	return true
}
func str(m map[string]any, path ...string) string { v, _, _ := u.NestedString(m, path...); return v }
func (p *plan) issue(s string)                    { p.Issues = append(p.Issues, s) }
func inspect(cr *u.Unstructured) plan {
	p := plan{Row: Row{Name: cr.GetName(), Namespace: cr.GetNamespace(), UID: string(cr.GetUID()), State: "检查异常", Issues: []string{}, Routes: []string{}}, index: -1, pos: [3]int{-1, -1, -1}}
	enabled, _, _ := u.NestedBool(cr.Object, "spec", "externalEnable")
	if !enabled {
		p.State = "未开启"
		return p
	}
	a := str(cr.Object, "spec", "externalIPAddress")
	if !validAddress(a) {
		p.issue("外部地址应为同一 VIP 的三个独立端口")
		return p
	}
	p.Address = a
	cs, _, _ := u.NestedSlice(cr.Object, "spec", "statefulsetComponent", "broker", "spec", "template", "spec", "initContainers")
	for i, x := range cs {
		c, _ := x.(map[string]any)
		if str(c, "name") != "init" {
			continue
		}
		if p.index != -1 {
			p.issue("重复 init 容器")
			return p
		}
		p.index = i
		image := str(c, "image")
		if !strings.HasSuffix(image, "/"+initImage) {
			p.issue("init 镜像不在已验证范围")
		}
		env, _, _ := u.NestedSlice(c, "env")
		for j, v := range env {
			m, _ := v.(map[string]any)
			for k, key := range keys {
				if str(m, "name") != key {
					continue
				}
				val := str(m, "value")
				if p.pos[k] >= 0 || len(m) != 2 || val == "" || (k < 2 && val != "true" && val != "false") || (k == 2 && !validAddress(val)) {
					p.issue("重复或非标准参数 " + key)
					return p
				}
				p.Before[k] = val
				p.pos[k] = j
			}
		}
	}
	if p.index < 0 {
		p.issue("找不到 init 容器")
		return p
	}
	// 仅支持一种确定的原始状态。标记描述可逆操作，不保存完整模板或认证变量。
	off, on := Values{"false", "", ""}, Values{"true", "false", a}
	p.backup = "v1:false:absent:absent:" + digest([]string{p.UID, a})
	mark, exists := cr.GetAnnotations()[marker]
	switch {
	case p.Before == off && !exists:
		p.State = "缺外部参数"
		p.After = on
		p.Action = "repair"
	case p.Before == on:
		p.State = "配置一致"
		if exists {
			if mark != p.backup {
				p.issue("回退标记与当前实例或地址不符")
				return p
			}
			p.After = off
			p.Action = "rollback"
		}
	default:
		p.issue("初始化参数与外部开关或地址不一致，需人工核查")
	}
	return p
}

type op struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value,omitempty"`
}

func (p plan) patch(cr *u.Unstructured) ([]byte, error) {
	if p.Action == "" || p.UID == "" || p.UID != string(cr.GetUID()) || cr.GetResourceVersion() == "" || p.index < 0 || p.pos[0] < 0 {
		return nil, errors.New("不符合修复或回退条件")
	}
	base := envRoot + strconv.Itoa(p.index) + "/env/"
	path := func(i int) string { return base + strconv.Itoa(i) }
	ops := []op{{"test", "/metadata/uid", p.UID}, {"test", "/metadata/resourceVersion", cr.GetResourceVersion()}, {"test", path(p.pos[0]) + "/name", keys[0]}, {"replace", path(p.pos[0]) + "/value", p.After[0]}}
	const ann = "/metadata/annotations/opshub.io~1kafka-external-repair"
	if p.Action == "repair" {
		for i := 1; i <= 2; i++ {
			ops = append(ops, op{"add", base + "-", map[string]string{"name": keys[i], "value": p.After[i]}})
		}
		if len(cr.GetAnnotations()) == 0 {
			ops = append(ops, op{"add", "/metadata/annotations", map[string]string{marker: p.backup}})
		} else {
			ops = append(ops, op{"add", ann, p.backup})
		}
	} else if p.Action == "rollback" && p.pos[1] >= 0 && p.pos[2] >= 0 {
		ops = append(ops, op{"remove", path(max(p.pos[1], p.pos[2])), nil}, op{"remove", path(min(p.pos[1], p.pos[2])), nil}, op{"remove", ann, nil})
	} else {
		return nil, errors.New("无效操作")
	}
	return json.Marshal(ops)
}
