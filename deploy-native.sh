#!/bin/bash
# OpsHub 原生部署脚本 (非 Docker)
# 适用环境: UOS Server 20 / 任意 Linux ARM64 或 x86_64
# 前置条件: MySQL、Redis、Nginx 已安装并运行

set -e

# ==================== 颜色输出 ====================
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

info()  { echo -e "${GREEN}[INFO]${NC} $1"; }
warn()  { echo -e "${YELLOW}[WARN]${NC} $1"; }
error() { echo -e "${RED}[ERROR]${NC} $1"; exit 1; }

# ==================== 参数 ====================
INSTALL_DIR="/opt/opshub"
CONFIG_DIR="/etc/opshub"
LOG_DIR="/var/log/opshub"
DATA_DIR="/data/opshub"
PKG_DIR="${1:-./deploy-pkg}"   # 打包后的目录

# ==================== 检查 root ====================
if [ "$EUID" -ne 0 ]; then
    error "请使用 root 或 sudo 运行此脚本"
fi

echo "=========================================="
echo "  OpsHub 原生部署 (非 Docker)"
echo "=========================================="
echo ""

# ==================== 1. 检查依赖服务 ====================
info "检查依赖服务..."

# MySQL
if systemctl is-active --quiet mysqld 2>/dev/null || systemctl is-active --quiet mysql 2>/dev/null; then
    info "MySQL 运行中"
else
    warn "MySQL 未运行，请检查: systemctl status mysqld"
fi

# Redis
if systemctl is-active --quiet redis 2>/dev/null; then
    info "Redis 运行中"
    REDIS_PING=$(/usr/local/redis/bin/redis-cli -h 127.0.0.1 -p 6379 ping 2>/dev/null || echo "FAIL")
    if [ "$REDIS_PING" != "PONG" ]; then
        warn "Redis ping 失败，请检查配置"
    fi
else
    warn "Redis 未运行: systemctl status redis"
fi

# Nginx
if systemctl is-active --quiet nginx 2>/dev/null; then
    info "Nginx 运行中"
else
    warn "Nginx 未运行: systemctl status nginx"
fi

echo ""

# ==================== 2. 创建目录 ====================
info "创建目录..."
mkdir -p "$INSTALL_DIR" "$CONFIG_DIR" "$LOG_DIR" "$DATA_DIR"
mkdir -p "$INSTALL_DIR/data/agent-binaries"
echo "  安装目录: $INSTALL_DIR"
echo "  配置目录: $CONFIG_DIR"
echo "  日志目录: $LOG_DIR"
echo "  数据目录: $DATA_DIR"
echo ""

# ==================== 3. 部署后端 ====================
info "部署后端服务..."
if [ -f "$PKG_DIR/bin/opshub" ]; then
    cp "$PKG_DIR/bin/opshub" "$INSTALL_DIR/opshub"
    chmod +x "$INSTALL_DIR/opshub"
    info "后端已部署: $INSTALL_DIR/opshub"
elif [ -f "bin/opshub" ]; then
    cp bin/opshub "$INSTALL_DIR/opshub"
    chmod +x "$INSTALL_DIR/opshub"
    info "后端已部署: $INSTALL_DIR/opshub"
else
    warn "未找到 opshub 二进制，跳过（请先编译）"
fi
echo ""

# ==================== 4. 部署 Agent 二进制 ====================
info "部署 Agent 二进制..."
if [ -d "$PKG_DIR/data/agent-binaries" ]; then
    cp -r "$PKG_DIR/data/agent-binaries/"* "$INSTALL_DIR/data/agent-binaries/" 2>/dev/null || true
    chmod +x "$INSTALL_DIR/data/agent-binaries/"* 2>/dev/null || true
    info "Agent 二进制已部署"
