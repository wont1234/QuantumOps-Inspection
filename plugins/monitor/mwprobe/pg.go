package mwprobe

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
)

// PostgreSQLProber 探测 PostgreSQL。
type PostgreSQLProber struct{}

func init() {
	Register(&PostgreSQLProber{})
	Register(&KingbaseProber{})
}

// Type 实现 Prober。
func (p *PostgreSQLProber) Type() string { return "postgresql" }

// Probe 建连后读取服务端版本与连接信息，只读。
func (p *PostgreSQLProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	return probePostgresLike(ctx, t, newCollector(emit), "5432", "PostgreSQL")
}

// KingbaseProber 探测人大金仓 KingbaseES（兼容 PostgreSQL 协议）。
type KingbaseProber struct{}

// Type 实现 Prober。
func (p *KingbaseProber) Type() string { return "kingbase" }

// Probe 建连后读取服务端版本与连接信息，只读。
func (p *KingbaseProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	return probePostgresLike(ctx, t, newCollector(emit), "54321", "KingbaseES")
}

func probePostgresLike(ctx context.Context, t Target, c *collector, defaultPort, label string) Report {
	addrs := normalizeAddrs(t, defaultPort)

	results := probeProtocolPorts(ctx, t, addrs)
	if ok, _ := summarizeTCP(c, StageKeyTCP, "TCP 端口探测", results); ok == 0 {
		return Report{}
	}

	addr := firstReachable(results)
	dbName := t.Param("database")
	if dbName == "" {
		dbName = "postgres"
	}
	config, err := postgresProbeConfig(t, addr, dbName)
	if err != nil {
		c.fail(StageKeyHandshake, "协议配置", "初始化数据库连接配置失败", nil, "请核对主机、库名和后端运行环境", nil)
		return Report{}
	}

	var conn *pgx.Conn
	connectDuration := timed(func() {
		conn, err = pgx.ConnectConfig(ctx, config)
	})
	if err != nil {
		if isSQLAuthError(err) {
			c.fail(StageKeyAuth, "认证", label+" 认证失败", err, "请核对用户名、密码、库名与 pg_hba 授权", nil)
			return Report{}
		}
		c.fail(StageKeyHandshake, "协议握手", label+" 协议握手失败", err,
			"请确认端口是否为 PostgreSQL 协议、是否启用了 TLS、库名是否存在",
			map[string]any{"addr": addr, "database": dbName})
		return Report{}
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()

	c.add(Stage{
		Key: StageKeyHandshake, Name: "协议握手与认证", Status: StatusOK, DurationMS: connectDuration,
		Detail: "连接建立并认证通过", Fields: map[string]any{"addr": addr, "database": dbName},
	})

	var (
		now, clientAddr, serverAddr, version, currentDB string
		serverPort                                      int
	)
	query := `SELECT now()::text,
	                 COALESCE(inet_client_addr()::text, ''),
	                 COALESCE(inet_server_addr()::text, ''),
	                 COALESCE(inet_server_port(), 0),
	                 version(),
	                 current_database()`
	readDuration := timed(func() {
		row := conn.QueryRow(ctx, query)
		err = row.Scan(&now, &clientAddr, &serverAddr, &serverPort, &version, &currentDB)
	})
	if err != nil {
		c.add(Stage{Key: StageKeyRead, Name: "读取服务端信息", Status: StatusFail, DurationMS: readDuration,
			Detail: "查询服务端信息失败", Err: err.Error(), Hint: "请确认账号是否具备基本查询权限"})
		return Report{}
	}

	fields := map[string]any{
		"now":         now,
		"clientAddr":  clientAddr,
		"serverAddr":  serverAddr,
		"serverPort":  serverPort,
		"version":     version,
		"currentDb":   currentDB,
		"serverLabel": label,
	}
	c.add(Stage{
		Key: StageKeyRead, Name: "读取服务端信息", Status: StatusOK, DurationMS: readDuration,
		Detail: fmt.Sprintf("%s 服务端 %s:%d，库 %s", label, serverAddr, serverPort, currentDB),
		Fields: fields,
	})
	c.skip(StageKeyWrite, "写入验证", "SQL 探测仅执行只读查询", "如需验证写入请在业务侧验证")
	return Report{CleanupStatus: CleanupSkipped}
}

func postgresProbeConfig(t Target, addr, dbName string) (*pgx.ConnConfig, error) {
	config, err := pgx.ParseConfig(buildPostgresDSN(t, addr, dbName))
	if err != nil {
		return nil, err
	}
	config.Password = t.Password
	config.TLSConfig = tlsConfig(t)
	if config.TLSConfig != nil && config.TLSConfig.ServerName == "" {
		config.TLSConfig.ServerName, _, _ = net.SplitHostPort(addr)
	}
	config.Fallbacks = nil
	config.RuntimeParams = map[string]string{"application_name": "opshub-probe"}
	if name := t.Param("applicationName"); name != "" {
		config.RuntimeParams["application_name"] = name
	}
	return config, nil
}

// buildPostgresDSN 固定解析时的连接参数。实际密码和 TLS 由探测配置显式设置。
func buildPostgresDSN(t Target, addr, dbName string) string {
	username := t.Username
	if username == "" {
		username = "postgres"
		if t.Type == "kingbase" {
			username = "system"
		}
	}
	u := url.URL{
		Scheme: "postgres",
		Host:   addr,
		Path:   "/" + dbName,
		// 解析期间提供占位值，阻止驱动替探测目标从 .pgpass 或环境变量选用口令。
		User: url.UserPassword(username, "opshub-probe-placeholder"),
	}
	query := url.Values{}
	query.Set("sslmode", "disable")
	query.Set("target_session_attrs", "any")
	timeoutSeconds := int(t.Timeout.Seconds())
	if timeoutSeconds <= 0 {
		timeoutSeconds = 8
	}
	query.Set("connect_timeout", fmt.Sprintf("%d", timeoutSeconds))
	u.RawQuery = query.Encode()
	return u.String()
}
