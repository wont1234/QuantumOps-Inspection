package mwprobe

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// MySQLProber 探测 MySQL / MariaDB。
type MySQLProber struct{}

func init() { Register(&MySQLProber{}) }

// Type 实现 Prober。
func (p *MySQLProber) Type() string { return "mysql" }

// Probe 建连后读取服务端版本与连接信息，只读，不执行任何写操作。
func (p *MySQLProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)
	addrs := normalizeAddrs(t, "3306")

	results := probeProtocolPorts(ctx, t, addrs)
	if ok, _ := summarizeTCP(c, StageKeyTCP, "TCP 端口探测", results); ok == 0 {
		return Report{}
	}

	addr := firstReachable(results)
	dbName := t.Param("database")
	if dbName == "" {
		dbName = "information_schema"
	}
	cfg := mysql.NewConfig()
	cfg.User = t.Username
	cfg.Passwd = t.Password
	cfg.Net = "tcp"
	cfg.Addr = addr
	cfg.DBName = dbName
	cfg.Timeout = t.Timeout
	cfg.ReadTimeout = t.Timeout
	cfg.WriteTimeout = t.Timeout
	cfg.TLSConfig = mysqlTLSName(t)
	cfg.ParseTime = false
	cfg.Params = map[string]string{"charset": "utf8mb4"}

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		c.fail(StageKeyHandshake, "协议握手", "构造连接串失败", err, "请核对地址、端口与库名", nil)
		return Report{}
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(2)
	db.SetConnMaxLifetime(time.Minute)

	var (
		hostname, version, serverUUID string
		port                          int
		now                           string
	)
	pingDuration := timed(func() {
		err = db.PingContext(ctx)
	})
	if err != nil {
		if isSQLAuthError(err) {
			c.fail(StageKeyAuth, "认证", "MySQL 认证失败", err, "请核对用户名、密码与授权主机", nil)
			return Report{}
		}
		c.fail(StageKeyHandshake, "协议握手", "MySQL 协议握手失败", err,
			"请确认端口是否为 MySQL 协议、是否启用了 TLS、库名是否存在", map[string]any{"database": dbName})
		return Report{}
	}
	c.add(Stage{
		Key: StageKeyHandshake, Name: "协议握手与认证", Status: StatusOK, DurationMS: pingDuration,
		Detail: "连接建立并认证通过", Fields: map[string]any{"addr": addr, "database": dbName},
	})

	query := "SELECT NOW(), @@hostname, @@port, @@version, @@server_uuid"
	readDuration := timed(func() {
		row := db.QueryRowContext(ctx, query)
		_ = row.Scan(&now, &hostname, &port, &version, &serverUUID)
	})
	if version == "" {
		// server_uuid 在 MariaDB 上不存在，重试一次不含该字段的查询
		readDuration = timed(func() {
			row := db.QueryRowContext(ctx, "SELECT NOW(), @@hostname, @@port, @@version")
			_ = row.Scan(&now, &hostname, &port, &version)
		})
	}
	if version == "" {
		c.fail(StageKeyRead, "读取服务端信息", "查询服务端信息失败", err, "请确认账号是否具备基本查询权限", nil)
		return Report{}
	}

	fields := map[string]any{
		"hostname": hostname,
		"port":     port,
		"version":  version,
		"now":      now,
	}
	if serverUUID != "" {
		fields["serverUuid"] = serverUUID
	}
	c.add(Stage{
		Key: StageKeyRead, Name: "读取服务端信息", Status: StatusOK, DurationMS: readDuration,
		Detail: fmt.Sprintf("服务端版本 %s，主机 %s:%d", version, hostname, port),
		Fields: fields,
	})
	c.skip(StageKeyWrite, "写入验证", "SQL 探测仅执行只读查询", "如需验证写入请在业务侧验证")
	return Report{CleanupStatus: CleanupSkipped}
}

// mysqlTLSName 返回 go-sql-driver 使用的 TLS 配置名。
func mysqlTLSName(t Target) string {
	if !t.TLS {
		return ""
	}
	if t.TLSInsecure {
		return "skip-verify"
	}
	return "true"
}

func isSQLAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "access denied") ||
		strings.Contains(msg, "authentication failed") ||
		strings.Contains(msg, "password authentication failed") ||
		strings.Contains(msg, "no pg_hba.conf entry") ||
		strings.Contains(msg, "role") && strings.Contains(msg, "does not exist")
}
