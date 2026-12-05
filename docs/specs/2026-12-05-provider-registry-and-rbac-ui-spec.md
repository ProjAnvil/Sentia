# Provider Registry and Product-Function Permission UI Spec

Date: 2026-12-05  
Status: Confirmed for implementation  
Branch: `feat/provider-registry-rbac-ui`

## 1. Goal

Replace task-slot LLM settings with a provider registry.

Admin can add multiple providers.  
Admin can mark one provider as global.  
Every product function inherits the global provider by default.  
Every product function can bind its own provider.

Redesign the role and permission page.  
The page must group permissions by product function.  
The page must hide internal action codes.  
Roles may grow.  
The page must use a role selector instead of a role matrix.

## 2. Non-Goals

No migration from old LLM settings.  
Old `llm.base`, `llm.key`, `llm.model`, and `llm.task.*` settings are removed.

No native provider adapters.  
All providers use the existing OpenAI-compatible `/chat/completions` protocol.

No provider-level failover.  
No load balancing.  
No role deletion flow in this spec.

## 3. Provider Registry

### 3.1 Tables

```sql
CREATE TABLE llm_providers (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  base_url TEXT NOT NULL,
  api_key_enc TEXT NOT NULL,
  model TEXT NOT NULL,
  is_global INTEGER NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL
);

CREATE UNIQUE INDEX llm_providers_one_global
ON llm_providers(is_global)
WHERE is_global = 1;

CREATE TABLE llm_provider_bindings (
  feature_id TEXT PRIMARY KEY,
  provider_id TEXT NOT NULL REFERENCES llm_providers(id)
);
```

`llm_providers.is_global = 1` marks the global provider.  
The partial unique index enforces one global provider.

`llm_provider_bindings` stores per-feature overrides.  
A missing binding means inherit global.  
A present binding means use the bound provider.

### 3.2 Feature IDs

The resolver supports these feature IDs:

| ID | Product function |
|---|---|
| `requirement` | Requirements analysis |
| `spec` | Spec generation |
| `plan` | Plan generation |
| `testcase` | Test case generation |
| `release` | Release document generation |
| `chat` | AI chat |
| `perception` | Perception analysis |
| `kb` | Knowledge base processing |
| `document_vision` | Document image reading |

The resolver rejects unknown feature IDs.

### 3.3 Resolution

Resolution order:

1. Read `llm_provider_bindings` by `feature_id`.
2. If found, load the bound provider.
3. If absent, load `llm_providers` where `is_global = 1`.
4. If absent, return unavailable.

Binding wins over global.  
No hidden fallback to old settings.

### 3.4 API Key

The database stores `api_key_enc`.  
The store encrypts the key with the existing vault.

API responses return:

```json
{ "key_set": true }
```

API responses never return the plaintext key.

On update, an empty `key` keeps the existing key.  
A non-empty `key` replaces the stored key.  
Logs and audit rows never contain the plaintext key.

