//go:build !windows

package scvembed

import (
	"testing"
	"time"

	"github.com/projanvil/scv/engine/supervisor"
)

// TestConvertEvent pins the supervisor façade event conversion (unix
// build only — convertEvent adapts engine types and lives in
// engine_unix.go): scalar fields, detail map, error payload, and the
// nil-error success vocabulary.
func TestConvertEvent(t *testing.T) {
	in := supervisor.Event{
		ID: "j1", Seq: 7, TS: time.Unix(1700000000, 0), Type: "stage_failed", Stage: "generating",
		Detail: map[string]any{"doc": "readme"},
		Error:  &supervisor.EventError{Code: "DOCGEN_FAILED", Message: "boom", Retryable: true, LogTail: "tail"},
	}
	out := convertEvent(in)
	if out.ID != "j1" || out.Seq != 7 || !out.TS.Equal(in.TS) || out.Type != "stage_failed" || out.Stage != "generating" {
		t.Fatalf("scalar fields not copied: %+v", out)
	}
	if out.Detail["doc"] != "readme" {
		t.Fatalf("detail not copied: %+v", out.Detail)
	}
	if out.Error == nil || out.Error.Code != "DOCGEN_FAILED" || out.Error.Message != "boom" || !out.Error.Retryable || out.Error.LogTail != "tail" {
		t.Fatalf("error payload not copied: %+v", out.Error)
	}
	// nil error stays nil (the success vocabulary).
	if got := convertEvent(supervisor.Event{ID: "j1"}); got.Error != nil {
		t.Fatalf("nil error must stay nil, got %+v", got.Error)
	}
}
