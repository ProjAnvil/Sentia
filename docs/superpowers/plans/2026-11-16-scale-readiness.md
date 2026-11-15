# 规模化就绪 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 百仓标尺下三列表服务端分页+过滤、RepoPicker 统一选择器、列表 URL 状态与可见页轮询。

**Architecture:** 渐进 envelope(带分页参数才换形状,零破坏)复用 audit keyset 先例;DataTable 加 server 模式复用 PaginationBar;RepoPicker 吃服务端 q/project_id load-more。

**Tech Stack:** Go fiber+GORM SQLite;Vue3+daisyUI 5+vue-i18n;vitest+Playwright。

**Spec:** docs/specs/2026-11-16-scale-readiness-spec.md(v1;执行者必读)

## Global Constraints

- **红绿测试**:每任务先写失败测试(跑出 RED 输出)再实现(GREEN)——用户硬性要求,报告须附 RED/GREEN 证据。
- 注释英文;新文案全进双语词典(parity 门禁);e2e aria/role 禁 data-testid;`npx vitest` 必须在 web/ 下跑。
- Go 测试 store.OpenPlain;分页参数缺省=旧形状零破坏(既有调用点不切换的必须仍绿)。
- modern-web-guidance 落点(D6):checkbox 原生+label 嵌套+indeterminate;table wrapper `role=region tabindex=0 aria-label`;summary `aria-live=polite`。

### Task 9: 跨平台硬化(GOOS=windows 门禁)

**Files:**
- Modify: `internal/scvrun/*.go`(unix syscall 拆 build tag;Windows 侧降级)、`Makefile`(build-windows target)、其余审计命中点
- Test: `internal/scvrun/platform_test.go`(降级语义)+ 既有套

