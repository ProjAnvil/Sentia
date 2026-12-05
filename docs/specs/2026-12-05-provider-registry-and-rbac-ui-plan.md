# Provider Registry and RBAC UI Implementation Plan

Date: 2026-12-05  
Spec: `docs/specs/2026-12-05-provider-registry-and-rbac-ui-spec.md`  
Branch: `feat/provider-registry-rbac-ui`  
Baseline: `go test ./... -count=1` passed; web unit 101 files / 755 tests passed.

## Execution Rules

- Use TDD for every task.
- Write the failing test first.
- Run the named verification command and observe failure.
- Implement minimum code.
- Run the same command and observe success.
- Keep code comments in English.
- Keep UI strings in i18n dictionaries.
- Do not write migration code for old LLM settings.
- Do not touch old users or old databases.

## Phase A: Store Models and Repository

### Task A1: Add provider table constants and TDD test

Files:

- `internal/model/table.go`
- `internal/model/provider_test.go`

Action:

- Add constants:

```go
TableSysLLMProviders        = "sys_llm_providers"
TableSysLLMProviderBindings = "sys_llm_provider_bindings"
```

- Add a test that asserts exact table names.

Verification:

```bash
go test ./internal/model -run TestLLMProviderTableNames -count=1
```

Red first: constant undefined.

### Task A2: Add provider model structs

Files:

- `internal/model/types.go`

Action:

- Add these structs:

```go
type LLMProvider struct {
	ID         string    `json:"id" gorm:"primaryKey;size:64"`
	Name       string    `json:"name" gorm:"uniqueIndex;size:128;not null"`
	BaseURL    string    `json:"base_url" gorm:"size:512;not null"`
	APIKeyEnc  string    `json:"-" gorm:"column:api_key_enc;type:text;not null"`
	Model      string    `json:"model" gorm:"size:128;not null"`
	IsGlobal   bool      `json:"is_global" gorm:"not null;default:false"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (LLMProvider) TableName() string { return TableSysLLMProviders }

type LLMProviderBinding struct {
	FeatureID  string `json:"feature_id" gorm:"primaryKey;size:64"`
	ProviderID string `json:"provider_id" gorm:"size:64;not null;index"`
}

func (LLMProviderBinding) TableName() string { return TableSysLLMProviderBindings }
```

Verification:

```bash
go test ./internal/model -count=1
```

### Task A3: Add provider table migration test

Files:

- `internal/store/provider_registry_test.go`

Action:

- Create a test that opens a plain store.
- Assert both tables exist.
- Assert an index that enforces one global provider exists.
- Insert two providers with `is_global = 1` and assert the second insert fails.

Use no raw SQL table names in assertions except checking sqlite schema or GORM migrate result.

Verification:

```bash
go test ./internal/store -run TestProviderTablesMigration -count=1
```

Red first: tables missing.

### Task A4: Add provider tables to migration

Files:

- `internal/store/store.go`

Action:

- In `migrateBase`, add to `AutoMigrate`:

```go
&model.LLMProvider{}, &model.LLMProviderBinding{},
```

- After `AutoMigrate`, create the partial unique index:

```go
if err := s.db.Exec(`
CREATE UNIQUE INDEX IF NOT EXISTS idx_sys_llm_providers_one_global
ON sys_llm_providers(is_global) WHERE is_global = 1`).Error; err != nil {
	return fmt.Errorf("llm provider global index: %w", err)
}
```

Verification:

```bash
go test ./internal/store -run TestProviderTablesMigration -count=1
```

### Task A5: Add provider repository tests

Files:

- `internal/store/provider_registry_test.go`

Action:

- Add tests for:
  - `CreateLLMProvider`
  - `ListLLMProviders`
  - `GetLLMProvider`
  - `UpdateLLMProvider`
  - `DeleteLLMProvider`
  - `SetGlobalLLMProvider`
  - `GlobalLLMProvider`
  - `SetLLMProviderBinding`
  - `ClearLLMProviderBinding`
  - `LLMProviderBinding`

Verification:

```bash
go test ./internal/store -run 'TestLLMProvider' -count=1
```

Red first: methods undefined.

### Task A6: Implement provider repository

Files:

- `internal/store/provider_registry.go`

Action:

- Implement methods from A5.
- Use `s.vault.Encrypt("enc:"+key)` style only if it matches existing vault convention.
- Store the ciphertext exactly as returned by `vault.Encrypt`.
- `DecryptLLMProviderKey` returns plaintext from `api_key_enc`.
- `UpdateLLMProvider` keeps `api_key_enc` when `key == ""`.
- `SetGlobalLLMProvider` runs in a transaction:

```go
tx.Model(&model.LLMProvider{}).Where("1 = 1").Update("is_global", false)
tx.Model(&model.LLMProvider{}).Where("id = ?", id).Update("is_global", true)
```

- `DeleteLLMProvider` returns an error when provider is global or bound.

Verification:

```bash
go test ./internal/store -run 'TestLLMProvider' -count=1
```

### Task A7: Add provider ID validation tests

Files:

- `internal/store/provider_registry_test.go`

Action:

- Assert unknown provider lookup returns empty or error according to method signature.
- Assert duplicate name create fails.
- Assert global provider is unique.
- Assert bound provider cannot be deleted.
- Assert global provider cannot be deleted.

Verification:

```bash
go test ./internal/store -run 'TestLLMProvider(Delete|Global|Duplicate)' -count=1
```

## Phase B: Provider Resolver

### Task B1: Add feature catalog

Files:

- `internal/llm/provider_feature.go`
- `internal/llm/provider_feature_test.go`

Action:

- Define feature IDs from spec.
- Export:

```go
var ProviderFeatures = []string{...}
func ValidProviderFeature(id string) bool
```

Verification:

```bash
go test ./internal/llm -run TestProviderFeatures -count=1
```

### Task B2: Add resolver tests

Files:

- `internal/llm/provider_registry_test.go`

Action:

- Add a `SettingGetter`-free store stub only if needed.
- Prefer using `*store.Store` from `store.OpenPlain`.
- Test:
  - bound feature wins
  - no binding uses global
  - no global returns unavailable
  - unknown feature returns error
  - provider key decrypts correctly

Verification:

```bash
go test ./internal/llm -run TestNewProviderFor -count=1
```

Red first: resolver undefined.

### Task B3: Implement resolver

Files:

- `internal/llm/provider_registry.go`

Action:

- Add:

```go
type ProviderRecord struct {
	ID      string
	BaseURL string
	Key     string
	Model   string
}

