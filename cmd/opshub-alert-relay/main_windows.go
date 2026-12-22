//go:build windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/ydcloud-dy/opshub/pkg/relaywire"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/term"
	"gopkg.in/natefinch/lumberjack.v2"
)

const serviceName = "OpsHubAlertRelay"

var dir string

// DPAPI 当前用户作用域。服务必须使用完成首次绑定的同一账号。
func protect(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("本地配置为空")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, errors.New("无法访问 Windows 保护的配置，请核对运行账号")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
func persist(c config) error {
	data, e := json.Marshal(c)
	if e != nil {
		return e
	}
	b, e := protect(data, true)
	if e != nil {
		return e
	}
	path := filepath.Join(dir, "relay.dat")
	if err := os.WriteFile(path+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func configure() (config, error) {
	var c config
	line := func(prompt string) string {
		fmt.Print(prompt)
		s, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		return strings.TrimSpace(s)
	}
	hidden := func(prompt string) string {
		fmt.Print(prompt)
		b, _ := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		return strings.TrimSpace(string(b))
	}
	c.Platform = strings.TrimRight(line("OpsHub 地址（含 http:// 或 https:// 及端口）："), "/")
	u, e := url.Parse(c.Platform)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "http" && u.Scheme != "https" {
		return c, errors.New("请填写平台根地址，不含页面路径")
	}
	c.Token = hidden("平台代理令牌（不回显）：")
	if _, err := relaywire.Seal(c.Token, "poll", 0); err != nil {
		return c, err
	}
	c.BotID = line("企业微信 Bot ID：")
	c.Secret = hidden("机器人 Secret（不回显）：")
	if c.BotID == "" || c.Secret == "" {
		return c, errors.New("机器人信息不能为空")
	}
	return c, persist(c)
}

func launch(ctx context.Context, service bool) error {
	root, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	dir = filepath.Join(root, "OpsHubAlertRelay")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	logFile := &lumberjack.Logger{Filename: filepath.Join(dir, "relay.log"), MaxSize: 5, MaxBackups: 3, MaxAge: 14}
	defer logFile.Close()
	log.SetOutput(logFile)
	if !service {
		log.SetOutput(io.MultiWriter(os.Stdout, logFile))
	}
	lock, e := windows.CreateMutex(nil, true, windows.StringToUTF16Ptr("Global\\OpsHubAlertRelayAgent"))
	if e != nil {
		return errors.New("中转程序已运行或无法取得实例锁")
	}
	defer windows.CloseHandle(lock)
	var c config
	b, e := os.ReadFile(filepath.Join(dir, "relay.dat"))
	if !service && (os.IsNotExist(e) || len(os.Args) > 1 && os.Args[1] == "--configure") {
		c, e = configure()
		if e != nil {
			return e
		}
	} else {
		if e != nil {
			return errors.New("请先以普通用户运行并配置中转程序")
		}
		b, e = protect(b, false)
		if e != nil {
			return e
		}
		if json.Unmarshal(b, &c) != nil {
			return errors.New("配置读取失败")
		}
	}
	a := agent{config: c, save: persist, url: endpoint}
	if c.User == "" {
		if service {
			return errors.New("请先在交互模式下完成个人绑定")
		}
		a.pair = "bind-" + relaywire.ID()[:16]
		a.expires = time.Now().Add(10 * time.Minute)
		fmt.Printf("认证成功后，10 分钟内单聊哈基米一号，发送以下配对码（过期请重启）：\n%s\n", a.pair)
	}
	a.run(ctx)
	return nil
}

type runner struct{}

func (runner) Execute(_ []string, in <-chan svc.ChangeRequest, out chan<- svc.Status) (bool, uint32) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out <- svc.Status{State: svc.StartPending}
	done := make(chan error, 1)
	go func() { done <- launch(ctx, true) }()
	out <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case e := <-done:
			if e != nil {
				return false, 1
			}
			return false, 0
		case req := <-in:
			switch req.Cmd {
			case svc.Interrogate:
				out <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				out <- svc.Status{State: svc.StopPending, WaitHint: 20000}
				cancel()
				<-done
				return false, 0
			}
		}
	}
}
func main() {
	service, e := svc.IsWindowsService()
	if e != nil {
		log.Fatal(e)
	}
	if service {
		if svc.Run(serviceName, runner{}) != nil {
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if e := launch(ctx, false); e != nil {
		fmt.Println(e, "，按回车退出")
		bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
}
