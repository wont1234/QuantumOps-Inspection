# OpsHub Backend Build Script for Linux (PowerShell 5.1 / 7 compatible)
# Usage 1 (Linux x86_64): .\scripts\build-backend-only.ps1
# Usage 2 (Linux ARM64):  .\scripts\build-backend-only.ps1 -Arch arm64

param(
    [string]$Arch = "amd64"
)

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectRoot = Split-Path -Parent $ScriptDir
if (-not (Test-Path "$ProjectRoot/main.go")) {
    $ProjectRoot = Get-Location
}

Write-Host "==========================================" -ForegroundColor Cyan
Write-Host "  Compile OpsHub Linux ($Arch) Binary" -ForegroundColor Cyan
Write-Host "==========================================" -ForegroundColor Cyan
Write-Host ""

Push-Location $ProjectRoot

$env:GOPROXY = "https://goproxy.cn,direct"
$env:GOOS = "linux"
$env:GOARCH = $Arch
$env:CGO_ENABLED = "0"

Write-Host "Compiling main.go for Linux..." -ForegroundColor Yellow
go build -ldflags "-s -w" -o "$ProjectRoot/opshub" main.go
$buildStatus = $LASTEXITCODE

Pop-Location

if ($buildStatus -eq 0) {
    $fileInfo = Get-Item "$ProjectRoot/opshub"
    $sizeMB = [math]::Round($fileInfo.Length / 1MB, 2)
    
    Write-Host ""
    Write-Host "Success! Binary generated:" -ForegroundColor Green
    Write-Host "  $ProjectRoot\opshub ($sizeMB MB)" -ForegroundColor Green
    Write-Host ""
    Write-Host "Steps to update server:" -ForegroundColor Cyan
    Write-Host "  1. Upload opshub to server: scp opshub user@server:/tmp/" -ForegroundColor Yellow
    Write-Host "  2. Replace backend: sudo systemctl stop opshub ; sudo cp -f /tmp/opshub /opt/opshub/bin/opshub ; sudo chmod +x /opt/opshub/bin/opshub" -ForegroundColor Yellow
    Write-Host "  3. Restart service: sudo systemctl start opshub ; sudo systemctl status opshub" -ForegroundColor Yellow
} else {
    Write-Host "Build failed! Please check error log." -ForegroundColor Red
}