type ProviderStore interface {
	LLMProviderBinding(featureID string) (string, error)
	GlobalLLMProvider() (model.LLMProvider, error)
	GetLLMProvider(id string) (model.LLMProvider, error)
	DecryptLLMProviderKey(enc string) (string, error)
}

func NewProviderFor(st *store.Store, featureID string) (Provider, error)
```

- If the interface creates an import cycle, call store methods directly and keep only `*store.Store`.
- Build `openAI` with the resolved base, key, model.
- Use 120 second timeout.

Verification:

```bash
go test ./internal/llm -run TestNewProviderFor -count=1
```

### Task B4: Add chat-model resolver tests

Files:

- `internal/perception/agent_provider_test.go`

Action:

- Test `NewChatModelForFeature` with a bound provider.
- Test fallback to global.
- Test no provider returns error.
- Assert no reference to `llm.base` remains in this path.

Verification:

```bash
go test ./internal/perception -run TestNewChatModelForFeature -count=1
```

Red first: function undefined.

### Task B5: Implement chat-model resolver

Files:

- `internal/perception/agent.go`

Action:

- Remove `chatModelName`.
- Remove `NewChatModelFor` if no callers remain.
- Add:

```go
func NewChatModelForFeature(st *store.Store, featureID string) (language.ChatModel, error)
```

- It resolves the provider through `llm.NewProviderFor` or a shared provider record resolver.
- It builds the same OpenAI-compatible langchain model from the resolved provider.

Verification:

```bash
go test ./internal/perception -run TestNewChatModelForFeature -count=1
```

## Phase C: Server API

### Task C1: Add provider API tests

Files:

- `internal/server/llm_provider_handlers_test.go`

Action:

- Use existing `designTestApp` or equivalent.
- Test admin-only access for all endpoints.
- Test create, list, update, global switch, bind, clear binding, delete guards.
- Test response never contains plaintext key.
- Test `key_set` is true after create.

Verification:

```bash
go test ./internal/server -run 'TestLLMProvider' -count=1
```

Red first: routes missing.

### Task C2: Implement provider API handlers

Files:

- `internal/server/llm_provider_handlers.go`

Action:

- Define DTOs:

```go
type llmProviderView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	BaseURL  string `json:"base_url"`
	KeySet   bool   `json:"key_set"`
	Model    string `json:"model"`
	IsGlobal bool   `json:"is_global"`
}

