# daisyUI 组件采用（P0+P1）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 落地 daisyUI 组件采用 spec 的 P0+P1：统计卡 stats 化、状态点 status 化、badge-soft 收口、Layout drawer 响应式、breadcrumbs、DataTable overflow/空态、小范围 tooltip。

**Architecture:** 纯前端（web/），不动后端。改 5 个核心文件 + 3 个列表页细节 + 1 份 e2e 同步。每个 task 独立 commit 可回滚。P2 明确不在本 plan（spec §5：随做随定）。

**Tech Stack:** Vue 3 `<script setup>` + TS、daisyUI 5.7.50、Tailwind 4.3.5、vue-i18n、Playwright e2e（对 Go 内嵌真实 UI，`web/playwright.config.ts` webServer 自建 8399 端口）。

**Spec:** `docs/specs/2026-11-12-daisyui-component-adoption-spec.md`

## 对 spec 的三处执行裁定（继承自调研核实，实施者照此执行）

- **E1 timeline 降级出 P1**：PipelineDetail 只有 `stage`+`status`，无阶段时间戳；日志流是终端形态（MAX_EVENTS=2000 追尾），timeline 不合形。待后端产出 stage 时间戳再上（回 spec P2 观察项）。
- **E2 tooltip 范围缩小**：行操作按钮皆有文本（编辑/复制/删除/通过…）非 icon-only。只对「更多 ▾」触发器、截断的 hash/branch 徽标、无文本微型控件做 daisy tooltip；已有 `:title` 的文本按钮不动（避免无谓 DOM 包裹）。
- **E3 dashboard.spec 选择器必须同步改写**：spec P0「e2e 零改写」对 Dashboard 统计卡不可达——`dashboard.spec.ts` 硬断言 `.card:has(.text-xs:text-is("功能总数"))` 与其内 `.text-2xl`。走 spec §8 红线路径：测试与 DOM 同 commit 改。资源/过程指标两卡（`代码库：7`/`API 接口：1x` 被 getByText 断言）**保持原样不动**，不在 stats 化范围。

## Global Constraints

- e2e 红线（改前 grep `web/e2e`）：`header span.font-semibold`、`header select.w-20`、`header select[aria-label="Language"]`、`nav[aria-label="主导航"] a`、`getByRole('navigation',{name:'主导航'})`、`table tbody tr:has(td:nth-child(2))`、`td:nth-child(n)`、`dialog.modal[open]`、`input[type="search"]`、`.toast`、`[role=alert|status]`、`getByLabel('正在加载，请稍候')`、`select.select-sm.w-44`、Shiki `span[style*="--shiki-light"]`。以上所在 DOM 结构冻结（class 只许叠加）。
- DataTable 列结构冻结：禁止增删/移动列（`td:nth-child(1)` 红线）。
- join 相关（DataTable/PaginationBar/Repos/APIs 搜索框）不改 class；若触及，回归 `data-table.spec`+`apis.spec`。
- 新文案一律 vue-i18n（`web/src/i18n/zh-CN.ts` 主表 + `en-US.ts` 镜像）；状态文案/徽标 class 一律经 `web/src/ui/labels.ts`，页面内禁止裸状态英文。
- 双语无溢出：stat-title/stat-value 在 zh/en 下不得撑破栅格（en 文案取短词）。
- 组件粒度独立 commit，消息格式 `feat(web): ...`（对齐近期 `feat(web): repo 代码浏览 drawer——...` 风格，中文破折号副标题）。
- 每个任务收尾必须 `cd web && npm run build` 通过；触及交互面的跑对应 e2e。

## Review Focus

