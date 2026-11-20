# Org Chart (设置 → 组织管理) — 2026-11-20

Ruling chain: PM/UIUX/architect consultation → LDAP discussion → **LDAP-shaped, locally stored** final call.

## 1. Decision record

- **New concept, orthogonal to RBAC groups.** `groups_` is the role universe of the
  permission matrix (`role_matrix.role`, `MenuVisibility`, chatbot personas). The org
  tree is administrative structure. Adding `parent_id` to `groups_` would explode the
  matrix role columns and turn every org reshuffle into a permission change. `groups_`
  and `user_groups` stay byte-identical; RBAC paths (`GroupsOf` etc.) have zero diffs.
- **LDAP shape, not LDAP machinery.** Borrowed: node types (`department` = ou,
  `group` = groupOfNames), RDN semantics (unique name among siblings), membership
  edges as the multi-identity mechanism (LDAP does the same via `member`), sync
  provenance columns. Not borrowed: DN-as-key, objectClass/schema/OID, the protocol.
  A future external directory connector syncs one-way INTO these tables (upsert on
  `(source, external_id)`); our tables remain the only read source for RBAC/UI.
- **Org lead ≠ project lead.** `user_org_nodes.is_lead` is display/filter metadata
  with zero functional permissions. `ProjectMember.LeadGroup` stays the only source
  of project-level lead designations. Neither reads the other.

## 2. Data model

- `org_nodes`: `id, parent_id (0=root sentinel), name (unique per parent via
  idx_org_nodes_parent_name), type (department|group), source, external_id, sort,
  timestamps`. `source`="" means locally created.
- `user_org_nodes`: composite PK `(user_id, node_id)`, `is_lead`, `created_at`.
- Guards (application layer, inside the write transaction; SQLite single-writer
  makes check+write atomic): cycle (parent-chain walk), depth ≤ `model.OrgMaxDepth`
  (10), sibling name uniqueness, delete blocked while children exist (memberships
  cascade on delete, users never touched), identity cap `store.OrgMaxIdentities`
  (10, anti-fat-finger for drag-drop), lead toggle requires an existing edge.
- User deletion cascades `user_org_nodes` (a removed person never blocks the tree).

## 3. API (all enveloped; writes take `org:write`, reads ride the `feature:read` GET gate)

| Method | Route | Notes |
|---|---|---|
| GET | `/api/org/tree` | count-only by default; `?with_members=1` embeds ≤50/node (`members_truncated`) |
| POST | `/api/org/nodes` | `{name,parent_id,type,sort?}` |
| PUT | `/api/org/nodes/:id` | rename/move (`parent_id`) — move re-runs cycle+depth+RDN checks |
| DELETE | `/api/org/nodes/:id` | childless only |
| GET | `/api/org/nodes/:id/members` | `?limit&offset` paging |
| PUT | `/api/org/nodes/:id/members/:uid` | attach upsert (idempotent, keeps existing lead flag) |
| DELETE | `/api/org/nodes/:id/members/:uid` | detach |
| PUT | `/api/org/nodes/:id/members/:uid/lead` | `{is_lead}`, needs existing edge |
| GET | `/api/users?search=&node_id=&lead=1` | left-pane filters; no params = legacy full list |

Error codes: `ORG_NODE_NOT_FOUND / ORG_NODE_CYCLE / ORG_NODE_DEPTH_EXCEEDED /
ORG_NODE_DUPLICATE_NAME / ORG_NODE_HAS_CHILDREN / ORG_ATTACHMENT_REQUIRED /
ORG_MEMBERSHIP_LIMIT` (73 → 80 registered).

Audit actions: `org.node.create/update/delete`, `org.member.attach/detach/lead`.

## 4. One-time seed (`org.seed.backfill` settings key)

Six top-level `group` nodes named after the builtin role groups (Product,
Development, Testing, Operations, Architect, Project Admin — DB English baseline)
plus a **copy** of `user_groups` as `is_lead=false` memberships, so the page is
populated on day one. FirstOrCreate everywhere; admin edits made after the backfill
are never overwritten. Failure warns and retries next start.

## 5. Frontend (settings → org tab, rebuilt)

Two-pane `lg:grid-cols-[minmax(320px,5fr)_7fr]`, each pane scrolls independently;
below lg: tabs + drawer-end target picker. Left: searchable user list (drag source +
"添加到 ▾" fallback for keyboard/touch/e2e). Right: `menu menu-sm` nested tree,
expand state local, node actions (add child / rename / move-to / delete), member
rows with lead `checkbox-xs` + `badge-primary-soft` and hover-remove, fixed legend
(勾选 = 负责人, multiple allowed). Native HTML5 drag & drop (`.drop-ok` solid /
`.drop-no` dashed ring), no new npm deps. Attach/detach toasts carry a 10s undo.

## 6. Deferred (P1)

Node drag-to-re-parent in the tree (button path ships first), member-count guards
before subtree moves, org-node → role-group mapping (batch permission grants),
external LDAP sync connector (upsert by source+external_id, one-way projection),
per-node paged member drawer on the mobile drawer flow.
