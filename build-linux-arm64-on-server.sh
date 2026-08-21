#!/bin/bash
# 在 Linux ARM64 服务器上直接编译
# 使用方法: bash build-linux-arm64-on-server.sh
# 前置: go、node、npm 已安装

set -e

VERSION="1.0.0"
OUTPUT_DIR="build-arm64"

echo "=========================================="
echo "  OpsHub 服务器本地编译 (ARM64)"
echo "=========================================="
echo ""

# 创建输出目录
rm -rf "$OUTPUT_DIR"
mkdir -p "$OUTPUT_DIR"/{bin,web-dist,data/agent-binaries,migrations,config}

echo "[1/5] 编译 Go 后端..."
export GOOS=linux
export GOARCH=arm64
export CGO_ENABLED=0

go build -ldflags "-X main.Version=${VERSION}" -o "$OUTPUT_DIR/bin/opshub" main.go
echo "  ✓ opshub"

echo "[2/5] 编译 Agent..."
go build -ldflags "-X main.version=${VERSION}" -o "$OUTPUT_DIR/data/agent-binaries/opshub-agent-linux-arm64" ./cmd/opshub-agent
echo "  ✓ opshub-agent-arm64"

echo "[3/5] 编译 Log Gateway..."
go build -o "$OUTPUT_DIR/bin/opshub-log-gateway" ./cmd/opshub-log-gateway
echo "  ✓ log-gateway"

echo "[4/5] 编译 Log Writer..."
go build -o "$OUTPUT_DIR/bin/opshub-log-writer" ./cmd/opshub-log-writer
echo "  ✓ log-writer"

echo "[5/5] 复制配置文件..."
cp config/config.yaml "$OUTPUT_DIR/config/" 2>/dev/null || true
cp nginx.conf.native "$OUTPUT_DIR/" 2>/dev/null || true
cp -r migrations/* "$OUTPUT_DIR/migrations/" 2>/dev/null || true
[ -f "data/GeoLite2-City.mmdb" ] && mkdir -p "$OUTPUT_DIR/data" && cp data/GeoLite2-City.mmdb "$OUTPUT_DIR/data/"

echo ""
echo "=========================================="
echo "  编译完成！"
echo "=========================================="
echo ""
echo "输出目录: $OUTPUT_DIR/"
echo ""
echo "下一步：构建前端并部署"
echo "  cd web && npm install && npm run build"
echo "  cp -r dist/../web-dist/* $OUTPUT_DIR/web-dist/"
echo "  cd .. && sudo bash deploy-native.sh $OUTPUT_DIR"
echo ""
