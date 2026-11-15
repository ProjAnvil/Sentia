# Web Fix Batch 2 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Clear review items #2/#3/#4/#5/#16/#18 + P2 quick wins: Projects/Org four-state contract, Chat keyboard a11y, fmtWaitSeconds i18n, toast manual dismiss, circular-import fix, vendor chunking.

**Architecture:** Five tasks. T1/T2 migrate the two legacy pages onto `useAsyncPage` + PageSkeleton/ErrorState (the 15+-page standard). T3 is a small a11y/consistency pass. T4 is i18n + toast UX. T5 is build/wiring hygiene. FeatureDetail split, labels.ts full migration, DataTable adoption for Projects/Org tables stay deferred (post-batch list).

**Tech Stack:** Vue 3.5 + vitest (unit) + Playwright (e2e, baseline 113+1 skip) + vue-tsc gate (0 errors).

**Spec:** This plan; findings from the 2026-11-15 review (memory `sentia-web-guidance-review`), batch 1 already merged (c4a3a9f..50eeb66).

## Global Constraints

- Comments in `web/src` English only (lint gate [4b]); i18n keys in BOTH `zh-CN.ts` and `en-US.ts` (parity spec).
- e2e selector red lines: role/text/`[data-code]`/data-testid; existing `org-users-table`/`org-preset-open`/`org-invite-*` testids must keep working.
- `useAsyncPage` contract: page-level requests inside the fetcher carry `_silent: true` (failures surface via ErrorState, not toasts).
- Commits touch `web/` only; never stage `internal/webui/dist/**` (build output stays dirty in the tree, uncommitted).
- Every task ends green: targeted tests + `npm run typecheck`; final full e2e at review time.

## Review Focus

1. **Silent refresh semantics** — create/delete flows call `reload()`; with existing data the page must NOT fall back to skeleton (useAsyncPage contract). Pinned by existing `projects-members.spec` create/member flows running green after T1.
2. **Org tab interactions under ARIA retrofit** — adding role=tab/tablist/arrow keys must not break `org-menuvis.spec` click flows. Pinned by running `org-menuvis` + `rbac` suites in T2 Step 4.
3. **zh assertions survive fmtWaitSeconds localization** — existing `format.spec.ts` ladder asserts Chinese strings; T4 must keep them green and ADD en-US branch assertions.
4. **Toast dismiss button vs batch-1 adoption** — manual close must not fight the dialog-adoption mechanism (element stays mounted; only array item removed). Pinned by re-running `toast-modal` spec in T4 Step 4.
5. **manualChunks vs lazy routes** — chunk splitting must not break dynamic imports (all 44 views lazy). Pinned by full e2e suite in T5 Step 3.

---

### Task 1: Projects.vue four-state + member-modal loading + del catch

**Files:**
- Modify: `web/src/views/Projects.vue`
- Test: `web/e2e/projects-members.spec.ts` (extend)

**Interfaces:**
- Consumes: `useAsyncPage` (existing), `PageSkeleton` variant="table" :count, `ErrorState` props `:error` `@retry`.
- Produces: none (page-internal).

- [ ] **Step 1: Write failing e2e** — in `projects-members.spec.ts` add: login PM → route `**/api/projects` GET → 500 `{code:'INTERNAL'}` (POST passes through via `route.fetch()`) → goto `/materials/projects` → assert ErrorState visible (`role=alert` with 重试/retry button per `errstate.*` zh copy) AND the misleading empty-guide text (`proj.emptyGuide` zh value) NOT visible.

- [ ] **Step 2: Run RED** — `npx playwright test projects-members` → new test fails (empty-guide shown instead of error state).

- [ ] **Step 3: Implement** — replace `list`/`load()` with `useAsyncPage` returning `{ list, groups }` (both GETs `_silent: true`; keep `projectStore.ensureLoaded(true)` inside fetcher); template: `<PageSkeleton v-if="loading" variant="table" :count="4" />` / `<ErrorState v-else-if="error" :error="error" @retry="reload" />` / else existing card+table wrapped in `overflow-x-auto` div; empty-guide row only in data branch. Member modal: add `membersLoading` ref; `openMembers` sets it true→false around fetch; empty row `v-if="!membersLoading && !members.length"`, loading row shows `loading loading-sm` spinner. `del()` wrap `api.delete`+`load` in try/empty-catch with the same interceptor comment as `addMember`. All save/member mutations call `reload()` instead of `load()`.

