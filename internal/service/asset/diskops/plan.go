// Package diskops provisions role-specific LVM layouts on explicitly selected Linux hosts.
package diskops

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

//go:embed layout.sh
var script string

type Slot struct{ Disk, VG, LV, Path string }
type Layout struct {
	Role  string
	Slots []Slot
}

var container = Slot{"vdb", "containerd-vg", "containerd-lv", "/var/lib/containerd"}
var kubelet = Slot{"vdc", "kubelet-vg", "kubelet-lv", "/var/lib/kubelet"}
var layouts = []Layout{
	{"工作节点", []Slot{container, kubelet}},
	{"块存节点", []Slot{container, kubelet, {"vdd", "caas-lvm", "", ""}}},
	{"主控节点", []Slot{{"vdb", "apiserver-vg", "apiserver-lv", "/var/log/kube-apiserver"}, {"vdc", container.VG, container.LV, container.Path}, {"vdd", kubelet.VG, kubelet.LV, kubelet.Path}, {"vde", "etcd-vg", "etcd-lv", "/var/lib/etcd"}}},
}

func id() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

var diskName = regexp.MustCompile(`^(?:[vs]d[a-z]{1,3}|xvd[a-z]{1,3}|nvme[0-9]{1,4}n[0-9]{1,4})$`)
var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Input struct {
	HostID                                                              uint
	IP, EIP, User, Password, Role, Jump, JumpUser, JumpPassword, Ticket string
	Port, JumpPort, Line                                                int
	Disks                                                               []string
}
type Login struct {
	Addr, User, Password, Key, Passphrase string
}
type Target struct {
	Node, Via      Login
	Role, IP, Mode string
	Line           int
	Slots          []Slot
}

func layout(role string, disks []string) ([]Slot, error) {
	for _, l := range layouts {
		if role != l.Role {
			continue
		}
		slots := append([]Slot(nil), l.Slots...)
		if len(disks) == 0 {
			return slots, nil
		}
		if len(disks) != len(slots) {
			return nil, errors.New("磁盘数量与节点角色不一致")
		}
		seen := map[string]bool{}
		for j, d := range disks {
			d = strings.TrimPrefix(strings.TrimSpace(d), "/dev/")
			if !diskName.MatchString(d) || seen[d] {
				return nil, errors.New("请为每个用途选择不同的整盘设备")
			}
			slots[j].Disk = d
			seen[d] = true
		}
		return slots, nil
	}
	return nil, errors.New("请选择工作节点、块存节点或主控节点")
}
func addr(ip string, port int) (string, error) {
	a := net.ParseIP(strings.TrimSpace(ip))
	if a == nil || a.IsLoopback() || a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() {
		return "", errors.New("请填写有效的远程主机 IP")
	}
	if port == 0 {
		port = 22
	}
	if port < 1 || port > 65535 {
		return "", errors.New("SSH 端口无效")
	}
	return net.JoinHostPort(a.String(), strconv.Itoa(port)), nil
}
func resolve(in Input, auth Login) (Target, error) {
	t := Target{Role: in.Role, Line: in.Line, IP: in.IP, Node: auth, Mode: "内网直连"}
	var err error
	t.Slots, err = layout(in.Role, in.Disks)
	if err != nil {
		return t, err
	}
	if t.Node.User == "" {
		t.Node.User = "root"
	}
	if t.Node.Password == "" && t.Node.Key == "" {
		return t, errors.New("缺少 SSH 凭据")
	}
	ip := in.IP
	if in.EIP != "" {
		ip = in.EIP
		t.Mode = "EIP 直连"
		if t.IP == "" {
			t.IP = ip
		}
	} else if in.Jump != "" {
		t.Mode = "部署机跳转"
		t.Via = t.Node
		if in.JumpUser != "" {
			t.Via.User = in.JumpUser
		}
		if in.JumpPassword != "" {
			t.Via.Password = in.JumpPassword
			t.Via.Key = ""
			t.Via.Passphrase = ""
		}
		t.Via.Addr, err = addr(in.Jump, in.JumpPort)
		if err != nil {
			return t, err
		}
	}
	t.Node.Addr, err = addr(ip, in.Port)
	if err == nil && t.Node.Addr == t.Via.Addr {
		return t, errors.New("部署机不能与目标相同")
	}
	return t, err
}

