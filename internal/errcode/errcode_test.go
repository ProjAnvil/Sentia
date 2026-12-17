package errcode

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// specTable is the full code enumeration from the error-code spec §3 tables,
// copied verbatim: code -> HTTP status + English message template. The
// registry must match it exactly.
//
// Count note: the §3 tables enumerate 11 generic + 37 domain = 48 codes. The
// closing note under the §3.2 table claims "38 domain / 49 total", but its own
// table lists only 37 domain rows and no extra code exists anywhere in the
// spec. The tables are the designated source of truth, hence 48 table entries;
// Sidebar IA spec §11 appends 2 defect-domain codes, so 50 entries total here.
var specTable = []struct {
	code     Code
	status   int
	template string
}{
	// §3.1 generic codes (11).
	{"INTERNAL_ERROR", 500, "internal error: {err}"},
	{"UPSTREAM_UNAVAILABLE", 502, "upstream service error: {err}"},
	{"AUTH_UNAUTHENTICATED", 401, "authentication required or session expired"},
	{"AUTH_TOKEN_EXPIRED", 401, "session token expired"},
	{"AUTH_TOKEN_INVALID", 401, "invalid session token"},
	{"AUTH_INVALID_CREDENTIALS", 401, "invalid email or password"},
	{"PERM_DENIED", 403, "permission denied: {action}"},
	{"VALIDATION_INVALID_BODY", 400, "invalid request body: {err}"},
	{"VALIDATION_MISSING_PARAM", 400, "missing required parameter: {name}"},
	{"VALIDATION_INVALID_PARAM", 400, "invalid parameter: {detail}"},
	{"NOT_FOUND", 404, "resource not found"},
	{"CONFLICT", 409, "conflict"},
	{"RATE_LIMITED", 429, "rate limited"},
	// API-surface freeze (ADR 0006, 2026-11-17): the router-level generic
	// codes — Fiber's ErrMethodNotAllowed (unconditional methodExist scan)
	// and the BodyLimit request-entity rejection.
	{"METHOD_NOT_ALLOWED", 405, "method not allowed"},
	{"PAYLOAD_TOO_LARGE", 413, "request body exceeds the size limit"},
	// §3.2 domain codes (37) + Sidebar IA spec §11 defect rows (2).
	{"FEATURE_NOT_FOUND", 404, "feature not found"},
	{"FEATURE_STATE_INVALID", 409, "feature state {from} does not allow {to}"},
	{"REPO_NOT_FOUND", 404, "repo not found"},
	{"REPO_FILE_NOT_FOUND", 404, "file not found"},
	{"REPO_FILE_PATH_TRAVERSAL", 404, "path escapes repository root"},
	{"REPO_FILE_BINARY", 415, "binary file not supported"},
	{"REPO_FILE_TOO_LARGE", 413, "file exceeds 10MB limit"},
	{"PIPELINE_NOT_FOUND", 404, "pipeline not found"},
	{"PIPELINE_ALREADY_RUNNING", 409, "repo already has running pipeline #{id}"},
	{"PIPELINE_STATE_INVALID", 409, "pipeline {id} status is {status}, expect {expect}"},
	{"PIPELINE_STAGE_ADVANCE_FAILED", 500, "pipeline advanced but feature stage failed: {err}"},
	{"PERCEPTION_RUNNING", 409, "perception already queued or running for repo"},
	{"PERCEPTION_NOT_FOUND", 404, "no perception task for repo"},
	{"KB_NOT_FOUND", 404, "no knowledge base docs for repo (run perception first)"},
	{"DESIGN_NOT_FOUND", 404, "design not found"},
	{"DESIGN_DUPLICATE_KEY", 409, "design with same key exists in repo"},
	{"TEMPLATE_NOT_FOUND", 404, "template not found"},
	{"RELEASE_NOT_FOUND", 404, "release not found"},
	{"SPRINT_NOT_FOUND", 404, "sprint not found"},
	{"SYSREQ_NOT_FOUND", 404, "system requirement not found"},
	{"SPEC_VERSION_NOT_FOUND", 404, "spec version not found"},
	{"SPEC_NOT_FINAL", 409, "spec is not finalized (reviewing)"},
	{"ARTIFACT_REPORT_MISSING", 409, "stage report missing: {kind}"},
	{"ARTIFACT_SPEC_MISSING", 409, "spec artifact missing"},
	{"ARTIFACT_PLAN_MISSING", 409, "plan artifact missing"},
	{"RUN_NOT_FOUND", 404, "run/gate node not found"},
	{"RUN_STATE_INVALID", 409, "run {id} status {status} not pausable"},
	{"GATE_ROLE_REQUIRED", 403, "gate {node} requires role {role} to confirm"},
	{"GATE_NOT_WAITING", 409, "node {id} not in gate-waiting state"},
	{"GATE_REASON_REQUIRED", 400, "rejection reason required"},
	{"SNAPSHOT_NOT_FOUND", 404, "snapshot not found"},
	{"PRD_NOT_FOUND", 404, "PRD not found"},
	{"PLUGIN_REGISTRY_NOT_FOUND", 404, "plugin registry not found"},
	{"PLUGIN_NOT_FOUND", 404, "plugin not found"},
	{"PLUGIN_MARKETPLACE_INVALID", 502, "marketplace.json invalid: {err}"},
	{"GROUP_NOT_FOUND", 404, "group not found: {name}"},
	{"SETTING_UNKNOWN_KEY", 400, "unknown setting key: {key}"},
	{"GRAY_PERCENT_INVALID", 400, "gray percent must be 0-100"},
	// Sidebar IA spec §11 additions (2): defect domain beyond the error-code tables.
	{"DEFECT_NOT_FOUND", 404, "defect not found"},
	{"DEFECT_STATE_INVALID", 409, "defect state {from} does not allow {to}"},
	// Member onboarding & credentials (onboarding spec §6.3, 2026-11-14)
	{"USER_INITIAL_PASSWORD_UNAVAILABLE", 404, "initial password unavailable: already reset by the member or never generated"},
	{"USER_PASSWORD_TOO_WEAK", 400, "password too weak: at least 8 characters with upper, lower and digit"},
	{"USER_MUST_CHANGE_CREDENTIALS", 403, "complete first-login credential setup first"},
	// SCV engine integration (2026-11-14, scvrun exec + codeprofile read side)
	{"SCV_RUN_FAILED", 502, "SCV structure-graph run failed: {err}"},
	{"SCV_ENV_INCOMPLETE", 503, "SCV host environment incomplete: {err}"},
	{"SCV_RUN_LOCKED", 409, "a structure-graph run for this repo is already in flight"},
	{"SCV_VERSION_INCOMPATIBLE", 502, "SCV runtime contract mismatch: {err}"},
	{"SCV_CANCELLED", 409, "SCV run cancelled"},
	{"SCV_TIMED_OUT", 504, "SCV run exceeded its time budget"},
	{"SCV_GRAPH_NOT_FOUND", 404, "no structure graph for repo (scan with the SCV engine available first)"},
	{"SCV_GRAPH_UNREADABLE", 502, "SCV structure graph unreadable (engine/version skew): {err}"},
	// SCV agent-mode doc generation (2026-11-15, scvembed package)
	{"SCV_DOCGEN_FAILED", 502, "SCV agent document generation failed: {err}"},
	{"SCV_STAGE_TIMEOUT", 504, "SCV document stage exceeded its time budget"},
	// rembed spec §7 (2026-11-14): embedding provider enum guard on PUT /settings
	{"EMBED_PROVIDER_INVALID", 400, "invalid embed provider {provider} (want local or rembed)"},
	// design-auto-perception D6 (2026-11-15): registration clone budget guard
	{"REPO_CLONE_TIMEOUT", 504, "repo clone timed out: {url}"},
	// design-auto-perception D7 (2026-11-15): storage-subtree migration pair
	{"STORAGE_DATADIR_INVALID", 400, "invalid storage data directory: {reason}"},
	{"STORAGE_MIGRATION_FAILED", 500, "storage migration failed: {err}"},
	// design-auto-perception D9 (2026-11-15): async embed-model download failure
	{"EMBED_MODEL_DOWNLOAD_FAILED", 500, "embed model download failed: {err}"},
	// design-auto-perception §4.2 (2026-11-15): perceive-batch dispatch pair
	{"PERCEPTION_BATCH_EMPTY", 400, "perception batch accepted no repos: all skipped or denied"},
	{"PERCEPTION_BATCH_NOT_FOUND", 404, "perception batch not found"},
	// design-auto-perception D2 (2026-11-15): batch design confirmation empty guard
	{"DESIGN_CONFIRM_BATCH_EMPTY", 400, "design confirm batch is empty: no ids supplied or allowed"},
	// PRD multiformat upload spec §7 (2026-11-17): document-file channel
	{"PRD_FILE_NOT_FOUND", 404, "PRD document not found"},
	{"PRD_FILE_UNSUPPORTED", 415, "unsupported file type: {ext} (supported: .pdf / .docx / .xlsx / .txt / .md)"},
	{"PRD_FILE_TOO_LARGE", 413, "file exceeds 20MB limit"},
	{"PRD_EXTRACT_FAILED", 422, "text extraction failed: {err}"},
	// Org-chart batch (2026-11-20): ORG_ family, org-node lifecycle + membership guards
	{"ORG_NODE_NOT_FOUND", 404, "org node not found"},
	{"ORG_NODE_CYCLE", 409, "move would create a cycle in the org tree"},
	{"ORG_NODE_DEPTH_EXCEEDED", 400, "org tree depth exceeds {max} levels"},
	{"ORG_NODE_DUPLICATE_NAME", 409, "a sibling with the same name already exists"},
	{"ORG_NODE_HAS_CHILDREN", 409, "node has child nodes"},
	{"ORG_ATTACHMENT_REQUIRED", 409, "user is not attached to the node"},
	{"ORG_MEMBERSHIP_LIMIT", 409, "user already holds {max} org identities"},
	// Agent-tools batch (2026-11-21): chat-attachment family (+3), mirrors the PRD
	// channel semantics (internal/prddoc is the single whitelist/size source).
	{"CHAT_ATTACHMENT_UNSUPPORTED", 415, "unsupported file type: {ext} (supported: .pdf / .docx / .xlsx / .txt / .md)"},
	{"CHAT_ATTACHMENT_TOO_LARGE", 413, "file exceeds 20MB limit"},
	{"CHAT_ATTACHMENT_EXTRACT_FAILED", 422, "text extraction failed: {err}"},
	// kbcli engine integration (2026-12-01): the KB_ family for engine startup,
	// indexing and project setting validation failures.
	{"KB_ENGINE_UNAVAILABLE", 503, "knowledge base engine unavailable"},
	{"KB_INDEX_FAILED", 500, "knowledge base index failed"},
	{"KB_SETTINGS_INVALID", 400, "invalid knowledge base settings"},
	// kbcli v0.6 model provisioning: async download failure.
	{"KB_MODEL_DOWNLOAD_FAILED", 500, "kbcli model download failed: {err}"},
}

