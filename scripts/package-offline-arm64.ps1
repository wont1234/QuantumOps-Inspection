# OpsHub 离线打包脚本 (Windows PowerShell - ARM64 目标)
param(
    [string]$OutputDir = "opshub-arm64-package",
    [string]$Version = "1.0.0"
)

$ErrorActionPreference = "Stop"

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectRoot = Split-Path -Parent $ScriptDir
$PackageDir = Join-Path $ProjectRoot $OutputDir
$Timestamp = Get-Date -Format "yyyyMMdd_HHmmss"
$PackageName = "opshub-arm64-${Version}-${Timestamp}"
$FullPackagePath = Join-Path $PackageDir $PackageName

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  OpsHub Offline Packaging (Linux ARM64)" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

# 1. 检查必需软件
Write-Host "[1/8] Checking required tools..." -ForegroundColor Yellow

$RequiredCommands = @("go", "node", "npm")
foreach ($cmd in $RequiredCommands) {
    try {
        Get-Command $cmd -ErrorAction Stop | Out-Null
        Write-Host "  [OK] $cmd installed" -ForegroundColor Green
    }
    catch {
        Write-Host "  [FAIL] $cmd not found" -ForegroundColor Red
        exit 1
    }
}
try {
    Get-Command git -ErrorAction Stop | Out-Null
    Write-Host "  [OK] git installed" -ForegroundColor Green
} catch {
    Write-Host "  [WARN] git not found (optional, continuing...)" -ForegroundColor Yellow
}

Write-Host ""

# 2. 创建打包目录
Write-Host "[2/8] Creating output directory..." -ForegroundColor Yellow
if (Test-Path $FullPackagePath) {
    Remove-Item -Path $FullPackagePath -Recurse -Force
}
New-Item -Path $FullPackagePath -ItemType Directory -Force | Out-Null
Write-Host "  [OK] Output path: $FullPackagePath" -ForegroundColor Green
Write-Host ""

# 3. 下载并缓存 Go 依赖
Write-Host "[3/8] Caching Go modules..." -ForegroundColor Yellow
$GoModulesDir = Join-Path $FullPackagePath "go-modules"
New-Item -Path $GoModulesDir -ItemType Directory -Force | Out-Null

Push-Location $ProjectRoot
$env:GOPROXY = "https://goproxy.cn,direct"
$env:GOMODCACHE = $GoModulesDir

Write-Host "  Downloading Go modules..."
go mod download
if ($LASTEXITCODE -ne 0) {
    Write-Host "  [FAIL] go mod download failed" -ForegroundColor Red
    exit 1
}
Write-Host "  [OK] Go modules cached" -ForegroundColor Green

Copy-Item -Path (Join-Path $ProjectRoot "go.mod") -Destination $FullPackagePath
Copy-Item -Path (Join-Path $ProjectRoot "go.sum") -Destination $FullPackagePath
Pop-Location
Write-Host ""

# 4. 下载并缓存 npm 依赖
Write-Host "[4/8] Installing npm dependencies..." -ForegroundColor Yellow

Push-Location (Join-Path $ProjectRoot "web")
npm config set registry https://registry.npmmirror.com

Write-Host "  Downloading npm dependencies..."
npm install
if ($LASTEXITCODE -ne 0) {
    Write-Host "  [FAIL] npm install failed" -ForegroundColor Red
    exit 1
}

Copy-Item -Path "package.json" -Destination $FullPackagePath
Copy-Item -Path "package-lock.json" -Destination $FullPackagePath -ErrorAction SilentlyContinue
Write-Host "  [OK] npm dependencies installed" -ForegroundColor Green
Pop-Location
Write-Host ""

# 5. 编译后端 (Linux ARM64)
Write-Host "[5/8] Compiling Go backend (Linux ARM64)..." -ForegroundColor Yellow
$BinDir = Join-Path $FullPackagePath "bin"
New-Item -Path $BinDir -ItemType Directory -Force | Out-Null

Push-Location $ProjectRoot
$env:GOOS = "linux"
$env:GOARCH = "arm64"
$env:CGO_ENABLED = "0"

