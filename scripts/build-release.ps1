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

$fileInfo = Get-Item "$OUTPUT_DIR/opshub"
$sizeMB = [math]::Round($fileInfo.Length / 1MB, 2)

Write-Host ""
Write-Host "==========================================" -ForegroundColor Green
Write-Host "Success! Full Release generated:" -ForegroundColor Green
Write-Host "  Output Directory: $OUTPUT_DIR (~30MB total)" -ForegroundColor Green
Write-Host "  - Backend binary: $OUTPUT_DIR/opshub ($sizeMB MB)" -ForegroundColor Cyan
Write-Host "  - Frontend assets: $OUTPUT_DIR/web-dist/" -ForegroundColor Cyan
Write-Host "==========================================" -ForegroundColor Green
Write-Host "Steps to update server:" -ForegroundColor Cyan
Write-Host "  1. Upload release-pack/ folder to Linux server (/tmp/release-pack)" -ForegroundColor Yellow
Write-Host "  2. Replace backend: sudo systemctl stop opshub ; sudo cp -f release-pack/opshub /opt/opshub/bin/opshub ; sudo chmod +x /opt/opshub/bin/opshub" -ForegroundColor Yellow
Write-Host "  3. Replace frontend: sudo cp -rf release-pack/web-dist/* /usr/share/nginx/html/ ; sudo cp -rf release-pack/web-dist/* /usr/local/nginx/html/ 2>/dev/null" -ForegroundColor Yellow
Write-Host "  4. Restart service: sudo systemctl start opshub ; sudo nginx -s reload" -ForegroundColor Yellow
