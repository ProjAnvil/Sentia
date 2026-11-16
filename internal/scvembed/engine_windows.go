//go:build windows

package scvembed

import (
	"context"
	"fmt"

	"sentia/internal/scvrun"
)

// inProcessEngineSupported is false on Windows: the engine module drives
// unix process groups and flocks throughout (internal/run, internal/job
// — its latest release does not compile on Windows), so the in-process
// agent-mode path cannot exist there. Active() folds this constant in
// and reports false, so the scan degrade chain falls through exactly as
// it does on a unix host without an LLM configured: scvrun subprocess
// (engine binary absent -> silent degrade) then the native sense floor.
const inProcessEngineSupported = false

// platformStartRun refuses every start on Windows. It is a defensive
// backstop only — Active() already gates the path off — so a direct Run
// call degrades with the scvrun unavailability sentinel instead of a
// platform-shaped crash.
func platformStartRun(*Runner) startRunFn {
	return func(context.Context, agentInvoker, string, string, bool, string) (jobHandleOps, error) {
		return nil, fmt.Errorf("%w: in-process engine is unix-only", scvrun.ErrUnavailable)
	}
}