Write-Host "  Compiling opshub-server (arm64)..."
go build -ldflags "-X main.Version=${Version}" -o (Join-Path $BinDir "opshub") main.go
if ($LASTEXITCODE -ne 0) {
    Write-Host "  [FAIL] Backend compilation failed" -ForegroundColor Red
    exit 1
}

Write-Host "  Compiling Agent binaries..."
$AgentBinDir = Join-Path $FullPackagePath "data\agent-binaries"
New-Item -Path $AgentBinDir -ItemType Directory -Force | Out-Null

$env:GOOS = "linux"
$env:GOARCH = "amd64"
go build -ldflags "-X main.version=0.3.0" -o (Join-Path $AgentBinDir "opshub-agent-linux-amd64") ./cmd/opshub-agent

$env:GOARCH = "arm64"
go build -ldflags "-X main.version=0.3.0" -o (Join-Path $AgentBinDir "opshub-agent-linux-arm64") ./cmd/opshub-agent

Write-Host "  Compiling Log Gateway and Writer (arm64)..."
$env:GOARCH = "arm64"
if (Test-Path "./cmd/opshub-log-gateway") { go build -o (Join-Path $BinDir "opshub-log-gateway") ./cmd/opshub-log-gateway }
if (Test-Path "./cmd/opshub-log-writer") { go build -o (Join-Path $BinDir "opshub-log-writer") ./cmd/opshub-log-writer }

Write-Host "  [OK] Go backend compiled successfully" -ForegroundColor Green
Pop-Location
Write-Host ""

# 6. 构建前端
Write-Host "[6/8] Building Vue frontend..." -ForegroundColor Yellow
$FrontendDistDir = Join-Path $FullPackagePath "web-dist"
New-Item -Path $FrontendDistDir -ItemType Directory -Force | Out-Null

Push-Location (Join-Path $ProjectRoot "web")
npx vite build
if ($LASTEXITCODE -ne 0) {
    Write-Host "  [FAIL] Frontend build failed" -ForegroundColor Red
    exit 1
}
Copy-Item -Path "dist/*" -Destination $FrontendDistDir -Recurse -Force
Write-Host "  [OK] Frontend built successfully" -ForegroundColor Green
Pop-Location
Write-Host ""

# 7. 复制项目文件
Write-Host "[7/8] Copying project files..." -ForegroundColor Yellow

$ConfigDir = Join-Path $FullPackagePath "config"
New-Item -Path $ConfigDir -ItemType Directory -Force | Out-Null
if (Test-Path (Join-Path $ProjectRoot "config\config.yaml")) {
    Copy-Item -Path (Join-Path $ProjectRoot "config\config.yaml") -Destination (Join-Path $ConfigDir "config.yaml")
} elseif (Test-Path (Join-Path $ProjectRoot "config\config.yaml.example")) {
    Copy-Item -Path (Join-Path $ProjectRoot "config\config.yaml.example") -Destination (Join-Path $ConfigDir "config.yaml")
}

$MigrationsDir = Join-Path $FullPackagePath "migrations"
New-Item -Path $MigrationsDir -ItemType Directory -Force | Out-Null
Copy-Item -Path (Join-Path $ProjectRoot "migrations\*.sql") -Destination $MigrationsDir -Force -ErrorAction SilentlyContinue

$DataDir = Join-Path $FullPackagePath "data"
New-Item -Path $DataDir -ItemType Directory -Force | Out-Null
if (Test-Path (Join-Path $ProjectRoot "data\GeoLite2-City.mmdb")) {
    Copy-Item -Path (Join-Path $ProjectRoot "data\GeoLite2-City.mmdb") -Destination $DataDir -Force -ErrorAction SilentlyContinue
}

Copy-Item -Path (Join-Path $ProjectRoot "docker-compose.yml") -Destination $FullPackagePath -ErrorAction SilentlyContinue
Copy-Item -Path (Join-Path $ProjectRoot "nginx.conf") -Destination $FullPackagePath -ErrorAction SilentlyContinue
Copy-Item -Path (Join-Path $ProjectRoot "nginx.conf.native") -Destination $FullPackagePath -ErrorAction SilentlyContinue
Copy-Item -Path (Join-Path $ProjectRoot "deploy-native.sh") -Destination $FullPackagePath -ErrorAction SilentlyContinue