// TestRegistryMatchesSpecTable asserts registry equality against the hardcoded
// spec list: exactly the 94 codes (48 spec-table + 2 defect rows + 3 onboarding
// USER_ rows + 8 SCV engine rows + 2 scvembed docgen rows + 1 rembed embedding
// row + 1 design-auto-perception clone-budget row + 2 design-auto-perception
// storage-migration rows + 1 design-auto-perception embed-model download row +
// 2 design-auto-perception perceive-batch rows + 1 design-auto-perception
// confirm-batch row + 2 API-surface-freeze generic rows + 4 PRD multiformat
// document-file rows + 7 ORG_ org-chart rows + 3 chat-attachment rows + 3 KB_
// engine integration rows + 1 KB model download row + 2 JWT auth rows),
// each with the spec's HTTP status and verbatim message template, and
// well-formed placeholders.
func TestRegistryMatchesSpecTable(t *testing.T) {
	if len(specTable) != 94 {
		t.Fatalf("hardcoded spec table must hold 94 codes, got %d", len(specTable))
	}
	if len(registry) != len(specTable) {
		t.Errorf("registry holds %d codes, spec table holds %d", len(registry), len(specTable))
	}
	seen := make(map[Code]bool, len(specTable))
	for _, row := range specTable {
		if seen[row.code] {
			t.Errorf("hardcoded spec table has duplicate code %s", row.code)
		}
		seen[row.code] = true
		reg, ok := registry[row.code]
		if !ok {
			t.Errorf("code %s from spec table not registered", row.code)
			continue
		}
		if reg.status != row.status {
			t.Errorf("code %s: registered status %d, spec says %d", row.code, reg.status, row.status)
		}
		if reg.template != row.template {
			t.Errorf("code %s: registered template %q, spec says %q", row.code, reg.template, row.template)
		}
		n := len(placeholderRe.FindAllString(reg.template, -1))
		if strings.Count(reg.template, "{") != n || strings.Count(reg.template, "}") != n {
			t.Errorf("code %s: template %q has malformed placeholders", row.code, reg.template)
		}
	}
	for code := range registry {
		if !seen[code] {
			t.Errorf("registry contains code %s which is not in the spec table", code)
		}
	}
}

