# OpsHub 离线打包脚本 (Windows PowerShell)
# 用于将整个项目打包成可在无网络环境的 Linux 系统上部署的完整包

param(
    [string]$OutputDir = "opshub-offline-package",
    [string]$Version = "1.0.0"
)

$ErrorActionPreference = "Stop"

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectRoot = Split-Path -Parent $ScriptDir
$PackageDir = Join-Path $ProjectRoot $OutputDir
$Timestamp = Get-Date -Format "yyyyMMdd_HHmmss"
$PackageName = "opshub-offline-${Version}-${Timestamp}"
$FullPackagePath = Join-Path $PackageDir $PackageName

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  OpsHub 离线打包工具" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

# 1. 检查必需软件
Write-Host "[1/8] 检查必需软件..." -ForegroundColor Yellow

$RequiredCommands = @("go", "node", "npm", "git", "docker")
foreach ($cmd in $RequiredCommands) {
    try {
        Get-Command $cmd -ErrorAction Stop | Out-Null
        Write-Host "  ✓ $cmd 已安装" -ForegroundColor Green
    }
    catch {
        Write-Host "  ✗ $cmd 未安装，请先安装" -ForegroundColor Red
        exit 1
    }
}

Write-Host ""

# 2. 创建打包目录
Write-Host "[2/8] 创建打包目录..." -ForegroundColor Yellow
if (Test-Path $FullPackagePath) {
    Remove-Item -Path $FullPackagePath -Recurse -Force
}
New-Item -Path $FullPackagePath -ItemType Directory -Force | Out-Null
Write-Host "  ✓ 目录创建完成: $FullPackagePath" -ForegroundColor Green
Write-Host ""

# 3. 下载并缓存 Go 依赖
Write-Host "[3/8] 下载并缓存 Go 依赖..." -ForegroundColor Yellow
$GoModulesDir = Join-Path $FullPackagePath "go-modules"
New-Item -Path $GoModulesDir -ItemType Directory -Force | Out-Null

Push-Location $ProjectRoot
$env:GOPROXY = "https://goproxy.cn,direct"
$env:GOMODCACHE = $GoModulesDir

Write-Host "  正在下载 Go 依赖..."
go mod download
if ($LASTEXITCODE -ne 0) {
    Write-Host "  ✗ Go 依赖下载失败" -ForegroundColor Red
    exit 1
}
Write-Host "  ✓ Go 依赖缓存完成" -ForegroundColor Green

# 复制 go.mod 和 go.sum
Copy-Item -Path (Join-Path $ProjectRoot "go.mod") -Destination $FullPackagePath
Copy-Item -Path (Join-Path $ProjectRoot "go.sum") -Destination $FullPackagePath
Pop-Location
Write-Host ""

# 4. 下载并缓存 npm 依赖
Write-Host "[4/8] 下载并缓存 npm 依赖..." -ForegroundColor Yellow
$NodeModulesCacheDir = Join-Path $FullPackagePath "node_modules-cache"
New-Item -Path $NodeModulesCacheDir -ItemType Directory -Force | Out-Null

Push-Location (Join-Path $ProjectRoot "web")
npm config set registry https://registry.npmmirror.com

# 安装依赖并保存到缓存目录
Write-Host "  正在下载 npm 依赖..."
npm install
if ($LASTEXITCODE -ne 0) {
    Write-Host "  ✗ npm 依赖安装失败" -ForegroundColor Red
    exit 1
}

# 复制 node_modules 和 package 文件
Copy-Item -Path "node_modules" -Destination (Join-Path $FullPackagePath "web-node_modules") -Recurse -Force
Copy-Item -Path "package.json" -Destination $FullPackagePath
Copy-Item -Path "package-lock.json" -Destination $FullPackagePath
Write-Host "  ✓ npm 依赖缓存完成" -ForegroundColor Green
Pop-Location
Write-Host ""

# 5. 编译后端 (Linux 版本)
Write-Host "[5/8] 编译后端服务 (Linux 版本)..." -ForegroundColor Yellow
$BinDir = Join-Path $FullPackagePath "bin"
New-Item -Path $BinDir -ItemType Directory -Force | Out-Null

Push-Location $ProjectRoot
$env:GOOS = "linux"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

