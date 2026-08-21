# OpsHub 交叉编译脚本 (Windows 上交叉编译 Linux ARM64 二进制)
# 使用方法: .\build-linux-arm64.ps1
# 产物输出到 build-arm64/ 目录

$OUTPUT_DIR = "build-arm64"
$VERSION = "1.0.0"

Write-Host "==========================================" -ForegroundColor Cyan
Write-Host "  OpsHub Cross-Compile (Linux ARM64)" -ForegroundColor Cyan
Write-Host "==========================================" -ForegroundColor Cyan
Write-Host ""

# 检查 Go 环境
try {
    Get-Command go -ErrorAction Stop | Out-Null
} catch {
    Write-Host "[FAIL] Go language environment is not installed or not added to PATH!" -ForegroundColor Red
    Write-Host "Please install Go on this Windows machine before building backend." -ForegroundColor Yellow
    exit 1
}

# 设置 GOPROXY
$env:GOPROXY = "https://goproxy.cn,direct"

# 创建输出目录
Remove-Item $OUTPUT_DIR -Recurse -Force -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Path "$OUTPUT_DIR/bin" | Out-Null
New-Item -ItemType Directory -Path "$OUTPUT_DIR/web-dist" | Out-Null
New-Item -ItemType Directory -Path "$OUTPUT_DIR/data/agent-binaries" | Out-Null
New-Item -ItemType Directory -Path "$OUTPUT_DIR/migrations" | Out-Null
New-Item -ItemType Directory -Path "$OUTPUT_DIR/config" | Out-Null

Write-Host "[1/4] Building backend (Linux ARM64)..." -ForegroundColor Yellow
$env:GOOS = "linux"
$env:GOARCH = "arm64"
$env:CGO_ENABLED = "0"

$COMMIT_HASH = if ($env:COMMIT_HASH) { $env:COMMIT_HASH } else { "unknown" }

# 主后端
go build -ldflags "-X main.Version=$VERSION -X main.GitCommit=$COMMIT_HASH" -o "$OUTPUT_DIR/bin/opshub" main.go
if ($LASTEXITCODE -ne 0) {
    Write-Host "Backend build failed! ExitCode: $LASTEXITCODE" -ForegroundColor Red
    exit 1
}
Write-Host "  opshub success" -ForegroundColor Green

# Agent 二进制
Write-Host "[2/4] Building Agent..." -ForegroundColor Yellow
go build -ldflags "-X main.version=$VERSION" -o "$OUTPUT_DIR/data/agent-binaries/opshub-agent-linux-arm64" ./cmd/opshub-agent
if ($LASTEXITCODE -ne 0) { Write-Host "Agent build failed!" -ForegroundColor Red } else { Write-Host "  opshub-agent-arm64 success" -ForegroundColor Green }

# Log Gateway
Write-Host "[3/4] Building Log Gateway..." -ForegroundColor Yellow
go build -o "$OUTPUT_DIR/bin/opshub-log-gateway" ./cmd/opshub-log-gateway
if ($LASTEXITCODE -ne 0) { Write-Host "Log Gateway build failed!" -ForegroundColor Red } else { Write-Host "  log-gateway success" -ForegroundColor Green }

# Log Writer
Write-Host "  Building Log Writer..." -ForegroundColor Yellow
go build -o "$OUTPUT_DIR/bin/opshub-log-writer" ./cmd/opshub-log-writer
if ($LASTEXITCODE -ne 0) { Write-Host "Log Writer build failed!" -ForegroundColor Red } else { Write-Host "  log-writer success" -ForegroundColor Green }

Write-Host "[4/4] Copying configs and assets..." -ForegroundColor Yellow

# 构建并复制前端文件
Write-Host "  Building Vue frontend..." -ForegroundColor Yellow
Set-Location "web"
npx vite build
Set-Location ".."
Copy-Item "web/dist/*" "$OUTPUT_DIR/web-dist/" -Recurse -Force -ErrorAction SilentlyContinue
Write-Host "  web-dist success" -ForegroundColor Green

# 复制配置文件
Copy-Item config/config.yaml "$OUTPUT_DIR/config/" -ErrorAction SilentlyContinue
Copy-Item nginx.conf.native "$OUTPUT_DIR/" -ErrorAction SilentlyContinue

# 复制 migrations
Copy-Item migrations/* "$OUTPUT_DIR/migrations/" -ErrorAction SilentlyContinue

# 复制 GeoIP
if (Test-Path "data/GeoLite2-City.mmdb") {
    New-Item -ItemType Directory -Path "$OUTPUT_DIR/data" -Force | Out-Null
    Copy-Item "data/GeoLite2-City.mmdb" "$OUTPUT_DIR/data/" -ErrorAction SilentlyContinue
}

Write-Host ""
Write-Host "==========================================" -ForegroundColor Green
Write-Host "  Build Complete!" -ForegroundColor Green
Write-Host "==========================================" -ForegroundColor Green
Write-Host ""
Write-Host "Output Directory: $OUTPUT_DIR" -ForegroundColor Cyan
Write-Host ""
Write-Host "Next Steps:" -ForegroundColor Cyan
Write-Host "  1. Transfer to server: scp -r $OUTPUT_DIR user@server:/tmp/"
Write-Host "  2. Deploy on server: cd /tmp/$OUTPUT_DIR ; sudo bash deploy-native.sh"
Write-Host ""
