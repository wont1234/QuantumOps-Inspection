# OpsDhub Offline Packaging Script - Linux ARM64
param(
    [string]$OutputDir = "opshub-arm64-package",
    [string]$Version = "1.0.0"
)
$ErrorActionPreference = "Stop"
$Timestamp = Get-Date -Format "yyyymmdd_HHMmss"
$PackageName = "opshub-arm64-${Version}-${Timestamp}"
$FullPackagePath = Join-Path $OutputDir $PackageName
Write-Host "=====================" -ForegroundColor Cyan
Write-Host "  OpsHub Offline Package (Linux ARM6) " -ForegroundColor Cyan
Write-Host "====================" -ForegroundColor Cyan
write-host ""
print('ok')