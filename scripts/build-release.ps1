# OpsHub Full Release Pack Script for Linux (PowerShell 5.1 / 7 compatible)
# Usage 1 (Linux x86_64): .\scripts\build-release.ps1
# Usage 2 (Linux ARM64):  .\scripts\build-release.ps1 -Arch arm64

param(
    [string]$Arch = "amd64"
)

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectRoot = Split-Path -Parent $ScriptDir
if (-not (Test-Path "$ProjectRoot/main.go")) {
    $ProjectRoot = Get-Location
}

$OUTPUT_DIR = Join-Path $ProjectRoot "release-pack"

Write-Host "==========================================" -ForegroundColor Cyan
Write-Host "  Compile OpsHub Full Release ($Arch)" -ForegroundColor Cyan
Write-Host "==========================================" -ForegroundColor Cyan
Write-Host ""

if (Test-Path $OUTPUT_DIR) {
    Remove-Item $OUTPUT_DIR -Recurse -Force
}
New-Item -ItemType Directory -Path "$OUTPUT_DIR/web-dist" | Out-Null

Write-Host "[1/2] Compiling OpsHub Linux ($Arch) binary..." -ForegroundColor Yellow
Push-Location $ProjectRoot
$env:GOPROXY = "https://goproxy.cn,direct"
$env:GOOS = "linux"
$env:GOARCH = $Arch
$env:CGO_ENABLED = "0"

go build -ldflags "-s -w" -o "$OUTPUT_DIR/opshub" main.go
$backendStatus = $LASTEXITCODE
Pop-Location

if ($backendStatus -ne 0) {
    Write-Host "Backend build failed!" -ForegroundColor Red
    exit 1
}
Write-Host "  ✓ Backend build complete" -ForegroundColor Green

Write-Host "[2/2] Building Vue frontend assets..." -ForegroundColor Yellow
Push-Location "$ProjectRoot/web"
npx vite build
$frontendStatus = $LASTEXITCODE
Pop-Location

if ($frontendStatus -ne 0) {
    Write-Host "Frontend build failed!" -ForegroundColor Red
    exit 1
}

Copy-Item "$ProjectRoot/web/dist/*" "$OUTPUT_DIR/web-dist/" -Recurse -Force
Write-Host "  ✓ Frontend build complete" -ForegroundColor Green

# 复制 Nginx 配置文件供服务器更新
Copy-Item "$ProjectRoot/nginx.conf.native" "$OUTPUT_DIR/opshub.nginx.conf" -Force
Copy-Item "$ProjectRoot/nginx.conf" "$OUTPUT_DIR/nginx.docker.conf" -Force
Write-Host "  ✓ Nginx configs packaged (opshub.nginx.conf)" -ForegroundColor Green

# 生成 Linux 服务器一键升级脚本
$UpdateScript = @'
#!/bin/bash
# OpsHub 自动化增量升级脚本 (支持 x86_64 与 ARM64)
set -e

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

echo "=========================================="
echo "  OpsHub 服务热更新与配置生效"
echo "=========================================="

# 1. 检查二进制架构与系统兼容性
SYS_ARCH=$(uname -m)
BIN_ARCH=$(file ./opshub 2>/dev/null || true)
echo "当前操作系统架构: $SYS_ARCH"
echo "待安装二进制架构: $BIN_ARCH"

if [[ "$SYS_ARCH" == "aarch64" && "$BIN_ARCH" =~ "x86-64" ]]; then
    echo "❌ 严重错误: 当前服务器是 ARM64 (aarch64)，但上传的 opshub 二进制是 x86_64 架构！"
    echo "👉 请在 Windows 打包时加上参数: .\\scripts\\build-release.ps1 -Arch arm64"
    exit 1
fi

# 2. 停止旧服务
echo "[1/4] 停止 opshub 服务..."
systemctl stop opshub 2>/dev/null || true

