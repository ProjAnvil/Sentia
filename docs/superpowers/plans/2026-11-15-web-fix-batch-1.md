# Web Fix Batch 1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Clear the top 4 findings of the 2026-11-15 modern-web-guidance review: missing type checking, toasts hidden under modal top-layer, router 404/chunk-fail white screens, Login form semantics.

**Architecture:** Four independent tasks, ordered so Task 1 (tsconfig + vue-tsc) lands first and type-checks the rest. Task 2 promotes the toast container into the top layer via `popover="manual"` (per modern-web-guidance `persistent-toast-notifications`) and adds the MANDATORY dialog scroll-containment CSS. Task 3 adds a catch-all 404 route plus a chunk-load `router.onError` fallback. Task 4 fixes Login form semantics per `autofill-sign-in-form`.

**Tech Stack:** Vue 3.5 + Vite 5, vitest 3 (component/unit), Playwright 1.65 (e2e, 108-spec baseline), vue-tsc 3 + TypeScript 5.9 (new devDeps).

**Spec:** `docs/superpowers/plans/2026-11-15-web-fix-batch-1.md` (this plan; findings sourced from the 11-15 review recorded in agent memory `sentia-web-guidance-review`).

## Global Constraints

- Comments in `web/src` must be English only — repo lint gate `lint-error-codes` step [4b] fails on Han characters in `web/src` comments.
- i18n parity: every new dictionary key must exist in BOTH `src/i18n/zh-CN.ts` and `src/i18n/en-US.ts` (enforced by `src/i18n/__tests__/parity.spec.ts`).
- e2e selector red lines: locate by role, visible text, or `[data-code]`; the existing `.toast [data-code="..."]` convention is allowed. Never add new daisyUI-internal class selectors.
- Commits touch `web/` (+ `Makefile` in Task 1) ONLY. Never stage `internal/webui/dist/**` (working tree has unrelated deletions there).
- No new backend endpoints, no new error codes needed (frontend-only batch).
- Node v24.11.1, npm; all commands run from `web/` unless stated.

## Review Focus

1. **Toast with no modal open** — popover promotion must not break the normal (no-dialog) toast path; pinned by the existing 108-spec e2e suite + Task 2's success-path assertion.
2. **Toast corner placement after popover promotion** — the popover UA stylesheet centers (`inset:0; margin:auto`); the `inset:auto` override must restore daisyUI bottom-right placement. Pinned in Task 2 Step 4 (assert host keeps `toast-bottom`/`toast-end` classes and is visible bottom-half of viewport).
3. **404 under auth guard** — logged-out user hitting an unknown URL must land on `/login` (guard runs before catch-all renders), logged-in on the 404 page. Pinned in Task 3 Step 4 (both paths asserted).
4. **Native `required` on Login must not break existing flows** — all existing e2e logins fill both fields; the empty-submit case now short-circuits client-side. Pinned by running the full `auth.spec.ts` + `onboarding.spec.ts` in Task 4 Step 4.
5. **vue-tsc lenient config still catches real typos** — gate must be green, not silenced; pinned in Task 1 Step 4 by requiring 0 errors with `strict:false` (no `ignoreBuildErrors`, no `// @ts-nocheck` additions).

---

### Task 1: TypeScript foundation (tsconfig + vue-tsc + Makefile wiring)

**Files:**
- Create: `web/tsconfig.json`
- Modify: `web/package.json` (devDeps + `typecheck` script + `engines`)
- Modify: `web/Makefile` sibling — repo root `Makefile` `test` target (append web typecheck)
- Test: none new (the deliverable IS the gate); verification = `npm run typecheck` exits 0.

**Interfaces:**
- Consumes: nothing.
- Produces: `npm run typecheck` in `web/` (script `vue-tsc --noEmit`), invoked by repo root `make test`. All later tasks must keep it green.

- [ ] **Step 1: Add deps and script**

`npm i -D typescript@~5.9 vue-tsc@^3` in `web/`. In `package.json` scripts add `"typecheck": "vue-tsc --noEmit"`, and add `"engines": { "node": ">=20" }`.

- [ ] **Step 2: Write `web/tsconfig.json`**

Deliberately lenient baseline (review P0-1: start checking, ratchet later — record intent in a short English comment at the top):

```json
{
  "compilerOptions": {
    "target": "ES2022",
    "module": "ESNext",
    "moduleResolution": "bundler",
    "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "types": ["vite/client"],
    "strict": false,
    "noEmit": true,
    "skipLibCheck": true,
    "isolatedModules": true,
    "verbatimModuleSyntax": false,
    "jsx": "preserve"
  },
  "include": ["src/**/*", "e2e/**/*", "vite.config.ts", "vitest.config.ts", "playwright.config.ts"],
  "exclude": ["node_modules"]
}
```

