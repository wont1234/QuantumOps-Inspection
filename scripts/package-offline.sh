#!/bin/bash
# OpsHub 离线打包脚本 (Linux/Mac)
# 用于将整个项目打包成可在无网络环境的 Linux 系统上部署的完整包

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
required_commands=("go" "node" "npm" "git")
for cmd in "${required_commands[@]}"; do
    if command -v "$cmd" &> /dev/null; then
        echo "  ✓ $cmd 已安装"
    else
        echo "  ✗ $cmd 未安装，请先安装"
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

# 3. 下载并缓存 Go 依赖
echo "[3/8] 下载并缓存 Go 依赖..."
export GOPROXY=https://goproxy.cn,direct
go mod download
cp go.mod go.sum "$FULL_PACKAGE_PATH"
echo "  ✓ Go 依赖缓存完成"
echo ""

# 4. 下载并缓存 npm 依赖
echo "[4/8] 下载并缓存 npm 依赖..."
cd web
npm config set registry https://registry.npmmirror.com
npm install
cp -r node_modules "$FULL_PACKAGE_PATH/web-node_modules"
cp package.json package-lock.json "$FULL_PACKAGE_PATH"
cd ..
echo "  ✓ npm 依赖缓存完成"
echo ""

# 5. 编译后端 (Linux 版本)
echo "[5/8] 编译后端服务 (Linux 版本)..."
mkdir -p "$FULL_PACKAGE_PATH/bin"
export GOOS=linux
export GOARCH=amd64
export CGO_ENABLED=0

echo "  正在编译 opshub-server..."
go build -ldflags "-X main.Version=${VERSION}" -o "$FULL_PACKAGE_PATH/bin/opshub-server" main.go

echo "  正在编译 Agent 二进制..."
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

[ -f docker-compose.yml ] && cp docker-compose.yml "$FULL_PACKAGE_PATH"
[ -f docker-compose.override.yml ] && cp docker-compose.override.yml "$FULL_PACKAGE_PATH"
[ -f nginx.conf ] && cp nginx.conf "$FULL_PACKAGE_PATH"
[ -f Makefile ] && cp Makefile "$FULL_PACKAGE_PATH"

mkdir -p "$FULL_PACKAGE_PATH/source"
cp -r cmd internal plugins pkg main.go "$FULL_PACKAGE_PATH/source" 2>/dev/null || true

[ -f README.md ] && cp README.md "$FULL_PACKAGE_PATH"
[ -f STARTUP_GUIDE.md ] && cp STARTUP_GUIDE.md "$FULL_PACKAGE_PATH"

echo "  ✓ 项目文件复制完成"
echo ""

# 8. 创建部署脚本
echo "[8/8] 创建部署脚本..."

cat > "$FULL_PACKAGE_PATH/deploy.sh" << 'EOF'
#!/bin/bash
# OpsHub 离线部署脚本
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

echo "========================================"
echo "  OpsHub 离线部署"
echo "========================================"
echo ""

# 检查是否是 root 用户
if [ "$EUID" -ne 0 ]; then 
    echo "请使用 root 权限运行此脚本"
    echo "使用: sudo $0"
    exit 1
fi

# 1. 检查 Docker
if ! command -v docker &> /dev/null; then
    echo "Docker 未安装，请先安装 Docker"
    echo "访问: https://docs.docker.com/engine/install/"
    exit 1
fi

if ! command -v docker-compose &> /dev/null && ! docker compose version &> /dev/null; then
    echo "Docker Compose 未安装，请先安装 Docker Compose"
    exit 1
fi

