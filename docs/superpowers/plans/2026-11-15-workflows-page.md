# Workflows Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A dedicated /workflows page visualizing B1-B8 main-workflow runs — chain view, initiator, next-gate owning group, open-to-group confirmation, and assignable-to-person gates.

**Architecture:** Backend first (global run list + node assignee + assign API), then the page (list + expandable B1-B8 stepper + assign interaction), reusing the WorkflowCard stepper visual language. Gate approval stays the existing approve API (assignment is ownership marking, not a lock — 409 already guards concurrency).

**Tech Stack:** Go/Fiber backend (gorm AutoMigrate adds the column), Vue 3.5 frontend (useAsyncPage four-state, DeniedButton, labels/menu i18n), vitest + Playwright (baseline 129+1skip / unit 379 / typecheck 0 / lint 4/4).

**Spec:** This plan + user ruling 2026-11-15 (page form over toolbox/inbox; claim = open-to-group + assignable by privileged users).

## Global Constraints

- English-only comments (lint [4b]); i18n keys BOTH dictionaries; e2e selectors role/text/[data-code]/data-testid; commits never touch internal/webui/dist; new backend errors MUST register errcodes; every task ends typecheck+unit+targeted e2e green.
- User ruling: assignment does NOT block other group members from confirming (gateRoleAllowed unchanged); assignee is an ownership marker surfaced in the list.

## Review Focus

1. **Assignment validation** — assignee must belong to the node's GateRole group (or be admin); invalid target rejected with a coded error, not 500. Pinned by backend unit test.
2. **List semantics** — waiting_gate runs surface with current node + gate_role + assignee; running/done included (filterable); my-group runs flagged. Pinned by e2e.
3. **Stepper fidelity** — B1-B8 order/status glyphs match WorkflowCard's language (labels from WorkflowSteps statics). Pinned by component test + e2e snapshot of statuses.
4. **Menu/RBAC** — new menu row visible to feature:read holders (all roles), hidden for denied; no new permission code. Pinned by sidebar e2e.
5. **Concurrent-safe assign** — assigning to a non-waiting node → 409 (ErrGateNotWaiting path), same as approve. Pinned by backend test.

---

### Task 1 (backend): global run list + assignee column + assign API

**Files:** internal/model/types.go (WorkflowNode.Assignee), internal/store/workflow.go (ListAllRuns w/ current-node join, SetNodeAssignee), internal/server/server.go (routes), internal/errcode (codes), store tests + server tests.
**Interfaces (produces):**
- `GET /api/runs` → `[{id, feature_id, feature_name, status, current_node, branch_of, created_by, created_at, updated_at, current: {node_id, title, status, gate_role, assignee}}]`; query `status=waiting_gate` filter.
- `POST /runs/:id/nodes/:node/assign` body `{user_id}` → 200; perms: `gate:confirm` + assignee∈GateRole group (or admin); codes: `GATE_NOT_WAITING`(reuse 409), `VALIDATION_INVALID_PARAM`(bad user), `GATE_ROLE_REQUIRED`(target not in group).
- Model: `Assignee string json:"assignee" gorm:"size:255"` on WorkflowNode (user name string, matching CreatedBy convention).

Steps: ① RED store/server tests (list aggregation shape; assign happy + wrong-group + non-waiting 409) ② implement ③ gates: `go build ./... && go vet ./... && go test ./internal/... ` + lint-error-codes ④ commit.

### Task 2 (frontend): /workflows page

**Files:** web/src/router.ts (+route, Layout child), web/src/views/Workflows.vue (four-state list), web/src/views/workflows/{RunChain.vue (B1-B8 stepper), __tests__/*}, web/src/api/workflows.ts, i18n zh/en (menu.workflow + workflows.* keys), menu seed row (backend store.go, rides Task 1 or here — coordinate), Layout menuLabel.
**Consumes:** Task 1 APIs; DeniedButton; useAsyncPage; labels groupName for gate_role badges.
**Behavior:** waiting_gate rows first (my-group badge「待我组确认」/ assignee==me「指派给我」), chain expansion per row (B1-B8 steps with status glyphs, current gate highlighted with owner group), row click → FeatureDetail ?run=; assign button on waiting gates (gate:confirm holders) → user picker (promptDialog-style or select of group members from GET /users filtered by group) → POST assign → reload.
Steps: ① RED component test (RunChain renders 8 steps/status) ② implement page+route+menu+assign flow ③ e2e: new workflows.spec.ts (list visible, chain expand, my-group flag via QA, assign via ADMIN, row jump) ④ full gates ⑤ commit.
