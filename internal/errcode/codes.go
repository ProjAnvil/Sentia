package errcode

// Code constants and registry bootstrap, copied verbatim from the error-code
// spec §3 tables (docs/specs/2026-11-12-error-code-system-spec.md). Each
// Register call carries the spec's landing points (file:line) as a comment so
// call-site migration (Tasks 2-8) can locate every consumer.
//
// Count note: the tables enumerate 11 generic codes (§3.1) + 37 domain codes
// (§3.2) = 48 codes total. The closing note under the §3.2 table mentions
// "29 families, 38 domain codes, 49 total", but its own table lists only 37
// domain rows and no 38th domain code (nor 49th code overall) appears anywhere
// in the spec. The tables are the designated source of truth, so the 48 table
// codes are registered here. Sidebar IA spec §11 (2026-11-12) appends the
// defect domain beyond the error-code tables (DEFECT_NOT_FOUND/
// DEFECT_STATE_INVALID): 48 + 2 = 50 codes registered. The member onboarding
// spec §6.3 (2026-11-14) appends the USER_ credential family (+3 = 53). The
// SCV engine integration (2026-11-14) appends the SCV_ family (+8), the
// scvembed agent-mode doc generation (2026-11-15) appends the two docgen
// failure codes (+2), and the rembed spec §7 (2026-11-14) appends the
// embedding provider guard (+1): 53 + 8 + 2 + 1 = 64 codes registered. The
// design-auto-perception spec D6 (2026-11-15) adds the clone-budget guard
// (+1) and D7 adds the storage-migration pair (+2): 64 + 1 + 2 = 67 registered.
// D9 (2026-11-15) appends the embed-model download failure (+1): 68 registered.
// The design-auto-perception batch endpoints (2026-11-15, spec §4.2) append the
// perception-batch pair (+2) and D2 the confirm-batch guard (+1): 70 + 1 = 71
// registered. The API-surface freeze (ADR 0006, 2026-11-17) appends the two
// router-level generic codes (+2): 71 + 2 = 73 registered. The org-chart batch
// (2026-11-20) appends the ORG_ family (+7): 73 + 7 = 80 registered.
// The kbcli v0.6 model provisioning (2026-12-06) appends the download-failure
// code (+1): 91 + 1 = 92 registered.
//
// Two codes have alternate message variants listed in the spec (registered
// template = first variant; alternates are passed as args at the noted sites):
//   - PERM_DENIED: "only self or admin" / "admin only" (detail args);
//   - GATE_NOT_WAITING: "fork only from gate" (workflow.go:318 variant).

// ---------------------------------------------------------------------------
// Generic codes (spec §3.1): cross-domain reuse, SCREAMING_SNAKE.
// ---------------------------------------------------------------------------

const (
	INTERNAL_ERROR           Code = "INTERNAL_ERROR"
	UPSTREAM_UNAVAILABLE     Code = "UPSTREAM_UNAVAILABLE"
	AUTH_UNAUTHENTICATED     Code = "AUTH_UNAUTHENTICATED"
	AUTH_TOKEN_EXPIRED       Code = "AUTH_TOKEN_EXPIRED"
	AUTH_TOKEN_INVALID       Code = "AUTH_TOKEN_INVALID"
	AUTH_INVALID_CREDENTIALS Code = "AUTH_INVALID_CREDENTIALS"
	PERM_DENIED              Code = "PERM_DENIED"
	VALIDATION_INVALID_BODY  Code = "VALIDATION_INVALID_BODY"
	VALIDATION_MISSING_PARAM Code = "VALIDATION_MISSING_PARAM"
	VALIDATION_INVALID_PARAM Code = "VALIDATION_INVALID_PARAM"
	NOT_FOUND                Code = "NOT_FOUND"
	CONFLICT                 Code = "CONFLICT"
	RATE_LIMITED             Code = "RATE_LIMITED"
	METHOD_NOT_ALLOWED       Code = "METHOD_NOT_ALLOWED"
	PAYLOAD_TOO_LARGE        Code = "PAYLOAD_TOO_LARGE"
)

// ---------------------------------------------------------------------------
// Domain codes (spec §3.2): <RESOURCE>_ prefixed, one family per resource.
// ---------------------------------------------------------------------------