# 2. 加载 Docker 镜像
echo "[1/4] 加载 Docker 镜像..."
if [ -d "docker-images" ]; then
    for img in docker-images/*.tar; do
        if [ -f "$img" ]; then
            echo "  加载: $img"
            docker load -i "$img"
        fi
    done
    echo "  ✓ 镜像加载完成"
else
    echo "  ⚠ 未找到 docker-images 目录，将在线拉取镜像"
fi
echo ""

# 3. 创建必要的目录
echo "[2/4] 创建运行目录..."
mkdir -p logs data/terminal-recordings data/log-exports
chmod -R 755 data
echo "  ✓ 目录创建完成"
echo ""

# 4. 初始化配置
echo "[3/4] 配置初始化..."
if [ ! -f "config/config.yaml" ]; then
    cp config/config.yaml.example config/config.yaml
    echo "  ✓ 配置文件已创建"
else
    echo "  ✓ 配置文件已存在"
fi
echo ""

# 5. 启动服务
echo "[4/4] 启动服务..."
if command -v docker-compose &> /dev/null; then
    docker-compose up -d
else
    docker compose up -d
fi

echo ""
echo "========================================"
echo "  部署完成！"
echo "========================================"
echo ""
echo "访问地址："
echo "  前端: http://$(hostname -I | awk '{print $1}'):80"
echo "  后端: http://$(hostname -I | awk '{print $1}'):9876"
echo ""
echo "默认账号: admin / 123456"
echo ""
echo "查看日志: docker-compose logs -f"
echo "停止服务: docker-compose down"
echo ""
EOF

chmod +x "$FULL_PACKAGE_PATH/deploy.sh"

cat > "$FULL_PACKAGE_PATH/README_OFFLINE.txt" << 'EOF'
# OpsHub 离线包说明

这是离线包的目录结构说明

目录结构：
opshub-offline-xxx/
├── bin/                      # 编译好的二进制文件
│   └── opshub-server         # 后端服务 (Linux amd64)
├── config/                   # 配置文件
│   └── config.yaml           # 主配置文件
├── data/                     # 数据文件
│   ├── agent-binaries/       # Agent 二进制
│   └── GeoLite2-City.mmdb    # IP 地理位置数据库
├── migrations/               # 数据库迁移文件
├── source/                   # 源代码（可选）
├── web-dist/                 # 前端构建产物
├── docker-images/            # Docker 镜像（如果已导出）
├── docker-compose.yml        # Docker 编排文件
├── deploy.sh                 # Linux 部署脚本
└── README.md                 # 项目文档

快速开始（Docker Compose 方式）：
1. 将整个目录上传到 Linux 服务器
2. cd 到目录
3. chmod +x deploy.sh
4. sudo ./deploy.sh

或者手动部署：
查看 STARTUP_GUIDE.md 了解更多详情
EOF

cat > "$FULL_PACKAGE_PATH/export-images.sh" << 'EOF'
#!/bin/bash
# OpsHub Docker 镜像导出脚本
# 在有网络的环境中运行，导出所需的 Docker 镜像

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

IMAGE_DIR="docker-images"
mkdir -p "$IMAGE_DIR"

echo "========================================"
echo "  导出 OpsHub Docker 镜像"
echo "========================================"
echo ""

# 定义需要导出的镜像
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
    echo "正在拉取: $img"
    docker pull "$img"
    
    filename=$(echo "$img" | tr '/' '_' | tr ':' '_')
    echo "正在导出: $filename.tar"
    docker save -o "$IMAGE_DIR/$filename.tar" "$img"
    echo "  ✓ 完成"
    echo ""
done

echo "========================================"
echo "  镜像导出完成！"
echo "========================================"
echo "镜像保存在: $IMAGE_DIR/"
echo ""
EOF

chmod +x "$FULL_PACKAGE_PATH/export-images.sh"

echo "  ✓ 部署脚本创建完成"
echo ""

# 完成
echo "========================================"
echo "  打包完成！"
echo "========================================"
echo ""
echo "离线包位置: $FULL_PACKAGE_PATH"
echo ""
echo "下一步操作："
echo "  1. (可选) 运行 ./export-images.sh 导出 Docker 镜像"
echo "  2. 将 $PACKAGE_NAME 目录打包传输到 Linux 服务器"
echo "  3. 在 Linux 服务器上运行: chmod +x deploy.sh && sudo ./deploy.sh"
echo ""
echo "详细说明请查看: $FULL_PACKAGE_PATH/README_OFFLINE.txt"
echo ""
