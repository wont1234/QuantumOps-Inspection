---
name: opshub-ui-design-system
description: Stratos（云枢运维平台）现代浅色 SaaS 前端设计规范与组件使用指南。在重构或新增运维平台 Vue 页面、图表、表单、弹窗或调整全局样式时必须遵循本规范，确保 170+ 页面风格统一且兼容离线部署。
---

# Stratos（云枢运维平台）现代浅色 SaaS UI 设计规范

本规范沉淀自 Stratos 全站 UI 重构，适用于 `web/src/` 下全部核心模块与插件页面的新建、重构与视觉对齐。

---

## 1. 离线部署与基础红线（严禁违反）

1. **禁止外部 CDN**：不得在 `index.html`、`style.css` 或组件中引入 Google Fonts、远程图标库或外部 CSS/JS CDN；字体使用系统本地无衬线/等宽栈，图标统一使用已打包的 `lucide-vue-next` 与 `@element-plus/icons-vue`。
2. **禁止新增 `!important` 样式补丁**：不要继续向 `web/src/styles/legacy-compat.css` 追加覆盖补丁；新建或重构的页面直接使用 Tailwind v4 工具类与 shadcn 风格组件。
3. **禁止硬编码业务色值**：优先使用 `web/src/styles/tokens.css` 中的 CSS 变量（`--saas-*`）或 Tailwind 语义色（`slate-*`、`blue-600`、`emerald-*`、`amber-*`、`rose-*`）。
4. **保留只读权限守卫**：所有写操作按钮保留项目既有只读权限拦截与 `.opshub-readonly-disabled` 类兼容。

---

## 2. 核心设计令牌（`web/src/styles/tokens.css`）

采用参考 **VS Code Light Modern / JetBrains 新 UI / Linear** 的浅色工程工具风格（严格复用既有 `--saas-*` / `--el-*` 变量，不另建平行主题体系）：

| 语义 | 色值 / 规范 | 用途 |
| :--- | :--- | :--- |
| 页面画布 | `#FAFAFA` (`--saas-bg`) | 主工作区、资源树与 Inspector 基底 |
| 辅助条带 | `#F4F4F5` (`--saas-surface-soft`) | 48px Activity Bar、侧边栏、标签栏 |
| 实底内容区 | `#FFFFFF` (`--saas-surface`) | 表格、日志、YAML、终端卡片与表单 |
| 1px 细分隔线 | `#E4E4E7` (`--saas-border`) | 区域分割与细腻边框 |
| 主文字 / 碳墨主色 | `#18181B` (`--saas-brand`) | 主操作按钮、2px 选中指示条、焦点环 |
| 状态语义色 | 绿 `#10B981` / 琥珀 `#F59E0B` / 红 `#EF4444` / 蓝 `#0EA5E9` | **仅用于**资源健康状态与告警指示点 |
| 圆角规范 | `6px`（基础组件/卡片/按钮）· `8px`（弹窗） | 统一工程工具几何语言 |
| 等宽数字 | `.tabular-nums` | IP、端口、资源数量、百分比、时间 |

- **约束**：禁止在业务页面引入 Three.js 或毛玻璃遮挡业务内容；所有可交互控件须有清晰 `:focus-visible` 焦点环。

---

## 3. 品牌配置（`web/src/config/brand.ts`）

- 品牌名与中文描述集中维护在 `web/src/config/brand.ts`（默认：`Stratos` / `云枢运维平台`）。
- 图标与 Logo 统一使用 `<BrandLogo :collapsed="..." size="sm|md|lg" show-subtitle />`（`web/src/components/brand/BrandLogo.vue`）；当管理员在后端系统配置中自定义 `systemName` / `systemLogo` 时会自动透传替换。

---

## 4. shadcn 风格基础组件（`web/src/components/ui/`）