type Device struct{ Name, Size, Type, Serial string }
type Change struct {
	Slot
	Action, Detail string
}
type Result struct {
	Address, Via, Mode, IP, Role, Hostname, Stage, Error, Backup, Check string
	Line                                                                int
	Devices                                                             []Device
	Changes                                                             []Change
	Blocks, Warnings, Steps                                             []string
	boot, stamp                                                         string
}

func initial(t Target) Result {
	return Result{Address: t.Node.Addr, Via: t.Via.Addr, Mode: t.Mode, Role: t.Role, IP: t.IP, Line: t.Line}
}
func (r Result) done() bool {
	if len(r.Blocks) > 0 || len(r.Changes) == 0 || r.Error != "" || r.Check != "通过" {
		return false
	}
	for _, c := range r.Changes {
		if c.Action != "保留" {
			return false
		}
	}
	return true
}
func (r Result) actionable() bool {
	return r.Error == "" && len(r.Blocks) == 0 && digest.MatchString(r.stamp) && r.Check == "待配置" && len(r.Changes) > 0
}

// 所有写入参数只能来自受限盘符、固定角色表和后端预检摘要。
func render(t Target, stage, stamp string, migrate bool) (string, error) {
	if stage != "inspect" && (stage != "apply" || !digest.MatchString(stamp)) {
		return "", errors.New("无效的计划")
	}
	if stage == "inspect" {
		stamp = ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "mode=%s\nexpected='%s'\nmigrate=%t\nspecs=(\n", stage, stamp, migrate)
	for _, v := range t.Slots {
		if !diskName.MatchString(v.Disk) {
			return "", errors.New("盘符无效")
		}
		fmt.Fprintf(&b, "'%s|%s|%s|%s'\n", v.Disk, v.VG, v.LV, v.Path)
	}
	body := strings.ReplaceAll(script, "\r\n", "\n")
	if stage == "inspect" {
		// 只读检查不会将初始化、格式化或挂载逻辑发送到目标。
		pre, _, ok := strings.Cut(body, "[[ $mode == apply ]] || exit 0")
		if !ok {
			return "", errors.New("预检脚本缺少边界标记")
		}
		body = pre
	}
	return b.String() + ")\n" + body, nil
}
func (r *Result) read(t Target, line string) {
	a := strings.Split(strings.TrimSpace(line), "|")
	if len(a) < 2 {
		return
	}
	switch a[0] {
	case "HOST":
		if len(a) == 3 {
			r.Hostname = a[1]
			r.boot = a[2]
		}
	case "DISK":
		if len(a) == 5 && diskName.MatchString(a[1]) {
			r.Devices = append(r.Devices, Device{a[1], a[2], a[3], a[4]})
		}
	case "PLAN":
		if len(a) == 3 && len(r.Changes) < len(t.Slots) {
			r.Changes = append(r.Changes, Change{t.Slots[len(r.Changes)], a[1], a[2]})
		}
	case "BLOCK":
		r.Blocks = append(r.Blocks, a[1])
	case "WARN":
		r.Warnings = append(r.Warnings, a[1])
	case "STAMP":
		if digest.MatchString(a[1]) && len(r.Changes) == len(t.Slots) && r.boot != "" {
			r.stamp = a[1]
		}
	case "BACKUP":
		r.Backup = a[1]
	case "FAIL":
		r.Error = a[1]
	case "STEP":
		r.Steps = append(r.Steps, a[1])
	case "CHECK":
		r.Check = a[1]
	}
}
