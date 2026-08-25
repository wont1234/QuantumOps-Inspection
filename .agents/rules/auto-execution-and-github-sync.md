# 自动化命令执行与 GitHub 更新规范

## 规则定义

1. **自动执行命令 (Auto Command Execution)**：
   - 助手在执行开发、修改、编译、构建验证、打包测试和 Git 操作时，应主动调用 `run_command` 工具直接运行，无需每次请求用户授权确认。
   - 保持开发流转的高效与连续性。

2. **GitHub 更新与中文文档习惯 (GitHub Sync Habit)**：
   - 任何功能开发、缺陷修复完成后，必须自动：
     1. 验证编译（`go build` / `npx vite build`）；
     2. 在 [CHANGELOG.md](file:///e:/QuantumOps-Inspection/CHANGELOG.md) 与 [README.md](file:///e:/QuantumOps-Inspection/README.md) 中用中文完整记录更新功能点；
     3. 规范化提交信息（Conventional Commits），并自动推送至 GitHub `main` 分支；
     4. 在对话最后向用户汇报提交详情与 GitHub 在线链接。