// TestNewFormatsTemplate covers New formatting and the "CODE: message"
// Error() rendering, including the spec's PERM_DENIED variant details passed
// as the {action} arg.
func TestNewFormatsTemplate(t *testing.T) {
	tests := []struct {
		name    string
		got     *Error
		wantMsg string
	}{
		{
			name:    "placeholder formatted",
			got:     New(VALIDATION_MISSING_PARAM, "repo_id"),
			wantMsg: "missing required parameter: repo_id",
		},
		{
			name:    "three placeholders in order",
			got:     New(PIPELINE_STATE_INVALID, 7, "running", "paused"),
			wantMsg: "pipeline 7 status is running, expect paused",
		},
		{
			name:    "hash before placeholder kept literal",
			got:     New(PIPELINE_ALREADY_RUNNING, 42),
			wantMsg: "repo already has running pipeline #42",
		},
		{
			name:    "no placeholder no args",
			got:     New(NOT_FOUND),
			wantMsg: "resource not found",
		},
		{
			name:    "perm denied variant detail as action",
			got:     New(PERM_DENIED, "admin only"),
			wantMsg: "permission denied: admin only",
		},
		{
			name:    "gate role two args",
			got:     New(GATE_ROLE_REQUIRED, "release", "admin"),
			wantMsg: "gate release requires role admin to confirm",
		},
		{
			name:    "parenthesized literal text kept",
			got:     New(KB_NOT_FOUND),
			wantMsg: "no knowledge base docs for repo (run perception first)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got.Message != tt.wantMsg {
				t.Errorf("message = %q, want %q", tt.got.Message, tt.wantMsg)
			}
			wantErr := string(tt.got.Code) + ": " + tt.wantMsg
			if tt.got.Error() != wantErr {
				t.Errorf("Error() = %q, want %q", tt.got.Error(), wantErr)
			}
		})
	}
	if got := New(NOT_FOUND).Status; got != 404 {
		t.Errorf("New(NOT_FOUND).Status = %d, want 404", got)
	}
}

