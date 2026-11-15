# RBAC Denied-Expression Matrix (Disabled-Semantics Normalization, UIUX Mode-Debt C+D)

- Date: 2026-11-15
- Status: implemented (acceptance baseline for review item C)
- Inputs: UIUX investigation (three colliding "disabled" semantics), WAI-ARIA `disabled` vs `aria-disabled`, daisyUI 5 button ruleset, RBAC v2 spec `2026-11-11-rbac-menus-project-scope-spec.md` (DR1/DR8, D4 narrowing)

---

## 0. Problem

Before this change, three unrelated meanings shared the visual "grayed out" affordance:

| # | Situation | Old expression | Defect |
|---|---|---|---|
| 1 | Permission denial (user lacks the action) | `:class="{ 'btn-disabled': !canWrite }"` + silent `if (!canWrite) return` in the handler (~45 sites / 17 files) | daisyUI's `.btn-disabled` sets `pointer-events:none` and the native button was never `disabled`: touch got zero feedback, keyboard Enter silently did nothing |
| 2 | Transient state (saving / busy / not dirty) | native `:disabled` | correct — left as is (two KnowledgeBase state buttons misused pattern 1 and were moved here) |
| 3 | Navigation into a page the user may only read | `router-link` + `aria-disabled="true"` + `opacity-50` + title | correct — link stays focusable/activatable, the page opens read-only |

WAI-ARIA draws exactly the line pattern 1 was missing: `disabled` = removed from interaction (state), `aria-disabled` = focusable and activatable, the author explains why. Permission denial is an explainable fact about the user, not a transient machine state, so it belongs on the `aria-disabled` side.

## 1. The three denied expressions (target semantics)

| Expression | Semantics | Affordance | Feedback on activation | Implementation |
|---|---|---|---|---|
| **hidden** | the menu / settings section is not rendered at all | none | n/a | server `GET /menus` (matrix-derived, `menu_registry` scope/`required_action`); `Settings.vue` renders only visible sections; sidebar renders only visible rows |
| **aria-disabled + reason** (in-page write buttons) | the button is present and visible but the user lacks the action | focusable, activatable, `btn-disabled` visual kept, hover title = reason | warning toast (`rbacDeniedText([...])`), click swallowed, no request emitted | `web/src/ui/DeniedButton.vue` (`denied` / `deniedReason` props) |
| **enterable read-only** (navigation grayed) | the nav link stays usable; the page behind is read-only | focusable, activatable, `opacity-50` + title = reason | none on the link; write affordances inside the page use expression 2 | `Layout.vue` `router-link` with `:aria-disabled="item.denied"` |

State disable (native `:disabled`) is intentionally **not** part of this matrix — it is the correct expression for machine states (saving, in-flight, not dirty) and stays where it is.

