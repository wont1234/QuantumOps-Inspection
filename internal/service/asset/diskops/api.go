package diskops

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/internal/service/rbac"
	"github.com/ydcloud-dy/opshub/pkg/response"
)

type AssetLookup func(context.Context, uint) (Input, Login, error)
type ticket struct {
	owner   uint
	expires time.Time
	plan    *plan
	input   *Input
}
type job struct {
	ID                    string
	Results               []Result
	Running, Stop, Reboot bool
}
type Manager struct {
	mu      sync.Mutex
	lookup  AssetLookup
	tickets map[string]ticket
	jobs    map[uint]*job
}

func New(lookup AssetLookup) *Manager {
	return &Manager{lookup: lookup, tickets: make(map[string]ticket), jobs: make(map[uint]*job)}
}
func (m *Manager) Register(g *gin.RouterGroup) {
	g.Use(func(c *gin.Context) {
		if rbac.IsReadonlyUser(c) || rbac.GetUserID(c) == 0 {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
		c.Next()
	})
	g.GET("/layouts", func(c *gin.Context) { response.Success(c, layouts) })
	g.POST("/import", m.importRows)
	g.GET("/template", template)
	g.POST("/export", report)
	g.POST("/inspect", m.preview)
	g.POST("/execute", m.execute)
	g.POST("/stop", m.stop)
	g.GET("/job", m.status)
}
func (m *Manager) save(t ticket) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.tickets) >= 2000 {
		return ""
	}
	key := id()
	t.expires = time.Now().Add(15 * time.Minute)
	m.tickets[key] = t
	time.AfterFunc(15*time.Minute, func() { m.mu.Lock(); delete(m.tickets, key); m.mu.Unlock() })
	return key
}
func (m *Manager) resolve(ctx context.Context, owner uint, in Input) (Target, error) {
	if in.HostID != 0 {
		host, cred, err := m.lookup(ctx, in.HostID)
		if err != nil {
			return Target{}, err
		}
		// 资产凭据绝不跟随用户输入的另一个地址；部署机必须单独提供认证。
		host.Role, host.Disks, host.Line = in.Role, in.Disks, in.Line
		if in.Jump != "" {
			if in.JumpPassword == "" || in.JumpUser == "" {
				return Target{}, errors.New("资产使用跳板时请单独填写部署机凭据")
			}
			host.EIP = ""
			host.Jump, host.JumpUser, host.JumpPassword, host.JumpPort = in.Jump, in.JumpUser, in.JumpPassword, in.JumpPort
		}
		return resolve(host, cred)
	}
	if in.Ticket != "" {
		m.mu.Lock()
		saved := m.tickets[in.Ticket]
		m.mu.Unlock()
		if saved.input == nil || saved.owner != owner || !saved.expires.After(time.Now()) {
			return Target{}, errors.New("临时凭据已过期，请重新导入")
		}
		old := *saved.input
		if old.IP != in.IP || old.EIP != in.EIP || old.Port != in.Port || old.User != in.User || old.Jump != in.Jump || old.JumpPort != in.JumpPort || old.JumpUser != in.JumpUser {
			return Target{}, errors.New("导入连接信息已更改，请重新导入")
		}
		in.Password, in.JumpPassword = old.Password, old.JumpPassword
	}
	return resolve(in, Login{User: in.User, Password: in.Password})
}

