# OpsHub 离线部署完整指南

本指南将介绍如何将 OpsHub 项目打包成完整的离线部署包，并在无外网的 Linux 环境中部署运行。

---

## 目录

1. [概述](#概述)
2. [环境准备](#环境准备)
3. [离线打包步骤（在有网环境）](#离线打包步骤在有网环境)
4. [离线部署步骤（在无网环境）](#离线部署步骤在无网环境)
5. [部署方案选择](#部署方案选择)
6. [常见问题](#常见问题)

---

## 概述

本方案支持两种部署方式：

| 方案 | 适用场景 | 复杂度 |
|:-----|:---------|:-------|
| **Docker Compose** | 快速部署、包含完整环境（数据库等） | 简单 |
| **二进制部署** | 需要深度定制、已有数据库环境 | 中等 |

---

## 环境准备

### 打包环境（有网）

| 软件 | 版本要求 |
|:-----|:---------|
| Go | 1.21+ |
| Node.js | 18+ |
| npm / pnpm | 最新版 |
| Docker | 20.10+ (可选) |
| Docker Compose | 2.0+ (可选) |
| Git | 2.0+ |

### 目标环境（无网 Linux）

| 软件 | 版本要求 |
|:-----|:---------|
| 操作系统 | Linux (Ubuntu 20.04+, CentOS 7+, etc.) |
| Docker (方案A) | 20.10+ |
| Docker Compose (方案A) | 2.0+ |
| Go (方案B) | 1.21+ (仅编译时需要) |
| Node.js (方案B) | 18+ (仅构建时需要) |
| MySQL | 8.0+ (方案B需要) |
| Redis | 6.0+ (方案B需要) |

---

## 离线打包步骤（在有网环境）

### 方式一：使用自动打包脚本（推荐，Windows）

我们提供了自动化打包脚本，可以一键完成所有打包工作。

```powershell
# 在项目根目录运行
cd opshub
.\scripts\package-offline.ps1
```

脚本会自动完成以下工作：
1. ✅ 下载并缓存所有 Go 依赖
2. ✅ 下载并缓存所有 npm 依赖
3. ✅ 编译 Linux 版本的后端程序
4. ✅ 构建前端静态文件
5. ✅ 收集配置文件、数据库脚本等
6. ✅ 创建部署脚本

完成后会生成一个 `opshub-offline-package/opshub-offline-x.x.x-xxxxxxxx_xxxxxx` 目录。

### 方式二：使用自动打包脚本（Linux/Mac）

如果您在 Linux/Mac 环境打包，可以使用以下脚本：

```bash
cd opshub
# 创建 package-offline.sh（内容见附录 A）
chmod +x package-offline.sh
./package-offline.sh
```

### 方式三：手动打包

如果您想手动控制打包过程，请按以下步骤操作。

#### 步骤 1: 准备项目

```bash
# 克隆或进入项目目录
cd opshub

# 确保没有未提交的更改
git status
```

#### 步骤 2: 下载 Go 依赖

```bash
# 设置 Go 代理（国内推荐）
export GOPROXY=https://goproxy.cn,direct

# 下载依赖
go mod download
go mod verify

# （可选）将依赖保存到 vendor 目录
go mod vendor
```

#### 步骤 3: 下载 npm 依赖

```bash
cd web

# 设置 npm 镜像（国内推荐）
npm config set registry https://registry.npmmirror.com

# 安装依赖
npm install
```

#### 步骤 4: 编译后端（Linux 版本）

```bash
cd ..  # 回到项目根目录

# 设置编译目标为 Linux
export GOOS=linux
export GOARCH=amd64
export CGO_ENABLED=0

# 编译主程序
go build -ldflags "-X main.Version=1.0.0" -o opshub-server main.go

# 编译 Agent
mkdir -p data/agent-binaries
GOOS=linux GOARCH=amd64 go build -ldflags "-X main.version=0.3.0" -o data/agent-binaries/opshub-agent-linux-amd64 ./cmd/opshub-agent
GOOS=linux GOARCH=arm64 go build -ldflags "-X main.version=0.3.0" -o data/agent-binaries/opshub-agent-linux-arm64 ./cmd/opshub-agent
```

#### 步骤 5: 构建前端

```bash
cd web
npm run build

# 构建产物在 dist/ 目录
```

#### 步骤 6: 导出 Docker 镜像（可选，用于 Docker Compose 部署）

```bash
cd ..

# 创建镜像目录
mkdir -p docker-images

# 拉取并导出所需的镜像
IMAGES=(
    "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/mysql:8.0.44"
    "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/redis:7-alpine"
    "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/clickhouse/clickhouse-server:26.1"
    "docker.1ms.run/dyclouds/opshub-api:v0.0.8"
    "docker.1ms.run/dyclouds/opshub-web:v0.0.8"
    "docker.1ms.run/dyclouds/opshub-log-gateway:v0.0.8"
    "docker.1ms.run/dyclouds/opshub-log-writer:v0.0.8"
)

for img in "${IMAGES[@]}"; do
    docker pull "$img"
    filename=$(echo "$img" | tr '/' '_' | tr ':' '_')
    docker save -o "docker-images/${filename}.tar" "$img"
done
```

#### 步骤 7: 收集文件并打包

```bash
# 创建打包目录
mkdir -p opshub-offline-bundle

# 复制文件
cp -r opshub-server opshub-offline-bundle/bin/
cp -r web/dist opshub-offline-bundle/web-dist/
cp -r data/agent-binaries opshub-offline-bundle/data/
cp config/config.yaml.example opshub-offline-bundle/config/config.yaml
cp -r migrations opshub-offline-bundle/
cp docker-compose.yml opshub-offline-bundle/
cp nginx.conf opshub-offline-bundle/

# 复制 Go 模块缓存（可选，用于离线编译）
cp -r $GOPATH/pkg/mod opshub-offline-bundle/go-modules 2>/dev/null || true

# 复制 node_modules（可选）
cp -r web/node_modules opshub-offline-bundle/node_modules 2>/dev/null || true

# 复制 Docker 镜像（如果已导出）
cp -r docker-images opshub-offline-bundle/ 2>/dev/null || true

# 创建最终压缩包
tar -zcvf opshub-offline-bundle.tar.gz opshub-offline-bundle/
```

---

## 离线部署步骤（在无网环境）

### 第一步：传输离线包

将打包好的文件传输到目标 Linux 服务器：

```bash
# 使用 scp 传输（示例）
scp opshub-offline-bundle.tar.gz user@target-server:/opt/

# 或者使用 U 盘等其他方式
```

### 第二步：在目标服务器上解压

```bash
cd /opt
tar -zxvf opshub-offline-bundle.tar.gz
cd opshub-offline-bundle
```

---

### 方案 A：Docker Compose 部署（推荐）

这是最简单的部署方式，所有组件（包括数据库）都在容器中运行。

#### 步骤 A1: 加载 Docker 镜像

```bash
cd opshub-offline-bundle

if [ -d "docker-images" ]; then
    for img in docker-images/*.tar; do
        if [ -f "$img" ]; then
            echo "Loading $img..."
            docker load -i "$img"
        fi
    done
fi
```

#### 步骤 A2: 配置（可选）

编辑配置文件：
```bash
# 如果需要修改配置
vi docker-compose.yml

# 或者修改环境变量
```

#### 步骤 A3: 启动服务

```bash
# 使用 docker-compose（旧版本）
docker-compose up -d

# 或者使用 docker compose（新版本）
docker compose up -d
```

#### 步骤 A4: 验证部署

```bash
# 查看服务状态
docker-compose ps

# 查看日志
docker-compose logs -f

# 查看特定服务日志
docker-compose logs -f backend
```

#### 步骤 A5: 访问系统

- 前端地址：http://服务器IP:80
- 后端API：http://服务器IP:9876
- 默认账号：admin / 123456

---

### 方案 B：二进制部署（自定义环境）

如果您已有 MySQL、Redis 等环境，或者需要更精细的控制，选择此方案。

#### 步骤 B1: 准备运行环境

确保已安装并启动：
- MySQL 8.0+
- Redis 6.0+
- Nginx（可选，用于前端）

#### 步骤 B2: 初始化数据库

```bash
# 创建数据库
mysql -u root -p
```

```sql
CREATE DATABASE opshub CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
EXIT;
```

```bash
# 导入初始数据
mysql -u root -p opshub < migrations/init.sql
```

#### 步骤 B3: 配置应用

```bash
cd opshub-offline-bundle

# 编辑配置文件
vi config/config.yaml
```

修改数据库和 Redis 连接信息：

```yaml
server:
  port: 9876
  mode: release

database:
  host: localhost
  port: 3306
  user: opshub
  password: your_password
  dbname: opshub

redis:
  host: localhost
  port: 6379
  password: ""
  db: 0
```

#### 步骤 B4: 部署前端

**方式 1：使用 Nginx 部署**

```bash
# 安装 Nginx（如未安装）
apt install nginx  # Ubuntu/Debian
# 或
yum install nginx  # CentOS/RHEL

# 复制前端文件
cp -r web-dist/* /usr/share/nginx/html/

# 配置 Nginx
cat > /etc/nginx/conf.d/opshub.conf << 'EOF'
server {
    listen 80;
    server_name _;
    root /usr/share/nginx/html;
    index index.html;

    location / {
        try_files $uri $uri/ /index.html;
    }

    # WebSocket 专用代理（Kubernetes Shell、实时监控推送、SSH终端、脚本执行）
    location ~* ^/api/v1/(plugins/kubernetes/shell|plugins/monitor/ws|plugins/script-store/scripts/.*/run/ws|asset/terminal|ws) {
        proxy_pass http://localhost:9876;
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
        proxy_pass http://localhost:9876;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_connect_timeout 60s;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
    }
}
EOF

# 重启 Nginx
nginx -t
nginx -s reload
```

**方式 2：使用 Vite 预览（仅开发环境）**

```bash
cd web-dist
# 需要先在有网环境安装 serve 等工具
# 此处略
```

#### 步骤 B5: 启动后端

```bash
cd opshub-offline-bundle

# 创建必要的目录
mkdir -p logs data/terminal-recordings data/log-exports

# 设置执行权限
chmod +x bin/opshub-server
chmod +x data/agent-binaries/*

# 启动服务
./bin/opshub-server server --config config/config.yaml
```

#### 步骤 B6: 设置系统服务（可选，推荐）

创建 systemd 服务文件：

```bash
cat > /etc/systemd/system/opshub.service << 'EOF'
[Unit]
Description=OpsHub Server
After=network.target mysql.service redis.service

[Service]
Type=simple
User=opshub
WorkingDirectory=/opt/opshub-offline-bundle
ExecStart=/opt/opshub-offline-bundle/bin/opshub-server server --config config/config.yaml
Restart=always
RestartSec=10
StandardOutput=append:/opt/opshub-offline-bundle/logs/server.log
StandardError=append:/opt/opshub-offline-bundle/logs/server-error.log

[Install]
WantedBy=multi-user.target
EOF

# 创建用户
useradd -r -s /sbin/nologin opshub

# 设置权限
chown -R opshub:opshub /opt/opshub-offline-bundle

# 启动服务
systemctl daemon-reload
systemctl enable opshub
systemctl start opshub

# 查看状态
systemctl status opshub
```

---

## 部署方案选择

| 对比项 | Docker Compose | 二进制部署 |
|:-------|:---------------|:-----------|
| 复杂度 | 简单 | 中等 |
| 资源占用 | 较高 | 较低 |
| 环境要求 | 需要 Docker | 需要 Go/Node.js（可选）+ 数据库 |
| 维护难度 | 简单 | 需要自行管理数据库等 |
| 适用场景 | 快速部署、测试环境 | 生产环境、已有基础设施 |
| 隔离性 | 高（容器隔离） | 中（进程隔离） |

---

## 常见问题

### Q1: Docker 没有网络怎么办？

A: 确保您在打包环境已经导出了所有需要的 Docker 镜像，并在部署时使用 `docker load` 加载。

### Q2: 如何离线安装 Docker 本身？

A: Docker 也需要离线安装包，需要在有网环境下载并传输：

```bash
# 在有网环境下载 Docker 离线安装包
# Ubuntu/Debian
apt-get download docker-ce docker-ce-cli containerd.io

# CentOS/RHEL
yumdownloader --resolve docker-ce docker-ce-cli containerd.io
```

### Q3: 如何修改端口配置？

**Docker Compose 方式：**
```bash
# 编辑 docker-compose.yml
vi docker-compose.yml
# 修改 ports 映射
docker-compose up -d
```

**二进制方式：**
```bash
# 编辑 config.yaml 修改 server.port
# 编辑 Nginx 配置修改监听端口
```

### Q4: 数据持久化如何保证？

**Docker Compose：**
- 使用 volumes（已在 docker-compose.yml 中配置）

**二进制部署：**
- MySQL 数据正常持久化
- 定期备份 data/ 目录

### Q5: 如何升级到新版本？

1. 在有网环境打包新版本
2. 传输到目标服务器
3. 备份数据
4. 停止旧版本
5. 部署新版本
6. 检查并运行数据库迁移脚本

---

## 附录 A: Linux/Mac 打包脚本

```bash
#!/bin/bash
# OpsHub 离线打包脚本 (Linux/Mac)

set -e

VERSION="1.0.0"
OUTPUT_DIR="opshub-offline-package"
TIMESTAMP=$(date +"%Y%m%d_%H%M%S")
PACKAGE_NAME="opshub-offline-${VERSION}-${TIMESTAMP}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
cd "$PROJECT_ROOT"

FULL_PACKAGE_PATH="$OUTPUT_DIR/$PACKAGE_NAME"

echo "========================================"
echo "  OpsHub 离线打包工具"
echo "========================================"
echo ""

# 1. 检查必需软件
echo "[1/8] 检查必需软件..."
for cmd in go node npm git; do
    if command -v "$cmd" &> /dev/null; then
        echo "  ✓ $cmd 已安装"
    else
        echo "  ✗ $cmd 未安装"
        exit 1
    fi
done
echo ""

# 2. 创建打包目录
echo "[2/8] 创建打包目录..."
rm -rf "$FULL_PACKAGE_PATH"
mkdir -p "$FULL_PACKAGE_PATH"
echo "  ✓ 目录创建完成: $FULL_PACKAGE_PATH"
echo ""

# 3. 下载 Go 依赖
echo "[3/8] 下载 Go 依赖..."
export GOPROXY=https://goproxy.cn,direct
go mod download
cp go.mod go.sum "$FULL_PACKAGE_PATH"
echo "  ✓ Go 依赖缓存完成"
echo ""

# 4. 下载 npm 依赖
echo "[4/8] 下载 npm 依赖..."
cd web
npm config set registry https://registry.npmmirror.com
npm install
cp -r node_modules "$FULL_PACKAGE_PATH/web-node_modules"
cp package.json package-lock.json "$FULL_PACKAGE_PATH"
cd ..
echo "  ✓ npm 依赖缓存完成"
echo ""

# 5. 编译后端
echo "[5/8] 编译后端 (Linux)..."
mkdir -p "$FULL_PACKAGE_PATH/bin"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-X main.Version=${VERSION}" -o "$FULL_PACKAGE_PATH/bin/opshub-server" main.go

mkdir -p "$FULL_PACKAGE_PATH/data/agent-binaries"
GOOS=linux GOARCH=amd64 go build -ldflags "-X main.version=0.3.0" -o "$FULL_PACKAGE_PATH/data/agent-binaries/opshub-agent-linux-amd64" ./cmd/opshub-agent
GOOS=linux GOARCH=arm64 go build -ldflags "-X main.version=0.3.0" -o "$FULL_PACKAGE_PATH/data/agent-binaries/opshub-agent-linux-arm64" ./cmd/opshub-agent
echo "  ✓ 后端编译完成"
echo ""

# 6. 构建前端
echo "[6/8] 构建前端..."
cd web
npm run build
mkdir -p "$FULL_PACKAGE_PATH/web-dist"
cp -r dist/* "$FULL_PACKAGE_PATH/web-dist"
cd ..
echo "  ✓ 前端构建完成"
echo ""

# 7. 复制项目文件
echo "[7/8] 复制项目文件..."
mkdir -p "$FULL_PACKAGE_PATH/config"
cp config/config.yaml.example "$FULL_PACKAGE_PATH/config/config.yaml"

mkdir -p "$FULL_PACKAGE_PATH/migrations"
cp migrations/*.sql "$FULL_PACKAGE_PATH/migrations"
[ -f migrations/init.sh ] && cp migrations/init.sh "$FULL_PACKAGE_PATH/migrations"

mkdir -p "$FULL_PACKAGE_PATH/data"
[ -f data/GeoLite2-City.mmdb ] && cp data/GeoLite2-City.mmdb "$FULL_PACKAGE_PATH/data"

cp docker-compose.yml docker-compose.override.yml nginx.conf Makefile "$FULL_PACKAGE_PATH" 2>/dev/null || true
cp README.md STARTUP_GUIDE.md "$FULL_PACKAGE_PATH" 2>/dev/null || true
echo "  ✓ 项目文件复制完成"
echo ""

# 8. 创建部署脚本
echo "[8/8] 创建部署脚本..."
cat > "$FULL_PACKAGE_PATH/deploy.sh" << 'EOF'
#!/bin/bash
set -e
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"
echo "部署脚本内容同前..."
EOF
chmod +x "$FULL_PACKAGE_PATH/deploy.sh"
echo "  ✓ 部署脚本创建完成"
echo ""

echo "========================================"
echo "  打包完成！"
echo "========================================"
echo "离线包位置: $FULL_PACKAGE_PATH"
echo ""
```

---

## 技术支持

如有问题，请参考：
- 项目 README.md
- STARTUP_GUIDE.md
- Docker 文档：https://docs.docker.com/
