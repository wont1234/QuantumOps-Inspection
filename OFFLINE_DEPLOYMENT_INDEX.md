# OpsHub 离线部署文档索引

欢迎使用 OpsHub 离线部署方案！这里是所有文档的快速索引。

---

## 📚 文档清单

| 文档 | 说明 | 适用人群 |
|:-----|:-----|:---------|
| [QUICK_START_OFFLINE.md](./QUICK_START_OFFLINE.md) | **快速开始** - 3 步完成部署 | 所有用户 |
| [OFFLINE_DEPLOYMENT_GUIDE.md](./OFFLINE_DEPLOYMENT_GUIDE.md) | **完整指南** - 详细的打包和部署说明 | 需要深度定制的用户 |
| [STARTUP_GUIDE.md](./STARTUP_GUIDE.md) | 在线部署和开发指南 | 开发人员 |
| [README.md](./README.md) | 项目主 README | 所有用户 |

---

## 🚀 快速开始（推荐先读这个）

如果您想快速上手，直接看 [QUICK_START_OFFLINE.md](./QUICK_START_OFFLINE.md)。

## 📁 文件位置

所有脚本都在 `scripts/` 目录：

```
opshub/
├── scripts/
│   ├── package-offline.ps1    # Windows 打包脚本
│   ├── package-offline.sh     # Linux/Mac 打包脚本
│   └── README.md              # 脚本说明
├── QUICK_START_OFFLINE.md     # ⭐ 快速开始
├── OFFLINE_DEPLOYMENT_GUIDE.md # 完整指南
└── ...
```

---

## 💡 使用流程

### 1️⃣ 在有网络的环境中

```
# 运行打包脚本
cd opshub

# Windows
.\scripts\package-offline.ps1

# Linux/Mac
chmod +x scripts/package-offline.sh
./scripts/package-offline.sh

# (可选) 导出 Docker 镜像
cd opshub-offline-package/opshub-offline-*
./export-images.sh  # Linux/Mac
# 或
.\export-images.ps1 # Windows
```

### 2️⃣ 传输到无网 Linux 服务器

```bash
# 打包
tar -zcvf opshub-offline.tar.gz opshub-offline-*/

# 传输
scp opshub-offline.tar.gz user@server:/opt/
```

### 3️⃣ 在目标服务器上部署

```bash
cd /opt
tar -zxvf opshub-offline.tar.gz
cd opshub-offline-*
chmod +x deploy.sh
sudo ./deploy.sh
```

完成！访问 http://服务器IP 即可。

---

## ❓ 需要帮助？

- 快速问题看 [QUICK_START_OFFLINE.md](./QUICK_START_OFFLINE.md)
- 详细问题看 [OFFLINE_DEPLOYMENT_GUIDE.md](./OFFLINE_DEPLOYMENT_GUIDE.md)
- 项目文档看 [README.md](./README.md)
