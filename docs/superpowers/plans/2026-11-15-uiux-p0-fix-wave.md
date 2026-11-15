# UIUX P0 修复波 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 修复 e2e/UIUX/PM 审查批的 P0 五项 + 三处键盘/触屏不可达，全部有 file:line 实证（docs/investigation/2026-11-15-e2e-coverage-and-product-redesign-investigation.md §4 与 2026-11-15-product-redesign-recommendations.md P0）。

**Architecture:** 单点优先——×2 误报修在 feedback 去重层（echo window），danger 走 confirmDialog 既有 tone 参数扫调用点，dirty-guard 抽 KB 模式为 composable，扫描终态在 presentation-free 的 useRepoScan 暴露 unseen 标志由 Repos 发一次性 toast。不重写、不加依赖。

**Tech Stack:** Vue3 + vitest（组件/composable 单测）+ Playwright（回归）+ i18n zh/en 双侧。

**Spec:** docs/investigation/2026-11-15-e2e-coverage-and-product-redesign-investigation.md（§4.1 A/B/G + §4.2）、docs/investigation/2026-11-15-product-redesign-recommendations.md（P0×5）

## Global Constraints

- 分支 `fix/uiux-p0-wave`（从 main 切出；合并在用户批准后）
- e2e 红线：断言禁脆弱 daisyUI class 选择器（role/text/data-testid）
- i18n：新增键 zh-CN.ts/en-US.ts 双侧同步（parity 测试强制）；注释英文（lint-error-codes 4b）
- 每任务收尾跑相关 vitest；全波收尾跑全量 vitest + e2e + `make lint-error-codes`
- 基线：e2e 108 passed + 1 skipped、vitest 218——不得回退

## Review Focus

- **同一逻辑错误只计一次，真实重复仍计数**：interceptor+catch 同 tick 双发 → ×1；用户 400ms 后重试再失败 → ×2（Task 1 测试钉死）
- **adopt 终态只提醒一次**：轮询 adopt 到 done/skipped 提醒一次，再次进入页面不重复；本会话触发的 toast 路径行为不变（Task 2）
- **IME 组合期回车不发送**：中文候选确认回车不发；普通回车仍发（Task 5）
- **非破坏性确认不被误标 danger**：导航类确认（unfrozen 提示等）保持 primary（Task 4 的排除清单）
- **dirty-guard 不误伤只读浏览**：未编辑/已保存状态切换 tab/取消不弹确认（Task 3）

---

### Task 1: feedback 去重 echo window（×2 误报根因）

**Files:**
- Modify: `web/src/ui/feedback.ts:83-98`
- Test: `web/src/ui/__tests__/feedback.spec.ts`（新建）

**Interfaces:**
- Produces: `toast()` 行为变更（无签名变化）：同 text/type/code 且 `now - existing.bornAt < ECHO_WINDOW(150ms)` 的合并**不递增 count**；超出窗口的正常 `count++`。`bornAt` 照旧刷新。

- [ ] **Step 1: 写失败测试**（用 vi.useFakeTimers 控制 Date.now）

```ts
// 两发同 tick（0ms 间隔）→ count 1；间隔 400ms 的第三发 → count 2
toast('boom', 'error', 'SCV_RUN_FAILED'); toast('boom', 'error', 'SCV_RUN_FAILED')
expect(toasts.value[0].count).toBe(1)
advance(400); toast('boom', 'error', 'SCV_RUN_FAILED')
expect(toasts.value[0].count).toBe(2)
```

- [ ] **Step 2: 跑测试确认失败** — `npx vitest run src/ui/__tests__/feedback.spec.ts`，期望 count 断言得 2≠1
- [ ] **Step 3: 实现** — feedback.ts 增加 `const ECHO_WINDOW = 150`；merge 分支改为 `if (now - existing.bornAt >= ECHO_WINDOW) existing.count++`（注释：interceptor 与 view catch 对同一错误的同 tick 双发是回声，非两次失败；人类重试间隔 ≫150ms）
- [ ] **Step 4: 跑测试通过**
- [ ] **Step 5: Commit** — `fix(ui): toast dedup echo window — same-tick double-fire counts once (UIUX-A)`

### Task 2: 扫描终态跨会话一次性提醒