// TestTemplateArgCountConsistency drives every registered code: New with the
// exact placeholder count must succeed; a mismatched count degrades (no panic —
// the live /api/users/:id/password 500-loop ruling), leaving no raw placeholder.
func TestTemplateArgCountConsistency(t *testing.T) {
	for _, row := range specTable {
		n := len(placeholderRe.FindAllString(row.template, -1))
		t.Run(string(row.code), func(t *testing.T) {
			args := make([]any, n)
			for i := range args {
				args[i] = "v"
			}
			e := New(row.code, args...)
			if strings.Contains(e.Message, "{") || strings.Contains(e.Message, "}") {
				t.Errorf("formatted message still contains a raw placeholder: %q", e.Message)
			}
			// Too many args: message degrades (appended context on argless templates)
			// without panicking inside a live request handler.
			e = New(row.code, append(args, "extra")...)
			if strings.Contains(e.Message, "{") || strings.Contains(e.Message, "}") {
				t.Errorf("too-many-args message still contains a raw placeholder: %q", e.Message)
			}
			if n == 0 && !strings.Contains(e.Message, "extra") {
				t.Errorf("argless template must append extra args as context, got %q", e.Message)
			}
			if n > 0 {
				e = New(row.code)
				if strings.Contains(e.Message, "{") || strings.Contains(e.Message, "}") {
					t.Errorf("too-few-args message still contains a raw placeholder: %q", e.Message)
				}
			}
		})
	}
}

// TestDuplicateRegisterPanics covers startup-time registry validation.
func TestDuplicateRegisterPanics(t *testing.T) {
	mustPanic(t, "duplicate code", func() { Register(NOT_FOUND, 404, "dup") })
	mustPanic(t, "unknown code in New", func() { New(Code("NO_SUCH_CODE")) })
	mustPanic(t, "unknown code in RegisterSentinel", func() {
		RegisterSentinel(errors.New("x"), Code("NO_SUCH_CODE"))
	})
}

