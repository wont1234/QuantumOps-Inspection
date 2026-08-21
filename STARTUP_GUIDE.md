# OpsHub 项目启动完整指南

本指南将带您完整配置和启动 OpsHub 项目，包括环境准备、依赖安装、常见问题解决、前后端服务启动等。

---

## 1. 环境准备

### 1.1 必需软件版本

在开始之前，请确保您的系统已安装以下软件：

| 软件 | 最低版本 | 推荐版本 | 说明 |
|:-----|:--------|:--------|:-----|
| **Go** | 1.21+ | 1.21 或更高 | 后端开发语言 |
| **Node.js** | 18+ | 20.x LTS | 前端开发环境 |
| **npm** / **pnpm** | 9+ | 最新稳定版 | 包管理器 |
| **Git** | 2.0+ | 最新稳定版 | 版本控制 |
| **MySQL** | 8.0+ | 8.0.x | 关系型数据库 |
| **Redis** | 6.0+ | 7.x | 缓存和会话存储 |
| **ClickHouse** | 24.x | 26.x | 日志分析数据库 (可选，但推荐) |

### 1.2 验证环境版本

在终端中运行以下命令验证软件版本：

```bash
# Go 版本
go version

# Node.js 版本
node -v

# npm 版本
npm -v

# Git 版本
git --version
```

### 1.3 可选：Docker 环境 (推荐)

如果您使用 Docker Compose 方式启动，请确保：
- Docker 20.10+
- Docker Compose 2.0+

---

## 2. 项目克隆与初始化

### 2.1 克隆项目

```bash
# 克隆仓库
git clone https://github.com/ydcloud-dy/opshub.git
cd opshub
```

### 2.2 初始化数据库 (非 Docker 方式)

```bash
# 1. 连接 MySQL 并创建数据库
mysql -u root -p
```

在 MySQL 命令行中执行：
```sql
CREATE DATABASE opshub CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
EXIT;
```

```bash
# 2. 导入初始化脚本
mysql -u root -p opshub < migrations/init.sql
```

### 2.3 配置后端服务

```bash
# 复制示例配置文件
cp config/config.yaml.example config/config.yaml

# 编辑配置文件，修改数据库连接信息
# 根据您的实际情况修改以下内容：
#   - database.host
#   - database.port
#   - database.username
#   - database.password
#   - redis.host
#   - redis.port
#   - redis.password
```

---

## 3. Git 合并冲突解决 (常见问题)

在开发或拉取最新代码时，可能会遇到 Git 合并冲突。以下是解决方法：

### 3.1 识别冲突文件

当您看到类似以下错误时：
```
error: Your local changes to the following files would be overwritten by merge:
        web/src/views/logcenter/Collectors.vue
Please commit your changes or stash them before you merge.
```

或者：
```
Automatic merge failed; fix conflicts and then commit the result.
```

### 3.2 冲突标记说明

冲突文件会包含类似以下标记：
```
<<<<<<< HEAD
// 您当前分支的代码
=======
// 要合并的分支的代码
>>>>>>> feature-branch
```

### 3.3 解决冲突的步骤

#### 方法 1：使用 VS Code 或 IDE 解决

1. 在 IDE 中打开冲突文件
2. 选择保留哪个分支的代码，或者手动合并
3. 保存文件
4. 提交更改

#### 方法 2：使用命令行解决

```bash
# 1. 查看哪些文件有冲突
git status

# 2. 手动编辑冲突文件，删除冲突标记
# 3. 添加已解决的文件
git add <resolved-file>

# 4. 完成合并
git commit
```

### 3.4 常见冲突文件列表 (基于我们的经验)

在 OpsHub 项目中，以下文件容易出现冲突：

1. **前端路由配置** - `web/src/router/index.ts`
2. **API 定义** - `web/src/api/logcenter.ts`
3. **日志中心组件**
   - `web/src/views/logcenter/Collectors.vue`
   - `web/src/views/logcenter/Query.vue`
   - `web/src/views/logcenter/components/CapacityPanel.vue`
   - `web/src/views/logcenter/components/RetentionPolicyPanel.vue`
   - `web/src/views/logcenter/components/CollectionPolicyPanel.vue`

### 3.5 使用脚本快速解决冲突 (可选)

如果您想快速保留某个分支（如 `feat: update log`）的所有代码，可以使用 Node.js 脚本：

```javascript
// 保存为 fix-conflicts.js
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

const filePath = path.join(__dirname, 'src/views/logcenter/components/CollectionPolicyPanel.vue');
let content = fs.readFileSync(filePath, 'utf8');

content = content.replace(/<<<<<<< HEAD[\s\S]*?=======/g, '');
content = content.replace(/>>>>>>> feat: update log/g, '');

fs.writeFileSync(filePath, content, 'utf8');
console.log('Fixed conflicts in CollectionPolicyPanel.vue');
```

然后运行：
```bash
cd web
node fix-conflicts.js
```

---

## 4. 后端服务启动

### 4.1 安装 Go 依赖

```bash
# 在项目根目录
go mod tidy
go mod verify
```

### 4.2 启动后端服务

#### 方式 1：使用 `go run` 直接运行 (推荐用于开发)

```bash
# 在项目根目录
go run main.go server

# 或者使用 Makefile
make run
```