1. **badge-soft 在自托管 CSS 管线中丢失**（tailwind#20668 前科是 join；badge-soft 若同样被 hoisting 丢规则则全线状态列裸奔）→ Task 1 步骤：build 后 grep dist CSS 必须命中 `.badge-soft`，不命中即停并回退。
2. **drawer 在 lg 断点两侧的行为**：<lg 打开抽屉后点击 overlay/菜单项必须关闭；≥lg 侧栏常驻且页面滚动模型不回归（原 `main` flex-1 overflow-y-auto）→ Task 4 步骤：navigation.spec 全绿 + 路由切换关闭抽屉的显式断言。
3. **stats 栅格在 9 个 stat（8 状态+总数）下溢出**：单个 `.stat` 卡片在 xl:grid-cols-8 一行 9 个会挤爆 → Task 2 用 grid 包独立 `.stat`（不用 `.stats` 联排），en 语言 featureStateName('in_test')='In Test' 等长度验证。
4. **i18n 键单侧缺失**：zh 有 en 无 → en-US 切换显示 key 名 → Task 2/4 各自 i18n.spec 跑通 + 双文件同步 diff 检查。
5. **e2e 隐性 getByText 依赖**：改任何可见文案前先 `grep -rn "文案" web/e2e`（已知：`功能总数`、`代码库：7`、`API 接口：`、`待我确认的审批`、`还没有执行流水线`、`更多操作`）→ 各任务实施第一步。

---

### Task 1: labels.ts badge-soft 收口

**Files:**
- Modify: `web/src/ui/labels.ts`
- Verify: `web/dist/assets/*.css`（build 产物）

**Interfaces:**
- Produces: 各 `*Class` 值从 `badge-info` 风格改为 `badge-soft badge-info` 风格（函数签名不变：`featureStateBadgeClass`/`nodeStatusBadgeClass`/`pipelineStatusBadgeClass`/`testResultBadgeClass`/`releaseStatusBadgeClass`）。

- [ ] **Step 1: grep e2e 徽标 class 依赖**

Run: `grep -rn "badge" web/e2e/*.ts`
Expected: 无对 `badge-info/badge-ghost/badge-success` 等 daisy class 的断言（若有，列出并在 Step 3 保持该 class 不变或同步改）。

- [ ] **Step 2: 改 labels.ts 五组 Class 映射值**

`featureStateClass`/`nodeStatusClass`/`pipelineStatusClass`/`testResultClass`/`releaseStatusClass` 的每个值加 `badge-soft ` 前缀（如 `'badge-info'` → `'badge-soft badge-info'`；`'badge-ghost'` → `'badge-soft'`）。函数体与其余导出不动。

- [ ] **Step 3: build 并断言 CSS 产物含 badge-soft**

Run: `cd web && npm run build && grep -l "badge-soft" dist/assets/*.css`
Expected: 命中 ≥1 个文件。零命中 = daisy 插件未产出该规则（同 join 问题），立即回退本任务并记录。

- [ ] **Step 4: 抽查 e2e**

Run: `cd web && npx playwright test templates.spec designs.spec`
Expected: PASS（templates/designs 是 badge 密集页）。

- [ ] **Step 5: Commit**

```bash
git add web/src/ui/labels.ts
git commit -m "feat(web): 状态徽标统一 badge-soft——labels.ts 五组映射收口"
```

### Task 2: Dashboard/Pipelines 统计卡 stats 化 + PageSkeleton 镜像 + i18n

**Files:**
- Modify: `web/src/views/Dashboard.vue`（仅 `grid grid-cols-2 md:grid-cols-4 xl:grid-cols-8` 统计栅格区）
- Modify: `web/src/views/Pipelines.vue:1-25`（4 卡区）
- Modify: `web/src/ui/PageSkeleton.vue`（cards variant）
- Modify: `web/src/i18n/zh-CN.ts`、`web/src/i18n/en-US.ts`
- Test: `web/e2e/dashboard.spec.ts`（选择器同步）