- [ ] **Step 3: Run the gate and fix surfaced errors**

Run: `npm run typecheck`.
Expected: a nonzero error count surfaces (first-ever check of 22690 lines). Fix ALL of them by correcting code (missing imports, null handling, wrong property names) — NOT by adding `any`, `@ts-ignore`, or loosening options further. If error count exceeds ~80, narrow `include` to `src/**/*` first and file the remainder as follow-up in the commit message; still must reach 0.

- [ ] **Step 4: Verify green + wire into Makefile**

Run: `npm run typecheck` → exit 0. Also `npm run test:unit` still green.
Repo root `Makefile` `test` target: append `cd web && npm run typecheck` as its own recipe line (after the Go lines, before/after lint-error-codes — keep one command per line). `make test` runs green.

- [ ] **Step 5: Commit**

`git add web/tsconfig.json web/package.json web/package-lock.json Makefile` (+ any `web/src`/`web/e2e` files fixed in Step 3).
Message: `chore(web): add tsconfig + vue-tsc typecheck gate (review P0-1)`

### Task 2: Toast top-layer fix + dialog scroll containment

**Files:**
- Modify: `web/src/ui/FeedbackHost.vue` (toast container → `popover="manual"`)
- Modify: `web/src/style.css` (popover inset override + dialog overscroll rules)
- Test: `web/e2e/toast-modal.spec.ts` (new)

**Interfaces:**
- Consumes: `toasts` reactive array from `src/ui/feedback.ts` (unchanged).
- Produces: toast host element `<div popover="manual" class="toast toast-bottom toast-end">` with ref `toastHost`; visibility driven by `toasts.length`. No API change for callers.

- [ ] **Step 1: Write the failing e2e test**