#### 方式 2：编译后运行

```bash
# 1. 编译
make build

# 2. 运行编译后的二进制文件
./bin/opshub server
```

#### 方式 3：Docker Compose (推荐用于快速体验)

```bash
# 在项目根目录
docker-compose up -d
```

### 4.3 验证后端启动

后端服务默认运行在 `http://localhost:9876`

您可以通过以下方式验证：

1. **访问 Swagger API 文档**
   - 浏览器打开：http://localhost:9876/swagger/index.html

2. **检查健康状态**
   - 如果配置了健康检查接口，可以访问相应的健康检查端点

---

## 5. 前端服务启动

### 5.1 安装前端依赖

```bash
# 进入前端目录
cd web

# 安装依赖
npm install
# 或者使用 pnpm
# pnpm install
```

### 5.2 常见依赖问题解决

#### 问题 1：@xterm/xterm 包解析错误

如果您看到类似错误：
```
Error: Failed to resolve entry for package "@xterm/xterm"
```

**解决方法：**

1. 检查 `web/package.json`，确保使用的是正确的包：
   - `xterm` (而不是 `@xterm/xterm`)
   - `xterm-addon-fit`
   - `xterm-addon-web-links`

2. 更新相关文件中的导入语句：

```typescript
// 错误的导入
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';

// 正确的导入
import { Terminal } from 'xterm';
import { FitAddon } from 'xterm-addon-fit';
import 'xterm/css/xterm.css';
```

需要修改的文件：
- `web/src/views/kubernetes/Workloads.vue`
- `web/src/views/kubernetes/Nodes.vue`
- `web/src/views/kubernetes/Network.vue`

#### 问题 2：Element Plus 相关错误

如果 Element Plus 有问题，请确保安装了正确版本：

```bash
cd web
npm install element-plus@latest
```

### 5.3 启动前端开发服务器

```bash
# 在 web 目录下
npm run dev
```

成功启动后，您会看到类似输出：
```
  VITE v5.4.21  ready in 546 ms

  ➜  Local:   http://localhost:5173/
  ➜  Network: http://192.168.1.10:5173/
```

如果端口 5173 被占用，Vite 会自动尝试下一个端口（如 5174）。

---

## 6. 访问系统

### 6.1 访问地址

- **前端地址**：http://localhost:5173 (或显示的其他端口)
- **后端 API**：http://localhost:9876
- **Swagger 文档**：http://localhost:9876/swagger/index.html

### 6.2 默认登录账号

| 用户名 | 密码 | 角色 |
|:-------|:-----|:-----|
| `admin` | `123456` | 系统管理员 |

> ⚠️ **重要**：生产环境请立即修改默认密码！

---

## 7. 开发调试常用命令

### 7.1 后端开发

```bash
# 安装依赖
make deps

# 格式化代码
make fmt

# 运行测试
make test

# 清理编译文件
make clean

# 生成 Swagger 文档
make swagger
```

### 7.2 前端开发

```bash
# 进入前端目录
cd web

# 启动开发服务器
npm run dev

# 类型检查
npx vue-tsc --noEmit

# 构建生产版本
npm run build
```

---

## 8. 常见问题排查

### 8.1 端口被占用

**问题**：
```
Error: listen EADDRINUSE: address already in use :::9876
```

**解决**：
```bash
# Windows (查找占用端口的进程)
netstat -ano | findstr :9876

# 然后结束该进程
taskkill /PID <进程ID> /F

# Linux/Mac
lsof -ti :9876 | xargs kill -9
```

### 8.2 数据库连接失败

**问题**：
```
Error: failed to connect to database
```

**检查清单**：
1. MySQL 服务是否已启动
2. 数据库用户名密码是否正确
3. 数据库名称 `opshub` 是否已创建
4. `config/config.yaml` 中的配置是否正确

### 8.3 前端无法连接后端

**问题**：前端页面报错 `Network Error` 或连接失败

**解决**：
1. 确保后端服务已启动并运行在 `http://localhost:9876`
2. 检查前端的 API 请求地址配置
3. 检查浏览器控制台的网络请求详情

### 8.4 依赖安装速度慢

**解决**：使用国内镜像源

```bash
# npm 镜像
npm config set registry https://registry.npmmirror.com

# Go 模块代理
go env -w GOPROXY=https://goproxy.cn,direct
```

---

## 9. 项目结构速览

```
opshub/
├── cmd/                    # 命令行入口
├── config/                 # 配置文件
│   └── config.yaml        # 后端配置
├── internal/               # 核心模块
├── plugins/                # 插件目录
├── migrations/             # 数据库脚本
├── web/                    # 前端代码
│   ├── src/
│   │   ├── api/           # API 请求
│   │   ├── views/         # 页面视图
│   │   ├── router/        # 路由配置
│   │   └── plugins/       # 前端插件
│   └── package.json
├── docker-compose.yml      # Docker 编排
├── main.go                # 后端入口
└── README.md
```

---

## 10. 下一步

- 阅读 [完整部署文档](docs/deployment.md)
- 查看 [插件开发指南](docs/plugin-development/quick-start.md)
- 访问项目 [GitHub 主页](https://github.com/ydcloud-dy/opshub)

---

祝您使用愉快！如有问题，欢迎提交 Issue。
