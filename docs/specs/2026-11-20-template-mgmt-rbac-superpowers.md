# Template Management: Kinds, Superpowers Toggle, Lead Roles (2026-11-20)

## 0. Scope & rulings (synthesized from PM / UIUX / architect consults)

User goal: a real document-template management feature covering every generation slot,
a superpowers-vs-template switch for spec/plan, and role-gated management. Fixture
deepening is explicitly deferred to a later batch (only minimal demo-user wiring lands
here so e2e stays green).

Locked decisions:

- **D1 Roles**: four NEW global groups `product_lead` / `development_lead` /
  `testing_lead` / `operations_lead`. Leads are ADDITIVE groups (a user keeps their
  functional group and may also hold the lead group of that function).
- **D2 Action**: single new action **`template:write`** (no per-kind split — versioning
  + audit + run pins absorb the misuse risk; kind×lead ownership stays informational
  in the UI). Granted to the four lead groups; admin passes via the admin bypass.
  Menu `templates` RequiredAction switches `entity:write` → `template:write`
  (deny-only visibility unchanged).
- **D3 Template kinds**: `requirement` (B1, NEW), `spec`, `plan`, `testcase`, `release`
  (+ existing `perception`, untouched this batch). Seed "Requirement Default" carrying
  the B1 extraction instruction; run-pin whitelist grows `requirement`.
- **D4 Switch storage**: settings keys `gen.spec.engine` / `gen.plan.engine` =
  `superpowers` | `template`, default `superpowers`. Read-side whitelists invalid
  values back to the default. NOT a Template field (switch ≠ content asset; avoids
  fake versions breaking run pins).
- **D5 Run pinning**: `WorkflowRun.Engines` (JSON `{"spec":"superpowers","plan":...}`)
  frozen at CreateRun; B4/B5 read the pinned value, falling back to the live setting
  for legacy runs. Mid-run flips cannot change a shard's engine mid-feature.
- **D6 Superpowers path**: B4/B5 call a sync `DocGenerator` injected into the engine
  (engine stays decoupled from the agent package). The server-side implementation
  materializes the superpowers plugin and runs the claude executor with an SDD
  doc-writing prompt in a scratch dir. Failure of ANY kind (executor unavailable,
  plugin materialization, timeout `gen.<kind>.timeout` default 300s, empty output)
  degrades to the existing template-render path; the node output records
  `"engine": "superpowers" | "template" | "template-degraded"`.
- **D7 B1 wiring**: `llmParsePRD`'s hardcoded system prompt becomes the `requirement`
  template (prompt text only; the JSON schema stays in code so a broken template
  cannot kill structured parsing). Rule fallback untouched.

## 6. Rework (same evening, user ruling): project-scoped leads + project owner

D1/D2 were reworked before release — no global lead groups ship:

- **Function leads are per-project designations**: `ProjectMember.LeadGroup`
  (product|development|testing|operations|"") — set by the project owner/sysadmin via
  `PUT /projects/:id/members/:uid/lead`. A non-empty designation grants the IMPLICIT
  `"lead"` overlay role in that project (overlay rows: owner/lead → template:write).
  The four `*_lead` global groups never shipped; Seed deletes any rows a dev database
  picked up from the unreleased first cut.
- **Project owner**: creator becomes owner at create (auto-member row, role=owner).
  Project content/config writes (`PUT /projects/:id`) are owner+sysadmin only —
  material:write keeps create/delete. Lead designation likewise owner-only.
- **Template CRUD + engines PUT** now guard `requireAnyProject("template:write")`
  (admin globally, or owner/function lead through the any-project overlay).
- **Frontend capability**: `/auth/me` ships `granted_actions` (global matrix ∪
  any-project overlay through effective roles); `auth.can()` consults it, so
  project-derived rights (template:write for owners/leads) surface in DeniedButtons.
  Projects list rows carry `my_role`/`my_lead`; the edit action is owner-gated and the
  members modal gains role selects + a 负责人 (lead-of-function) column for owners.
- **Demo fixture** (both languages, structural — no new copy): pm/dev/qa/ops carry
  their function's LeadGroup on the Jiade membership rows; dev2/qa2 stay plain members
  (the template-menu contrast pair). Creator auto-owner applies to e2e-created projects.