Copy-Item -Path (Join-Path $ProjectRoot "README.md") -Destination $FullPackagePath -ErrorAction SilentlyContinue
Copy-Item -Path (Join-Path $ProjectRoot "STARTUP_GUIDE.md") -Destination $FullPackagePath -ErrorAction SilentlyContinue
Copy-Item -Path (Join-Path $ProjectRoot "DEPLOY_GUIDE.md") -Destination $FullPackagePath -ErrorAction SilentlyContinue

Write-Host "  [OK] Project files copied" -ForegroundColor Green
Write-Host ""

# 8. 创建 Linux 部署脚本
Write-Host "[8/8] Generating Linux deploy script..." -ForegroundColor Yellow

$DeployScriptLines = @(
'#!/bin/bash',
'# OpsHub Linux ARM64 Offline Deploy Script',
'set -e',
'',
'SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"',
'cd "$SCRIPT_DIR"',
'',
'echo "========================================"',
'echo "  OpsHub Offline Deploy (ARM64)"',
'echo "========================================"',
'echo ""',
'',
'if [ "$EUID" -ne 0 ]; then',
'    echo "Please run as root: sudo $0"',
'    exit 1',
'fi',
'',
'mkdir -p logs data/terminal-recordings data/log-exports /etc/opshub /opt/opshub/bin',
'chmod -R 755 data logs',
'',
'if [ -f "bin/opshub" ]; then',
'    cp -f bin/opshub /opt/opshub/bin/opshub',
'    chmod +x /opt/opshub/bin/opshub',
'    echo "  [OK] Backend installed to /opt/opshub/bin/opshub"',
'fi',
'',
'if [ -d "web-dist" ]; then',
'    mkdir -p /usr/share/nginx/html /usr/local/nginx/html',
'    cp -rf web-dist/* /usr/share/nginx/html/ 2>/dev/null || cp -rf web-dist/* /usr/local/nginx/html/',
'    echo "  [OK] Frontend installed to Nginx html directory"',
'fi',
'',
'if [ -f "config/config.yaml" ]; then',
'    cp -f config/config.yaml /etc/opshub/config.yaml',
'    echo "  [OK] Config installed to /etc/opshub/config.yaml"',
'fi',
'',
'echo ""',
'echo "========================================"',
'echo "  Installation Complete!"',
'echo "========================================"',
'echo "See DEPLOY_GUIDE.md for service management and Nginx config."'
)

$DeployScriptLines -join "`n" | Out-File -FilePath (Join-Path $FullPackagePath "deploy.sh") -Encoding utf8

$ReadmeLines = @(
'OpsHub Offline Deployment (Linux ARM64)',
'========================================',
'',
'Directory Structure:',
'├── bin/                 # Compiled Linux ARM64 binaries',
'├── web-dist/            # Vue frontend dist (HTML/JS/CSS)',
'├── config/              # Config files',
'├── migrations/          # Database SQL files',
'├── deploy.sh            # Quick deploy script',
'└── DEPLOY_GUIDE.md      # Detailed deploy guide',
'',
'Quick Start:',
'1. Upload this directory to Linux ARM64 server',
'2. Run: chmod +x deploy.sh && sudo ./deploy.sh'
)

$ReadmeLines -join "`n" | Out-File -FilePath (Join-Path $FullPackagePath "README_OFFLINE.txt") -Encoding utf8

Write-Host "  [OK] Deploy script generated" -ForegroundColor Green
Write-Host ""

Write-Host "========================================" -ForegroundColor Green
Write-Host "  ARM64 Offline Packaging Complete!" -ForegroundColor Green
Write-Host "========================================" -ForegroundColor Green
Write-Host ""
Write-Host "Package output path: $FullPackagePath" -ForegroundColor Cyan
Write-Host ""