// TestWrapUnwrapPassthrough covers Unwrap/cause semantics: errors.Is reaches
// the wrapped sentinel through one or more errcode wraps, and un-coded errors
// resolve to ""/nil/500.
func TestWrapUnwrapPassthrough(t *testing.T) {
	base := errors.New("root cause")
	w := Wrap(base, VALIDATION_INVALID_BODY, base)
	if !errors.Is(w, base) {
		t.Error("errors.Is(w, base) = false, want true")
	}
	if w.Unwrap() != base {
		t.Error("Unwrap() did not return the original cause")
	}
	if of := Of(w); of == nil || of.Code != VALIDATION_INVALID_BODY {
		t.Errorf("Of(w) code = %v, want %s", of, VALIDATION_INVALID_BODY)
	}
	if c := CodeOf(w); c != VALIDATION_INVALID_BODY {
		t.Errorf("CodeOf(w) = %q, want %q", c, VALIDATION_INVALID_BODY)
	}
	if s := HTTPStatus(w); s != 400 {
		t.Errorf("HTTPStatus(w) = %d, want 400", s)
	}

	// Nested wraps: outermost typed error wins, cause chain stays walkable.
	inner := Wrap(base, INTERNAL_ERROR, base)
	outer := Wrap(inner, VALIDATION_INVALID_BODY, inner)
	if !errors.Is(outer, base) {
		t.Error("errors.Is through two wraps = false, want true")
	}
	if c := CodeOf(outer); c != VALIDATION_INVALID_BODY {
		t.Errorf("CodeOf(outer) = %q, want %q", c, VALIDATION_INVALID_BODY)
	}

	// Un-coded errors.
	plain := errors.New("plain")
	if of := Of(plain); of != nil {
		t.Errorf("Of(plain) = %v, want nil", of)
	}
	if c := CodeOf(plain); c != "" {
		t.Errorf("CodeOf(plain) = %q, want empty", c)
	}
	if s := HTTPStatus(plain); s != 500 {
		t.Errorf("HTTPStatus(plain) = %d, want 500", s)
	}
	if c := CodeOf(nil); c != "" {
		t.Errorf("CodeOf(nil) = %q, want empty", c)
	}
}

// errTestRunning is a package-test sentinel standing in for a store sentinel
// (the real store.ErrPerceptionRunning binding happens at server startup).
var errTestRunning = errors.New("test sentinel: perception already running")

// TestRegisterSentinel covers sentinel binding: idempotent re-registration,
// conflicting rebinding panic, and resolution through CodeOf/HTTPStatus.
func TestRegisterSentinel(t *testing.T) {
	RegisterSentinel(errTestRunning, PERCEPTION_RUNNING)
	RegisterSentinel(errTestRunning, PERCEPTION_RUNNING) // idempotent, must not panic
	mustPanic(t, "conflicting rebinding", func() {
		RegisterSentinel(errTestRunning, NOT_FOUND)
	})

	wrapped := fmt.Errorf("perceive repo: %w", errTestRunning)
	if c := CodeOf(wrapped); c != PERCEPTION_RUNNING {
		t.Errorf("CodeOf(wrapped sentinel) = %q, want %q", c, PERCEPTION_RUNNING)
	}
	if s := HTTPStatus(wrapped); s != 409 {
		t.Errorf("HTTPStatus(wrapped sentinel) = %d, want 409", s)
	}
}