type llmProviderPayload struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Key     string `json:"key"`
	Model   string `json:"model"`
}
```

- Implement handlers for all endpoints from the spec.
- Validate URL with `net/url`.
- Reject empty name and model.
- Reject empty key on create.
- Never log the key.

Verification:

```bash
go test ./internal/server -run 'TestLLMProvider' -count=1
```

### Task C3: Register provider routes

Files:

- `internal/server/server.go`

Action:

- Register routes under `/api`:

```go
api.Get("/llm-providers", s.handleListLLMProviders)
api.Post("/llm-providers", s.handleCreateLLMProvider)
api.Put("/llm-providers/:id", s.handleUpdateLLMProvider)
api.Delete("/llm-providers/:id", s.handleDeleteLLMProvider)
api.Put("/llm-providers/:id/global", s.handleSetGlobalLLMProvider)
api.Put("/llm-providers/bindings/:featureId", s.handleSetLLMProviderBinding)
api.Delete("/llm-providers/bindings/:featureId", s.handleClearLLMProviderBinding)
api.Post("/llm-providers/test", s.handleTestLLMProvider)
```

Verification:

```bash
go test ./internal/server -run 'TestLLMProvider' -count=1
```

### Task C4: Implement connection test

Files:

- `internal/server/llm_provider_handlers.go`
- `internal/server/llm_provider_handlers_test.go`

Action:

- Test endpoint accepts `{base_url,key,model}` or `{provider_id}`.
- For a provider id, decrypt the key.
- Call a short `/chat/completions` request with timeout 15 seconds.
- Return ok or validation error.

Verification:

```bash
go test ./internal/server -run TestLLMProviderTestConnection -count=1
```

## Phase D: Wire All LLM Call Sites

### Task D1: Replace workflow provider injection

Files:

- `cmd/sentia/main.go`
- `internal/workflow/engine.go`

Action:

- Remove both `eng.LLMFor = func(task string) ...` lines.
- Replace `taskLLM(task)` with `llm.NewProviderFor(e.St, task)`.
- Keep `Engine.LLM` only for callers without a store.
- For demo/test callers that pass no provider, update tests to create a store provider.

Verification:

```bash
go test ./internal/workflow ./cmd/sentia -count=1
```

### Task D2: Replace shard revision provider

Files:

- `internal/server/shards_revise.go`

Action:

- Replace `llm.NewDynamicTask(s.St, body.Kind)` with `llm.NewProviderFor(s.St, body.Kind)`.

Verification:

```bash
go test ./internal/server -run 'Test.*Revise|Test.*Shard' -count=1
```

### Task D3: Replace chatbot model builder

Files:

- `internal/chatbot/agent.go`

Action:

- Replace `perception.NewChatModel(b.St)` with `perception.NewChatModelForFeature(b.St, "chat")`.

Verification:

```bash
go test ./internal/chatbot -count=1
```

### Task D4: Replace perception model builder

Files:

- `internal/server/server.go`
- `cmd/sentia/main.go`

Action:

- Replace every `perception.NewChatModel(st)` call with `perception.NewChatModelForFeature(st, "perception")`.
- The document parsing hook in `server.go` must use `"document_vision"`.

Verification:

```bash
go test ./internal/server ./cmd/sentia -count=1
```

### Task D5: Replace KB model builder

Files:

- `internal/kb/service.go`

Action:

- Replace `perception.NewChatModel(st)` with `perception.NewChatModelForFeature(st, "kb")`.

Verification:

```bash
go test ./internal/kb -count=1
```

### Task D6: Replace document image transcription

Files:

- `internal/server/prdtranscribe.go`

Action:

- Remove the `model string` parameter from `transcribeImage`.
- Use `perception.NewChatModelForFeature(s.St, "document_vision")`.
- Remove model-name override handling.

Verification:

```bash
go test ./internal/server -run 'TestPRDTranscription' -count=1
```

### Task D7: Remove legacy Dynamic task code

Files:

- `internal/llm/llm.go`
- `internal/llm/llm_test.go`

Action:

- Remove `DynamicTask`, `NewDynamicTask`, task constants, and `Tasks`.
- Keep `Provider`, `openAI`, `noop`.
- Remove or rewrite tests that depend on task-slot settings.
- Keep `Dynamic` only if a non-provider caller still needs it; otherwise remove it.

Verification:

```bash
go test ./internal/llm -count=1
```

## Phase E: Parser Config Provider Binding

### Task E1: Change parser config model

Files:

- `internal/parserconfig/config.go`
- `internal/parserconfig/config_test.go`

Action:

- Replace `FormatConfig.VisionModel` with `VisionProviderID`.
- Replace validation against model names with validation against provider ids.
- Update detection view to provider-based model labels.

Verification:

```bash
go test ./internal/parserconfig -count=1
```

Red first: fields missing.

### Task E2: Change parser config API catalog

Files:

- `internal/server/parser_config.go`
- `internal/server/parser_config_test.go`

Action:

- Replace `configuredModelNames()` with `configuredVisionProviders()`.
- Return provider id, provider name, model name, and vision detection.
- Validate PUT against provider ids.

Verification:

```bash
go test ./internal/server -run 'TestParserConfig' -count=1
```

### Task E3: Update frontend parser config client

Files:

- `web/src/api/parserConfig.ts`
- `web/src/api/parserConfig.spec.ts`

Action:

- Rename `vision_model` to `vision_provider_id`.
- Add provider view fields.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/api/parserConfig.spec.ts
```

