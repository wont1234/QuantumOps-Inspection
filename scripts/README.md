# 📖 OpsHub 打包与运维部署指南 (`scripts/`)

> 本文档针对 **Windows 本地开发环境** 编译打包、并发布到 **Linux (x86_64 / ARM64 鲲鹏/飞腾/统信UOS/麒麟)** 服务器的运维操作提供标准化指引。

---

## 🧭 核心路径与部署避坑速查表

在对 Linux 服务器进行增量更新前，请牢记以下**生产真实路径**与运维技巧：

| 模块类别 | Linux 服务器实际路径 | 说明 / 验证命令 |
| :--- | :--- | :--- |
| **后端二进制** | `/opt/opshub/bin/opshub` | systemd 服务主程序 (`systemctl cat opshub`) |
| **前端静态网页** | **`/usr/share/nginx/html/`** | Nginx 实际 Web 根目录（配置文件：`/usr/local/nginx/conf.d/opshub.conf`） |
| **上传文件目录** | `/usr/share/nginx/html/uploads/` | 头像等上传文件存放路径（alias 映射） |
| **配置文件** | `/etc/opshub/config.yaml` | 后端核心配置文件 |
| **Nginx 配置文件** | `/usr/local/nginx/conf.d/opshub.conf` | 非标准位置！`/etc/nginx/` 下无效，注意区分 |
| **强制覆盖技巧** | `\cp -rf` 或 `/bin/cp -rf` | Linux root 默认开启 `alias cp='cp -i'`，加 `\` 可**跳过频繁的 yes 确认** |
| **路径确认命令** | `grep -rn "root" /usr/local/nginx/conf.d/` | 确认 Nginx 实际 Web 根目录（**非标准路径，在 /usr/local 下**） |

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
# 1. 解压并强制覆盖到 Nginx Web 根目录
unzip -o /tmp/dist.zip -d /tmp/dist_temp
\cp -rf /tmp/dist_temp/dist/* /usr/share/nginx/html/ 2>/dev/null || \cp -rf /tmp/dist_temp/* /usr/share/nginx/html/
rm -rf /tmp/dist_temp

# 2. 重载 Nginx（无需重启 opshub 后端服务）
/usr/local/nginx/sbin/nginx -s reload 2>/dev/null || nginx -s reload 2>/dev/null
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

# 3. 覆盖前端静态资源到 Nginx Web 根目录
\cp -rf /tmp/release-pack/web-dist/* /usr/share/nginx/html/

# 4. 启动后端并重载 Nginx（注意：本服务器 nginx 二进制在 /usr/local/nginx/sbin/）
systemctl start opshub
/usr/local/nginx/sbin/nginx -s reload 2>/dev/null || nginx -s reload 2>/dev/null

# 5. 查看运行状态
systemctl status opshub --no-pager

# 6. 🚨 特别排查：若进入容器终端仍报 400 (Bad Request)
# a. 确认二进制架构是否与服务器匹配（ARM64 必须显示 ARM aarch64）：
file /opt/opshub/bin/opshub
# b. 找到实际生效的 Nginx 配置文件并确认包含 WebSocket Upgrade 规则：
grep -rn "proxy_pass.*9876" /usr/local/nginx/ /etc/nginx/
# c. 若发现 Nginx 配置中缺少 /api/v1/plugins/kubernetes/shell/，请参考 release-pack/opshub.nginx.conf 添加并 reload：
/usr/local/nginx/sbin/nginx -t && /usr/local/nginx/sbin/nginx -s reload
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
