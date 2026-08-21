
## 6. 完整安装顺序

`
1. MySQL 8.0  安装并创建 opshub 数据库
2. Redis 7.0  安装并启动
3. ClickHouse 安装（必须，否则日志功能不可用）
4. Nginx 1.24 安装并配置反向代理
5. OpsHub 后端部署（用 deploy.sh）
6. 导入 MySQL 数据
7. 启动 OpsHub 服务
`

## 7. 如果 Linux 机器上没有网络

你已经在 /opt/tools/ 目录有了这些包：
- mysql-8.0.46-linux-glibc2.28-aarch64.tar
- redis-7.0.0.tar.gz
- nginx-1.24.0.tar.gz

直接按上面的步骤解压编译安装即可。

**ClickHouse 没有 ARM64 包**，需要额外处理（见方案4）。

## 8. 部署 OpsHub 的完整命令

`ash
# 进入部署包目录
cd /opt/opshub-arm64-*

# 执行部署
sudo bash deploy.sh

# 导入 MySQL 数据
cd /opt/mysql-backup
sudo bash import-mysql-data.sh

# 初始化数据库（如果需要新表）
mysql -uroot -pOp sHub@2026 opshub < migrations/init.sql

# 启动服务
systemctl start opshub
systemctl enable opshub

# 查看日志
journalctl -u opshub -f
`

访问地址：
- 前端：http://服务器IP
- 后端：http://服务器IP:9876
- 默认账号：admin / 123456