const (
	FEATURE_NOT_FOUND             Code = "FEATURE_NOT_FOUND"
	FEATURE_STATE_INVALID         Code = "FEATURE_STATE_INVALID"
	REPO_NOT_FOUND                Code = "REPO_NOT_FOUND"
	REPO_FILE_NOT_FOUND           Code = "REPO_FILE_NOT_FOUND"
	REPO_FILE_PATH_TRAVERSAL      Code = "REPO_FILE_PATH_TRAVERSAL"
	REPO_FILE_BINARY              Code = "REPO_FILE_BINARY"
	REPO_FILE_TOO_LARGE           Code = "REPO_FILE_TOO_LARGE"
	PIPELINE_NOT_FOUND            Code = "PIPELINE_NOT_FOUND"
	PIPELINE_ALREADY_RUNNING      Code = "PIPELINE_ALREADY_RUNNING"
	PIPELINE_STATE_INVALID        Code = "PIPELINE_STATE_INVALID"
	PIPELINE_STAGE_ADVANCE_FAILED Code = "PIPELINE_STAGE_ADVANCE_FAILED"
	PERCEPTION_RUNNING            Code = "PERCEPTION_RUNNING"
	PERCEPTION_NOT_FOUND          Code = "PERCEPTION_NOT_FOUND"
	KB_NOT_FOUND                  Code = "KB_NOT_FOUND"
	DESIGN_NOT_FOUND              Code = "DESIGN_NOT_FOUND"
	DESIGN_DUPLICATE_KEY          Code = "DESIGN_DUPLICATE_KEY"
	TEMPLATE_NOT_FOUND            Code = "TEMPLATE_NOT_FOUND"
	RELEASE_NOT_FOUND             Code = "RELEASE_NOT_FOUND"
	SPRINT_NOT_FOUND              Code = "SPRINT_NOT_FOUND"
	SYSREQ_NOT_FOUND              Code = "SYSREQ_NOT_FOUND"
	SPEC_VERSION_NOT_FOUND        Code = "SPEC_VERSION_NOT_FOUND"
	SPEC_NOT_FINAL                Code = "SPEC_NOT_FINAL"
	ARTIFACT_REPORT_MISSING       Code = "ARTIFACT_REPORT_MISSING"
	ARTIFACT_SPEC_MISSING         Code = "ARTIFACT_SPEC_MISSING"
	ARTIFACT_PLAN_MISSING         Code = "ARTIFACT_PLAN_MISSING"
	RUN_NOT_FOUND                 Code = "RUN_NOT_FOUND"
	RUN_STATE_INVALID             Code = "RUN_STATE_INVALID"
	GATE_ROLE_REQUIRED            Code = "GATE_ROLE_REQUIRED"
	GATE_NOT_WAITING              Code = "GATE_NOT_WAITING"
	GATE_REASON_REQUIRED          Code = "GATE_REASON_REQUIRED"
	SNAPSHOT_NOT_FOUND            Code = "SNAPSHOT_NOT_FOUND"
	PRD_NOT_FOUND                 Code = "PRD_NOT_FOUND"
	PLUGIN_REGISTRY_NOT_FOUND     Code = "PLUGIN_REGISTRY_NOT_FOUND"
	PLUGIN_NOT_FOUND              Code = "PLUGIN_NOT_FOUND"
	PLUGIN_MARKETPLACE_INVALID    Code = "PLUGIN_MARKETPLACE_INVALID"
	GROUP_NOT_FOUND               Code = "GROUP_NOT_FOUND"
	SETTING_UNKNOWN_KEY           Code = "SETTING_UNKNOWN_KEY"
	GRAY_PERCENT_INVALID          Code = "GRAY_PERCENT_INVALID"
	// PRD multiformat upload spec §7 (2026-11-17) appends the document-file channel.
	PRD_FILE_NOT_FOUND   Code = "PRD_FILE_NOT_FOUND"
	PRD_FILE_UNSUPPORTED Code = "PRD_FILE_UNSUPPORTED"
	PRD_FILE_TOO_LARGE   Code = "PRD_FILE_TOO_LARGE"
	PRD_EXTRACT_FAILED   Code = "PRD_EXTRACT_FAILED"
	// Sidebar IA spec §11 (2026-11-12) appends the defect domain beyond the
	// error-code spec tables: 48 table codes + 2 defect codes = 50 registered.
	DEFECT_NOT_FOUND     Code = "DEFECT_NOT_FOUND"
	DEFECT_STATE_INVALID Code = "DEFECT_STATE_INVALID"
	// Member onboarding & credentials spec §6.3 (2026-11-14) appends the USER_
	// credential family: 50 + 3 = 53 registered. USER_MUST_CHANGE_CREDENTIALS
	// is the P1 server-side hard gate, registered now so the i18n family ships whole.
	USER_INITIAL_PASSWORD_UNAVAILABLE Code = "USER_INITIAL_PASSWORD_UNAVAILABLE"
	USER_PASSWORD_TOO_WEAK            Code = "USER_PASSWORD_TOO_WEAK"
	USER_MUST_CHANGE_CREDENTIALS      Code = "USER_MUST_CHANGE_CREDENTIALS"
	// SCV engine integration (2026-11-14, scvrun/codeprofile packages)
	// appends the SCV_ family (+8): one per typed subprocess outcome
	// plus the two read-side graph codes (absent vs unreadable). The
	// agent-mode doc generation path (2026-11-15, scvembed package)
	// appends the two docgen failure codes (+2).
	SCV_RUN_FAILED           Code = "SCV_RUN_FAILED"
	SCV_ENV_INCOMPLETE       Code = "SCV_ENV_INCOMPLETE"
	SCV_RUN_LOCKED           Code = "SCV_RUN_LOCKED"
	SCV_VERSION_INCOMPATIBLE Code = "SCV_VERSION_INCOMPATIBLE"
	SCV_CANCELLED            Code = "SCV_CANCELLED"
	SCV_TIMED_OUT            Code = "SCV_TIMED_OUT"
	SCV_GRAPH_NOT_FOUND      Code = "SCV_GRAPH_NOT_FOUND"
	SCV_GRAPH_UNREADABLE     Code = "SCV_GRAPH_UNREADABLE"
	// scvembed agent mode: the injected agent failed a document attempt
	// (engine wire code DOCGEN_FAILED) after retries.
	SCV_DOCGEN_FAILED Code = "SCV_DOCGEN_FAILED"
	// scvembed agent mode: one document attempt exceeded its budget
	// (engine wire code STAGE_TIMEOUT).
	SCV_STAGE_TIMEOUT Code = "SCV_STAGE_TIMEOUT"
	// rembed spec §7 (2026-11-14) appends the embedding settings guard (+1):
	// 53 + 8 SCV + 2 scvembed + 1 embed = 64 registered. PUT /settings rejects llm.embed_provider
	// values outside {local, rembed} with this code (i18n key
	// err.EMBED_PROVIDER_INVALID).
	EMBED_PROVIDER_INVALID Code = "EMBED_PROVIDER_INVALID"
	// Design-auto-perception spec D6 (2026-11-15) appends the registration-time
	// clone budget guard (+1): 64 + 1 = 65 registered. POST /repos clones remote
	// repos synchronously; a clone that cannot complete within
	// repo.cloneTimeoutSeconds fails the registration with this code and the
	// repo row is not persisted.
	REPO_CLONE_TIMEOUT Code = "REPO_CLONE_TIMEOUT"
	// Design-auto-perception spec D7 (2026-11-15) appends the storage-subtree
	// migration pair (+2): 65 + 2 = 67 registered. The first code is the
	// synchronous POST /settings/storage/migrate precheck rejection; the second
	// is the async move failure surfaced by GET /settings/storage/migration.
	STORAGE_DATADIR_INVALID  Code = "STORAGE_DATADIR_INVALID"
	STORAGE_MIGRATION_FAILED Code = "STORAGE_MIGRATION_FAILED"
	// Design-auto-perception spec D9 (2026-11-15) appends the embed-model
	// download failure (+1): 67 + 1 = 68 registered. The download is async, so
	// the code rides the GET /settings/embed-model error field with the raw
	// failure (PUT /settings only ever rejects synchronously on the provider
	// enum guard).
	EMBED_MODEL_DOWNLOAD_FAILED Code = "EMBED_MODEL_DOWNLOAD_FAILED"
	// Design-auto-perception spec §4.2 (2026-11-15) appends the perceive-batch
	// dispatch pair (+2): 68 + 2 = 70 registered. POST /api/perceive-batch maps
	// "nothing was accepted" to the first code; GET /api/perception/batch/:id
	// (and an append-retry into a stale batch id) maps a missing batch to the
	// second.
	PERCEPTION_BATCH_EMPTY     Code = "PERCEPTION_BATCH_EMPTY"
	PERCEPTION_BATCH_NOT_FOUND Code = "PERCEPTION_BATCH_NOT_FOUND"
	// Design-auto-perception spec D2 (2026-11-15) appends the batch design
	// confirmation guard (+1): 70 + 1 = 71 registered. POST
	// /api/designs/confirm-batch rejects a request carrying nothing eligible to
	// confirm — no items, only empty id lists, or every id excluded by the
	// per-item project-overlay precheck (i18n key err.DESIGN_CONFIRM_BATCH_EMPTY).
	DESIGN_CONFIRM_BATCH_EMPTY Code = "DESIGN_CONFIRM_BATCH_EMPTY"
	// Org-chart batch (2026-11-20) appends the ORG_ family (+7): 73 + 7 = 80
	// registered. org_handlers.go maps the /api/org tree CRUD and membership
	// guards onto these (node lifecycle, cycle/depth/RDN-name checks, lead-flag
	// attachment requirement, multi-identity guard).
	ORG_NODE_NOT_FOUND      Code = "ORG_NODE_NOT_FOUND"
	ORG_NODE_CYCLE          Code = "ORG_NODE_CYCLE"
	ORG_NODE_DEPTH_EXCEEDED Code = "ORG_NODE_DEPTH_EXCEEDED"
	ORG_NODE_DUPLICATE_NAME Code = "ORG_NODE_DUPLICATE_NAME"
	ORG_NODE_HAS_CHILDREN   Code = "ORG_NODE_HAS_CHILDREN"
	ORG_ATTACHMENT_REQUIRED Code = "ORG_ATTACHMENT_REQUIRED"
	ORG_MEMBERSHIP_LIMIT    Code = "ORG_MEMBERSHIP_LIMIT"
	// Agent-tools batch (2026-11-21) appends the chat-attachment family (+3);
	// with the PRD document family (+4) the registry reached 88 codes.
	// chat_handlers.go maps the /api/chat/attachments upload onto these (whitelist /
	// size / extraction mirror the PRD channel). The kbcli engine integration
	// (2026-12-01) appends the KB_ family (+3): 88 + 3 = 91 registered.
	CHAT_ATTACHMENT_UNSUPPORTED    Code = "CHAT_ATTACHMENT_UNSUPPORTED"
	CHAT_ATTACHMENT_TOO_LARGE      Code = "CHAT_ATTACHMENT_TOO_LARGE"
	CHAT_ATTACHMENT_EXTRACT_FAILED Code = "CHAT_ATTACHMENT_EXTRACT_FAILED"
	// kbcli engine integration (2026-12-01): engine startup, index build and
	// project setting validation failures.
	KB_ENGINE_UNAVAILABLE Code = "KB_ENGINE_UNAVAILABLE"
	KB_INDEX_FAILED       Code = "KB_INDEX_FAILED"
	KB_SETTINGS_INVALID   Code = "KB_SETTINGS_INVALID"
	// kbcli v0.6 provisioning: an async model download failed after it
	// started. The code rides the GET /api/kb/models error field.
	KB_MODEL_DOWNLOAD_FAILED Code = "KB_MODEL_DOWNLOAD_FAILED"
)

