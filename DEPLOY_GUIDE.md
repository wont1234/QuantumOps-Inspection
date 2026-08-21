# OpsHub 原生部署指南 (非 Docker)

> 适用环境: UOS Server 20 ARM64，MySQL/Redis/Nginx 已原生安装

---

## 一、部署架构

```
外网访问 → Nginx(:80) → Go 后端(:9876) → MySQL(:3306) + Redis(:6379)
                         → Log Gateway(:9880) → Redis/Kafka
```

---

## 二、构建二进制

### 方案 A：在 Windows 上交叉编译，传输到服务器

```powershell
# 1. 编译所有二进制 (arm64)
.\build-linux-arm64.ps1

# 2. 构建前端
cd web
npm install
npm run build
cd ..

# 3. 把前端 dist 复制到构建目录
xcopy /E /I web\dist build-arm64\web-dist\

# 4. 打包传输到服务器
tar -czf opshub-deploy-arm64.tar.gz build-arm64/
scp opshub-deploy-arm64.tar.gz user@server:/tmp/
```

### 方案 B：在服务器上直接编译

```bash
# 1. 把源码传输到服务器
scp -r E:\QuantumOps-Inspection user@server:/opt/src/opshub

# 2. 在服务器上编译
cd /opt/src/opshub
bash build-linux-arm64-on-server.sh

# 3. 构建前端
cd web
npm install
npm run build
cd ..
cp -r web/dist build-arm64/web-dist/
```

---

## 三、部署到服务器

```bash
# 1. 进入编译输出目录
cd /tmp/opshub-deploy-arm64      # 方案 A
# 或
cd /opt/src/opshub/build-arm64   # 方案 B

# 2. 执行部署脚本 (需要 root)
sudo bash deploy-native.sh .
```

---

## 四、Nginx 配置

脚本会自动配置 Nginx。如未自动生效，手动操作：

```bash
# 1. 复制 nginx 配置
cp nginx.conf.native /usr/local/nginx/conf/conf.d/opshub.conf

# 2. 测试配置
/usr/local/nginx/sbin/nginx -t

# 3. 重载 nginx
systemctl reload nginx
```

---

## 五、数据库初始化

```bash
# 连接 MySQL 并初始化 (已在脚本中自动执行)
mysql -uroot -p165423 opshub < migrations/init.sql

# 查看默认用户
# 用户名: admin
# 密码:   123456
```

---

## 六、启动与验证

```bash
# 启动后端服务
systemctl start opshub
systemctl enable opshub

# 查看状态
systemctl status opshub

# 查看日志
journalctl -u opshub -f --since "10 min ago"

# 验证各组件
curl -s http://127.0.0.1:9876/health
redis-cli ping          # 应返回 PONG
mysql -uroot -p165423 -e "SHOW DATABASES;" | grep opshub
```

---

## 七、日志服务 (可选)

如果需要使用日志收集功能：

```bash
# 启动 Log Gateway
cp bin/opshub-log-gateway /opt/opshub/log-gateway
cat > /etc/opshub/log-gateway.yaml << 'EOF'
log_gateway:
  http_address: ":9880"
  token: "opshub-log-ingest-token"
  redis:
    host: 127.0.0.1
    port: 6379
    db: 1
  kafka:
    brokers: ["127.0.0.1:9092"]
    topic: "opshub.logs.v1"
EOF

systemctl start opshub-log-gateway
```

---

## 八、常见问题

### Q1: 后端启动失败，报 "database connection failed"
```bash
# 检查 MySQL 是否可达
mysql -h127.0.0.1 -P3306 -uroot -p165423 -e "SELECT 1"

# 检查 config.yaml 中的数据库配置
cat /etc/opshub/config.yaml
```

### Q2: Nginx 返回 502 Bad Gateway
```bash
# 检查后端是否在运行
systemctl status opshub
ss -tlnp | grep 9876

# 检查 Nginx 错误日志
tail -20 /usr/local/nginx/logs/error.log
```

### Q3: 前端页面空白
```bash
# 检查静态文件是否存在
ls /usr/share/nginx/html/
ls /usr/local/nginx/html/

# 检查 Nginx 权限
ls -la /usr/share/nginx/html/
```

### Q4: Redis 连接失败
```bash
# 检查 Redis
systemctl status redis
/usr/local/redis/bin/redis-cli ping
```
