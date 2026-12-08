// perception_execgov.go: AI perception is a runtime execution. Every claimed
// app_material_perception_tasks row becomes one governed run so the Execution
// Overview shows design discovery (enum/database/redis_key drafts) alongside
// agent runs, SCV scans and kbcli commands — with the same stop, wall-clock /
// idle supervision, event stream and outcome accounting.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/execgov"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/perception"
	"sentia/internal/store"
)

// perceptionExecFn is the perception executor. It is a variable so the governed
// lifecycle (start / progress / stop / timeout / finalize) can be exercised in
// tests without an LLM or MCP runtime.
var perceptionExecFn = perception.RunPerception

// perceptionExecGovMetadata is the metadata snapshot of one perception run.
// It is written at start (so a live row already says what is being perceived)
// and re-written at finish with the outcome fields merged in.
func (s *Server) perceptionExecGovMetadata(task *model.PerceptionTask) map[string]any {
	meta := map[string]any{
		"repo_id": task.RepoID,
		"kinds":   task.Kinds,
	}
	if repo, err := s.St.GetRepo(task.RepoID); err == nil && repo != nil {
		meta["repo_name"] = repo.Name
	}
	if task.BatchID > 0 {
		meta["batch_id"] = task.BatchID
	}
	return meta
}

// beginPerceptionExecGov opens one governed run for a claimed perception task.
// The run context is derived from the consumer's process-lifetime ctx, so an
// operator stop, a wall-clock / idle timeout AND a process shutdown all cancel
// the agent. ref_id is the perception task id; metadata carries the repo and
// the requested design kinds (enum/database/redis_key).
func (s *Server) beginPerceptionExecGov(parent context.Context, task *model.PerceptionTask) (*execgov.Handle, context.Context) {
	policy := execgov.NewSettingsProvider(s.St).Policy(execgov.KindPerceptionRun)
	meta := s.perceptionExecGovMetadata(task)
	refID := strconv.FormatInt(task.ID, 10)
	handle, err := execgov.NewSupervisor().Begin(execgov.BeginInput{
		Ctx:      parent,
		Kind:     execgov.KindPerceptionRun,
		RefID:    refID,
		Policy:   policy,
		Sink:     &store.ExecGovEventSink{St: s.St},
		Metadata: meta,
	})
	if err != nil {
		return nil, parent
	}
	policyJSON, _ := json.Marshal(map[string]any{
		"wall_clock_seconds":   int(policy.WallClock.Seconds()),
		"idle_timeout_seconds": int(policy.IdleTimeout.Seconds()),
		"grace_period_seconds": int(policy.GracePeriod.Seconds()),
	})
	metaJSON, _ := json.Marshal(meta)
	now := time.Now().UTC()
	if err := s.St.CreateExecGovRun(&model.ExecGovRun{
		ID:             handle.ID(),
		Kind:           string(execgov.KindPerceptionRun),
		RefID:          refID,
		ProjectID:      s.projectOfRepo(task.RepoID),
		Status:         "running",
		StartedAt:      now,
		LastProgressAt: now,
		Deadline:       now.Add(policy.WallClock),
		PolicyJSON:     string(policyJSON),
		MetadataJSON:   string(metaJSON),
	}); err != nil {
		// A persistence failure must not leave an untracked supervisor behind.
		_ = handle.Finish(execgov.ReasonFailed, map[string]any{"error": err.Error()})
		return nil, parent
	}
	return handle, handle.Context()
}

// perceptionExecGovEvent mirrors one model/tool call into the governed run:
// refresh the in-process idle heartbeat, the DB last_progress_at column the
// overview reads, and append the event to the run's stream.
func (s *Server) perceptionExecGovEvent(handle *execgov.Handle, channel, message string, data map[string]any) {
	if handle == nil {
		return
	}
	handle.Progress(message)
	_ = s.St.TouchExecGovRunProgress(handle.ID())
	_ = handle.Emit(channel, message, data)
}

// reasonFromCause maps a supervisor cancellation cause onto a termination
// reason. Reading context.Cause is race-free: the cause is set at cancel time,
// before the monitor goroutine closes the handle.
func reasonFromCause(cause error) execgov.Reason {
	switch {
	case errors.Is(cause, execgov.ErrWallClockTimeout):
		return execgov.ReasonWallClockTimeout
	case errors.Is(cause, execgov.ErrIdleTimeout):
		return execgov.ReasonIdleTimeout
	case errors.Is(cause, execgov.ErrCancelled):
		return execgov.ReasonCancelled
	default:
		return ""
	}
}

// finishPerceptionExecGov closes the governed run with the perception outcome.
// The summary JSON (model/tool call counts + attributed draft ids) is folded
// into metadata so the overview can show how many design drafts the run made.
func (s *Server) finishPerceptionExecGov(handle *execgov.Handle, runCtx context.Context, task *model.PerceptionTask, result string, runErr error) {
	if handle == nil {
		return
	}
	reason := execgov.ReasonCompleted
	if runErr != nil {
		reason = execgov.ReasonFailed
	}
	if r := reasonFromCause(context.Cause(runCtx)); r != "" {
		reason = r
	} else if hReason := handle.Reason(); hReason != "" {
		reason = hReason
	}

	meta := s.perceptionExecGovMetadata(task)
	var summary struct {
		ModelCalls int                `json:"model_calls"`
		ToolCalls  int                `json:"tool_calls"`
		Drafts     map[string][]int64 `json:"drafts"`
	}
	if err := json.Unmarshal([]byte(result), &summary); err == nil {
		byKind := map[string]int{}
		total := 0
		for kind, ids := range summary.Drafts {
			byKind[kind] = len(ids)
			total += len(ids)
		}
		meta["model_calls"] = summary.ModelCalls
		meta["tool_calls"] = summary.ToolCalls
		meta["drafts"] = total
		meta["drafts_by_kind"] = byKind
	}

	errMsg := ""
	if runErr != nil {
		errMsg = runErr.Error()
	}
	_ = handle.Finish(reason, meta)
	status := "success"
	if reason != execgov.ReasonCompleted {
		status = "failed"
	}
	_ = s.St.FinishExecGovRun(handle.ID(), status, string(reason), errMsg, meta, nil)
}

// runPerceptionGoverned is the StartConsumer run callback: open a governed run,
// execute the perception agent under its supervised context, and always
// finalize it — including on a panic, which is converted into a task error
// with the same shape as perception.runGuarded would produce.
func (s *Server) runPerceptionGoverned(parent context.Context, task *model.PerceptionTask) (result string, runErr error) {
	handle, runCtx := s.beginPerceptionExecGov(parent, task)
	defer func() {
		if r := recover(); r != nil {
			result, runErr = "", fmt.Errorf("panic: %v", r)
		}
		s.finishPerceptionExecGov(handle, runCtx, task, result, runErr)
	}()
	return perceptionExecFn(runCtx, task, perception.Deps{
		St:        s.St,
		MCPServer: s.MCPServer(),
		Principal: store.SystemPrincipal(),
		NewModel: func() (language.ChatModel, error) {
			return perception.NewChatModelForFeature(s.St, llm.FeaturePerception)
		},
		OnEvent: func(channel, message string, data map[string]any) {
			s.perceptionExecGovEvent(handle, channel, message, data)
		},
	})
}
