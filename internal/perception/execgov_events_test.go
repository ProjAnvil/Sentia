// execgov_events_test.go: the event recorder fans model/tool calls out to the
// governed run supervising a perception task. Internal package: the recorder is
// unexported and needs no server wiring.
package perception

import (
	"context"
	"strings"
	"testing"

	"sentia/internal/store"
)

func TestRecorderFansOutGovernedEvents(t *testing.T) {
	st, err := store.OpenPlain(t.TempDir()+"/events.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	rec := newEventRecorder(st, 77)
	var events []string
	rec.onEvent = func(channel, message string, _ map[string]any) {
		events = append(events, channel+":"+message)
	}

	if _, err := rec.AfterModel(context.Background(), map[string]any{}); err != nil {
		t.Fatalf("AfterModel: %v", err)
	}
	sinkCall(t, rec, "sentia_sentia_repo_read_file", `ok`)

	if len(events) != 2 {
		t.Fatalf("want 2 fanned-out events, got %v", events)
	}
	if !strings.HasPrefix(events[0], "model:turn=1") {
		t.Fatalf("model event missing: %q", events[0])
	}
	if events[1] != "tool:tool=sentia_sentia_repo_read_file" {
		t.Fatalf("tool event missing: %q", events[1])
	}

	// Unwired callers (unit tests, direct RunPerception callers) must not panic.
	rec.onEvent = nil
	if _, err := rec.AfterModel(context.Background(), map[string]any{}); err != nil {
		t.Fatalf("AfterModel without hook: %v", err)
	}
}
