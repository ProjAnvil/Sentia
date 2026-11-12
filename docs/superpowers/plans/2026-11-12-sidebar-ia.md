# Sidebar IA 重构（P0+P1）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 落地 sidebar IA spec 的 P0（菜单重组+物料管理+角色）与 P1（系统需求/知识库/缺陷管理/菜单可见性/模板编辑器/执行 tab）。P2 不做（spec §9 无验收）。

**Architecture:** menu_registry Group 扩值分组；VisibleMenus 推导链不动（deny-only 覆盖仅 P1 T11 追加）；前端 Layout 二级渲染+collapse rail；新功能全部走既有范式（DataTable/四态详情/errcode/i18n 单源）。

**Tech Stack:** Go fiber+GORM、Vue 3+daisyUI 5、vue-i18n、Playwright。

**Spec:** `docs/specs/2026-11-12-sidebar-ia-restructure-spec.md`（§2 结构/§3 后端/§4 执行嵌入/§5 新页/§6 交互/§7 e2e 红线/§8 模板/§11 缺陷/§12 可见性）

## Global Constraints

- e2e 授权改写仅限 spec §7 清单；`nav aria-label="主导航"`、`header span.font-semibold`、`label[for="nav-drawer"]`、<lg 抽屉行为（checkbox/route 收起/同路由收起）保形。
- MenuRegistry 禁止加 allowed 字段（RBAC v2 DR1）；VisibleMenus 推导链 T11 前零改动。
- 新错误码必须注册（codes.go+errcode_test 完整性清单+zh/en 词典+lint 计数）——T9 扩 2 码。
- i18n：新文案一律 zh-CN/en-US 双侧同键集；menuLabel/labels.ts 单源。
- 菜单结构只由 seed 管理（D11）；dev 物料写权限收窄已在 spec D4 批准。
- 每任务：`go test ./...` 全绿 + 触及 web 跑对应 e2e；commit 前缀 feat/refactor/chore/test 对齐仓库风格。

## Review Focus

1. **seed 幂等**（SeedMenuRegistryOnly 重复启动不重不漏；Group size 迁移）→ T1 单测/重启验证。
2. **二级渲染破坏 nav a 顺序断言**（分组标签须为非链接 li）→ T5 navigation.spec 同步+保形核查。
3. **VisibleMenus 追加 hidden 后空表=现状**（T11 兼容性）→ 专测空覆盖表行为不变+rbac.spec 全过。
4. **i18n 键单侧缺失** → 每任务双语 diff；i18n.spec 回归。
5. **缺陷状态机非法流转**（服务端拒+码）→ T9 sentinel+T10 e2e 流转全路径。

---

### Task 1: 后端 menu_registry/角色/物料 P0 重组

**Files:** Modify `internal/model/types.go`（MenuRegistry.Group size:16→32）、`internal/store/store.go`（seed）、`internal/store/auth.go`（如 groups seed 需要）
**Interfaces:** Group 新值域：`main.flow|main.design|main.materials|settings.ai|settings.env`+保留 `main/settings` 兼容。Seed 更新：dashboard `enabled=false`；sprints/features/releases label 英文更名（Sprints/Features/Releases 不变——DB 英文基准，中文名走 menuLabel 字典 T4）；apis/redis-keys/enum-designs/database-designs → Group=main.design（Sort 组内 1-4）；projects/repos/databases 三行 → Group=main.materials、RequiredAction=material:write、Scope=global；llm/plugins/templates → Group=settings.ai；probes/org/audit → settings.env。新角色：role_matrix seed `material:write`（admin/project_admin true 其余 false）+`groups_` 增 project_admin 内置组。服务端写校验点（projects 的 org:write、repos/databases 的 entity:write）切 material:write。
- [ ] Group 扩容迁移（AutoMigrate size 变更 SQLite 兼容性验证；不行则 ALTER）
- [ ] seed 更新（幂等：SeedMenuRegistryOnly upsert 语义不变）+ 角色/矩阵
- [ ] `go test ./...`；新增 store 单测：重启后 seed 幂等（二次 Seed 断言行数与值）
- [ ] Commit `feat(rbac): 菜单注册表分组扩值+物料管理域 material:write+project_admin 角色`

### Task 2: Icon 组件（内联 svg 子集）

