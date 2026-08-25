---
name: github-sync-workflow
description: >-
  OpsHub GitHub 协同规范与全自动更新发布工作流。每次功能新增、缺陷修复或架构优化后，
  自动完成代码编译校验、更新全中文 CHANGELOG.md 和 README.md、执行语义化 Git Commit 并推送至 GitHub 远程仓库。
---

# GitHub 协同更新规范与全流程标准化工作流

本 Skill 规范了在 OpsHub 项目中每次完成代码开发后的标准流转步骤，确保代码质量、文档同步与版本追踪的一致性。

---

## 🎯 核心工作流（5 步闭环）

### 第一步：代码开发与功能实现
1. 遵循清晰的模块化与前后端插件化架构设计。
2. 保持代码整洁，关键函数与异常处理具备清晰的中文注释。

### 第二步：自动化编译与构建验证
在提交任何代码前，**必须主动执行编译检查**，确保零编译错误：
- **后端 Go 构建检查**：
  ```powershell
  go vet ./...
  go build -o test_opshub.exe main.go
  Remove-Item -Force test_opshub.exe
  ```
- **前端 Vue/TypeScript 构建检查**：
  ```powershell
  cd web
  npx vite build
  cd ..
  ```

### 第三步：全中文文档与更新日志同步 (必须)
每次功能增加或重要优化，**必须同步更新两处中文文档**：
1. **[CHANGELOG.md](file:///e:/QuantumOps-Inspection/CHANGELOG.md)**：
   - 记录版本号与日期（如 `[v1.2.0] - 2026-08-25`）；
   - 分类列出：`✨ 新增功能 (Features)`、`⚡ 优化与修复 (Improvements & Fixes)`、`🛠️ 构建与部署 (DevOps)`；
   - 详细写明具体改动的技术点、接口、UI 控制台路径。
2. **[README.md](file:///e:/QuantumOps-Inspection/README.md)**：
   - 在 `### 插件功能` 对应模块的表格中新增/更新功能特性条目；
   - 在 `## 📝 最近更新 (Changelog)` 简要同步版本核心亮点。

### 第四步：语义化 Git 提交 (Conventional Commits)
严格按照 Conventional Commits 规范编写提交信息：
- `feat(scope): ...`：新增功能（如 `feat(script-store): add scheduled task execution engine`）
- `fix(scope): ...`：缺陷修复（如 `fix(script-store): prevent raw binary garbled text`）
- `docs(scope): ...`：文档更新（如 `docs: update changelog and readme for cron feature`）
- `refactor(scope): ...`：重构优化
- `perf(scope): ...`：性能优化

### 第五步：自动推送远程 GitHub 仓库
```powershell
git add .
git commit -m "<type>(<scope>): <summary>"
git push origin main
```

---

## ⚡ 行为准则
- **主动执行**：自动执行构建、测试、文档更新与 Git 提交，不等待用户反复指令；
- **全中文文档**：面向用户的更新日志、README、提示信息一律使用标准、专业、简洁的中文；
- **可追溯性**：向用户汇报每次提交的 Commit Hash、改动文件清单以及 GitHub 对应链接。