elif [ -d "data/agent-binaries" ]; then
    cp -r data/agent-binaries/* "$INSTALL_DIR/data/agent-binaries/" 2>/dev/null || true
    chmod +x "$INSTALL_DIR/data/agent-binaries/"* 2>/dev/null || true
    info "Agent 二进制已部署"
fi
echo ""

# ==================== 5. 部署前端 ====================
info "部署前端..."
if [ -d "$PKG_DIR/web-dist" ]; then
    FRONTEND_SRC="$PKG_DIR/web-dist"
elif [ -d "web-dist" ]; then
    FRONTEND_SRC="web-dist"
elif [ -d "web/dist" ]; then
    FRONTEND_SRC="web/dist"
else
    FRONTEND_SRC=""
fi

if [ -n "$FRONTEND_SRC" ]; then
    for nginx_html_dir in /usr/local/nginx/html /usr/share/nginx/html; do
        if [ -d "$nginx_html_dir" ]; then
            rm -rf "${nginx_html_dir:?}"/*
            cp -r "$FRONTEND_SRC"/. "$nginx_html_dir/"
            info "前端已部署到: $nginx_html_dir"
            break
        fi
    done
else
    warn "未找到前端构建产物，跳过前端部署"
    warn "请先在 web/ 目录运行: npm run build"
fi
echo ""

# ==================== 6. 部署配置文件 ====================
info "部署配置文件..."
if [ -f "$PKG_DIR/config/config.yaml" ]; then
    cp "$PKG_DIR/config/config.yaml" "$CONFIG_DIR/config.yaml"
elif [ -f "config/config.yaml" ]; then
    cp config/config.yaml "$CONFIG_DIR/config.yaml"
else
    warn "未找到 config.yaml，使用默认配置"
    cat > "$CONFIG_DIR/config.yaml" << 'EOF'
server:
  mode: release
  timezone: Asia/Shanghai
  http_port: 9876
  rpc_port: 9090
  read_timeout: 60000
  write_timeout: 60000
  jwt_secret: "opshub-jwt-secret-change-in-production"
  external_url: ""
  frontend_url: ""
database:
  driver: mysql
  host: 127.0.0.1
  port: 3306
  database: opshub
  username: root
  password: "165423"
  max_idle_conns: 10
  max_open_conns: 100
  conn_max_lifetime: 3600
redis:
  host: 127.0.0.1
  port: 6379
  password: ""
  db: 0
  pool_size: 10
  min_idle_conn: 5
log:
  level: info
  filename: logs/app.log
  max_size: 100
  max_backups: 10
  max_age: 30
  compress: false
  console: true
EOF
fi
info "配置文件已部署: $CONFIG_DIR/config.yaml"
echo ""

# ==================== 7. 部署 GeoIP 数据库 ====================
info "部署 GeoIP 数据库..."
if [ -f "$PKG_DIR/data/GeoLite2-City.mmdb" ]; then
    mkdir -p "$INSTALL_DIR/data"
    cp "$PKG_DIR/data/GeoLite2-City.mmdb" "$INSTALL_DIR/data/"
    info "GeoIP 数据库已部署"
elif [ -f "data/GeoLite2-City.mmdb" ]; then
    mkdir -p "$INSTALL_DIR/data"
    cp data/GeoLite2-City.mmdb "$INSTALL_DIR/data/"
    info "GeoIP 数据库已部署"
else
    warn "GeoLite2-City.mmdb 不存在，IP 地理位置功能将不可用"
fi
echo ""

# ==================== 8. 初始化数据库 ====================
info "初始化 MySQL 数据库..."
DB_HOST="${OPS_DB_HOST:-127.0.0.1}"
DB_PORT="${OPS_DB_PORT:-3306}"
DB_USER="${OPS_DB_USER:-root}"
DB_PASS="${OPS_DB_PASS:-165423}"
DB_NAME="${OPS_DB_NAME:-opshub}"

# 检查 MySQL 连通性
if command -v mysql &>/dev/null; then
    if mysql -h"$DB_HOST" -P"$DB_PORT" -u"$DB_USER" -p"$DB_PASS" -e "USE $DB_NAME;" 2>/dev/null; then
        info "MySQL 连接成功，数据库 $DB_NAME 存在"
    else
        warn "MySQL 连接失败或数据库不存在，尝试创建..."
        mysql -h"$DB_HOST" -P"$DB_PORT" -u"$DB_USER" -p"$DB_PASS" -e "CREATE DATABASE IF NOT EXISTS $DB_NAME CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;" 2>/dev/null || true
        info "数据库 $DB_NAME 已创建（或已存在）"
    fi

    # 执行 migrations
    MIGRATIONS_DIR=""
    if [ -d "$PKG_DIR/migrations" ]; then
        MIGRATIONS_DIR="$PKG_DIR/migrations"
    elif [ -d "migrations" ]; then
        MIGRATIONS_DIR="migrations"
    fi

    if [ -n "$MIGRATIONS_DIR" ] && [ -f "$MIGRATIONS_DIR/init.sql" ]; then
        info "执行 init.sql..."
        mysql -h"$DB_HOST" -P"$DB_PORT" -u"$DB_USER" -p"$DB_PASS" "$DB_NAME" < "$MIGRATIONS_DIR/init.sql" 2>/dev/null
        info "init.sql 执行完成"
    else
        warn "未找到 migrations/init.sql，请手动执行数据库初始化"
    fi
else
    warn "mysql 命令未找到，跳过数据库初始化"
    warn "请手动执行: mysql -h$DB_HOST -P$DB_PORT -u$DB_USER -p$DB_PASS $DB_NAME < migrations/init.sql"
fi
echo ""

# ==================== 9. 配置 Nginx ====================
info "配置 Nginx..."
NGINX_CONF=""
if [ -f "$PKG_DIR/nginx.conf.native" ]; then
    NGINX_CONF="$PKG_DIR/nginx.conf.native"
elif [ -f "nginx.conf.native" ]; then
    NGINX_CONF="nginx.conf.native"
fi

if [ -n "$NGINX_CONF" ]; then
    # 找到 nginx.conf 主配置位置
    for conf_path in /usr/local/nginx/conf/nginx.conf /etc/nginx/nginx.conf; do
        if [ -f "$conf_path" ]; then
            # 备份原配置
            cp "$conf_path" "${conf_path}.bak.$(date +%Y%m%d%H%M%S)" 2>/dev/null || true
            # 在 http 块内引入我们的配置
            if ! grep -q "include.*opshub" "$conf_path" 2>/dev/null; then
                # 创建 site config
                site_conf="/usr/local/nginx/conf/conf.d/opshub.conf"
                [ -d "$(dirname "$site_conf")" ] || mkdir -p "$(dirname "$site_conf")"
                cp "$NGINX_CONF" "$site_conf"
                # 在主配置中引入
                if grep -q "include.*conf.d" "$conf_path" 2>/dev/null; then
                    info "Nginx 配置已更新（conf.d 已存在）"
                elif grep -q "include.*servers" "$conf_path" 2>/dev/null; then
                    sed -i 's|include.*servers;|include conf.d/*.conf;\n    #include servers/*;|' "$conf_path"
                    info "Nginx 主配置已更新"
                else
                    # 在 events 块后添加 include
                    sed -i '/^events/,/^}/!b; /^}/a include conf.d/*.conf;' "$conf_path"
                    info "Nginx 主配置已更新"
                fi
            fi
            break
        fi
    done
fi

# 验证 Nginx 配置
if command -v nginx &>/dev/null; then
    nginx -t 2>&1 | head -5
    info "Nginx 配置测试完成"
fi
echo ""

# ==================== 10. 创建 systemd 服务 ====================
info "创建 systemd 服务..."
cat > /etc/systemd/system/opshub.service << EOF
[Unit]
Description=OpsHub Backend Server
After=network.target mysqld.service redis.service
Wants=mysqld.service redis.service

[Service]
Type=simple
User=root
WorkingDirectory=$INSTALL_DIR
ExecStart=$INSTALL_DIR/opshub server --config $CONFIG_DIR/config.yaml
Restart=on-failure
RestartSec=10
LimitNOFILE=65535
Environment=LANG=zh_CN.UTF-8
Environment=TZ=Asia/Shanghai
StandardOutput=journal
StandardError=journal
SyslogIdentifier=opshub

[Install]
WantedBy=multi-user.target
EOF

cat > /etc/systemd/system/opshub-log-gateway.service << 'EOF'
[Unit]
Description=OpsHub Log Gateway
After=network.target redis.service
Wants=redis.service

[Service]
Type=simple
User=root
WorkingDirectory=/opt/opshub
ExecStart=/opt/opshub/log-gateway --config /etc/opshub/log-gateway.yaml
Restart=on-failure
RestartSec=5
LimitNOFILE=65535
Environment=TZ=Asia/Shanghai

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
info "systemd 服务已创建"
echo ""

# ==================== 11. 启动服务 ====================
info "启动服务..."

# 先确保 MySQL/Redis 运行
systemctl is-active --quiet mysqld 2>/dev/null || systemctl start mysqld 2>/dev/null || true
systemctl is-active --quiet mysql 2>/dev/null || systemctl start mysql 2>/dev/null || true
systemctl is-active --quiet redis 2>/dev/null || systemctl start redis 2>/dev/null || true
systemctl is-active --quiet nginx 2>/dev/null || systemctl start nginx 2>/dev/null || true

# 启动后端（如果二进制存在）
if [ -x "$INSTALL_DIR/opshub" ]; then
    systemctl enable opshub 2>/dev/null || true
    systemctl restart opshub 2>/dev/null || systemctl start opshub 2>/dev/null || true
    info "后端服务已启动"
fi

# 重启 Nginx 使配置生效
systemctl restart nginx 2>/dev/null || true
info "Nginx 已重启"
echo ""

# ==================== 完成 ====================
echo "=========================================="
echo "  部署完成！"
echo "=========================================="
echo ""
echo "服务状态检查:"
echo "  systemctl status opshub"
echo "  systemctl status nginx"
echo "  systemctl status redis"
echo ""
echo "日志查看:"
echo "  journalctl -u opshub -f"
echo "  tail -f $LOG_DIR/*.log"
echo ""
echo "访问地址:"
echo "  Web:    http://服务器IP"
echo "  API:    http://服务器IP:9876"
echo "  Swagger: http://服务器IP:9876/swagger/"
echo ""
echo "默认登录:"
echo "  用户名: admin"
echo "  密码:   123456"
echo ""