func init() {
	// --- Generic codes (spec §3.1) ---

	// server.go 79 passthrough 500 sites: 500,526,534,557,604,620,639,667,675,
	// 683,698,709,747,760,771,791,805,821,856,926,942,1066,1070,1083,1138,
	// 1347,1368,1399,1409,1434,1465,1489,1512,1520,1530,1539,1548,1580,1657,
	// 1670,1784,1808,1831,1862,1911,1924,1937,1978,2029,2070,2083,2093,2152,
	// 2167,2204,2223,2329,2338,2350,2371,2385,2403,2461,2479,2549,2570,2596,
	// 2617,2696,2714,2849,2918,2931,2940,2961,3007,3092,3128,3167,3183,3202;
	// agent.go 18 sites: 91,105,153,179(diff parsing),309,328,359,619,649,673,
	// 692,813,864,867,900,903,925,928; SSE server.go:2983; store type
	// assertion sites designs.go:63,85,107,214,227,240,262,271,280.
	Register(INTERNAL_ERROR, 500, "internal error: {err}")

	// server.go:1304(ScanRepo),1422(GenKB),1516(Snapshot BadGateway),
	// 3266(TestLLM); agent.go:766,849.
	Register(UPSTREAM_UNAVAILABLE, 502, "upstream service error: {err}")

	// server.go:475; store/auth.go:180(session expired).
	Register(AUTH_UNAUTHENTICATED, 401, "authentication required or session expired")

	// JWT lifetime / validity failures (internal/auth). Both are 401 so the
	// frontend status-based interceptor keeps redirecting to login.
	Register(AUTH_TOKEN_EXPIRED, 401, "session token expired")
	Register(AUTH_TOKEN_INVALID, 401, "invalid session token")

	// server.go:496; e2e auth.spec.ts:25 assertion target.
	Register(AUTH_INVALID_CREDENTIALS, 401, "invalid email or password")

	// server.go:149(require),161(requireProject),589,630,3234,3258;
	// store/auth.go:216. Alternate details passed as {action}:
	// "only self or admin" (589/630), "admin only" (3234/3258).
	Register(PERM_DENIED, 403, "permission denied: {action}")

	// server.go:186(bodyErr),1324.
	Register(VALIDATION_INVALID_BODY, 400, "invalid request body: {err}")

	// server.go:904,959(directory path),1380(path),2505,2542(repo_id).
	Register(VALIDATION_MISSING_PARAM, 400, "missing required parameter: {name}")

	// server.go:909,911,914,922,963,966(directory-scan family),1135(group ID),
	// 1332(perception type),1340(kinds),2458(repo ID); store/perception.go:
	// 34,37,41; store/designs.go unknown design types:
	// 49,127,176,203,251,287,317; MCP invalid-parameter family.
	Register(VALIDATION_INVALID_PARAM, 400, "invalid parameter: {detail}")

	// server.go:416(SPA fallback); global fallback binding for the
	// store.ErrNotFound sentinel.
	Register(NOT_FOUND, 404, "resource not found")

	// Reserved generic fallback; domain conflict codes take precedence.
	Register(CONFLICT, 409, "conflict")

	// Reserved; no current landing points.
	Register(RATE_LIMITED, 429, "rate limited")

	// Router-level generic codes (API-surface freeze, ADR 0006, 2026-11-17):
	// Fiber v2.52 returns ErrMethodNotAllowed from the router's unconditional
	// methodExist scan whenever a request's method has no route but its path
	// matches another method's route (the SPA catch-all is GET, so any
	// wrong-method request lands here) — Respond decodes it through this
	// code, never as a contradictory "HTTP 405 + code=INTERNAL_ERROR".
	Register(METHOD_NOT_ALLOWED, 405, "method not allowed")
	// The fiber.Config BodyLimit (32MB) rejection: fasthttp ErrBodyTooLarge
	// surfaces as *fiber.Error 413 through the ErrorHandler; mapped here so
	// the code names the transport cause (the domain-specific file-size 413
	// stays REPO_FILE_TOO_LARGE).
	Register(PAYLOAD_TOO_LARGE, 413, "request body exceeds the size limit")

	// --- Domain codes (spec §3.2) ---

	// agent.go:266; server.go:2109,2419,2446,2475,2502,2592.
	Register(FEATURE_NOT_FOUND, 404, "feature not found")

	// store/entities.go:534.
	Register(FEATURE_STATE_INVALID, 409, "feature state {from} does not allow {to}")

	// server.go:1097,1123,1385(local copy unavailable, merged per R1),2508,
	// 2545; agent.go:287; MCP mcpserver.go:275.
	Register(REPO_NOT_FOUND, 404, "repo not found")

	// server.go:1397.
	Register(REPO_FILE_NOT_FOUND, 404, "file not found")

	// server.go:1391; sense/fileread.go:23 (sentinel binding).
	Register(REPO_FILE_PATH_TRAVERSAL, 404, "path escapes repository root")

	// server.go:1393; sense/fileread.go:24 (sentinel binding).
	Register(REPO_FILE_BINARY, 415, "binary file not supported")

	// server.go:1395; sense/fileread.go:25 (sentinel binding).
	Register(REPO_FILE_TOO_LARGE, 413, "file exceeds 10MB limit")

	// agent.go:617,626.
	Register(PIPELINE_NOT_FOUND, 404, "pipeline not found")

	// agent.go:312.
	Register(PIPELINE_ALREADY_RUNNING, 409, "repo already has running pipeline #{id}")

	// store/agent.go:38; agent.go:628(conflictErr passthrough).
	Register(PIPELINE_STATE_INVALID, 409, "pipeline {id} status is {status}, expect {expect}")

	// agent.go:365,575(compound success),607.
	Register(PIPELINE_STAGE_ADVANCE_FAILED, 500, "pipeline advanced but feature stage failed: {err}")

	// server.go:1345; store/perception.go:18 (sentinel ErrPerceptionRunning
	// binding).
	Register(PERCEPTION_RUNNING, 409, "perception already queued or running for repo")

	// server.go:1359.
	Register(PERCEPTION_NOT_FOUND, 404, "no perception task for repo")

	// MCP mcpserver.go:250,252.
	Register(KB_NOT_FOUND, 404, "no knowledge base docs for repo (run perception first)")

	// server.go:1655,1756,1806.
	Register(DESIGN_NOT_FOUND, 404, "design not found")

	// server.go:1717,1759.
	Register(DESIGN_DUPLICATE_KEY, 409, "design with same key exists in repo")

	// server.go:1976,2008.
	Register(TEMPLATE_NOT_FOUND, 404, "template not found")
	Register(RELEASE_NOT_FOUND, 404, "release not found")

	// server.go:2613.
	Register(SPRINT_NOT_FOUND, 404, "sprint not found")

	// server.go:2539,3120,3159.
	Register(SYSREQ_NOT_FOUND, 404, "system requirement not found")

	// store/agent.go:494.
	Register(SPEC_VERSION_NOT_FOUND, 404, "spec version not found")

	// store/agent.go:514.
	Register(SPEC_NOT_FINAL, 409, "spec is not finalized (reviewing)")

	// store/entities.go:783(exploration),804(acceptance).
	Register(ARTIFACT_REPORT_MISSING, 409, "stage report missing: {kind}")

	// store/entities.go:890.
	Register(ARTIFACT_SPEC_MISSING, 409, "spec artifact missing")

	// store/entities.go:938,947.
	Register(ARTIFACT_PLAN_MISSING, 409, "plan artifact missing")

	// server.go:2705,2728,2759,2833; store/workflow.go:123.
	Register(RUN_NOT_FOUND, 404, "run/gate node not found")

	// store/workflow.go:194.
	Register(RUN_STATE_INVALID, 409, "run {id} status {status} not pausable")

	// server.go:2731,2762.
	Register(GATE_ROLE_REQUIRED, 403, "gate {node} requires role {role} to confirm")

	// store/workflow.go:234; alternate variant "fork only from gate" at
	// workflow.go:318.
	Register(GATE_NOT_WAITING, 409, "node {id} not in gate-waiting state")

	// store/workflow.go:237.
	Register(GATE_REASON_REQUIRED, 400, "rejection reason required")

	// server.go:1504,1508.
	Register(SNAPSHOT_NOT_FOUND, 404, "snapshot not found")

	// server.go:3063.
	Register(PRD_NOT_FOUND, 404, "PRD not found")

	// prddocs_handlers.go — PRD multiformat upload spec §7 (2026-11-17).
	Register(PRD_FILE_NOT_FOUND, 404, "PRD document not found")

	// prddocs_handlers.go handleUploadPRD (whitelist) and file/detail/delete misses.
	Register(PRD_FILE_UNSUPPORTED, 415, "unsupported file type: {ext} (supported: .pdf / .docx / .xlsx / .txt / .md)")

	// prddocs_handlers.go handleUploadPRD size precheck (prddoc.MaxUploadBytes).
	Register(PRD_FILE_TOO_LARGE, 413, "file exceeds 20MB limit")

	// prddocs_handlers.go handleUploadPRD parser failure (corrupt pdf/zip).
	Register(PRD_EXTRACT_FAILED, 422, "text extraction failed: {err}")

	// agent.go:689,762.
	Register(PLUGIN_REGISTRY_NOT_FOUND, 404, "plugin registry not found")

	// agent.go:898,923.
	Register(PLUGIN_NOT_FOUND, 404, "plugin not found")

	// agent.go:772,783.
	Register(PLUGIN_MARKETPLACE_INVALID, 502, "marketplace.json invalid: {err}")

	// store/auth.go:115.
	Register(GROUP_NOT_FOUND, 404, "group not found: {name}")

	// store/entities.go:1115.
	Register(SETTING_UNKNOWN_KEY, 400, "unknown setting key: {key}")

	// store/entities.go:366,418.
	Register(GRAY_PERCENT_INVALID, 400, "gray percent must be 0-100")

	// server/defects.go: GET/PUT /defects/:id, transition and events call sites
	// (sidebar IA spec §11; store misses decode to this code like FEATURE_NOT_FOUND).
	Register(DEFECT_NOT_FOUND, 404, "defect not found")

	// store/defects.go TransitionDefect guard (sentinel ErrDefectStateInvalid binding).
	Register(DEFECT_STATE_INVALID, 409, "defect state {from} does not allow {to}")

	// --- Member onboarding & credentials (onboarding spec §6.3, 2026-11-14) ---
	Register(USER_INITIAL_PASSWORD_UNAVAILABLE, 404, "initial password unavailable: already reset by the member or never generated")
	Register(USER_PASSWORD_TOO_WEAK, 400, "password too weak: at least 8 characters with upper, lower and digit")
	Register(USER_MUST_CHANGE_CREDENTIALS, 403, "complete first-login credential setup first")

	// --- SCV engine integration (scvrun exec + codeprofile read side, 2026-11-14) ---
	// scvrun generic subprocess failure (usage/clone/pull/analyzer/finalize
	// and every unmapped exit); the message carries the engine's own event
	// error code and stderr tail.
	Register(SCV_RUN_FAILED, 502, "SCV structure-graph run failed: {err}")
	// Blocking gate items (uv/python3/git/perception runtime) missing; the
	// message carries the engine's repair hints.
	Register(SCV_ENV_INCOMPLETE, 503, "SCV host environment incomplete: {err}")
	// scvrun in-flight guard hit, or the engine's per-analysis-dir flock.
	Register(SCV_RUN_LOCKED, 409, "a structure-graph run for this repo is already in flight")
	// perceive.py contract handshake refused the run (runtime/binary skew).
	Register(SCV_VERSION_INCOMPATIBLE, 502, "SCV runtime contract mismatch: {err}")
	// Run ended cancelled (caller cancellation or SIGTERM relay).
	Register(SCV_CANCELLED, 409, "SCV run cancelled")
	// Sentia-side wall clock fired (SIGTERM, grace, SIGKILL).
	Register(SCV_TIMED_OUT, 504, "SCV run exceeded its time budget")
	// codeprofile read side: no structure.vg for the repo yet.
	Register(SCV_GRAPH_NOT_FOUND, 404, "no structure graph for repo (scan with the SCV engine available first)")
	// codeprofile read side: structure.vg present but unloadable — vectra
	// snapshot version skew after an engine upgrade; a rescan (not "go
	// scan") is the remedy, hence a distinct code from NOT_FOUND.
	Register(SCV_GRAPH_UNREADABLE, 502, "SCV structure graph unreadable (engine/version skew): {err}")
	// scvembed agent mode: the injected langchain agent failed a document
	// attempt after retries (DOCGEN_FAILED); partial success — the scan
	// stays a 200 with the code riding in stats.scv.error.
	Register(SCV_DOCGEN_FAILED, 502, "SCV agent document generation failed: {err}")
	// scvembed agent mode: one document attempt exceeded its per-attempt
	// budget (STAGE_TIMEOUT).
	Register(SCV_STAGE_TIMEOUT, 504, "SCV document stage exceeded its time budget")

	// --- Embedding settings (rembed spec §7, 2026-11-14) ---

	// server.go handlePutSetting: llm.embed_provider enum guard; the {provider}
	// arg is the rejected value, the enum literals come from internal/embed.
	Register(EMBED_PROVIDER_INVALID, 400, "invalid embed provider {provider} (want local or rembed)")

	// --- Design-auto-perception D6 (2026-11-15) ---

	// server.go handleCreateRepo: the synchronous registration clone did not
	// complete within repo.cloneTimeoutSeconds (default 300); {url} is the
	// remote that could not be cloned in time.
	Register(REPO_CLONE_TIMEOUT, 504, "repo clone timed out: {url}")

	// --- Design-auto-perception D7 (2026-11-15) ---

	// server/storagemigrate.go handleStorageMigrate: the storage.dataDir target
	// failed the synchronous precheck — parent missing/not writable, target not
	// empty, overlap with the current root, or insufficient free space;
	// {reason} is the English precheck detail.
	Register(STORAGE_DATADIR_INVALID, 400, "invalid storage data directory: {reason}")
	// server/storagemigrate.go background migration: a move/copy/verify/
	// set-setting/reload step failed. The move is async, so the code rides the
	// GET /settings/storage/migration error field with the raw error string
	// (POST only fails synchronously on precheck/409); {err} is that raw error.
	Register(STORAGE_MIGRATION_FAILED, 500, "storage migration failed: {err}")

	// server/modeldownload.go background rembed model download: the weights
	// fetch, the model load or the dimension guard failed. Async like the
	// storage migration: the code rides the GET /settings/embed-model error
	// field with the raw failure; {err} is that raw error.
	Register(EMBED_MODEL_DOWNLOAD_FAILED, 500, "embed model download failed: {err}")

	// --- Design-auto-perception batch endpoints (spec §4.2, 2026-11-15) ---

	// server.go handlePerceiveBatch: no repo of the batch was dispatched — every
	// member was either skipped by the queued/running re-entry guard or denied by
	// the per-repo entity:write precheck. A fresh batch that accepts nothing
	// mints no batch id, so there is nothing to poll.
	Register(PERCEPTION_BATCH_EMPTY, 400, "perception batch accepted no repos: all skipped or denied")
	// server.go handlePerceptionBatchView (unknown batch id) and
	// handlePerceiveBatch (append-retry into a batch id no task carries).
	Register(PERCEPTION_BATCH_NOT_FOUND, 404, "perception batch not found")

	// --- Design-auto-perception batch design confirmation (spec D2, 2026-11-15) ---

	// server.go handleConfirmDesignBatch: the request carried nothing eligible
	// to confirm — no items, only empty id lists, or every id denied by the
	// per-item entity:write + project-overlay precheck (the T12 perceive-batch
	// family treats an all-denied batch as empty, not 403).
	Register(DESIGN_CONFIRM_BATCH_EMPTY, 400, "design confirm batch is empty: no ids supplied or allowed")

	// --- Org tree (org-chart spec 2026-11-20) ---

	// server/org_handlers.go: unknown org node id on any /api/org/nodes/:id path.
	Register(ORG_NODE_NOT_FOUND, 404, "org node not found")
	// server/org_handlers.go handleOrgNodeUpdate: moving a node under its own
	// descendant would create a cycle (application-level parent-chain walk).
	Register(ORG_NODE_CYCLE, 409, "move would create a cycle in the org tree")
	// server/org_handlers.go: create/move exceeding model.OrgMaxDepth levels.
	Register(ORG_NODE_DEPTH_EXCEEDED, 400, "org tree depth exceeds {max} levels")
	// server/org_handlers.go: (parent_id, name) RDN-semantic uniqueness violation.
	Register(ORG_NODE_DUPLICATE_NAME, 409, "a sibling with the same name already exists")
	// server/org_handlers.go handleOrgNodeDelete: node still has child nodes
	// (clear or move the subtree first; memberships cascade, children do not).
	Register(ORG_NODE_HAS_CHILDREN, 409, "node has child nodes")
	// server/org_handlers.go handleOrgSetLead: toggling the lead flag requires an
	// existing membership row (attach first).
	Register(ORG_ATTACHMENT_REQUIRED, 409, "user is not attached to the node")
	// server/org_handlers.go handleOrgAttach: the identity guard (anti-fat-finger
	// for drag-drop batches, not a business limit) — orgMaxIdentities in store.
	Register(ORG_MEMBERSHIP_LIMIT, 409, "user already holds {max} org identities")

	// Agent-tools batch (2026-11-21): chat attachments reuse the PRD channel's
	// whitelist / size / extraction semantics (internal/prddoc is the single source).
	Register(CHAT_ATTACHMENT_UNSUPPORTED, 415, "unsupported file type: {ext} (supported: .pdf / .docx / .xlsx / .txt / .md)")
	Register(CHAT_ATTACHMENT_TOO_LARGE, 413, "file exceeds 20MB limit")
	Register(CHAT_ATTACHMENT_EXTRACT_FAILED, 422, "text extraction failed: {err}")

	// kbcli engine integration (2026-12-01): the engine could not be opened,
	// an index build failed, or the project KB settings could not be applied.
	Register(KB_ENGINE_UNAVAILABLE, 503, "knowledge base engine unavailable")
	Register(KB_INDEX_FAILED, 500, "knowledge base index failed")
	Register(KB_SETTINGS_INVALID, 400, "invalid knowledge base settings")
	// server/kb_model_handlers.go settles a failed model download with this
	// code. The download is async, so the code rides the GET /api/kb/models
	// error field with the engine's failure text.
	Register(KB_MODEL_DOWNLOAD_FAILED, 500, "kbcli model download failed: {err}")
}
