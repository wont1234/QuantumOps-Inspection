package diskops

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"github.com/ydcloud-dy/opshub/internal/service/rbac"
	"golang.org/x/crypto/ssh"
)

func TestLayouts(t *testing.T) {
	for role, want := range map[string]string{"工作节点": "vdb:containerd-vg vdc:kubelet-vg", "块存节点": "vdb:containerd-vg vdc:kubelet-vg vdd:caas-lvm", "主控节点": "vdb:apiserver-vg vdc:containerd-vg vdd:kubelet-vg vde:etcd-vg"} {
		slots, err := layout(role, nil)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range slots {
			got = append(got, v.Disk+":"+v.VG)
			if (v.VG == "caas-lvm") != (v.LV == "" && v.Path == "") {
				t.Fatal(v)
			}
		}
		if strings.Join(got, " ") != want {
			t.Fatal(got)
		}
	}
	for _, d := range [][]string{{"vda"}, {"vdb", "/dev/vdb"}, {"sda1", "sdb"}, {"nvme0n1p1", "vdb"}, {"../vdb", "vdc"}, {"vdb';echo unsafe", "sdb"}} {
		if _, err := layout("工作节点", d); err == nil {
			t.Fatal(d)
		}
	}
	slots, e := layout("工作节点", []string{"/dev/sdb", "nvme1n1"})
	if e != nil || slots[0].Disk != "sdb" || layouts[0].Slots[0].Disk != "vdb" {
		t.Fatal(e)
	}
}

func TestAddressAndCredentialBinding(t *testing.T) {
	in := Input{Role: "工作节点", IP: "192.0.2.1", EIP: "192.0.2.2", Jump: "192.0.2.3", Password: "node", JumpPassword: "via", User: "root"}
	m := New(func(context.Context, uint) (Input, Login, error) {
		return Input{IP: "192.0.2.9"}, Login{Password: "asset"}, nil
	})
	n, err := m.resolve(context.Background(), 1, in)
	if err != nil || n.Node.Addr != "192.0.2.2:22" || n.Via.Addr != "" {
		t.Fatal(err)
	}
	in.EIP = ""
	n, err = m.resolve(context.Background(), 1, in)
	if err != nil || n.Via.Addr != "192.0.2.3:22" || n.Via.Password != "via" || n.Node.Password != "node" {
		t.Fatal(err)
	}
	in.HostID = 1
	if _, err = m.resolve(context.Background(), 1, in); err == nil {
		t.Fatal("missing jump username")
	}
	in.JumpUser = "jump"
	n, err = m.resolve(context.Background(), 1, in)
	if err != nil || n.Node.Addr != "192.0.2.9:22" || n.Node.Password != "asset" || n.Via.Password != "via" {
		t.Fatal(err)
	}
}