- **D8 Visibility vs tasks**: menu registry (RequiredAction) governs feature
  visibility only; todos/assignments stay on the existing gate/assignee systems. No
  new coupling, no new tables.

Deferred (explicitly out): per-kind read tiers for functional groups, template
approval flow, per-project engine overrides, fixture deepening (lead personas in the
demo narrative).

## 1. Backend changes

1. `model.BuiltinGroups` + `GroupDisplayMap` += the four lead groups (zh display
   产品负责人/开发负责人/测试负责人/运维负责人). `store.Seed` creates them; role_matrix
   seed adds `template:write` rows.
2. Menu registry seed row `templates.RequiredAction = "template:write"` (idempotent
   upsert converges existing DBs).
3. Template CRUD: POST/PUT guarded by `template:write` (GET list/preview stays
   auth-open — page load only). New `GET/PUT /api/templates/engines`
   `{spec,plan:"superpowers"|"template"}` guarded `template:write`; values
   whitelisted; audit `template.engine`.
4. `WorkflowRun.Engines` column + `Store.RunEngineOf(runID, kind)` (pinned → live
   setting → default). `CreateRun` freezes both spec/plan values.
5. Engine `DocGenerator` interface + nil-safe injection; `b4Spec`/`b5Plan` route by
   pinned engine with per-shard fallback and `engine` field in node output JSON.
6. `superpowersDocGen` in the server package: resolve the seeded default SDD plugin
   row → materialize (degrade-on-fail mirrors the runner policy) → executor Run in
   `<dataDir>/agent/docgen` with timeout → return final text as the document.
7. `llmParsePRD(featureID, runID, shard)`: system prompt from the pinned
   `requirement` template (fallback: built-in constant when no template).
8. Demo seed minimal wiring: pm@/dev@/qa@/ops@ gain their function's lead group
   (both language bundles) so the demo world demonstrates the gating.

## 2. Frontend changes (Templates.vue)

- Kind filter dropdown top-right (microservice-filter precedent), options limited to
  the six kinds.
- "Generation strategy" bar above the list: spec/plan toggle rows (daisyUI toggle,
  role=switch). Writers (template:write) toggle; others see a state capsule
  (superpowers / custom templates) — never a disabled control.
- Fallback banner when a kind's switch is ON (info tone, aria-live), "fallback" ghost
  badge on that kind's rows; templates remain fully editable.
- "Set as default" inline action on non-default rows (optimistic + toast); editor
  modal drops the is_default checkbox (single write path).
- i18n keys + data-testids per the UIUX consult (§5/§6 there); zh/en parity.
- Lead group labels in the org/group dictionary.

## 3. Tests

- Unit: lead groups seeded + matrix rows; menu registry converged; engines endpoint
  whitelist + guard; CreateRun freezes engines; B4/B5 routing (template when pinned
  template; superpowers→degraded when generator fails); B1 prompt from template;
  requirement kind in pin whitelist.
- e2e: templates page (filter, strategy bar states, set-default, fallback badge),
  permission split (dev2@ no menu; dev@ lead sees + toggles).

## 4. Sequencing note

Implementation order: model/store/RBAC → engine routing + docgen → API → frontend →
unit → e2e. Fixture batch (lead personas, richer template seeds in the demo world)
follows separately per the user's instruction.

## 5. As-built deltas (post-review notes)

- **docgen registry resolution**: PluginItem.GitURL is runtime-only — the docgen path
  resolves it from the plugin registry via RegistryID (mirroring buildPluginSnapshot);
  local items point at `<dataDir>/agent/plugins/<name>`.
- **Read-only visitor tier dropped**: with the deny-only menu on template:write there
  is no persona that can open the page without write rights — the old "PM 只读预览"
  e2e scenario was replaced by the plain-member invisibility/403/redirect scenario
  (PM now holds product_lead in the demo wiring). The UI keeps its DeniedButton
  fallbacks purely defensively.
- **Settings whitelist**: gen.{spec,plan}.{engine,timeout} joined KnownSettings
  (SetSetting rejects unknown keys).
- **Editor default kind**: the create modal now defaults to `requirement` (the kind
  list is all six kinds); `is_default` is only settable at create — afterwards the
  inline row action owns it (single write path).