**Interfaces:**
- Produces: i18n 新节 `stats: { featureTotal, running, waitingReview, failedToday, doneToday }`（zh：功能总数/运行中/等审核/今日失败/今日完成；en：Total features/Running/Awaiting review/Failed today/Done today）。
- DOM 目标形态（两页同构）：外层保留响应式 grid（`grid grid-cols-2 md:grid-cols-4 gap-3`，Dashboard 加 `xl:grid-cols-8`），每个指标由 `card>card-body>p` 改为独立 `<div class="stat bg-base-100 shadow-sm place-items-center">`，内为 `<div class="stat-title text-xs">` + `<div class="stat-value text-2xl text-primary|text-warning|text-error">`。Dashboard 的功能状态卡 title 用 `featureStateName(k)`（已是双语），总数卡用 `t('stats.featureTotal')`；Pipelines 四卡用 `t('stats.running')` 等。**不加 stat-desc**（无新数据，YAGNI）。

- [ ] **Step 1: 先改 dashboard.spec 断言（失败先行）**

`totalCard` 定位器 `.card:has(.text-xs:text-is("功能总数"))` → `.stat:has(.stat-title:text-is("功能总数"))`；其内 `.text-2xl` → `.stat-value`。其余断言（`API 接口：1[0-9]`、`代码库：7`、审批卡、骨架 aria-label）一字不动。

- [ ] **Step 2: 跑 spec 验证失败**

Run: `cd web && npx playwright test dashboard.spec`
Expected: FAIL（`totalCard` 找不到）。

- [ ] **Step 3: i18n 双文件加 stats 节**

zh-CN.ts 与 en-US.ts 同步加 `stats` 五键（值见 Interfaces）。

- [ ] **Step 4: Dashboard.vue 统计栅格 stats 化**

按 Interfaces DOM 形态重写栅格区（`v-for features_by_state` 卡 + 总数卡）。资源/过程指标两卡（`代码库：7` 等 `<p>` 文本）保持不动。

- [ ] **Step 5: Pipelines.vue 四卡同构改造**

同形态，颜色映射保持 running=text-primary、waiting_review=text-warning、failed_today=text-error、done_today=text-primary。

- [ ] **Step 6: PageSkeleton cards variant 镜像 stat 结构**

栅格不变，占位单元改为 `<div class="stat bg-base-100 shadow-sm"><div class="skeleton h-3 w-16"></div><div class="skeleton h-8 w-12"></div></div>`。外层 `role="status"` aria-label 不动。

- [ ] **Step 7: 验证**

Run: `cd web && npm run build && npx playwright test dashboard.spec i18n.spec`
Expected: build PASS；dashboard.spec 3 例 PASS；i18n.spec PASS。

- [ ] **Step 8: Commit**

```bash
git add web/src/views/Dashboard.vue web/src/views/Pipelines.vue web/src/ui/PageSkeleton.vue web/src/i18n/zh-CN.ts web/src/i18n/en-US.ts web/e2e/dashboard.spec.ts
git commit -m "feat(web): 统计卡 stats 化——Dashboard/Pipelines 手写卡清零+骨架镜像+spec 同步"
```

### Task 3: 状态点 status 组件化（Pipelines 阶段点 + Layout LLM 点）

**Files:**
- Modify: `web/src/views/Pipelines.vue`（`dotClass` 函数与阶段点 span）
- Modify: `web/src/views/Layout.vue`（LLM 点）

**Interfaces:**
- Produces: `dotClass(p, i)` 返回值由 `bg-success`/`bg-error`/`bg-base-300`/`bg-primary animate-pulse` 改为 `status-success`/`status-error`/``（空=默认 base 色）/`status-primary animate-pulse`；span 由 `w-2 h-2 rounded-full` 改为 `status`。Layout LLM 点：`w-2 h-2 rounded-full` + `bg-success|bg-warning` → `status` + `status-success|status-warning`（就地三元，注释说明单布尔不进 labels.ts）。

- [ ] **Step 1: grep e2e**

Run: `grep -rn "rounded-full\|w-2 h-2\|dotClass\|bg-success" web/e2e/*.ts`
Expected: 无命中（若命中，该处 DOM 冻结）。

- [ ] **Step 2: 改两处状态点**（形态见 Interfaces，`:title` 保留）

- [ ] **Step 3: 验证**

Run: `cd web && npm run build && npx playwright test workflow-pause.spec navigation.spec`
Expected: PASS。