**Files:** Create `web/src/ui/Icon.vue`、`web/src/ui/icons.ts`
**Interfaces:** `Icon.vue` props `name:string, size?:number=18, strokeWidth?:number=2`；icons.ts 注册表 ~28 项（spec §2 图标全集：hexagon/milestone/clipboard-list/layers/flask-conical/rocket/workflow/braces/database-zap/database/list-tree/book-open/boxes/folder-kanban/git-branch/server/message-square/settings/languages/circle-user-round/log-out/panel-left-close/panel-left-open/bug/chevrons-up-down/drafting-compass/bot），svg path 取 lucide（stroke 风格，fill=none stroke=currentColor）。零新依赖。
- [ ] 组件+注册表+按 spec 清单核名
- [ ] `npm run build`；Storybook 无——在 Login 页或临时占位无消费也可（T3 即消费）
- [ ] Commit `feat(web): Icon 组件——lucide 对齐内联 svg 子集（零依赖）`

### Task 3: Layout 二级渲染+collapse rail+底部区+路由 redirect

**Files:** Modify `web/src/views/Layout.vue`、`web/src/router.ts`、`web/src/views/Settings.vue`、`web/src/stores/auth.ts`（mainMenus 分组透传 Group）
**Interfaces:**
- 路由：新增 `/materials/projects|repos|databases`（复用 Projects/Repos/Databases 组件）；旧 `/settings/{projects,repos,databases}` redirect 至对应 /materials/*；Settings SECTION_PATHS 删三键+FALLBACK 同步。
- Layout：顶部区=[logo svg→/ aria-label=Sentia 首页][项目切换 dropdown 移入][collapse 按钮 hidden <lg]；nav 按 Group 分组渲染（`li.menu-title` 非链接分组标签；设计管理/物料管理=手风琴 collapse 子菜单，展开态 localStorage `sentia_menu_open`）；rail：≥lg `isRail ? w-16 : w-56`（localStorage `sentia_sidebar_collapsed`+Ctrl/Cmd+B；rail 态 tooltip+sr-only）；底部固定区=设置 link+语言 select.w-20+用户行（头像图标+名+登出）。
- MENU_PATHS 增 materials 三键+knowledge-base/system-requirements/defects 占位（P1 任务的组件未上前不渲染——菜单 key 过滤：未注册路由不显示，或 P0 就不加这三个 key 的显示）。
- header 瘦身：保留 ☰(lg:hidden)+`span.font-semibold` 标题+LLM/AI 入口；项目 dropdown/组切换/语言/用户名/登出从 header 移除（组切换 dropdown 并入用户行或项目区——读现实现择最小改）。
- [ ] 实现+`npm run build`
- [ ] `npx playwright test navigation.spec`——预期 FAIL（授权改写归 T5；本任务先保 build）
- [ ] Commit `feat(web): sidebar IA 重组——分组二级菜单+collapse rail+底部区+物料路由`

### Task 4: i18n menu.*/group.* 全量

**Files:** Modify `web/src/i18n/zh-CN.ts`、`en-US.ts`、`web/src/ui/labels.ts`（menuLabel 字典新键）
**Interfaces:** 新键：`menu.group.flow/design/materials/env`（研发流程/设计管理/物料管理/组织与环境；en Flow/Design/Materials/Org & Env）、`menu.design`（设计管理 Design）、`menu.materials`（物料管理 Materials）、`menu.knowledge-base`（知识库 Knowledge Base）、`menu.system-requirements`（系统需求 System Requirements）、`menu.defects`（缺陷管理 Defects）、`group.project_admin`（项目管理 Project Admin）；`menu.sprints` zh 值改「版本规划」、`menu.features` zh 值改「业务需求」（en 不变 Sprints/Features——或 en 也换？spec §2 定 en: Sprints/Features 保持，因 DB label 英文基准即此）。
- [ ] 双侧同键集+zh 改值
- [ ] `npx playwright test i18n.spec`（预期本任务仍绿——i18n.spec 断言菜单 en Features/Pipelines 不变）
- [ ] Commit `feat(i18n): 菜单重组词条——分组/新菜单/更名双语`

### Task 5: e2e P0 同步+全量回归（P0 验收）