### Task E4: Update document parsing page

Files:

- `web/src/views/settings/DocumentParsing.vue`
- `web/src/views/settings/__tests__/DocumentParsing.spec.ts`

Action:

- Vision dropdown selects provider id.
- Dropdown label shows provider name and model.
- Save writes `vision_provider_id`.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/views/settings/__tests__/DocumentParsing.spec.ts
```

### Task E5: Update document parsing e2e

Files:

- `web/e2e/document-parsing.spec.ts`

Action:

- Create a provider during setup.
- Select provider id for PDF vision.
- Assert `vision_provider_id` in API readback.

Verification:

```bash
cd /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web && npx playwright test e2e/document-parsing.spec.ts --output="test-results/docparse-$(date +%s)"
```

## Phase F: Remove Old LLM Settings and Build Provider UI

### Task F1: Remove old settings keys

Files:

- `internal/store/entities.go`
- `internal/server/specplan_handlers.go`
- `web/src/views/settings/Integrations.vue`

Action:

- Remove global `llm.base/key/model` keys from `KnownSettings`.
- Remove `init()` task slot registration.
- Remove old LLM form and per-task form from Integrations.
- Keep `llm.mask`, `ci.webhook`, embedding settings.

Verification:

```bash
go test ./internal/store ./internal/server -count=1
```

### Task F2: Update labels and i18n for removed settings

Files:

- `web/src/i18n/zh-CN.ts`
- `web/src/i18n/en-US.ts`
- `web/src/views/__tests__/FirstLogin.spec.ts`
- `web/src/views/Onboard.vue`

Action:

- Remove obsolete llm setting labels.
- Add provider labels under `integ.provider.*`.
- Add feature labels under `integ.feature.*`.
- Keep dictionaries aligned.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/i18n/__tests__/parity.spec.ts src/views/__tests__/FirstLogin.spec.ts
```

### Task F3: Add provider API client

Files:

- `web/src/api/llmProviders.ts`
- `web/src/api/llmProviders.spec.ts`

Action:

- Implement list/create/update/delete/global/bind/clear/test.
- Types include `key_set`, never `key`.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/api/llmProviders.spec.ts
```

### Task F4: Build provider manager component

Files:

- `web/src/views/settings/ProviderManager.vue`
- `web/src/views/settings/__tests__/ProviderManager.spec.ts`

Action:

- Provider table with name, base URL, model, global badge.
- Add/edit form.
- Key input masked.
- Global selector.
- Delete with confirmation.
- Connection test.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/views/settings/__tests__/ProviderManager.spec.ts
```

### Task F5: Build feature binding component

Files:

- `web/src/views/settings/FeatureProviderBindings.vue`
- `web/src/views/settings/__tests__/FeatureProviderBindings.spec.ts`

Action:

- Render nine feature rows.
- Each row shows effective provider and source.
- Select "inherit global" clears binding.
- Select provider writes binding.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/views/settings/__tests__/FeatureProviderBindings.spec.ts
```

### Task F6: Mount provider components

Files:

- `web/src/views/settings/Integrations.vue`
- `web/src/views/settings/__tests__/Integrations.spec.ts`

Action:

- Replace old content with `ProviderManager` and `FeatureProviderBindings`.
- Keep webhook card.
- Keep admin gating.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/views/settings/__tests__/Integrations.spec.ts
```

