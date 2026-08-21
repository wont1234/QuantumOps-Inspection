# OpsHub 离线部署快速开始

## 3 步完成打包和部署

---

## 第一步：在有网环境打包（5-10分钟）

### Windows 用户

```powershell
cd opshub
.\scripts\package-offline.ps1
```

### Linux/Mac 用户

```bash
cd opshub
chmod +x scripts/package-offline.sh
./scripts/package-offline.sh
```

### （可选）导出 Docker 镜像

如果计划用 Docker Compose 部署，建议导出镜像：

```bash
# 进入生成的离线包目录
cd opshub-offline-package/opshub-offline-*

# 运行导出脚本
chmod +x export-images.sh
./export-images.sh

# Windows 用户用 PowerShell 版本
.\export-images.ps1
```

---

## 第二步：传输到目标服务器

```bash
# 方式1: 用 tar 打包传输
cd opshub-offline-package
tar -zcvf opshub-offline.tar.gz opshub-offline-*

# 传输到服务器
scp opshub-offline.tar.gz user@your-server:/opt/
```

或者使用 U 盘、移动硬盘等方式传输。

---

## 第三步：在无网 Linux 服务器部署

### 解压

```bash
ssh user@your-server
cd /opt
tar -zxvf opshub-offline.tar.gz
cd opshub-offline-*
```

### 部署方式一：Docker Compose（推荐，最简单）

```bash
# 1. 设置权限
chmod +x deploy.sh

# 2. 运行部署脚本
sudo ./deploy.sh
```

就这么简单！脚本会自动：
- 加载 Docker 镜像（如果已导出）
- 创建必要目录
- 启动所有服务

### 部署方式二：手动 Docker Compose

```bash
# 如果需要先单独加载镜像
cd docker-images
for img in *.tar; do docker load -i $img; done
cd ..

# 启动服务
docker-compose up -d
# 或者新版 Docker
docker compose up -d
```

---

## 访问验证

部署完成后访问：

- 前端：http://服务器IP:80
- 后端：http://服务器IP:9876
- 默认账号：admin / 123456

---

## 常用管理命令

```bash
# 查看服务状态
docker-compose ps

# 查看日志
docker-compose logs -f

# 查看特定服务日志
docker-compose logs -f backend

# 停止服务
docker-compose down

# 启动服务
docker-compose up -d

# 重启服务
docker-compose restart
```

---

## 下一步

- 详细文档请查看 [OFFLINE_DEPLOYMENT_GUIDE.md](./OFFLINE_DEPLOYMENT_GUIDE.md)
- 在线部署文档 [STARTUP_GUIDE.md](./STARTUP_GUIDE.md)
- 项目主文档 [README.md](./README.md)