**Interfaces:** `GOOS=windows go build ./...` 全仓通过;`make build-windows` 门禁;scvrun Windows 构建产物=Detect 找不到二进制→ENV_INCOMPLETE 既有降级路径,unix 行为零变化。审计清单落报告:os.UserHomeDir 全替换裸 HOME、exec 命令三端参数化(mklink/git/scv)、长路径 `\\?\`(文件 API+MCP 读)、CRLF 敏感点、盘符绝对路径。

- [ ] RED:platform 降级测试(Windows 构建语义用 build-tag 文件注入测试)+ `GOOS=windows go build ./...` 失败证据(修前)。
- [ ] GREEN:拆分+修复+审计项。
- [ ] `go test ./... && GOOS=windows go build ./... && make build-windows`。
- [ ] Commit `feat(scvrun): cross-platform build tags + windows build gate (user ruling 11-16)`。


1. envelope 双形状误判(无参=数组/有参=对象)——消费方与 e2e 全量兜底 — 测试进 T1/T2。
2. 过滤变化未重置 page=1(深页过滤成空) — T4/T7 测试。
3. RepoPicker chips 跨页跨过滤丢选(load-more 重置 modelValue) — T5 测试。
4. adopt 仍扫全表(page-rows-change 未接) — T4 测试(请求计数)。
5. project_id=0 与缺省语义漂移(未挂仓可见性) — T1 测试。

---

### Task 1: GET /repos 分页 envelope + q + structure_status

**Files:**
- Modify: `internal/store/entities.go`(ListRepos 扩展:q LIKE+分页+计数)、`internal/server/server.go:375`(handleListRepos envelope 分派;structure_status 按 spec §6.2 候选窗法,复杂即降级 P1 并记录)
- Test: `internal/server/repos_page_test.go`(新建)

**Interfaces:**
- Produces: `GET /repos?page&size&q&project_id&structure_status` → 任一分页参数出现即 `{items,total,page,size}`;否则裸数组。`store.ListReposPage(projectID int64, q string, page, size int) ([]model.Repo, int64, error)`(q=name/URL LIKE;page 1 起;size clamp 1..200 默认 50;updated_at DESC)。

- [ ] Step 1 RED:table test 断言 envelope 形状/q 命中/计数/project_id=0 含未挂仓/size clamp/page 越界空 items/无参数=裸数组——跑出失败。
- [ ] Step 2 GREEN:实现 store+handler。
- [ ] Step 3 `go test ./internal/server/ ./internal/store/` 全绿。
- [ ] Step 4 Commit `feat(server): paginated /repos envelope with q + structure_status filter (D1)`。

### Task 2: defects/features 分页 envelope

**Files:** `internal/store`(两 List 扩展)、`internal/server/server.go`(两 handler)
- Test: `internal/server/list_page_test.go`

**Interfaces:** `GET /defects?q&status&severity&feature_id&page&size`、`GET /features?q&status&page&size` 同 envelope 法;`store.ListDefectsPage/ListFeaturesPage`。

- [ ] RED:两端点 table test(envelope/q/status 过滤/计数/无参旧状)。
- [ ] GREEN 实现。
- [ ] `go test ./internal/server/ ./internal/store/`。
- [ ] Commit `feat(server): paginated /defects and /features envelopes (D1)`。

### Task 3: DataTable server 模式

**Files:** `web/src/ui/DataTable.vue`、`web/src/ui/PaginationBar.vue`(如需 total 透传)
- Test: `web/src/ui/__tests__/DataTable.server.spec.ts`

**Interfaces:**
- Produces: props 增 `mode?:'client'|'server'`、`total?:number`、`serverLoading?:boolean`;emit 增 `request-change {page,pageSize}`、`page-rows-change rows[]`;server 模式禁用内部切片/keyword 过滤(行原样),PaginationBar 由 total 驱动;翻页不清行(仅 pager spinner);summary 外层 aria-live=polite;表格 wrapper `role=region tabindex=0 :aria-label`。

- [ ] RED:vitest 断言 request-change/不清行/page-rows-change/summary 播报。
- [ ] GREEN 实现;client 模式行为零变化(既有 DataTable spec 全绿)。
- [ ] `npx vitest run && npm run build`。
- [ ] Commit `feat(web): DataTable server mode with page-rows-change (D2/D6)`。

### Task 4: Repos 页 server 化 + 过滤条 + URL 同步 + 可见页 adopt

**Files:** `web/src/views/Repos.vue`、词典双侧
- Test: `web/src/views/__tests__/Repos.page.spec.ts`

**Interfaces:** Consumes T1/T3。过滤条=toolbar 左 `join`(debounce q+项目 select+结构状态 select);URL `?page&q&status` 双向(router.replace;过滤变→page=1;与 ?project= 合并;?keyword&focus 消费即焚保留);adopt 扫描+perceive 只对 page-rows-change 行;「扫描中 n」聚合 badge;清除 3 处 data-testid。

- [ ] RED:过滤条渲染/URL 同步/reset page/adopt 只扫可见页(mock http 计数)。
- [ ] GREEN 实现。
- [ ] vitest+build;i18n parity。
- [ ] Commit `feat(web): Repos server pagination, filter bar, URL sync, visible-page adopt (D3)`。

### Task 5: RepoPicker 组件

**Files:** Create `web/src/ui/RepoPicker.vue`;词典双侧
- Test: `web/src/ui/__tests__/RepoPicker.spec.ts`

**Interfaces:** props `open; mode:'multi'|'single'; modelValue:number[]|number; projects?:{id,name}[]`;emits `update:modelValue; confirm; close`。内部:服务端 `GET /repos?q&project_id&page&size=50` load-more 追加;300ms debounce;chips 跨页不丢+`aria-label=移除 {name}`;tri-state 全选当前过滤(indeterminate);single=radio;checkbox label 嵌套。

- [ ] RED:搜索/load-more/chips 持久/tri-state/单选/aria 断言。
- [ ] GREEN 实现。
- [ ] vitest+build;parity。
- [ ] Commit `feat(web): RepoPicker with server search, load-more, cross-page chips (D4/D6)`。

### Task 6: 三处替换(AttachModal/GroupModal/PipelinesNew)

**Files:** `web/src/views/apis/AttachModal.vue`、`apis/GroupModal.vue`、`PipelinesNew.vue`
- Test: 三处既有 spec 更新+行为等价断言

**Interfaces:** Consumes T5。保存语义不变(挂靠=期望态提交;组=逐 repo PUT)。

- [ ] RED:替换后既有行为断言(先改测试期望 Picker 交互)。
- [ ] GREEN 替换。
- [ ] vitest 全绿。
- [ ] Commit `feat(web): adopt RepoPicker in attach/group/pipeline dispatch (D4)`。

### Task 7: Defects/Features 页切换

**Files:** `web/src/views/Defects.vue`、`Features.vue`、词典
- Test: 两页 spec 更新

**Interfaces:** Consumes T2/T3。Defects 补 keyword;两页过滤进 URL(?page&q&status[/severity]);过滤变→page=1。

- [ ] RED→GREEN→vitest+build→Commit `feat(web): Defects/Features server pagination with URL filters (D5)`。

### Task 8: e2e + 全量回归 + dist

**Files:** `web/e2e/scale-readiness.spec.ts`(新)、Makefile(如需)
- Test: e2e 2-3 例

**Interfaces:** Repos 翻页+URL 断言(waitForURL `**?q=*.&page=2`);挂靠经 RepoPicker 搜索 ≤3 交互;禁 data-testid。

- [ ] e2e RED→GREEN(新例);全量 `npm run test:e2e`+`go test ./...`+`make lint-error-codes`+vitest。
- [ ] `npm run build`+dist 提交。
- [ ] Commit `test(e2e): scale-readiness flows + dist refresh (D7)`。