**Files:** Modify `web/e2e/navigation.spec.ts`、`rbac.spec.ts`、`i18n.spec.ts`、`auth.spec.ts`；Create 无
**Interfaces:** 按 spec §7：navigation 菜单文案断言更新（迭代→版本规划等+dashboard 首链接断言删除+分组结构断言）；rbac 项目切换器去 header 前缀；i18n 语言 select `header`→`aside`；auth 用户名 `header` containsText→`getByText`。新增用例：rail 收起/展开（localStorage 持久化+Ctrl+B）、手风琴子菜单展开收起、物料管理组对 dev 隐藏/project_admin 可见（page.request /api/menus 断言——authHeaders 模式）、logo 点击回 /。
- [ ] 四 spec 改写+新增用例
- [ ] `npx playwright test` 全量绿 + `go test ./...` 绿
- [ ] Commit `test(e2e): sidebar IA P0 同步——四 spec 改写+rail/手风琴/物料可见性用例`

### Task 6: 系统需求页+执行 tab+/pipelines redirect

**Files:** Create `web/src/views/SystemRequirements.vue`；Modify `internal/server/server.go`（GET /system-requirements）、`web/src/views/FeatureDetail.vue`（执行 tab）、`web/src/router.ts`（/system-requirements+/pipelines redirect）、`internal/store/store.go`（seed：system-requirements+knowledge-base+defects 菜单行 knowledge-base/defects 留 enabled=false 待 T7/T9 开——或 T6 只加 system-requirements 行）
**Interfaces:** 后端：`GET /system-requirements?project_id=&feature_id=`（Join features/repos；返回 FeatureTitle/RepoName/SR/SourceReqTitle/spec_versions/running_pipelines 计数；errcode 出口）。前端页：DataTable（spec §5 列）+「执行中」筛选视图（query view=executions 显示在跑 pipeline 聚合）+行点击→`/features/:id?tab=sysreq`。FeatureDetail：新增「执行 Executions」tab（该 feature pipelines 列表：#id/分支/阶段点/状态 badge/时间；行点击→/pipelines/:id；新建入口 btn）。路由：`/pipelines` redirect `/system-requirements?view=executions`；`/pipelines/new`、`/pipelines/:id` 保留。菜单 seed：system-requirements 行（Group=main.flow、feature:read、project）。
- [ ] 后端端点+单测（errcode 断言）
- [ ] 前端页+tab+redirect；`go test ./...`+`npx playwright test navigation.spec workflow-pause.spec pipelines.spec feature-detail.spec`
- [ ] Commit `feat(web): 系统需求页+Feature 执行 tab——pipelines 视图迁移`

### Task 7: 知识库页

**Files:** Create `web/src/views/KnowledgeBase.vue`；Modify `internal/server/server.go`（GET /kb 聚合或前端并发复用 /repos/:id/kb——采后端聚合端点 `GET /kb?project_id=` 返回 repo 分组）、`web/src/router.ts`、seed（knowledge-base 行 enabled=true）
**Interfaces:** 页面：左 repo 列表（menu 或 list）+右四件套 tabs（README/SUMMARY/ARCHITECTURE/FILE_INDEX）md 渲染（轻量 md→html：采现有依赖？无 md 渲染依赖——裁定：`pre` 白文本展示 P1 最小（与 Repos KB modal 同体验）+标题/链接增强 P2；不引 md 包——spec §5 说「md 渲染（复用 Shiki/或轻量 md）」——Shiki 只高亮代码。最小实现：保持 modal 同款 pre 展示但成页面）。空态「对代码库执行感知索引」+跳转 Repos。
- [ ] 聚合端点+页面+路由+seed enable
- [ ] e2e：knowledge-base 两态（demo 有 KB 数据？查 demo seed——无则空态断言）
- [ ] Commit `feat(web): 知识库页——repo 分组四件套浏览`

### Task 8: 模板 md 编辑器

**Files:** Modify `web/src/views/Templates.vue`
**Interfaces:** 编辑 AppModal 升级为宽模态（max-w-5xl）左右分栏：左 textarea（等宽字体）右实时预览（预览渲染：最小 md——**同 T7 裁定用 pre**？模板是 md 源码，预览需求真实。采轻量手写 md 渲染器（标题/列表/代码块/变量高亮 ~60 行 util）零依赖）；保存即新版本（现有 PUT 机制不动）；变量占位符清单（五 kind 各自变量表——从模板系统取真实变量名）；diff 视图对比上一版本（复用 DiffView 组件）。只读角色（!entity:write）仅预览。
- [ ] 编辑器+预览 util+变量清单+diff
- [ ] `npx playwright test templates.spec`
- [ ] Commit `feat(web): 模板 md 编辑器——左右分栏实时预览+版本 diff+变量清单`

