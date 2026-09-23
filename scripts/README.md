# 📖 OpsHub 打包与运维部署指南 (`scripts/`)

> 本文档针对 **Windows 本地开发环境** 编译打包、并发布到 **Linux (x86_64 / ARM64 鲲鹏/飞腾/统信UOS/麒麟)** 服务器的运维操作提供标准化指引。

---

## 🧭 核心路径与部署避坑速查表

在对 Linux 服务器进行增量更新前，请牢记以下**生产真实路径**与运维技巧：

| 模块类别 | Linux 服务器实际路径 | 说明 / 验证命令 |
| :--- | :--- | :--- |
| **后端二进制** | `/opt/opshub/bin/opshub` | systemd 服务主程序 (`systemctl cat opshub`) |
| **前端静态网页** | **`/opt/opshub/web/dist`** | Nginx `root` 实际指向路径（`nginx -T \| grep root` 可确认） |
| **配置文件** | `/etc/opshub/config.yaml` | 后端核心配置文件 |
| **强制覆盖技巧** | `\cp -rf` 或 `/bin/cp -rf` | Linux root 默认开启 `alias cp='cp -i'`，加 `\` 可**跳过频繁的 yes 确认** |
| **路径确认命令** | `nginx -T 2>/dev/null \| grep -E "root\|alias"` | 查看 Nginx 实际 Web 根目录，**路径因服务器配置而异，部署前必查** |

---

## 🛠️ 打包脚本一览表 (Windows PowerShell)

请在项目**根目录**下打开 PowerShell 执行对应脚本：

| 脚本文件 | 产物大小 | 适用场景 | 说明 |
| :--- | :--- | :--- | :--- |
| ⚡ **`build-backend-only.ps1`** | ~25 MB | **仅修改了 Go 后端代码** | 极速编译生成单二进制文件 `opshub` |
| 🎨 **`build-frontend-only.ps1`** | ~5 MB | **仅修改了 Vue 前端代码** | 极速构建前端生成 `web/dist/` 静态网页包 |
| 📦 **`build-release.ps1`** | ~30 MB | **前后端均有修改** | 一键打包前后端增量包至 `release-pack/` |
| 🌐 **`package-offline.ps1`** | ~1.5 GB | **x86 服务器首次部署** | 全量离线安装包（含 Docker 镜像与系统依赖） |
| 🚀 **`package-offline-arm64.ps1`** | ~1.5 GB | **ARM64 服务器首次部署** | 鲲鹏/飞腾/ARM64 架构全量离线部署包 |

---

## 🚀 增量上线标准流程

### 1️⃣ 仅更新 Go 后端程序 (`build-backend-only.ps1`)

#### 步骤 A：Windows 本地编译
- **x86_64 服务器（Intel / AMD）**：
  ```powershell
  .\scripts\build-backend-only.ps1
  ```
- **ARM64 服务器（鲲鹏 / 飞腾 / 麒麟 / 统信 UOS）**：
  ```powershell
  .\scripts\build-backend-only.ps1 -Arch arm64
  ```

#### 步骤 B：Linux 服务器替换
将根目录生成的 `opshub` 上传到服务器 `/tmp/`，在 Linux 终端执行：
```bash
# 1. 停止服务
systemctl stop opshub

# 2. 赋予执行权限并强制覆盖
chmod +x /tmp/opshub
\cp -f /tmp/opshub /opt/opshub/bin/opshub

# 3. 启动并检查状态
systemctl start opshub
systemctl status opshub --no-pager
```

---

### 2️⃣ 仅更新 Vue 前端界面 (`build-frontend-only.ps1`)

#### 步骤 A：Windows 本地构建
```powershell
.\scripts\build-frontend-only.ps1
```

#### 步骤 B：Linux 服务器替换
将 `web/dist` 打包为 `dist.zip`（或直接将 `dist` 目录内所有文件）上传至服务器 `/tmp/`，在 Linux 终端执行：
```bash
# 【第一步】确认你的 Nginx 真实 Web 根目录（路径因服务器配置而异！）
nginx -T 2>/dev/null | grep -E "root|alias"
# 本项目实际路径为：/opt/opshub/web/dist

# 1. 解压并强制覆盖到 Nginx 实际 root 路径
unzip -o /tmp/dist.zip -d /tmp/dist_temp
\cp -rf /tmp/dist_temp/dist/* /opt/opshub/web/dist/ 2>/dev/null || \cp -rf /tmp/dist_temp/* /opt/opshub/web/dist/
rm -rf /tmp/dist_temp

# 2. 重载 Nginx（无需重启 opshub 后端服务）
nginx -s reload 2>/dev/null || systemctl reload nginx 2>/dev/null
```

> 💡 **生效验证**：在浏览器页面按 **`Ctrl + F5`**（Mac：**`Cmd + Shift + R`**）或按 **F12** 勾选 `Disable cache`（禁用缓存）刷新页面即可查看最新前端。

---

### 3️⃣ 同时更新前后端完整包 (`build-release.ps1`)

#### 步骤 A：Windows 本地打包
- **x86_64 服务器**：
  ```powershell
  .\scripts\build-release.ps1
  ```
- **ARM64 鲲鹏/飞腾服务器**：
  ```powershell
  .\scripts\build-release.ps1 -Arch arm64
  ```

#### 步骤 B：Linux 服务器一键替换
将生成的 `release-pack/` 文件夹上传到服务器 `/tmp/`，在 Linux 终端执行：
```bash
# 1. 停止后端服务
systemctl stop opshub

# 2. 覆盖后端二进制文件
chmod +x /tmp/release-pack/opshub
\cp -f /tmp/release-pack/opshub /opt/opshub/bin/opshub

# 3. 覆盖前端静态资源到 Nginx 实际 root 路径
# ⚠️ 注意：路径以 `nginx -T | grep root` 输出为准，本项目实际为 /opt/opshub/web/dist
\cp -rf /tmp/release-pack/web-dist/* /opt/opshub/web/dist/

# 4. 启动后端并重载 Nginx
systemctl start opshub
nginx -s reload 2>/dev/null || systemctl reload nginx 2>/dev/null

# 5. 查看运行状态
systemctl status opshub --no-pager
```

---

## ⚡ 备选方案：单行无脚本原生态命令 (免 PS1 策略限制)

> 💡 如果 Windows 终端提示 `无法加载文件...因为在此系统上禁止运行脚本`，可直接复制以下单行命令交叉编译 Linux 二进制文件：

### 🔹 CMD（命令提示符）：
- **ARM64（鲲鹏/飞腾/ARM）**：
  ```cmd
  set GOOS=linux&& set GOARCH=arm64&& set CGO_ENABLED=0&& go build -o opshub main.go
  ```
- **x86_64（普通 Intel/AMD）**：
  ```cmd
  set GOOS=linux&& set GOARCH=amd64&& set CGO_ENABLED=0&& go build -o opshub main.go
  ```

### 🔹 PowerShell：
- **ARM64（鲲鹏/飞腾/ARM）**：
  ```powershell
  $env:GOOS="linux"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"; go build -o opshub main.go
  ```
- **x86_64（普通 Intel/AMD）**：
  ```powershell
  $env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"; go build -o opshub main.go
  ```

---

## 📚 关联与延伸文档

- [Linux ARM64 部署与增量升级完整手册](../OPSHUB_LINUX_ARM64_DEPLOYMENT_MANUAL.md)
- [全量离线部署指南](../OFFLINE_DEPLOYMENT_GUIDE.md)
- [离线部署快速开始](../QUICK_START_OFFLINE.md)
- [项目启动与配置指南](../STARTUP_GUIDE.md)
