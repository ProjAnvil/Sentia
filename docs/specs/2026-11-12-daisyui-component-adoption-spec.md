# daisyUI 组件全面采用规格（daisyUI Component Adoption Spec）

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-12 |
| 状态 | Implemented (P0+P1) 2026-11-12 |
| 关联 | docs-PRD.md、CSS @scope join 根治（style.css 自托管 join，tailwind#20668）、RBAC v2（菜单注册表）、i18n spec（vue-i18n + labels.ts）、AI 感知与设计物料 spec（2026-11-11） |
| 诉求来源 | 用户：「研究 https://daisyui.com/components/ 我们是不是要用上这些 component，不要自己写。将整个页面做得更加好看一点，例如 tabs、table、timeline……联络 ProductManager 看看哪里可以用上。根据产品的实际情况选择最适合的组件。」 |
| 调研来源 | UIUX 全量代码审计（25 个 view + 13 个 ui/ 组件逐个实读）× PM 产品价值分期（PRD M2/M3 窗口）× daisyUI 5.7.50 官方 68 组件目录 |

## 1. 背景与目标

**背景**：前端已高度 daisy 化（表格全量 `table-zebra`、badge 走 `ui/labels.ts` 单源、表单全 `fieldset` 体系、无 scoped style），但存在三类欠账：① 手写统计卡约 19 处（Dashboard ×15、Pipelines ×4）；② Layout 侧栏固定 `aside.w-56` 无移动端方案；③ 详情页无 breadcrumbs、icon 按钮无 tooltip、状态点手写 `w-2.h-2.rounded-full`。方向是**补组件、删手写**，不是推倒重写。

**目标**：
- G1 手写 UI 清零：统计卡→`stats`、状态点→`status`、终端块→`mockup-window`，删掉对应手写样式代码。
- G2 响应式达标：Layout 换 `drawer`+`navbar`，<lg 断点出 hamburger。
- G3 可及性与层级：icon-only 按钮包 `tooltip`；详情页加 `breadcrumbs`。
- G4 一致性收口：状态色/形映射全部经 labels.ts 单源；空态收敛进 DataTable 内置 slot。

**非目标**：
- 不迁移 CodeViewer(Shiki)/DiffView/RepoBrowser（自研更强，见 §7）。
- 不做 Audit 全面 timeline 化（筛选+分页场景表格是正确形态；两份调研中「Audit 纯手写」的判断经实读证伪，已是 DataTable 7 列）。
- 不引入与产品域无关组件（§6 清单）。
- 不动 B 链/后端；纯前端改造。

## 2. 决策记录

**用户诉求拍板**：
- D1 组件优先于手写：凡 daisyUI 有对应组件的场景一律用组件，手写样式代码删除。
- D2 按产品实际选型，不为用而用：PM 分期 + UIUX 落点合并裁定，PRD M2/M3 将重做的页面（Chat/APIs/FeatureDetail/Dashboard gate 区）**等重做随行**，避免双倍返工。

**调研矛盾裁定（设计者 call，builder 需继承）**：
- C1 采信 UIUX 实读结论：DataTable/PaginationBar/FeedbackHost/PageSkeleton **已经 daisy 化**（DataTable=table-zebra 薄壳、PaginationBar=join、FeedbackHost=`toast toast-bottom toast-end`+alert）。PM 报告中「单点 table 化/join 化/toast 化」条目作废，改为保留不动。
- C2 PipelineDetail 执行历史事件流 timeline 定 P1（PM 评 5 分但涉及新 DOM，降半期）；日志区 mockup-window 外壳定 P2。
- C3 Chat 左侧会话列表 menu 化：随 Chat M2 重做（PM「避免双倍返工」胜过 UIUX 的 P1）。
- C4 Audit：不换形态；Dashboard/详情页轻量 timeline 事件流留 P2。

## 3. 现状判定（UIUX 实读）