func bad(c *gin.Context, msg string) { response.ErrorCode(c, 400, msg) }
func (m *Manager) preview(c *gin.Context) {
	var req struct {
		Input   Input
		Pins    Pins
		Migrate bool
	}
	if c.ShouldBindJSON(&req) != nil {
		bad(c, "参数不正确")
		return
	}
	owner := rbac.GetUserID(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancel()
	t, err := m.resolve(ctx, owner, req.Input)
	if err != nil {
		bad(c, err.Error())
		return
	}
	conn, err := connect(ctx, t, req.Pins)
	if err != nil {
		var ask *Challenge
		if errors.As(err, &ask) {
			response.Success(c, gin.H{"challenge": ask})
			return
		}
		bad(c, err.Error())
		return
	}
	defer conn.close()
	res := inspect(ctx, conn, t, req.Migrate)
	key := ""
	if res.done() || res.actionable() {
		key = m.save(ticket{owner: owner, plan: &plan{t, req.Pins, res, req.Migrate}})
		if key == "" {
			bad(c, "预检缓存已满，请稍后再试")
			return
		}
	}
	response.Success(c, gin.H{"result": res, "planToken": key})
}

type executeRequest struct {
	Tokens          []string
	Confirm         string
	Reboot, Migrate bool
}

func phrase(n int, reboot, migrate bool) string {
	s := fmt.Sprintf("确认分盘 %d 台", n)
	if migrate {
		s += " 迁移"
	}
	if reboot {
		s += " 重启"
	}
	return s
}
func (m *Manager) reserve(owner uint, req executeRequest) (*job, []plan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(req.Tokens) == 0 || len(req.Tokens) > 50 {
		return nil, nil, errors.New("请核对台数及操作确认文字")
	}
	for _, j := range m.jobs {
		if j.Running {
			return nil, nil, errors.New("正在执行分盘任务，请完成后再提交")
		}
	}
	seen := map[string]bool{}
	var batch []plan
	j := &job{ID: id(), Running: true, Reboot: req.Reboot}
	pending := 0
	for _, key := range req.Tokens {
		v := m.tickets[key]
		if v.owner != owner || v.plan == nil || !v.expires.After(time.Now()) || v.plan.migrate != req.Migrate {
			return nil, nil, errors.New("预检已过期、已使用或选项变化，请重新检查")
		}
		p := *v.plan
		if p.snapshot.boot == "" || !digest.MatchString(p.snapshot.stamp) || (!p.snapshot.done() && !p.snapshot.actionable()) {
			return nil, nil, errors.New("预检结果不完整，请重新检查")
		}
		if seen[p.snapshot.boot] {
			return nil, nil, errors.New("检测到重复主机，请检查直连和跳板地址")
		}
		seen[p.snapshot.boot] = true

		batch = append(batch, p)
		row := p.snapshot
		if row.done() {
			row.Stage = "已跳过"
			row.Steps = []string{"已符合布局，未写盘、未重启"}
		} else {
			pending++
			row.Stage = "排队中"
		}
		j.Results = append(j.Results, row)
	}
	if req.Confirm != phrase(pending, req.Reboot, req.Migrate) {
		return nil, nil, errors.New("执行台数或选项发生变化，请重新核对")
	}
	if pending == 0 {
		return nil, nil, errors.New("已全部符合布局，无需变更")
	}
	for _, k := range req.Tokens {
		delete(m.tickets, k)
	}
	m.jobs[owner] = j
	return j, batch, nil
}
func (m *Manager) execute(c *gin.Context) {
	var req executeRequest
	if c.ShouldBindJSON(&req) != nil {
		bad(c, "参数不正确")
		return
	}
	owner := rbac.GetUserID(c)
	j, batch, err := m.reserve(owner, req)
	if err != nil {
		bad(c, err.Error())
		return
	}
	go m.run(owner, j, batch, plan.apply)
	response.Success(c, j.ID)
}
func (m *Manager) run(owner uint, j *job, batch []plan, apply func(plan, context.Context, bool, func(string)) error) {
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		j.Running = false
		for i := range j.Results {
			if j.Results[i].Stage == "排队中" {
				j.Results[i].Stage = "未执行"
			}
		}
	}()
	for i, p := range batch {
		if p.snapshot.done() {
			continue
		}
		m.mu.Lock()
		if j.Stop {
			m.mu.Unlock()
			return
		}
		row := &j.Results[i]
		row.Stage = "执行中"
		row.Check = "执行中"
		m.mu.Unlock()
		log.Printf("[diskops] user=%d job=%s addr=%s role=%s layout=%v migrate=%t reboot=%t", owner, j.ID, p.target.Node.Addr, p.target.Role, p.target.Slots, p.migrate, j.Reboot)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		err := apply(p, ctx, j.Reboot, func(line string) {
			m.mu.Lock()
			defer m.mu.Unlock()
			row.read(p.target, line)
			if strings.HasPrefix(line, "STEP|") {
				row.Stage = strings.TrimPrefix(line, "STEP|")
			}
		})
		cancel()
		m.mu.Lock()
		if err != nil {
			row.Stage = "已中止"
			row.Error = err.Error()
			if row.Check == "执行中" {
				row.Check = "未通过"
			}
		} else {
			row.Stage = "完成"
			row.Check = "通过"
			if j.Reboot {
				row.Stage = "重启复检通过"
			}
		}
		log.Printf("[diskops] user=%d job=%s addr=%s stage=%s backup=%s error=%q", owner, j.ID, p.target.Node.Addr, row.Stage, row.Backup, row.Error)
		m.mu.Unlock()
		if err != nil {
			return
		}
	}
}
func (m *Manager) status(c *gin.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	response.Success(c, m.jobs[rbac.GetUserID(c)])
}
func (m *Manager) stop(c *gin.Context) {
	var req struct{ ID string }
	if c.ShouldBindJSON(&req) != nil {
		bad(c, "参数不正确")
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[rbac.GetUserID(c)]
	if j == nil || !j.Running || j.ID != req.ID {
		bad(c, "任务已结束")
		return
	}
	j.Stop = true
	response.Success(c, true)
}
