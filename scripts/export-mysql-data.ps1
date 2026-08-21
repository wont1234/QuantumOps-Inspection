# MySQL Data Export Script - Windows to Linux Migration
param(
    [string]$DbHost = "127.0.0.1",
    [string]$Port = "3306",
    [string]$User = "root",
    [string]$Password = "",
    [string]$Database = "opshub",
    [string]$OutputDir = "mysql-backup"
)
$ErrorActionPreference = "Stop"

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  MySQL Data Export (Windows -> Linux)" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

Write-Host "[1/3] Exporting database..." -ForegroundColor Yellow
New-Item -Path $OutputDir -ItemType Directory -Force | Out-Null
$dumpFile = Join-Path $OutputDir "opshub-full.sql"
$errFile = Join-Path $OutputDir "dump-error.log"

Write-Host "  Running mysqldump..."
$proc = Start-Process mysqldump -ArgumentList "-h$DbHost -P$Port -u$User --password=`"$Password`" --single-transaction --routines --triggers --default-character-set=utf8mb4 $Database" -NoNewWindow -Wait -PassThru -RedirectStandardOutput $dumpFile -RedirectStandardError $errFile

if ($proc.ExitCode -eq 0) {
    $size = (Get-Item $dumpFile).Length
    Write-Host "  [OK] Exported: $dumpFile ($([math]::Round($size/1KB, 2)) KB)" -ForegroundColor Green
} else {
    Write-Host "  [FAIL] mysqldump failed, check $errFile" -ForegroundColor Red
    exit 1
}
Write-Host ""

Write-Host "[2/3] Creating import script for Linux..." -ForegroundColor Yellow
$importScript = @"
#!/bin/bash
# MySQL Data Import Script for Linux ARM64
set -e

MYSQL_HOST="$DbHost"
MYSQL_PORT="$Port"
MYSQL_USER="$User"
MYSQL_PASSWORD="$Password"
MYSQL_DB="$Database"
BACKUP_FILE="\${1:-opshub-full.sql}"

echo "========================================"
echo "  MySQL Data Import"
echo "========================================"

if [ ! -f "\$BACKUP_FILE" ]; then
    echo "Error: Backup file not found: \$BACKUP_FILE"
    echo "Usage: sudo ./import-mysql-data.sh [backup_file]"
    exit 1
fi

echo "[1/2] Checking MySQL connection..."
mysql -h"\$MYSQL_HOST" -P"\$MYSQL_PORT" -u"\$MYSQL_USER" -p"\$MYSQL_PASSWORD" -e "SELECT 1;" >/dev/null 2>&1
if [ \$? -ne 0 ]; then
    echo "Error: Cannot connect to MySQL"
    exit 1
fi
echo "  [OK] MySQL connection OK"

echo "[2/2] Importing data..."
mysql -h"\$MYSQL_HOST" -P"\$MYSQL_PORT" -u"\$MYSQL_USER" -p"\$MYSQL_PASSWORD" --default-character-set=utf8mb4 "\$MYSQL_DB" < "\$BACKUP_FILE"
if [ \$? -eq 0 ]; then
    echo "  [OK] Data import complete"
else
    echo "  [FAIL] Data import failed"
    exit 1
fi

echo ""
echo "========================================"
echo "  Import Complete!"
echo "========================================"
"@

$importScript | Out-File -FilePath (Join-Path $OutputDir "import-mysql-data.sh") -Encoding utf8
Write-Host "  [OK] import-mysql-data.sh" -ForegroundColor Green
Write-Host ""

Write-Host "[3/3] Creating migration guide..." -ForegroundColor Yellow
$readme = @"
# MySQL Data Migration Guide

## Exported Files
- opshub-full.sql: Complete database backup (structure + data)
- import-mysql-data.sh: Linux import script

## Transfer to Linux Server
1. Package the backup directory:
   tar -czvf mysql-backup.tar.gz mysql-backup
2. Transfer to Linux server (scp / USB)

## Import on Linux Server
\`\`\`bash
tar -xzvf mysql-backup.tar.gz
cd mysql-backup
sudo ./import-mysql-data.sh
\`\`\`

## Notes
1. Ensure Linux MySQL version >= 8.0
2. Ensure database opshub exists
3. Import will preserve all existing data
"@

$readme | Out-File -FilePath (Join-Path $OutputDir "README.txt") -Encoding utf8
Write-Host "  [OK] README.txt" -ForegroundColor Green
Write-Host ""

Write-Host "========================================" -ForegroundColor Green
Write-Host "  Export Complete!" -ForegroundColor Green
Write-Host "========================================" -ForegroundColor Green
Write-Host ""
Write-Host "Backup location: $OutputDir" -ForegroundColor Cyan