- [ ] **Step 4: Commit**

```bash
git add web/src/views/Pipelines.vue web/src/views/Layout.vue
git commit -m "feat(web): 状态点 status 组件化——流水线阶段点与 LLM 连接点"
```

### Task 4: Layout drawer 响应式

**Files:**
- Modify: `web/src/views/Layout.vue`（模板骨架重排，script 仅加 drawer 开合状态）
- Modify: `web/src/i18n/zh-CN.ts`、`web/src/i18n/en-US.ts`（`common.openNav`：zh 打开导航 / en Open navigation）

**Interfaces:**
- Produces: 模板骨架（红色部分全部保留原元素/属性）：

```
<div class="drawer lg:drawer-open">
  <input id="nav-drawer" type="checkbox" class="drawer-toggle" v-model="drawerOpen" />
  <div class="drawer-content flex flex-col min-h-screen">
    <header class="h-14 ...(原 class 全保留)"> 左侧加 <label for="nav-drawer" class="btn btn-ghost btn-sm lg:hidden" :aria-label="t('common.openNav')">☰</label>，其余不动 </header>
    <main id="main" class="flex-1 overflow-y-auto p-6 bg-base-200"> 原样（含 :key 重挂逻辑） </main>
  </div>
  <div class="drawer-side z-40">
    <label for="nav-drawer" class="drawer-overlay" aria-hidden="true"></label>
    <aside class="w-56 ... 原 class"> logo 行 + <nav class="menu ..." aria-label="主导航"> 原样 </aside>
  </div>
</div>
```

- 冻结清单（e2e）：`<header>` 元素及其内 `span.font-semibold`、`select.w-20`、用户名 span；`nav aria-label="主导航"` 与其 `a` 结构；`#main` id；skip-link。
- 行为：路由变化（`watch(route)`）时 `drawerOpen=false`（移动端选菜单即收起；桌面端 checkbox 不影响常驻）。

- [ ] **Step 1: 重排模板**（按 Interfaces 骨架；script 加 `const drawerOpen = ref(false)` + watch；删除原根 `min-h-screen flex` 双栏布局）

- [ ] **Step 2: i18n 加键**（common.openNav 双文件）

- [ ] **Step 3: 验证桌面 e2e 全绿**

Run: `cd web && npm run build && npx playwright test navigation.spec auth.spec i18n.spec rbac.spec`
Expected: 全 PASS（≥lg 视口下侧栏常驻，所有既有定位器命中）。

- [ ] **Step 4: 验证移动端开合（新增断言，TDD）**

在 `web/e2e/navigation.spec.ts` 追加一例：`page.setViewportSize({width:375,height:812})` → 断言 `getByRole('navigation',{name:'主导航'})` 不可见 → 点 `☰` label → 可见 → 点首个菜单链接 → 断言抽屉收起（navigation 回不可见）且路由已切换。

Run: `cd web && npx playwright test navigation.spec`
Expected: 新例 PASS，旧例不回归。

- [ ] **Step 5: Commit**

```bash
git add web/src/views/Layout.vue web/src/i18n/zh-CN.ts web/src/i18n/en-US.ts web/e2e/navigation.spec.ts
git commit -m "feat(web): Layout drawer 响应式——<lg 抽屉导航+路由自动收起+移动端 e2e"
```

### Task 5: 详情页 breadcrumbs

**Files:**
- Modify: `web/src/views/FeatureDetail.vue`（头部卡上方）
- Modify: `web/src/views/PipelineDetail.vue`（头部卡上方）

**Interfaces:**
- Produces: 两页 `v-else` 内容区最前插入：

```
<div class="breadcrumbs breadcrumbs-text-sm mb-3">
  <ul>
    <li><router-link to="/features">{{ t('menu.features') }}</router-link></li>
    <li class="opacity-60">#{{ feature.id }} {{ feature.title }}</li>
  </ul>
</div>
```

PipelineDetail 同构（`/pipelines` + `t('menu.pipelines')` + `#{{ pipeline.id }}`）。原头部卡（`h3`/badge/chips）不动——`getByRole('heading')` 红线。NotFound/Error 分支不加（无上下文对象）。