Write-Host "  正在编译 opshub-server..."
go build -ldflags "-X main.Version=${Version}" -o (Join-Path $BinDir "opshub-server") main.go
if ($LASTEXITCODE -ne 0) {
    Write-Host "  ✗ 后端编译失败" -ForegroundColor Red
    exit 1
}

# 编译 Agent 二进制
Write-Host "  正在编译 Agent 二进制..."
$AgentBinDir = Join-Path $FullPackagePath "data\agent-binaries"
New-Item -Path $AgentBinDir -ItemType Directory -Force | Out-Null

$env:GOOS = "linux"
$env:GOARCH = "amd64"
go build -ldflags "-X main.version=0.3.0" -o (Join-Path $AgentBinDir "opshub-agent-linux-amd64") ./cmd/opshub-agent

$env:GOARCH = "arm64"
go build -ldflags "-X main.version=0.3.0" -o (Join-Path $AgentBinDir "opshub-agent-linux-arm64") ./cmd/opshub-agent

Write-Host "  ✓ 后端编译完成" -ForegroundColor Green
Pop-Location
Write-Host ""

# 6. 构建前端
Write-Host "[6/8] 构建前端..." -ForegroundColor Yellow
$FrontendDistDir = Join-Path $FullPackagePath "web-dist"
New-Item -Path $FrontendDistDir -ItemType Directory -Force | Out-Null

Push-Location (Join-Path $ProjectRoot "web")
npm run build
if ($LASTEXITCODE -ne 0) {
    Write-Host "  ✗ 前端构建失败" -ForegroundColor Red
    exit 1
}
Copy-Item -Path "dist/*" -Destination $FrontendDistDir -Recurse -Force
Write-Host "  ✓ 前端构建完成" -ForegroundColor Green
Pop-Location
Write-Host ""

# 7. 复制项目文件
Write-Host "[7/8] 复制项目文件..." -ForegroundColor Yellow

# 配置文件
$ConfigDir = Join-Path $FullPackagePath "config"
New-Item -Path $ConfigDir -ItemType Directory -Force | Out-Null
Copy-Item -Path (Join-Path $ProjectRoot "config" "config.yaml.example") -Destination (Join-Path $ConfigDir "config.yaml")

# 数据库迁移文件
$MigrationsDir = Join-Path $FullPackagePath "migrations"
New-Item -Path $MigrationsDir -ItemType Directory -Force | Out-Null
Copy-Item -Path (Join-Path $ProjectRoot "migrations" "*.sql") -Destination $MigrationsDir -Force
Copy-Item -Path (Join-Path $ProjectRoot "migrations" "init.sh") -Destination $MigrationsDir -Force -ErrorAction SilentlyContinue

# 数据文件
$DataDir = Join-Path $FullPackagePath "data"
New-Item -Path $DataDir -ItemType Directory -Force | Out-Null
if (Test-Path (Join-Path $ProjectRoot "data" "GeoLite2-City.mmdb")) {
    Copy-Item -Path (Join-Path $ProjectRoot "data" "GeoLite2-City.mmdb") -Destination $DataDir -Force
}

# Docker 和部署文件
Copy-Item -Path (Join-Path $ProjectRoot "docker-compose.yml") -Destination $FullPackagePath
Copy-Item -Path (Join-Path $ProjectRoot "docker-compose.override.yml") -Destination $FullPackagePath -ErrorAction SilentlyContinue
Copy-Item -Path (Join-Path $ProjectRoot "nginx.conf") -Destination $FullPackagePath -ErrorAction SilentlyContinue
Copy-Item -Path (Join-Path $ProjectRoot "Makefile") -Destination $FullPackagePath -Force

# 源代码（精简版）
$SourceDir = Join-Path $FullPackagePath "source"
New-Item -Path $SourceDir -ItemType Directory -Force | Out-Null
Copy-Item -Path (Join-Path $ProjectRoot "cmd") -Destination $SourceDir -Recurse -Force
Copy-Item -Path (Join-Path $ProjectRoot "internal") -Destination $SourceDir -Recurse -Force
Copy-Item -Path (Join-Path $ProjectRoot "plugins") -Destination $SourceDir -Recurse -Force
Copy-Item -Path (Join-Path $ProjectRoot "pkg") -Destination $SourceDir -Recurse -Force
Copy-Item -Path (Join-Path $ProjectRoot "main.go") -Destination $SourceDir -Force

