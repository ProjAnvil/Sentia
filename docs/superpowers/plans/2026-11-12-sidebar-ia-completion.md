# Sidebar IA spec 完结（P2+遗留+测试补强）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 完结 sidebar IA spec 全部剩余项：P2 功能（flyout/md 渲染/知识库搜索）、§14 遗留（缺陷自动联动/孤儿级联/feature 必选/i18n 债）、单元测试体系（Go 覆盖率+web vitest）、e2e 补强。Chat 归属与主页改版为评估项——结论写入 spec，不做代码。

**Architecture:** 全部增量改造，复用既有范式（errcode/labels/i18n/DataTable/SDD gate）。vitest 为 devDependency（零运行时依赖）。

**Tech Stack:** Go fiber+GORM、Vue 3+daisyUI、vitest（新 devDep）、Playwright。

**Spec:** `docs/specs/2026-11-12-sidebar-ia-restructure-spec.md`（§9 P2/§11 自动联动/§14）

## Global Constraints

- 新错误码必须注册（codes.go+测试+词典+门禁同步）。
- 新注释/错误串英文；新 UI 文案 i18n 双侧。
- e2e 保形红线（nav aria-label/label[for]/header 标题/<lg 抽屉）持续有效。
- 每任务 `go test ./...` + 对应 e2e 绿；U9/U10 全量×2。

## Review Focus

1. 自动联动去重键正确性（同 run 同 case 不重复；verified 重开路径）→ U1 单测覆盖全矩阵。
2. 级联误伤（DeleteFeature 级联 defects 但不动 test_cases——边界清晰）→ U2 单测。
3. vitest 零运行时影响（仅 devDep+独立脚本，不进 vite build 产物）→ U7 build 产物 diff 验证。
4. 覆盖率目标可达性（基线数据驱动补测，不为数字写空测试）→ U8 覆盖率断言只统计非测试文件。
5. flyout 可访问性（键盘/触屏退化路径——P2 简化为 hover+focus，Esc 关闭）→ U5 e2e。

---

### Task 1: 缺陷自动联动（spec §11 P1）

**Files:** Modify `internal/store/agent.go` 或 pipeline 测试落库处（测试结果写入点——grep 测试结果落库函数）、`internal/store/defects.go`（UpsertAutoDefect）、单测。
**Interfaces:** pipeline 测试阶段 fail 结果落库时：以 `(pipeline_run_id, test_case_id)` 查 defect——存在且非 verified/wont_fix → 不动；存在且 verified → 重开 open+事件；不存在 → 创建（source=pipeline、severity=major、title=`[自动] 用例 {case名} 失败`、feature_id/repo_id 取自 pipeline、复现三段取测试结果）。幂等：同 run 重放不重复建。单测矩阵：新建/去重/重开/同 run 重放。

- [ ] 落库点接入+UpsertAutoDefect+单测矩阵 → `go test ./...` → commit `feat(defect): 流水线测试失败自动建缺陷——去重键+verified 重开`

### Task 2: 孤儿级联（defects）+feature 必选

**Files:** Modify `internal/store/entities.go`（DeleteFeature 级联 defects——照 FeatureRepo/SystemRequirement 先例；test_cases 维持不级联）、`internal/server/defects.go`（创建/编辑 feature_id 必填校验 VALIDATION_INVALID_PARAM）、单测。
**Interfaces:** 级联删除断言（删 feature → defects 随删、test_cases 留存）；feature_id=0 创建 → 400 断码。

- [ ] 级联+校验+单测 → `go test ./...` → commit `feat(defect): feature 删除级联缺陷+创建必选关联 feature`

### Task 3: i18n 债清偿（Templates/Org 旧 tab/缺陷页硬编码）

**Files:** Modify `web/src/views/Templates.vue`、`Org.vue`、`Defects.vue`、`DefectDetail.vue`、i18n 双文件。
**Interfaces:** 全部用户可见硬编码 zh 文案抽键（tpl.*、org.usersTab/matrixTab、defect 页剩余）；zh 值保持原文（e2e 断言不破）；双侧同键集；`npx playwright test templates.spec defect.spec org-menuvis.spec` 绿+i18n.spec。