// TestRespondDecodeOrder covers the four decode levels of spec 4.2, one case
// each, plus the full fiber.Error status-to-code mapping table.
func TestRespondDecodeOrder(t *testing.T) {
	// Self-sufficient sentinel binding so this test also passes under -run
	// filters (idempotent no-op after TestRegisterSentinel).
	RegisterSentinel(errTestRunning, PERCEPTION_RUNNING)

	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{
			name:        "level 1 typed *Error uses its own code/status/message",
			err:         New(FEATURE_NOT_FOUND),
			wantStatus:  404,
			wantCode:    "FEATURE_NOT_FOUND",
			wantMessage: "feature not found",
		},
		{
			name:        "level 2 registered sentinel promoted with cause text",
			err:         fmt.Errorf("perceive repo: %w", errTestRunning),
			wantStatus:  409,
			wantCode:    "PERCEPTION_RUNNING",
			wantMessage: "perceive repo: test sentinel: perception already running",
		},
		{
			name:        "level 3 fiber.Error keeps status, maps to generic code",
			err:         fiber.ErrUnauthorized,
			wantStatus:  401,
			wantCode:    "AUTH_UNAUTHENTICATED",
			wantMessage: "Unauthorized",
		},
		{
			name:        "level 3 fiber 403 maps to PERM_DENIED",
			err:         fiber.NewError(fiber.StatusForbidden, "require: admin"),
			wantStatus:  403,
			wantCode:    "PERM_DENIED",
			wantMessage: "require: admin",
		},
		{
			name:        "level 3 fiber 404 maps to NOT_FOUND",
			err:         fiber.NewError(fiber.StatusNotFound, "no route"),
			wantStatus:  404,
			wantCode:    "NOT_FOUND",
			wantMessage: "no route",
		},
		{
			// API-surface freeze (ADR 0006): the router's methodExist 405
			// must map to its own code, not the contradictory
			// "HTTP 405 + code=INTERNAL_ERROR".
			name:        "level 3 fiber 405 maps to METHOD_NOT_ALLOWED",
			err:         fiber.NewError(fiber.StatusMethodNotAllowed, "Method Not Allowed"),
			wantStatus:  405,
			wantCode:    "METHOD_NOT_ALLOWED",
			wantMessage: "Method Not Allowed",
		},
		{
			// API-surface freeze (ADR 0006): the BodyLimit 413
			// (fasthttp ErrBodyTooLarge) must map to its own code too.
			name:        "level 3 fiber 413 maps to PAYLOAD_TOO_LARGE",
			err:         fiber.NewError(fiber.StatusRequestEntityTooLarge, "Request Entity Too Large"),
			wantStatus:  413,
			wantCode:    "PAYLOAD_TOO_LARGE",
			wantMessage: "Request Entity Too Large",
		},
		{
			name:        "level 3 other statuses keep status, INTERNAL_ERROR code",
			err:         fiber.NewError(fiber.StatusTeapot, "teapot"),
			wantStatus:  fiber.StatusTeapot,
			wantCode:    "INTERNAL_ERROR",
			wantMessage: "teapot",
		},
		{
			// Rider fix: an empty-message fiber.Error must never fall back to
			// the raw registered template (INTERNAL_ERROR's "internal error:
			// {err}" would leak the placeholder to clients).
			name:        "level 3 empty-message fiber 500 falls back placeholder-free",
			err:         fiber.NewError(fiber.StatusInternalServerError),
			wantStatus:  500,
			wantCode:    "INTERNAL_ERROR",
			wantMessage: "Internal Server Error",
		},
		{
			name:        "level 3 empty-message fiber 401 falls back placeholder-free",
			err:         fiber.NewError(fiber.StatusUnauthorized),
			wantStatus:  401,
			wantCode:    "AUTH_UNAUTHENTICATED",
			wantMessage: "Unauthorized",
		},
		{
			name:        "level 4 fallback wraps cause in INTERNAL_ERROR template",
			err:         errors.New("boom"),
			wantStatus:  500,
			wantCode:    "INTERNAL_ERROR",
			wantMessage: "internal error: boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := doRespond(t, tt.err)
			if status != tt.wantStatus {
				t.Errorf("status = %d, want %d", status, tt.wantStatus)
			}
			if body.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", body.Code, tt.wantCode)
			}
			if body.Message != tt.wantMessage {
				t.Errorf("message = %q, want %q", body.Message, tt.wantMessage)
			}
		})
	}
}

// TestFailFailWrapOutput covers the two migrated call-site forms: both write
// the uniform {code,message,data} envelope directly with the registered status and
// return nil (response fully handled).
func TestFailFailWrapOutput(t *testing.T) {
	t.Run("FailWrap writes JSON with registered status", func(t *testing.T) {
		app := fiber.New()
		app.Get("/pipelines/:id", func(c *fiber.Ctx) error {
			herr := FailWrap(c, errors.New("agent: no such pipeline"), PIPELINE_NOT_FOUND)
			if herr != nil {
				t.Errorf("FailWrap returned %v, want nil", herr)
			}
			return nil
		})
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/pipelines/9", nil))
		if err != nil {
			t.Fatal(err)
		}
		body := readBody(t, resp)
		if resp.StatusCode != 404 {
			t.Errorf("status = %d, want 404", resp.StatusCode)
		}
		if body.Code != "PIPELINE_NOT_FOUND" || body.Message != "pipeline not found" {
			t.Errorf("body = %+v, want {message:pipeline not found code:PIPELINE_NOT_FOUND}", body)
		}
	})

	t.Run("Fail formats args and writes JSON", func(t *testing.T) {
		app := fiber.New()
		app.Get("/login", func(c *fiber.Ctx) error {
			return Fail(c, INTERNAL_ERROR, errors.New("db down"))
		})
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/login", nil))
		if err != nil {
			t.Fatal(err)
		}
		body := readBody(t, resp)
		if resp.StatusCode != 500 {
			t.Errorf("status = %d, want 500", resp.StatusCode)
		}
		if body.Code != "INTERNAL_ERROR" || body.Message != "internal error: db down" {
			t.Errorf("body = %+v, want {message:internal error: db down code:INTERNAL_ERROR}", body)
		}
	})
}