| 组件 | 路径 | 用途 |
| :--- | :--- | :--- |
| `UiButton` | `web/src/components/ui/UiButton.vue` | 按钮原语（`primary` / `default` / `secondary` / `outline` / `ghost` / `soft` / `destructive`） |
| `UiCard` | `web/src/components/ui/UiCard.vue` | 标准圆角白底卡片（支持 `padding` 与 `hoverable`） |
| `UiBadge` | `web/src/components/ui/UiBadge.vue` | 状态药丸徽章（支持 `dot` 与 `pulse` 呼吸点） |
| `UiKbd` | `web/src/components/ui/UiKbd.vue` | 快捷键提示标签（如 `Ctrl K`） |
| `UiPageHeader` | `web/src/components/ui/UiPageHeader.vue` | 列表/详情页标准页头骨架（图标、标题、副标题、操作区） |
| `UiCommandPalette` | `web/src/components/ui/UiCommandPalette.vue` | 全局 `Ctrl+K / Cmd+K` 快捷命令跳转面板 |

---

## 5. ECharts 视觉规范（`web/src/utils/echarts-theme.ts`）

- 统一引用 `SAAS_CHART_COLORS`、`SAAS_TOOLTIP`、`SAAS_AXIS_LABEL`、`SAAS_AXIS_LINE`、`SAAS_SPLIT_LINE`。
- 含图表的页面应使用 `ResizeObserver` 监听根容器尺寸变化，确保侧边栏折叠/展开时图表实时重排不裁剪。

---

## 6. 业务页面重构标准范式

重构单个模块页面（如 K8s、监控、日志、资产）时遵循：
1. 顶层容器使用 `space-y-4`；
2. 顶部使用 `<UiPageHeader>` 展示模块标题、说明与主操作按钮；
3. 筛选栏与表格包在 `<UiCard padding="sm">` 或 `<UiCard padding="none">` 内；
4. 详情查看优先使用右侧 `<el-drawer>`，复杂表单保持简洁分组与明确字段标签。

---

## 7. 四层架构扩展（材质 / 动效 / 3D 空间 / K8s 业务组件）

### 7.1 材质（`web/src/styles/materials.css`）
- `.mat-glass`：仅用于顶栏、命令面板、浮动导航条、登录卡与总览 Hero 浮层，严禁用于数据表格、日志与 YAML（必须实底白卡保证可读性）。
- `.mat-surface-card` + `.mat-surface-card-hover`：标准业务卡片容器，基于 `--shadow-xs/sm/md/lg/xl` 多层 slate 柔阴影。
- `.mat-mesh` + `.mat-grid` + `.mat-grain`：无 WebGL 或装饰画布底座（内联 SVG `feTurbulence` 颗粒，无外部资源）。

### 7.2 动效（`web/src/styles/motion.css` & `web/src/composables/motion/`）
- 指令 `v-reveal`：基于 `IntersectionObserver` 的 40ms 错峰渐入，自动兼容 `prefers-reduced-motion: reduce`。
- `useCountUp`：KPI 数字缓动计数。
- `useAsyncAction`：异步写操作 `idle -> pending -> success/fail` 三态闭环，配合 `useToast()` 与 `UiDangerConfirm`。

### 7.3 Three.js 3D 空间（`web/src/composables/three/useThreeScene.ts` & `K8sSpatialCanvas.vue`）
- 仅用于 `Login.vue`、`ClusterOverview.vue` Hero 与 `ClusterTopology.vue` 背景；列表页与详情页禁用 3D。
- 必须通过 `import('three')` 动态分包到 `vendor-three`；内置 FPS < 45 自动降级、`document.hidden` 暂停及 WebGL 降级兜底。

### 7.4 K8s 标准化组件（`web/src/components/k8s/`）
- 状态与指标：`K8sStatusBadge`、`ResourceMetricBar`、`AgeText`、`CopyableText`、`LabelChips`
- 选择器：`ClusterSwitcher`、`NamespaceSelector`
- 六态数据表格与诊断：`ResourceTable`（loading/empty/error/partial/stale/readonly 六态矩阵）、`EventTimeline`、`LogViewer`、`PodTerminal`、`YamlViewer`（含 Diff）、`ResourceTopology`