- [ ] 抽键+双侧+回归 → commit `feat(i18n): IA 遗留文案抽键——Templates/Org/缺陷页`

### Task 4: flyout（rail 态手风琴悬停展开）

**Files:** Modify `web/src/views/Layout.vue`。
**Interfaces:** rail 态（isRail && ≥lg）下 design/materials 手风琴：hover/focus 父图标 → daisyUI `dropdown dropdown-end`（或 hover CSS）弹出子菜单面板（绝对定位，Esc/外点关闭）；非 rail 态维持手风琴不变；键盘可达（focus-within）。e2e：rail 收起 → hover 设计管理 → 子项可见可点 → 点击导航+面板关闭。

- [ ] flyout+e2e → commit `feat(web): rail 态子菜单 flyout——悬停/聚焦弹出`

### Task 5: 知识库升级（md 渲染+搜索）

**Files:** Modify `web/src/views/KnowledgeBase.vue`（复用 S8 `markdown.ts` 渲染四件套；顶部搜索框 client-side 过滤 repo 名/kind/内容 includes；全部 repo 平铺=默认聚合视图已跨库）。
**Interfaces:** md 渲染替换 pre（XSS-safe markdown.ts）；搜索过滤纯前端；空结果态。e2e：渲染断言（md 标题成 h1/h2）、搜索过滤断言。

- [ ] 渲染+搜索+e2e → commit `feat(web): 知识库 md 渲染+跨库搜索`

### Task 6: vitest 引入+纯函数单测

**Files:** Create `web/vitest.config.ts`、`web/src/ui/__tests__/*.spec.ts`；Modify `web/package.json`（devDep vitest+script test:unit）。
**Interfaces:** 覆盖纯函数：markdown.ts（全语法+XSS 用例）、labels.ts（defect/feature/tpl helper 双语）、icons.ts（28 名+降级）、specGroups.ts、jump.ts、diff.ts、format.ts。`npm run test:unit` 绿；`npm run build` 产物与引入前逐字节一致（dist 不变——vitest 不进构建）。

- [ ] vitest+用例+wiring → commit `test(web): vitest 单测体系——纯函数覆盖`

### Task 7: Go 覆盖率基线+新模块补测

**Files:** Modify Makefile（`cover` target：`go test -coverprofile` + 输出各包百分比）；补测文件（defects/menu_visibility/kb 聚合/system_requirements store 函数——按覆盖率缺口）。
**Interfaces:** 基线报告进 task report；新模块（S6-S11 新增 store/server 函数）语句覆盖 ≥70%；`make cover` 可复跑。不为凑数写空断言测试。

- [ ] 基线+补测+Makefile → `go test ./...` → commit `test(go): 新模块覆盖率补强+make cover`

### Task 8: e2e 补强（新功能薄面）

**Files:** Modify/Create `web/e2e/`（defect 自动联动例：e2e 无 LLM——联动触发需 pipeline 测试 fail……e2e 环境无法跑真 pipeline。改为：自动联动 Go 集成测已覆盖（U1），e2e 侧补来源=pipeline 的缺陷展示路径：直接 seed 一条 source=pipeline 缺陷 → 详情页 chip 断言；知识库搜索例（U5 已带）；flyout 例（U4 已带）；剩余薄面：菜单可见性 reset 后恢复、知识库跨库过滤、缺陷 wont_fix admin 重开 UI）。
- [ ] 补 4-6 例 → commit `test(e2e): IA 完结补强——pipeline 来源缺陷/重开/知识库搜索`

### Task 9: 终局回归+评估结论+spec 回写

- [ ] `go test ./...` + `make lint-error-codes` + `make cover` + `npm run test:unit` + `npx playwright test` 全量 ×2 双绿
- [ ] spec §9 P2 勾稽+§14 逐条销项（已完成项改「已清偿」，保留项注明）；Chat 归属评估结论（维持主菜单——独立问答心智，知识库 tab 化收益低）；主页改版结论（现 Dashboard 已承载概览，改版随 M2 gate 待办区随行）
- [ ] dist 重建+commit `chore: sidebar IA spec 完结——终局回归+spec 销项`