# 文档
Copy-Item -Path (Join-Path $ProjectRoot "README.md") -Destination $FullPackagePath
Copy-Item -Path (Join-Path $ProjectRoot "STARTUP_GUIDE.md") -Destination $FullPackagePath -Force

Write-Host "  ✓ 项目文件复制完成" -ForegroundColor Green
Write-Host ""

# 8. 创建部署脚本
Write-Host "[8/8] 创建部署脚本..." -ForegroundColor Yellow

# Linux 部署脚本
$DeployScript = @'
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
'@
$DeployScript | Out-File -FilePath (Join-Path $FullPackagePath "deploy.sh") -Encoding utf8

# Windows 辅助脚本
$WindowsHelperScript = @'
# OpsHub 离线打包说明
# 这是离线包的目录结构说明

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
├── go-modules/               # Go 依赖缓存
├── node_modules-cache/       # npm 依赖缓存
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
'@
$WindowsHelperScript | Out-File -FilePath (Join-Path $FullPackagePath "README_OFFLINE.txt") -Encoding utf8

# 创建镜像导出脚本
$ExportImagesScript = @'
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
'@
$ExportImagesScript | Out-File -FilePath (Join-Path $FullPackagePath "export-images.sh") -Encoding utf8

# 给脚本添加执行权限标记
Write-Host "  ✓ 部署脚本创建完成" -ForegroundColor Green
Write-Host ""

# 9. 完成，创建压缩包（可选）
Write-Host "========================================" -ForegroundColor Green
Write-Host "  打包完成！" -ForegroundColor Green
Write-Host "========================================" -ForegroundColor Green
Write-Host ""
Write-Host "离线包位置: $FullPackagePath" -ForegroundColor Cyan
Write-Host ""
Write-Host "下一步操作：" -ForegroundColor Yellow
Write-Host "  1. (可选) 运行 .\export-images.ps1 导出 Docker 镜像"
Write-Host "  2. 将 $PackageName 目录打包传输到 Linux 服务器"
Write-Host "  3. 在 Linux 服务器上运行: chmod +x deploy.sh && sudo ./deploy.sh"
Write-Host ""
Write-Host "详细说明请查看: $FullPackagePath\README_OFFLINE.txt"
Write-Host ""

# 创建镜像导出脚本 (Windows PowerShell 版本)
$ExportImagesScriptPS1 = @'
# OpsHub Docker 镜像导出脚本 (Windows PowerShell)
# 在有网络的环境中运行，导出所需的 Docker 镜像

$ErrorActionPreference = "Stop"

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ImageDir = Join-Path $ScriptDir "docker-images"

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  导出 OpsHub Docker 镜像" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

New-Item -Path $ImageDir -ItemType Directory -Force | Out-Null

$Images = @(
    "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/mysql:8.0.44",
    "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/redis:7-alpine",
    "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/clickhouse/clickhouse-server:26.1",
    "docker.1ms.run/dyclouds/opshub-api:v0.0.8",
    "docker.1ms.run/dyclouds/opshub-web:v0.0.8",
    "docker.1ms.run/dyclouds/opshub-log-gateway:v0.0.8",
    "docker.1ms.run/dyclouds/opshub-log-writer:v0.0.8"
)

foreach ($img in $Images) {
    Write-Host "正在拉取: $img" -ForegroundColor Yellow
    docker pull $img
    if ($LASTEXITCODE -ne 0) {
        Write-Host "  拉取失败: $img" -ForegroundColor Red
        continue
    }
    
    $filename = $img.Replace('/', '_').Replace(':', '_') + ".tar"
    $filepath = Join-Path $ImageDir $filename
    
    Write-Host "正在导出: $filename" -ForegroundColor Yellow
    docker save -o $filepath $img
    if ($LASTEXITCODE -eq 0) {
        Write-Host "  ✓ 完成" -ForegroundColor Green
    } else {
        Write-Host "  ✗ 导出失败" -ForegroundColor Red
    }
    Write-Host ""
}

Write-Host "========================================" -ForegroundColor Green
Write-Host "  镜像导出完成！" -ForegroundColor Green
Write-Host "========================================" -ForegroundColor Green
Write-Host "镜像保存在: $ImageDir\" -ForegroundColor Cyan
'@
$ExportImagesScriptPS1 | Out-File -FilePath (Join-Path $FullPackagePath "export-images.ps1") -Encoding utf8

Write-Host "已创建 Docker 镜像导出脚本" -ForegroundColor Cyan