| # | 事项 | 判定 | 证据 |
| --- | --- | --- | --- |
| ① | 统计卡 | **手写 ×19** | Dashboard/Pipelines `card>p-4.text-center>text-2xl` 模式 |
| ② | Layout 侧栏 | **无响应式** | 固定 `aside.w-56`，窄屏挤压；连接状态点手写 |
| ③ | breadcrumbs | **缺失** | FeatureDetail/PipelineDetail 用散落返回按钮 |
| ④ | tooltip | **缺失** | 行操作 icon-only `btn-xs.btn-ghost` 裸奔 |
| ⑤ | 状态点 | **手写** | `span.w-2.h-2.rounded-full`（Layout/Pipelines 行内） |
| ⑥ | table/tabs/steps/modal/join/drawer(RepoBrowser)/chat-bubble/skeleton/progress/dropdown/menu/card/fieldset | 已用 | 表格全量 table-zebra；tabs 统一 tabs-bordered；Chat 已 chat-bubble |
| ⑦ | DataTable 等自研壳 | 已 daisy 内嵌 | 见 §7 |
| ⑧ | e2e 保护 | 无 data-testid | 全靠 role+文本+CSS 类三轨定位（红线见 §8） |

## 4. 组件落点映射（视图 → 组件 → 期）

| 视图/位置 | 现状 | 组件 | 期 |
| --- | --- | --- | --- |
| Dashboard 统计区 ×15 | 手写卡 | `stats`+`stat`/`stat-title`/`stat-value`/`stat-desc`(+`stat-figure`) | **P0** |
| Pipelines 统计区 ×4 | 手写卡 | `stats stats-vertical sm:stats-horizontal shadow` | **P0** |
| 全站状态点 | 手写 span | `status status-success/error/warning`（映射并入 labels.ts） | **P0** |
| 状态列徽标 | outline/ghost 混用 | `badge badge-soft badge-sm` 统一（labels.ts 收口） | **P0** |
| PageSkeleton cards variant | 与 stat 结构不匹配 | stats 骨架镜像 | **P0** |
| Layout 侧栏 | 固定 aside | `drawer`+`navbar`（<lg hamburger），menu 结构与 aria-label 不变 | **P0** |
| 行操作 icon 按钮（Repos/APIs/TestCases 等） | 裸 ghost btn | 包 `tooltip`（内容复用 aria-label/按钮文本） | P1 |
| FeatureDetail/PipelineDetail 顶部 | 散落返回按钮 | `breadcrumbs breadcrumbs-text-sm` | P1 |
| PipelineDetail 执行历史 | 手拼列表 | `timeline timeline-vertical timeline-compact` | P2（降级：无阶段时间戳数据，裁定 E1） |
| DataTable | 各页手写 overflow、空态文案不一 | 内置 `overflow-x-auto` 包裹 + empty slot（删各页副本） | P1 |
| 侧栏计数角标 | 无 | `indicator`+`badge badge-error badge-xs`（依赖 gate 待办聚合 API，随功能走） | P1(随功能) |
| PipelineDetail 日志区 | 手写 `bg-neutral` 块 | 外壳 `mockup-window border bg-base-300` + `loading loading-dots` | P2 |
| FeatureDetail 静态片段 | 裸 `pre.bg-base-200` | `mockup-code`（长滚动文档维持现状） | P2 |
| Dashboard 轻量事件流（可选） | 列表 | `timeline timeline-compact`（全量仍走 Audit 表格） | P2 |
| Templates 版本分组 / Integrations 配置块 | 平铺 | `collapse` | P2 |
| 排版顺手项 | — | `divider`/`list` | P2 |

**随 PRD M2/M3 重做随行**（现在不动）：

| 页面 | 重做触发 | 随行组件 |
| --- | --- | --- |
| Chat | M2 chatbot v1（D2/D3/D5） | chat-bubble 增强、kbd、divider、引用 badge |
| APIs | M2 A3「复刻 Knot 交互」 | tabs、collapse、breadcrumbs 深化 |
| FeatureDetail | M2 B5.5 agent 执行（PR diff/测试报告区块） | tabs、collapse、diff 外壳 card |
| Dashboard gate 待办区 | gate 聚合前端接入 | stat 新卡、indicator、list |

## 5. 分期验收

