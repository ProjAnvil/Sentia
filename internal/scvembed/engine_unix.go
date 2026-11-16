//go:build !windows

package scvembed

import (
	"context"
	"fmt"
	"sync"

	"github.com/projanvil/scv/engine/supervisor"

	"sentia/internal/scvrun"
)

// inProcessEngineSupported reports whether the in-process engine path can
// exist on this platform. The engine module drives unix process groups
// and flocks throughout (internal/run, internal/job — its latest release
// does not even compile on Windows), so the embed is a unix surface; see
// engine_windows.go for the degrade story.
const inProcessEngineSupported = true

// platformStartRun binds the runner's default engine seam to the real
// supervisor interaction. The lazy construction + memoization that used
// to live in Runner.supervisor lives here as closure state: one
// Supervisor per Runner, its error sticky. The config shape is the same
// agent-mode budget (structure on, deep off, in-memory llm section —
// never written to <home>/config.json, scvrun owns that file).
func platformStartRun(r *Runner) startRunFn {
	var once sync.Once
	var sup *supervisor.Supervisor
	var supErr error
	return func(ctx context.Context, agent agentInvoker, source, project string, force bool, lang string) (jobHandleOps, error) {
		once.Do(func() {
			cfg := supervisor.Config{
				ScvHome:                  r.deps.Home,
				StructureAnalysisEnabled: true,
				LLM: &supervisor.LLM{
					Mode:     "agent",
					TimeoutS: attemptTimeoutS,
					Retry:    attemptRetry,
				},
			}
			sup, supErr = supervisor.New(r.deps.Root, cfg)
		})
		if supErr != nil {
			return nil, fmt.Errorf("%w: %v", scvrun.ErrEnvIncomplete, supErr)
		}
		// Adapt the agent through AgentDocGenerator (env.Discover runs
		// inside — an undiscoverable runtime is an explicit error here,
		// agent mode never degrades silently to structure-only) and start
		// the pipeline. The ctx passes the façade signature only — the
		// supervisor derives its run lifetime from its own root and the
		// wall-clock Cancel path goes through the handle.
		docs, err := sup.AgentDocGenerator(agent, lang)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", scvrun.ErrEnvIncomplete, err)
		}
		handle, err := sup.RunWithDocs(ctx, supervisor.RunRequest{
			Source:        source,
			Project:       project,
			Lang:          lang,
			SkipUnchanged: true,
			Force:         force,
		}, docs)
		if err != nil {
			return nil, mapFailure("", false, nil, err)
		}
		return supHandle{h: handle}, nil
	}
}

// supHandle adapts *supervisor.JobHandle onto the platform-neutral
// jobHandleOps: events convert to the scvrun vocabulary (identical
// schemas by construction — both mirror the engine's events.jsonl), and
// the wait result narrows to the Docs field Run consumes.
type supHandle struct{ h *supervisor.JobHandle }

func (s supHandle) Events(ctx context.Context, since int) ([]scvrun.Event, error) {
	evs, err := s.h.Events(ctx, since)
	if err != nil {
		return nil, err
	}
	out := make([]scvrun.Event, len(evs))
	for i := range evs {
		out[i] = convertEvent(evs[i])
	}
	return out, nil
}

func (s supHandle) Wait(ctx context.Context) (*runOutcome, error) {
	res, err := s.h.Wait(ctx)
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	return &runOutcome{Docs: res.Docs}, nil
}

func (s supHandle) Cancel(ctx context.Context) error { return s.h.Cancel(ctx) }

// convertEvent copies a supervisor façade event onto the scvrun event
// shape — the schemas are identical by construction (both mirror the
// engine's events.jsonl), so the existing scan progress wiring consumes
// agent-mode events without change.
func convertEvent(ev supervisor.Event) scvrun.Event {
	out := scvrun.Event{
		ID:     ev.ID,
		Seq:    ev.Seq,
		TS:     ev.TS,
		Type:   ev.Type,
		Stage:  ev.Stage,
		Detail: ev.Detail,
	}
	if ev.Error != nil {
		out.Error = &scvrun.EventError{
			Code:      ev.Error.Code,
			Message:   ev.Error.Message,
			Retryable: ev.Error.Retryable,
			LogTail:   ev.Error.LogTail,
		}
	}
	return out
}
