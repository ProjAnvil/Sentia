package kb

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/execgov"
	"sentia/internal/model"
	"sentia/internal/store"
)

type govRun struct {
	handle *execgov.Handle
	st     *store.Store
	policy execgov.Policy
}

// beginExecGovRun starts one governed kbcli operation and returns its context.
func beginExecGovRun(ctx context.Context, st *store.Store, kind execgov.Kind, refID string, projectID int64) (*govRun, context.Context, error) {
	provider := execgov.NewSettingsProvider(st)
	policy := provider.Policy(kind)
	handle, err := execgov.NewSupervisor().Begin(execgov.BeginInput{
		Ctx:    ctx,
		Kind:   kind,
		RefID:  refID,
		Policy: policy,
		Sink:   &store.ExecGovEventSink{St: st},
	})
	if err != nil {
		return nil, ctx, err
	}
	gov := &govRun{handle: handle, st: st, policy: policy}
	policyJSON, _ := json.Marshal(map[string]any{
		"wall_clock_seconds":   int(policy.WallClock.Seconds()),
		"idle_timeout_seconds": int(policy.IdleTimeout.Seconds()),
		"grace_period_seconds": int(policy.GracePeriod.Seconds()),
	})
	now := time.Now().UTC()
	_ = st.CreateExecGovRun(&model.ExecGovRun{
		ID:             handle.ID(),
		Kind:           string(kind),
		RefID:          refID,
		ProjectID:      projectID,
		Status:         "running",
		StartedAt:      now,
		LastProgressAt: now,
		Deadline:       now.Add(policy.WallClock),
		PolicyJSON:     string(policyJSON),
	})
	return gov, handle.Context(), nil
}

func (g *govRun) progress(phase, current string) {
	if g == nil || g.handle == nil {
		return
	}
	g.handle.Progress(phase + ":" + current)
	_ = g.st.TouchExecGovRunProgress(g.handle.ID())
}

func (g *govRun) engineProgress(p engine.Progress) {
	g.progress(p.Phase, p.Current)
}

func (g *govRun) finish(reason execgov.Reason, err error) {
	if g == nil || g.handle == nil {
		return
	}
	if current := g.handle.Reason(); current != "" {
		reason = current
	}
	meta := map[string]any{}
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
		meta["error"] = errMsg
	}
	_ = g.handle.Finish(reason, meta)
	status := "success"
	if reason != execgov.ReasonCompleted {
		status = "failed"
	}
	_ = g.st.FinishExecGovRun(g.handle.ID(), status, string(reason), errMsg, meta, nil)
}

func (g *govRun) checkTimeout(err error) error {
	if g == nil || g.handle == nil {
		return err
	}
	switch g.handle.Reason() {
	case execgov.ReasonWallClockTimeout:
		return fmt.Errorf("kbcli run exceeded wall clock: %w", g.handle.Cause())
	case execgov.ReasonIdleTimeout:
		return fmt.Errorf("kbcli run exceeded idle timeout: %w", g.handle.Cause())
	}
	return err
}