- [ ] **Step 4: Gates** — `npx playwright test projects-members` PASS; `npm run typecheck` 0 errors.

- [ ] **Step 5: Commit** — `fix(projects): four-state contract, member-modal loading row, del catch (review #2)`

### Task 2: Org.vue four-state + tabs ARIA + table overflow + empty row

**Files:**
- Modify: `web/src/views/Org.vue`
- Test: `web/e2e/org-menuvis.spec.ts` (extend)

**Interfaces:**
- Consumes: same as Task 1.
- Produces: none.

- [ ] **Step 1: Write failing e2e** — add: login ADMIN (users tab needs org visibility; use helpers ADMIN) → route `**/api/users` GET → 500 (matrix/groups pass through) → goto `/settings/org` → assert ErrorState visible and users table (`[data-testid=org-users-table]`) NOT rendered. Second test: tabs expose `role=tablist` with 3 `role=tab` children, active tab has `aria-selected="true"`.

- [ ] **Step 2: Run RED** — both fail (no error state; tabs are plain buttons).

- [ ] **Step 3: Implement** — `useAsyncPage` fetcher = the 3 GETs (`_silent: true`), `users`/`matrix`/`groups` become computeds off `data`; users tab template gets PageSkeleton/ErrorState branches + empty row `v-if="!users.length"` (reuse `proj.emptyGuide`-style copy: new key `org.noUsers` zh `暂无成员` / en `No members yet`) + `overflow-x-auto` wrapper; matrix tab table wrapped in `overflow-x-auto`; all `load()` call sites → `reload()` (incl. toggle/save/del/resetPwd/editGroups/onPresetFinish). Tabs: container `role="tablist"` + `:aria-label="t('org.tabsLabel')"` (new key zh `组织管理` / en `Organization`), each button gets `role="tab"` `:aria-selected="tab === '<id>'"` `:tabindex="tab === '<id>' ? 0 : -1"` and a shared `onTabKeydown` handler (ArrowLeft/ArrowRight move tab + focus; Home/End optional skip).

- [ ] **Step 4: Gates** — `npx playwright test org-menuvis rbac` PASS; `npm run typecheck` 0.

- [ ] **Step 5: Commit** — `fix(org): four-state contract, ARIA tabs, table overflow (review #2/#15/#18)`

### Task 3: Small a11y/consistency pass

**Files:**
- Modify: `web/src/views/Chat.vue:54-71` (citations/impact keyboard), `web/src/views/PipelineDetail.vue:~546` (danger tone), `web/src/views/apis/ApiTable.vue:13,21` (checkbox aria-labels), `web/src/views/settings/Plugins.vue:20` (overflow), `web/src/i18n/zh-CN.ts` + `en-US.ts` (key `apis.selectAll`)
- Test: `web/e2e/designs.spec.ts` or `pipelines.spec.ts` — attribute assertions only; Chat verified structurally (no citation-producing e2e mock exists).

**Interfaces:**
- Consumes: none.
- Produces: none.