- [ ] **Step 1: grep e2e 头部断言**

Run: `grep -rn "heading\|breadcrumbs" web/e2e/feature-detail.spec.ts web/e2e/confirm-dialog.spec.ts web/e2e/workflow-pause.spec.ts`
Expected: heading 断言所在元素结构保持（只在上方插入新节点，不动 h3）。

- [ ] **Step 2: 两页插入 breadcrumbs**（i18n 复用既有 `menu.features`/`menu.pipelines`，零新键；两页 script 需确认已解构 `t`，缺则补）

- [ ] **Step 3: 验证**

Run: `cd web && npm run build && npx playwright test feature-detail.spec confirm-dialog.spec workflow-pause.spec`
Expected: PASS。

- [ ] **Step 4: Commit**

```bash
git add web/src/views/FeatureDetail.vue web/src/views/PipelineDetail.vue
git commit -m "feat(web): 详情页 breadcrumbs——功能/流水线层级导航替代散落返回"
```

### Task 6: DataTable overflow/空态收敛 + 小范围 tooltip

**Files:**
- Modify: `web/src/ui/DataTable.vue`（table 外包一层）
- Modify: `web/src/views/Plugins.vue`（空态进 #empty，若其为 DataTable 使用方）
- Modify: `web/src/views/Repos.vue`（「更多 ▾」dropdown 触发器、截断徽标）

**Interfaces:**
- Produces: DataTable 卡内 `<div class="overflow-x-auto"><table class="table table-zebra ...">…</table></div>`（table class 不变）；tooltip 形态 `<div class="tooltip tooltip-left" :data-tip="...">原控件</div>`，仅限 Repos.vue 的「更多 ▾」按钮（data-tip=更多操作）与行内截断列（branch/commit 徽标，data-tip=全量值）。APIs/TestCases 文本按钮不动（裁定 E2）。

- [ ] **Step 1: grep 页面手写 overflow 与空态副本**

Run: `grep -rn "overflow-x-auto" web/src/views/ | grep -v Layout；grep -rn "colspan" web/src/views/Plugins.vue`
Expected: 列出页面级 overflow 副本（Projects/APIs 等）——删除页面副本（DataTable 内置后冗余）；Plugins 空态改用 `#empty` 插槽（若 Plugins 不走 DataTable 则记录跳过）。

- [ ] **Step 2: DataTable 包 overflow-x-auto + 页面副本清理 + Repos tooltip**

- [ ] **Step 3: 验证**

Run: `cd web && npm run build && npx playwright test data-table.spec apis.spec code-browser.spec`
Expected: PASS（join 搜索与 td:nth-child 红线未破）。

- [ ] **Step 4: Commit**

```bash
git add web/src/ui/DataTable.vue web/src/views/Plugins.vue web/src/views/Repos.vue web/src/views/Projects.vue web/src/views/APIs.vue
git commit -m "feat(web): DataTable 内置横向滚动+空态收口；Repos 微控件 tooltip"
```

### Task 7: 全量回归

**Files:** 无新改动（只验证）。

- [ ] **Step 1: 全量 e2e**

Run: `cd web && npm run build && npx playwright test`
Expected: 17 个 spec 文件全绿（audit/auth/apis/code-browser/confirm-dialog/dashboard/data-table/designs/feature-detail/form-validation/i18n/navigation/perception/rbac/templates/workflow-pause）。

- [ ] **Step 2: 更新 spec 状态**

`docs/specs/2026-11-12-daisyui-component-adoption-spec.md` 状态行 Draft v1 → Implemented(P0+P1)；§4 表格 timeline 行标注「降级 P2：无阶段时间戳数据（裁定 E1）」。

- [ ] **Step 3: Commit**

```bash
git add docs/specs/2026-11-12-daisyui-component-adoption-spec.md
git commit -m "docs(specs): daisyUI 采用 spec P0+P1 落地回写"
```
