#!/bin/bash
# OpsHub Linux ARM64 Deployment Script
set -e
INSTALL_DIR="/opt/opshub"
CONFIG_DIR="/etc/opshub"
LOG_DIR="/var/log/opshub"
DATA_DIR="/data/opshub"
echo "========================================"
echo "  OpsHub Deployment"
echo "========================================"
if [ "$EUID" -ne 0 ]; then echo "Please run with sudo"; exit 1; fi
echo "[1/6] Creating directories..."
mkdir -p "$INSTALL_DIR" "$CONFIG_DIR" "$LOG_DIR" "$DATA_DIR"
echo "[2/6] Deploying backend..."
[ -f "bin/opshub" ] && cp bin/opshub "$INSTALL_DIR/opshub" && chmod +x "$INSTALL_DIR/opshub"
[ -d "agent-binaries" ] && mkdir -p "$INSTALL_DIR/agent-binaries" && cp -r agent-binaries/* "$INSTALL_DIR/agent-binaries/" && chmod +x "$INSTALL_DIR/agent-binaries/"*
echo "[3/6] Deploying frontend..."
if [ -d "web-dist" ]; then
    for d in /usr/local/nginx/html /usr/share/nginx/html; do
        [ -d "$d" ] && rm -rf "$d"/* && cp -r web-dist/* "$d/" && echo "  [OK] Frontend deployed to $d" && break
    done
fi
echo "[4/6] Deploying config..."
[ -f "config/config.yaml" ] && cp config/config.yaml "$CONFIG_DIR/config.yaml" && echo "  [OK] config.yaml"
[ -f "config/config.yaml.example" ] && cp config/config.yaml.example "$CONFIG_DIR/config.yaml.example"
echo "[5/6] Deploying data..."
[ -f "data/GeoLite2-City.mmdb" ] && mkdir -p "$INSTALL_DIR/data" && cp data/GeoLite2-City.mmdb "$INSTALL_DIR/data/"
echo "[6/6] Creating systemd service..."
cat > /etc/systemd/system/opshub.service << 'SVCEOF'
[Unit]
Description=OpsHub Backend Server
After=network.target mysqld.service redis.service
[Service]
Type=simple
User=root
WorkingDirectory=WORKING_DIR
ExecStart=EXEC_START --config CONFIG_PATH
Restart=on-failure
RestartSec=10
LimitNOFILE=65535
Environment=LANG=zh_CN.UTF-8
Environment=TZ=Asia/Shanghai
[Install]
WantedBy=multi-user.target
SVCEOF
sed -i "s|WORKING_DIR|${INSTALL_DIR}|g" /etc/systemd/system/opshub.service
sed -i "s|EXEC_START|${INSTALL_DIR}/opshub|g" /etc/systemd/system/opshub.service
sed -i "s|CONFIG_PATH|${CONFIG_DIR}/config.yaml|g" /etc/systemd/system/opshub.service
systemctl daemon-reload
echo "========================================"
echo "  Deployment Complete!"
echo "========================================"
echo ""
echo "Next steps:"
echo "  1. Ensure MySQL/Redis/ClickHouse are running"
echo "  2. Initialize database: mysql -uroot -pPASSWORD opshub < migrations/init.sql"
echo "  3. Start service: systemctl start opshub && systemctl enable opshub"
echo "  4. Check status: systemctl status opshub"
echo "  5. View logs: journalctl -u opshub -f"
echo ""
echo "Access: http://SERVER-IP (frontend)  http://SERVER-IP:9876 (backend)"
echo "Default: admin / 123456"