# OpsHub Frontend Build Script for Vue (PowerShell 5.1 / 7 compatible)
# Usage: .\scripts\build-frontend-only.ps1

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectRoot = Split-Path -Parent $ScriptDir
if (-not (Test-Path "$ProjectRoot/web")) {
    $ProjectRoot = Get-Location
}

Write-Host "==========================================" -ForegroundColor Cyan
Write-Host "  Build Vue Frontend Assets (web/dist)" -ForegroundColor Cyan
Write-Host "==========================================" -ForegroundColor Cyan
Write-Host ""

Push-Location "$ProjectRoot/web"
Write-Host "Building Vue frontend assets..." -ForegroundColor Yellow
npx vite build
$buildStatus = $LASTEXITCODE
Pop-Location

if ($buildStatus -eq 0) {
    Write-Host ""
    Write-Host "Success! Frontend assets built at:" -ForegroundColor Green
    Write-Host "  $ProjectRoot\web\dist" -ForegroundColor Green
    Write-Host ""
    Write-Host "Steps to update server:" -ForegroundColor Cyan
    Write-Host "  1. Upload $ProjectRoot\web\dist\* to server web-dist directory" -ForegroundColor Yellow
    Write-Host "     (e.g., /usr/local/share/opshub/web-dist or /opt/opshub/web-dist/)" -ForegroundColor Yellow
    Write-Host "  2. Hard refresh browser page (Ctrl + F5). No backend restart needed!" -ForegroundColor Yellow
} else {
    Write-Host "Frontend build failed! Please check Vite error log." -ForegroundColor Red
}