- [ ] **Step 1: Failing assertions** — in `pipelines.spec.ts` add: navigate to a pipeline detail with a cancellable run (existing fixtures do this; follow the file's own nav pattern) → the 取消 run confirm path is behavior — instead assert structurally in Chat: NONE feasible without chat mock → ruling: Chat fix ships with `role="button" tabindex="0" @keydown.enter.prevent="jump(c)"` (+ Space via `.enter` is not enough — use `@keydown.enter.prevent` + `@keydown.space.prevent`) on citations div and impact spans; verification = typecheck + full-suite regression + the pattern already e2e-proven in the same file's session list. ApiTable: assert `thead input[type=checkbox]` has `aria-label` bound to `t('apis.selectAll')` zh text after fix (e2e in `apis.spec.ts`: `getByRole('checkbox', { name: '全选' })` exists) — write that assertion first, watch fail.

- [ ] **Step 2: RED** — `npx playwright test apis` fails on the 全选 checkbox locator.

- [ ] **Step 3: Implement** — ApiTable: header checkbox `:aria-label="t('apis.selectAll')"`; row checkbox `:aria-label="row.name"`. PipelineDetail cancel `confirmDialog(..., { tone: 'danger' })`. Plugins table `<div class="overflow-x-auto">` wrapper. Chat keyboard attributes as above.

- [ ] **Step 4: Gates** — `npx playwright test apis pipelines chat` PASS; typecheck 0.

- [ ] **Step 5: Commit** — `fix(a11y): ApiTable checkbox labels, Chat citation keyboard, cancel-run danger tone, Plugins table overflow (review #3/#5/#16/#18)`

### Task 4: fmtWaitSeconds i18n + toast manual dismiss

**Files:**
- Modify: `web/src/ui/format.ts` (isEN branches), `web/src/ui/__tests__/format.spec.ts` (en assertions), `web/src/ui/feedback.ts` (export dismiss), `web/src/ui/FeedbackHost.vue` (close button)
- Test: `web/src/ui/__tests__/format.spec.ts`, `web/e2e/toast-modal.spec.ts` (extend)

**Interfaces:**
- Consumes: `i18n` from `../i18n` (labels.ts isEN pattern).
- Produces: `dismiss(id: number, immediate?: boolean)` exported from `feedback.ts` (FeedbackHost close button uses it).

- [ ] **Step 1: Failing tests** — format.spec: set `i18n.global.locale.value = 'en-US'` (import from `../../i18n`) in a nested describe, assert `fmtWaitSeconds(5)==='just now'`, `(70)==='1 min'`... exact ladder: <10s `just now`, <60s `N s`, <60m `N min`, <24h `N h`, else `N d` (en mirror of zh ladder; zh values stay `刚刚/N 秒/N 分钟/N 小时/N 天`). Restore locale in afterEach. e2e toast-modal: after the existing assertions, click the toast close button (locator `div.toast .toast-item button[aria-label]` — give it `:aria-label="t('common.closeToast')"`, new key zh `关闭` / en `Close`) → toast item count becomes 0.

- [ ] **Step 2: RED** — unit fails (function returns Chinese under en locale); e2e fails (no button).

- [ ] **Step 3: Implement** — format.ts: `const isEN = () => i18n.global.locale.value === 'en-US'`; both ladders in `fmtWaitSeconds`. feedback.ts: add `export` to existing `dismiss`. FeedbackHost: close `btn btn-xs btn-ghost` inside each toast-item next to the count badge, calling `dismiss(t.id)`; English comment noting it also serves the guide's "explicit Close" recommendation.

- [ ] **Step 4: Gates** — `npx vitest run src/ui/__tests__/format.spec.ts` PASS (zh + en); `npx playwright test toast-modal auth` PASS; typecheck 0.

- [ ] **Step 5: Commit** — `fix(ui): bilingual wait ladder + toast manual dismiss (review #4/#7)`

### Task 5: circular import fix + vendor chunking

**Files:**
- Modify: `web/src/api/http.ts:3,47-49` (dynamic router import), `web/src/router.ts:75-77` (comment now fully true — touch only if wording needs it), `web/vite.config.ts` (manualChunks + warning limit)

**Interfaces:**
- Consumes: none. Produces: none.

- [ ] **Step 1: Implement circular-import fix** — http.ts: drop static `import router from '../router'`; inside the 401 branch use `const { default: router } = await import('../router')` — the interceptor callback must become async or use `.then()`; keep behavior identical (redirect unless already on /login). Comment in English noting the cycle router→auth→http→router is now broken at module scope (auth.ts fetchMe precedent). TDD note: no runtime behavior change; gate = typecheck + full e2e (batch-1 login/rbac suites exercise 401 paths).

- [ ] **Step 2: Implement chunking** — vite.config `build.rollupOptions.output.manualChunks`: `{ 'vue-vendor': ['vue','vue-router','pinia'], 'axios': ['axios'], 'i18n': ['vue-i18n'] }`; `chunkSizeWarningLimit: 700`.

- [ ] **Step 3: Gates** — `npm run build` succeeds, output lists the vendor chunks and no chunk exceeds 700 kB warning (read build log); `npx playwright test` FULL suite passes (lazy routes survive splitting); `npm run typecheck` 0.

- [ ] **Step 4: Commit** — `chore(web): break router→auth→http cycle at module scope; vendor manualChunks (review P2-1/P2-5)`

---

## Post-batch (deferred, unchanged)

FeatureDetail split + api/features.ts; labels.ts → i18n dictionary migration; DatabaseDesigns/EnumDesigns DesignListPage abstraction; Projects/Org → DataTable+PaginationBar; batch-1 final-review 9 minors; success-toast consistency (#6); Projects table search/pagination (#12).
