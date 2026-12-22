//go:build windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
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

type startError struct {
	code uint32
	err  error
}

func (e *startError) Error() string { return fmt.Sprintf("启动失败 [%d] %v", e.code, e.err) }

var configDir = flag.String("config-dir", "", "指定本机配置目录的绝对路径")
var reconfigure = flag.Bool("configure", false, "重新配置")
var checkOnly = flag.Bool("check", false, "只检查配置及当前账号的解密能力，不联网")

func resolveDir(path string) (string, error) {
	if path != "" {
		if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 {
			return "", errors.New("请使用本机盘符绝对路径")
		}
		return filepath.Clean(path), nil
	}
	root, e := windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0)
	if e != nil || root == "" {
		root, e = os.UserConfigDir()
	}
	if e != nil || root == "" {
		return "", errors.New("无法定位当前账号配置目录，请指定 --config-dir")
	}
	return filepath.Join(root, "OpsHubAlertRelay"), nil
}

func loadProtected(path string) (config, error) {
	var c config
	b, e := os.ReadFile(filepath.Join(path, "relay.dat"))
	if e != nil {
		return c, &startError{103, e}
	}
	b, e = protect(b, false)
	if e != nil {
		return c, &startError{104, e}
	}
	if json.Unmarshal(b, &c) != nil || c.Platform == "" || c.BotID == "" || c.Secret == "" || c.Token == "" {
		return c, &startError{105, errors.New("配置损坏或不完整")}
	}
	return c, nil
}

func launch(ctx context.Context, service bool, ready chan<- struct{}) (err error) {
	var e error
	dir, e = resolveDir(*configDir)
	if e != nil {
		return &startError{101, e}
	}
	if !service && !*checkOnly {
		if e = os.MkdirAll(dir, 0700); e != nil {
			return &startError{101, e}
		}
	}
	if !service && *checkOnly {
		c, e := loadProtected(dir)
		if e != nil {
			return e
		}
		fmt.Printf("配置可解密，个人绑定 %t，目录 %s\n", c.User != "" && c.Binding != "", dir)
		return nil
	}
	if service {
		if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
			return &startError{101, errors.New("配置目录不存在或不可访问")}
		}
	}
	logFile := &lumberjack.Logger{Filename: filepath.Join(dir, "relay.log"), MaxSize: 5, MaxBackups: 3, MaxAge: 14}
	defer logFile.Close()
	log.SetOutput(logFile)
	if !service {
		log.SetOutput(io.MultiWriter(os.Stdout, logFile))
	}
	if service {
		defer func() {
			if err != nil {
				log.Print(err)
			}
		}()
		if e = log.Output(1, "服务正在读取配置 "+dir); e != nil {
			return &startError{107, e}
		}
	}
	lock, e := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr("Global\\OpsHubAlertRelayAgent"))
	if lock != 0 {
		defer windows.CloseHandle(lock)
	}
	if e != nil {
		return &startError{102, fmt.Errorf("中转实例锁不可用，请检查前台进程和权限 %w", e)}
	}
	var c config
	_, statErr := os.Stat(filepath.Join(dir, "relay.dat"))
	if !service && (os.IsNotExist(statErr) || *reconfigure) {
		c, e = configure()
	} else {
		c, e = loadProtected(dir)
	}
	if e != nil {
		return e
	}
	a := agent{config: c, save: persist, url: endpoint}
	if c.User == "" || c.Binding == "" {
		if service {
			return &startError{106, errors.New("请先在交互模式下完成个人绑定")}
		}
		a.pair = "bind-" + relaywire.ID()[:16]
		a.expires = time.Now().Add(10 * time.Minute)
		fmt.Printf("认证成功后，10 分钟内单聊哈基米一号，发送以下配对码（过期请重启）：\n%s\n", a.pair)
	}
	if service {
		log.Print("服务本地初始化完成，开始连接企业微信")
		close(ready)
	}
	a.run(ctx)
	return nil
}

type runner struct{}

func (runner) Execute(_ []string, in <-chan svc.ChangeRequest, out chan<- svc.Status) (bool, uint32) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out <- svc.Status{State: svc.StartPending, WaitHint: 30000}
	done := make(chan error, 1)
	ready := make(chan struct{})
	go func() { done <- launch(ctx, true, ready) }()
	select {
	case e := <-done:
		var failure *startError
		if errors.As(e, &failure) {
			return true, failure.code
		}
		return true, 108
	case <-ready:
	}
	out <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case e := <-done:
			if e != nil {
				return true, 108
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
	flag.Parse()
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
	if e := launch(ctx, false, nil); e != nil {
		if *checkOnly {
			fmt.Println(e)
			os.Exit(1)
		}
		fmt.Println(e, "，按回车退出")
		bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
}
