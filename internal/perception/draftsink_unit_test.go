// draftsink_unit_test.go: unit tests for the eventRecorder draft sink (Task 11) — tool-name
// suffix matching tolerant to the sentia_sentia_ namespace prefixes, {kind,id} extraction out of
// the design_upsert_draft ToolMessage JSON, dedupe of repeated ids, and defensive behavior
// (plain-text payloads, id=0 tool errors, missing kind, handler errors). Internal package:
// the recorder is unexported and needs no server wiring.
package perception

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/langchain/agents/middleware"

	"sentia/internal/store"
)

// sinkCall drives one WrapToolCall whose handler returns a ToolMessage with the given content.
func sinkCall(t *testing.T, rec *eventRecorder, name, content string) {
	t.Helper()
	if _, err := rec.WrapToolCall(context.Background(),
		middleware.ToolCallRequest{ToolCall: middleware.ToolCall{Name: name}},
		func(_ context.Context, _ middleware.ToolCallRequest) (messages.Message, error) {
			return messages.Tool("call-1", content), nil
		}); err != nil {
		t.Fatalf("WrapToolCall(%s): %v", name, err)
	}
}

// TestRecorderDraftSinkCollectionAndTolerance: matching is suffix-contains so every namespace
// variant of design_upsert_draft is attributed, near-miss tools are ignored, and the sink only
// accepts well-formed {kind,id>0} payloads.
func TestRecorderDraftSinkCollectionAndTolerance(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/recorder.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	rec := newEventRecorder(st, 77)

	// Canonical in-process name (partners/mcp namespace: sentia_sentia_*).
	sinkCall(t, rec, "sentia_sentia_design_upsert_draft", `{"action":"created","kind":"enum","id":7}`)
	// Prefix tolerance: single-prefix and bare suffix names still match.
	sinkCall(t, rec, "sentia_design_upsert_draft", `{"action":"created","kind":"database","id":9}`)
	sinkCall(t, rec, "design_upsert_draft", `{"action":"replaced","kind":"redis_key","id":3}`)
	// A version-iteration tool result is attributable too.
	sinkCall(t, rec, "sentia_design_create_version", `{"action":"version_created","kind":"enum","id":21}`)
	// Repeated id (created then replaced in place) is deduped.
	sinkCall(t, rec, "sentia_sentia_design_upsert_draft", `{"action":"replaced","kind":"enum","id":7}`)
	// Near-miss tools must NOT be attributed.
	sinkCall(t, rec, "sentia_sentia_design_list_drafts", `{"action":"created","kind":"enum","id":11}`)
	sinkCall(t, rec, "sentia_sentia_repo_read_file", `{"action":"created","kind":"enum","id":13}`)
	// Defensive: plain-text payload (e.g. a tool error result), id=0 (no draft written —
	// nothing was written, nothing attributable), missing kind.
	sinkCall(t, rec, "sentia_sentia_design_upsert_draft", `tool error: permission denied`)
	sinkCall(t, rec, "sentia_sentia_design_upsert_draft", `{"action":"created","kind":"enum","id":0}`)
	sinkCall(t, rec, "sentia_sentia_design_upsert_draft", `{"action":"created","id":15}`)

	_, toolCalls, drafts := rec.snapshot()
	if toolCalls != 10 {
		t.Fatalf("toolCalls = %d, want 10 (all calls counted; matching only gates the sink)", toolCalls)
	}
	want := map[string][]int64{"enum": {7, 21}, "database": {9}, "redis_key": {3}}
	if !reflect.DeepEqual(drafts, want) {
		t.Fatalf("drafts = %v, want %v", drafts, want)
	}
}

// TestRecorderDraftSinkHandlerError: a handler error propagates and sinks nothing.
func TestRecorderDraftSinkHandlerError(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/recorder.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	rec := newEventRecorder(st, 78)

	toolErr := errors.New("tool exploded")
	if _, err := rec.WrapToolCall(context.Background(),
		middleware.ToolCallRequest{ToolCall: middleware.ToolCall{Name: "sentia_sentia_design_upsert_draft"}},
		func(_ context.Context, _ middleware.ToolCallRequest) (messages.Message, error) {
			return messages.Message{}, toolErr
		}); !errors.Is(err, toolErr) {
		t.Fatalf("handler error should propagate, got %v", err)
	}
	_, _, drafts := rec.snapshot()
	if len(drafts) != 0 {
		t.Fatalf("failed handler must sink nothing, got %v", drafts)
	}
}
