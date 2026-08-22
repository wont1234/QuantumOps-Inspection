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
    Write-Host "  1. Upload $ProjectRoot\web\dist\* to server (/tmp/dist)" -ForegroundColor Yellow
    Write-Host "  2. Replace frontend: sudo cp -rf /tmp/dist/* /usr/share/nginx/html/ ; sudo cp -rf /tmp/dist/* /usr/local/nginx/html/ 2>/dev/null" -ForegroundColor Yellow
    Write-Host "  3. Reload Nginx: sudo nginx -s reload" -ForegroundColor Yellow
    Write-Host "  4. Hard refresh browser page (Ctrl + F5 or Incognito). No backend restart needed!" -ForegroundColor Yellow
} else {
    Write-Host "Frontend build failed! Please check Vite error log." -ForegroundColor Red
}