**P0（1 迭代，改动面：Dashboard.vue、Pipelines.vue、Layout.vue、labels.ts、PageSkeleton.vue）**
- 验收：18 例 e2e 全绿且**零选择器改写**（仅加 class 不动 DOM 结构）；stat 新文案（stat-title/desc）走 vue-i18n 双语；明暗双主题下 stats/status 对比度抽查过关；删除 19 处手写卡 div。
- 回滚：按组件粒度独立 commit。

**P1（1 迭代：tooltip、breadcrumbs、DataTable slot；PipelineDetail timeline 已降级 P2）**
- 验收：同上 e2e 红线；breadcrumbs 不破坏 `header span.font-semibold` 页名定位（必要时同步改测试并注明）；PipelineDetail timeline 新增区域不落在任何现有 locator 内；空态文案统一后删各页副本且 i18n 键不丢。

**P2（不占核心迭代容量，顺手清偿）**
- 验收随做随定；mockup-window 不改日志文本节点（`code` 选择器安全）。

## 6. 明确不采用（68 组件中淘汰 51+）

- **产品域无关**：OTP、Rating、Calendar、Countdown、Carousel、Swap、FAB、Dock、Hero、Footer、Mask、Megamenu、hover-3d、hover-gallery、text-rotate、aura、phone-mockup、browser-mockup。
- **已被自研覆盖且更强**：`diff`（daisy 是图片对比；DiffView 逐行 diff）、`code mockup`（无高亮；Shiki 完胜，仅 P2 静态小片段用外壳）、tree 类（daisy 无树组件，RepoBrowser menu 嵌套即最优解）。
- **当前无场景**：radial-progress（等配额/覆盖率指标定义）、kbd（等快捷键体系）、avatar/stack（无头像场景）、filter（radio 驱动，现有 select 筛选语义更清晰且 e2e 依赖）、validator（fieldset+text-error 模式已确立带 i18n）、theme-controller（产品固定暗色）。

## 7. 自研组件去留

| 组件 | 结论 |
| --- | --- |
| DataTable | 保留；P1 加 overflow-x-auto 包裹 + empty slot。**禁止增删前置列** |
| PaginationBar | 保留不动（join 即 daisy 惯例；改动触碰 join 自托管区，零收益） |
| PageSkeleton | 保留；P0 仅镜像 stats 骨架 |
| FeedbackHost | 保留不动（已 toast+alert；e2e 依赖 `.toast`/`[role=alert|status]`） |
| AppModal/ErrorState/NotFoundState | 保留（`dialog.modal[open]` 是 e2e 依赖点） |
| RepoBrowser/FolderPicker/CodeViewer/DiffView | 保留（不可替代） |

## 8. 风险与红线

- **e2e 选择器依赖**（改动前先 grep `web/e2e` 的 locator）：`.toast`、`[role=alert|status]`、`header span.font-semibold`、`select.select-sm.w-44`、`td:nth-child(n)`、`dialog.modal[open]`、`input[type="search"]`、`getByRole('navigation',{name:'主导航'})`、Shiki `span[style*="--shiki-light"]`。
- **join 自托管**（tailwind#20668）：涉及 join 的改动（DataTable/PaginationBar/Repos/APIs）需回归验证。
- **菜单结构冻结**：菜单数据来自 `GET /menus`（RBAC v2 唯一事实源），navigation/rbac/i18n 三 spec 靠 getByRole(link)+文案定位——Layout drawer 化**只包外壳，不动 navItems 渲染结构**，menu 的 aria-label 原样保留。
- **i18n 单源**：新增任何 UI 文案走 vue-i18n + `web/src/ui/labels.ts`；禁止页面内裸状态英文。
- **双语无溢出**：badge/stat 在 zh/en 两语言下宽度测试（stat-desc 中英长度差大）。

## 9. 后续

- 本 spec 拍板后按 P0→P1→P2 出实施 plan（superpowers writing-plans 流程）。
- 若 Dashboard 覆盖率/健康度指标在后端定义完成，radial-progress 从 §6 淘汰清单复活进 P2。