### Task 9: 缺陷管理后端

**Files:** Modify `internal/model/types.go`（Defect/DefectEvent）、`internal/store/`（defects.go CRUD+状态机 sentinel）、`internal/server/server.go`（路由）、`internal/errcode/codes.go`+测试、seed（defects 菜单行 enabled=true+defect:write 矩阵）
**Interfaces:** 表：`defects`(id/title/severity[blocker|major|minor]/status[open|in_progress|fixed|verified|wont_fix]/source[manual]/feature_id/repo_id/description/preconditions/steps/expected/created_by/created_at) + `defect_events`(defect_id/from_status/to_status/actor/at)。API：GET/POST /defects、GET/PUT /defects/:id、POST /defects/:id/transition{to}、GET /defects/:id/events。状态机 sentinel `ErrDefectStateInvalid` 挂 `DEFECT_STATE_INVALID`（409）；`DEFECT_NOT_FOUND`（404）；errcode 注册表 48→50（测试完整性清单+词典同步归 T10——**T9 内必须同步 codes 测试**，词典 T10）。defect:write：testing/development/admin true。P1 自动联动（pipeline fail 建缺陷）**不在本 plan**（spec §11 P1 第二段实为 P1.5——裁定：随工作流 HITL 另办，此处仅表结构预留 pipeline_run_id/test_case_id 列）。
- [ ] 模型+store+路由+errcode+seed；单测（CRUD+非法流转 409 断码+not found 404）
- [ ] `go test ./...`+`make lint-error-codes`
- [ ] Commit `feat(defect): 缺陷管理后端——表/CRUD/状态机/事件流+DEFECT 码×2`

### Task 10: 缺陷前端+词典同步

**Files:** Create `web/src/views/Defects.vue`、`web/src/views/DefectDetail.vue`；Modify `web/src/ui/labels.ts`（defectSeverity*/defectStatus*）、`web/src/router.ts`、i18n 双文件（menu.defects+defect.* 全套+err.DEFECT_* 两码词条）
**Interfaces:** 列表（spec §11：列/筛选/badge 色/新建 defect:write）；详情页（四态+breadcrumbs+header card 双 badge+关联 chip+流转按钮组+状态历史列表+AppModal 编辑）。e2e defect.spec.ts 五例（spec §11）。
- [ ] 两页+labels+i18n（词典补 DEFECT 两码）
- [ ] `npx playwright test defect.spec`（新）+全量
- [ ] Commit `feat(web): 缺陷管理前端——列表/详情/状态流转+i18n`

### Task 11: 菜单可见性管理

**Files:** Modify `internal/model/types.go`（MenuVisibility）、`internal/store/auth.go`（VisibleMenus 追加+IsMenuHidden admin 豁免）、`internal/server/server.go`（GET/PUT/DELETE /menu-visibility matrix:write+审计 menuvis.update）、`web/src/views/Org.vue`（第三 tab）
**Interfaces:** spec §12 全量：deny-only 表(role,menu_key,hidden)、三态 checkbox（派生不可见 disabled+title）、逐 cell PUT/DELETE+toast 回滚、「恢复全部默认」+confirmDialog、admin×org 锁定。e2e：空表 rbac.spec 不变+新增隐藏→重登→/api/menus 不含+深链重定向用例。
- [ ] 后端（VisibleMenus 兼容性单测：空表行为逐菜单与改前一致）
- [ ] Org tab+交互+e2e
- [ ] `go test ./...`+`npx playwright test rbac.spec`+新用例
- [ ] Commit `feat(rbac): 菜单可见性管理——deny-only 覆盖+Org 勾选矩阵`

### Task 12: 终局回归+spec 回写+dist

- [ ] `go test ./...`+`make lint-error-codes`+`cd web && npx playwright test` 全量双绿×2 遍（防 flake）
- [ ] spec 状态行→Implemented (P0+P1) 2026-11-12；§9 P1 验收勾稽；偏差回写（T7 pre 展示裁定/T9 自动联动另办等）
- [ ] dist 重建 commit+plan/spec 入库
- [ ] Commit `chore: sidebar IA P0+P1 终局回归+spec 回写`
