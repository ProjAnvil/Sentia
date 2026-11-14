package scvembed

import (
	"context"
	"errors"
	"fmt"

	"sentia/internal/scvrun"
)

// Sentinel errors for the agent-mode failure paths that have no subprocess
// counterpart; every other failure reuses the scvrun sentinel family so
// the existing SCV_ error-code bindings apply unchanged. Both are bound
// to their errcode codes at server startup (RegisterSentinel).
var (
	// ErrDocGenFailed maps the engine's DOCGEN_FAILED wire code: the
	// injected agent failed a document attempt (model error, empty
	// output) after retries.
	ErrDocGenFailed = errors.New("scvembed: agent document generation failed")
	// ErrStageTimeout maps the engine's STAGE_TIMEOUT wire code: one
	// document attempt exceeded its per-attempt budget.
	ErrStageTimeout = errors.New("scvembed: document stage exceeded its budget")
)

// Engine wire codes (engine/internal/run/run.go and docgen.go) the
// failure mapping reacts to distinctly; the constants are local on
// purpose — the engine types live in internal packages, so the mapping
// keys on the event strings and unit tests pin them against drift.
const (
	codeEnvIncomplete  = "ENV_INCOMPLETE"
	codeWorkflowLocked = "WORKFLOW_LOCKED"
	codeVerIncompat    = "VERSION_INCOMPATIBLE"
	codeCancelled      = "CANCELLED"
	codeDocGenFailed   = "DOCGEN_FAILED"
	codeStageTimeout   = "STAGE_TIMEOUT"
)

// mapFailure folds a failed agent-mode run onto the sentinel family.
// code is the terminal event's error code (empty when the run died
// before emitting one), timedOut reports the scvembed wall-clock timer,
// and evErr/waitErr carry the engine's message and log tail for the
// wrapper text. Unrecognized codes fold into scvrun.ErrRunFailed with
// the wire code preserved in the message.
func mapFailure(code string, timedOut bool, evErr *scvrun.EventError, waitErr error) error {
	detail := ""
	if evErr != nil {
		detail = evErr.Message
		if evErr.LogTail != "" {
			detail = detail + "; log tail: " + evErr.LogTail
		}
	}
	if detail == "" && waitErr != nil {
		detail = waitErr.Error()
	}
	if timedOut {
		return fmt.Errorf("%w: agent-mode run exceeded its wall-clock budget: %s", scvrun.ErrTimeout, detail)
	}
	switch code {
	case codeEnvIncomplete:
		return fmt.Errorf("%w: %s", scvrun.ErrEnvIncomplete, detail)
	case codeWorkflowLocked:
		return fmt.Errorf("%w: %s", scvrun.ErrLocked, detail)
	case codeVerIncompat:
		return fmt.Errorf("%w: %s", scvrun.ErrVersionIncompatible, detail)
	case codeCancelled:
		return fmt.Errorf("%w: %s", scvrun.ErrCancelled, detail)
	case codeDocGenFailed:
		return fmt.Errorf("%w: %s", ErrDocGenFailed, detail)
	case codeStageTimeout:
		return fmt.Errorf("%w: %s", ErrStageTimeout, detail)
	}
	if code == "" && errors.Is(waitErr, context.Canceled) {
		return fmt.Errorf("%w: %s", scvrun.ErrCancelled, detail)
	}
	if code == "" && waitErr == nil {
		return scvrun.ErrRunFailed
	}
	return fmt.Errorf("%w: %s (engine code %q)", scvrun.ErrRunFailed, detail, code)
}