**Files:**
- Modify: `web/src/ui/useRepoScan.ts`（adopt 分支，参考 :72 注释「adopted rows only render inline」与 :210 终态 adopt 处）
- Modify: `web/src/views/Repos.vue`（onScanEvent/applyResult 一带， Repos 现有 toast 发射点）
- Test: `web/src/ui/__tests__/useRepoScan.spec.ts`（扩展）

**Interfaces:**
- Produces: 扫描状态对象新增 `adoptedUnseen?: boolean`（轮询 adopt 到终态且**非本会话触发**时置 true；Repos.vue 消费后发一次 toast 并调用暴露的 `clearUnseen(id)` 清除，防止重复提醒）。本会话触发的终态路径（session-triggered toast）完全不变。

- [ ] **Step 1: 写失败测试** — useRepoScan.spec 新用例：mock 轮询返回 terminal done（非本会话 POST 触发）→ state 含 `adoptedUnseen: true`；再次轮询同 repo（已终态）不再置位；本会话触发的 done 不置位
- [ ] **Step 2: 确认失败**（字段不存在）
- [ ] **Step 3: 实现 useRepoScan 侧**（presentation-free：只置标志，不 import toast）
- [ ] **Step 4: 测试通过**
- [ ] **Step 5: Repos.vue 接线** — 观察到 `adoptedUnseen` → `toast(t('scv.adoptDone', {name}), 'success')` 或 failed→error（复用 scv.* 词典风格，新增 `scv.adoptDone`/`scv.adoptFailed` zh+en 双侧）→ clearUnseen
- [ ] **Step 6: 全量 vitest + repo-scan e2e 回归**（adopt 场景 e2e 已有覆盖则跑，无则手动 curl 模拟一次记录在案）
- [ ] **Step 7: Commit** — `feat(repos): one-shot toast for scan terminals adopted across sessions (PM-P0-5)`

### Task 3: FeatureDetail spec/plan 编辑 dirty-guard

**Files:**
- Create: `web/src/ui/useDirtyConfirm.ts`
- Modify: `web/src/views/FeatureDetail.vue:260-292,341-342`（editSpec/editPlan 的 cancel 分支与 tab 切换）
- Modify: `web/src/i18n/zh-CN.ts` / `en-US.ts`（`fd.discardConfirm`/`fd.discardTitle` 双侧）
- Test: `web/src/ui/__tests__/useDirtyConfirm.spec.ts`（新建）

**Interfaces:**
- Produces: `useDirtyConfirm(opts: { isDirty: () => boolean; text?: string; title?: string }): { confirmDiscard: () => Promise<boolean> }`——dirty 时弹 confirmDialog（tone danger，KB 同款语义）；clean 时直接 true。KB 的本地 confirmDiscard（KnowledgeBase.vue:245 模式）后续迁移到该 composable 属 P1，本任务不动 KB。

- [ ] **Step 1: 写失败测试** — isDirty=false → 不弹直接 true；true → confirmDialog 被调（mock feedback）且 resolve 跟随用户选择
- [ ] **Step 2: 确认失败**
- [ ] **Step 3: 实现 composable**
- [ ] **Step 4: 测试通过**
- [ ] **Step 5: 接线 FeatureDetail** — 「取消」按钮（editingSpec/editPlan 为 true 时的 toggle）与 tab 切换前走 `confirmDiscard()`；编辑态 dirty = draft !== 载入快照（对齐 KB 的 snapshot 语义，specDraft/planDraft 已有 v-model 基础）
- [ ] **Step 6: i18n 双侧 + vitest 全量**
- [ ] **Step 7: Commit** — `feat(fd): dirty-guard for spec/plan editing via useDirtyConfirm (UIUX-G)`

### Task 4: 破坏性确认 danger tone 扫荡

**Files:**
- Modify: 12+ 调用点（单行直接加第三参 `{ tone: 'danger' }`）：APIs.vue:113,138 / TestCases.vue:127 / Repos.vue:654 / Projects.vue:233,272 / Sprints.vue:255 / Org.vue:351,432,441 / Databases.vue:302 / RedisKeys.vue:183 / FeatureDetail.vue:1597,1770 / Plugins.vue:346,372
- Modify（多行调用，先看现状再定）：EnumDesigns.vue:235,248 / DatabaseDesigns.vue:232,245 / FeatureDetail.vue:1527,1553,1781 / Releases.vue:112,130 / KnowledgeBase.vue:489（regen；delDoc 462 已有则跳）
- Test: 既有 confirm-dialog.spec + repo-scan.spec（force danger 已断言）回归

