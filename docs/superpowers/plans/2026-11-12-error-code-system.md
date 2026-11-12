# 错误码体系（P0+P1+P2）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 落地错误码 spec 全三期：`internal/errcode` 体系 + 181 处出口迁移 + 前端 i18n 串联 + 测试断码化 + 注释/错误串全量英文化。

**Architecture:** 平铺兼容契约 `{"error":"<EN>","code":"<CODE>"}`；errcode 纯协议包 + ErrorHandler 四级解码单一出口；前端 `errText` 走 `err.<CODE>` i18n 回退链；每期独立交付全绿。

**Tech Stack:** Go 1.x（fiber）、Vue 3 + vue-i18n、Playwright e2e。

**Spec:** `docs/specs/2026-11-12-error-code-system-spec.md`（码表 §3 / Go 设计 §4 / 前端 §5 / 测试规范 §6 / 边界 §7 / 分期 §8 / 红线 §9——实施者按任务读对应节，不读全文）

## Global Constraints（spec §9 红线，全任务生效）

1. `error` 字段保持 string，`code` 纯新增；旧读取方（errMsg 71 处调用、Login.vue:40、Audit.vue:122）P0 不破。
2. 码化不改任何站点 HTTP status。
3. store sentinel 导出名与 `errors.Is` 语义不变（`ErrNotFound` 仍为 `gorm.ErrRecordNotFound` 别名）。
4. e2e 非错误断言零改动；UI 中文断言依赖 zh-CN 默认 locale。
5. MCP `CallToolResult` 结构不变，码仅作 `[CODE]` 文本前缀；audit detail 格式不变；SSE `error` 事件仅增 `code`。
6. 英文化边界：**排除** views/*.vue 用户可见 UI 文案、labels.ts/zh-CN.ts 中文值、docs/**、internal/demo 业务样例数据、e2e UI 断言文案。越界=破坏产品中文界面。
7. Go 新测试断码（`errcode.CodeOf`/`errors.Is`），禁止新增文案断言。
8. 每任务收尾：`go test ./...` 全绿；触及 web 的跑对应 e2e；commit 格式 `feat(errcode)/feat(web)/test/chore` 前缀对齐仓库风格。

## Review Focus

1. **errcode 注册表与 §3 表漂移**（码数、status、模板）→ T1 单测断言 49 码齐且与 spec 表一致（码清单硬编码进测试）。
2. **四级解码顺序错配**（typed→sentinel→fiber.Error→INTERNAL）导致未迁移站点码错 → T2 单测覆盖四级各一例。
3. **中文混排在迁移窗口漏网**（181 处逐行替换漏改/重复改）→ T5/T6/T7 每任务门禁 grep（spec §8 P1 验收命令）零输出才 commit。
4. **i18n 键单侧缺失**（en 有 zh 无或反之）→ T3/T8 双文件 diff 检查 + i18n.spec 回归。
5. **注释英文化误伤翻译表/UI 文案**（红线 6）→ T9-T11 每批完成后 grep 排除目录零改动 + e2e 抽查。

---

### Task 1: internal/errcode 包（49 码 + API + 单测）

**Files:** Create `internal/errcode/errcode.go`、`internal/errcode/codes.go`、`internal/errcode/errcode_test.go`
**Interfaces（spec §4.1 签名原样）:** `Register/RegisterSentinel/New/Wrap/(e *Error) Error/Unwrap/Of/CodeOf/HTTPStatus/Fail/FailWrap/Respond`。codes.go 定义 49 码常量（11 通用 + 29 域 + 预留），每码 `Register` 带 status + EN 模板（值从 spec §3 表逐行照抄，file:line 落点写进注释）。

- [ ] Step 1: codes.go 按 spec §3 全表注册（占位符 `{err}` 风格）
- [ ] Step 2: errcode.go 实现 API；Respond 四级解码（spec §4.2 顺序）
- [ ] Step 3: 单测：49 码齐（码名列表硬编码断言）、模板占位-args 一致、重复注册 panic、Unwrap 穿透 `errors.Is`、Respond 四级各一例、FailWrap 输出 JSON `{"error","code"}` 且 status 正确
- [ ] Step 4: `go test ./internal/errcode/` 全绿 → commit `feat(errcode): 错误码协议包——49 码注册表+四级解码出口`

### Task 2: ErrorHandler 改造 + sentinel 注册 + 高频挂码 + SSE

**Files:** Modify `internal/server/server.go`（ErrorHandler:198、require:145/149、requireProject:156/161、bodyErr:185/186、auth 475/496、589/630、1324/1345、1655/1717、266/287、2731/2762、3234/3258、SSE 2983）、`internal/server/mcpserver.go` 仅当需 import 注册位置（不改 22 处，P1 管）
**Interfaces:** server 启动期 `RegisterSentinel` 挂 5 sentinel（spec §4.4 清单）；高频 ~20 站点改 `errcode.Fail/FailWrap`（spec §8 P0.3 站点表）；未迁移站点经 Respond 3/4 级解码自动获得通用码。

- [ ] Step 1: sentinel 注册 + ErrorHandler 换 `errcode.Respond`
- [ ] Step 2: 高频站点逐一 Fail/FailWrap（status 冻结，逐站点核对 spec §3 落点行号）
- [ ] Step 3: SSE error 事件增 code 字段（additive）
- [ ] Step 4: `go test ./...` 全绿；手工断言：登录失败响应含 `{"error":"invalid email or password","code":"AUTH_INVALID_CREDENTIALS"}`（可写成 Go 集成测试或 e2e 前置 curl）→ commit `feat(errcode): ErrorHandler 四级解码+sentinel 挂码+高频路径码化`

### Task 3: 前端串联（http.ts/errText/toast data-code/i18n 高频码）

**Files:** Modify `web/src/api/http.ts`、`web/src/ui/feedback.ts`、`web/src/ui/FeedbackHost.vue`、`web/src/i18n/zh-CN.ts`、`web/src/i18n/en-US.ts`、`web/src/views/Login.vue`、`web/src/views/Audit.vue`
**Interfaces（spec §5 原样）:** `errText(e, code?)` 回退链 `err.<CODE>`→英文原文→axios message→`common.requestFailed`（该串迁入 i18n）；`errMsg` 保留别名；`Toast.code?`、`toast(msg,type,code?)` 三参兼容；FeedbackHost `:data-code`；Login/Audit 直读改 `errMsg`；err.* 收 P0 高频 ~15 码（与 T2 挂码集合一致，en 值=注册表模板，zh 值=现中文文案或准确翻译）。

- [ ] Step 1: http.ts 拦截器解析 code 挂 `err.code` + errText 实现
- [ ] Step 2: feedback.ts/FeedbackHost/Login/Audit 改造
- [ ] Step 3: zh/en `err.*` + `common.requestFailed` 双文件同步
- [ ] Step 4: `cd web && npm run build && npx playwright test auth.spec i18n.spec dashboard.spec` → commit `feat(web): 错误码 i18n 串联——errText 回退链+toast data-code`

### Task 4: e2e 断码化（auth.spec）+ P0 回归

**Files:** Modify `web/e2e/auth.spec.ts:25`
**Interfaces:** `toContainText('邮箱或密码错误')` → `expect(page.locator('.toast [data-code="AUTH_INVALID_CREDENTIALS"]')).toBeVisible()`（spec §6.2 式样）。

- [ ] Step 1: 改断言（RED：T3 未渲染 data-code 前会挂——T3 已完成则直接绿）
- [ ] Step 2: `cd web && npx playwright test` 全量 → commit `test(e2e): 后端错误断言改错误码——auth data-code`
- [ ] Step 3: P0 验收：全量 e2e + `go test ./...` 双绿；ledger 记 P0 完成

### Task 5: server.go 148 处出口全量迁移

**Files:** Modify `internal/server/server.go`
**Interfaces:** 剩余全部 `fiber.Map{"error":...}` 站点改 `errcode.Fail/FailWrap`（码按 spec §3 落点表；500 透传全部 `FailWrap(c, err, errcode.INTERNAL_ERROR)`）；已覆盖的 `errors.Is(store.ErrNotFound)` 手写分支若与 Respond 解码重复则删（保留语义等价）；status 冻结逐站点核对。

- [ ] Step 1: 按域分批迁移（auth/users→features→spec/plan→repos→designs→pipelines→perception→其余）
- [ ] Step 2: 门禁：`grep -c 'fiber.Map{"error"' internal/server/server.go` 归零（仅 Respond 内 1 处合法）
- [ ] Step 3: `go test ./...` + e2e 全量 → commit `feat(errcode): server.go 出口全量码化——148 站点 Fail/FailWrap 迁移`

### Task 6: agent.go 33 处 + mcpserver.go 22 处

**Files:** Modify `internal/server/agent.go`、`internal/server/mcpserver.go`
**Interfaces:** agent.go 同 T5 式迁移；MCP 22 处 `NewToolResultErrorf` 文本改 `[CODE] english message`（spec DR7，码复用注册表）。

- [ ] Step 1: agent.go 迁移 + 门禁 grep 归零
- [ ] Step 2: mcpserver.go `[CODE]` 前缀化（码映射按域）
- [ ] Step 3: `go test ./internal/server/...` 全绿（mcpserver_test 有断言的文本同步改码断言）→ commit `feat(errcode): agent/MCP 出口码化——33+22 站点`

### Task 7: internal 191 处中文错误串英文化 + sentinel 升格

**Files:** Modify `internal/store/`（47）、`internal/agent/`（47）、`internal/knotapi/`（14）、`internal/prddoc/`（8）、`internal/perception/`（7）、`internal/llm/`（5）、`internal/sense/`（3）、`internal/workflow/`（2）、`internal/graph/`（1）、`internal/ddl/`（1）、server 残余（56-已在 T5/T6 覆盖，此处兜底）
**Interfaces:** 错误串英文化（语义等价，格式化参数保留）；6 处状态机守卫升格 sentinel 并在 server 启动期补 `RegisterSentinel`（spec §8 P1.2 清单，实施时从 spec §3.2 域码表反查）。

- [ ] Step 1: 逐包英文化（错误串仅 message，不动逻辑）
- [ ] Step 2: 门禁：spec §8 P1 验收 grep（`\p{Han}` 于 errors.New/Errorf，排除 _test）零输出
- [ ] Step 3: `go test ./...` → commit `feat(errcode): internal 错误串英文化——191 处+状态机 sentinel 升格`

### Task 8: Go 测试断码化 + err.* 全量 + ErrorState data-code

**Files:** Modify spec §6.3 清单 18 处测试、`web/src/ui/ErrorState.vue`、`web/src/i18n/{zh-CN,en-US}.ts`（err.* 补齐 49 码）
**Interfaces:** 断言改 `errcode.CodeOf(err)` 或 `errors.Is`；ErrorState 容器 `:data-code`（spec §5.3）；i18n err.* 全量（en=注册表模板原样，zh=翻译）。

- [ ] Step 1: 18 处断言改造（逐处核对原断言语义）
- [ ] Step 2: ErrorState data-code + err.* 全量双文件
- [ ] Step 3: `go test ./...` + e2e 全量 + i18n.spec → commit `test(errcode): 断言码化+err.* 全量词条+ErrorState data-code`

### Task 9: Go 非测试注释英文化（1597 行，分批）

**Files:** internal/ + cmd/ 全部 `*.go`（排除 `*_test.go`、`internal/demo/`）
**Interfaces:** 注释逐条人工过审英文化（保技术语义，禁机器直译腔）；**不动**任何代码逻辑、字符串字面量（错误串 T7 已管）。按包分 4 批（store+server 一批、agent+perception+sense 一批、knotapi+prddoc+llm+workflow+graph+ddl+auth+chatbot+probe+secrets+webui+embed+gitutil+ddl 两批、cmd+杂项一批）。
**每批:** `go build ./...` + 批内包 `go test` → 独立 commit `chore(i18n): 注释英文化——<包名>`

### Task 10: Go 测试注释英文化（1783 行）

同 T9 式，范围 `*_test.go`；断言串已在 T8 改码，此处仅注释与测试名描述。`go test ./...` 全绿 → commit。

### Task 11: web/src 注释英文化（711 行）

**Files:** web/src 全部 .vue/.ts 注释；**排除** views 用户可见文案、labels.ts/zh-CN.ts 中文值（红线 6）。`npm run build` + e2e 全量 → commit `chore(web): 源码注释英文化`。

### Task 12: 终局回归 + 门禁固化 + spec 回写

- [ ] Step 1: `go test ./...` + `cd web && npx playwright test` 全量双绿
- [ ] Step 2: 门禁命令固化进 Makefile（`make lint-error-codes`：三 grep——fiber.Map 归零/Han 错误串零/测试 err.Error() 断言零）
- [ ] Step 3: spec 状态行 → Implemented (P0+P1+P2)；偏差回写
- [ ] Step 4: commit `chore(errcode): 门禁固化+spec 回写`
