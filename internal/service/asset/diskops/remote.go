package diskops

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type Pins struct{ Node, Via string }
type Challenge struct {
	Address, Fingerprint string
	Jump                 bool
}

func (q *Challenge) Error() string { return "请核对 SSH 主机指纹" }

type remote struct{ client, via *ssh.Client }

func (r *remote) close() {
	if r.client != nil {
		r.client.Close()
	}
	if r.via != nil {
		r.via.Close()
	}
}
func login(ctx context.Context, t Login, pin string, jump bool, via *ssh.Client) (*ssh.Client, error) {
	var auth ssh.AuthMethod
	if t.Key != "" {
		var signer ssh.Signer
		var err error
		if t.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(t.Key), []byte(t.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(t.Key))
		}
		if err != nil {
			return nil, errors.New("SSH 私钥无法解密或格式无效")
		}
		auth = ssh.PublicKeys(signer)
	} else {
		auth = ssh.Password(t.Password)
	}
	var conn net.Conn
	var err error
	if via != nil {
		conn, err = via.DialContext(ctx, "tcp", t.Addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", t.Addr)
	}
	if err != nil {
		if via != nil {
			return nil, errors.New("部署机无法转发至目标，请检查路由和 SSH TCP 转发权限")
		}
		return nil, fmt.Errorf("无法连接 %s", t.Addr)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	var challenge *Challenge
	cfg := &ssh.ClientConfig{User: t.User, Auth: []ssh.AuthMethod{auth}, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fp := ssh.FingerprintSHA256(key)
		if pin != fp {
			challenge = &Challenge{t.Addr, fp, jump}
			return challenge
		}
		return nil
	}}
	c, ch, req, err := ssh.NewClientConn(conn, t.Addr, cfg)
	if err != nil {
		conn.Close()
		if challenge != nil {
			if pin != "" {
				return nil, fmt.Errorf("%s 主机指纹变化，已阻止连接，请核实后重新建立计划", t.Addr)
			}
			return nil, challenge
		}
		return nil, fmt.Errorf("%s SSH 握手或身份认证失败", t.Addr)
	}
	return ssh.NewClient(c, ch, req), nil
}
func connect(ctx context.Context, t Target, p Pins) (*remote, error) {
	sub, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r := &remote{}
	var err error
	if t.Via.Addr != "" {
		r.via, err = login(sub, t.Via, p.Via, true, nil)
		if err != nil {
			return nil, err
		}
	}
	r.client, err = login(sub, t.Node, p.Node, false, r.via)
	if err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}
func (r *remote) run(ctx context.Context, body string, onLine func(string)) error {
	stop := context.AfterFunc(ctx, r.close)
	defer stop()
	s, err := r.client.NewSession()
	if err != nil {
		return errors.New("无法建立 SSH 会话")
	}
	defer s.Close()
	// 先完整读取脚本，再执行，避免 LVM 或其他命令从 SSH 输入读取确认。
	s.Stdin = strings.NewReader("{\n" + body + "\n} </dev/null\n")
	stdout, err := s.StdoutPipe()
	if err != nil {
		return err
	}
	if err = s.Start("bash --noprofile --norc -s"); err != nil {
		return errors.New("启动 Bash 失败")
	}
	scan := bufio.NewScanner(stdout)
	for scan.Scan() {
		onLine(scan.Text())
	}
	if scan.Err() != nil {
		return errors.New("远程输出不完整")
	}
	if err = s.Wait(); err != nil {
		if ctx.Err() != nil {
			return errors.New("远程操作超时，状态未知，请先核实现场")
		}
		return errors.New("远程命令失败或连接中断，请重新检查实际状态")
	}
	return nil
}

func inspect(ctx context.Context, r *remote, t Target, migrate bool) Result {
	out := initial(t)
	body, err := render(t, "inspect", "", migrate)
	if err == nil {
		err = r.run(ctx, body, func(line string) { out.read(t, line) })
	}
	if out.Error == "" {
		switch {
		case err != nil:
			out.Error = err.Error()
		case len(out.Blocks) > 0:
			out.Stage = "已拦截"
		case out.stamp == "" || out.Check == "":
			out.Error = "未收到完整检查结果"
		case out.done():
			out.Stage = "检查通过"
		default:
			out.Stage = "待分盘"
		}
	}
	if out.Error != "" {
		out.Stage = "检查失败"
	}
	return out
}

type plan struct {
	target   Target
	pins     Pins
	snapshot Result
	migrate  bool
}

func (p plan) apply(ctx context.Context, reboot bool, log func(string)) error {
	r, err := connect(ctx, p.target, p.pins)
	if err != nil {
		return err
	}
	defer r.close()
	if !p.snapshot.done() {
		body, e := render(p.target, "apply", p.snapshot.stamp, p.migrate)
		if e != nil {
			return e
		}
		ok := false
		var fail string
		e = r.run(ctx, body, func(line string) {
			switch {
			case line == "APPLIED|ok":
				ok = true
			case strings.HasPrefix(line, "FAIL|"):
				fail = strings.TrimPrefix(line, "FAIL|")
				log(line)
			case strings.HasPrefix(line, "BLOCK|"), strings.HasPrefix(line, "BACKUP|"), strings.HasPrefix(line, "STEP|"):
				log(line)
			}
		})
		if fail != "" {
			return errors.New(fail)
		}
		if e != nil {
			return e
		}
		if !ok {
			return errors.New("写入前检查未通过，已中止")
		}
	}
	log("STEP|重启安全检查")
	check := inspect(ctx, r, p.target, false)
	if !check.done() || check.boot != p.snapshot.boot || check.Hostname != p.snapshot.Hostname || p.snapshot.done() && check.stamp != p.snapshot.stamp {
		for _, b := range check.Blocks {
			log("BLOCK|" + b)
		}
		return errors.New("挂载、启动标识或 fstab 复核失败，未触发重启。" + check.Error)
	}
	log("STEP|重启前检查通过")
	if !reboot {
		return nil
	}
	log("STEP|请求重启，等待新 boot_id")
	if err = r.run(ctx, "systemctl reboot --no-block", func(string) {}); err != nil {
		return errors.New("重启请求未确认，请核查节点，不会重复下发")
	}
	r.close()
	sub, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	for {
		select {
		case <-sub.Done():
			return errors.New("等待重启复检超时，请人工复核")
		case <-time.After(10 * time.Second):
		}
		c, e := connect(sub, p.target, p.pins)
		if e != nil {
			continue
		}
		post := inspect(sub, c, p.target, false)
		c.close()
		if post.boot == "" || post.boot == check.boot {
			continue
		}
		if !post.done() || post.Hostname != check.Hostname {
			return errors.New("主机已重新连接，重启后复检未通过")
		}
		log("STEP|boot_id 已变化，重启后挂载与 fstab 复检通过")
		return nil
	}
}