func TestImportAndReadonly(t *testing.T) {
	m := New(nil)
	router := gin.New()
	user := "test"
	g := router.Group("/disk", func(c *gin.Context) { c.Set(rbac.UserIdKey, uint(1)); c.Set(rbac.UsernameKey, user) })
	m.Register(g)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/disk/layouts", nil))
	if w.Code != 403 {
		t.Fatal("readonly access", w.Code)
	}
	user = "admin"
	for _, via := range []bool{false, true} {
		f := excelize.NewFile()
		cols := []string{"IP", "节点EIP", "端口", "账号", "密码", "节点类型（必填）"}
		vals := []string{"192.0.2.1", "", "22", "root", "node-secret", "工作节点"}
		if via {
			cols = append(cols, "部署机EIP", "部署机端口", "部署机账号", "部署机密码")
			vals = append(vals, "192.0.2.2", "2222", "jump", "jump-secret")
		}
		if e := f.SetSheetRow("Sheet1", "A1", &cols); e != nil {
			t.Fatal(e)
		}
		if e := f.SetSheetRow("Sheet1", "A2", &vals); e != nil {
			t.Fatal(e)
		}
		var buf bytes.Buffer
		mp := multipart.NewWriter(&buf)
		part, e := mp.CreateFormFile("file", "input.xlsx")
		if e != nil {
			t.Fatal(e)
		}
		if e = f.Write(part); e != nil {
			t.Fatal(e)
		}
		mp.Close()
		f.Close()
		req := httptest.NewRequest("POST", "/disk/import", &buf)
		req.Header.Set("Content-Type", mp.FormDataContentType())
		w = httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if strings.Contains(w.Body.String(), "secret") {
			t.Fatal("import returned credential")
		}
		var got struct{ Data []Input }
		if e = json.Unmarshal(w.Body.Bytes(), &got); e != nil || len(got.Data) != 1 || got.Data[0].Ticket == "" {
			t.Fatal(w.Body.String())
		}
		in := got.Data[0]
		if _, e = m.resolve(context.Background(), 2, in); e == nil {
			t.Fatal("cross-user access")
		}
		n, e := m.resolve(context.Background(), 1, in)
		if e != nil || n.Node.Password != "node-secret" || via && (n.Via.Password != "jump-secret" || n.Via.Addr != "192.0.2.2:2222") {
			t.Fatal("wrong connection", e)
		}
		in.IP = "192.0.2.22"
		if _, e = m.resolve(context.Background(), 1, in); e == nil {
			t.Fatal("ticket redirected")
		}
	}
}

func TestPlanReservation(t *testing.T) {
	m := New(nil)
	slots, _ := layout("工作节点", nil)
	target := Target{Slots: slots}
	r := Result{}
	for _, s := range []string{"HOST|test|boot", "PLAN|新建|one", "STAMP|" + strings.Repeat("0", 64), "CHECK|待配置"} {
		r.read(target, s)
	}
	if r.actionable() {
		t.Fatal("incomplete plan")
	}
	r.read(target, "PLAN|迁移|two")
	r.read(target, "STAMP|"+strings.Repeat("0", 64))
	if !r.actionable() {
		t.Fatal("missing plan")
	}
	key := m.save(ticket{owner: 1, plan: &plan{target: target, snapshot: r, migrate: true}})
	for _, req := range []executeRequest{
		{[]string{key}, "确认分盘 1 台 迁移", true, true},
		{[]string{key}, "确认分盘 1 台", false, false},
		{[]string{key, key}, "确认分盘 2 台 迁移", false, true},
	} {
		if _, _, e := m.reserve(1, req); e == nil {
			t.Fatal("accepted invalid request")
		}
	}
	req := executeRequest{[]string{key}, "确认分盘 1 台 迁移 重启", true, true}
	if _, _, e := m.reserve(2, req); e == nil {
		t.Fatal("wrong owner")
	}
	j, _, e := m.reserve(1, req)
	if e != nil {
		t.Fatal(e)
	}
	j.Running = false
	if _, _, e = m.reserve(1, req); e == nil {
		t.Fatal("replayed")
	}
}

func TestFingerprintBeforeAuthentication(t *testing.T) {
	_, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	key, e := ssh.NewSignerFromKey(priv)
	if e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int32
	cfg := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { calls.Add(1); return nil, nil }}
	cfg.AddHostKey(key)
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			sc, _, _, e := ssh.NewServerConn(conn, cfg)
			if e == nil {
				sc.Close()
			}
			conn.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	node := Login{Addr: listener.Addr().String(), User: "test", Password: "unit-test"}
	_, e = login(ctx, node, "", false, nil)
	var ch *Challenge
	if !errors.As(e, &ch) || ch.Fingerprint != ssh.FingerprintSHA256(key.PublicKey()) {
		t.Fatal(e)
	}
	if _, e = login(ctx, node, "different", false, nil); e == nil || calls.Load() != 0 {
		t.Fatal("credential sent without trust")
	}
	c, e := login(ctx, node, ch.Fingerprint, false, nil)
	if e != nil || calls.Load() != 1 {
		t.Fatal(e)
	}
	c.Close()
}