# 3. 覆盖后端程序
echo "[2/4] 覆盖后端二进制文件..."
mkdir -p /opt/opshub/bin
chmod +x ./opshub
\cp -f ./opshub /opt/opshub/bin/opshub

# 4. 覆盖前端静态资源
echo "[3/4] 覆盖前端静态页面..."
for html_dir in /usr/share/nginx/html /usr/local/nginx/html; do
    if [ -d "$html_dir" ]; then
        echo "  更新 Web 根目录: $html_dir"
        \cp -rf ./web-dist/* "$html_dir/"
    fi
done

# 5. 检查并提示 Nginx WebSocket 配置
echo "[4/4] 验证并重载 Nginx..."
NGINX_CMD=$(command -v nginx || echo "/usr/local/nginx/sbin/nginx")
NGINX_CONF="/usr/local/nginx/conf/conf.d/opshub.conf"
if [ ! -f "$NGINX_CONF" ]; then
    NGINX_CONF=$(grep -rn "proxy_pass.*9876" /usr/local/nginx/ /etc/nginx/ 2>/dev/null | head -n 1 | cut -d: -f1 || true)
fi

echo "  检测到 Nginx 配置文件: ${NGINX_CONF:-未自动定位}"
echo "  如需更新 Nginx 配置，可参考本目录下的 opshub.nginx.conf 并更新对应 server 块。"

if [ -x "$NGINX_CMD" ]; then
    $NGINX_CMD -t 2>/dev/null && $NGINX_CMD -s reload 2>/dev/null || true
    echo "  ✓ Nginx 已重载"
fi

# 6. 启动后端并检查状态
echo "启动 opshub 后端服务..."
systemctl start opshub
sleep 2
systemctl status opshub --no-pager

echo ""
echo "=========================================="
echo "✅ 更新完成！"
echo "请在浏览器按 Ctrl + F5 强制刷新页面验证！"
echo "=========================================="
'@

[System.IO.File]::WriteAllText("$OUTPUT_DIR/update-server.sh", $UpdateScript.Replace("`r`n", "`n") + "`n", [System.Text.UTF8Encoding]::new($false))
Write-Host "  ✓ Server update script generated (update-server.sh)" -ForegroundColor Green

$fileInfo = Get-Item "$OUTPUT_DIR/opshub"
$sizeMB = [math]::Round($fileInfo.Length / 1MB, 2)

Write-Host ""
Write-Host "==========================================" -ForegroundColor Green
Write-Host "Success! Full Release generated ($Arch):" -ForegroundColor Green
Write-Host "  Output Directory: $OUTPUT_DIR (~30MB total)" -ForegroundColor Green
Write-Host "  - Backend binary: $OUTPUT_DIR/opshub ($sizeMB MB, Target: $Arch)" -ForegroundColor Cyan
Write-Host "  - Frontend assets: $OUTPUT_DIR/web-dist/" -ForegroundColor Cyan
Write-Host "  - Nginx config:    $OUTPUT_DIR/opshub.nginx.conf" -ForegroundColor Cyan
Write-Host "  - Auto-updater:    $OUTPUT_DIR/update-server.sh" -ForegroundColor Cyan
Write-Host "==========================================" -ForegroundColor Green
Write-Host "Steps to update server:" -ForegroundColor Cyan
Write-Host "  1. Upload release-pack/ folder to Linux server (/tmp/release-pack)" -ForegroundColor Yellow
Write-Host "  2. Run auto updater: cd /tmp/release-pack && sudo bash update-server.sh" -ForegroundColor Yellow
Write-Host ""
Write-Host "⚠️ IMPORTANT ARCH CHECK:" -ForegroundColor Magenta
Write-Host "  If target server is ARM64 (Kunpeng/Phytium/UOS/Kylin), MUST build with:" -ForegroundColor Magenta
Write-Host "  .\\scripts\\build-release.ps1 -Arch arm64" -ForegroundColor White
Write-Host ""
