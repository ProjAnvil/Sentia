# Web Fix Batch 3 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Complete ALL remaining items from the 11-15 frontend review + UIUX A-J + PM P1 sweep: mode-debt C/G/J/H, PM success-toast ruling + anti-double-fire, labels.ts→i18n, designs abstraction, FeatureDetail split.

**Architecture:** Five work streams, serialized by file collisions and the single e2e webServer (no concurrent `npx playwright test` runs). Order: T-A (C+D, in flight) → T-B (G/J/H + PM items) → T-C (labels i18n) → T-D (designs) → T-E (FeatureDetail 12-step split, runs after T-C because the split templates reference migrated label symbols).

**Tech Stack:** Vue 3.5 + TS + vitest (coverage gate 70% on `views/features/**` + `labels.ts`) + Playwright (baseline 118+1 skip, unit 235) + vue-tsc 0 errors.

**Spec:** This plan; detailed sub-plans live in the three companion files under `docs/superpowers/plans/` (uiux/pm findings inline below; architecture proposals in `batch3-appendix-*.md`).

## Global Constraints

(carried from batch 1/2, unchanged): English-only comments in web/src; i18n keys in BOTH dictionaries (parity spec); e2e selectors by role/text/[data-code]/data-testid; commits touch web/ + docs/ only, never internal/webui/dist; every task ends typecheck 0 + unit green + targeted e2e; full-suite e2e at stream milestones; NO concurrent e2e runs (one webServer port).

## Review Focus

1. **zh byte-stability of label names** — labels.spec asserts exact zh/en bytes; feature-archive E2/E5 assert zh badges at e2e level. Any drift fails loudly. Owner: T-C.
2. **PUT echo bodies in designs** (Enum must echo project_id/code; DB must NOT) — unit-tested in useDesignsCrud.spec (e2e is blind here). Owner: T-D.
3. **FeatureDetail implicit contracts** — tab order (feature-archive E1 ArrowLeft), `?tab=&sr=` deep links consumed in shell, workflow-polling terminal→load(). Every T-E step runs its named e2e before commit. Owner: T-E.
4. **DeniedButton semantics** — aria-disabled + toast on activate + zero write requests; keyboard Enter path pinned. Owner: T-A.
5. **Silent-refresh + dirty-guard interactions** — KB/FeatureDetail route-leave guards must not fire on clean navigations (kb/feature-detail e2e). Owner: T-B.

---

### Task A (in flight): DeniedButton + C 三语义 + D matrix doc — frontend-engineer agent dispatched (agent prompt of record in session ledger §taskA). FeatureDetail excluded (migrates during T-E).

### Task B: G 余项 (KB dirty-guard migration + route-leave ×2 + beforeunload) + J 最小集 (Settings <md bar, Chat <lg session select, FD tabs overflow) + H (busy states: ApiFormModal edit, Repos showFiles/showKB) + PM items (APIs del/dup acting guard; success-toast ruling C: DELETE toasts at Features.vue:204 / Defects.vue:265 / Templates.vue:280)

**Files:** web/src/ui/useDirtyConfirm.ts (add title/message override params), KnowledgeBase.vue (migrate local confirmDiscard → composable + onBeforeRouteLeave + beforeunload), FeatureDetail.vue (onBeforeRouteLeave aggregating specDirty||planDirty — ONLY the guard hook, no other FD changes), Settings.vue (<md horizontal sub-nav), Chat.vue (<lg session select fallback), FeatureDetail.vue:231 tabs overflow wrapper (one-line), apis/ApiFormModal.vue + apis/ApiTable.vue + views/APIs.vue (busy states + acting guard), Features.vue/Defects.vue/Templates.vue (3 toast deletions per PM ruling).
**Tests:** kb.spec +2 (dirty route-leave confirm cancel-keeps-draft / confirm-leaves), feature-detail.spec +1 route-leave, 375px viewport smoke ×2 (Settings sub-nav as horizontal links; Chat session select), designs/apis e2e for busy states (route delay → disabled+spinner), toast deletions verified by absence assertions in existing flows.
**Interface:** useDirtyConfirm options gain `{ title?: () => string; message?: () => string }` overrides (default common.discard*, FeatureDetail call sites unchanged).

### Task C: labels.ts → i18n dictionary (full sub-plan in batch3-appendix-labels.md)

**Files:** zh-CN.ts/en-US.ts (+label.* namespace, ~75 keys ×2), ui/labels.ts (13 name fns + indexedBadge + rbacDeniedText switch to labelT; delete pick/isEN; delete SPEC_AUTO_LATEST_FROZEN dead export), ui/specGroups.ts + its spec (SPEC_LEGACY_GROUP_LABEL → specLegacyGroupLabel()), FeatureDetail.vue:182,288 + Repos.vue:46 templates (t() calls), ui/ScanImportDialog.vue:86-100 (use scanRowStatusName fn), labels.spec.ts unchanged-and-green.
**Steps (each its own commit):** ① dictionaries first (parity) ② name fns switch (labels.spec byte-locked) ③ rbacDeniedText parameterized ④ constants: legacy fn + templates + ScanImportDialog + deletions (e2e: feature-archive E2/E5 + i18n.spec) ⑤ cleanup pick/isEN + header comment.
**Hard gate:** labels.spec.ts NOT edited (byte-lock); coverage thresholds still ≥70 on labels.ts.

### Task D: designs composable abstraction (full sub-plan in batch3-appendix-designs.md)

**Files:** create src/views/designs/{useDesignsCrud.ts, DesignStatusCell.vue, DraftActionsCell.vue, __tests__/useDesignsCrud.spec.ts}; slim DatabaseDesigns.vue (~170) + EnumDesigns.vue (~175).
**Steps:** ① shared cells (byte-identical DOM) → designs.spec green ② composable + DatabaseDesigns → designs.spec case 2 ③ EnumDesigns → designs.spec case 1 + full e2e ④ useDesignsCrud.spec (PUT echo bodies + cancel-paths).
**Hard gate:** PUT body unit test asserts Enum echoes project_id+code, DB echoes repo_id+status+source and neither echoes the other's fields.

### Task E: FeatureDetail 12-step split (full sub-plan in batch3-appendix-featudetail.md; run only after T-C)

**Summary:** step 0 baseline → 1 api/features.ts (41 call sites) → 2 useFeatureDetail(ctx+provide/inject, deep-link consumption stays in shell) → 3 ExecTab → 4 Exploration+Cases → 5 Releases+ReleaseModal → 6 AcceptanceTab (full e2e milestone) → 7 SysreqTab+Modal → 8 PlanTab → 9 SpecTab (full e2e milestone) → 10 Requirements card + 4 modals + FeatureHeaderCard → 11 WorkflowCard + useWorkflowRuns → 12 shell cleanup (full e2e + coverage). Every new file lands with its own spec (coverage gate). Tab order + `?run=`/`?tab&sr=` + polling lifecycle contracts pinned by named e2e per step.

## Execution order & collision map

A (17 files) → B (KB/Settings/Chat/FD-guard-only/APIs/Features/Defects/Templates — APIs·Features·Defects·Templates·KB all touched by A) → C (labels + FD:182,288 + Repos:46 — after B's FD guard edit, no overlap) → D (designs only, independent but serialized for e2e port) → E (FD full). PM items folded into B. Deferred (not this batch): E范式/F tabs composable/I 表格收敛/PM P1-1..3/P1-7 剩余/two PM form proposals (await user ruling).