// TestRouterMethodNotAllowedDecodes (RED-first, API-surface freeze ADR 0006 /
// review P0 item 1): a request whose method has no route while its path
// matches another method's route makes the Fiber router return 405
// (ErrMethodNotAllowed, unconditional methodExist scan in v2.52). Through the
// standard ErrorHandler wiring that must decode to METHOD_NOT_ALLOWED — the
// pre-fix behavior was the contradictory "HTTP 405 + code=INTERNAL_ERROR".
func TestRouterMethodNotAllowedDecodes(t *testing.T) {
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error { return Respond(c, err) },
	})
	app.Get("/things", func(c *fiber.Ctx) error { return c.SendString("ok") })

	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/things", nil))
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, resp)
	if resp.StatusCode != fiber.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", resp.StatusCode)
	}
	if body.Code != "METHOD_NOT_ALLOWED" {
		t.Fatalf("code = %q, want METHOD_NOT_ALLOWED (not INTERNAL_ERROR)", body.Code)
	}
}

// TestRespondRequestIDCorrelation (RED-first, API-surface freeze ADR 0006 /
// review P0 item 2): when a request id is stashed in Locals (the server's
// request-id middleware does this on every request), the error body carries
// it as request_id and the value matches the X-Request-Id response header;
// without a stashed id (bare apps, unit calls) the field stays absent so
// success-shape and legacy consumers see no empty-string noise.
func TestRespondRequestIDCorrelation(t *testing.T) {
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error { return Respond(c, err) },
	})
	app.Get("/boom", func(c *fiber.Ctx) error { return fiber.ErrNotFound })
	// Minimal stand-in for the server middleware: header + Locals from the
	// same value, exactly as requestIDMiddleware installs them.
	app.Use(func(c *fiber.Ctx) error {
		c.Set(RequestIDHeader, "abcd1234")
		c.Locals(RequestIDLocal, "abcd1234")
		return c.Next()
	})
	app.Get("/with-id", func(c *fiber.Ctx) error { return fiber.ErrNotFound })

	t.Run("without stashed id the field is absent", func(t *testing.T) {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/boom", nil))
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		if strings.Contains(string(raw), "request_id") {
			t.Fatalf("body %s must not contain request_id when Locals has none", raw)
		}
	})

	t.Run("with stashed id body request_id matches the header", func(t *testing.T) {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/with-id", nil))
		if err != nil {
			t.Fatal(err)
		}
		header := resp.Header.Get(RequestIDHeader)
		if header != "abcd1234" {
			t.Fatalf("X-Request-Id header = %q, want abcd1234", header)
		}
		body := readBody(t, resp)
		if body.RequestID != header {
			t.Fatalf("body request_id = %q, want header value %q", body.RequestID, header)
		}
	})
}

// doRespond runs err through Respond on a fresh Fiber app and returns the
// response status and decoded body.
func doRespond(t *testing.T, err error) (int, responseBody) {
	t.Helper()
	app := fiber.New()
	app.Get("/err", func(c *fiber.Ctx) error { return Respond(c, err) })
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/err", nil))
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, readBody(t, resp)
}

type responseBody struct {
	Message   string          `json:"message"`
	Code      string          `json:"code"`
	Data      json.RawMessage `json:"data"`
	RequestID string          `json:"request_id"`
}

func readBody(t *testing.T, resp *http.Response) responseBody {
	t.Helper()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body responseBody
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("response body %q is not the {code,message,data} JSON contract: %v", raw, err)
	}
	return body
}

func mustPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: expected panic, got none", name)
		}
	}()
	fn()
}
