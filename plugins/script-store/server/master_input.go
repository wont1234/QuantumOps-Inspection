package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/pkg/response"
	"github.com/ydcloud-dy/opshub/plugins/script-store/model"
	scripts "github.com/ydcloud-dy/opshub/scripts/script-store"
	"golang.org/x/crypto/nacl/box"
)

const maxCSV = 512 * 1024

type masterTicket struct {
	owner, script uint
	private       *[32]byte
}

var masterKeys sync.Map
var invalidMaster = errors.New("清单无效、已使用或已过期，请重新选择 CSV")

func officialCount(s string) bool {
	normalize := func(x string) string {
		return strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(x, "\r\n", "\n"), "\ufeff"))
	}
	// 允许已发布的 v1.2.0 和 v1.3.1 继续执行，保留对脚本正文的严格校验。
	body := normalize(s)
	if body == normalize(scripts.MiddlewareCount) {
		return true
	}
	sum := sha256.Sum256([]byte(body))
	hash := hex.EncodeToString(sum[:])
	return hash == "e115fecb19273467c842af7df711f3097fd8a8c9c1e7a5fcf38aa7597112c5a5" || hash == "c2a361fdb58ee2b1e76251e0c6998bea1a015bccc2570789de5e954fa2f32b13"
}

func hasMasterFile(s *model.PythonScript) bool {
	var params []struct{ Name, Type string }
	if json.Unmarshal([]byte(s.Parameters), &params) != nil {
		return false
	}
	for _, p := range params {
		if p.Name == "master_file" && p.Type == "file" {
			return true
		}
	}
	return false
}

func masterOwner(c *gin.Context) uint {
	id, _ := c.Get("user_id")
	uid, _ := id.(uint)
	return uid
}

func issueMasterKey(owner, script uint) (string, error) {
	pub, private, err := box.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	key := base64.StdEncoding.EncodeToString(pub[:])
	masterKeys.Store(key, masterTicket{owner, script, private})
	time.AfterFunc(15*time.Minute, func() { masterKeys.Delete(key) })
	return key, nil
}

func (h *Handler) masterKey(c *gin.Context) {
	owner := masterOwner(c)
	if owner == 0 {
		response.ErrorCode(c, 401, "请重新登录")
		return
	}
	if runtime.GOOS != "linux" {
		response.ErrorCode(c, 400, "清单内存传递需要 Linux 平台")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	var script model.PythonScript
	if err != nil || h.db.Where("id = ? AND deleted_at IS NULL", id).First(&script).Error != nil || !hasMasterFile(&script) || !officialCount(script.Content) {
		response.ErrorCode(c, 400, "请使用平台配套的中间件数量统计 v1.3.2 原文，参数 master_file 设为文件")
		return
	}
	key, err := issueMasterKey(owner, script.ID)
	if err != nil {
		response.ErrorCode(c, 500, "生成单次密钥失败")
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{"publicKey": key})
}

// 在生成 main.py 前替换密文。只有配套脚本可使用单次票据，不能用于定时任务。
func openMaster(s *model.PythonScript, params map[string]string, owner uint) ([]byte, error) {
	raw := params["master_file"]
	if !strings.HasPrefix(raw, "mw1:") {
		if hasMasterFile(s) && officialCount(s.Content) && (raw != "" || (params["ssh_hosts"] == "" && params["kubeconfig_content"] == "" && params["kubeconfigs"] == "")) {
			return nil, errors.New("请刷新页面并选择本次执行的 Master 清单")
		}
		return nil, nil
	}
	if len(raw) > maxCSV*2 || owner == 0 || !officialCount(s.Content) || !hasMasterFile(s) {
		return nil, invalidMaster
	}
	fields := strings.SplitN(raw, ":", 5)
	if len(fields) != 5 {
		return nil, invalidMaster
	}
	entry, ok := masterKeys.Load(fields[1])
	if !ok {
		return nil, invalidMaster
	}
	t := entry.(masterTicket)
	if t.owner != owner || t.script != s.ID || !masterKeys.CompareAndDelete(fields[1], entry) {
		return nil, invalidMaster
	}
	defer clear(t.private[:])
	decode := base64.StdEncoding.Strict().DecodeString
	key, e1 := decode(fields[2])
	nonce, e2 := decode(fields[3])
	cipher, e3 := decode(fields[4])
	if e1 != nil || e2 != nil || e3 != nil || len(key) != 32 || len(nonce) != 24 || len(cipher) <= box.Overhead || len(cipher) > maxCSV+box.Overhead {
		return nil, invalidMaster
	}
	data, ok := box.Open(nil, cipher, (*[24]byte)(nonce), (*[32]byte)(key), t.private)
	if !ok {
		return nil, invalidMaster
	}
	params["master_file"] = "/proc/self/fd/3"
	return data, nil
}

// 仅把匿名管道的读端交给本次 Python 进程，避免 CSV 进入上传目录、工作目录或执行产物。
func attachMaster(cmd *exec.Cmd, data []byte) (func(), error) {
	if len(data) == 0 {
		return func() {}, nil
	}
	if runtime.GOOS != "linux" || len(cmd.ExtraFiles) != 0 {
		return nil, invalidMaster
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	if err = r.Chmod(0600); err != nil {
		r.Close()
		w.Close()
		return nil, err
	}
	cmd.ExtraFiles = []*os.File{r}
	done := make(chan struct{})
	go func() { defer close(done); defer w.Close(); _, _ = w.Write(data) }()
	return func() { r.Close(); <-done }, nil
}