One CSS note, the reason `DeniedButton` also carries a `btn-denied` class: daisyUI maps `.btn:is(.btn-disabled, :disabled, [aria-disabled=true])` to `pointer-events:none`. For a state-disabled button that is right; for an aria-disabled button it would swallow the very click that is supposed to explain the denial. `web/src/style.css` restores `pointer-events:auto` for `.btn.btn-denied:not(:disabled)` (unlayered, so it beats daisyUI's layered utilities; `:not(:disabled)` keeps a pass-through state disable authoritative).

## 2. Role × surface matrix (demo seed, frontend `auth.can` — global matrix only, no project overlay)

Global matrix source of truth: `internal/store/store.go` `SeedRbacDefaults`. Frontend gates shown per page. Roles: `admin` (is_admin pass-through), `product` (pm@jiade.demo), `development` (dev@jiade.demo), `testing` (qa@jiade.demo), `project_admin` (padmin@jiade.demo), `architect` (arch@jiade.demo). `-` = no matrix row = denied.

| Surface (page / nav) | Gate | admin | product | development | testing | project_admin | architect | Expression |
|---|---|---|---|---|---|---|---|---|
| Sidebar menus (flow/design/kb groups) | menu `required_action` via `GET /menus` | all visible | flow visible | flow visible | flow visible | materials only | audit only | hidden (row absent) |
| Materials menus: projects / repos / databases | `material:write` (scope=global, no overlay — D4) | ✓ | ✗ | ✗ | ✗ | ✓ | ✗ | hidden |
| Settings sections: llm / plugins / org / audit | per-menu `required_action` | ✓ | ✗ | ✗ | ✗ | ✗ | audit only | hidden (deep link redirects to first visible section) |
| `/materials/repos` · `/materials/databases` · `/redis-keys` · `/enum-designs` · `/database-designs` · `/settings/templates` · `/settings/probes` · `/settings/plugins` write buttons | `entity:write` | ✓ | ✗ | ✓ | ✗ | ✗ | ✗ | aria-disabled + reason (`DeniedButton`) |
| `/features` · `/sprints` · `/materials/projects` write buttons | `feature:write` | ✓ | ✓ | ✓ | ✓ | ✗ | ✗ | aria-disabled + reason |
| `/defects` · `/defects/:id` write buttons | `defect:write` | ✓ | ✗ | ✓ | ✓ | ✗ | ✗ | aria-disabled + reason |
| `/test-cases` write buttons | `testcase:write` | ✓ | ✗ | ✓ | ✓ | ✗ | ✗ | aria-disabled + reason |
| `/knowledge-base` management cluster | `kb:write` (global: admin only; backend-only owner/maintainer overlay) | ✓ | ✗ | ✗ | ✗ | ✗ | ✗ | aria-disabled + reason |
| `/settings/org` users tab buttons | `org:write` | ✓ | ✗ | ✗ | ✗ | ✗ | ✗ | aria-disabled + reason |
| `/settings/org` matrix + menu-visibility controls | `matrix:write` | ✓ | ✗ | ✗ | ✗ | ✗ | ✗ | aria-disabled + reason (toggle inputs stay native `:disabled`) |
| `/releases` archive / resend | `gate:confirm` | ✓ | ✓ | ✓ | ✓ | ✗ | ✓ | aria-disabled + reason |
| `/chat` send, Chat nav link | `chat:use` | ✓ | ✓ | ✓ | ✓ | ✗ | ✓ | nav link: enterable read-only (`Layout.vue`); send button: aria-disabled + reason |
| Deep link into any list page (e.g. PM → `/materials/repos`) | reads unrestricted | — read — | read ok | read ok | read ok | read ok | read ok | enterable read-only; in-page writes per rows above |

Examples of the same action landing on different expressions — the point of the matrix:

- PM (`product`) and materials: **menu hidden** (sidebar never offers it), but a deep link opens the page **read-only** with every write button **aria-disabled + reason**.
- DEV (`development`) and knowledge base: menu visible, page readable, management cluster **aria-disabled + reason** (`kb:write=false` globally).
- Any role and chat (if `chat:use` is switched off in the matrix): nav link grayed but **enterable**, history readable, send button **aria-disabled + reason**.

## 3. Evidence (current-code anchors)

1. **hidden** — `web/src/views/Settings.vue` (section sub-nav renders only rows from `GET /menus`, "invisible sections are not rendered"; deep-link fallback redirects); sidebar rows in `web/src/views/Layout.vue` come from the same `auth.menus`.
2. **aria-disabled + reason** — `web/src/ui/DeniedButton.vue` + `web/src/ui/__tests__/DeniedButton.spec.ts`; e2e pins: `web/e2e/rbac.spec.ts` "pm：/materials/repos 写按钮 aria-disabled…" (aria attribute, btn-disabled visual, pointer + keyboard Enter toast, zero write requests) and `web/e2e/knowledge-base.spec.ts` DEV-readonly case.
3. **enterable read-only** — `web/src/views/Layout.vue` nav `router-link`s (`:aria-disabled="item.denied ? 'true' : undefined"`, `opacity-50`, title reason).

## 4. Known deviations (recorded, out of scope here)

- ~~`FeatureDetail.vue` still carries the old class-hack pattern; the file is scheduled for a full split and migrates with it (mandate: untouched this round).~~ Migrated in the batch3 final review (I-1): the FeatureDetail family — the shell plus its split children `FeatureHeaderCard` / `WorkflowCard` / `SysreqTab` / `CasesTab` / `ReleasesTab` / `AcceptanceTab` — now expresses every permission-denied write entry through `DeniedButton` (21 buttons), and the `if (!canXxx) return` handler guards died wherever the migrated button became the sole entry (kept where a non-button entry shares the handler: sprint re-attach select, cases result select, and the workflow layer's pause/resume/branch). Residual exceptions recorded below are the family's remaining deviations, not the class hack.
- `ReleasesTab` archive now gates on `gate:confirm` (batch3 final review I-2, matching the backend's `POST /releases/:id/archive` permission code — `DeniedButton` + handler guard, double-locked). Its edit button still gates on `canWrite` (`feature:write ∧ prd:write`) while the backend `PUT /releases/:id` requires `gate:confirm` — permission-logic drift of the same class as the Materials deviation below, to be reconciled when the gate is re-pointed.
- Materials write buttons gate on `entity:write` while the backend moved repo/database CRUD to `material:write` (D4) — so `project_admin` (backend-allowed) sees a denied button, and `development` (frontend-allowed, backend-denied on repos since D4) can open a dialog whose save will 403. Permission-logic drift, not an expression drift; to be reconciled when the gates are re-pointed.
- `WorkflowCard` pause/resume keep `:disabled="acting || !canWrite"` — a native state disable that still mixes the `acting` machine state with the `!canWrite` permission denial (pre-dates the family migration; the workflow layer keeps its guards for them). The gate-adjacent branch button carries no permission expression at all (silent handler guard; backend gate `gate:confirm`). Both are accepted leftovers of the D pause task, recorded for a later pass.
- Destructive items inside dropdown "more ▾" menus keep native `:disabled` (delete-item convention, `Repos.vue`); native-disabled menu items cannot be focused/activated at all, which is accepted there.
- Modal save buttons (state semantics) keep native `:disabled`; the two KnowledgeBase edit-mode buttons were moved from the class hack to native `:disabled` in this round.

## 5. Acceptance criteria (what "done" means for C)

1. No remaining `:class="{ 'btn-disabled': !canX }"` permission pattern anywhere (grep-clean since the batch3 final review took the FeatureDetail family; `PaginationBar`'s static ellipsis span and `DeniedButton` itself are the only other occurrences).
2. Every permission-denied in-page write button: `aria-disabled="true"`, `btn-disabled` class, hover title with `rbacDeniedText`, activation (pointer or Enter) → warning toast, zero write requests.
3. State disables are native `:disabled` everywhere (KnowledgeBase edit pair included).
4. Navigation denial unchanged: link focusable, page opens read-only.
5. Pinned by: `DeniedButton.spec.ts` (4 unit tests), `rbac.spec.ts` aria-disabled e2e (PM `/materials/repos` case; the batch3 final review added the QA FeatureDetail-family case pinning header advance, workflow gate approve/reject and release archive — pointer + Enter toast, zero write requests), `knowledge-base.spec.ts` dirty/save `toBeDisabled` + DEV-readonly aria assertions.
