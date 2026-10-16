# 📖 OpsHub 运维管理平台 - Linux ARM64 离线部署与日常更新手册

本手册专门为初学者编写，详细记录了如何将 OpsHub 运维管理平台从 Windows 开发环境打包、迁移数据，并成功部署到无网/内网 Linux ARM64 服务器的完整流程。

---

## 目录

- [一、准备工作与架构说明](#一准备工作与架构说明)
  - [1. 系统架构概览](#1-系统架构概览)
  - [2. 服务器环境要求（Linux 端）](#2-服务器环境要求linux-端)
- [二、Windows 端打包与数据导出（首次部署）](#二windows-端打包与数据导出首次部署)
  - [步骤 1：导出 Windows 中的 MySQL 历史数据](#步骤-1导出-windows-中的-mysql-历史数据)
  - [步骤 2：生成 ARM64 离线全量部署包](#步骤-2生成-arm64-离线全量部署包)
- [三、传输文件至 Linux 服务器](#三传输文件至-linux-服务器)
- [四、Linux ARM64 服务器端部署（首次安装）](#四linux-arm64-服务器端部署首次安装)
  - [步骤 1：解压部署文件](#步骤-1解压部署文件)
  - [步骤 2：运行应用一键部署脚本](#步骤-2运行应用一键部署脚本)
  - [步骤 3：建立全局软链接与导入数据库](#步骤-3建立全局软链接与导入数据库)
  - [步骤 4：配置 Nginx Web 服务器](#步骤-4配置-nginx-web-服务器)
  - [步骤 5：配置 Systemd 后台服务并启动](#步骤-5配置-systemd-后台服务并启动)
- [五、日常代码更新与版本升级（秒级增量更新）](#五日常代码更新与版本升级秒级增量更新)
  - [步骤 1：在 Windows 本地打增量包](#步骤-1在-windows-本地打增量包)
  - [步骤 2：上传并热替换服务器文件](#步骤-2上传并热替换服务器文件)
- [六、常用运维命令与问题排查](#六常用运维命令与问题排查)
  - [1. 访问系统](#1-访问系统)
  - [2. 常用管理命令](#2-常用管理命令)

---

## 一、准备工作与架构说明

### 1. 系统架构概览

```text
[ 用户浏览器 ]
    │ (HTTP / 80端口)
    ▼
[ Nginx Web 服务器 ] ──托管静态页面──> web-dist
    │ (反向代理 / 9876端口)
    ▼
[ OpsHub 后端服务 (opshub) ]
    │
    ├──> [ MySQL 数据库 (3306端口) ]
    └──> [ Redis 缓存服务 (6379端口) ]
```

### 2. 服务器环境要求（Linux 端）

- **操作系统**：Linux ARM64（如 UOS Server 20 ARM64、Kylin 银河麒麟 ARM64、Ubuntu ARM64 等）。
- **已安装基础服务**：
  - MySQL 8.0 或更高版本
  - Redis
  - Nginx

---

## 二、Windows 端打包与数据导出（首次部署）

> **注意**：请在您的 Windows 本地电脑 PowerShell 终端中执行本章节命令。

### 步骤 1：导出 Windows 中的 MySQL 历史数据

打开 PowerShell，切换到项目根目录执行：

```powershell
# 1. 进入项目目录
cd D:\QuantumOps-Inspection\QuantumOps-Inspection

# 2. 导出数据库（请将 165423 替换为您 Windows MySQL 的真实密码）
.\scripts\export-mysql-data.ps1 -User root -Password "165423" -Database opshub
```

* **结果**：成功后会在根目录下自动生成 `mysql-backup\` 文件夹（内含 `opshub-full.sql` 备份数据文件）。

### 步骤 2：生成 ARM64 离线全量部署包

```powershell
# 执行离线打包脚本
.\scripts\package-offline-arm64.ps1
```

* **结果**：成功后会在 `opshub-arm64-package\` 目录下生成形如 `opshub-arm64-1.0.0-20260805_212922\` 的文件夹。

---

## 三、传输文件至 Linux 服务器

在 Windows 上将以下两个文件夹用压缩软件（如 WinRAR 或 7-Zip）打成 ZIP 或 TAR 压缩包：

1. `opshub-arm64-package\opshub-arm64-1.0.0-xxxxxxxx_xxxxxx\`（程序包）
2. `mysql-backup\`（数据库备份包）

使用 U 盘、移动硬盘或跳板机/网闸工具，将这两个压缩包上传到 Linux 服务器的 `/opt` 目录下。

---

## 四、Linux ARM64 服务器端部署（首次安装）

> **注意**：本章节所有命令均在 Linux 服务器终端（以 `root` 权限）下执行。

### 步骤 1：解压部署文件

```bash
# 切换到 /opt 目录
cd /opt

# 解压文件（假设压缩包名为 mysql-backup.tar 和 opshub-arm64-package.tar）
tar -xvf mysql-backup.tar
tar -xvf opshub-arm64-package.tar
```

### 步骤 2：运行应用一键部署脚本

```bash
# 进入解压后的程序目录
cd /opt/opshub-arm64-package/opshub-arm64-1.0.0-*

# 赋予执行权限并运行部署
chmod +x deploy.sh
./deploy.sh
```

**脚本会自动完成**：
- 在 `/opt/opshub/bin/` 下安装后端二进制程序 `opshub`。
- 在 `/usr/share/nginx/html/` 或 `/usr/local/nginx/html/` 安装前端静态网页文件。
- 在 `/etc/opshub/config.yaml` 释放后端配置文件。

### 步骤 3：建立全局软链接与导入数据库

```bash
# 1. 自动建立 mysql 命令软链接（防止报 command not found）
MYSQL_PATH=$(find / -name mysql -type f 2>/dev/null | grep bin/mysql | head -n 1)
[ -n "$MYSQL_PATH" ] && ln -sf "$MYSQL_PATH" /usr/bin/mysql

# 2. 进入数据库备份目录
cd /opt/mysql-backup

# 3. 创建数据库 opshub（请将 165423 替换为 Linux 本地 MySQL 真实密码）
mysql -uroot -p165423 -e "CREATE DATABASE IF NOT EXISTS opshub DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"

# 4. 导入备份数据
mysql -uroot -p165423 opshub < opshub-full.sql
```

### 步骤 4：配置 Nginx Web 服务器

```bash
# 1. 建立 nginx 全局软链接
NGINX_PATH=$(find / -name nginx -type f 2>/dev/null | grep sbin/nginx | head -n 1)
[ -n "$NGINX_PATH" ] && ln -sf "$NGINX_PATH" /usr/bin/nginx

# 2. 建立 Nginx 子配置目录
mkdir -p /usr/local/nginx/conf/conf.d/

# 3. 写入 OpsHub Nginx 反向代理配置
cat > /usr/local/nginx/conf/conf.d/opshub.conf << 'EOF'
map $http_upgrade $connection_upgrade {
    default upgrade;
    '' close;
}

server {
    listen 80;
    server_name _;

    root /usr/share/nginx/html;
    index index.html;

    location /assets/ {
        expires 30d;
        add_header Cache-Control "public, immutable";
    }

    location /api/v1/logs/ {
        proxy_pass http://127.0.0.1:9880;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location = /api/v1/plugins/logcenter/internal/tail {
        proxy_pass http://127.0.0.1:9876;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Connection "";
        proxy_buffering off;
        proxy_cache off;
        gzip off;
    }

    # WebSocket 专用代理（Kubernetes Shell、监控实时推送、SSH终端、脚本执行）
    location ~* ^/api/v1/(plugins/kubernetes/shell|plugins/monitor/ws|plugins/script-store/scripts/.*/run/ws|asset/terminal|ws) {
        proxy_pass http://127.0.0.1:9876;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
    }

    location /api/ {
        proxy_pass http://127.0.0.1:9876;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
    }

    location /oauth2/ {
        proxy_pass http://127.0.0.1:9876;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location /swagger/ {
        proxy_pass http://127.0.0.1:9876;
        proxy_set_header Host $host;
    }

    location /health {
        proxy_pass http://127.0.0.1:9876;
        proxy_set_header Host $host;
    }

    location / {
        try_files $uri $uri/ /index.html;
    }
}
EOF

# 4. 确保主配置文件载入 conf.d
grep -q "include conf.d/\*\.conf;" /usr/local/nginx/conf/nginx.conf || sed -i '/http {/a \  include conf.d/*.conf;' /usr/local/nginx/conf/nginx.conf

# 5. 测试配置并重载 Nginx
nginx -t && nginx -s reload
```

### 步骤 5：配置 Systemd 后台服务并启动

```bash
# 1. 写入后台服务配置文件
cat > /etc/systemd/system/opshub.service << 'EOF'
[Unit]
Description=OpsHub Inspection Server Service
After=network.target mysql.service redis.service

[Service]
Type=simple
User=root
WorkingDirectory=/opt/opshub
ExecStart=/opt/opshub/bin/opshub server --config /etc/opshub/config.yaml
Restart=always
RestartSec=5s

[Install]
WantedBy=multi-user.target
EOF

# 2. 重载系统配置
systemctl daemon-reload

# 3. 启动 OpsHub 服务并设置开机自启
systemctl start opshub
systemctl enable opshub

# 4. 检查服务运行状态（应显示 active (running)）
systemctl status opshub
```

---

## 五、日常代码更新与版本升级（秒级增量更新）

首次部署成功后，以后如果修改了前端或后端代码，完全不需要重新打 1.5G 的全量包，按照以下步骤进行轻量增量升级（只有 30MB 左右）：

### 步骤 1：在 Windows 本地打增量包

在 Windows PowerShell 中运行：

```powershell
# 1. 若提示“未对文件进行数字签名”，可先临时解锁脚本执行策略（可选）
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass

# 2. 运行增量打包脚本（会自动完成后端交叉编译与前端 Vite 构建）
.\build-linux-arm64.ps1
```

* **结果**：在当前目录下生成 `build-arm64\` 目录（大小约 30 MB）。

### 步骤 2：上传并热替换服务器文件

将 `build-arm64\` 压缩成 ZIP 或 TAR（如 `build-arm64.zip`）上传到 Linux 服务器的 `/opt` 目录下，在 Linux 终端运行：

```bash
# 1. 进入 /opt 目录并解压
cd /opt
unzip -o build-arm64.zip

# 2. 停止后端服务
systemctl stop opshub

# 3. 覆盖二进制文件与前端静态网页（使用 \cp 绕过别名确认，避免卡住）
\cp -f build-arm64/bin/opshub /opt/opshub/bin/opshub
chmod +x /opt/opshub/bin/opshub
\cp -rf build-arm64/web-dist/* /usr/share/nginx/html/ 2>/dev/null || \cp -rf build-arm64/web-dist/* /usr/local/nginx/html/

# 4. 重新启动服务并刷新 Nginx
systemctl start opshub
nginx -s reload
```

* **完成**：整个过程仅需几秒钟即可完成软件迭代与上线。

---

## 六、常用运维命令与问题排查

### 1. 访问系统

- **URL**：`http://<服务器IP>:80`
- **默认账号**：`admin`
- **默认密码**：`123456`

### 2. 常用管理命令

```bash
# 查看后端服务状态
systemctl status opshub

# 查看后端实时运行日志
journalctl -u opshub -n 50 -f

# 重启后端服务
systemctl restart opshub

# 测试与重载 Nginx
nginx -t
nginx -s reload

# 修复前端文件查看权限（如遇白屏/404）
chmod -R 755 /usr/share/nginx/html/ 2>/dev/null || chmod -R 755 /usr/local/nginx/html/
```