`web/e2e/toast-modal.spec.ts`: login as PM → goto `/defects` → open the create dialog (button with text from `defect.create`; check `src/views/Defects.vue` for the trigger's i18n key → actual zh text) → intercept the create POST (exact path from `src/api/defects.ts`; reply 500 with body `{"error":{"code":"DEFECT_CREATE_FAILED"}}` — reuse an existing defect error code so `data-code` renders) → fill required fields → submit → assert BOTH: create dialog still open (its title visible) AND `.toast [data-code="DEFECT_CREATE_FAILED"]` visible AND the toast host has attribute `popover-open` (`page.locator('div[popover].toast')` → `toHaveAttribute('popover-open', '')`).

- [ ] **Step 2: Run it to verify it fails**

Run: `npx playwright test toast-modal`
Expected: FAIL — toast either invisible or missing `popover-open`.

- [ ] **Step 3: Implement**

`FeedbackHost.vue` template: toast root div gets `ref="toastHost"` + `popover="manual"` (keep `class="toast toast-bottom toast-end"`, keep `aria-live="polite"`; remove the now-meaningless `z-[100]`). Script: `watch(() => toasts.length, (n) => { const el = toastHost.value; if (!el?.showPopover) return; n > 0 ? el.showPopover() : el.hidePopover() }, { immediate: true })` with an English comment: manual popover = top-layer (visible above open `<dialog>`), no light-dismiss, and hidePopover keeps the element in DOM for `aria-live`.
`style.css`: add top-level (comment in English):
```css
/* Popover UA sheet centers promoted elements (inset:0; margin:auto) — restore
   the daisyUI .toast corner placement. */
.toast[popover] { inset: auto; }
/* modern-web-guidance dialog guide: contain scroll chaining through the modal
   and its backdrop (progressive enhancement; Safari gains this later). */
dialog:modal { overscroll-behavior: contain; }
dialog::backdrop { overflow: hidden; overscroll-behavior: contain; }
```

- [ ] **Step 4: Run the gates**

`npx playwright test toast-modal confirm-dialog auth` → PASS (incl. normal no-modal toast paths in auth.spec). `npm run test:unit` green. `npm run typecheck` green.

- [ ] **Step 5: Commit**

`git add web/src/ui/FeedbackHost.vue web/src/style.css web/e2e/toast-modal.spec.ts`
Message: `fix(ui): render toasts in the top layer above open dialogs (review P1)`

### Task 3: Router catch-all 404 + chunk-load fallback

**Files:**
- Create: `web/src/views/NotFound.vue`
- Modify: `web/src/router.ts`
- Modify: `web/src/i18n/zh-CN.ts`, `web/src/i18n/en-US.ts` (3 keys each, inside `common`)
- Test: `web/e2e/navigation.spec.ts` (extend)

**Interfaces:**
- Consumes: `NotFoundState` props (`title`, `desc`, `backTo?`).
- Produces: route `/:pathMatch(.*)*` rendering inside Layout (sidebar preserved); `router.onError` chunk-fail full-reload fallback.

- [ ] **Step 1: Write the failing e2e tests**

In `navigation.spec.ts` add two tests: (a) logged-in: `login(page, PM)` → `page.goto('/no-such-page')` → expect text `页面不存在` visible; (b) logged-out: fresh context `page.goto('/no-such-page')` → expect URL `/login`.

- [ ] **Step 2: Run to verify they fail**

Run: `npx playwright test navigation`
Expected: FAIL (white screen / timeout on text; (b) may already pass if guard redirects — keep both).

- [ ] **Step 3: Implement**

i18n keys (zh / en): `notFound: '页面不存在'` / `'Page not found'`; `notFoundDesc: '地址不存在或已被移动。'` / `'This address does not exist or has moved.'`; `backHome: '返回首页'` / `'Back to home'` — in the `common` block of both dictionaries (parity test enforces).
`NotFound.vue`: centered full-screen wrapper (`min-h-screen flex items-center justify-center bg-base-200 px-4`) containing `NotFoundState` with `:title="t('common.notFound')"`, `:desc="t('common.notFoundDesc')"`, `:back-to="{ text: t('common.backHome'), to: '/' }"`.
`router.ts`: append as the LAST child of the Layout route `{ path: '/:pathMatch(.*)*', component: () => import('./views/NotFound.vue') }` (English comment: inside Layout so logged-in users keep navigation; the auth guard still sends anonymous users to /login). After `createRouter`, add (English comment):
```ts
router.onError((error, to) => {
  const msg = String(error?.message || '')
  if (to && /dynamically imported module|Importing a module script failed/i.test(msg)) {
    // Post-deploy stale chunk: full reload picks up the new asset set.
    window.location.assign(to.fullPath)
  }
})
```

- [ ] **Step 4: Run the gates**

`npx playwright test navigation` → PASS. `npm run test:unit` green (parity spec picks up new keys). `npm run typecheck` green.

- [ ] **Step 5: Commit**

`git add web/src/views/NotFound.vue web/src/router.ts web/src/i18n/zh-CN.ts web/src/i18n/en-US.ts web/e2e/navigation.spec.ts`
Message: `fix(router): catch-all 404 page + chunk-load reload fallback (review P1)`

### Task 4: Login form semantics

**Files:**
- Modify: `web/src/views/Login.vue:2-13` (template form block only; script untouched)
- Test: `web/e2e/auth.spec.ts` (extend)

**Interfaces:**
- Consumes: existing i18n keys `common.email`, `common.password` (reused as visible labels — no new keys).
- Produces: no interface change; markup contract for password managers.

- [ ] **Step 1: Write the failing e2e test**

In `auth.spec.ts` add: `page.goto('/login')` → assert `#login-email` has attribute `autocomplete="username"` and `type` `email`; `#login-password` has `autocomplete="current-password"`; both inputs have a visible `<label>` (`page.locator('label[for="login-email"]')` visible with text 邮箱).

- [ ] **Step 2: Run to verify it fails**

Run: `npx playwright test auth`
Expected: FAIL (inputs have no id/autocomplete/labels).

- [ ] **Step 3: Implement**

Template only: wrap each input in a visible `<label class="text-sm font-medium" :for="...">` carrying the i18n text, input gains: email → `id="login-email" name="email" type="email" autocomplete="username" spellcheck="false" required`; password → `id="login-password" name="password" autocomplete="current-password" required`. KEEP the `:placeholder` attributes (existing e2e selectors use them). Card width: `w-96` → `w-full max-w-md`; add `px-4` to the outer `min-h-screen` wrapper (≤390px viewport no longer overflows).

- [ ] **Step 4: Run the gates**

`npx playwright test auth onboarding` → PASS (native `required` must not break any existing login flow). `npm run typecheck` green.

- [ ] **Step 5: Commit**

`git add web/src/views/Login.vue web/e2e/auth.spec.ts`
Message: `fix(login): semantic sign-in form — labels, autocomplete, type=email (review P1)`

---

## Post-batch (NOT in this plan, awaiting user decision)

Projects/Org `useAsyncPage` migration; FeatureDetail split + `api/features.ts`; labels.ts → i18n dictionary merge; DatabaseDesigns/EnumDesigns abstraction; Chat keyboard a11y; vendor manualChunks; the P2 list from the review.