### Task F7: Add provider e2e

Files:

- `web/e2e/llm-providers.spec.ts`

Action:

- Login as admin.
- Create provider.
- Set provider global.
- Bind `spec` to a second provider.
- Reload and verify effective provider.
- Clean up created providers.

Verification:

```bash
cd /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web && npx playwright test e2e/llm-providers.spec.ts --output="test-results/providers-$(date +%s)"
```

## Phase G: Permission UI

### Task G1: Add permission catalog

Files:

- `web/src/ui/permissionCatalog.ts`
- `web/src/ui/__tests__/permissionCatalog.spec.ts`

Action:

- Map each action to:
  - group id
  - product-facing label key
  - order
- Include all 16 actions from the spec.
- Export `permissionGroups` and `permissionForAction`.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/ui/__tests__/permissionCatalog.spec.ts
```

Red first: module missing.

### Task G2: Add permission i18n keys

Files:

- `web/src/i18n/zh-CN.ts`
- `web/src/i18n/en-US.ts`

Action:

- Add `org.permissionGroup.*`.
- Add `org.permissionName.*`.
- Add role selector labels.
- Keep both dictionaries aligned.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/i18n/__tests__/parity.spec.ts
```

### Task G3: Rewrite Permissions.vue structure

Files:

- `web/src/views/Permissions.vue`

Action:

- Replace matrix tab with product-function view.
- Add role selector.
- Add search box.
- Render group cards.
- Render permission rows with toggle.
- Keep menu visibility tab.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/views/__tests__/permissions.matrix.spec.ts
```

### Task G4: Rewrite permission matrix tests

Files:

- `web/src/views/__tests__/permissions.matrix.spec.ts`

Action:

- Assert role selector exists.
- Assert product group titles exist.
- Assert product permission names exist.
- Assert raw actions are absent from rendered text.
- Assert toggling still calls `PUT /api/matrix` with raw action.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/views/__tests__/permissions.matrix.spec.ts
```

### Task G5: Hide codes in menu visibility tab

Files:

- `web/src/views/Permissions.vue`
- `web/src/views/__tests__/permissions.matrix.spec.ts`

Action:

- Remove raw `m.key` display.
- Replace action-code tooltip with product permission name.
- Keep same API payloads.

Verification:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit -- src/views/__tests__/permissions.matrix.spec.ts
```

### Task G6: Add permissions e2e

Files:

- `web/e2e/permissions-product-ui.spec.ts`

Action:

- Select a role.
- Toggle one product permission.
- Reload and verify persisted.
- Assert no action code appears in the page text.

Verification:

```bash
cd /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web && npx playwright test e2e/permissions-product-ui.spec.ts --output="test-results/permissions-$(date +%s)"
```

## Phase H: Final Gates

### Task H1: Go tests

Command:

```bash
go test ./... -count=1
```

Acceptance: all packages pass.

### Task H2: Web unit tests

Command:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run test:unit
```

Acceptance: all test files pass.

### Task H3: Typecheck

Command:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web run typecheck
```

Acceptance: no errors.

### Task H4: Lint

Commands:

```bash
make lint-error-codes
git diff --check
gofmt -l internal cmd
```

Acceptance: no errors; no gofmt output.

### Task H5: Build

Commands:

```bash
npm --prefix /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web exec vite build --emptyOutDir false
CGO_ENABLED=0 go build -o /tmp/sentia-provider-registry ./cmd/sentia
```

Acceptance: both commands succeed.

### Task H6: Targeted e2e

Commands:

```bash
cd /Users/yuhaochen/Documents/codebase/projanvil/Sentia/web
npx playwright test e2e/llm-providers.spec.ts e2e/permissions-product-ui.spec.ts e2e/document-parsing.spec.ts --output="test-results/final-$(date +%s)"
```

Acceptance: all targeted tests pass.

## Final Definition of Done

- Provider registry uses two database tables.
- One provider is global.
- Nine features support provider binding.
- All LLM call sites use provider resolver.
- Old LLM settings are removed.
- Document parsing uses provider ids.
- Permission UI uses role selector and product function cards.
- Raw action codes do not appear in permission UI.
- All gates pass.
