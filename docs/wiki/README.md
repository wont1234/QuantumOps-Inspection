# OpsHub Code Wiki

> OpsHub —— 现代化、插件化的云原生运维管理平台（仓库本地目录名 `QuantumOps-Inspection`，Go 模块名 `github.com/ydcloud-dy/opshub`）

本 Wiki 基于对仓库源码的全量分析生成，覆盖项目整体架构、主要模块职责、关键类与函数说明、依赖关系及运行方式。

## 文档目录

| 编号 | 文档 | 内容 |
|:-----|:-----|:-----|
| 01 | [项目概览](./01-项目概览.md) | 项目定位、核心功能、技术栈、仓库结构总览 |
| 02 | [整体架构](./02-整体架构.md) | 分层架构、请求链路、双轨插件体系、部署视图 |
| 03 | [后端核心模块](./03-后端核心模块.md) | cmd / internal / pkg 关键类与函数、启动流程、路由与中间件 |
| 04 | [插件体系详解](./04-插件体系详解.md) | 插件接口与生命周期 + 7 个业务插件逐一解析 |
| 05 | [日志子系统](./05-日志子系统.md) | log-agent / log-gateway / log-writer / ClickHouse 日志管线 |
| 06 | [前端架构](./06-前端架构.md) | Vue3 前端结构、路由守卫、前端插件机制、权限与 WebSocket |
| 07 | [数据库设计](./07-数据库设计.md) | 65+ 张表分组说明、迁移机制、种子数据 |
| 08 | [部署与运行](./08-部署与运行.md) | 源码开发 / Docker Compose / Helm / 离线 / ARM64 原生部署 |
| 09 | [依赖关系](./09-依赖关系.md) | 模块依赖图、Go / npm 关键依赖、外部系统依赖 |

## 一图速览

```
浏览器 (Vue3 SPA, :5173/:80)
   │  /api/**  + WebSocket
   ▼
Nginx (反向代理, WS 升级, 日志旁路)
   ├──────────────► log-gateway :9880/:9882 ──► (Kafka/直连) ──► log-writer :9881 ──► ClickHouse
   ▼
Gin 后端 :9876  (opshub 主程序)
   ├─ internal/*   内置模块：RBAC / 资产 / 审计 / 身份认证 / MFA / AIOps
   ├─ plugins/*     7 大插件：kubernetes / task / monitor / logcenter
   │                          / nginx / ssl-cert / script-store
   └─► MySQL (业务数据) + Redis (会话/验证码/选主) + 各云 K8s API / SSH
```

## 快速上手（最短路径）

```bash
# 1. 初始化数据库
mysql -u root -p -e "CREATE DATABASE opshub CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
mysql -u root -p opshub < migrations/init.sql

# 2. 准备配置
cp config/config.yaml.example config/config.yaml   # 修改 MySQL/Redis 连接

# 3. 启动后端（:9876）
go run main.go server

# 4. 启动前端（:5173）
cd web && npm install && npm run dev
```

默认账号 `admin / 123456`（生产环境务必修改）。

详细部署方式（Docker Compose / Kubernetes / 离线包 / ARM64）见 [08-部署与运行](./08-部署与运行.md)。

## 阅读建议

- 新人入门：01 → 02 → 08
- 后端开发：02 → 03 → 04 → 05 → 07
- 前端开发：02 → 06
- 运维 / SRE：08 → 05 → 09