**Interfaces:**
- Consumes: `confirmDialog(text, title?, { tone: 'danger' })`（feedback.ts:128 既有签名）
- **排除清单**（保持 primary）：PipelinesNew.vue:353（unfrozen 版本提示，导航性）、PipelineDetail.vue:547（cancel run——暂停可恢复，非不可逆；若产品要 danger 归 PM P1 再定）

- [ ] **Step 1: 逐点核对多行调用的现有 opts**（grep `confirmDialog(` -A 3 | grep tone，列出真正缺 tone 的破坏性点位清单到 PR 描述）
- [ ] **Step 2: 批量加 `{ tone: 'danger' }`**（行为删/卸载/重置/覆盖类）
- [ ] **Step 3: 门禁核对** — `grep -rn "confirmDialog(" web/src --include="*.vue" | grep -iE "del|remove|uninstall|reset|regen|force" | grep -v "tone"` 输出为空
- [ ] **Step 4: 回归** — confirm-dialog.spec + defect.spec（del 流）+ repo-scan.spec 全绿
- [ ] **Step 5: Commit** — `fix(ui): danger tone on destructive confirms — 20+ sites (UIUX-B)`

### Task 5: Chat IME 组合期回车不发送

**Files:**
- Modify: `web/src/views/Chat.vue:87`（`@keydown.enter.exact.prevent="send()"` → 包一层 handler）
- Modify: `web/src/views/Chat.vue` script（新增 `onEnterKey(e: KeyboardEvent)`）

**Interfaces:**
- Produces: `function onEnterKey(e: KeyboardEvent)` — `if (e.isComposing) return; send()`；模板 `@keydown.enter.exact.prevent="onEnterKey"`。Safari 兼容（keyCode 229 已被 enter.exact 修饰符天然过滤，无需额外处理，注释说明）。

- [ ] **Step 1: 实现 handler + 模板替换**（一行 guard，无新 i18n）
- [ ] **Step 2: 回归** — chat.spec.ts（普通回车发送链路）全绿；手动验证法记录在 PR（Chrome devtools 无法直接模拟 composition，以单测级 guard + 类型正确性为准）
- [ ] **Step 3: Commit** — `fix(chat): do not send while IME is composing (PM-P0-4)`

### Task 6: 键盘/触屏可达三处

**Files:**
- Modify: `web/src/views/apis/GroupAside.vue:10-16,33-36`（li 键盘化 + 触屏常显操作）
- Modify: `web/src/views/Chat.vue:17-25`（会话 div → role=button）
- Modify: `web/src/views/FeatureDetail.vue:145-150`（run 列表 `<a>` tabindex + enter）
- Test: 新建 `web/src/views/apis/__tests__/GroupAside.spec.ts`（mount + 键盘事件）

**Interfaces:**
- GroupAside：li 加 `role="button" tabindex="0" @keydown.enter.prevent="$emit('select', g.id)"`；操作 span 的 `opacity-0 group-hover:opacity-100 focus-within:opacity-100` 追加 `max-lg:opacity-100`（触屏无 hover 常显）
- Chat 会话项：div 加 `role="button" tabindex="0" @keydown.enter.prevent="openSession(s.id)"`
- FeatureDetail run `<a>`：加 `tabindex="0" @keydown.enter.prevent="activeRun = r.id"`

- [ ] **Step 1: 写 GroupAside 失败测试** — mount 后 focus li 按 Enter → select emit；操作按钮在无 hover 类存在（断言 class 含 max-lg:opacity-100 或直接断言按钮 visible）
- [ ] **Step 2: 确认失败 → 实现三处 → 测试通过**
- [ ] **Step 3: 回归** — apis.spec + chat.spec + workflow-pause.spec 全绿
- [ ] **Step 4: Commit** — `fix(a11y): keyboard/touch reachability — GroupAside, chat sessions, run list (UIUX-P1)`

### Task 7: 全量门禁

- [ ] **Step 1:** `cd web && npx vitest run`（≥218+新增全绿）
- [ ] **Step 2:** `cd web && npx playwright test`（≥108+1 skipped，零回归）
- [ ] **Step 3:** `make lint-error-codes`（4/4）+ i18n parity spec 绿
- [ ] **Step 4:** 汇报改动清单，等用户批准合并（不自动 merge 到 main）