### 3.5 Provider API

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/llm-providers` | List providers, global id, bindings, key flags |
| POST | `/api/llm-providers` | Create provider |
| PUT | `/api/llm-providers/:id` | Update provider |
| DELETE | `/api/llm-providers/:id` | Delete provider |
| PUT | `/api/llm-providers/:id/global` | Set global provider |
| PUT | `/api/llm-providers/bindings/:featureId` | Bind feature to provider |
| DELETE | `/api/llm-providers/bindings/:featureId` | Clear binding and inherit global |
| POST | `/api/llm-providers/test` | Test provider connection |

All endpoints require admin access.

### 3.6 Validation

Create and update validate:

- `name` not empty
- `name` unique
- `base_url` is http or https
- `model` not empty
- `key` present on create

Bindings validate:

- `feature_id` is known
- `provider_id` exists

Deletion validates:

- provider is not global
- provider has no binding

Rejected deletion returns conflict.

### 3.7 Resolver API

Add:

```go
llm.NewProviderFor(st *store.Store, featureID string) (llm.Provider, error)
```

Add chat model resolver:

```go
perception.NewChatModelForFeature(st *store.Store, featureID string) (language.ChatModel, error)
```

The provider resolver reads database rows on each call.  
Settings changes take effect without restart.

### 3.8 Wiring

Replace legacy usage in:

- `internal/workflow/engine.go`
- `internal/server/shards_revise.go`
- `internal/chatbot/agent.go`
- `internal/perception/agent.go`
- `internal/kb/service.go`
- `internal/server/server.go`
- `internal/server/prdtranscribe.go`
- `cmd/sentia/main.go`

Remove old task-slot provider injection:

```go
eng.LLMFor = func(task string) llm.Provider { return llm.NewDynamicTask(st, task) }
```

Replace with feature-aware resolution.

### 3.9 Removed Settings

Remove from `KnownSettings`:

- `llm.base`
- `llm.key`
- `llm.model`
- `llm.task.requirement.*`
- `llm.task.spec.*`
- `llm.task.plan.*`
- `llm.task.testcase.*`
- `llm.task.release.*`

Keep:

- `llm.mask`
- `llm.embed_provider`
- `llm.embed_model`

### 3.10 Model Catalog

Document parsing visual model options come from providers.

Each provider contributes one model.  
The model label includes provider name and model name.

Selected value uses provider id.  
The parser config stores `vision_provider_id`.

Old `vision_model` values are removed.

### 3.11 UI

The Integrations page provides:

- provider list
- create and edit drawer
- masked key field
- global provider selector
- feature binding table
- clear-binding action
- connection test

Each feature row shows:

- product function name
- effective provider
- source: global or own binding

## 4. Permission UI

### 4.1 Information Architecture

The role and permission page uses:

- page title
- role selector
- search box
- product-function cards

The role selector supports dynamic roles.  
Adding a role does not change the page structure.

The action matrix layout is removed.

### 4.2 Product-Function Groups

| Group | Permissions |
|---|---|
| 审计 | 查看审计日志 |
| 知识库 | 添加知识库, 管理知识库 |
| 需求与流程 | 查看需求, 管理需求, 管理 PRD 与规格, 审批流程 |
| 测试与缺陷 | 管理测试用例, 管理缺陷 |
| AI 能力 | 使用 AI 对话, 配置模型服务, 管理插件 |
| 组织与人员 | 管理人员与组织 |
| 物料管理 | 管理设计物料, 管理项目物料 |
| 角色与权限 | 配置角色权限 |

### 4.3 Hidden Codes

The UI must not show these codes:

- `audit:read`
- `kb:add`
- `kb:write`
- `feature:read`
- `feature:write`
- `prd:write`
- `gate:confirm`
- `testcase:write`
- `defect:write`
- `chat:use`
- `llm:write`
- `plugin:write`
- `org:write`
- `entity:write`
- `material:write`
- `matrix:write`

Codes stay in:

- database
- API payloads
- server authorization checks

### 4.4 Preserved API

The UI still calls:

```http
PUT /api/matrix
```

Payload stays:

```json
{ "role": "product", "action": "audit:read", "allowed": true }
```

No backend permission change is required.

### 4.5 Menu Visibility Tab

The menu visibility tab must:

- hide raw menu keys
- show product-facing menu names only
- remove action codes from disabled tooltips
- use product-facing permission names in hints

### 4.6 i18n

Add dictionaries for:

- group titles
- permission names
- provider UI labels
- feature names
- validation messages
- empty states

Both `zh-CN` and `en-US` must stay aligned.

## 5. Tests

### 5.1 Backend

- provider CRUD
- one global provider constraint
- key encryption
- key masking
- binding precedence
- inherit behavior
- unknown feature rejection
- provider deletion guards
- resolver behavior per feature

### 5.2 Frontend

- provider list rendering
- provider create and edit
- global provider switch
- feature binding save
- clear binding
- key remains masked
- role selector rendering
- product group titles visible
- action codes absent
- toggle still writes raw action
- menu visibility hints contain no action codes

### 5.3 E2E

- add provider
- set global provider
- bind one feature
- verify effective provider
- switch role and change one permission
- reload and verify persistence

### 5.4 Gates

Run:

- `go test ./... -count=1`
- `npm run test:unit`
- `npm run typecheck`
- `make lint-error-codes`
- targeted e2e
- build check

## 6. Acceptance Criteria

- Multiple providers can be stored.
- Exactly one provider can be global.
- Every feature inherits global by default.
- Every feature can bind its own provider.
- All LLM call sites use the resolver.
- Old LLM settings no longer exist.
- Role page uses a role selector.
- Role page shows product-function cards.
- Role page hides action codes.
- Existing RBAC writes still use raw actions.
- All gates pass.
